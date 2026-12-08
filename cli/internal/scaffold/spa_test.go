// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The flag's rules (design D391): an API project's, one kind of SPA, a
// framework of SPAFrameworks.
func TestSPAFrontendRules(t *testing.T) {
	for _, c := range []struct {
		p    Project
		want string
	}{
		{Project{Stack: "web", Frontend: "react"}, "--frontend is the single-page app of an api project"},
		{Project{Stack: "react", Frontend: "react"}, "--stack=react has its pages"},
		{Project{Stack: "api", Vite: "ts", Frontend: "react"}, "pick one"},
		{Project{Stack: "api", Frontend: "angular"}, "--frontend must be one of react"},
	} {
		c.p.Dir, c.p.DB = filepath.Join(t.TempDir(), "a"), "sqlite"
		if _, err := Create(c.p); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v", c.p, err)
		}
	}
	web := filepath.Join(t.TempDir(), "web")
	if _, err := Create(Project{Dir: web, DB: "sqlite"}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddSPA(web, "react"); !errors.Is(err, ErrNotAPI) {
		t.Errorf("AddSPA in a web project: %v", err)
	}
}

// A new API project's React SPA, make:auth's and make:crud's pages in it,
// and, where the app's own edits moved what they look for, what to add
// by hand.
func TestSPAScaffold(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shop")
	files, err := Create(Project{Dir: dir, Module: "example.com/shop", DB: "sqlite", Replace: "../../..", Stack: "api", Frontend: "react", Agents: Agents})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"frontend/src/main.tsx", "frontend/src/routes.tsx", "frontend/src/components/ui.tsx", "frontend/src/theme.css",
		"frontend/src/i18n.tsx", "frontend/src/pages/NotFound.tsx", "locales/en/spa.yaml", "frontend/go.mod", "public/public.go"} {
		if !slices.Contains(files, want) {
			t.Errorf("no %s in %v", want, files)
		}
	}
	if SPAFramework(dir) != "react" {
		t.Fatal("SPAFramework isn't react")
	}
	// The agent files are the ones agent:update would write: none stale.
	if stale := mustStale(t, dir); len(stale) != 0 {
		t.Errorf("stale agent files: %v", stale)
	}
	if a := read(t, filepath.Join(dir, "AGENTS.md")); !strings.Contains(a, "The single-page app in React") || !strings.Contains(a, "**The SPA's pages**") {
		t.Errorf("AGENTS.md:\n%s", a)
	}
	for skill, want := range map[string]string{"anetos-crud": "the SPA's pages", "anetos-auth": "the SPA's account pages"} {
		if s := read(t, filepath.Join(dir, ".agents", "skills", skill, "SKILL.md")); !strings.Contains(s, want) {
			t.Errorf("%s's SKILL.md:\n%s", skill, s)
		}
	}
	if ui := read(t, filepath.Join(dir, "frontend", "src", "components", "ui.tsx")); !strings.Contains(ui, "import { Link } from 'react-router'") ||
		strings.Contains(ui, "PostButton") || strings.Contains(ui, "[[") || !strings.Contains(ui, "<Link to={p.next}") {
		t.Errorf("ui.tsx:\n%s", ui)
	}
	if theme := read(t, filepath.Join(dir, "frontend", "src", "theme.css")); !strings.Contains(theme, "src/main.tsx") {
		t.Errorf("theme.css:\n%.400s", theme)
	}
	if _, err := AddSPA(dir, "react"); !errors.Is(err, ErrHasFrontend) {
		t.Errorf("AddSPA twice: %v", err)
	}
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	// A file of the SPA's pages in the way: make:auth writes nothing,
	// main.go included.
	mainGo := read(t, filepath.Join(dir, "main.go"))
	inTheWay := filepath.Join(dir, "frontend", "src", "auth.tsx")
	if err := os.WriteFile(inTheWay, []byte("// the app's\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := MakeAuth(dir, now); err == nil || !strings.Contains(err.Error(), "frontend/src/auth.tsx exists") {
		t.Errorf("make:auth over auth.tsx: %v", err)
	}
	if read(t, filepath.Join(dir, "main.go")) != mainGo {
		t.Error("make:auth changed main.go before refusing")
	}
	if _, err := os.Stat(filepath.Join(dir, "auth.go")); err == nil {
		t.Error("make:auth wrote auth.go before refusing")
	}
	if err := os.Remove(inTheWay); err != nil {
		t.Fatal(err)
	}
	res, err := MakeAuth(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.SPA != "react" || len(res.SPAManual) != 0 || !slices.Contains(res.Created, "frontend/src/pages/Auth/TwoFactor.tsx") ||
		!slices.Contains(res.Created, "locales/en/spa-auth.yaml") {
		t.Errorf("make:auth: %+v", res)
	}
	main := read(t, filepath.Join(dir, "frontend", "src", "main.tsx"))
	if !strings.Contains(main, "      <AuthProvider>\n        <RouterProvider router={router} />\n      </AuthProvider>\n") ||
		!strings.Contains(main, "import { AuthProvider } from './auth'\n") {
		t.Errorf("main.tsx:\n%s", main)
	}
	// An app's routes.tsx without NotFound's route: the pages are
	// written, the routes are for the app to add.
	routes := filepath.Join(dir, "frontend", "src", "routes.tsx")
	src := read(t, routes)
	if err := os.WriteFile(routes, []byte(strings.Replace(src, "{ path: '*', element: <NotFound /> },", "{ path: '*', element: <Missing /> },", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	cres, err := MakeCrud(dir, "Task", []string{"title:string", "done:bool"}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if cres.SPA != "react" || len(cres.SPAManual) != 1 || !strings.Contains(cres.SPAManual[0], "{ path: 'tasks/:id', element: <TasksShow /> },") ||
		!strings.Contains(cres.SPAManual[0], "import TasksShow from './pages/Tasks/Show'") ||
		!slices.Contains(cres.Created, "frontend/src/pages/Tasks/Index.tsx") || !slices.Contains(cres.Created, "locales/en/tasks.yaml") {
		t.Errorf("make:crud: %+v", cres)
	}
	if layout := read(t, filepath.Join(dir, "frontend", "src", "Layout.tsx")); !strings.Contains(layout,
		"            <NavLink to=\"/\" label={t('nav.home')} />\n            <NavLink to=\"/tasks\" label={t('tasks.title')} />\n") {
		t.Errorf("Layout.tsx:\n%s", layout)
	}
	if index := read(t, filepath.Join(dir, "frontend", "src", "pages", "Tasks", "Index.tsx")); !strings.Contains(index, "api.tasks.index({ page: number, sort })") ||
		!strings.Contains(index, `<SortHeader column="done"`) {
		t.Errorf("Index.tsx:\n%s", index)
	}
}

// The SPA's patches keep a Windows checkout's line endings, and leave a
// file without the shape they look for to the app.
func TestSPAPatches(t *testing.T) {
	src := "import a from './a'\r\nimport b from './b'\r\n\r\nexport const routes = [\r\n  { path: '*', element: <NotFound /> },\r\n]\r\n"
	root := t.TempDir()
	file := filepath.Join(root, "routes.tsx")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	manual, err := applySPAPatches(root, []spaPatch{
		{"routes.tsx", "", func(s string) (string, bool) {
			s, ok := addSPARoutes(s, "{ path: 'x', element: <X /> },")
			if !ok {
				return "", false
			}
			return addTSImports(s, "import X from './X'", "import a from './a'")
		}},
		{"missing.tsx", "add it", func(s string) (string, bool) { return s, true }},
	})
	if err != nil || len(manual) != 1 || manual[0] != "add it" {
		t.Fatalf("%v %v", manual, err)
	}
	want := "import a from './a'\r\nimport b from './b'\r\nimport X from './X'\r\n\r\nexport const routes = [\r\n  { path: 'x', element: <X /> },\r\n  { path: '*', element: <NotFound /> },\r\n]\r\n"
	if got := read(t, file); got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

// An API project whose main.go calls typescript.Register already (the
// client written for an SPA elsewhere): the React SPA leaves the call as
// it is, and says to give it the translator.
func TestSPAWithRegister(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shop")
	if _, err := Create(Project{Dir: dir, Module: "example.com/shop", DB: "sqlite", Stack: "api"}); err != nil {
		t.Fatal(err)
	}
	mainGo := filepath.Join(dir, "main.go")
	src := read(t, mainGo)
	reg := "\tif err := openapi.Register(app, srv, routes.OpenAPI); err != nil {\n\t\treturn nil, err\n\t}\n"
	if !strings.Contains(src, reg) {
		t.Fatalf("main.go:\n%s", src)
	}
	src = strings.Replace(src, reg, reg+"\tif err := typescript.Register(app, srv, typescript.Config{Prefix: routes.OpenAPI.Prefix, Dir: \"../client/src/types\"}); err != nil {\n\t\treturn nil, err\n\t}\n", 1)
	src, ok := addImports(src, `"anetos.dev/anetos/web/typescript"`)
	if !ok {
		t.Fatal("addImports")
	}
	if err := os.WriteFile(mainGo, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := AddSPA(dir, "react")
	if err != nil {
		t.Fatal(err)
	}
	got := read(t, mainGo)
	if strings.Contains(got, "tr, err := i18n.New") || !strings.Contains(got, "vite.SPA(app, public.Files") || strings.Count(got, "typescript.Register(") != 1 {
		t.Errorf("main.go:\n%s", got)
	}
	if len(res.Manual) != 1 || !strings.Contains(res.Manual[0], "`Messages: tr`") {
		t.Errorf("manual: %q", res.Manual)
	}
}
