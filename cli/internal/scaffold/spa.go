// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"bytes"
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// SPAFramework returns the framework of an API project's single-page app
// written by [AddSPA] ("react", "vue", "svelte"), read from the
// project's files: the SPA the app serves, the framework's router in its
// package.json, and its route table (src/routes.tsx, src/router.ts;
// SvelteKit's src/routes/+layout.ts) with the comment AddSPA writes at
// its top, which says the generators add to it. "" for an SPA without a
// framework, one of the developer's own, or none.
func SPAFramework(root string) string {
	if !ServesSPA(root) {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(root, "frontend", "package.json"))
	if err != nil {
		return ""
	}
	for _, fw := range SPAFrameworks {
		k := spaKits[fw]
		if !bytes.Contains(b, []byte(`"`+k.router+`"`)) {
			continue
		}
		if r, err := os.ReadFile(filepath.Join(root, "frontend", filepath.FromSlash(k.markerFile()))); err == nil && bytes.Contains(lf(r), []byte(routesMarker)) {
			return fw
		}
	}
	return ""
}

// SPARoutes is the route table of an SPA in framework, relative to the
// project (frontend/src/routes.tsx), where the generators add routes;
// SvelteKit's routes folder (frontend/src/routes), where they add pages.
func SPARoutes(framework string) string {
	return "frontend/" + spaKits[framework].routes
}

// SPAPages is the folder of an SPA's pages in framework, relative to the
// project: React's and Vue's frontend/src/pages/<dir>, SvelteKit's
// frontend/src/routes/<route> (frontend/src/routes when route is "").
func SPAPages(framework, dir, route string) string {
	k := spaKits[framework]
	if k.table {
		return "frontend/" + k.pages + "/" + dir
	}
	return strings.TrimSuffix("frontend/"+k.pages+"/"+route, "/")
}

// SPATable reports whether framework's SPA has a route table
// ([SPARoutes]) the generators add routes to; SvelteKit's routes are its
// pages' folders.
func SPATable(framework string) bool { return spaKits[framework].table }

// SPATypes is where `go run . types` writes the client of the API and
// the messages for an SPA in framework, relative to the project:
// frontend/src/types; SvelteKit's frontend/src/lib/types.
func SPATypes(framework string) string {
	return cmp.Or(spaKits[framework].typesDir, "frontend/src/types")
}

// routesMarker is in the comment at the top of the route table AddSPA
// writes: the generators edit only an SPA that has it.
const routesMarker = "go tool anetos make:crud and\n// make:auth add theirs"

// spaKit is what differs between the SPA frameworks (design D401): the
// files, and the lines the generators add to them.
type spaKit struct {
	name   string // React: for people
	router string // react-router: the router package, in frontend/package.json
	ext    string // .tsx: a page's file
	// The files, relative to frontend: the entry, the route table the
	// generators add routes to (SvelteKit's routes folder, where they add
	// pages), the layout they add links to, and those the agent files
	// name; lib is the folder of the modules the SPAs share (api.ts,
	// app.css, theme.css, the components), and pages the pages'.
	entry, routes, layout, form, i18n, lib, pages string
	// marker is the file with routesMarker: routes, unless set.
	marker string
	// table is set when routes is a route table the generators add
	// routes to; SvelteKit's pages are its folders' files.
	table bool
	// typesDir is typescript.Config's Dir, where `go run . types` writes,
	// unless the default (frontend/src/types).
	typesDir string
	// crudPages are make:crud's page templates (relative to
	// templates/crud) and the files they become, relative to the project.
	crudPages func(d crudData) [][2]string
	// ignore are more lines of .gitignore and .dockerignore.
	ignore []string
	// ui are the Inertia stack's component templates the SPA takes,
	// relative to templates/new/<framework>/frontend.
	ui []string
	// pageImport is the route table's import of a page (pages/Auth/Login).
	pageImport func(name, path string) string
	// route is a route of the table, with access "user" (a logged-in
	// user's page), "guest" (a visitor's) or "".
	route func(path, page, access string) string
	// routed reports whether the route table has a route of page, however
	// the app changed its access (<Login />, component: Login).
	routed func(table, page string) bool
	// authImports are the route table's imports make:auth adds besides
	// its pages'.
	authImports []string
	// notFound is the route table's last route, which the generators put
	// theirs before.
	notFound *regexp.Regexp
	// The layout: a NavLink line, which make:crud adds one after, its
	// link to a list, and the comment make:auth puts AccountMenu in place
	// of, with AccountMenu's import.
	navLinkLine   *regexp.Regexp
	navLink       func(to, key string) string
	accountMarker *regexp.Regexp
	accountMenu   string
	accountImport string
	// authEntry are make:auth's other changes: the login around the pages.
	authEntry []spaPatch
	// rawHTML is how the framework writes HTML unescaped.
	rawHTML string
	// orgs is make:orgs' and make:crud --org's part (design D534); nil
	// where they write no pages yet.
	orgs *spaOrgs
}

// spaOrgs is what make:orgs writes into an SPA and adds to its files,
// and what make:crud --org adds for an org's kind.
type spaOrgs struct {
	// files are the pages and modules: template (under templates/orgs) →
	// path in the project, the shared module first (orgs.tsx), which
	// make:crud --org looks for.
	files [][2]string
	// routes are the org pages' routes, which go before NotFound's, and
	// their imports; page is one of theirs, which says they are there.
	routes  string
	imports []string
	page    string
	// guard is the routes' component that requires a logged-in user,
	// imported from auth with the routes where the table lacks it; ""
	// where something else checks the login (Vue's meta, SvelteKit's
	// (user) group), and guarded is then the file, the call that checks
	// (make:auth's), whose absence make:orgs reports, and the call as the
	// report says it.
	guard   string
	guarded [3]string
	// kindsAt is the org route's line make:crud --org puts its kind's
	// routes before (its children's); kindRoutes are those, of the
	// kind's pages (its plural): its list at list, an item's pages under
	// own, both relative to the org's path.
	kindsAt    *regexp.Regexp
	kindRoutes func(list, own, plural string) string
	// homeNav is the layout's link to the home page, which MainNav
	// (mainNav, imported with mainNavImport) takes the place of; navImport
	// is the layout's import of NavLink, taken out once no NavLink is
	// left (nil where the layout defines it).
	homeNav       *regexp.Regexp
	mainNav       string
	mainNavImport string
	navImport     *regexp.Regexp
	// navAt is MainNav's link to the members, which make:crud --org puts
	// a link to its kind's list before; navLink is that link.
	navAt   *regexp.Regexp
	navLink func(path, key string) string
	// landing is where a user lands after logging in: their orgs; more
	// are the framework's other changes (Svelte's returnAfterLogin).
	landing spaPatch
	more    []spaPatch
	// kindFiles are make:crud --org's pages of a kind (a child gets a
	// section on its parent's page) and the resource kinds' shared
	// ResourceCards: template (under templates/crud/org) → path in the
	// project.
	kindFiles     func(k spaKind) [][2]string
	resourceCards [2]string
	// showPage is the page of a kind's item, where a child's section goes.
	showPage func(k spaKind) string
	// kindImports are the route table's imports of a kind's pages.
	kindImports func(plural string) []string
	// childMarker is the line of a kind's Show page before which make:crud
	// --parent puts a child's section: sectionUse (linking to to, a
	// TypeScript expression), imported with sectionImport.
	childMarker   string
	sectionUse    func(component, to string) string
	sectionImport func(component string) string
}

// spaKind is an org kind's pages in an SPA: its plural (Projects), the
// route patterns of its list and of its items' pages, before /:id, under
// the org's path (projects/:project/tasks, tasks), and whether it's a
// child.
type spaKind struct {
	plural, list, own string
	child             bool
}

// svelteRoute is a route pattern as SvelteKit's folders say it:
// projects/:project/tasks is projects/[project]/tasks.
func svelteRoute(pattern string) string {
	parts := strings.Split(pattern, "/")
	for i, p := range parts {
		if name, ok := strings.CutPrefix(p, ":"); ok {
			parts[i] = "[" + name + "]"
		}
	}
	return strings.Join(parts, "/")
}

// markerFile is the file with routesMarker, relative to frontend.
func (k spaKit) markerFile() string { return cmp.Or(k.marker, k.routes) }

// pageFiles are the React and Vue SPAs' pages of make:crud:
// frontend/src/pages/<Plural>/Index, Show and Form.
func pageFiles(framework, ext string) func(d crudData) [][2]string {
	return func(d crudData) [][2]string {
		var files [][2]string
		for _, page := range []string{"Index", "Show", "Form"} {
			files = append(files, [2]string{"spa-" + framework + "/" + page + ext + ".tmpl", "frontend/src/pages/" + d.Plural + "/" + page + ext})
		}
		return files
	}
}

// spaKits are the SPA frameworks' kits, by framework ([SPAFrameworks]).
var spaKits = map[string]spaKit{
	"react": {
		name: "React", router: "react-router", ext: ".tsx",
		entry: "src/main.tsx", routes: "src/routes.tsx", layout: "src/Layout.tsx", form: "src/form.tsx", i18n: "src/i18n.tsx",
		lib: "src", pages: "src/pages", table: true, crudPages: pageFiles("react", ".tsx"),
		ui:         []string{"src/components/ui.tsx"},
		pageImport: func(name, path string) string { return "import " + name + " from './pages/" + path + "'" },
		route: func(path, page, access string) string {
			el := "<" + page + " />"
			switch access {
			case "user":
				el = "<RequireUser>" + el + "</RequireUser>"
			case "guest":
				el = "<GuestOnly>" + el + "</GuestOnly>"
			}
			return "{ path: '" + path + "', element: " + el + " },"
		},
		routed:        func(table, page string) bool { return strings.Contains(table, "<"+page+" />") },
		authImports:   []string{"import { GuestOnly, RequireUser } from './auth'"},
		notFound:      regexp.MustCompile(`(?m)^([ \t]*)\{ path: '\*', element: <NotFound /> \},?\n`),
		navLinkLine:   regexp.MustCompile(`(?m)^([ \t]*)<NavLink to="[^"]*" label=\{[^\n]*\} />\n`),
		navLink:       func(to, key string) string { return "<NavLink to=\"" + to + "\" label={t('" + key + "')} />" },
		accountMarker: regexp.MustCompile(`(?m)^([ \t]*)\{/\* The account's links \(go tool anetos make:auth adds them\)\. \*/\}\n`),
		accountMenu:   "<AccountMenu />",
		accountImport: "import AccountMenu from './components/AccountMenu'",
		authEntry: []spaPatch{
			{"frontend/src/main.tsx", "frontend/src/main.tsx: put the router in the login, `<AuthProvider><RouterProvider router={router} /></AuthProvider>`, inside the I18nProvider (import { AuthProvider } from './auth')",
				func(s string) (string, bool) {
					if strings.Contains(s, "<AuthProvider>") {
						return s, true
					}
					m := routerProviderLine.FindStringSubmatchIndex(s)
					if m == nil {
						return "", false
					}
					ind := s[m[2]:m[3]]
					s = s[:m[0]] + ind + "<AuthProvider>\n" + ind + "  <RouterProvider router={router} />\n" + ind + "</AuthProvider>\n" + s[m[1]:]
					return addTSImports(s, "import { AuthProvider } from './auth'")
				}},
		},
		rawHTML: "dangerouslySetInnerHTML",
		orgs:    reactOrgs,
	},
	"vue": {
		name: "Vue", router: "vue-router", ext: ".vue",
		entry: "src/main.ts", routes: "src/router.ts", layout: "src/Layout.vue", form: "src/components/Form.vue", i18n: "src/i18n.ts",
		lib: "src", pages: "src/pages", table: true, crudPages: pageFiles("vue", ".vue"),
		ui:         vueUI,
		pageImport: func(name, path string) string { return "import " + name + " from './pages/" + path + ".vue'" },
		route: func(path, page, access string) string {
			meta := ""
			if access != "" {
				meta = ", meta: { " + access + ": true }"
			}
			return "{ path: '" + path + "', component: " + page + meta + " },"
		},
		routed: func(table, page string) bool {
			return strings.Contains(table, "component: "+page+",") || strings.Contains(table, "component: "+page+" }")
		},
		notFound:      regexp.MustCompile(`(?m)^([ \t]*)\{ path: ':path\(\.\*\)\*', component: NotFound \},?\n`),
		navLinkLine:   regexp.MustCompile(`(?m)^([ \t]*)<NavLink to="[^"]*" :label="t\('[^']*'\)" />\n`),
		navLink:       func(to, key string) string { return "<NavLink to=\"" + to + "\" :label=\"t('" + key + "')\" />" },
		accountMarker: regexp.MustCompile(`(?m)^([ \t]*)<!-- The account's links \(go tool anetos make:auth adds them\)\. -->\n`),
		accountMenu:   "<AccountMenu />",
		accountImport: "import AccountMenu from './components/AccountMenu.vue'",
		authEntry: []spaPatch{
			{"frontend/src/main.ts", "frontend/src/main.ts: guard the pages before the app uses the router, `guardRoutes(router)` (import { guardRoutes } from './auth')",
				func(s string) (string, bool) {
					if strings.Contains(s, "guardRoutes(router)") {
						return s, true
					}
					m := vueMountLine.FindStringSubmatchIndex(s)
					if m == nil {
						return "", false
					}
					s = s[:m[0]] + s[m[2]:m[3]] + "guardRoutes(router)\n" + s[m[0]:]
					return addTSImports(s, "import { guardRoutes } from './auth'")
				}},
			{"frontend/src/App.vue", "frontend/src/App.vue: put the page in the login, `<AuthGate><RouterView /></AuthGate>` (import AuthGate from './components/AuthGate.vue')",
				func(s string) (string, bool) {
					if strings.Contains(s, "<AuthGate>") {
						return s, true
					}
					all := vueRouterView.FindAllStringSubmatchIndex(s, -1)
					if len(all) != 1 {
						return "", false
					}
					m := all[0]
					ind := s[m[2]:m[3]]
					s = s[:m[0]] + ind + "<AuthGate>\n" + ind + "  <RouterView />\n" + ind + "</AuthGate>\n" + s[m[1]:]
					return addTSImports(s, "import AuthGate from './components/AuthGate.vue'")
				}},
		},
		rawHTML: "v-html",
		orgs:    vueOrgs,
	},
	"svelte": {
		name: "Svelte", router: "@sveltejs/kit", ext: ".svelte",
		entry: "src/routes/+layout.svelte", routes: "src/routes", layout: "src/routes/+layout.svelte",
		form: "src/lib/components/Form.svelte", i18n: "src/lib/i18n.svelte.ts", lib: "src/lib", pages: "src/routes",
		marker: "src/routes/+layout.ts", typesDir: "frontend/src/lib/types",
		ui: svelteUI,
		crudPages: func(d crudData) [][2]string {
			dir := "frontend/src/routes/" + d.Path + "/"
			return [][2]string{
				{"spa-svelte/index.ts.tmpl", dir + "+page.ts"},
				{"spa-svelte/Index.svelte.tmpl", dir + "+page.svelte"},
				{"spa-svelte/Form.svelte.tmpl", dir + "Form.svelte"},
				{"spa-svelte/new.svelte.tmpl", dir + "new/+page.svelte"},
				{"spa-svelte/show.ts.tmpl", dir + "[id]/+page.ts"},
				{"spa-svelte/Show.svelte.tmpl", dir + "[id]/+page.svelte"},
				{"spa-svelte/edit.ts.tmpl", dir + "[id]/edit/+page.ts"},
				{"spa-svelte/edit.svelte.tmpl", dir + "[id]/edit/+page.svelte"},
			}
		},
		ignore:        []string{"/frontend/.svelte-kit/"},
		navLinkLine:   regexp.MustCompile(`(?m)^([ \t]*)<NavLink to="[^"]*" label=\{[^\n]*\} />\n`),
		navLink:       func(to, key string) string { return "<NavLink to=\"" + to + "\" label={t('" + key + "')} />" },
		accountMarker: regexp.MustCompile(`(?m)^([ \t]*)<!-- The account's links \(go tool anetos make:auth adds them\)\. -->\n`),
		accountMenu:   "<AccountMenu />",
		accountImport: "import AccountMenu from '#lib/components/AccountMenu.svelte'",
		rawHTML:       "{@html}",
		orgs:          svelteOrgs,
	},
}

// svelteUI are the Svelte stack's components the Svelte SPA takes: all
// but PostButton, which sends a request with Inertia.
var svelteUI = spaUI("svelte", ".svelte")

// spaUI are the files of an Inertia stack's components/ui folder
// (relative to its frontend, without .tmpl) but PostButton.
func spaUI(framework, ext string) []string {
	var ui []string
	root := "templates/new/" + framework + "/frontend/"
	err := fs.WalkDir(templates, root+"src/components/ui", func(src string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && path.Base(src) != "PostButton"+ext+".tmpl" {
			ui = append(ui, strings.TrimSuffix(strings.TrimPrefix(src, root), ".tmpl"))
		}
		return err
	})
	if err != nil {
		panic(err) // the embedded files
	}
	return ui
}

// uiDir is the SPA's components, as the agent files name them: a file
// (src/components/ui.tsx), or a folder of them (src/components/ui/).
func (k spaKit) uiDir() string {
	if len(k.ui) == 1 {
		return k.uiFile(k.ui[0])
	}
	return path.Dir(k.uiFile(k.ui[0])) + "/"
}

// uiFile is where the SPA has a component of the Inertia stack's
// (src/components/ui/Card.svelte): in lib (src/lib/components/ui/…).
func (k spaKit) uiFile(src string) string {
	return k.lib + strings.TrimPrefix(src, "src")
}

// vueUI are the Vue stack's components the Vue SPA takes: all but
// PostButton, which sends a request with Inertia.
var vueUI = spaUI("vue", ".vue")

// vueMountLine is the Vue SPA's main.ts line that mounts the app, which
// make:auth's guardRoutes goes before.
var vueMountLine = regexp.MustCompile(`(?m)^([ \t]*)createApp\(App\)\.use\(router\)\.mount\('#app'\)\n`)

// vueRouterView is App.vue's view of the pages, which make:auth puts in
// AuthGate.
var vueRouterView = regexp.MustCompile(`(?m)^([ \t]*)<RouterView />\n`)

// spaAuthPages are make:auth's pages in an SPA, with their paths and who
// may see them: the emails link to /reset-password and /verify-email
// (AUTH_CLIENT_URL).
var spaAuthPages = []struct{ path, page, access string }{
	{"login", "Login", "guest"},
	{"register", "Register", "guest"},
	{"forgot-password", "ForgotPassword", "guest"},
	{"reset-password", "ResetPassword", ""},
	{"verify-email", "VerifyEmail", ""},
	{"account", "Account", "user"},
	{"account/two-factor", "TwoFactor", "user"},
}

// authRoutes are the account pages' routes, which make:auth adds to the
// route table, and their imports.
func (k spaKit) authRoutes() (routes string, imports []string) {
	var r []string
	imports = slices.Clone(k.authImports)
	for _, p := range spaAuthPages {
		r = append(r, k.route(p.path, p.page, p.access))
	}
	var pages []string
	for _, p := range spaAuthPages {
		pages = append(pages, k.pageImport(p.page, "Auth/"+p.page))
	}
	slices.Sort(pages)
	return strings.Join(r, "\n"), append(imports, pages...)
}

// spaAuthFiles are make:auth's pages for an SPA in framework:
// templates/auth/spa-common's text and templates/auth/spa-<framework>'s
// pages, for frontend/src (locales/ for locales/en).
func spaAuthFiles(framework string) ([]file, error) {
	var files []file
	for _, dir := range []string{"templates/auth/spa-common", "templates/auth/spa-" + framework} {
		err := fs.WalkDir(templates, dir, func(src string, de fs.DirEntry, err error) error {
			if err != nil || de.IsDir() {
				return err
			}
			rel := strings.TrimSuffix(strings.TrimPrefix(src, dir+"/"), ".tmpl")
			b, err := render(src, "", projectData{SPA: true, Framework: framework})
			if err != nil {
				return err
			}
			to := path.Join("frontend", "src", rel)
			if l, ok := strings.CutPrefix(rel, "locales/"); ok {
				to = path.Join("locales", "en", l)
			}
			files = append(files, file{to, b})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// addSPAAuth writes make:auth's pages into the API project's SPA in
// framework (design D394, D399): [spaAuthFiles], then puts the pages in
// the app: the login around them (the kit's authEntry: React's
// AuthProvider in src/main.tsx; Vue's guard in src/main.ts and AuthGate
// in src/App.vue), their routes in the route table, AccountMenu in the
// Layout's header. It returns the files it wrote and, for a file whose
// shape it doesn't find (the app's own edits), what to add by hand. A
// file in the way writes nothing.
func addSPAAuth(root, framework string) (created, manual []string, err error) {
	k := spaKits[framework]
	files, err := spaAuthFiles(framework)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range files {
		if err := writeNew(filepath.Join(root, filepath.FromSlash(f.rel)), f.content, 0o644); err != nil {
			for _, c := range created {
				_ = os.Remove(filepath.Join(root, filepath.FromSlash(c)))
			}
			return nil, nil, err
		}
		created = append(created, f.rel)
	}
	patches := slices.Clone(k.authEntry)
	if k.table {
		routes, imports := k.authRoutes()
		patches = append(patches, spaPatch{"frontend/" + k.routes, "frontend/" + k.routes + ": the account pages' routes, before NotFound's:\n" + routes + "\nwith their imports:\n" + strings.Join(imports, "\n"),
			func(s string) (string, bool) {
				if k.routed(s, spaAuthPages[0].page) {
					return s, true
				}
				s, ok := addSPARoutes(s, k.notFound, routes)
				if !ok {
					return "", false
				}
				return addTSImports(s, imports...)
			}})
	}
	patches = append(patches,
		spaPatch{"frontend/" + k.layout, "frontend/" + k.layout + ": " + k.accountMenu + " in the header (" + k.accountImport + ")",
			func(s string) (string, bool) {
				if strings.Contains(s, "<AccountMenu") {
					return s, true
				}
				m := k.accountMarker.FindStringSubmatchIndex(s)
				if m == nil {
					return "", false
				}
				s = s[:m[0]] + s[m[2]:m[3]] + k.accountMenu + "\n" + s[m[1]:]
				return addTSImports(s, k.accountImport)
			}},
	)
	manual, err = applySPAPatches(root, patches)
	return created, manual, err
}

// routerProviderLine is React's main.tsx's router, which AuthProvider
// goes around.
var routerProviderLine = regexp.MustCompile(`(?m)^([ \t]*)<RouterProvider router=\{router\} />\n`)

// addSPARoutes puts routes (lines of route objects) before the route
// table's NotFound route (notFound), indented as it is.
func addSPARoutes(s string, notFound *regexp.Regexp, routes string) (string, bool) {
	m := notFound.FindStringSubmatchIndex(s)
	if m == nil || len(notFound.FindAllStringIndex(s, -1)) != 1 {
		return "", false
	}
	ind := s[m[2]:m[3]]
	var b strings.Builder
	for l := range strings.SplitSeq(routes, "\n") {
		b.WriteString(ind + l + "\n")
	}
	return s[:m[0]] + b.String() + s[m[0]:], true
}

// lastImport is a TypeScript file's last one-line import (a Vue or
// Svelte component's are in its script, Svelte's indented).
var lastImport = regexp.MustCompile(`(?m)^([ \t]*)import [^\n]* from '[^'\n]+'\n`)

// addTSImports adds import lines after a TypeScript file's last import,
// indented as it is, leaving out those it has.
func addTSImports(s string, imports ...string) (string, bool) {
	all := lastImport.FindAllStringSubmatchIndex(s, -1)
	if all == nil {
		return "", false
	}
	last := all[len(all)-1]
	at, ind := last[1], s[last[2]:last[3]]
	var add strings.Builder
	for _, imp := range imports {
		if !strings.Contains(s, imp+"\n") {
			add.WriteString(ind + imp + "\n")
		}
	}
	return s[:at] + add.String() + s[at:], true
}

// addSPAPages puts make:crud's pages in the API project's SPA (design
// D395): their routes in the route table, before NotFound's, and a link
// to the list after the Layout's header's last NavLink. It returns what
// to add by hand where it doesn't find the files' shape.
func addSPAPages(root string, d crudData) ([]string, error) {
	k := spaKits[d.Framework]
	link := k.navLink("/"+d.Path, d.Key+".title")
	var patches []spaPatch
	if k.table {
		routes := strings.Join([]string{
			k.route(d.Path, d.Plural+"Index", ""),
			k.route(d.Path+"/new", d.Plural+"Form", ""),
			k.route(d.Path+"/:id", d.Plural+"Show", ""),
			k.route(d.Path+"/:id/edit", d.Plural+"Form", ""),
		}, "\n")
		imports := []string{
			k.pageImport(d.Plural+"Form", d.Plural+"/Form"),
			k.pageImport(d.Plural+"Index", d.Plural+"/Index"),
			k.pageImport(d.Plural+"Show", d.Plural+"/Show"),
		}
		patches = append(patches, spaPatch{"frontend/" + k.routes, "frontend/" + k.routes + ": the " + d.PluralW + " pages' routes, before NotFound's:\n" + routes + "\nwith their imports:\n" + strings.Join(imports, "\n"),
			func(s string) (string, bool) {
				if k.routed(s, d.Plural+"Index") {
					return s, true
				}
				s, ok := addSPARoutes(s, k.notFound, routes)
				if !ok {
					return "", false
				}
				return addTSImports(s, imports...)
			}})
	}
	// After make:orgs, the header's nav is MainNav's: the link goes after
	// its home link, which a visitor and a user outside an org see.
	nav := "frontend/" + k.layout
	if main := "frontend/" + k.lib + "/components/MainNav" + k.ext; k.orgs != nil && fileExists(filepath.Join(root, filepath.FromSlash(main))) {
		if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(nav))); err == nil && bytes.Contains(b, []byte(k.orgs.mainNav)) {
			nav = main
		}
	}
	patches = append(patches, spaPatch{nav, nav + ": a link to the list in the header's nav, " + link,
		func(s string) (string, bool) {
			if strings.Contains(s, link) {
				return s, true
			}
			end := frontNavEnd(s)
			if nav != "frontend/"+k.layout {
				end = len(s)
			}
			if end < 0 {
				return "", false
			}
			all := k.navLinkLine.FindAllStringSubmatchIndex(s[:end], -1)
			if all == nil {
				return "", false
			}
			last := all[len(all)-1]
			return s[:last[1]] + s[last[2]:last[3]] + link + "\n" + s[last[1]:], true
		}})
	return applySPAPatches(root, patches)
}

// addSPAOrgs puts make:orgs' pages in the API project's SPA in
// framework (design D534): their routes in the route table, before
// NotFound's; MainNav in place of the Layout's link to the home page; a
// user who logs in lands on their orgs. It returns what to add by hand
// where it doesn't find the files' shape.
func addSPAOrgs(root, framework string) ([]string, error) {
	k := spaKits[framework]
	o := k.orgs
	var patches []spaPatch
	if k.table {
		patches = append(patches, spaPatch{"frontend/" + k.routes, "frontend/" + k.routes + ": the org pages' routes, before NotFound's:\n" + o.routes + "\nwith their imports:\n" + strings.Join(o.imports, "\n"),
			func(s string) (string, bool) {
				if k.routed(s, o.page) {
					return s, true
				}
				imports := o.imports
				if o.guard != "" && !strings.Contains(s, o.guard) { // make:auth's import, as a hand-made table may lack it
					imports = append(slices.Clone(imports), "import { "+o.guard+" } from './auth'")
				}
				s, ok := addSPARoutes(s, k.notFound, o.routes)
				if !ok {
					return "", false
				}
				return addTSImports(s, imports...)
			}})
	}
	patches = append(patches,
		spaPatch{"frontend/" + k.layout, "frontend/" + k.layout + ": " + o.mainNav + " in the header's nav, in place of the link to the home page, for the org's links (" + o.mainNavImport + ")",
			func(s string) (string, bool) {
				if strings.Contains(s, o.mainNav) {
					return s, true
				}
				m := o.homeNav.FindStringSubmatchIndex(s)
				if m == nil {
					return "", false
				}
				s = s[:m[0]] + s[m[2]:m[3]] + o.mainNav + "\n" + s[m[1]:]
				if o.navImport != nil && !strings.Contains(s, "<NavLink") {
					s = o.navImport.ReplaceAllString(s, "")
				}
				return addTSImports(s, o.mainNavImport)
			}},
		o.landing,
	)
	patches = append(patches, o.more...)
	if o.guarded[0] != "" {
		file, call := o.guarded[0], o.guarded[1]
		patches = append(patches, spaPatch{file, file + ": the org pages need make:auth's login check, " + o.guarded[2],
			func(s string) (string, bool) { return s, strings.Contains(s, call) }})
	}
	return applySPAPatches(root, patches)
}

// spaPatch is a change to a file of the SPA: patch returns the file
// changed (or as it is, when it has the change), or false when it
// doesn't find the file's shape; manual is then what to add by hand.
type spaPatch struct {
	file, manual string
	patch        func(string) (string, bool)
}

// applySPAPatches makes the patches' changes, keeping the files' line
// endings, and returns what to add by hand for those it couldn't make.
func applySPAPatches(root string, patches []spaPatch) ([]string, error) {
	var manual []string
	for _, p := range patches {
		full := filepath.Join(root, filepath.FromSlash(p.file))
		b, err := os.ReadFile(full)
		if errors.Is(err, os.ErrNotExist) {
			manual = append(manual, p.manual)
			continue
		}
		if err != nil {
			return manual, err
		}
		out, ok := p.patch(string(lf(b)))
		if !ok {
			manual = append(manual, p.manual)
			continue
		}
		if out == string(lf(b)) {
			continue
		}
		if err := os.WriteFile(full, crlf([]byte(out), b), 0o644); err != nil {
			return manual, err
		}
	}
	return manual, nil
}

// reactOrgs is the React SPA's organizations.
var reactOrgs = &spaOrgs{
	files: [][2]string{
		{"spa-react/orgs.tsx.tmpl", "frontend/src/orgs.tsx"},
		{"spa-react/components/MainNav.tsx.tmpl", "frontend/src/components/MainNav.tsx"},
		{"react/components/ProofFields.tsx.tmpl", "frontend/src/components/ProofFields.tsx"},
		{"spa-react/pages/Orgs/Index.tsx.tmpl", "frontend/src/pages/Orgs/Index.tsx"},
		{"spa-react/pages/Orgs/InvitationLink.tsx.tmpl", "frontend/src/pages/Orgs/InvitationLink.tsx"},
		{"spa-react/pages/Org/Overview.tsx.tmpl", "frontend/src/pages/Org/Overview.tsx"},
		{"spa-react/pages/Org/Members.tsx.tmpl", "frontend/src/pages/Org/Members.tsx"},
		{"spa-react/pages/Org/Teams.tsx.tmpl", "frontend/src/pages/Org/Teams.tsx"},
		{"spa-react/pages/Org/Team.tsx.tmpl", "frontend/src/pages/Org/Team.tsx"},
		{"spa-react/pages/Org/Settings.tsx.tmpl", "frontend/src/pages/Org/Settings.tsx"},
	},
	routes: `{ path: 'orgs', element: <RequireUser><OrgsIndex /></RequireUser> },
{ path: 'invitations', element: <InvitationLink /> },
{
  path: 'orgs/:org',
  element: <RequireUser><OrgLayout /></RequireUser>,
  children: [
    { index: true, element: <OrgOverview /> },
    { path: 'members', element: <OrgMembers /> },
    { path: 'teams', element: <OrgTeams /> },
    { path: 'teams/:id', element: <OrgTeam /> },
    { path: 'settings', element: <OrgSettings /> },
  ],
},`,
	imports: []string{
		"import { OrgLayout } from './orgs'",
		"import OrgsIndex from './pages/Orgs/Index'",
		"import InvitationLink from './pages/Orgs/InvitationLink'",
		"import OrgOverview from './pages/Org/Overview'",
		"import OrgMembers from './pages/Org/Members'",
		"import OrgTeams from './pages/Org/Teams'",
		"import OrgTeam from './pages/Org/Team'",
		"import OrgSettings from './pages/Org/Settings'",
	},
	page:    "OrgsIndex",
	guard:   "RequireUser",
	kindsAt: regexp.MustCompile(`(?m)^([ \t]*)\{ path: 'members', element: <OrgMembers /> \},[ \t]*\r?\n`),
	kindRoutes: func(list, own, plural string) string {
		return strings.Join([]string{
			"{ path: '" + list + "', element: <" + plural + "Index /> },",
			"{ path: '" + list + "/new', element: <" + plural + "Form /> },",
			"{ path: '" + own + "/:id', element: <" + plural + "Show /> },",
			"{ path: '" + own + "/:id/edit', element: <" + plural + "Form /> },",
		}, "\n")
	},
	homeNav:       regexp.MustCompile(`(?m)^([ \t]*)<NavLink to="/" label=\{t\('nav\.home'\)\} />\n`),
	mainNav:       "<MainNav />",
	mainNavImport: "import MainNav from './components/MainNav'",
	navAt:         regexp.MustCompile(`(?m)^([ \t]*)\{members && <NavLink to=\{home \+ '/members'\} label=\{t\('orgs\.nav\.members'\)\} />\}[ \t]*\r?\n`),
	navLink: func(path, key string) string {
		return "<NavLink to={home + '/" + path + "'} label={t('" + key + "')} />"
	},
	kindFiles:     pageKindFiles("react", ".tsx"),
	resourceCards: [2]string{"spa-react/ResourceCards.tsx.tmpl", "frontend/src/components/ResourceCards.tsx"},
	showPage:      func(k spaKind) string { return "frontend/src/pages/" + k.plural + "/Show.tsx" },
	kindImports: func(plural string) []string {
		return []string{
			"import " + plural + "Form from './pages/" + plural + "/Form'",
			"import " + plural + "Index from './pages/" + plural + "/Index'",
			"import " + plural + "Show from './pages/" + plural + "/Show'",
		}
	},
	childMarker: "{/* make:crud --parent adds the children's links and lists here. */}",
	sectionUse:  func(component, to string) string { return "<" + component + " to={" + to + "} />" },
	sectionImport: func(component string) string {
		return "import " + component + " from '../../components/" + component + "'"
	},
	landing: spaPatch{"frontend/src/auth.tsx", "frontend/src/auth.tsx: GuestOnly sends a user who logs in to their orgs, useLocation().state?.from ?? '/orgs'",
		func(s string) (string, bool) {
			if strings.Contains(s, "state?.from ?? '/orgs'") {
				return s, true
			}
			const old = "state?.from ?? '/account'"
			if strings.Count(s, old) != 1 {
				return "", false
			}
			s = strings.Replace(s, old, "state?.from ?? '/orgs'", 1)
			return strings.Replace(s, "sent them\n * from, or their account.", "sent them\n * from, or their organizations.", 1), true
		}},
}

// SPALayout is the layout of an SPA in framework, relative to the
// project (frontend/src/Layout.tsx).
func SPALayout(framework string) string { return "frontend/" + spaKits[framework].layout }

// vueOrgs is the Vue SPA's organizations: OrgLayout a component, the
// org's pages its route's children.
var vueOrgs = &spaOrgs{
	files: [][2]string{
		{"spa-vue/orgs.ts.tmpl", "frontend/src/orgs.ts"},
		{"spa-vue/components/OrgLayout.vue.tmpl", "frontend/src/components/OrgLayout.vue"},
		{"spa-vue/components/MainNav.vue.tmpl", "frontend/src/components/MainNav.vue"},
		{"vue/components/ProofFields.vue.tmpl", "frontend/src/components/ProofFields.vue"},
		{"vue/components/InlineProof.vue.tmpl", "frontend/src/components/InlineProof.vue"},
		{"spa-vue/pages/Orgs/Index.vue.tmpl", "frontend/src/pages/Orgs/Index.vue"},
		{"spa-vue/pages/Orgs/InvitationLink.vue.tmpl", "frontend/src/pages/Orgs/InvitationLink.vue"},
		{"spa-vue/pages/Org/Overview.vue.tmpl", "frontend/src/pages/Org/Overview.vue"},
		{"spa-vue/pages/Org/Members.vue.tmpl", "frontend/src/pages/Org/Members.vue"},
		{"spa-vue/pages/Org/Teams.vue.tmpl", "frontend/src/pages/Org/Teams.vue"},
		{"spa-vue/pages/Org/Team.vue.tmpl", "frontend/src/pages/Org/Team.vue"},
		{"spa-vue/pages/Org/Settings.vue.tmpl", "frontend/src/pages/Org/Settings.vue"},
	},
	routes: `{ path: 'orgs', component: OrgsIndex, meta: { user: true } },
{ path: 'invitations', component: InvitationLink },
{
  path: 'orgs/:org',
  component: OrgLayout,
  meta: { user: true },
  children: [
    { path: '', component: OrgOverview },
    { path: 'members', component: OrgMembers },
    { path: 'teams', component: OrgTeams },
    { path: 'teams/:id', component: OrgTeam },
    { path: 'settings', component: OrgSettings },
  ],
},`,
	imports: []string{
		"import OrgLayout from './components/OrgLayout.vue'",
		"import OrgsIndex from './pages/Orgs/Index.vue'",
		"import InvitationLink from './pages/Orgs/InvitationLink.vue'",
		"import OrgOverview from './pages/Org/Overview.vue'",
		"import OrgMembers from './pages/Org/Members.vue'",
		"import OrgTeams from './pages/Org/Teams.vue'",
		"import OrgTeam from './pages/Org/Team.vue'",
		"import OrgSettings from './pages/Org/Settings.vue'",
	},
	page:    "OrgsIndex",
	guarded: [3]string{"frontend/src/main.ts", "guardRoutes(", "guardRoutes(router), before the app uses the router"},
	kindsAt: regexp.MustCompile(`(?m)^([ \t]*)\{ path: 'members', component: OrgMembers \},[ \t]*\r?\n`),
	kindRoutes: func(list, own, plural string) string {
		return strings.Join([]string{
			"{ path: '" + list + "', component: " + plural + "Index },",
			"{ path: '" + list + "/new', component: " + plural + "Form },",
			"{ path: '" + own + "/:id', component: " + plural + "Show },",
			"{ path: '" + own + "/:id/edit', component: " + plural + "Form },",
		}, "\n")
	},
	homeNav:       regexp.MustCompile(`(?m)^([ \t]*)<NavLink to="/" :label="t\('nav\.home'\)" />[ \t]*\r?\n`),
	mainNav:       "<MainNav />",
	mainNavImport: "import MainNav from './components/MainNav.vue'",
	navImport:     regexp.MustCompile(`(?m)^import NavLink from '\./components/NavLink\.vue'\r?\n`),
	navAt:         regexp.MustCompile(`(?m)^([ \t]*)<NavLink v-if="org\.can\.view_members" :to="home \+ '/members'" :label="t\('orgs\.nav\.members'\)" />[ \t]*\r?\n`),
	navLink: func(path, key string) string {
		return "<NavLink :to=\"home + '/" + path + "'\" :label=\"t('" + key + "')\" />"
	},
	landing: spaPatch{"frontend/src/auth.ts", "frontend/src/auth.ts: a user who logs in goes to their orgs: '/orgs' in place of '/account' in guardRoutes' guest check and in loggedIn",
		func(s string) (string, bool) {
			const guard, after = "if (to.meta.guest && user.value) return '/account'", ": '/account')"
			if !strings.Contains(s, guard) && !strings.Contains(s, after) && strings.Contains(s, "'/orgs'") {
				return s, true
			}
			if strings.Count(s, guard) != 1 || strings.Count(s, after) != 1 {
				return "", false
			}
			s = strings.Replace(s, guard, "if (to.meta.guest && user.value) return '/orgs'", 1)
			s = strings.Replace(s, after, ": '/orgs')", 1)
			s = strings.Replace(s, "a logged-in\n    // user goes to their account.", "a logged-in\n    // user goes to their orgs.", 1)
			return strings.Replace(s, "sent the visitor from, or their account.", "sent the visitor from, or their orgs.", 1), true
		}},
	kindFiles:     pageKindFiles("vue", ".vue"),
	resourceCards: [2]string{"spa-vue/ResourceCards.vue.tmpl", "frontend/src/components/ResourceCards.vue"},
	showPage:      func(k spaKind) string { return "frontend/src/pages/" + k.plural + "/Show.vue" },
	kindImports: func(plural string) []string {
		return []string{
			"import " + plural + "Form from './pages/" + plural + "/Form.vue'",
			"import " + plural + "Index from './pages/" + plural + "/Index.vue'",
			"import " + plural + "Show from './pages/" + plural + "/Show.vue'",
		}
	},
	childMarker: "<!-- make:crud --parent adds the children's links and lists here. -->",
	sectionUse:  func(component, to string) string { return "<" + component + " :to=\"" + to + "\" />" },
	sectionImport: func(component string) string {
		return "import " + component + " from '../../components/" + component + ".vue'"
	},
}

// pageKindFiles are the React and Vue SPAs' pages of an org kind:
// frontend/src/pages/<Plural>/Index, Show and Form, and a child's
// section, frontend/src/components/<Plural>Section.
func pageKindFiles(framework, ext string) func(k spaKind) [][2]string {
	return func(k spaKind) [][2]string {
		var files [][2]string
		for _, page := range []string{"Index", "Show", "Form"} {
			files = append(files, [2]string{"spa-" + framework + "/" + page + ext + ".tmpl", "frontend/src/pages/" + k.plural + "/" + page + ext})
		}
		if k.child {
			files = append(files, [2]string{"spa-" + framework + "/Section" + ext + ".tmpl", "frontend/src/components/" + k.plural + "Section" + ext})
		}
		return files
	}
}

// svelteOrgRoutes is the folder of the Svelte SPA's org pages: under
// (user), whose layout checks the login.
const svelteOrgRoutes = "frontend/src/routes/(user)/orgs/"

// svelteOrgs is the Svelte SPA's organizations: SvelteKit's folders, the
// org of the URL the data of its folder's layout (+layout.ts), which the
// header reads from page.data; the pages load theirs in +page.ts and
// load it again after a change (refreshAll).
var svelteOrgs = &spaOrgs{
	files: [][2]string{
		{"spa-svelte/orgs.svelte.ts.tmpl", "frontend/src/lib/orgs.svelte.ts"},
		{"spa-svelte/components/MainNav.svelte.tmpl", "frontend/src/lib/components/MainNav.svelte"},
		{"spa-svelte/components/ProofFields.svelte.tmpl", "frontend/src/lib/components/ProofFields.svelte"},
		{"spa-svelte/components/InlineProof.svelte.tmpl", "frontend/src/lib/components/InlineProof.svelte"},
		{"spa-svelte/routes/orgs/+page.ts.tmpl", svelteOrgRoutes + "+page.ts"},
		{"spa-svelte/routes/orgs/+page.svelte.tmpl", svelteOrgRoutes + "+page.svelte"},
		{"spa-svelte/routes/invitations/+page.svelte.tmpl", "frontend/src/routes/invitations/+page.svelte"},
		{"spa-svelte/routes/orgs/[org]/+layout.ts.tmpl", svelteOrgRoutes + "[org]/+layout.ts"},
		{"spa-svelte/routes/orgs/[org]/+page.svelte.tmpl", svelteOrgRoutes + "[org]/+page.svelte"},
		{"spa-svelte/routes/orgs/[org]/members/+page.ts.tmpl", svelteOrgRoutes + "[org]/members/+page.ts"},
		{"spa-svelte/routes/orgs/[org]/members/+page.svelte.tmpl", svelteOrgRoutes + "[org]/members/+page.svelte"},
		{"spa-svelte/routes/orgs/[org]/teams/+page.ts.tmpl", svelteOrgRoutes + "[org]/teams/+page.ts"},
		{"spa-svelte/routes/orgs/[org]/teams/+page.svelte.tmpl", svelteOrgRoutes + "[org]/teams/+page.svelte"},
		{"spa-svelte/routes/orgs/[org]/teams/[id]/+page.ts.tmpl", svelteOrgRoutes + "[org]/teams/[id]/+page.ts"},
		{"spa-svelte/routes/orgs/[org]/teams/[id]/+page.svelte.tmpl", svelteOrgRoutes + "[org]/teams/[id]/+page.svelte"},
		{"spa-svelte/routes/orgs/[org]/settings/+page.ts.tmpl", svelteOrgRoutes + "[org]/settings/+page.ts"},
		{"spa-svelte/routes/orgs/[org]/settings/+page.svelte.tmpl", svelteOrgRoutes + "[org]/settings/+page.svelte"},
	},
	guarded:       [3]string{"frontend/src/routes/(user)/+layout.ts", "requireUser(", "requireUser(url) in its load"},
	homeNav:       regexp.MustCompile(`(?m)^([ \t]*)<NavLink to="/" label=\{t\('nav\.home'\)\} />[ \t]*\r?\n`),
	mainNav:       "<MainNav />",
	mainNavImport: "import MainNav from '#lib/components/MainNav.svelte'",
	navImport:     regexp.MustCompile(`(?m)^[ \t]*import NavLink from '#lib/components/NavLink\.svelte'\r?\n`),
	navAt:         regexp.MustCompile(`(?m)^([ \t]*)\{#if org\.can\.view_members\}<NavLink to=\{home \+ '/members'\} label=\{t\('orgs\.nav\.members'\)\} />\{/if\}[ \t]*\r?\n`),
	navLink: func(path, key string) string {
		return "<NavLink to={home + '/" + path + "'} label={t('" + key + "')} />"
	},
	landing: svelteLanding,
	more:    []spaPatch{svelteReturnPatch},
	kindFiles: func(k spaKind) [][2]string {
		list, own := svelteOrgRoutes+"[org]/"+svelteRoute(k.list)+"/", svelteOrgRoutes+"[org]/"+svelteRoute(k.own)+"/[id]/"
		files := [][2]string{
			{"spa-svelte/index.ts.tmpl", list + "+page.ts"},
			{"spa-svelte/Index.svelte.tmpl", list + "+page.svelte"},
			{"spa-svelte/new.svelte.tmpl", list + "new/+page.svelte"},
			{"spa-svelte/show.ts.tmpl", own + "+page.ts"},
			{"spa-svelte/Show.svelte.tmpl", own + "+page.svelte"},
			{"spa-svelte/edit.ts.tmpl", own + "edit/+page.ts"},
			{"spa-svelte/edit.svelte.tmpl", own + "edit/+page.svelte"},
			{"spa-svelte/Form.svelte.tmpl", "frontend/src/lib/components/" + k.plural + "Form.svelte"},
		}
		if k.child {
			files = append(files, [2]string{"spa-svelte/Section.svelte.tmpl", "frontend/src/lib/components/" + k.plural + "Section.svelte"})
		}
		return files
	},
	resourceCards: [2]string{"spa-svelte/ResourceCards.svelte.tmpl", "frontend/src/lib/components/ResourceCards.svelte"},
	showPage: func(k spaKind) string {
		return svelteOrgRoutes + "[org]/" + svelteRoute(k.own) + "/[id]/+page.svelte"
	},
	childMarker: "<!-- make:crud --parent adds the children's links and lists here. -->",
	sectionUse:  func(component, to string) string { return "<" + component + " to={" + to + "} />" },
	sectionImport: func(component string) string {
		return "import " + component + " from '#lib/components/" + component + ".svelte'"
	},
}

// svelteLanding sends a user who logs in to their orgs: '/orgs' in place
// of '/account' in auth.svelte.ts' guestOnly and loggedIn.
var svelteLanding = spaPatch{"frontend/src/lib/auth.svelte.ts", "frontend/src/lib/auth.svelte.ts: a user who logs in goes to their orgs, '/orgs' in place of '/account' in guestOnly and loggedIn",
	func(s string) (string, bool) {
		const guest, after = "redirect(307, '/account')", "returnTo ?? '/account'"
		if !strings.Contains(s, guest) && !strings.Contains(s, after) && strings.Contains(s, "'/orgs'") {
			return s, true
		}
		if strings.Count(s, guest) != 1 || strings.Count(s, after) != 1 {
			return "", false
		}
		s = strings.Replace(s, guest, "redirect(307, '/orgs')", 1)
		s = strings.Replace(s, after, "returnTo ?? '/orgs'", 1)
		s = strings.Replace(s, "a logged-in user goes to the account.", "a logged-in user goes to their orgs.", 1)
		return strings.Replace(s, "sent the visitor from, or their account.", "sent the visitor from, or their orgs.", 1), true
	}}

// svelteReturnPatch adds returnAfterLogin to auth.svelte.ts, which the
// invitation's page calls before its links to logging in and
// registering, to come back: whatever the app made of the landing.
var svelteReturnPatch = spaPatch{"frontend/src/lib/auth.svelte.ts", "frontend/src/lib/auth.svelte.ts: the invitation's page (routes/invitations) needs returnAfterLogin, which sets the page a visitor goes to after logging in (returnTo, as requireUser does):\n" + strings.TrimSuffix(svelteReturn, "\n"),
	func(s string) (string, bool) {
		if strings.Contains(s, "export function returnAfterLogin(") {
			return s, true
		}
		if !strings.Contains(s, "let returnTo") {
			return "", false
		}
		return strings.TrimRight(s, "\n") + "\n\n" + svelteReturn, true
	}}

// svelteReturn is the Svelte SPA's returnAfterLogin.
const svelteReturn = `/**
 * returnAfterLogin is where a visitor goes after logging in or
 * registering, as from a page requireUser guards (anetos make:orgs: the
 * invitation's page, before its links to them).
 */
export function returnAfterLogin(to: string) {
  returnTo = to
}
`

// SPAOrgsPages says where make:orgs writes the org pages of an SPA in
// framework, under frontend/src: their folders and their shared module
// (pages/Orgs, pages/Org, orgs.tsx); "" where it writes none.
func SPAOrgsPages(framework string) string {
	o := spaKits[framework].orgs
	if o == nil {
		return ""
	}
	module := strings.TrimPrefix(o.files[0][1], "frontend/src/")
	if !spaKits[framework].table {
		return "routes/(user)/orgs, routes/invitations, " + module
	}
	return "pages/Orgs, pages/Org, " + module
}
