// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"anetos.dev/anetos/cli/internal/scaffold"
)

// A react, vue or svelte project switches its kit (design D411): the
// components, theme.css, the packages and Vite's plugin; a changed file
// stops it without --force.
func TestCSSUseInertia(t *testing.T) {
	for _, stack := range scaffold.InertiaStacks {
		t.Run(stack, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "shop")
			if _, err := scaffold.Create(scaffold.Project{Dir: dir, DB: "sqlite", Stack: stack}); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			if code, out, errOut := runCmd(t, "css:use"); code != 0 || !strings.HasPrefix(out, "anetos (written by anetos") {
				t.Errorf("css:use: %d %s %s", code, out, errOut)
			}
			pkg := filepath.Join(dir, "frontend", "package.json")
			vite := filepath.Join(dir, "frontend", "vite.config.ts")
			code, out, errOut := runCmd(t, "css:use", "pico", "--skip-install")
			if code != 0 || !strings.Contains(out, "wrote frontend/src/theme.css") || !strings.Contains(out, "uses Pico CSS") ||
				!strings.Contains(read(t, pkg), `"@picocss/pico": "^`+scaffold.KitVersions["pico"]+`"`) ||
				!strings.Contains(read(t, filepath.Join(dir, "frontend", "src", "theme.css")), "@import '@picocss/pico/css/pico.min.css';") {
				t.Errorf("css:use pico: %d %s %s", code, out, errOut)
			}
			if code, out, errOut := runCmd(t, "css:use", "tailwind", "--skip-install"); code != 0 ||
				!strings.Contains(read(t, vite), "import tailwindcss from '@tailwindcss/vite'\n") || !strings.Contains(read(t, vite), "tailwindcss(), ") ||
				strings.Contains(read(t, pkg), "@picocss/pico") || !strings.Contains(read(t, pkg), `"@tailwindcss/vite": "^`) {
				t.Errorf("css:use tailwind: %d %s %s\n%s", code, out, errOut, read(t, vite))
			}
			theme := filepath.Join(dir, "frontend", "src", "theme.css")
			if err := os.WriteFile(theme, []byte(read(t, theme)+"\n/* mine */\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if code, _, errOut := runCmd(t, "css:use", "anetos", "--skip-install"); code != 1 || !strings.Contains(errOut, "frontend/src/theme.css") {
				t.Errorf("css:use anetos over a changed theme.css: %d %s", code, errOut)
			}
			if code, out, errOut := runCmd(t, "css:use", "anetos", "--force", "--skip-install"); code != 0 || !strings.Contains(out, "theme.css (it had changed)") ||
				strings.Contains(read(t, vite), "tailwind") || strings.Contains(read(t, pkg), "tailwind") {
				t.Errorf("css:use anetos --force: %d %s %s", code, out, errOut)
			}
		})
	}
}

func TestInstallStepsInertia(t *testing.T) {
	for _, stack := range scaffold.InertiaStacks {
		steps := installSteps("sqlite", stack, true, true)
		if !slices.Equal(steps[len(steps)-1], []string{"run", ".", "types"}) {
			t.Errorf("%s: %q", stack, steps)
		}
		for _, s := range steps {
			if slices.Equal(s, []string{"run", ".", "openapi"}) {
				t.Errorf("%s: %q", stack, steps)
			}
		}
	}
}

// With Node (ANETOS_TEST_NODE=1, as make test-frontend and CI's frontend job set), for
// each Inertia stack: anetos new --stack=react (vue, svelte) installs the frontend's packages and writes its
// types; make:auth and make:crud add their pages and update the types;
// the project passes its tests, and anetos build type-checks the pages
// and builds them into public/build, which the binary embeds. A renamed
// route fails the type check (design D370–D376).
func TestNewProjectInertia(t *testing.T) {
	for _, stack := range scaffold.InertiaStacks {
		t.Run(stack, func(t *testing.T) { testNewProjectInertia(t, stack) })
	}
}

func testNewProjectInertia(t *testing.T, stack string) {
	if testing.Short() {
		t.Skip("creates and builds projects")
	}
	if os.Getenv("ANETOS_TEST_NODE") != "1" {
		t.Skip("set ANETOS_TEST_NODE=1 to install the frontend's packages with npm and build them with Vite")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	goIn := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	dir := filepath.Join(t.TempDir(), "shop")
	code, out, errOut := runCmd(t, "new", dir, "--stack="+stack, "--replace", repo)
	if code != 0 || !strings.Contains(out, "go run . types") || !strings.Contains(out, "npm install (frontend/)") {
		t.Fatalf("new --stack=%s: %d\n%s\n%s", stack, code, out, errOut)
	}
	layout := scaffold.InertiaLayout(stack)
	ext := filepath.Ext(layout)
	if pages := read(t, filepath.Join(dir, "frontend", "src", "types", "pages.ts")); !strings.Contains(pages, "'Home': HomeProps") {
		t.Errorf("pages.ts:\n%s", pages)
	}
	if routes := read(t, filepath.Join(dir, "frontend", "src", "types", "routes.ts")); !strings.Contains(routes, "'home': '/'") {
		t.Errorf("routes.ts:\n%s", routes)
	}
	goIn(dir, "test", "./...") // without the build: the tags are a comment
	t.Chdir(dir)
	code, out, errOut = runCmd(t, "make:auth")
	if code != 0 || !strings.Contains(out, "updated "+layout) || !strings.Contains(out, "updated app/handlers/pages.go") ||
		!strings.Contains(out, "Updated the frontend's types") || strings.Contains(out, "isn't a new project's") {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	code, out, errOut = runCmd(t, "make:crud", "Task", "title:string", "notes:text:optional", "points:int", "weight:float:optional",
		"done:bool", "due:date:optional", "owner:email:optional")
	if code != 0 || !strings.Contains(out, "updated "+layout+": the nav links to /tasks") || !strings.Contains(out, "Updated the frontend's types") {
		t.Fatalf("make:crud: %d\n%s\n%s", code, out, errOut)
	}
	// Models with few kinds of fields: their pages import only what they
	// use (the type check refuses unused names).
	for _, args := range [][]string{{"Tag", "name:string"}, {"Note", "body:text", "done:bool"}} {
		if code, out, errOut := runCmd(t, append([]string{"make:crud"}, args...)...); code != 0 {
			t.Fatalf("make:crud %v: %d\n%s\n%s", args, code, out, errOut)
		}
	}
	if pages := read(t, filepath.Join(dir, "frontend", "src", "types", "pages.ts")); !strings.Contains(pages, "'Tasks/Index': TasksIndexProps") ||
		!strings.Contains(pages, "'Auth/Login': SocialProps") {
		t.Errorf("pages.ts:\n%s", pages)
	}
	goIn(dir, "vet", "./...")
	goIn(dir, "test", "./...")
	if code, out, errOut := runCmd(t, "build", "-o", "bin/shop"); code != 0 { // tsc (vue-tsc) checks every page
		t.Fatalf("build: %d\n%s\n%s", code, out, errOut)
	}
	entry := map[string]string{".tsx": "src/app.tsx", ".vue": "src/app.ts", ".svelte": "src/app.ts"}[ext]
	if manifest := read(t, filepath.Join(dir, "public", "build", "manifest.json")); !strings.Contains(manifest, `"`+entry+`"`) ||
		!strings.Contains(manifest, `"src/pages/Tasks/Index`+ext+`"`) {
		t.Errorf("manifest:\n%s", manifest)
	}
	writeFiles(t, filepath.Join(dir, "public"), map[string]string{"embed_test.go": embedTest})
	goIn(dir, "test", "./public")

	// The pages name routes: renaming one in Go fails the type check.
	routes := filepath.Join(dir, "routes", "tasks.go")
	src := read(t, routes)
	if !strings.Contains(src, `.Name("tasks.index")`) {
		t.Fatalf("routes/tasks.go:\n%s", src)
	}
	writeFiles(t, filepath.Join(dir, "routes"), map[string]string{"tasks.go": strings.Replace(src, `.Name("tasks.index")`, `.Name("tasks.list")`, 1)})
	goIn(dir, "run", ".", "types")
	if code, _, errOut := runCmd(t, "build", "-o", "bin/shop"); code != 1 || !strings.Contains(errOut, "tasks.index") {
		t.Errorf("build with a renamed route: %d\n%s", code, errOut)
	}
}

// With Node and the databases of ANETOS_TEST_STACK_POSTGRES_URL and
// ANETOS_TEST_STACK_MYSQL_URL (CI's frontend job has them), which it
// empties (not the drivers' tests' ANETOS_TEST_*_URL), a react project
// with make:auth and make:crud passes its tests on PostgreSQL and MySQL:
// the generated code is the same for the three Inertia stacks.
func TestNewProjectInertiaServerDatabases(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds projects")
	}
	if os.Getenv("ANETOS_TEST_NODE") != "1" {
		t.Skip("set ANETOS_TEST_NODE=1 to install the frontend's packages with npm")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []struct{ name, env string }{{"postgres", "ANETOS_TEST_STACK_POSTGRES_URL"}, {"mysql", "ANETOS_TEST_STACK_MYSQL_URL"}} {
		t.Run(d.name, func(t *testing.T) {
			url := os.Getenv(d.env)
			if url == "" {
				t.Skip("set " + d.env + " to a database of its own, which the test empties")
			}
			dir := filepath.Join(t.TempDir(), "shop")
			if code, out, errOut := runCmd(t, "new", dir, "--stack=react", "--db="+d.name, "--replace", repo); code != 0 {
				t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
			}
			t.Chdir(dir)
			if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
				t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
			}
			if code, out, errOut := runCmd(t, "make:crud", "Product", "name:string:unique", "price:float", "stock:int",
				"on_sale:bool", "launch_on:date:optional", "notes:text:optional"); code != 0 {
				t.Fatalf("make:crud: %d\n%s\n%s", code, out, errOut)
			}
			// The database is the test's: emptied first (a run before this
			// one left its tables, with other migrations' names). The
			// environment's DB_URL wins over .env and .env.testing.
			for _, args := range [][]string{{"run", ".", "migrate:fresh"}, {"test", "-count=1", "./..."}} {
				cmd := exec.Command("go", args...)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "DB_URL="+url)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("go %s on %s: %v\n%s", strings.Join(args, " "), d.name, err, out)
				}
			}
		})
	}
}
