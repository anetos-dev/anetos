// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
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
		{Project{Stack: "api", Frontend: "angular"}, "--frontend must be one of react, vue, svelte"},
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
	if _, err := AddSPA(web, "react", ""); !errors.Is(err, ErrNotAPI) {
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
	if _, err := AddSPA(dir, "react", ""); !errors.Is(err, ErrHasFrontend) {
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
		"          <NavLink to=\"/\" label={t('nav.home')} />\n          <NavLink to=\"/tasks\" label={t('tasks.title')} />\n") {
		t.Errorf("Layout.tsx:\n%s", layout)
	}
	if index := read(t, filepath.Join(dir, "frontend", "src", "pages", "Tasks", "Index.tsx")); !strings.Contains(index, "api.tasks.index({ page: number, sort })") ||
		!strings.Contains(index, `<SortHeader column="done"`) {
		t.Errorf("Index.tsx:\n%s", index)
	}
	// The fields' words in messages: a label tag and the catalog's labels.
	if h := read(t, filepath.Join(dir, "app", "handlers", "tasks.go")); !strings.Contains(h, `json:"title" label:"tasks.labels.title" validate:"required|max:255"`) {
		t.Errorf("tasks.go:\n%s", h)
	}
	if c := read(t, filepath.Join(dir, "locales", "en", "tasks.yaml")); !strings.Contains(c, "  labels:\n    \"title\": \"title\"\n    \"done\": \"done\"\n") {
		t.Errorf("tasks.yaml:\n%s", c)
	}
}

// A new API project's Vue SPA (design D398, D399), make:auth's and
// make:crud's pages in it, and, where the app's own edits moved what
// they look for, what to add by hand.
func TestSPAScaffoldVue(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shop")
	files, err := Create(Project{Dir: dir, Module: "example.com/shop", DB: "sqlite", Replace: "../../..", Stack: "api", Frontend: "vue", Agents: Agents})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"frontend/src/main.ts", "frontend/src/App.vue", "frontend/src/router.ts", "frontend/src/Layout.vue",
		"frontend/src/components/Form.vue", "frontend/src/components/ui/LinkButton.vue", "frontend/src/components/ui/index.ts",
		"frontend/src/theme.css", "frontend/src/i18n.ts", "frontend/src/api.ts", "frontend/src/pages/NotFound.vue", "locales/en/spa.yaml"} {
		if !slices.Contains(files, want) {
			t.Errorf("no %s in %v", want, files)
		}
	}
	if slices.Contains(files, "frontend/src/components/ui/PostButton.vue") {
		t.Error("the Vue SPA has PostButton, which needs Inertia")
	}
	if SPAFramework(dir) != "vue" {
		t.Fatal("SPAFramework isn't vue")
	}
	if stale := mustStale(t, dir); len(stale) != 0 {
		t.Errorf("stale agent files: %v", stale)
	}
	if a := read(t, filepath.Join(dir, "AGENTS.md")); !strings.Contains(a, "The single-page app in Vue") || !strings.Contains(a, "`src/router.ts`") ||
		!strings.Contains(a, "never `v-html`") {
		t.Errorf("AGENTS.md:\n%s", a)
	}
	ui := filepath.Join(dir, "frontend", "src", "components", "ui")
	if lb := read(t, filepath.Join(ui, "LinkButton.vue")); !strings.Contains(lb, "<RouterLink ") || strings.Contains(lb, "inertia") {
		t.Errorf("LinkButton.vue:\n%s", lb)
	}
	if idx := read(t, filepath.Join(ui, "index.ts")); strings.Contains(idx, "PostButton") || strings.Contains(idx, "[[") {
		t.Errorf("index.ts:\n%s", idx)
	}
	if theme := read(t, filepath.Join(dir, "frontend", "src", "theme.css")); !strings.Contains(theme, "(src/main.ts)") || !strings.Contains(theme, "th a {") {
		t.Errorf("theme.css:\n%.400s", theme)
	}
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	res, err := MakeAuth(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.SPA != "vue" || len(res.SPAManual) != 0 || !slices.Contains(res.Created, "frontend/src/pages/Auth/TwoFactor.vue") ||
		!slices.Contains(res.Created, "frontend/src/components/AuthGate.vue") || !slices.Contains(res.Created, "locales/en/spa-auth.yaml") {
		t.Errorf("make:auth: %+v", res)
	}
	if main := read(t, filepath.Join(dir, "frontend", "src", "main.ts")); !strings.Contains(main, "guardRoutes(router)\ncreateApp(App).use(router).mount('#app')\n") ||
		!strings.Contains(main, "import { guardRoutes } from './auth'\n") {
		t.Errorf("main.ts:\n%s", main)
	}
	if app := read(t, filepath.Join(dir, "frontend", "src", "App.vue")); !strings.Contains(app, "    <AuthGate>\n      <RouterView />\n    </AuthGate>\n") ||
		!strings.Contains(app, "import AuthGate from './components/AuthGate.vue'\n") {
		t.Errorf("App.vue:\n%s", app)
	}
	router := filepath.Join(dir, "frontend", "src", "router.ts")
	src := read(t, router)
	if !strings.Contains(src, "      { path: 'account', component: Account, meta: { user: true } },\n") ||
		!strings.Contains(src, "      { path: 'login', component: Login, meta: { guest: true } },\n") ||
		!strings.Contains(src, "import TwoFactor from './pages/Auth/TwoFactor.vue'\n") {
		t.Errorf("router.ts:\n%s", src)
	}
	if layout := read(t, filepath.Join(dir, "frontend", "src", "Layout.vue")); !strings.Contains(layout, "    <NavEnd>\n      <AccountMenu />\n") ||
		!strings.Contains(layout, "import AccountMenu from './components/AccountMenu.vue'\n") {
		t.Errorf("Layout.vue:\n%s", layout)
	}
	cres, err := MakeCrud(dir, "Task", []string{"title:string", "done:bool"}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if cres.SPA != "vue" || len(cres.SPAManual) != 0 || !slices.Contains(cres.Created, "frontend/src/pages/Tasks/Index.vue") {
		t.Errorf("make:crud: %+v", cres)
	}
	if layout := read(t, filepath.Join(dir, "frontend", "src", "Layout.vue")); !strings.Contains(layout,
		"      <NavLink to=\"/\" :label=\"t('nav.home')\" />\n      <NavLink to=\"/tasks\" :label=\"t('tasks.title')\" />\n") {
		t.Errorf("Layout.vue:\n%s", layout)
	}
	if src := read(t, router); !strings.Contains(src, "      { path: 'tasks/:id/edit', component: TasksForm },\n      { path: ':path(.*)*', component: NotFound },\n") ||
		!strings.Contains(src, "import TasksShow from './pages/Tasks/Show.vue'\n") {
		t.Errorf("router.ts:\n%s", src)
	}
	// An app's router.ts without NotFound's route: the routes and their
	// imports are for the app to add.
	src = read(t, router)
	if err := os.WriteFile(router, []byte(strings.Replace(src, "component: NotFound }", "component: Missing }", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	cres, err = MakeCrud(dir, "Label", []string{"name:string"}, now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(cres.SPAManual) != 1 || !strings.Contains(cres.SPAManual[0], "{ path: 'labels/:id', component: LabelsShow },") ||
		!strings.Contains(cres.SPAManual[0], "import LabelsShow from './pages/Labels/Show.vue'") {
		t.Errorf("make:crud: %+v", cres)
	}
}

// A new API project's Svelte SPA (design D402–D406): SvelteKit's routes
// folder, make:auth's and make:crud's pages as its folders, and, where
// the app's own edits moved the layout's links, what to add by hand.
func TestSPAScaffoldSvelte(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shop")
	files, err := Create(Project{Dir: dir, Module: "example.com/shop", DB: "sqlite", Replace: "../../..", Stack: "api", Frontend: "svelte", Agents: Agents})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"frontend/vite.config.ts", "frontend/src/app.html", "frontend/src/routes/+layout.svelte", "frontend/src/routes/+layout.ts",
		"frontend/src/routes/+page.svelte", "frontend/src/routes/+error.svelte", "frontend/src/lib/api.ts", "frontend/src/lib/app.css",
		"frontend/src/lib/theme.css", "frontend/src/lib/i18n.svelte.ts", "frontend/src/lib/components/Form.svelte",
		"frontend/src/lib/components/ui/LinkButton.svelte", "frontend/src/lib/components/ui/index.ts", "locales/en/spa.yaml"} {
		if !slices.Contains(files, want) {
			t.Errorf("no %s in %v", want, files)
		}
	}
	if slices.Contains(files, "frontend/src/lib/components/ui/PostButton.svelte") || slices.ContainsFunc(files, func(f string) bool { return strings.HasPrefix(f, "frontend/src/pages/") }) {
		t.Errorf("the Svelte SPA has Inertia's files: %v", files)
	}
	if SPAFramework(dir) != "svelte" {
		t.Fatal("SPAFramework isn't svelte")
	}
	if stale := mustStale(t, dir); len(stale) != 0 {
		t.Errorf("stale agent files: %v", stale)
	}
	if a := read(t, filepath.Join(dir, "AGENTS.md")); !strings.Contains(a, "The single-page app in Svelte") || !strings.Contains(a, "`src/routes`") ||
		!strings.Contains(a, "`src/lib/types/`") || !strings.Contains(a, "never `{@html}`") {
		t.Errorf("AGENTS.md:\n%s", a)
	}
	ui := filepath.Join(dir, "frontend", "src", "lib", "components", "ui")
	if lb := read(t, filepath.Join(ui, "LinkButton.svelte")); !strings.Contains(lb, "<a ") || strings.Contains(lb, "inertia") {
		t.Errorf("LinkButton.svelte:\n%s", lb)
	}
	if idx := read(t, filepath.Join(ui, "index.ts")); strings.Contains(idx, "PostButton") || strings.Contains(idx, "[[") {
		t.Errorf("index.ts:\n%s", idx)
	}
	if theme := read(t, filepath.Join(dir, "frontend", "src", "lib", "theme.css")); !strings.Contains(theme, "(src/routes/+layout.svelte)") ||
		!strings.Contains(theme, "src/lib/components write") || !strings.Contains(theme, "th a {") {
		t.Errorf("theme.css:\n%.400s", theme)
	}
	if m := read(t, filepath.Join(dir, "main.go")); !strings.Contains(m, `Dir: "frontend/src/lib/types", Messages: tr`) {
		t.Errorf("main.go:\n%s", m)
	}
	for _, f := range []string{".gitignore", ".dockerignore"} {
		if !strings.Contains(read(t, filepath.Join(dir, f)), "/frontend/.svelte-kit/\n") {
			t.Errorf("%s doesn't leave out SvelteKit's files", f)
		}
	}
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	res, err := MakeAuth(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.SPA != "svelte" || len(res.SPAManual) != 0 || !slices.Contains(res.Created, "frontend/src/routes/(guest)/login/+page.svelte") ||
		!slices.Contains(res.Created, "frontend/src/routes/(user)/+layout.ts") || !slices.Contains(res.Created, "frontend/src/routes/verify-email/+page.svelte") ||
		!slices.Contains(res.Created, "frontend/src/lib/auth.svelte.ts") || !slices.Contains(res.Created, "locales/en/spa-auth.yaml") {
		t.Errorf("make:auth: %+v", res)
	}
	layout := filepath.Join(dir, "frontend", "src", "routes", "+layout.svelte")
	if l := read(t, layout); !strings.Contains(l, "    <NavEnd>\n      <AccountMenu />\n") ||
		!strings.Contains(l, "  import AccountMenu from '#lib/components/AccountMenu.svelte'\n") {
		t.Errorf("+layout.svelte:\n%s", l)
	}
	if y := read(t, filepath.Join(dir, "locales", "en", "spa-auth.yaml")); !strings.Contains(y, "frontend/src/\n# routes)") {
		t.Errorf("spa-auth.yaml:\n%.300s", y)
	}
	cres, err := MakeCrud(dir, "ShoppingItem", []string{"name:string", "done:bool"}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"+page.ts", "+page.svelte", "Form.svelte", "new/+page.svelte", "[id]/+page.ts", "[id]/+page.svelte", "[id]/edit/+page.ts", "[id]/edit/+page.svelte"} {
		if !slices.Contains(cres.Created, "frontend/src/routes/shopping-items/"+want) {
			t.Errorf("make:crud: no %s in %v", want, cres.Created)
		}
	}
	if cres.SPA != "svelte" || len(cres.SPAManual) != 0 {
		t.Errorf("make:crud: %+v", cres)
	}
	if l := read(t, layout); !strings.Contains(l,
		"      <NavLink to=\"/\" label={t('nav.home')} />\n      <NavLink to=\"/shopping-items\" label={t('shopping_items.title')} />\n") {
		t.Errorf("+layout.svelte:\n%s", l)
	}
	// A layout without the NavLink lines: the link is for the app to add.
	write(t, layout, strings.ReplaceAll(read(t, layout), "<NavLink ", "<MyLink "))
	cres, err = MakeCrud(dir, "Label", []string{"name:string"}, now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(cres.SPAManual) != 1 || !strings.Contains(cres.SPAManual[0], `<NavLink to="/labels" label={t('labels.title')} />`) ||
		!slices.Contains(cres.Created, "frontend/src/routes/labels/[id]/+page.svelte") {
		t.Errorf("make:crud: %+v", cres)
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
			s, ok := addSPARoutes(s, spaKits["react"].notFound, "{ path: 'x', element: <X /> },")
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
	res, err := AddSPA(dir, "react", "")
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

// A Vue SPA of the developer's own (vue-router, a src/router.ts without
// the scaffold's comment) isn't the scaffold's: the generators leave it.
func TestSPAFrameworkOwn(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "own")
	if _, err := Create(Project{Dir: dir, Module: "example.com/own", DB: "sqlite", Stack: "api", Vite: "ts"}); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(dir, "frontend", "package.json")
	write(t, pkg, strings.Replace(read(t, pkg), `"dependencies": {`, `"dependencies": {
    "vue-router": "^5.6.1",`, 1))
	write(t, filepath.Join(dir, "frontend", "src", "router.ts"), "// my routes\nexport const routes = []\n")
	if fw := SPAFramework(dir); fw != "" {
		t.Errorf("SPAFramework of the app's own Vue SPA: %q", fw)
	}
}

// Where a Vue SPA's main.ts and App.vue lost the shape make:auth looks
// for, it says what to add; a Windows checkout's line endings stay.
func TestSPAAuthVueManual(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shop")
	if _, err := Create(Project{Dir: dir, Module: "example.com/shop", DB: "sqlite", Replace: "../../..", Stack: "api", Frontend: "vue"}); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "frontend", "src")
	main := filepath.Join(src, "main.ts")
	write(t, main, strings.Replace(read(t, main), "createApp(App).use(router).mount('#app')", "const app = createApp(App)\napp.use(router)\napp.mount('#app')", 1))
	app := filepath.Join(src, "App.vue")
	write(t, app, strings.Replace(read(t, app), "<RouterView />", `<RouterView v-slot="{ Component }"><component :is="Component" /></RouterView>`, 1))
	layout := filepath.Join(src, "Layout.vue")
	write(t, layout, strings.ReplaceAll(read(t, layout), "\n", "\r\n"))
	res, err := MakeAuth(dir, time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.SPAManual) != 2 || !strings.Contains(res.SPAManual[0], "guardRoutes(router)") || !strings.Contains(res.SPAManual[1], "<AuthGate>") {
		t.Errorf("manual: %q", res.SPAManual)
	}
	if l := read(t, layout); !strings.Contains(l, "      <AccountMenu />\r\n") || strings.Contains(strings.ReplaceAll(l, "\r\n", ""), "\n") {
		t.Errorf("Layout.vue:\n%q", l)
	}
	if r := read(t, filepath.Join(src, "router.ts")); !strings.Contains(r, "component: Login, meta: { guest: true }") {
		t.Errorf("router.ts:\n%s", r)
	}
}

// Every message key an SPA's templates use literally (t('…')) is in
// their catalogs: the type check can't tell.
func TestSPAMessageKeys(t *testing.T) {
	keys := map[string]bool{}
	var flatten func(prefix string, v any)
	flatten = func(prefix string, v any) {
		m, ok := v.(map[string]any)
		if !ok {
			keys[prefix] = true
			return
		}
		if _, plural := m["other"]; plural {
			keys[prefix] = true
			return
		}
		for k, sub := range m {
			flatten(strings.TrimPrefix(prefix+"."+k, "."), sub)
		}
	}
	for _, f := range []string{"templates/spa-common/locales/spa.yaml.tmpl", "templates/auth/spa-common/locales/spa-auth.yaml.tmpl"} {
		b, err := fs.ReadFile(templates, f)
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := yaml.Unmarshal(b, &v); err != nil {
			t.Fatal(f, err)
		}
		flatten("", v)
	}
	used := regexp.MustCompile(`\bt\(\s*'([a-z_.]+)'`)
	for _, dir := range []string{"templates/spa-common", "templates/spa-react", "templates/spa-vue", "templates/spa-svelte", "templates/auth/spa-react", "templates/auth/spa-vue", "templates/auth/spa-svelte"} {
		err := fs.WalkDir(templates, dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(templates, p)
			if err != nil {
				return err
			}
			for line := range strings.Lines(string(b)) {
				if l := strings.TrimSpace(line); strings.HasPrefix(l, "//") || strings.HasPrefix(l, "*") {
					continue // a comment's example
				}
				for _, m := range used.FindAllStringSubmatch(line, -1) {
					if !keys[m[1]] {
						t.Errorf("%s: %q isn't in the catalogs", p, m[1])
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(keys) < 50 {
		t.Errorf("only %d keys read", len(keys))
	}
}
