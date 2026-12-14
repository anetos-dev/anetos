// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAddRolePermissions(t *testing.T) {
	src := `package access

var Roles = []rbac.Role{
	{Name: Member, Title: "Member", Permissions: []rbac.Permission{}, In: []string{orgs.Kind}},
	{Name: Lead, Permissions: []rbac.Permission{ViewProjects}},
	{Name: Editor, Permissions: []rbac.Permission{
		ViewProjects, EditProjects,
	}},
}
`
	for _, c := range []struct {
		role  string
		perms []string
		want  string
	}{
		{"Member", []string{"ManageTags"}, "Permissions: []rbac.Permission{ManageTags}"},
		{"Lead", []string{"ViewTasks", "EditTasks"}, "Permissions: []rbac.Permission{ViewProjects, ViewTasks, EditTasks}"},
		{"Editor", []string{"ViewTasks"}, "\t\tViewProjects, EditProjects,\n\t\tViewTasks,\n\t}},"},
		{"Lead", []string{"ViewProjects"}, "Permissions: []rbac.Permission{ViewProjects}}"}, // has it
	} {
		out, ok := addRolePermissions([]byte(src), c.role, c.perms)
		if !ok || !strings.Contains(string(out), c.want) {
			t.Errorf("%s += %v: %v\n%s", c.role, c.perms, ok, out)
		}
	}
	if _, ok := addRolePermissions([]byte(src), "Viewer", []string{"X"}); ok {
		t.Error("found a role that isn't there")
	}
	if _, ok := addRolePermissions(nil, "Member", []string{"X"}); ok {
		t.Error("found a role in no file")
	}
}

func TestAddOwnedModel(t *testing.T) {
	src := `package main

import (
	"example.com/team/app/models"
)

func ownedModels(reg *rbac.Registry, o *orgs.Orgs) error {
	return nil
}
`
	out, ok := addOwnedModel([]byte(src), "example.com/team", "Project", `reg.DeclareResource("project", orgs.Kind, access.ViewProjects)`)
	if !ok {
		t.Fatal("not added")
	}
	for _, want := range []string{"\t\"example.com/team/app/access\"\n\t\"example.com/team/app/models\"", "if err := reg.DeclareResource(\"project\", orgs.Kind, access.ViewProjects); err != nil {\n\t\treturn err\n\t}\n\treturn o.Own(models.Project{})\n}"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	out, ok = addOwnedModel(out, "example.com/team", "Task", "")
	if !ok || !strings.Contains(string(out), "return o.Own(models.Project{}, models.Task{})") {
		t.Errorf("a child: %v\n%s", ok, out)
	}
	again, ok := addOwnedModel(out, "example.com/team", "Task", "")
	if !ok || string(again) != string(out) {
		t.Errorf("twice: %v\n%s", ok, again)
	}
	edited := strings.Replace(string(out), "return o.Own(models.Project{}, models.Task{})", "return errors.Join(o.Own(models.Project{}), o.Own(models.Task{}))", 1)
	if _, ok := addOwnedModel([]byte(edited), "example.com/team", "Tag", ""); ok {
		t.Error("changed an ownedModels the app wrote its own way")
	}
}

func TestAddOrgRoutesCall(t *testing.T) {
	web := `package routes

func Orgs(r *web.Router, sessions *session.Manager, a *auth.Auth[*models.User], o *orgs.Orgs) {
	in := o.Group(loggedIn)
	in.Get("/overview", home.Overview).Name("orgs.home")
}
`
	out, ok := addOrgRoutesCall([]byte(web), "Projects(in, a)", false)
	if !ok || !strings.Contains(string(out), "\n\t// The org's own data (anetos make:crud --org).\n\tProjects(in, a) // anetos make:crud --org\n}") {
		t.Fatalf("web: %v\n%s", ok, out)
	}
	out, ok = addOrgRoutesCall(out, "Tasks(in)", false)
	if !ok || !strings.Contains(string(out), "Projects(in, a) // anetos make:crud --org\n\tTasks(in)       // anetos make:crud --org\n}") {
		t.Errorf("web, second: %v\n%s", ok, out)
	}
	if again, ok := addOrgRoutesCall(out, "Tasks(in)", false); !ok || string(again) != string(out) {
		t.Errorf("twice: %v\n%s", ok, again)
	}
	api := `package routes

func Orgs(r *web.Router, a *auth.Auth[*models.User], sessions *session.Manager, o *orgs.Orgs) {
	api := r.Group("/api/v1", spa, a.TokenMiddleware).As("api.")
	in := o.Group(account)
}
`
	out, ok = addOrgRoutesCall([]byte(api), "Projects(res, a)", true)
	if !ok || !strings.Contains(string(out), "\tres := o.Group(api.Group(\"\", a.Require))\n\tProjects(res, a) // anetos make:crud --org\n}") {
		t.Errorf("api: %v\n%s", ok, out)
	}
	if _, ok := addOrgRoutesCall([]byte(strings.Replace(web, "in := o.Group(loggedIn)", "org := o.Group(loggedIn)", 1)), "Tasks(in)", false); ok {
		t.Error("called with a group Orgs doesn't have")
	}
}

func TestAddOrgNavLinkAndChildUse(t *testing.T) {
	nav := "templ orgNav() {\n\t@orgLink(\"members.index\", \"members.*\", i18n.T(ctx, \"orgs.nav.members\"))\n}\n"
	link := `@orgLink("tags.index", "tags.*", i18n.T(ctx, "tags.title"))`
	out, ok := addOrgNavLink([]byte(nav), link)
	if !ok || !strings.Contains(string(out), "\t"+link+"\n\t@orgLink(\"members.index\"") {
		t.Errorf("nav: %v\n%s", ok, out)
	}
	page := "templ ProjectPage(row models.Project) {\n\t@Layout(row.Name) {\n\t\t" + childMarker + "\n\t}\n}\n\ntempl ProjectForm(row models.Project) {\n\t" + childMarker + "\n}\n"
	out, ok = addChildUse([]byte(page), "ProjectPage", "@ProjectTasks(row)")
	if !ok || !strings.Contains(string(out), "\t\t@ProjectTasks(row)\n\t\t"+childMarker+"\n\t}\n}\n\ntempl ProjectForm") {
		t.Errorf("page: %v\n%s", ok, out)
	}
	if _, ok := addChildUse([]byte(strings.Replace(page, "\t\t"+childMarker, "", 1)), "ProjectPage", "@ProjectTasks(row)"); ok {
		t.Error("used in a page without the marker (the next component's doesn't count)")
	}
}

// TestInertiaOrgEdits checks the react stack's edits of make:orgs (the
// layout's nav and route params) and make:crud --parent (a parent's props
// field) on the files as anetos new and the generators write them, with
// LF and CRLF: each keeps the file's line endings and, run again, changes
// nothing.
func TestInertiaOrgEdits(t *testing.T) {
	stack := inertiaStacks["react"]
	layout, err := templates.ReadFile("templates/new/react/frontend/src/Layout.tsx.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	props := "package handlers\n\ntype ProjectProps struct {\n\tItem    ProjectItem `json:\"item\"`\n\tBackURL string      `json:\"backUrl\"`\n\t" + childPropsMarker + "\n}\n"
	field := []string{"TasksSection *TasksSection `json:\"tasksSection\"`"}
	for _, eol := range []string{"\n", "\r\n"} {
		lf := filepath.Join(t.TempDir(), "Layout.tsx")
		if err := os.WriteFile(lf, []byte(strings.ReplaceAll(string(layout), "\n", eol)), 0o644); err != nil {
			t.Fatal(err)
		}
		var once string
		for run := range 2 {
			if ok, err := addMainNav(lf, stack); !ok || err != nil {
				t.Fatalf("%q run %d: addMainNav %v %v", eol, run, ok, err)
			}
			if run == 0 {
				once = read(t, lf)
			}
		}
		out := read(t, lf)
		if out != once {
			t.Errorf("%q: the second run changed the layout", eol)
		}
		for _, want := range []string{stack.mainNav, stack.routeParams, "setRoutePrefix, setRouteParams"} {
			if strings.Count(out, want) != 1 {
				t.Errorf("%q: the layout has %d %q:\n%s", eol, strings.Count(out, want), want, out)
			}
		}
		if eol == "\n" && strings.Contains(out, "\r") || eol == "\r\n" && strings.Count(out, "\n") != strings.Count(out, "\r\n") {
			t.Errorf("%q: the layout's line endings changed", eol)
		}

		src := strings.ReplaceAll(props, "\n", eol)
		first, ok := insertBeforeLine([]byte(src), markerLine(childPropsMarker), field, true)
		second, ok2 := insertBeforeLine(first, markerLine(childPropsMarker), field, true)
		if !ok || !ok2 || string(first) != string(second) || strings.Count(string(first), "TasksSection *TasksSection") != 1 {
			t.Errorf("%q: props %v %v:\n%s\n%s", eol, ok, ok2, first, second)
		}
		if eol == "\r\n" && strings.Count(string(first), "\n") != strings.Count(string(first), "\r\n") {
			t.Errorf("the props' CRLF line endings changed:\n%q", first)
		}
	}
	// An import already holding setRouteParams doesn't get it twice.
	lf := filepath.Join(t.TempDir(), "Layout.tsx")
	had := strings.Replace(string(layout), "setRoutePrefix", "setRoutePrefix, setRouteParams", 1)
	if err := os.WriteFile(lf, []byte(had), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := addMainNav(lf, stack); !ok || err != nil {
		t.Fatalf("addMainNav %v %v", ok, err)
	}
	if out := read(t, lf); strings.Count(out, "setRouteParams") != 2 {
		t.Errorf("the layout names setRouteParams %d times, not 2 (import, call):\n%s", strings.Count(out, "setRouteParams"), out)
	}
}

// TestInertiaOrgEditsSvelte checks make:orgs' edits of a svelte project:
// MainNav in Layout.svelte, the org's slug in routes.ts (whose route()
// reads the page), with LF and CRLF, twice.
func TestInertiaOrgEditsSvelte(t *testing.T) {
	stack := inertiaStacks["svelte"]
	layout, err := templates.ReadFile("templates/new/svelte/frontend/src/Layout.svelte.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	routes, err := templates.ReadFile("templates/new/svelte/frontend/src/routes.ts.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	for _, eol := range []string{"\n", "\r\n"} {
		dir := t.TempDir()
		lf, rf := filepath.Join(dir, "Layout.svelte"), filepath.Join(dir, "routes.ts")
		for f, src := range map[string][]byte{lf: layout, rf: routes} {
			if err := os.WriteFile(f, []byte(strings.ReplaceAll(string(src), "\n", eol)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for run := range 2 {
			if ok, err := addMainNav(lf, stack); !ok || err != nil {
				t.Fatalf("%q run %d: addMainNav %v %v", eol, run, ok, err)
			}
			if ok, err := addErrorFlashTo(lf, stack); !ok || err != nil {
				t.Fatalf("%q run %d: addErrorFlashTo %v %v", eol, run, ok, err)
			}
		}
		l, r := read(t, lf), read(t, rf)
		for _, want := range []string{stack.mainNav, stack.mainNavImport, stack.errorFlash} {
			if strings.Count(l, want) != 1 {
				t.Errorf("%q: the layout has %d %q:\n%s", eol, strings.Count(l, want), want, l)
			}
		}
		if strings.Contains(l, "NavLink") {
			t.Errorf("%q: the layout keeps NavLink:\n%s", eol, l)
		}
		for _, want := range []string{stack.routeParams, "setRoutePrefix, setRouteParams"} {
			if strings.Count(r, want) != 1 {
				t.Errorf("%q: routes.ts has %d %q:\n%s", eol, strings.Count(r, want), want, r)
			}
		}
		for name, out := range map[string]string{"layout": l, "routes.ts": r} {
			if eol == "\r\n" && strings.Count(out, "\n") != strings.Count(out, "\r\n") || eol == "\n" && strings.Contains(out, "\r") {
				t.Errorf("%q: %s's line endings changed", eol, name)
			}
		}
	}
	// Without routes.ts, the layout is left alone.
	dir := t.TempDir()
	lf := filepath.Join(dir, "Layout.svelte")
	if err := os.WriteFile(lf, layout, 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := addMainNav(lf, stack); ok || err != nil {
		t.Errorf("addMainNav without routes.ts: %v %v", ok, err)
	}
	if read(t, lf) != string(layout) {
		t.Error("addMainNav without routes.ts changed the layout")
	}
}

// TestMakeOrgCrudOptions checks the options make:crud refuses before it
// reads the project, and that it needs make:orgs.
func TestMakeOrgCrudOptions(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		opts OrgCrudOptions
		want string
	}{
		{OrgCrudOptions{Kind: "resource", Parent: "Project"}, "don't go together"},
		{OrgCrudOptions{}, "give --org"},
		{OrgCrudOptions{Kind: "secret"}, "give resource, open or shared"},
		{OrgCrudOptions{Kind: "resource", Nesting: "full"}, "--nesting is for a child"},
		{OrgCrudOptions{Parent: "Project", Nesting: "deep"}, "give shallow, full or inline"},
		{OrgCrudOptions{Kind: "resource"}, "make:orgs"},
	} {
		if _, err := MakeOrgCrud(dir, "Item", []string{"name:string"}, c.opts, time.Now()); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v, want %q", c.opts, err, c.want)
		}
	}
}
