// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// An API project with a React SPA (design D391–D396): anetos new
// --frontend=react, make:auth and make:crud write its pages, which the
// type check accepts and the binary embeds; vite:install --frontend
// after make:auth writes the account pages too.
func TestNewAPIProjectReactSPA(t *testing.T) {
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
	code, out, errOut := runCmd(t, "new", dir, "--stack=api", "--frontend=react", "--replace", repo)
	if code != 0 || !strings.Contains(out, "go run . types") || !strings.Contains(out, "npm install (frontend/)") {
		t.Fatalf("new --stack=api --frontend=react: %d\n%s\n%s", code, out, errOut)
	}
	if msgs := read(t, filepath.Join(dir, "frontend", "src", "types", "messages", "en.json")); !strings.Contains(msgs, `"home.welcome": "Welcome to {app}"`) {
		t.Errorf("en.json:\n%s", msgs)
	}
	if main := read(t, filepath.Join(dir, "main.go")); !strings.Contains(main, "tr, err := i18n.New(app, locales.FS)") || !strings.Contains(main, "Messages: tr}") {
		t.Errorf("main.go:\n%s", main)
	}
	goIn(dir, "test", "./...") // without the build: the SPA's page says so
	t.Chdir(dir)
	code, out, errOut = runCmd(t, "make:auth")
	if code != 0 || !strings.Contains(out, "The SPA has its account pages") || strings.Contains(out, "by hand") {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	code, out, errOut = runCmd(t, "make:crud", "Task", "title:string", "notes:text:optional", "points:int", "weight:float:optional",
		"done:bool", "due:date:optional", "owner:email:optional")
	if code != 0 || !strings.Contains(out, "The SPA has the pages") || strings.Contains(out, "by hand") || !strings.Contains(out, "Updated the frontend's types") {
		t.Fatalf("make:crud: %d\n%s\n%s", code, out, errOut)
	}
	// Models with few kinds of fields: their pages import only what they
	// use (the type check refuses unused names); a name of two words.
	for _, args := range [][]string{{"Tag", "name:string"}, {"Note", "body:text", "done:bool"}, {"ShoppingItem", "name:string", "count:int"}} {
		if code, out, errOut := runCmd(t, append([]string{"make:crud"}, args...)...); code != 0 || strings.Contains(out, "by hand") {
			t.Fatalf("make:crud %v: %d\n%s\n%s", args, code, out, errOut)
		}
	}
	routes := read(t, filepath.Join(dir, "frontend", "src", "routes.tsx"))
	for _, want := range []string{"<GuestOnly><Login /></GuestOnly>", "{ path: 'tasks/:id/edit', element: <TasksForm /> },",
		"{ path: 'shopping-items', element: <ShoppingItemsIndex /> },", "import ShoppingItemsShow from './pages/ShoppingItems/Show'"} {
		if !strings.Contains(routes, want) {
			t.Errorf("routes.tsx lacks %q:\n%s", want, routes)
		}
	}
	if layout := read(t, filepath.Join(dir, "frontend", "src", "Layout.tsx")); !strings.Contains(layout, "<AccountMenu />") ||
		!strings.Contains(layout, `<NavLink to="/shopping-items" label={t('shopping_items.title')} />`) {
		t.Errorf("Layout.tsx:\n%s", layout)
	}
	goIn(dir, "vet", "./...")
	goIn(dir, "test", "./...")
	if code, out, errOut := runCmd(t, "build", "-o", "bin/shop"); code != 0 { // tsc checks every page
		t.Fatalf("build: %d\n%s\n%s", code, out, errOut)
	}
	writeFiles(t, filepath.Join(dir, "public"), map[string]string{"embed_test.go": spaEmbedTest})
	goIn(dir, "test", "./public")
	// Another locale's catalog: its messages, a loader, its name.
	writeFiles(t, filepath.Join(dir, "locales", "bn"), map[string]string{"spa.yaml": "nav:\n  home: \"হোম\"\nformat:\n  language: \"বাংলা\"\n"})
	goIn(dir, "run", ".", "types")
	if ts := read(t, filepath.Join(dir, "frontend", "src", "types", "messages.ts")); !strings.Contains(ts, "export const locales = ['en', 'bn'] as const") ||
		!strings.Contains(ts, "'bn': 'বাংলা',") {
		t.Errorf("messages.ts:\n%s", ts)
	}
	if bn := read(t, filepath.Join(dir, "frontend", "src", "types", "messages", "bn.json")); !strings.Contains(bn, `"nav.home": "হোম"`) || !strings.Contains(bn, `"tasks.title": "Tasks"`) {
		t.Errorf("bn.json:\n%s", bn)
	}

	// vite:install --frontend after make:auth: the account pages.
	authDir := filepath.Join(t.TempDir(), "accounts")
	if code, out, errOut := runCmd(t, "new", authDir, "--stack=api", "--replace", repo); code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(authDir)
	if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	code, out, errOut = runCmd(t, "vite:install", "--frontend=react")
	if code != 0 || !strings.Contains(out, "created frontend/src/pages/Auth/Login.tsx") || !strings.Contains(out, "updated main.go") ||
		strings.Contains(out, "Add by hand") {
		t.Fatalf("vite:install --frontend=react: %d\n%s\n%s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, "build", "-o", "bin/accounts"); code != 0 {
		t.Fatalf("build: %d\n%s\n%s", code, out, errOut)
	}
}

// An API project with a Vue SPA (design D398, D399): anetos new
// --frontend=vue, make:auth and make:crud write its pages, which vue-tsc
// accepts and the binary embeds; vite:install --frontend=vue after
// make:auth writes the account pages too.
func TestNewAPIProjectVueSPA(t *testing.T) {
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
	code, out, errOut := runCmd(t, "new", dir, "--stack=api", "--frontend=vue", "--replace", repo)
	if code != 0 || !strings.Contains(out, "npm install (frontend/)") {
		t.Fatalf("new --stack=api --frontend=vue: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(dir)
	code, out, errOut = runCmd(t, "make:auth")
	if code != 0 || !strings.Contains(out, "their routes (frontend/src/router.ts)") || strings.Contains(out, "by hand") {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	code, out, errOut = runCmd(t, "make:crud", "Task", "title:string", "notes:text:optional", "points:int", "weight:float:optional",
		"done:bool", "due:date:optional", "owner:email:optional")
	if code != 0 || !strings.Contains(out, "The SPA has the pages") || strings.Contains(out, "by hand") {
		t.Fatalf("make:crud: %d\n%s\n%s", code, out, errOut)
	}
	for _, args := range [][]string{{"Tag", "name:string"}, {"Note", "body:text", "done:bool"}, {"ShoppingItem", "name:string", "count:int"}} {
		if code, out, errOut := runCmd(t, append([]string{"make:crud"}, args...)...); code != 0 || strings.Contains(out, "by hand") {
			t.Fatalf("make:crud %v: %d\n%s\n%s", args, code, out, errOut)
		}
	}
	router := read(t, filepath.Join(dir, "frontend", "src", "router.ts"))
	for _, want := range []string{"{ path: 'login', component: Login, meta: { guest: true } },", "{ path: 'tasks/:id/edit', component: TasksForm },",
		"{ path: 'shopping-items', component: ShoppingItemsIndex },", "import ShoppingItemsShow from './pages/ShoppingItems/Show.vue'"} {
		if !strings.Contains(router, want) {
			t.Errorf("router.ts lacks %q:\n%s", want, router)
		}
	}
	if layout := read(t, filepath.Join(dir, "frontend", "src", "Layout.vue")); !strings.Contains(layout, "<AccountMenu />") ||
		!strings.Contains(layout, `<NavLink to="/shopping-items" :label="t('shopping_items.title')" />`) {
		t.Errorf("Layout.vue:\n%s", layout)
	}
	goIn(dir, "vet", "./...")
	goIn(dir, "test", "./...")
	if code, out, errOut := runCmd(t, "build", "-o", "bin/shop"); code != 0 { // vue-tsc checks every page
		t.Fatalf("build: %d\n%s\n%s", code, out, errOut)
	}
	writeFiles(t, filepath.Join(dir, "public"), map[string]string{"embed_test.go": spaEmbedTest})
	goIn(dir, "test", "./public")

	// vite:install --frontend after make:auth: the account pages.
	authDir := filepath.Join(t.TempDir(), "accounts")
	if code, out, errOut := runCmd(t, "new", authDir, "--stack=api", "--replace", repo); code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(authDir)
	if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	code, out, errOut = runCmd(t, "vite:install", "--frontend=vue")
	if code != 0 || !strings.Contains(out, "created frontend/src/pages/Auth/Login.vue") || !strings.Contains(out, "updated main.go") ||
		strings.Contains(out, "Add by hand") {
		t.Fatalf("vite:install --frontend=vue: %d\n%s\n%s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, "build", "-o", "bin/accounts"); code != 0 {
		t.Fatalf("build: %d\n%s\n%s", code, out, errOut)
	}
}

// A new API project's Svelte SPA, make:auth's and make:crud's pages in
// it (SvelteKit's folders), built: svelte-check checks every page.
func TestNewAPIProjectSvelteSPA(t *testing.T) {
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
	code, out, errOut := runCmd(t, "new", dir, "--stack=api", "--frontend=svelte", "--replace", repo)
	if code != 0 || !strings.Contains(out, "npm install (frontend/)") {
		t.Fatalf("new --stack=api --frontend=svelte: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(dir)
	code, out, errOut = runCmd(t, "make:auth")
	if code != 0 || !strings.Contains(out, "their guards ((user)/+layout.ts, (guest)/+layout.ts)") || strings.Contains(out, "by hand") {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	code, out, errOut = runCmd(t, "make:crud", "Task", "title:string", "notes:text:optional", "points:int", "weight:float:optional",
		"done:bool", "due:date:optional", "owner:email:optional")
	if code != 0 || !strings.Contains(out, "(frontend/src/routes/tasks) and a link") || strings.Contains(out, "by hand") {
		t.Fatalf("make:crud: %d\n%s\n%s", code, out, errOut)
	}
	for _, args := range [][]string{{"Tag", "name:string"}, {"Note", "body:text", "done:bool"}, {"ShoppingItem", "name:string", "count:int"}} {
		if code, out, errOut := runCmd(t, append([]string{"make:crud"}, args...)...); code != 0 || strings.Contains(out, "by hand") {
			t.Fatalf("make:crud %v: %d\n%s\n%s", args, code, out, errOut)
		}
	}
	routes := filepath.Join(dir, "frontend", "src", "routes")
	for _, f := range []string{"(guest)/login/+page.svelte", "(user)/account/two-factor/+page.ts", "tasks/[id]/edit/+page.svelte", "shopping-items/new/+page.svelte"} {
		if _, err := os.Stat(filepath.Join(routes, f)); err != nil {
			t.Error(err)
		}
	}
	if layout := read(t, filepath.Join(routes, "+layout.svelte")); !strings.Contains(layout, "<AccountMenu />") ||
		!strings.Contains(layout, `<NavLink to="/shopping-items" label={t('shopping_items.title')} />`) {
		t.Errorf("+layout.svelte:\n%s", layout)
	}
	goIn(dir, "vet", "./...")
	goIn(dir, "test", "./...")
	if code, out, errOut := runCmd(t, "build", "-o", "bin/shop"); code != 0 { // svelte-check checks every page
		t.Fatalf("build: %d\n%s\n%s", code, out, errOut)
	}
	writeFiles(t, filepath.Join(dir, "public"), map[string]string{"embed_test.go": svelteKitEmbedTest})
	goIn(dir, "test", "./public")

	// vite:install --frontend after make:auth: the account pages.
	authDir := filepath.Join(t.TempDir(), "accounts")
	if code, out, errOut := runCmd(t, "new", authDir, "--stack=api", "--replace", repo); code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(authDir)
	if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	code, out, errOut = runCmd(t, "vite:install", "--frontend=svelte")
	if code != 0 || !strings.Contains(out, "created frontend/src/routes/(guest)/login/+page.svelte") || !strings.Contains(out, "updated main.go") ||
		strings.Contains(out, "Add by hand") {
		t.Fatalf("vite:install --frontend=svelte: %d\n%s\n%s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, "build", "-o", "bin/accounts"); code != 0 {
		t.Fatalf("build: %d\n%s\n%s", code, out, errOut)
	}
}

// svelteKitEmbedTest checks that public.Files has every file SvelteKit
// wrote into public/spa (go:embed leaves out names starting with _ or
// .), and that index.html loads them from /app.
const svelteKitEmbedTest = `package public

import (
	"io/fs"
	"os"
	"strings"
	"testing"
)

func TestEmbedsSPA(t *testing.T) {
	b, err := fs.ReadFile(Files, "spa/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "\"/app/immutable/") {
		t.Errorf("index.html:\n%s", b)
	}
	n := 0
	err = fs.WalkDir(os.DirFS("."), "spa", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n++
		if _, err := fs.Stat(Files, p); err != nil {
			t.Errorf("not embedded: %v", err)
		}
		return nil
	})
	if err != nil || n < 10 {
		t.Fatalf("%d files: %v", n, err)
	}
}
`

// With the databases of ANETOS_TEST_STACK_POSTGRES_URL and
// ANETOS_TEST_STACK_MYSQL_URL (CI's frontend job has them), which it
// empties, an API project with a React SPA, make:auth and make:crud
// passes its tests on PostgreSQL and MySQL (design D415): the SPA's
// session login and the endpoints its pages call. The Go side is the
// same for the three SPAs; the tests don't need the SPA's build.
func TestNewAPIProjectSPAServerDatabases(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds projects")
	}
	if os.Getenv("ANETOS_TEST_NODE") != "1" {
		t.Skip("set ANETOS_TEST_NODE=1: CI's frontend job, which has the databases")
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
			dir := filepath.Join(t.TempDir(), "notes")
			if code, out, errOut := runCmd(t, "new", dir, "--stack=api", "--frontend=react", "--db="+d.name, "--skip-install", "--replace", repo); code != 0 {
				t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
			}
			t.Chdir(dir)
			if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
				t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
			}
			if code, out, errOut := runCmd(t, "make:crud", "Note", "title:string:unique", "body:text", "pinned:bool",
				"rank:int", "score:float", "due_on:date:optional"); code != 0 {
				t.Fatalf("make:crud: %d\n%s\n%s", code, out, errOut)
			}
			// The database is the test's: emptied first. The environment's
			// DB_URL wins over .env and .env.testing.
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
