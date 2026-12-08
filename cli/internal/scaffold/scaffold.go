// SPDX-License-Identifier: Apache-2.0

// Package scaffold creates Anetos projects (anetos new) and adds files to
// them (anetos make:*), from the templates embedded in this package.
package scaffold

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"go/build"
	"go/format"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
	"unicode"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"anetos.dev/anetos/cli/internal/tailwind"
	"anetos.dev/anetos/internal/appkey"
	"anetos.dev/anetos/internal/naming"
)

//go:embed templates
var templates embed.FS

// TemplVersion is the templ release new projects use.
const TemplVersion = "v0.3.1118"

// Databases are the databases `anetos new --db` accepts.
var Databases = []string{"sqlite", "postgres", "mysql"}

// Project describes a new project.
type Project struct {
	Dir     string // directory to create
	Module  string // Go module path; default: the directory's name
	DB      string // sqlite, postgres or mysql
	Replace string // local Anetos checkout to use through replace directives ("" to download)
	// CSS is the CSS framework of the web stack (see [Kits]): "anetos" (the
	// default, "" too), Anetos's starter theme; "none", components
	// writing plain HTML without classes and an empty
	// public/static/app.css; "pico", "bootstrap" or "bulma", a CSS
	// framework's; or "tailwind". The api stack has no pages: it must be
	// "".
	CSS string
	// Stack is the kind of app: "web" (the default, "" too), pages
	// rendered on the server with sessions and CSRF protection, or "api",
	// JSON only.
	Stack string
	// Agents are the coding agents to write the agent files for (AGENTS.md,
	// the skills…; see [Agents]): none when empty.
	Agents []string
	// Vite adds a frontend that Vite builds (see [AddVite]) in the
	// language ("ts" or "js"); "" for none. In an API project, it is a
	// single-page app served at /.
	Vite string
	// Frontend is the framework of an API project's single-page app (see
	// [AddSPA]): "react"; "" for none. Since v0.7.
	Frontend string
}

// Kits are the design kits: the values of [Project.CSS]. A kit is the
// app's views/ui package (the components the layout and the generators'
// pages call) and its public/static/app.css, from templates/kits/<kit>,
// with templates/kits/common's views/ui files (the types every kit's
// components take). A CSS framework's kit adds the framework's files,
// as released (files without .tmpl, copied as they are; KitVersions);
// the tailwind kit, views/ui/tailwind.css and the app.css Tailwind CSS
// compiles from it.
var Kits = []string{"anetos", "none", "pico", "bootstrap", "bulma", "tailwind"}

// KitVersions are the CSS frameworks' releases the kits carry, all
// MIT-licensed; scripts/update-kits.sh fetches a framework's files. The
// tailwind kit carries the stylesheet that release compiles from its own
// components, so a new project's pages are styled before Tailwind runs.
var KitVersions = map[string]string{
	"pico":      "2.1.1",
	"bootstrap": "5.3.8",
	"bulma":     "1.0.4",
	"tailwind":  tailwind.Version,
}

// Stacks are the values of [Project.Stack]: web, api, and the Inertia
// stacks ([InertiaStacks]).
var Stacks = []string{"web", "api", "react", "vue", "svelte"}

// InertiaStacks are the stacks whose pages are a JavaScript framework's
// components, which Inertia's client renders (design D370): the web
// stack's Go side, with a frontend.
var InertiaStacks = []string{"react", "vue", "svelte"}

// Framework versions the package.json of new Inertia projects and SPAs
// (AddSPA) asks for (at least; the lockfile npm writes pins them).
const (
	InertiaVersion      = "3.9.1"
	ReactVersion        = "19.3.1"
	ReactRouterVersion  = "8.5.1"
	ReactTypesVersion   = "19.3.0"
	ReactPluginVersion  = "6.1.2"
	VueVersion          = "3.5.44"
	VuePluginVersion    = "6.0.10"
	VueTscVersion       = "3.3.13"
	VueRouterVersion    = "5.6.1"
	SvelteVersion       = "5.57.2"
	SveltePluginVersion = "7.3.1"
	SvelteCheckVersion  = "4.7.6"
	// The Svelte SPA's SvelteKit (in SPA mode) and its adapter.
	SvelteKitVersion           = "3.5.2"
	SvelteAdapterStaticVersion = "4.0.1"
	// TypeScript6Version is the vue and svelte stacks' TypeScript:
	// vue-tsc and svelte-check, which type-check the components, need
	// TypeScript's JavaScript API, which TypeScript 7 doesn't have.
	TypeScript6Version = "6.0.3"
)

// stackLayers are the template layers (directories of templates/new) of
// each stack. No two layers of a stack may write the same file
// (TestStackLayersDisjoint); base files that differ between stacks do so
// through projectData's Web and API.
var stackLayers = map[string][]string{
	"web":    {"base", "web"},
	"api":    {"base", "api"},
	"react":  {"base", "inertia", "react"},
	"vue":    {"base", "inertia", "vue"},
	"svelte": {"base", "inertia", "svelte"},
}

// projectData is what the templates see.
type projectData struct {
	Name, Title, Module, DB, Key, Replace, DBName string
	Stack                                         string // web, api, react…
	// Web is set for the web stack and the Inertia stacks (sessions, the
	// web handlers), API for the api stack, Inertia for the Inertia
	// stacks, whose Framework is react (FrameworkName React), with
	// components ending with Ext (.tsx) and the frontend's entry Entry
	// (src/app.tsx).
	Web, API, Inertia                    bool
	Framework, FrameworkName, Ext, Entry string
	// SPA is set for an API project's single-page app in Framework
	// (AddSPA), whose entry is Entry (src/main.tsx); Auth when the
	// project has make:auth's routes.
	SPA, Auth bool
	// The frontend's packages' versions, for package.json.
	ViteVersion, TypeScriptVersion, InertiaVersion                  string
	ReactVersion, ReactTypesVersion, ReactPluginVersion             string
	ReactRouterVersion, VueRouterVersion                            string
	VueVersion, VuePluginVersion, VueTscVersion, TypeScript6Version string
	SvelteVersion, SveltePluginVersion, SvelteCheckVersion          string
	SvelteKitVersion, SvelteAdapterStaticVersion                    string
	Kit                                                             string // the design kit, for the web stack
	KitVersion                                                      string // its CSS framework's (KitVersions)
	Bin                                                             string // anetos build's binary (BinaryName)
	Image                                                           string // the name in lower case, for Docker and platforms
	// GoMinor is the Go release of go.mod's go line ("1.26"), for the
	// Dockerfile's golang image.
	GoMinor string
	// Replace paths, quoted for go.mod when needed.
	ReplaceCore, ReplaceCLI, ReplaceDriver string
	// ReplaceOthers are the checkout's other modules (drivers and
	// plugins the project may add): module path → replace path.
	ReplaceOthers []Replacement
}

// goMinor is the Go release new projects need: go.mod.tmpl's go line.
const goMinor = "1.26"

// Replacement is a replace directive of a project's go.mod.
type Replacement struct{ Path, Dir string }

// dbEnvProd is the production settings' database lines.
const dbEnvProd = `[[define "db-env-prod"]]
[[- if eq .DB "sqlite" -]]
DB_DRIVER=sqlite
# The database file is DB_NAME, which the Dockerfile and the systemd
# unit set, in the data directory (keep it on a volume or disk).
[[- else if eq .DB "postgres" -]]
DB_DRIVER=postgres
# The connection string (DB_URL), or DB_HOST, DB_PORT, DB_NAME,
# DB_USER and DB_PASSWORD (TLS on and verified unless the host is
# local; DB_TLS, DB_TLS_CA). verify-full checks the server's certificate:
# add sslrootcert=/path/ca.pem for a provider's own CA.
DB_URL=postgres://[[.DBName]]:password@db.example.com:5432/[[.DBName]]?sslmode=verify-full
[[- else -]]
DB_DRIVER=mysql
# The connection string (DB_URL, the driver's DSN), or DB_HOST, DB_PORT,
# DB_NAME, DB_USER and DB_PASSWORD (TLS on and verified unless
# the host is local; DB_TLS, DB_TLS_CA).
DB_URL=[[.DBName]]:password@tcp(db.example.com:3306)/[[.DBName]]?tls=true
DB_SEARCH_LANGUAGE=simple
[[- end]]
[[- end]]`

const dbEnv = `[[define "db-env"]]
[[- if eq .DB "sqlite" -]]
DB_DRIVER=sqlite
DB_NAME=database/app.db
[[- else if eq .DB "postgres" -]]
DB_DRIVER=postgres
DB_HOST=127.0.0.1
DB_PORT=5432
DB_NAME=[[.DBName]]
DB_USER=postgres
DB_PASSWORD=
[[- else -]]
DB_DRIVER=mysql
DB_HOST=127.0.0.1
DB_PORT=3306
DB_NAME=[[.DBName]]
DB_USER=root
DB_PASSWORD=
[[- end]]

# Full-text search (Search in queries, t.SearchIndex in migrations)
[[- if eq .DB "mysql"]]: MySQL matches
# words as written (simple), and has no BM25 ranking
DB_SEARCH_LANGUAGE=simple
DB_SEARCH_RANKING=default
[[- else]]: simple
# (default) matches words as written, in any language; english also
# matches their other forms (run, running)[[if eq .DB "postgres"]], as do PostgreSQL's other
# text search configurations (german, french…)[[end]]. Changing it needs
# go run . search:reindex
DB_SEARCH_LANGUAGE=simple
# default, or bm25[[if eq .DB "postgres"]] (needs PostgreSQL 17+ with the pg_textsearch extension)[[end]]
DB_SEARCH_RANKING=default
[[- end]]
[[end]]`

// Create writes the project's files. The directory must not exist, or be
// empty. It returns the files written, relative to the directory.
func Create(p Project) ([]string, error) {
	abs, err := filepath.Abs(p.Dir)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(abs)
	if !nameRe.MatchString(name) {
		return nil, fmt.Errorf("anetos new: the directory's name %q is used as the app's name; use letters, digits, - and _ (starting with a letter)", name)
	}
	if p.Module == "" {
		p.Module = name
	}
	if err := module.CheckImportPath(p.Module); err != nil {
		return nil, fmt.Errorf("anetos new: %w; pass a valid --module", err)
	}
	if first, _, _ := strings.Cut(p.Module, "/"); !strings.Contains(first, ".") && isStd(first) {
		return nil, fmt.Errorf("anetos new: the module path %q clashes with the standard library's %s package; pass --module=example.com/%s", p.Module, first, p.Module)
	}
	switch p.DB {
	case "sqlite", "postgres", "mysql":
	default:
		return nil, fmt.Errorf("anetos new: --db must be one of %s", strings.Join(Databases, ", "))
	}
	inertia := slices.Contains(InertiaStacks, p.Stack)
	switch {
	case p.Stack == "":
		p.Stack = "web"
	case p.Stack == "web", p.Stack == "api", inertia:
	default:
		return nil, fmt.Errorf("anetos new: --stack must be one of %s", strings.Join(Stacks, ", "))
	}
	switch {
	case p.Stack == "api" && p.CSS != "" && p.Frontend == "":
		return nil, errors.New("anetos new: --css styles pages: an api project has none, but its single-page app has (--frontend)")
	case p.Stack == "api" && p.Frontend == "":
	case p.CSS == "":
		p.CSS = "anetos"
	case slices.Contains(Kits, p.CSS):
	default:
		return nil, fmt.Errorf("anetos new: --css must be one of %s", strings.Join(Kits, ", "))
	}
	switch {
	case p.Vite == "":
	case inertia:
		return nil, fmt.Errorf("anetos new: --stack=%s has a frontend that Vite builds already: leave out --vite", p.Stack)
	case !slices.Contains(Languages, p.Vite):
		return nil, fmt.Errorf("anetos new: --vite must be one of %s", strings.Join(Languages, ", "))
	}
	switch {
	case p.Frontend == "":
	case p.Stack != "api":
		return nil, fmt.Errorf("anetos new: --frontend is the single-page app of an api project (--stack=api); --stack=%s has its pages", p.Stack)
	case p.Vite != "":
		return nil, errors.New("anetos new: --frontend and --vite are two kinds of single-page app: pick one")
	case !slices.Contains(SPAFrameworks, p.Frontend):
		return nil, fmt.Errorf("anetos new: --frontend must be one of %s", strings.Join(SPAFrameworks, ", "))
	}
	if entries, err := os.ReadDir(p.Dir); err == nil && len(entries) > 0 {
		return nil, fmt.Errorf("anetos new: %s exists and isn't empty", p.Dir)
	}
	if p.Replace != "" {
		abs, err := filepath.Abs(p.Replace)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(filepath.Join(abs, "go.mod")); err != nil {
			return nil, fmt.Errorf("anetos new: --replace %s: no Anetos checkout there (%w)", p.Replace, err)
		}
		p.Replace = filepath.ToSlash(abs)
	}
	data := projectData{
		Name: name, Title: title(name), Module: p.Module, DB: p.DB,
		Key: appkey.Generate(), Replace: p.Replace, DBName: naming.Snake(identifier(name)),
		GoMinor: goMinor, Bin: BinaryName(p.Module), Image: strings.ToLower(name),
		Stack: p.Stack, Web: p.Stack == "web" || inertia, API: p.Stack == "api", Kit: p.CSS,
		Inertia: inertia, ViteVersion: ViteVersion, TypeScriptVersion: TypeScriptVersion,
		InertiaVersion: InertiaVersion, ReactVersion: ReactVersion, ReactTypesVersion: ReactTypesVersion,
		ReactPluginVersion: ReactPluginVersion, VueVersion: VueVersion, VuePluginVersion: VuePluginVersion,
		VueTscVersion: VueTscVersion, TypeScript6Version: TypeScript6Version, SvelteVersion: SvelteVersion,
		SveltePluginVersion: SveltePluginVersion, SvelteCheckVersion: SvelteCheckVersion,
	}
	if inertia {
		s := inertiaStacks[p.Stack]
		data.Framework, data.FrameworkName, data.Ext, data.Entry = p.Stack, s.name, s.ext, s.entry
	}
	if p.Replace != "" {
		data.ReplaceCore = modfile.AutoQuote(p.Replace)
		data.ReplaceCLI = modfile.AutoQuote(p.Replace + "/cli")
		data.ReplaceDriver = modfile.AutoQuote(p.Replace + "/drivers/" + p.DB)
		others, err := checkoutModules(p.Replace)
		if err != nil {
			return nil, err
		}
		for _, o := range others {
			if o.Path != "anetos.dev/anetos/drivers/"+p.DB {
				data.ReplaceOthers = append(data.ReplaceOthers, Replacement{o.Path, modfile.AutoQuote(o.Dir)})
			}
		}
	}
	// Render everything first, so a template error writes nothing.
	type file struct {
		rel     string
		content []byte
		mode    os.FileMode
	}
	var files []file
	err = walkStack(p.Stack, func(src, rel string) error {
		if inertia && isFrontUI(p.Stack, rel) {
			return nil // the kit's: renderFrontKit's
		}
		switch rel {
		case "env":
			rel = ".env"
		case "env.example":
			rel = ".env.example"
		case "env.testing":
			if p.DB == "sqlite" {
				return nil // tests use an in-memory database
			}
			rel = ".env.testing"
		case "gitignore":
			rel = ".gitignore"
		case "dockerignore":
			rel = ".dockerignore"
		case "deploy/app.service":
			rel = "deploy/" + name + ".service"
		}
		out, err := render(src, dbEnv+dbEnvProd, data)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if rel == ".env" {
			mode = 0o600 // holds APP_KEY
		}
		files = append(files, file{rel, out, mode})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if inertia {
		// The kit's components and stylesheet (theme.css, which the
		// frontend's entry imports), recorded for css:use; the Dockerfile
		// builds the frontend in a Node stage.
		kit, err := renderFrontKit(data)
		if err != nil {
			return nil, err
		}
		for _, f := range kit {
			files = append(files, file{f.Rel, f.Content, 0o644})
		}
		rec := newKitRecord(p.CSS, kit).fileAt(FrontKitRecordFile)
		files = append(files, file{rec.Rel, rec.Content, 0o644})
		for i, f := range files {
			if f.rel == "Dockerfile" {
				out, ok := patchDockerfileVite(f.content, "public/build")
				if !ok {
					return nil, errors.New("scaffold: the Dockerfile's Node stage didn't apply")
				}
				files[i].content = out
			}
		}
	}
	if p.Stack == "web" {
		kit, err := renderKit(p.CSS, data)
		if err != nil {
			return nil, err
		}
		for _, f := range kit {
			files = append(files, file{f.Rel, f.Content, 0o644})
		}
		rec := newKitRecord(p.CSS, kit).file()
		files = append(files, file{rec.Rel, rec.Content, 0o644})
	}
	if len(p.Agents) > 0 {
		agentFiles, err := RenderAgentFiles(AgentProject{Name: name, Module: p.Module, Stack: p.Stack, DB: p.DB, Kit: p.CSS, HasUI: p.Stack == "web", Frontend: p.Vite != "" || p.Frontend != "" || inertia, Framework: data.Framework, SPA: p.Frontend}, p.Agents)
		if err != nil {
			return nil, err
		}
		for _, f := range agentFiles {
			files = append(files, file{f.Rel, f.Content, 0o644})
		}
	}
	slices.SortFunc(files, func(a, b file) int { return strings.Compare(a.rel, b.rel) })
	_, statErr := os.Stat(abs)
	created := errors.Is(statErr, fs.ErrNotExist)
	var written []string
	for _, f := range files {
		if err := writeNew(filepath.Join(abs, filepath.FromSlash(f.rel)), f.content, f.mode); err != nil {
			if created {
				_ = os.RemoveAll(abs) // don't leave half a project
			}
			return nil, err
		}
		written = append(written, f.rel)
	}
	if p.Vite != "" || p.Frontend != "" {
		var res ViteResult
		if p.Frontend != "" {
			res, err = AddSPA(abs, p.Frontend, p.CSS)
		} else {
			res, err = AddVite(abs, p.Vite)
		}
		if err == nil && len(res.Manual) > 0 {
			err = fmt.Errorf("anetos new: the frontend's wiring failed: %s", strings.Join(res.Manual, "; "))
		}
		if err != nil {
			if created {
				_ = os.RemoveAll(abs)
			}
			return nil, err
		}
		written = append(written, res.Created...)
		slices.Sort(written)
	}
	return written, nil
}

// KitFile is a file of a design kit, relative to the project.
type KitFile struct {
	Rel     string
	Content []byte
}

// renderKit renders a design kit's files: templates/kits/common's and
// the kit's own.
func renderKit(kit string, data projectData) ([]KitFile, error) {
	if !slices.Contains(Kits, kit) {
		return nil, fmt.Errorf("scaffold: no CSS framework %q (choose from %s)", kit, strings.Join(Kits, ", "))
	}
	data.KitVersion = KitVersions[kit]
	var files []KitFile
	for _, root := range []string{"templates/kits/common", "templates/kits/" + kit} {
		err := fs.WalkDir(templates, root, func(src string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel := strings.TrimPrefix(src, root+"/")
			if !strings.HasSuffix(src, ".tmpl") {
				// A CSS framework's own files, as they are released.
				out, err := fs.ReadFile(templates, src)
				if err != nil {
					return err
				}
				files = append(files, KitFile{rel, out})
				return nil
			}
			out, err := render(src, "", data)
			if err != nil {
				return err
			}
			files = append(files, KitFile{strings.TrimSuffix(rel, ".tmpl"), out})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// HasUI reports whether the project in root has a views/ui package (a
// CSS framework's components, ui.go among them), which the pages
// make:auth and make:crud write call.
func HasUI(root string) bool {
	_, err := os.Stat(filepath.Join(root, "views", "ui", "ui.go"))
	return err == nil
}

// ErrNoUI is make:crud's and make:auth's error in a web project without
// views/ui, whose components their pages call.
var ErrNoUI = errors.New("the project has no views/ui, whose components the pages call: go tool anetos css:use <css framework> --force writes one")

// walkStack calls fn for each template of a stack's layers, with its
// path in the embedded files and the path it writes (relative to the
// project, without .tmpl).
func walkStack(stack string, fn func(src, rel string) error) error {
	for _, layer := range stackLayers[stack] {
		root := "templates/new/" + layer
		err := fs.WalkDir(templates, root, func(src string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			return fn(src, strings.TrimSuffix(strings.TrimPrefix(src, root+"/"), ".tmpl"))
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// render executes a template (with [[ ]] delimiters) and formats Go
// output.
func render(src, extra string, data any) ([]byte, error) {
	text, err := fs.ReadFile(templates, src)
	if err != nil {
		return nil, err
	}
	t := template.New(path.Base(src)).Delims("[[", "]]")
	if extra != "" {
		if t, err = t.Parse(extra); err != nil {
			return nil, err
		}
	}
	if t, err = t.Parse(string(text)); err != nil {
		return nil, fmt.Errorf("scaffold: %s: %w", src, err)
	}
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return nil, fmt.Errorf("scaffold: %s: %w", src, err)
	}
	if strings.HasSuffix(src, ".go.tmpl") {
		out, err := format.Source(b.Bytes())
		if err != nil {
			return nil, fmt.Errorf("scaffold: %s: %w", src, err)
		}
		return out, nil
	}
	return b.Bytes(), nil
}

// writeNew writes a file that must not exist yet.
func writeNew(path string, content []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s already exists", path)
		}
		return err
	}
	_, err = f.Write(content)
	return errors.Join(err, f.Close())
}

// title turns "my-blog" into "My Blog".
func title(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == '.' || r == ' ' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// identifier turns a name into CamelCase words: "blog-post" → "BlogPost",
// "blog_post" → "BlogPost", "blogPost" → "BlogPost".
func identifier(name string) string {
	var b strings.Builder
	up := true
	for _, r := range name {
		switch {
		case r == '-' || r == '_' || r == ' ' || r == '.':
			up = true
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if up {
				r = unicode.ToUpper(r)
				up = false
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isStd reports whether name is a standard library package (as far as the
// Go installation this tool was built with can tell).
func isStd(name string) bool {
	pkg, err := build.Default.Import(name, "", build.FindOnly)
	return err == nil && pkg.Goroot
}

// checkoutModules returns the admin, driver and plugin modules of an
// Anetos checkout, so that a --replace project can go get them (and
// anetos add them) from it.
func checkoutModules(checkout string) ([]Replacement, error) {
	var mods []Replacement
	for _, pattern := range []string{"admin", "drivers/*", "plugins/*"} {
		files, err := filepath.Glob(filepath.Join(checkout, filepath.FromSlash(pattern), "go.mod"))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			if path := modfile.ModulePath(b); path != "" {
				mods = append(mods, Replacement{path, filepath.ToSlash(filepath.Dir(f))})
			}
		}
	}
	return mods, nil
}

// BinaryName is go build's name for a module's binary, which anetos
// build writes to bin/: the path's last element, or the one before a
// major version suffix (example.com/blog/v2: blog).
func BinaryName(module string) string {
	name := path.Base(module)
	if len(name) > 1 && name[0] == 'v' && strings.Trim(name[1:], "0123456789") == "" {
		if dir := path.Dir(module); dir != "." && dir != "/" {
			name = path.Base(dir)
		}
	}
	if name == "" || name == "." || name == "/" {
		name = "app"
	}
	return name
}
