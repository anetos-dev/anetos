// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/config"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/db/migrate"
	"anetos.dev/anetos/encryption"
)

func init() {
	extra = append(extra, test{"RBACTenants", testRBACTenants})
}

const (
	tnEnter   rbac.Permission = "orgs.enter"
	tnManage  rbac.Permission = "org.manage"
	tnView    rbac.Permission = "projects.view"
	tnEdit    rbac.Permission = "projects.edit"
	tnBilling rbac.Permission = "billing.view"
	tnSite    rbac.Permission = "site.manage"
)

var rbacTables = []string{"rbac_group_grants", "rbac_group_members", "rbac_groups", "rbac_grants", "rbac_roles", "api_tokens"}

// testRBACTenants checks rbac in tenants (an org's projects): chains,
// global grants stopping at the tenant's edge, groups, roles' places,
// visibility, and removing a tenant.
func testRBACTenants(t *testing.T, ctx context.Context) {
	r, err := migrate.NewRunner(d(ctx), []*migrate.Set{auth.Migrations(), rbac.Migrations()}, migrate.WithTable("st_rbact_migrations"))
	check(t, err)
	_, err = r.Up(ctx)
	check(t, err)
	t.Cleanup(func() {
		ctx := context.WithoutCancel(ctx)
		for _, table := range append(slices.Clone(rbacTables), "st_rbact_migrations") {
			_, _ = db.Exec(ctx, "DROP TABLE IF EXISTS "+table)
		}
	})
	reg, err := rbac.NewRegistry([]rbac.Permission{tnEnter, tnManage, tnView, tnEdit, tnBilling, tnSite},
		rbac.Role{Name: "root", Super: true},
		rbac.Role{Name: "support", Permissions: []rbac.Permission{tnEnter, tnView}, In: []string{"global"}},
		rbac.Role{Name: "site-admin", Permissions: []rbac.Permission{tnSite, tnView}, In: []string{"global"}},
		rbac.Role{Name: "org-admin", Permissions: []rbac.Permission{tnManage, tnView, tnEdit}, In: []string{"org"}},
		rbac.Role{Name: "billing", Permissions: []rbac.Permission{tnBilling}, In: []string{"org"}},
		rbac.Role{Name: "editor", Permissions: []rbac.Permission{tnView, tnEdit}, In: []string{"project", "org"}},
		rbac.Role{Name: "auditor", Permissions: []rbac.Permission{tnView}, In: []string{"project"}},
	)
	check(t, err)
	check(t, reg.DeclareTenant("org", tnEnter))
	check(t, reg.DeclareResource("project", "org", tnView))
	check(t, reg.DeclareOpenResource("wiki", "org"))
	ctx = rbac.WithRegistry(ctx, reg)

	orgx, orgz := rbac.ScopeOf("org", 1), rbac.ScopeOf("org", 2)
	project := func(org rbac.Scope, id int) rbac.Scope { return rbac.ChainOf(org, rbac.ScopeOf("project", id)) }
	p1, p2, p4, p5, p6 := project(orgx, 1), project(orgx, 2), project(orgz, 4), project(orgz, 5), project(orgz, 6)

	check(t, rbac.Assign(ctx, "alice", orgx, "org-admin"))
	check(t, rbac.Assign(ctx, "bea", orgx, "billing"))
	check(t, rbac.Assign(ctx, "carl", p1, "editor"))
	check(t, rbac.Assign(ctx, "site", rbac.Global, "site-admin"))
	check(t, rbac.Assign(ctx, "sam", rbac.Global, "support"))
	check(t, rbac.Assign(ctx, "root", rbac.Global, "root"))

	can := func(user string, scope rbac.Scope, p rbac.Permission) bool {
		t.Helper()
		g, err := rbac.Of(ctx, user)
		check(t, err)
		return g.CanIn(scope, p)
	}
	for _, c := range []struct {
		user  string
		scope rbac.Scope
		p     rbac.Permission
		want  bool
	}{
		{"alice", p1, tnEdit, true},  // an org's admin, on its projects
		{"alice", p4, tnEdit, false}, // not on another org's
		{"alice", orgx, tnManage, true},
		{"carl", p1, tnEdit, true},    // on the project he was given
		{"carl", p2, tnView, false},   // not on another one
		{"carl", orgx, tnView, false}, // nor org-wide
		{"bea", p1, tnView, false},
		{"site", rbac.Global, tnSite, true},
		{"site", p1, tnView, false}, // a global role stops at the org's edge
		{"site", orgx, tnView, false},
		{"sam", p4, tnView, true},  // unless the user may enter
		{"sam", p4, tnEdit, false}, // and only with what they hold
		{"root", p5, tnEdit, true}, // a super role holds the entry
		{"nobody", p1, tnView, false},
	} {
		if got := can(c.user, c.scope, c.p); got != c.want {
			t.Errorf("%s CanIn(%s, %s) = %v, want %v", c.user, c.scope, c.p, got, c.want)
		}
	}

	// A resource's scope without its tenant is refused, for checks and
	// grants; so is a role where its In doesn't allow it.
	bare := rbac.ScopeOf("project", 1)
	if g, _ := rbac.Of(ctx, "carl"); g.CanIn(bare, tnEdit) {
		t.Error("a bare project scope allowed a check")
	}
	if err := rbac.Assign(ctx, "carl", bare, "editor"); !errors.Is(err, rbac.ErrInvalidScope) {
		t.Errorf("Assign in a bare project scope: %v", err)
	}
	if err := rbac.Assign(ctx, "carl", rbac.ChainOf(rbac.ScopeOf("project", 1), orgx), "editor"); !errors.Is(err, rbac.ErrInvalidScope) {
		t.Errorf("Assign in a chain with the org last: %v", err)
	}
	if err := rbac.Assign(ctx, "carl", p1, "org-admin"); !errors.Is(err, rbac.ErrRoleNotAllowed) {
		t.Errorf("an org's role on a project: %v", err)
	}
	if err := rbac.Assign(ctx, "carl", rbac.Global, "auditor"); !errors.Is(err, rbac.ErrRoleNotAllowed) {
		t.Errorf("a project's role globally: %v", err)
	}

	// Grants record their tenant: GivenTo, Holders and Scopes give chains.
	given, err := rbac.GivenTo(ctx, "carl")
	check(t, err)
	if want := []rbac.Given{{Scope: p1, Role: "editor"}}; !slices.Equal(given, want) {
		t.Errorf("GivenTo(carl) = %v, want %v", given, want)
	}
	if g, _ := rbac.Of(ctx, "carl"); !slices.Equal(g.Scopes("project"), []rbac.Scope{p1}) || !slices.Equal(g.Roles(p1), []string{"editor"}) {
		t.Errorf("carl's projects %v, roles %v", g.Scopes("project"), g.Roles(p1))
	}
	if got, err := rbac.Assignments(ctx, p1); err != nil || len(got) != 1 || got[0].UserID != "carl" {
		t.Errorf("Assignments(p1) = %v, %v", got, err)
	}

	// Groups: johndoe and janedoe audit p4 and p5; johndoe also
	// researches p5 and p6, as an editor.
	auditors, err := rbac.CreateGroup(ctx, orgz, "Auditors")
	check(t, err)
	researchers, err := rbac.CreateGroup(ctx, orgz, "Researchers")
	check(t, err)
	if _, err := rbac.CreateGroup(ctx, orgz, "auditors"); !errors.Is(err, rbac.ErrGroupExists) {
		t.Errorf("a second auditors group: %v", err)
	}
	if _, err := rbac.CreateGroup(ctx, orgx, "Auditors"); err != nil {
		t.Errorf("the name in another org: %v", err)
	}
	if _, err := rbac.CreateGroup(ctx, p4, "x"); !errors.Is(err, rbac.ErrInvalidGroup) {
		t.Errorf("a group in a project: %v", err)
	}
	check(t, rbac.AddToGroup(ctx, auditors.ID, "johndoe", "janedoe"))
	check(t, rbac.AddToGroup(ctx, researchers.ID, "johndoe"))
	check(t, rbac.AssignGroup(ctx, auditors.ID, p4, "auditor"))
	check(t, rbac.AssignGroup(ctx, auditors.ID, p5, "auditor"))
	check(t, rbac.AssignGroup(ctx, researchers.ID, p5, "editor"))
	check(t, rbac.AssignGroup(ctx, researchers.ID, p6, "editor"))
	if err := rbac.AssignGroup(ctx, auditors.ID, p1, "auditor"); !errors.Is(err, rbac.ErrInvalidGroup) {
		t.Errorf("a group's grant in another org: %v", err)
	}
	for _, c := range []struct {
		user  string
		scope rbac.Scope
		p     rbac.Permission
		want  bool
	}{
		{"johndoe", p4, tnView, true},
		{"johndoe", p4, tnEdit, false},
		{"johndoe", p5, tnEdit, true}, // the union of both groups' roles
		{"johndoe", p6, tnEdit, true},
		{"janedoe", p5, tnView, true},
		{"janedoe", p5, tnEdit, false},
		{"janedoe", p6, tnView, false},
	} {
		if got := can(c.user, c.scope, c.p); got != c.want {
			t.Errorf("%s CanIn(%s, %s) = %v, want %v", c.user, c.scope, c.p, got, c.want)
		}
	}
	if g, _ := rbac.Of(ctx, "johndoe"); !slices.Equal(g.Roles(p5), []string{"auditor", "editor"}) {
		t.Errorf("johndoe's roles on p5: %v", g.Roles(p5))
	}
	if got, err := rbac.GroupsOf(ctx, "johndoe"); err != nil || len(got) != 2 || got[0].Name != "Auditors" || got[0].Tenant != orgz {
		t.Errorf("GroupsOf(johndoe) = %v, %v", got, err)
	}
	if got, err := rbac.GroupMembers(ctx, auditors.ID); err != nil || !slices.Equal(got, []string{"janedoe", "johndoe"}) {
		t.Errorf("GroupMembers(auditors) = %v, %v", got, err)
	}
	if got, err := rbac.GroupAssignments(ctx, p5); err != nil || len(got) != 2 {
		t.Errorf("GroupAssignments(p5) = %v, %v", got, err)
	}
	if users, err := rbac.UsersWith(ctx, p5, tnEdit); err != nil || !slices.Equal(users, []string{"johndoe", "root"}) {
		t.Errorf("UsersWith(p5, edit) = %v, %v", users, err)
	}
	if users, err := rbac.UsersWith(ctx, p1, tnView); err != nil || !slices.Equal(users, []string{"alice", "carl", "root", "sam"}) {
		t.Errorf("UsersWith(p1, view) = %v, %v", users, err) // not site: a global role, without the entry
	}

	// Visibility: by the kind's view permission, org-wide or on the
	// project; an open kind shows to all.
	visible := func(user string, tenant rbac.Scope, kind string) (bool, []string) {
		t.Helper()
		g, err := rbac.Of(ctx, user)
		check(t, err)
		all, ids, err := g.Visible(tenant, kind)
		check(t, err)
		return all, ids
	}
	for _, c := range []struct {
		user   string
		tenant rbac.Scope
		all    bool
		ids    []string
	}{
		{"alice", orgx, true, nil},
		{"bea", orgx, false, nil}, // billing: no view permission
		{"carl", orgx, false, []string{"1"}},
		{"johndoe", orgz, false, []string{"4", "5", "6"}},
		{"janedoe", orgz, false, []string{"4", "5"}},
		{"site", orgz, false, nil},
		{"sam", orgz, true, nil},
	} {
		if all, ids := visible(c.user, c.tenant, "project"); all != c.all || !slices.Equal(ids, c.ids) {
			t.Errorf("%s sees projects of %s: all %v, %v; want %v, %v", c.user, c.tenant, all, ids, c.all, c.ids)
		}
	}
	if all, _ := visible("bea", orgx, "wiki"); !all {
		t.Error("an open kind isn't seen by all")
	}
	if g, _ := rbac.Of(ctx, "carl"); true {
		if _, _, err := g.Visible(orgx, "task"); !errors.Is(err, rbac.ErrInvalidScope) {
			t.Errorf("Visible of an undeclared kind: %v", err)
		}
	}

	// Grants limited to one resource: nothing outside its chain, at most
	// the user's own grants within it.
	limited := func(user string, to rbac.Scope) *rbac.Grants {
		t.Helper()
		g, err := rbac.Of(ctx, user)
		check(t, err)
		return g.LimitTo(to)
	}
	al := limited("alice", p1)
	if !al.CanIn(p1, tnEdit) || !al.CanIn(rbac.ChainOf(p1, rbac.ScopeOf("env", 1)), tnEdit) || al.CanIn(p2, tnView) ||
		al.CanIn(orgx, tnManage) || al.HasRoleIn(orgx, "org-admin") || len(al.Roles(orgx)) != 0 || al.Can(tnView) {
		t.Error("alice limited to p1: her org-wide role counts on p1 only")
	}
	if all, ids, err := al.Visible(orgx, "project"); err != nil || all || !slices.Equal(ids, []string{"1"}) {
		t.Errorf("alice limited to p1 sees projects %v %v %v", all, ids, err)
	}
	if all, ids, err := al.Visible(orgx, "wiki"); err != nil || all || ids != nil {
		t.Errorf("alice limited to p1 sees wikis %v %v %v", all, ids, err)
	}
	if all, ids, err := al.Visible(orgz, "project"); err != nil || all || ids != nil {
		t.Errorf("alice limited to p1 sees orgz's projects %v %v %v", all, ids, err)
	}
	if _, _, err := al.Visible(orgx, "task"); !errors.Is(err, rbac.ErrInvalidScope) {
		t.Errorf("Visible of an undeclared kind, limited: %v", err)
	}
	if limit, ok := al.Limit(); !ok || limit != p1 {
		t.Errorf("Limit: %v %v", limit, ok)
	}
	if g, _ := rbac.Of(ctx, "alice"); func() bool { _, ok := g.Limit(); return ok }() || !g.CanIn(orgx, tnManage) {
		t.Error("LimitTo changed the grants it was called on")
	}
	jl := limited("johndoe", p5)
	if !jl.CanIn(p5, tnEdit) || jl.CanIn(p4, tnView) || !slices.Equal(jl.Scopes("project"), []rbac.Scope{p5}) || !slices.Equal(jl.Roles(p5), []string{"auditor", "editor"}) {
		t.Errorf("johndoe limited to p5: scopes %v", jl.Scopes("project"))
	}
	if cl := limited("carl", p2); cl.CanIn(p2, tnView) || cl.CanIn(p1, tnView) {
		t.Error("carl limited to p2, which he can't see")
	}
	if all, ids, _ := limited("carl", p2).Visible(orgx, "project"); all || ids != nil {
		t.Errorf("carl limited to p2 sees %v %v", all, ids)
	}
	if sl := limited("sam", p4); !sl.CanIn(p4, tnView) || sl.Can(tnEnter) {
		t.Error("sam (support) limited to p4: his entry counts there, not globally")
	}
	for name, g := range map[string]*rbac.Grants{
		"an org":             limited("alice", orgx),
		"a bare project":     limited("alice", bare),
		"global":             limited("root", rbac.Global),
		"an undeclared kind": limited("alice", rbac.ChainOf(orgx, rbac.ScopeOf("task", 1))),
		"another resource":   al.LimitTo(p2),
	} {
		all, ids, _ := g.Visible(orgx, "project")
		if g.CanIn(p1, tnView) || g.CanIn(p2, tnView) || g.CanIn(orgx, tnView) || g.Can(tnSite) || all || ids != nil {
			t.Errorf("grants limited to %s allow something", name)
		}
	}
	if same := al.LimitTo(p1); !same.CanIn(p1, tnEdit) {
		t.Error("limiting again to the same resource")
	}

	// Who may change a group's members: those who could give all it has.
	k, _ := encryption.ParseKey(encryption.GenerateKey())
	enc, _ := encryption.NewEncrypter(k)
	cfg, err := auth.LoadConfig(nil)
	check(t, err)
	a, err := auth.NewWithConfig(cfg, auth.Users[stAuthUser]{
		ByID:    func(_ context.Context, id string) (stAuthUser, error) { return stAuthUser{id}, nil },
		ByLogin: func(context.Context, string) (stAuthUser, error) { return stAuthUser{}, auth.ErrUserNotFound },
	}, enc)
	check(t, err)
	check(t, rbac.Assign(ctx, "zed", orgz, "org-admin"))
	for _, c := range []struct {
		as    string
		group int64
		ok    bool
	}{
		{"zed", researchers.ID, true},     // an org's admin may give editor on its projects
		{"johndoe", researchers.ID, true}, // he holds editor on p5 and p6 himself
		{"janedoe", researchers.ID, false},
		{"alice", researchers.ID, false}, // another org's admin
	} {
		err := rbac.AuthorizeGroup(a.WithUser(ctx, c.as), c.group)
		if (err == nil) != c.ok || err != nil && !errors.Is(err, auth.ErrForbidden) {
			t.Errorf("%s AuthorizeGroup(%d): %v", c.as, c.group, err)
		}
	}
	if err := rbac.AuthorizeRole(a.WithUser(ctx, "zed"), p4, "editor"); err != nil {
		t.Errorf("an org's admin giving editor on its project: %v", err)
	}
	if err := rbac.AuthorizeRole(a.WithUser(ctx, "carl"), p2, "editor"); !errors.Is(err, auth.ErrForbidden) {
		t.Errorf("a project's editor giving editor on another: %v", err)
	}
	if err := rbac.AuthorizeOver(a.WithUser(ctx, "zed"), "johndoe"); err != nil {
		t.Errorf("an org's admin over a member of its teams: %v", err)
	}
	if err := rbac.AuthorizeOver(a.WithUser(ctx, "alice"), "johndoe"); !errors.Is(err, auth.ErrForbidden) {
		t.Errorf("another org's admin over johndoe: %v", err)
	}

	// A token without the entry stops a global grant at the edge; a
	// resource's scope without its tenant is the app's bug, not a 403.
	samView, _, err := a.CreateToken(ctx, stAuthUser{"sam"}, "view", []string{string(tnView)}, 0)
	check(t, err)
	samAll, _, err := a.CreateToken(ctx, stAuthUser{"sam"}, "all", []string{"*"}, 0)
	check(t, err)
	var viaToken, seesAll bool
	var bareErr error
	h := a.TokenMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		viaToken = rbac.CanIn(r.Context(), p4, tnView)
		bareErr = rbac.AuthorizeIn(r.Context(), rbac.ScopeOf("project", 4), tnView)
		g, err := rbac.Current(r.Context())
		check(t, err)
		seesAll, _, err = g.Visible(orgz, "project")
		check(t, err)
	}))
	for _, c := range []struct {
		token string
		want  bool
	}{{samView, false}, {samAll, true}} {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+c.token)
		h.ServeHTTP(httptest.NewRecorder(), req)
		if viaToken != c.want || seesAll != c.want {
			t.Errorf("sam's token %q on p4: %v, sees all %v; want %v", c.token[:4], viaToken, seesAll, c.want)
		}
		var status interface{ HTTPStatus() int }
		if !errors.Is(bareErr, rbac.ErrInvalidScope) || errors.Is(bareErr, auth.ErrForbidden) || !errors.As(bareErr, &status) || status.HTTPStatus() != http.StatusInternalServerError {
			t.Errorf("AuthorizeIn of a bare project scope: %v", bareErr)
		}
	}

	// A group's change is seen at once inside an operation, which
	// otherwise keeps what it read.
	app, err := anetos.New(anetos.WithSource(config.Map{}), anetos.WithLogOutput(io.Discard))
	check(t, err)
	appReg, err := rbac.New(app, reg.Permissions(), reg.Roles()...)
	check(t, err)
	check(t, appReg.DeclareTenant("org", tnEnter))
	check(t, appReg.DeclareResource("project", "org", tnView))
	unit, end := app.StartOperation(ctx, anetos.Operation{Kind: "job", Name: "test"})
	defer end()
	unitCan := func() bool {
		g, err := rbac.Of(unit, "kai")
		check(t, err)
		return g.CanIn(p4, tnView)
	}
	if unitCan() {
		t.Fatal("kai can view p4")
	}
	check(t, rbac.AddToGroup(unit, auditors.ID, "kai"))
	if !unitCan() {
		t.Error("joining a group isn't seen in the operation")
	}
	check(t, rbac.UnassignGroup(unit, auditors.ID, p4, "auditor"))
	if unitCan() {
		t.Error("a group's role taken away is still seen in the operation")
	}
	check(t, rbac.AssignGroup(unit, auditors.ID, p4, "auditor"))
	check(t, rbac.RemoveFromGroup(unit, auditors.ID, "kai"))
	// Sync with no roles is seen too.
	check(t, rbac.Assign(unit, "kai", orgz, "org-admin"))
	g, err := rbac.Of(unit, "kai")
	check(t, err)
	if !g.CanIn(orgz, tnManage) {
		t.Fatal("kai isn't orgz's admin")
	}
	check(t, rbac.Sync(unit, "kai", orgz))
	if g, _ := rbac.Of(unit, "kai"); g.CanIn(orgz, tnManage) {
		t.Error("Sync with no roles isn't seen in the operation")
	}

	// The same scope's ID in two tenants: two grants, each in its own.
	web1, web2 := rbac.ChainOf(orgx, rbac.ScopeOf("project", "web")), rbac.ChainOf(orgz, rbac.ScopeOf("project", "web"))
	check(t, rbac.Assign(ctx, "vic", web1, "editor", "editor"))
	check(t, rbac.Assign(ctx, "vic", web2, "auditor"))
	if !can("vic", web1, tnEdit) || !can("vic", web2, tnView) || can("vic", web2, tnEdit) {
		t.Error("vic's grants on web in two orgs")
	}
	if given, _ := rbac.GivenTo(ctx, "vic"); len(given) != 2 {
		t.Errorf("GivenTo(vic) = %v", given)
	}
	check(t, rbac.Unassign(ctx, "vic", web2, "auditor"))
	if !can("vic", web1, tnEdit) {
		t.Error("Unassign in one org took the other's")
	}

	// A group of no tenant: its global grants count in a tenant only with
	// the entry, as a user's do.
	staff, err := rbac.CreateGroup(ctx, rbac.Global, "Staff")
	check(t, err)
	check(t, rbac.AddToGroup(ctx, staff.ID, "gina", "gil"))
	check(t, rbac.GrantGroup(ctx, staff.ID, rbac.Global, tnView))
	if can("gina", p1, tnView) || !can("gina", rbac.Global, tnView) {
		t.Error("a global group's grant without the entry")
	}
	check(t, rbac.GrantGroup(ctx, staff.ID, rbac.Global, tnEnter))
	if !can("gina", p1, tnView) || can("gina", p1, tnEdit) {
		t.Error("a global group's grant with the entry")
	}
	if users, err := rbac.UsersWith(ctx, p1, tnView); err != nil || !slices.Contains(users, "gil") {
		t.Errorf("UsersWith(p1) through a global group: %v, %v", users, err)
	}
	if err := rbac.UnassignGroup(ctx, staff.ID, p1, "auditor"); !errors.Is(err, rbac.ErrInvalidGroup) {
		t.Errorf("UnassignGroup outside the group's tenant: %v", err)
	}
	if err := rbac.RevokeGroup(ctx, 999999, rbac.Global, tnView); !errors.Is(err, rbac.ErrUnknownGroup) {
		t.Errorf("RevokeGroup of an unknown group: %v", err)
	}
	if _, err := rbac.CreateGroup(ctx, rbac.Global, "Café"); err != nil {
		t.Error(err)
	}
	if _, err := rbac.CreateGroup(ctx, rbac.Global, "Cafe"); err != nil {
		t.Errorf("Cafe beside Café: %v", err)
	}
	if _, err := rbac.CreateGroup(ctx, rbac.Global, "CAFÉ"); !errors.Is(err, rbac.ErrGroupExists) {
		t.Errorf("CAFÉ beside Café: %v", err)
	}
	if err := rbac.RenameGroup(ctx, staff.ID, "cafe"); !errors.Is(err, rbac.ErrGroupExists) {
		t.Errorf("renaming to cafe: %v", err)
	}

	// RemoveScope takes groups' grants too.
	check(t, rbac.AssignGroup(ctx, auditors.ID, p6, "auditor"))
	if !can("johndoe", p6, tnView) {
		t.Fatal("auditors on p6")
	}
	check(t, rbac.RemoveScope(ctx, p6))
	if can("johndoe", p6, tnView) {
		t.Error("RemoveScope left a group's grant")
	}

	// A role deleted, then created again, doesn't revive groups' grants.
	check(t, rbac.CreateRole(ctx, rbac.Role{Name: "approver", Permissions: []rbac.Permission{tnView}}))
	check(t, rbac.AssignGroup(ctx, auditors.ID, orgz, "approver"))
	check(t, rbac.DeleteRole(ctx, "approver"))
	check(t, rbac.CreateRole(ctx, rbac.Role{Name: "approver", Permissions: []rbac.Permission{tnManage}}))
	if can("johndoe", orgz, tnManage) {
		t.Error("a deleted role came back for a group's members")
	}
	check(t, rbac.DeleteRole(ctx, "approver"))

	// A role whose In narrowed can still be taken away.
	check(t, rbac.CreateRole(ctx, rbac.Role{Name: "helper", Permissions: []rbac.Permission{tnView}}))
	check(t, rbac.Assign(ctx, "hal", orgz, "helper"))
	check(t, rbac.UpdateRole(ctx, rbac.Role{Name: "helper", Permissions: []rbac.Permission{tnView}, In: []string{"project"}}))
	if err := rbac.AuthorizeRolesOf(a.WithUser(ctx, "zed"), orgz, "hal"); err != nil {
		t.Errorf("taking a narrowed role away: %v", err)
	}
	check(t, rbac.DeleteRole(ctx, "helper"))

	// A resource of another tenant kind, or a tenant not first.
	if err := rbac.Assign(ctx, "carl", rbac.ChainOf(rbac.ScopeOf("team", 1), orgx), "editor"); !errors.Is(err, rbac.ErrInvalidScope) {
		t.Errorf("a tenant after another scope: %v", err)
	}

	// Removing a member, a group's member and a group.
	check(t, rbac.RemoveFromGroup(ctx, researchers.ID, "johndoe"))
	if can("johndoe", p6, tnEdit) || !can("johndoe", p5, tnView) {
		t.Error("after RemoveFromGroup")
	}
	check(t, rbac.RemoveUserIn(ctx, "janedoe", orgz))
	if can("janedoe", p4, tnView) {
		t.Error("after RemoveUserIn")
	}
	if got, _ := rbac.GroupMembers(ctx, auditors.ID); !slices.Equal(got, []string{"johndoe"}) {
		t.Errorf("auditors after RemoveUserIn: %v", got)
	}
	check(t, rbac.RenameGroup(ctx, researchers.ID, "Research"))
	if g, err := rbac.FindGroup(ctx, researchers.ID); err != nil || g.Name != "Research" {
		t.Errorf("FindGroup after RenameGroup: %v, %v", g, err)
	}
	check(t, rbac.DeleteGroup(ctx, researchers.ID))
	if _, err := rbac.FindGroup(ctx, researchers.ID); !errors.Is(err, rbac.ErrUnknownGroup) {
		t.Errorf("FindGroup after DeleteGroup: %v", err)
	}

	// Roles of the database keep their places.
	check(t, rbac.CreateRole(ctx, rbac.Role{Name: "reviewer", Permissions: []rbac.Permission{tnView}, In: []string{"project"}}))
	if role, err := rbac.FindRole(ctx, "reviewer"); err != nil || !slices.Equal(role.In, []string{"project"}) {
		t.Errorf("FindRole(reviewer) = %+v, %v", role, err)
	}
	if err := rbac.Assign(ctx, "dan", orgx, "reviewer"); !errors.Is(err, rbac.ErrRoleNotAllowed) {
		t.Errorf("a stored role where its In doesn't allow it: %v", err)
	}
	check(t, rbac.Assign(ctx, "dan", p2, "reviewer"))
	check(t, rbac.UpdateRole(ctx, rbac.Role{Name: "reviewer", Permissions: []rbac.Permission{tnView}}))
	check(t, rbac.Assign(ctx, "dan", orgx, "reviewer"))
	check(t, rbac.DeleteRole(ctx, "reviewer"))

	// Removing the tenant takes everything given in it.
	check(t, rbac.RemoveTenant(ctx, orgz))
	if can("johndoe", p4, tnView) || can("zed", orgz, tnManage) || !can("alice", p1, tnEdit) {
		t.Error("after RemoveTenant(orgz)")
	}
	if got, _ := rbac.Groups(ctx, orgz); len(got) != 0 {
		t.Errorf("orgz's groups after RemoveTenant: %v", got)
	}
	if got, _ := rbac.Groups(ctx, orgx); len(got) != 1 {
		t.Errorf("orgx's groups: %v", got)
	}
	if err := rbac.RemoveTenant(ctx, p1); !errors.Is(err, rbac.ErrInvalidScope) {
		t.Errorf("RemoveTenant of a project: %v", err)
	}

	// IDs with the chain's separator are escaped.
	weird := rbac.ChainOf(orgx, rbac.ScopeOf("project", "a/b%c"))
	check(t, rbac.Assign(ctx, "eve", weird, "editor"))
	if !can("eve", weird, tnEdit) || weird.ID() != "a/b%c" {
		t.Errorf("a project ID with / and %%: %q", weird.ID())
	}

	// Rolling back undoes both migrations' tables.
	_, err = r.Rollback(ctx, 1)
	check(t, err)
	for _, table := range []string{"rbac_grants", "rbac_groups", "rbac_group_members", "rbac_group_grants"} {
		if _, err := db.Exec(ctx, "SELECT 1 FROM "+table); err == nil {
			t.Errorf("%s survives the rollback", table)
		}
	}
}

func init() {
	extra = append(extra, test{"RBACUpgrade", testRBACUpgrade})
}

// v07Grant is a row of v0.7's rbac_grants.
type v07Grant struct {
	db.Model
	UserID string `db:"user_id"`
	Scope  string `db:"scope"`
	Kind   string `db:"kind"`
	Name   string `db:"name"`
}

func (v07Grant) TableName() string { return "rbac_grants" }

// v07RBAC is rbac's migration as v0.7 released it.
func v07RBAC() *migrate.Set {
	s := migrate.NewSet("rbac")
	s.AddFunc("2026_10_02_000300_create_rbac_tables",
		func(s *migrate.Schema) error {
			if err := s.Create("rbac_grants", func(t *migrate.Table) {
				t.ID()
				t.String("user_id", 100)
				t.String("scope", 100)
				t.String("kind", 10)
				t.String("name", 100)
				t.Timestamps()
				t.Unique("user_id", "scope", "kind", "name")
				t.Index("scope", "kind", "name")
			}); err != nil {
				return err
			}
			if s.Dialect() == "mysql" {
				if err := s.Exec("ALTER TABLE rbac_grants MODIFY user_id VARBINARY(400) NOT NULL, MODIFY scope VARBINARY(400) NOT NULL"); err != nil {
					return err
				}
			}
			return s.Create("rbac_roles", func(t *migrate.Table) {
				t.ID()
				t.String("name", 100).Unique()
				t.String("title", 255)
				t.JSON("permissions")
				t.Timestamps()
			})
		},
		func(s *migrate.Schema) error {
			return errors.Join(s.Drop("rbac_roles"), s.Drop("rbac_grants"))
		})
	return s
}

// testRBACUpgrade runs v0.8's migration over v0.7's tables with grants in
// them, and rolls it back alone.
func testRBACUpgrade(t *testing.T, ctx context.Context) {
	t.Cleanup(func() {
		ctx := context.WithoutCancel(ctx)
		for _, table := range append(slices.Clone(rbacTables), "st_rbacu_migrations") {
			_, _ = db.Exec(ctx, "DROP TABLE IF EXISTS "+table)
		}
	})
	old, err := migrate.NewRunner(d(ctx), []*migrate.Set{v07RBAC()}, migrate.WithTable("st_rbacu_migrations"))
	check(t, err)
	_, err = old.Up(ctx)
	check(t, err)
	check(t, db.Create(ctx, &v07Grant{UserID: "u", Scope: "team:1", Kind: "role", Name: "viewer"}))
	check(t, db.Create(ctx, &v07Grant{UserID: "g", Kind: "role", Name: "viewer"}))
	r, err := migrate.NewRunner(d(ctx), []*migrate.Set{rbac.Migrations()}, migrate.WithTable("st_rbacu_migrations"))
	check(t, err)
	res, err := r.Up(ctx)
	check(t, err)
	if len(res) != 1 {
		t.Fatalf("v0.8 ran %d migrations, want 1", len(res))
	}
	reg, err := rbac.NewRegistry(stPerms, stRoles...)
	check(t, err)
	ctx2 := rbac.WithRegistry(ctx, reg)
	team1 := rbac.ScopeOf("team", 1)
	if g, err := rbac.Of(ctx2, "u"); err != nil || !g.CanIn(team1, stView) {
		t.Errorf("a v0.7 grant after the migration: %v", err)
	}
	if g, err := rbac.Of(ctx2, "g"); err != nil || !g.Can(stView) {
		t.Errorf("a v0.7 global grant after the migration: %v", err)
	}
	check(t, rbac.Assign(ctx2, "u", team1, "viewer")) // the same grant again: kept once
	if given, _ := rbac.GivenTo(ctx2, "u"); len(given) != 1 {
		t.Errorf("GivenTo(u) after assigning again: %v", given)
	}

	// Declaring the kind a tenant leaves the old grant out until its
	// tenant is set, as the upgrade guide says.
	tenants, err := rbac.NewRegistry(append(slices.Clone(stPerms), "teams.enter"), stRoles...)
	check(t, err)
	check(t, tenants.DeclareTenant("team", "teams.enter"))
	ctx3 := rbac.WithRegistry(ctx, tenants)
	if g, _ := rbac.Of(ctx3, "u"); g.CanIn(team1, stView) {
		t.Error("an old grant counts in a tenant before its tenant is set")
	}
	_, err = db.Exec(ctx, "UPDATE rbac_grants SET tenant = scope WHERE scope LIKE 'team:%'")
	check(t, err)
	if g, _ := rbac.Of(ctx3, "u"); !g.CanIn(team1, stView) {
		t.Error("an old grant with its tenant set doesn't count")
	}

	// Rolling back v0.8's migration alone keeps v0.7's grants.
	_, err = r.Rollback(ctx, 1)
	check(t, err)
	if n, err := db.Query[v07Grant](ctx).Count(); err != nil || n != 2 {
		t.Errorf("v0.7's grants after the rollback: %d, %v", n, err)
	}
	if _, err := db.Exec(ctx, "SELECT 1 FROM rbac_groups"); err == nil {
		t.Error("rbac_groups survives the rollback")
	}
	_, err = r.Up(ctx)
	check(t, err)
}
