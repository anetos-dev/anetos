// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// The CSS kits of the frontends (design D407, D408): the react, vue and
// svelte stacks and the SPAs write one set of components per framework,
// whose markup the kit chooses when it is written. frontKitClasses holds
// each kit's classes by role, read by the three frameworks' templates
// through projectData.C and Cls; where a kit's structure differs, the
// templates test .Kit. The classes are the web stack's kits' (views/ui).

// frontKitPackages are the npm packages a kit adds to a frontend's
// package.json (devDependencies), at its CSS framework's version.
var frontKitPackages = map[string][]string{
	"pico":      {"@picocss/pico"},
	"bootstrap": {"bootstrap"},
	"bulma":     {"bulma"},
	"tailwind":  {"tailwindcss", "@tailwindcss/vite"},
}

// FrontKitPackages are the npm packages of kit for a frontend's
// package.json, name → version range: none for the starter theme and
// plain HTML.
func FrontKitPackages(kit string) map[string]string {
	m := map[string]string{}
	for _, p := range frontKitPackages[kit] {
		m[p] = "^" + KitVersions[kit]
	}
	return m
}

// frontKitClasses are the kits' classes by role. A role a kit lacks has
// no class.
var frontKitClasses = map[string]map[string]string{
	"anetos": {
		"header": "topbar", "header-inner": "container", "brand": "brand", "nav": "nav", "nav-end": "nav-end",
		"main": "container", "footer": "site-footer", "footer-inner": "container", "languages": "languages",
		"page-header": "page-header", "lead": "muted", "narrow": "narrow", "stack": "stack", "cluster": "cluster",
		"card": "card", "card-header": "card-header", "auth-card": "card auth-card",
		"empty": "empty", "note": "muted", "sr-only": "sr-only",
		"field": "field", "hint": "hint", "error": "error", "check": "check", "actions": "form-actions",
		"table-wrap": "table-wrap", "actions-cell": "actions", "details": "details", "prewrap": "prewrap",
		"pagination": "pagination",
	},
	"none": {},
	"pico": {
		"header": "container", "header-inner": "topbar", "brand": "brand", "nav-end": "nav-end",
		"main": "container", "footer": "container site-footer", "languages": "languages",
		"page-header": "page-header", "narrow": "narrow", "stack": "stack", "cluster": "cluster",
		"card": "card", "card-header": "card-header", "auth-card": "card auth-card",
		"empty": "empty", "note": "muted", "sr-only": "sr-only",
		"field": "field", "hint": "hint", "error": "error", "check": "check", "actions": "form-actions",
		"table-wrap": "overflow-auto", "actions-cell": "actions", "details": "details", "prewrap": "prewrap",
		"pagination": "pagination", "page-status": "muted",
	},
	"bootstrap": {
		"header": "navbar navbar-expand-md bg-body-tertiary border-bottom", "header-inner": "container",
		"brand": "navbar-brand fw-semibold", "nav": "me-auto", "nav-list": "navbar-nav",
		"nav-end": "navbar-nav ms-md-auto align-items-md-center gap-md-2", "nav-item": "nav-item",
		"main": "container py-4", "footer": "border-top py-3 text-body-secondary small", "footer-inner": "container",
		"languages-list": "nav mt-1", "language-item": "nav-item", "language-link": "nav-link link-secondary px-0 me-3 py-1",
		"page-header": "d-flex flex-wrap align-items-center justify-content-between gap-3 mb-4", "page-title": "h3 mb-0",
		"lead": "text-body-secondary mb-0", "narrow": "narrow", "stack": "vstack gap-3",
		"cluster": "d-flex flex-wrap align-items-center gap-2",
		"card":    "card mb-4", "card-body": "card-body", "card-title": "h5 card-title mb-3",
		"card-header": "d-flex flex-wrap align-items-center justify-content-between gap-2 mb-3", "card-header-title": "h5 mb-0",
		"auth-card": "card auth-card mx-auto my-3", "auth-card-body": "card-body p-4", "auth-card-title": "h4 mb-3",
		"empty": "text-center text-body-secondary border rounded p-5", "note": "text-body-secondary", "sr-only": "visually-hidden",
		"field": "mb-3", "label": "form-label", "hint": "form-text", "error": "invalid-feedback d-block",
		"check": "form-check", "check-input": "form-check-input", "check-label": "form-check-label",
		"actions":    "d-flex flex-wrap align-items-center gap-3 mt-3",
		"table-wrap": "table-responsive position-relative mb-3", "table": "table align-middle mb-0", "actions-cell": "text-end text-nowrap",
		"details": "row mb-0", "dt": "col-sm-4 col-lg-3 text-body-secondary", "dd": "col-sm-8 col-lg-9", "prewrap": "prewrap",
		"pagination-list": "pagination justify-content-center", "page-item": "page-item", "page-link": "page-link",
		"page-status-item": "page-item disabled", "page-status": "page-link",
	},
	"bulma": {
		"header": "navbar has-shadow", "header-inner": "container", "header-brand": "navbar-brand",
		"brand": "navbar-item has-text-weight-bold", "nav": "navbar-start", "nav-link": "navbar-item",
		"nav-end": "navbar-end", "nav-item": "navbar-item",
		"main": "section", "main-inner": "container content", "footer": "footer py-5", "footer-inner": "container has-text-grey is-size-7",
		"languages": "mt-1", "language-link": "has-text-grey mr-4",
		"page-header": "is-flex is-flex-wrap-wrap is-align-items-center is-justify-content-space-between is-gap-3 mb-5",
		"page-title":  "title is-4 mb-0", "lead": "has-text-grey mt-1", "narrow": "narrow",
		"stack": "is-flex is-flex-direction-column is-gap-3", "cluster": "is-flex is-flex-wrap-wrap is-align-items-center is-gap-2",
		"card": "box", "card-title": "title is-5",
		"card-header":       "is-flex is-flex-wrap-wrap is-align-items-center is-justify-content-space-between is-gap-2 mb-4",
		"card-header-title": "title is-5 mb-0", "auth-card": "box auth-card", "auth-card-title": "title is-4",
		"empty": "empty has-text-centered has-text-grey p-6", "note": "has-text-grey mb-4", "sr-only": "is-sr-only",
		"form": "mb-4", "field": "field", "label": "label", "control": "control", "hint": "help", "error": "help is-danger",
		"check": "checkbox", "actions": "is-flex is-flex-wrap-wrap is-align-items-center is-gap-3 mt-5",
		"table-wrap": "table-container is-relative", "table": "table is-fullwidth is-hoverable", "actions-cell": "has-text-right",
		"details": "details", "dt": "has-text-weight-semibold has-text-grey", "prewrap": "prewrap",
		"pagination": "pagination is-centered mt-5", "page-prev": "pagination-previous", "page-next": "pagination-next",
		"pagination-list": "pagination-list", "page-status": "pagination-ellipsis",
	},
	"tailwind": {
		"header":       "border-b border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900",
		"header-inner": "mx-auto flex max-w-5xl flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3",
		"brand":        "font-semibold text-zinc-900 hover:no-underline dark:text-zinc-100",
		"nav":          "flex flex-wrap items-center gap-x-4 gap-y-1 text-sm",
		"nav-link":     "text-zinc-600 hover:text-zinc-900 hover:no-underline aria-[current=page]:font-medium aria-[current=page]:text-zinc-900 dark:text-zinc-400 dark:hover:text-zinc-100 dark:aria-[current=page]:text-zinc-100",
		"nav-end":      "ms-auto flex flex-wrap items-center gap-x-4 gap-y-1 text-sm",
		"main":         "mx-auto max-w-5xl px-4 py-8", "footer": "border-t border-zinc-200 dark:border-zinc-800",
		"footer-inner": "mx-auto max-w-5xl px-4 py-6 text-sm text-zinc-500 dark:text-zinc-400",
		"languages":    "mt-1 flex flex-wrap gap-x-4 gap-y-1", "language-link": "hover:text-zinc-900 dark:hover:text-zinc-100",
		"page-header": "mb-6 flex flex-wrap items-center justify-between gap-4", "page-title": "m-0",
		"lead": "mt-1 mb-0 text-zinc-600 dark:text-zinc-400", "narrow": "max-w-2xl", "stack": "flex flex-col gap-4 [&>*]:m-0",
		"cluster":    "flex flex-wrap items-center gap-2 [&_input:not([type=hidden])]:w-auto [&_input:not([type=hidden])]:flex-1",
		"card":       "mb-6 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs dark:border-zinc-800 dark:bg-zinc-900",
		"card-title": "mb-4", "card-header": "mb-4 flex flex-wrap items-center justify-between gap-2",
		"auth-card":       "mx-auto my-6 max-w-sm rounded-xl border border-zinc-200 bg-white p-6 shadow-xs dark:border-zinc-800 dark:bg-zinc-900",
		"auth-card-title": "mb-5 text-xl",
		"empty":           "rounded-xl border border-dashed border-zinc-300 px-4 py-10 text-center text-zinc-500 dark:border-zinc-700 dark:text-zinc-400",
		"note":            "text-sm text-zinc-500 dark:text-zinc-400", "sr-only": "sr-only",
		"field": "mb-4", "label": "mb-1 block text-sm font-medium", "hint": "mt-1 mb-0 text-sm text-zinc-500 dark:text-zinc-400",
		"error": "mt-1 mb-0 text-sm text-red-600 dark:text-red-400", "check": "inline-flex items-center gap-2 text-sm",
		"actions":    "mt-6 flex flex-wrap items-center gap-3",
		"table-wrap": "relative mb-4 overflow-x-auto rounded-xl border border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900",
		"table":      "w-full text-sm", "actions-cell": "whitespace-nowrap text-end [&>*+*]:ms-2",
		"details": "m-0 grid gap-x-6 gap-y-1 sm:grid-cols-[minmax(8rem,max-content)_1fr] sm:gap-y-2",
		"dt":      "text-sm font-medium text-zinc-500 dark:text-zinc-400", "dd": "m-0 mb-2 min-w-0 break-words sm:mb-0",
		"prewrap": "whitespace-pre-wrap", "pagination": "mt-6 flex items-center justify-center gap-4 text-sm",
		"page-status": "text-zinc-500 dark:text-zinc-400",
	},
}

// KitName is the kit's CSS framework's name for people (CSSName).
func (d projectData) KitName() string { return CSSName(d.Kit) }

// C is the kit's classes of role ("" for none): for a frontend's
// component templates. A role no kit has is a template's typo: an error.
func (d projectData) C(role string) (string, error) {
	for _, m := range frontKitClasses {
		if _, ok := m[role]; ok {
			return frontKitClasses[d.Kit][role], nil
		}
	}
	return "", fmt.Errorf("no kit has the role %q", role)
}

// Cls is role's class attribute with a space before it (className= in
// React, class= in Vue and Svelte), "" when the kit has no class for it.
func (d projectData) Cls(role string) (string, error) {
	c, err := d.C(role)
	if c == "" || err != nil {
		return "", err
	}
	attr := "class"
	if d.Framework == "react" {
		attr = "className"
	}
	return " " + attr + `="` + c + `"`, nil
}

// FrontKitRecordFile is where a frontend stack's or SPA's project records
// its kit (design D411), as views/ui/css.json does a web project's.
const FrontKitRecordFile = "frontend/css.json"

// frontKitThemes are the kits' stylesheets of a frontend, written as its
// theme.css: the web stack's app.css (which imports the CSS framework's
// from npm in a frontend), Tailwind's its own.
var frontKitThemes = map[string]string{
	"anetos":    "templates/kits/anetos/public/static/app.css.tmpl",
	"none":      "templates/kits/none/public/static/app.css.tmpl",
	"pico":      "templates/kits/pico/public/static/app.css.tmpl",
	"bootstrap": "templates/kits/bootstrap/public/static/app.css.tmpl",
	"bulma":     "templates/kits/bulma/public/static/app.css.tmpl",
	"tailwind":  "templates/frontkits/tailwind.css.tmpl",
}

// renderFrontKit renders the kit's files of a frontend (d.Kit, in
// d.Framework; an SPA when d.SPA, else an Inertia stack's): the
// components and theme.css, paths relative to the project.
func renderFrontKit(d projectData) ([]KitFile, error) {
	if !slices.Contains(Kits, d.Kit) {
		return nil, fmt.Errorf("scaffold: no CSS framework %q (choose from %s)", d.Kit, strings.Join(Kits, ", "))
	}
	d.KitVersion = KitVersions[d.Kit]
	look, err := fs.ReadFile(templates, "templates/frontkits/look.tmpl")
	if err != nil {
		return nil, err
	}
	k := spaKits[d.Framework]
	theme := "frontend/src/theme.css"
	if d.SPA {
		theme = "frontend/" + k.lib + "/theme.css"
	}
	var files []KitFile
	for _, ui := range frontUI(d.Framework, d.SPA) {
		if plainUI(ui) {
			continue
		}
		b, err := render("templates/new/"+d.Framework+"/frontend/"+ui+".tmpl", string(look), d)
		if err != nil {
			return nil, err
		}
		to := "frontend/" + ui
		if d.SPA {
			to = "frontend/" + k.uiFile(ui)
		}
		files = append(files, KitFile{to, b})
	}
	b, err := render(frontKitThemes[d.Kit], "", d)
	if err != nil {
		return nil, err
	}
	return append(files, KitFile{theme, b}), nil
}

// plainUI reports whether ui, a component of frontUI's, has no kit
// markup: Svelte's Title, whose SPA template has the app's name, which
// css:use can't know. It isn't the kit's: the project writes it once.
func plainUI(ui string) bool { return path.Base(ui) == "Title.svelte" }

// renderPlainUI renders the SPA's components that aren't the kit's
// (plainUI), for a new SPA: an Inertia stack's are its stack's files.
func renderPlainUI(d projectData) ([]KitFile, error) {
	var files []KitFile
	for _, ui := range frontUI(d.Framework, true) {
		if !plainUI(ui) {
			continue
		}
		b, err := render("templates/new/"+d.Framework+"/frontend/"+ui+".tmpl", "", d)
		if err != nil {
			return nil, err
		}
		files = append(files, KitFile{"frontend/" + spaKits[d.Framework].uiFile(ui), b})
	}
	return files, nil
}

// frontUI are a framework's component templates, relative to
// templates/new/<framework>/frontend (without .tmpl): the SPA's are its
// kit's (spaKit.ui), an Inertia stack's every file of components/ui.
func frontUI(framework string, spa bool) []string {
	if spa {
		return spaKits[framework].ui
	}
	dir := inertiaStacks[framework].ui
	if !strings.HasSuffix(dir, "/") {
		return []string{dir} // React's file
	}
	var ui []string
	root := "templates/new/" + framework + "/frontend/"
	_ = fs.WalkDir(templates, root+strings.TrimSuffix(dir, "/"), func(src string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			ui = append(ui, strings.TrimSuffix(strings.TrimPrefix(src, root), ".tmpl"))
		}
		return err
	})
	return ui
}

// isFrontUI reports whether rel (a stack template's path in the project)
// is a component of the framework's kit, which renderFrontKit writes.
func isFrontUI(framework, rel string) bool {
	ui := "frontend/" + inertiaStacks[framework].ui
	return (rel == ui || strings.HasSuffix(ui, "/") && strings.HasPrefix(rel, ui)) && !plainUI(rel)
}

// DevDeps is a frontend's package.json devDependencies, the lines inside
// the object: pairs (a package's name, then its version, which gets a ^,
// (a ~ kept) and the kit's packages, sorted by name as npm writes them.
func (d projectData) DevDeps(pairs ...string) (string, error) {
	if len(pairs)%2 != 0 {
		return "", fmt.Errorf("DevDeps: a package without its version")
	}
	deps := FrontKitPackages(d.Kit)
	for i := 0; i < len(pairs); i += 2 {
		v := pairs[i+1]
		if !strings.HasPrefix(v, "~") {
			v = "^" + v
		}
		deps[pairs[i]] = v
	}
	names := slices.Sorted(maps.Keys(deps))
	var b strings.Builder
	for i, n := range names {
		fmt.Fprintf(&b, "    %q: %q", n, deps[n])
		if i < len(names)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}

// FrontKitFramework is the framework of the project's frontend whose kit
// css:use switches (design D411): an Inertia stack's ([InertiaFramework])
// or the scaffold's SPA's ([SPAFramework]), with spa set for an SPA; ""
// for a project without one.
func FrontKitFramework(root string) (framework string, spa bool) {
	if fw := InertiaFramework(root); fw != "" {
		return fw, false
	}
	if fw := SPAFramework(root); fw != "" {
		return fw, true
	}
	return "", false
}

// readFrontKitRecord reads frontend/css.json, as ReadKitRecord reads a
// web project's: its files can only be the frontend's.
func readFrontKitRecord(root string) (KitRecord, error) {
	var r KitRecord
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(FrontKitRecordFile)))
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("%s: %w: %w", FrontKitRecordFile, ErrBadKitRecord, err)
	}
	if r.Kit == "" {
		return r, fmt.Errorf("%s: %w: it names no CSS framework", FrontKitRecordFile, ErrBadKitRecord)
	}
	for rel := range r.Files {
		if path.Clean(rel) != rel || !filepath.IsLocal(filepath.FromSlash(rel)) || !strings.HasPrefix(rel, "frontend/src/") {
			return r, fmt.Errorf("%s: %w: %q isn't a file of frontend/src", FrontKitRecordFile, ErrBadKitRecord, rel)
		}
	}
	return r, nil
}

// ReadFrontKitRecord is the project's frontend/css.json; an error
// wrapping fs.ErrNotExist when it has none.
func ReadFrontKitRecord(root string) (KitRecord, error) { return readFrontKitRecord(root) }

// UseFrontKit switches the CSS framework of the frontend (an Inertia
// stack's, or the scaffold's SPA) in root to kit, as UseKit does a web
// project's (design D411): the components and theme.css written, the
// old kit's files it lacks removed, frontend/css.json rewritten; then the
// kit's packages in package.json and, to or from Tailwind, its plugin in
// vite.config.ts (what it can't change in them is in the change's
// Manual). The same refusals as UseKit's. It installs nothing: the
// caller runs the package manager.
func UseFrontKit(root, kit string, force bool) (KitChange, error) {
	var c KitChange
	if !slices.Contains(Kits, kit) {
		return c, fmt.Errorf("no CSS framework %q (choose from %s)", kit, strings.Join(Kits, ", "))
	}
	framework, spa := FrontKitFramework(root)
	if framework == "" {
		return c, errors.New("the project's frontend isn't one anetos wrote")
	}
	c.To = kit
	old, err := readFrontKitRecord(root)
	recorded := err == nil
	switch {
	case recorded:
		c.From = old.Kit
	case (errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrBadKitRecord)) && force:
		old = KitRecord{Files: map[string]string{}}
	case errors.Is(err, fs.ErrNotExist):
		return c, ErrNoFrontKitRecord
	default:
		return c, err
	}
	name := filepath.Base(root)
	if abs, err := filepath.Abs(root); err == nil {
		name = filepath.Base(abs)
	}
	d := projectData{Title: title(name), Kit: kit, Framework: framework, SPA: spa, Inertia: !spa}
	if spa {
		d.Entry = spaKits[framework].entry
	} else {
		d.Entry = inertiaStacks[framework].entry
	}
	files, err := renderFrontKit(d)
	if err != nil {
		return c, err
	}
	next := map[string][]byte{}
	for _, f := range files {
		next[f.Rel] = f.Content
	}
	changed := func(rel string) bool {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if fi, err := os.Lstat(p); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return true
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return false
		}
		if nb, ok := next[rel]; ok && sameText(b, nb) {
			return false
		}
		want, ok := old.Files[rel]
		return !ok || digest(b) != want
	}
	for rel := range next {
		if changed(rel) {
			c.Changed = append(c.Changed, rel)
		}
	}
	for rel := range old.Files {
		if _, kept := next[rel]; !kept {
			if changed(rel) {
				c.Changed = append(c.Changed, rel)
			}
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
				c.Removed = append(c.Removed, rel)
			}
		}
	}
	sort.Strings(c.Changed)
	sort.Strings(c.Removed)
	if len(c.Changed) > 0 && !force {
		return c, ErrKitChanged
	}
	for _, f := range files {
		p := filepath.Join(root, filepath.FromSlash(f.Rel))
		if b, err := os.ReadFile(p); err == nil && sameText(b, f.Content) {
			if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() {
				continue
			}
		}
		if err := writeReplace(p, f.Content); err != nil {
			return c, err
		}
		c.Written = append(c.Written, f.Rel)
	}
	for _, rel := range c.Removed {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(rel))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return c, err
		}
	}
	rec := newKitRecord(kit, files).fileAt(FrontKitRecordFile)
	if err := writeReplace(filepath.Join(root, filepath.FromSlash(rec.Rel)), rec.Content); err != nil {
		return c, err
	}
	// A layout made before v0.7 has the starter theme's classes, not the
	// components the kits write (Header, Nav…), so the kit styles its
	// pages but not its header.
	layout := InertiaLayout(framework)
	if spa {
		layout = "frontend/" + spaKits[framework].layout
	}
	if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(layout))); err == nil && !bytes.Contains(b, []byte("<Header")) {
		hint := layout + ": made before anetos v0.7, it keeps the starter theme's classes: make it of the components (Header, Nav, HeaderLink, NavEnd, NavItem, Main, Footer, Languages, LanguageLink), as a new project's is, with nav.menu and nav.languages in the catalogs; make:auth's AccountMenu and SocialButtons too"
		if !spa {
			hint += " (a new layout's language links read the languages shared prop, which the translations guide adds)"
		}
		c.Manual = append(c.Manual, hint)
	}
	// package.json: the old kit's packages out (without a record, every
	// other kit's), the new one's in.
	var drop []string
	for _, k := range Kits {
		if k != kit && (!recorded || k == c.From) {
			drop = append(drop, frontKitPackages[k]...)
		}
	}
	for _, p := range frontKitPackages[kit] {
		drop = slices.DeleteFunc(drop, func(d string) bool { return d == p })
	}
	pkg := filepath.Join(root, "frontend", "package.json")
	if b, err := os.ReadFile(pkg); err == nil {
		out, ok := setDevDependencies(b, drop, FrontKitPackages(kit))
		switch {
		case !ok:
			c.Manual = append(c.Manual, "frontend/package.json: "+packagesText(kit))
		case !bytes.Equal(out, b):
			if err := writeReplace(pkg, out); err != nil {
				return c, err
			}
			c.Written = append(c.Written, "frontend/package.json")
		}
	}
	vite := filepath.Join(root, "frontend", "vite.config.ts")
	if b, err := os.ReadFile(vite); err == nil {
		out, ok := setTailwindPlugin(b, kit == "tailwind")
		switch {
		case !ok && kit == "tailwind":
			c.Manual = append(c.Manual, "frontend/vite.config.ts: import tailwindcss from '@tailwindcss/vite', and tailwindcss() first in plugins")
		case !ok:
			c.Manual = append(c.Manual, "frontend/vite.config.ts: remove the tailwindcss() plugin and its import")
		case !bytes.Equal(out, b):
			if err := writeReplace(vite, out); err != nil {
				return c, err
			}
			c.Written = append(c.Written, "frontend/vite.config.ts")
		}
	}
	return c, nil
}

// ErrNoFrontKitRecord is UseFrontKit's error for a frontend without
// frontend/css.json and without force.
var ErrNoFrontKitRecord = errors.New("the project has no " + FrontKitRecordFile + ", so changed files can't be told apart")

// packagesText says which packages a frontend of kit has: for what to
// change by hand.
func packagesText(kit string) string {
	pkgs := FrontKitPackages(kit)
	if len(pkgs) == 0 {
		return "no CSS framework's packages in devDependencies (" + strings.Join(slices.Concat(frontKitPackages["pico"], frontKitPackages["bootstrap"], frontKitPackages["bulma"], frontKitPackages["tailwind"]), ", ") + ")"
	}
	var s []string
	for _, n := range slices.Sorted(maps.Keys(pkgs)) {
		s = append(s, fmt.Sprintf("%q: %q", n, pkgs[n]))
	}
	return "devDependencies " + strings.Join(s, ", ") + ", and no other CSS framework's"
}

// depLine is a line of a package.json dependency object: "name": "version".
var depLine = regexp.MustCompile(`^([ \t]*)"([^"]+)":[ \t]*"[^"]*",?[ \t]*\r?$`)

// setDevDependencies takes drop's packages out of package.json's
// devDependencies and puts add's in, sorted as npm writes them, but for
// those the app has in dependencies (its own use: Bootstrap's scripts,
// say), which it leaves there; the file's other lines stay as they are.
// It reports false for a package.json whose objects aren't one entry a
// line (as anetos and npm write them).
func setDevDependencies(src []byte, drop []string, add map[string]string) ([]byte, bool) {
	nl := string(newline(src))
	lines := strings.Split(string(src), "\n")
	open := func(name string) int {
		for i, l := range lines {
			if strings.TrimSpace(strings.TrimSuffix(l, "\r")) == `"`+name+`": {` {
				return i
			}
		}
		return -1
	}
	// entries reads the object opening at line i: its entries' lines, and
	// the line closing it.
	entries := func(i int) (map[string]string, int, string, bool) {
		m := map[string]string{}
		indent := ""
		for j := i + 1; j < len(lines); j++ {
			l := strings.TrimSuffix(lines[j], "\r")
			if t := strings.TrimSpace(l); t == "}" || t == "}," {
				return m, j, indent, true
			}
			g := depLine.FindStringSubmatch(l)
			if g == nil {
				return nil, 0, "", false
			}
			indent = g[1]
			m[g[2]] = strings.TrimSuffix(strings.TrimSpace(l), ",")
		}
		return nil, 0, "", false
	}
	// rewrite puts m's entries between lines i and end, sorted.
	rewrite := func(i, end int, m map[string]string, indent string) {
		names := slices.Sorted(maps.Keys(m))
		var body []string
		for k, n := range names {
			l := indent + m[n]
			if k < len(names)-1 {
				l += ","
			}
			body = append(body, l+strings.TrimSuffix(nl, "\n"))
		}
		lines = slices.Concat(lines[:i+1], body, lines[end:])
	}
	if i := open("dependencies"); i >= 0 {
		m, _, _, ok := entries(i)
		if !ok {
			return nil, false
		}
		add = maps.Clone(add)
		for n := range m {
			delete(add, n)
		}
	}
	i := open("devDependencies")
	if i < 0 {
		if len(add) > 0 {
			return nil, false // nothing to add them to
		}
		return []byte(strings.Join(lines, "\n")), true
	}
	m, end, indent, ok := entries(i)
	if !ok {
		return nil, false
	}
	if indent == "" {
		indent = strings.Repeat(" ", 4)
	}
	for _, d := range drop {
		delete(m, d)
	}
	for n, v := range add {
		m[n] = fmt.Sprintf("%q: %q", n, v)
	}
	rewrite(i, end, m, indent)
	return []byte(strings.Join(lines, "\n")), true
}

// tailwindImport is vite.config.ts's import of Tailwind's plugin.
const tailwindImport = "import tailwindcss from '@tailwindcss/vite'"

// setTailwindPlugin adds Tailwind's plugin to vite.config.ts (on, first
// in plugins) or takes it out; it reports false where the config's shape
// isn't anetos's (an import of defineConfig from vite, plugins: [ …).
func setTailwindPlugin(src []byte, on bool) ([]byte, bool) {
	s := string(src)
	nl := string(newline(src))
	has := strings.Contains(s, tailwindImport)
	other := strings.Contains(s, "@tailwindcss/vite") || regexp.MustCompile(`\btailwindcss\(`).MatchString(s)
	switch {
	case on && other, !on && !other: // on: anetos's import, or one in the app's own format
		return src, true
	case !on && !has:
		return nil, false // the plugin in another shape than anetos's: by hand
	case !on:
		s = strings.Replace(s, tailwindImport+nl, "", 1)
		s = strings.Replace(s, "tailwindcss(), ", "", 1)
		s = regexp.MustCompile(`(?m)^[ \t]*tailwindcss\(\),[ \t]*\r?\n`).ReplaceAllString(s, "")
		return []byte(s), !strings.Contains(s, "tailwindcss")
	}
	at := regexp.MustCompile(`(?m)^import \{ defineConfig \} from 'vite'`).FindStringIndex(s)
	plugins := regexp.MustCompile(`(?m)^([ \t]*)plugins: \[(\r?\n)?`).FindStringSubmatchIndex(s)
	if at == nil || plugins == nil {
		return nil, false
	}
	var add string
	if plugins[4] >= 0 { // a plugin a line
		add = s[plugins[2]:plugins[3]] + "  tailwindcss()," + nl
	} else {
		add = "tailwindcss(), "
	}
	s = s[:plugins[1]] + add + s[plugins[1]:]
	return []byte(s[:at[0]] + tailwindImport + nl + s[at[0]:]), true
}
