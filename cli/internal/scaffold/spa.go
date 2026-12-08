// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// SPAFramework returns the framework of an API project's single-page app
// written by [AddSPA] ("react"), read from the project's files: the
// SPA the app serves, React Router in its package.json and its route
// table, src/routes.tsx. "" for an SPA without a framework or none.
func SPAFramework(root string) string {
	if !ServesSPA(root) {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(root, "frontend", "package.json"))
	if err != nil || !bytes.Contains(b, []byte(`"react-router"`)) {
		return ""
	}
	if _, err := os.Stat(filepath.Join(root, "frontend", "src", "routes.tsx")); err != nil {
		return ""
	}
	return "react"
}

// spaAuthRoutes are the account pages' routes, which make:auth adds to
// the SPA's routes.tsx: the emails link to /reset-password and
// /verify-email (AUTH_CLIENT_URL).
const spaAuthRoutes = `{ path: 'login', element: <GuestOnly><Login /></GuestOnly> },
{ path: 'register', element: <GuestOnly><Register /></GuestOnly> },
{ path: 'forgot-password', element: <GuestOnly><ForgotPassword /></GuestOnly> },
{ path: 'reset-password', element: <ResetPassword /> },
{ path: 'verify-email', element: <VerifyEmail /> },
{ path: 'account', element: <RequireUser><Account /></RequireUser> },
{ path: 'account/two-factor', element: <RequireUser><TwoFactor /></RequireUser> },`

var spaAuthImports = []string{
	"import { GuestOnly, RequireUser } from './auth'",
	"import Account from './pages/Auth/Account'",
	"import ForgotPassword from './pages/Auth/ForgotPassword'",
	"import Login from './pages/Auth/Login'",
	"import Register from './pages/Auth/Register'",
	"import ResetPassword from './pages/Auth/ResetPassword'",
	"import TwoFactor from './pages/Auth/TwoFactor'",
	"import VerifyEmail from './pages/Auth/VerifyEmail'",
}

// spaAuthFiles are make:auth's pages for an SPA in framework:
// templates/auth/spa-<framework>, for frontend/src (its locales/ for
// locales/en).
func spaAuthFiles(framework string) ([]file, error) {
	dir := "templates/auth/spa-" + framework
	var files []file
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
	return files, err
}

// addSPAAuth writes make:auth's pages into the API project's SPA in
// framework (design D394): [spaAuthFiles], then puts the pages in the
// app: AuthProvider around the router in src/main.tsx, their routes in
// src/routes.tsx, AccountMenu in the Layout's header. It returns the
// files it wrote and, for a file whose shape it doesn't find (the app's
// own edits), what to add by hand. A file in the way writes nothing.
func addSPAAuth(root, framework string) (created, manual []string, err error) {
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
	patches := []spaPatch{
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
		{"frontend/src/routes.tsx", "frontend/src/routes.tsx: the account pages' routes, before NotFound's:\n" + spaAuthRoutes + "\nwith their imports:\n" + strings.Join(spaAuthImports, "\n"),
			func(s string) (string, bool) {
				if strings.Contains(s, "<Login />") {
					return s, true
				}
				s, ok := addSPARoutes(s, spaAuthRoutes)
				if !ok {
					return "", false
				}
				return addTSImports(s, spaAuthImports...)
			}},
		{"frontend/src/Layout.tsx", "frontend/src/Layout.tsx: <AccountMenu /> in the header (import AccountMenu from './components/AccountMenu')",
			func(s string) (string, bool) {
				if strings.Contains(s, "<AccountMenu") {
					return s, true
				}
				m := accountMenuMarker.FindStringSubmatchIndex(s)
				if m == nil {
					return "", false
				}
				s = s[:m[0]] + s[m[2]:m[3]] + "<AccountMenu />\n" + s[m[1]:]
				return addTSImports(s, "import AccountMenu from './components/AccountMenu'")
			}},
	}
	manual, err = applySPAPatches(root, patches)
	return created, manual, err
}

// routerProviderLine is main.tsx's router, which AuthProvider goes around.
var routerProviderLine = regexp.MustCompile(`(?m)^([ \t]*)<RouterProvider router=\{router\} />\n`)

// accountMenuMarker is the comment anetos new leaves in the Layout's
// header where AccountMenu goes.
var accountMenuMarker = regexp.MustCompile(`(?m)^([ \t]*)\{/\* The account's links \(go tool anetos make:auth adds them\)\. \*/\}\n`)

// notFoundRoute is routes.tsx's last route, which generators add theirs
// before.
var notFoundRoute = regexp.MustCompile(`(?m)^([ \t]*)\{ path: '\*', element: <NotFound /> \},?\n`)

// addSPARoutes puts routes (lines of route objects) before routes.tsx's
// NotFound route, indented as it is.
func addSPARoutes(s, routes string) (string, bool) {
	m := notFoundRoute.FindStringSubmatchIndex(s)
	if m == nil || len(notFoundRoute.FindAllStringIndex(s, -1)) != 1 {
		return "", false
	}
	ind := s[m[2]:m[3]]
	var b strings.Builder
	for l := range strings.SplitSeq(routes, "\n") {
		b.WriteString(ind + l + "\n")
	}
	return s[:m[0]] + b.String() + s[m[0]:], true
}

// lastImport is a TypeScript file's last one-line import.
var lastImport = regexp.MustCompile(`(?m)^import [^\n]* from '[^'\n]+'\n`)

// addTSImports adds import lines after a TypeScript file's last import,
// leaving out those it has.
func addTSImports(s string, imports ...string) (string, bool) {
	all := lastImport.FindAllStringIndex(s, -1)
	if all == nil {
		return "", false
	}
	at := all[len(all)-1][1]
	var add strings.Builder
	for _, imp := range imports {
		if !strings.Contains(s, imp+"\n") {
			add.WriteString(imp + "\n")
		}
	}
	return s[:at] + add.String() + s[at:], true
}

// addSPAPages puts make:crud's pages in the API project's SPA (design
// D395): their routes in src/routes.tsx, before NotFound's, and a link
// to the list after the Layout's header's last NavLink. It returns what
// to add by hand where it doesn't find the files' shape.
func addSPAPages(root string, d crudData) ([]string, error) {
	routes := strings.Join([]string{
		"{ path: '" + d.Path + "', element: <" + d.Plural + "Index /> },",
		"{ path: '" + d.Path + "/new', element: <" + d.Plural + "Form /> },",
		"{ path: '" + d.Path + "/:id', element: <" + d.Plural + "Show /> },",
		"{ path: '" + d.Path + "/:id/edit', element: <" + d.Plural + "Form /> },",
	}, "\n")
	link := "<NavLink to=\"/" + d.Path + "\" label={t('" + d.Key + ".title')} />"
	imports := []string{
		"import " + d.Plural + "Form from './pages/" + d.Plural + "/Form'",
		"import " + d.Plural + "Index from './pages/" + d.Plural + "/Index'",
		"import " + d.Plural + "Show from './pages/" + d.Plural + "/Show'",
	}
	patches := []spaPatch{
		{"frontend/src/routes.tsx", "frontend/src/routes.tsx: the " + d.PluralW + " pages' routes, before NotFound's:\n" + routes + "\nwith their imports:\n" + strings.Join(imports, "\n"),
			func(s string) (string, bool) {
				if strings.Contains(s, "<"+d.Plural+"Index />") {
					return s, true
				}
				s, ok := addSPARoutes(s, routes)
				if !ok {
					return "", false
				}
				return addTSImports(s, imports...)
			}},
		{"frontend/src/Layout.tsx", "frontend/src/Layout.tsx: a link to the list in the header's nav, " + link,
			func(s string) (string, bool) {
				if strings.Contains(s, link) {
					return s, true
				}
				header, _, ok := strings.Cut(s, "</nav>")
				if !ok {
					return "", false
				}
				all := spaNavLinkLine.FindAllStringSubmatchIndex(header, -1)
				if all == nil {
					return "", false
				}
				last := all[len(all)-1]
				return s[:last[1]] + s[last[2]:last[3]] + link + "\n" + s[last[1]:], true
			}},
	}
	return applySPAPatches(root, patches)
}

// spaNavLinkLine is a line of the Layout's header with a NavLink.
var spaNavLinkLine = regexp.MustCompile(`(?m)^([ \t]*)<NavLink to="[^"]*" label=\{[^\n]*\} />\n`)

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
