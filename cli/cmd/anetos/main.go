// SPDX-License-Identifier: Apache-2.0

// Command anetos is Anetos's developer tool. Install it as a tool of your
// module and run it with go tool:
//
//	go get -tool anetos.dev/anetos/cli/cmd/anetos@latest
//	go tool anetos generate
//
// Commands:
//
//	new <directory>           create a project
//	dev                       run the app with live reload
//	build [-o file]           build the app for production: one binary
//	make:handler <Name>       add a handler
//	make:model <Name>         add a model (--migration: and its migration)
//	make:migration <name>     add a migration
//	make:middleware <Name>    add a middleware
//	make:agent <Name>         add an AI agent
//	make:crud <Model> <fields>  add a model with pages to list, show, create, edit and delete it
//	make:auth                 add accounts: registration, login, verification, reset, API tokens
//	make:orgs                 add organizations: members, teams, invitations, transfer (after make:auth)
//	make:admin                add the admin interface (after make:auth)
//	make:admin-resource <Model>  add a model to the admin
//	generate [--check] [packages]  generate typed columns for models (default ./...), and TypeScript types
//	model:list [--json]       list the models: tables, columns, relations
//	css:build [--check]       compile the Tailwind CSS stylesheet
//	css:use [<framework>] [--force]  switch the project's CSS framework
//	vite:install [--js]       add a frontend that Vite builds (frontend/)
//	add <module>[@version]    install a plugin
//	remove <module>           uninstall a plugin
//	locale:add <locale>...    add translations of the framework's messages
//	agent:install [--agent=…]  write the files coding agents read (AGENTS.md, skills)
//	agent:update              refresh them for this version of Anetos
//	check [--short] [--json]  generate, build, vet, test, doctor and security: does the change work?
//	doctor                    check the project and the app's settings
//	security:check            check the app's settings and routes against security rules
//	docs [<page>] [--search <words>]  print the documentation
//	mcp                       run the MCP server coding agents start
//	key:generate              set APP_KEY in .env
//	version                   print the version
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"

	"anetos.dev/anetos/cli/internal/frontend"
	"anetos.dev/anetos/cli/internal/modelgen"
	"anetos.dev/anetos/internal/cmdname"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = `Usage: anetos <command> [arguments]

Commands:
  new <directory>           create a project
  dev                       run the app with live reload
  build [-o file]           build the app for production: one static binary (bin/<name>)
  make:handler <Name>       add a handler to app/handlers
  make:model <Name>         add a model to app/models (--migration: and its migration)
  make:migration <name>     add a migration to database/migrations
  make:middleware <Name>    add a middleware to app/middleware
  make:agent <Name>         add an AI agent to app/agents
  make:crud <Model> <field:type>...  add a model, its table, and pages to list, show, create, edit and delete it
  make:auth                 add accounts: registration, login, email verification, password reset, API tokens
  make:orgs                 add organizations: members, teams, invitations, transfer and deletion (after make:auth)
  make:admin                add the admin interface at /admin (after make:auth)
  make:admin-resource <Model>  add a model to the admin (app/admin)
  generate [--check] [packages]  generate typed columns for models (default ./...), and TypeScript types
  model:list [--json] [packages]  list the models: their tables, columns and relations
  css:build [--check]       compile views/ui/tailwind.css into public/static/app.css (Tailwind CSS)
  css:use [<framework>] [--force]  switch the project's CSS framework (anetos, none, pico, bootstrap, bulma, tailwind)
  vite:install [--js]       add a frontend that Vite builds (frontend/; needs Node.js)
  add <module>[@version]    install a plugin (go get, plugins.go, .env.example)
  remove <module>           uninstall a plugin
  locale:add <locale>...    add translations of the framework's messages to locales/
  agent:install [--agent=claude,codex,copilot,cursor,gemini]  write the files coding agents read (AGENTS.md, skills)
  agent:update              refresh the agent files for this version of Anetos
  check [--short] [--json]  generate, build, vet, test, doctor and security: does the change work?
  doctor [--strict] [--vuln]  check the project and the app's settings for unsafe values
  security:check [--level=…] [--format=…]  check the app's settings and routes against security rules
  docs [<page>] [--search <words>]  print the documentation, at the project's version
  mcp [--dir=<project>]     run the MCP server coding agents start (agent:install configures it)
  key:generate [--show] [--force]  set APP_KEY in .env (--show prints a key instead)
  version                   print the version

Run "anetos help <command>" (or "anetos <command> -h") for a command's flags.
A command's name may be shortened while it stays unique: "g" is generate,
"k:g" key:generate.
`

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if now, former := formerNames[args[0]]; former {
		fmt.Fprintf(stderr, "anetos: %s was renamed %s in v0.5, and the former name is no longer accepted\n", args[0], now)
		return 2
	}
	if len(args) > 1 && args[0] == "add" && args[1] == "lang" {
		fmt.Fprintln(stderr, "anetos: add lang was renamed locale:add in v0.5, and the former name is no longer accepted")
		return 2
	}
	name, candidates := cmdname.Match(commandNames, args[0])
	if len(candidates) > 0 {
		fmt.Fprintf(stderr, "anetos: %q could be %s\n", args[0], strings.Join(candidates, ", "))
		return 2
	}
	if name != "" {
		args = append([]string{name}, args[1:]...) // g: generate, k:g: key:generate
	}
	switch args[0] {
	case "generate":
		return generate(args[1:], stdout, stderr)
	case "new":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return newProject(ctx, args[1:], stdout, stderr)
	case "add", "remove", "locale:add":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		switch args[0] {
		case "locale:add":
			return localeAdd(ctx, args[1:], stdout, stderr)
		case "add":
			return addPlugin(ctx, args[1:], stdout, stderr)
		}
		return removePlugin(ctx, args[1:], stdout, stderr)
	case "dev":
		return dev(args[1:], stdout, stderr)
	case "build":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return build(ctx, args[1:], stdout, stderr)
	case "make:auth":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return makeAuth(ctx, args[1:], stdout, stderr)
	case "make:orgs":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return makeOrgs(ctx, args[1:], stdout, stderr)
	case "make:crud":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return makeCrud(ctx, args[1:], stdout, stderr)
	case "make:admin":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return makeAdmin(ctx, args[1:], stdout, stderr)
	case "doctor":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return doctor(ctx, args[1:], stdout, stderr)
	case "check":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return check(ctx, args[1:], stdout, stderr)
	case "security:check":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return securityCheck(ctx, args[1:], stdout, stderr)
	case "css:build":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return cssBuild(ctx, args[1:], stdout, stderr)
	case "css:use":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return cssUse(ctx, args[1:], stdout, stderr)
	case "make:admin-resource":
		return makeAdminResource(args[1:], stdout, stderr)
	case "make:handler", "make:model", "make:migration", "make:middleware", "make:agent":
		return makeCmd(args[0], args[1:], stdout, stderr)
	case "key:generate":
		return keyGenerate(args[1:], stdout, stderr)
	case "docs":
		return docsCmd(args[1:], stdout, stderr)
	case "model:list":
		return modelList(args[1:], stdout, stderr)
	case "mcp":
		return mcpCmd(args[1:], stderr)
	case "vite:install":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return viteInstall(ctx, args[1:], stdout, stderr)
	case "agent:install":
		return agentInstall(args[1:], stdout, stderr)
	case "agent:update":
		return agentUpdate(args[1:], stdout, stderr)
	case "version":
		fmt.Fprintln(stdout, "anetos", version())
		return 0
	case "help", "-h", "-help", "--help":
		if len(args) > 1 && args[0] == "help" && !strings.HasPrefix(args[1], "-") && args[1] != "help" {
			// anetos help make:crud is anetos make:crud -h, on stdout.
			return run(append(slices.Clone(args[1:]), "-h"), stdout, stdout)
		}
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "anetos: unknown command %q\n\n%s", args[0], usage)
	return 2
}

// commandNames are the commands, which a shortened name may mean ("g"
// is generate, "k:g" key:generate): run's switch must have exactly these
// (TestCommandNames checks).
var commandNames = []string{
	"new", "dev", "build", "generate", "add", "remove", "check", "doctor", "docs", "version", "help",
	"make:handler", "make:model", "make:migration", "make:middleware", "make:agent",
	"make:crud", "make:auth", "make:orgs", "make:admin", "make:admin-resource",
	"css:build", "css:use", "vite:install", "key:generate", "locale:add", "agent:install", "agent:update", "model:list", "mcp", "security:check",
}

// formerNames are the commands' names before v0.5, which v0.6 refuses,
// naming the new one (D340). (gen, generate's, is now a short form of
// it.)
var formerNames = map[string]string{
	"lang:add":            "locale:add",
	"make:admin:resource": "make:admin-resource",
}

func generate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("anetos generate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "don't write; exit with status 1 if any generated file is out of date")
	fs.Usage = func() {
		fmt.Fprint(stderr, `Usage: anetos generate [--check] [packages]

Writes models_gen.go in each package with models, declaring the typed
columns of every model (PostCols for Post) and the handles of its relation
fields (PostRels, for fields with a rel tag). A model is a struct that embeds
db.Model, db.Timestamps or db.SoftDeletes, has a TableName method, or has a
//anetos:model comment; //anetos:skip excludes one. Packages default to ./...
Then, in an app that writes the frontend's TypeScript types
(typescript.Register in main.go), it runs go run . types.

Flags:
`)
		printFlags(stderr, fs)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "anetos generate:", err)
		return 1
	}
	changes, err := modelgen.Generate(dir, fs.Args()...)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *check {
		for _, c := range changes {
			fmt.Fprintf(stderr, "anetos generate: %s is out of date\n", rel(dir, c.Path))
		}
		if len(changes) > 0 {
			fmt.Fprintln(stderr, "anetos generate: run `go tool anetos generate` and commit the result")
			return 1
		}
		return generateTypes(dir, true, stdout, stderr)
	}
	if err := modelgen.Apply(changes); err != nil {
		fmt.Fprintln(stderr, "anetos generate:", err)
		return 1
	}
	for _, c := range changes {
		if c.Content == nil {
			fmt.Fprintf(stdout, "removed %s (no models left)\n", rel(dir, c.Path))
		} else {
			fmt.Fprintf(stdout, "wrote %s (%s)\n", rel(dir, c.Path), strings.Join(c.Models, ", "))
		}
	}
	return generateTypes(dir, false, stdout, stderr)
}

// generateTypes runs the app's types command (`go run . types`), which
// writes the frontend's TypeScript types, when the app has it
// (typescript.Register); with check, it fails if they are out of date.
func generateTypes(dir string, check bool, stdout, stderr io.Writer) int {
	if !frontend.UsesTypes(dir) {
		return 0
	}
	args := []string{"run", ".", "types"}
	if check {
		args = append(args, "--check")
	}
	if err := runGoOut(context.Background(), dir, stdout, stderr, args...); err != nil {
		fmt.Fprintf(stderr, "anetos generate: go run . types: %v\n", err)
		return 1
	}
	return 0
}

// writeTypes runs the app's types command (`go run . types`) when the
// app has it (typescript.Register), as anetos dev does after each build:
// the frontend's build then type-checks against the Go code as it is.
// Without an APP_KEY (in .env or the environment) the app can't run its
// commands: the types are left as they are, and w says so.
func writeTypes(ctx context.Context, root string, w io.Writer) error {
	if !frontend.UsesTypes(root) {
		return nil
	}
	if !hasAppKey(root) {
		fmt.Fprintln(w, "note: the frontend's types not updated: the app's types command needs its settings (no APP_KEY in .env or the environment)")
		return nil
	}
	// The command runs here, whatever GOOS and GOARCH the build is for.
	c := exec.CommandContext(ctx, "go", "run", ".", "types")
	c.Dir = root
	c.Env = append(os.Environ(), "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	if err := c.Run(); err != nil {
		return fmt.Errorf("go run . types: %w\n%s", err, bytes.TrimSpace(out.Bytes()))
	}
	return nil
}

// hasAppKey reports whether the app in root has an APP_KEY: in the
// environment, or not empty in its .env.
func hasAppKey(root string) bool {
	if os.Getenv("APP_KEY") != "" {
		return true
	}
	b, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		return false
	}
	for line := range strings.Lines(string(b)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "APP_KEY="); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`) != ""
		}
	}
	return false
}

func rel(dir, path string) string {
	if r, err := filepath.Rel(dir, path); err == nil {
		return r
	}
	return path
}

func version() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == "anetos.dev/anetos/cli" {
				return d.Version
			}
		}
		if bi.Main.Path == "anetos.dev/anetos/cli" {
			return bi.Main.Version
		}
	}
	return "(devel)"
}
