// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/audit"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/cmd"
	"anetos.dev/anetos/config"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/db/migrate"
	"anetos.dev/anetos/encryption"
	"anetos.dev/anetos/events"
	"anetos.dev/anetos/internal/rowfilter"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/validate"
	"anetos.dev/anetos/web"
)

func init() {
	extra = append(extra, test{"Orgs", testOrgs})
}

const (
	soView rbac.Permission = "projects.view"
	soEdit rbac.Permission = "projects.edit"
)

// The org fixtures: projects (a resource) with tasks (children), and
// tags (owned by an org, not a resource).

type stOProject struct {
	ID int64 `db:"id,pk"`
	orgs.Owned
	Name  string    `db:"name"`
	Tasks []stOTask `rel:"has_many,fk=project_id"` // for WhereHas (orgsql.go)
}

func (stOProject) TableName() string { return "st_o_projects" }
func (stOProject) ScopeKind() string { return "project" }

type stOTask struct {
	ID int64 `db:"id,pk"`
	orgs.Owned
	ProjectID int64  `db:"project_id" orgs:"resource"`
	Title     string `db:"title"`
}

func (stOTask) TableName() string { return "st_o_tasks" }

type stOTag struct {
	ID int64 `db:"id,pk"`
	orgs.Owned
	Name string `db:"name"`
}

func (stOTag) TableName() string { return "st_o_tags" }

// stONote is a child whose resource is optional (a pointer).
type stONote struct {
	ID int64 `db:"id,pk"`
	orgs.Owned
	ProjectID *int64 `db:"project_id" orgs:"resource=project"`
	Body      string `db:"body"`
}

func (stONote) TableName() string { return "st_o_notes" }

// stOLite maps an org-owned table without embedding orgs.Owned.
type stOLite struct {
	ID   int64  `db:"id,pk"`
	Name string `db:"name"`
}

func (stOLite) TableName() string { return "st_o_projects" }

type stORefs struct {
	Project int64  `validate:"exists:st_o_projects,id"`
	Name    string `validate:"unique:st_o_projects,name"`
}

// stOLoose is an owned table that orgchecks.go creates, for doctor's
// checks of its org_id column.
type stOLoose struct {
	ID int64 `db:"id,pk"`
	orgs.Owned
}

func (stOLoose) TableName() string { return "st_o_loose" }

// stOStray embeds orgs.Owned but isn't listed with Own.
type stOStray struct {
	ID int64 `db:"id,pk"`
	orgs.Owned
}

func (stOStray) TableName() string { return "st_o_tags" }

var orgsTables = []string{"st_o_loose", "st_o_notes", "st_o_tasks", "st_o_projects", "st_o_tags", "org_changes", "org_invitations", "org_members", "orgs", "rbac_group_grants", "rbac_group_members", "rbac_groups", "rbac_grants", "rbac_roles", "api_tokens", "audit_bulk_items", "audit_bulk", "audit_log", "st_orgs_migrations"}

// testOrgs checks package orgs on the database: orgs and their members,
// grants only through orgs, the last owner, the filters between orgs and
// within one, work outside requests, and the org's routes.
func testOrgs(t *testing.T, ctx context.Context) {
	drop := func() {
		ctx := context.WithoutCancel(ctx)
		for _, table := range orgsTables {
			_, _ = db.Exec(ctx, "DROP TABLE IF EXISTS "+table)
		}
	}
	drop()
	t.Cleanup(drop)
	fixtures := migrate.NewSet("st_orgs")
	fixtures.AddFunc("2026_12_12_100000_st_orgs", func(s *migrate.Schema) error {
		return errors.Join(
			s.Create("st_o_tags", func(t *migrate.Table) {
				t.ID()
				orgs.OwnedColumns(t)
				t.String("name", 50)
				t.String("code", 20).Nullable() // for doctor's unique keys (orgchecks.go)
			}),
			// A project's tag: a foreign key between owned tables, without
			// a cascade, which the purge must delete in order.
			s.Create("st_o_projects", func(t *migrate.Table) {
				t.ID()
				orgs.OwnedColumns(t)
				t.String("name", 50)
				t.ForeignID("tag_id").Nullable()
				t.Foreign("tag_id").References("st_o_tags", "id")
				t.Unique("org_id", "name")
			}),
			s.Create("st_o_tasks", func(t *migrate.Table) {
				t.ID()
				orgs.OwnedColumns(t)
				t.ForeignID("project_id")
				orgs.References(t, "project_id", "st_o_projects").CascadeOnDelete()
				t.String("title", 50)
			}),
			s.Create("st_o_notes", func(t *migrate.Table) {
				t.ID()
				orgs.OwnedColumns(t)
				t.ForeignID("project_id").Nullable()
				t.String("body", 50)
			}))
	}, func(s *migrate.Schema) error {
		return errors.Join(s.DropIfExists("st_o_notes"), s.DropIfExists("st_o_tasks"), s.DropIfExists("st_o_projects"), s.DropIfExists("st_o_tags"))
	})
	r, err := migrate.NewRunner(d(ctx), []*migrate.Set{auth.Migrations(), rbac.Migrations(), orgs.Migrations(), audit.Migrations(), fixtures}, migrate.WithTable("st_orgs_migrations"))
	check(t, err)
	_, err = r.Up(ctx)
	check(t, err)

	app, err := anetos.New(anetos.WithSource(config.Map{"APP_URL": "https://example.test"}), anetos.WithLogOutput(io.Discard))
	check(t, err)
	anetos.Provide(app, d(ctx))
	reg, err := rbac.New(app, []rbac.Permission{soView, soEdit},
		rbac.Role{Name: "viewer", Permissions: []rbac.Permission{soView}, In: []string{"project"}},
		rbac.Role{Name: "editor", Permissions: []rbac.Permission{soView, soEdit}, In: []string{"project"}})
	check(t, err)
	o, err := orgs.New(app)
	check(t, err)
	t.Cleanup(func() { _ = rowfilter.SetResolver(d(ctx), nil) })
	_, err = audit.New(app)
	check(t, err)
	bus, err := events.New(app)
	check(t, err)
	var mu sync.Mutex
	emitted := map[string]int{}
	note := func(name string) {
		mu.Lock()
		defer mu.Unlock()
		emitted[name]++
	}
	check(t, events.On(bus, func(_ context.Context, e orgs.OrgCreated) error { note("created"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.OrgRenamed) error { note("renamed"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.MemberAdded) error { note("member_added"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.MemberRemoved) error { note("member_removed"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.RolesChanged) error { note("roles_changed"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.TeamCreated) error { note("team_created"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.TeamDeleted) error { note("team_deleted"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.TeamMembersChanged) error { note("team_members"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.StaffEntered) error { note("staff_entered"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.InvitationCreated) error { note("invitation_created"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.InvitationAccepted) error { note("invitation_accepted"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.InvitationDeclined) error { note("invitation_declined"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.InvitationResent) error { note("invitation_resent"); return nil }))
	check(t, events.On(bus, func(_ context.Context, e orgs.InvitationRevoked) error { note("invitation_revoked"); return nil }))
	check(t, reg.DeclareResource("project", orgs.Kind, soView))
	if err := o.Own(stOProject{}, stOTask{}, stOTag{}, stONote{}); err != nil {
		t.Fatal(err)
	}
	if err := o.Own(struct{ ID int64 }{}); err == nil {
		t.Error("Own of a struct without orgs.Owned")
	}
	ctx = app.Context(ctx)
	as := func(org *orgs.Org, user string) context.Context { return orgs.As(ctx, org, user) }
	is := func(what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}

	// Orgs and their slugs.
	acme, err := orgs.Create(as(nil, "ada"), "acme", "Acme")
	check(t, err)
	globex, err := orgs.Create(as(nil, "bob"), "globex", "Globex")
	check(t, err)
	for _, slug := range []string{"ab", "Acme", "admin", "1abc", "a--b", "abc-", "orgs", strings.Repeat("a", 41)} {
		_, err := orgs.Create(as(nil, "ada"), slug, "X")
		is("slug "+slug, err, orgs.ErrInvalidSlug)
	}
	_, err = orgs.Create(as(nil, "cy"), "acme", "Again")
	is("a taken slug", err, orgs.ErrSlugTaken)
	_, err = orgs.Create(as(nil, "cy"), "initech", " ")
	is("an empty name", err, orgs.ErrInvalidName)
	_, err = orgs.Create(ctx, "initech", "Initech")
	is("no user", err, auth.ErrUnauthenticated)
	check(t, orgs.Rename(ctx, acme, "Acme Corp"))
	if found, err := orgs.Find(ctx, "acme"); err != nil || found.Name != "Acme Corp" || found.ID != acme.ID {
		t.Errorf("Find: %+v, %v", found, err)
	}
	_, err = orgs.Find(ctx, "ACME")
	is("Find in capitals", err, db.ErrNotFound)
	members := func(org *orgs.Org) map[string][]string {
		t.Helper()
		ms, err := orgs.Members(ctx, org)
		check(t, err)
		out := map[string][]string{}
		for _, m := range ms {
			out[m.UserID] = m.Roles
		}
		return out
	}
	if m := members(acme); len(m) != 1 || !slices.Equal(m["ada"], []string{orgs.OwnerRole}) {
		t.Errorf("acme's members: %v", m)
	}

	// Grants in an org go through orgs.
	is("rbac.Assign in an org", rbac.Assign(ctx, "cy", acme.Scope(), orgs.AdminRole), rbac.ErrManagedTenant)
	_, err = rbac.CreateGroup(ctx, acme.Scope(), "Team")
	is("rbac.CreateGroup in an org", err, rbac.ErrManagedTenant)
	is("rbac.RemoveUser of a member", rbac.RemoveUser(ctx, "ada"), rbac.ErrManagedTenant)
	is("rbac.RemoveTenant", rbac.RemoveTenant(ctx, acme.Scope()), rbac.ErrManagedTenant)
	is("rbac.Grant in an org", rbac.Grant(ctx, "cy", acme.Scope(), orgs.Manage), rbac.ErrManagedTenant)
	is("rbac.Revoke in an org", rbac.Revoke(ctx, "cy", acme.Scope(), orgs.Manage), rbac.ErrManagedTenant)
	is("rbac.Sync in an org", rbac.Sync(ctx, "ada", acme.Scope()), rbac.ErrManagedTenant)
	is("rbac.Unassign in an org", rbac.Unassign(ctx, "ada", acme.Scope(), orgs.OwnerRole), rbac.ErrManagedTenant)
	is("rbac.RemoveUserIn", rbac.RemoveUserIn(ctx, "ada", acme.Scope()), rbac.ErrManagedTenant)
	is("rbac.RemoveScope in an org", rbac.RemoveScope(ctx, rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", 1))), rbac.ErrManagedTenant)
	is("a scope outside the org", orgs.Assign(ctx, acme, "cy", globex.Scope(), orgs.AdminRole), rbac.ErrInvalidScope)
	is("a role not for orgs", orgs.Assign(ctx, acme, "cy", acme.Scope(), "viewer"), rbac.ErrRoleNotAllowed)

	// Projects, tasks and tags in each org.
	ada, bob := as(acme, "ada"), as(globex, "bob")
	p1, p2, g1 := stOProject{Name: "alpha"}, stOProject{Name: "beta"}, stOProject{Name: "alpha"}
	check(t, db.Create(ada, &p1))
	check(t, db.Create(ada, &p2))
	check(t, db.Create(bob, &g1))
	if p1.OrgID != acme.ID || g1.OrgID != globex.ID {
		t.Errorf("org_id set: %d, %d", p1.OrgID, g1.OrgID)
	}
	t1, t2 := stOTask{ProjectID: p1.ID, Title: "t1"}, stOTask{ProjectID: p2.ID, Title: "t2"}
	check(t, db.Create(ada, &t1))
	check(t, db.Create(ada, &t2))
	check(t, db.Create(bob, &stOTask{ProjectID: g1.ID, Title: "g"}))
	check(t, db.Create(ada, &stOTag{Name: "red"}))
	check(t, db.Create(bob, &stOTag{Name: "blue"}))
	is("a task under another org's project", db.Create(ada, &stOTask{ProjectID: g1.ID, Title: "x"}), db.ErrNotFound)
	if err := db.Create(ada, &stOProject{Owned: orgs.Owned{OrgID: globex.ID}, Name: "x"}); err == nil {
		t.Error("created a project in another org")
	}

	count := func(ctx context.Context, what string) int64 {
		t.Helper()
		var n int64
		var err error
		switch what {
		case "projects":
			n, err = db.Query[stOProject](ctx).Count()
		case "tasks":
			n, err = db.Query[stOTask](ctx).Count()
		case "tags":
			n, err = db.Query[stOTag](ctx).Count()
		}
		check(t, err)
		return n
	}
	for _, c := range []struct {
		ctx                   context.Context
		who                   string
		projects, tasks, tags int64
	}{
		{ada, "ada in acme", 2, 2, 1},
		{bob, "bob in globex", 1, 1, 1},
		{orgs.Unfiltered(ctx, "a test"), "unfiltered", 3, 3, 2},
	} {
		if p, ts, tg := count(c.ctx, "projects"), count(c.ctx, "tasks"), count(c.ctx, "tags"); p != c.projects || ts != c.tasks || tg != c.tags {
			t.Errorf("%s: %d projects, %d tasks, %d tags; want %d, %d, %d", c.who, p, ts, tg, c.projects, c.tasks, c.tags)
		}
	}
	_, err = db.Query[stOProject](ada).Find(g1.ID)
	is("Find another org's project", err, db.ErrNotFound)
	_, err = db.Query[stOTag](ctx).Get()
	is("no current org", err, orgs.ErrNoOrg)
	_, err = db.Query[stOProject](as(acme, "")).Get()
	is("no user", err, orgs.ErrNoUser)
	if n := count(as(acme, ""), "tags"); n != 1 {
		t.Errorf("tags with no user: %d", n) // owned, not a resource: no user needed
	}
	_, err = db.Query[stOStray](ada).Get()
	if err == nil || !strings.Contains(err.Error(), "Own") {
		t.Errorf("a model not listed: %v", err)
	}
	if n, err := db.Query[stOLite](ada).Count(); err == nil {
		t.Errorf("a struct on an org-owned table without orgs.Owned counted %d", n)
	}
	_, err = db.Query[stOTask](as(acme, "")).Get()
	is("children with no user", err, orgs.ErrNoUser)
	g1Scope := rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", g1.ID))
	is("a grant on another org's project", orgs.Assign(ada, acme, "gil", g1Scope, "editor"), db.ErrNotFound)

	// Within an org: carl sees the project he's given a role on.
	p1Scope := rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", p1.ID))
	check(t, orgs.Assign(ada, acme, "carl", p1Scope, "viewer"))
	carl := as(acme, "carl")
	if p, ts, tg := count(carl, "projects"), count(carl, "tasks"), count(carl, "tags"); p != 1 || ts != 1 || tg != 1 {
		t.Errorf("carl: %d projects, %d tasks, %d tags; want 1, 1, 1", p, ts, tg)
	}
	is("carl's task under a project he can't see", db.Create(carl, &stOTask{ProjectID: p2.ID, Title: "x"}), db.ErrNotFound)
	check(t, db.Create(carl, &stOTask{ProjectID: p1.ID, Title: "mine"}))
	moved := t1
	moved.ProjectID = p2.ID
	is("carl moving a task to a hidden project", db.Update(carl, &moved), db.ErrNotFound)
	if n, err := db.Query[stOTask](carl).Update(db.Col[int64]("project_id").Set(p2.ID)); err == nil {
		t.Errorf("carl's bulk update moved %d tasks", n)
	}
	// An optional resource (a pointer).
	check(t, db.Create(carl, &stONote{ProjectID: &p1.ID, Body: "seen"}))
	is("carl's note on a hidden project", db.Create(carl, &stONote{ProjectID: &p2.ID, Body: "x"}), db.ErrNotFound)
	check(t, db.Create(ada, &stONote{Body: "no project"}))
	is("ada's note on another org's project", db.Create(ada, &stONote{ProjectID: &g1.ID, Body: "x"}), db.ErrNotFound)
	// The rules, by table: exists sees what the user sees, unique every row
	// of the org.
	refs := func(ctx context.Context, project int64, name string) map[string]string {
		t.Helper()
		err := validate.Struct(ctx, &stORefs{Project: project, Name: name})
		if err == nil {
			return nil
		}
		ve, ok := errors.AsType[*validate.Errors](err)
		if !ok {
			t.Fatal(err)
		}
		return ve.FieldErrors()
	}
	if errs := refs(carl, p1.ID, "beta"); errs["Project"] != "" || errs["Name"] == "" {
		t.Errorf("carl's rules: %v", errs)
	}
	if errs := refs(carl, p2.ID, "gamma"); errs["Project"] == "" || errs["Name"] != "" {
		t.Errorf("carl's rules on a hidden project: %v", errs)
	}
	if errs := refs(ada, g1.ID, "gamma"); errs["Project"] == "" {
		t.Errorf("ada's rules on another org's project: %v", errs)
	}
	// A custom role given in the org is taken away through orgs.
	check(t, rbac.CreateRole(ctx, rbac.Role{Name: "helper", Permissions: []rbac.Permission{soView}, In: []string{"project"}}))
	check(t, orgs.Assign(ada, acme, "hal", p1Scope, "helper"))
	is("rbac.DeleteRole of a role given in an org", rbac.DeleteRole(ctx, "helper"), rbac.ErrManagedTenant)
	check(t, orgs.RemoveResource(ada, acme, p1Scope))
	if ok, _ := orgs.IsMember(ctx, acme, "hal"); ok {
		t.Error("hal keeps his seat after RemoveResource")
	}
	check(t, rbac.DeleteRole(ctx, "helper"))
	check(t, orgs.Assign(ada, acme, "carl", p1Scope, "viewer"))
	if n := count(as(globex, "carl"), "projects"); n != 0 {
		t.Errorf("carl in globex: %d projects", n)
	}
	if m := members(acme); !slices.Equal(m["carl"], []string{}) || m["carl"] == nil {
		t.Errorf("carl's seat: %v", m)
	}
	ms, err := orgs.Members(ctx, acme)
	check(t, err)
	if i := slices.IndexFunc(ms, func(m orgs.Member) bool { return m.UserID == "carl" }); i < 0 || ms[i].InvitedBy != "ada" {
		t.Errorf("carl invited by: %+v", ms)
	}
	of, err := orgs.Of(ctx, "carl")
	check(t, err)
	if len(of) != 1 || of[0].ID != acme.ID {
		t.Errorf("carl's orgs: %+v", of)
	}

	// Owners and admins hold every permission in the org.
	check(t, orgs.Assign(ada, acme, "eve", acme.Scope(), orgs.AdminRole))
	g, err := rbac.Of(ctx, "eve")
	check(t, err)
	if !g.CanIn(p1Scope, soEdit) || !g.CanIn(acme.Scope(), orgs.Manage) || g.CanIn(acme.Scope(), orgs.Delete) || g.CanIn(globex.Scope(), soView) {
		t.Error("an admin's permissions")
	}
	if n := count(as(acme, "eve"), "projects"); n != 2 {
		t.Errorf("eve sees %d projects", n)
	}
	g, err = rbac.Of(ctx, "ada")
	check(t, err)
	if !g.CanIn(p1Scope, soEdit) || !g.CanIn(acme.Scope(), orgs.Delete) {
		t.Error("an owner's permissions")
	}

	// The last owner.
	is("unassigning the last owner", orgs.Unassign(ada, acme, "ada", acme.Scope(), orgs.OwnerRole), orgs.ErrLastOwner)
	is("syncing the last owner away", orgs.Sync(ada, acme, "ada", acme.Scope(), orgs.AdminRole), orgs.ErrLastOwner)
	is("removing the last owner", orgs.RemoveMember(ada, acme, "ada"), orgs.ErrLastOwner)
	is("deleting the last owner", orgs.RemoveUser(ctx, "ada"), orgs.ErrLastOwner)
	// Making another user an owner takes proof (none through orgs.As);
	// leaving the owners doesn't.
	is("making an owner without proof", orgs.Assign(ada, acme, "dan", acme.Scope(), orgs.OwnerRole), auth.ErrNotReauthenticated)
	check(t, orgs.Assign(ctx, acme, "dan", acme.Scope(), orgs.OwnerRole))
	check(t, orgs.Unassign(ada, acme, "ada", acme.Scope(), orgs.OwnerRole))
	if m := members(acme); m["ada"] != nil || m["dan"] == nil {
		t.Errorf("after ada left the owners: %v", m)
	}
	check(t, orgs.RemoveMember(ctx, acme, "carl"))
	is("removing a non-member", orgs.RemoveMember(ctx, acme, "carl"), orgs.ErrNotMember)
	if n := count(carl, "projects"); n != 0 {
		t.Errorf("carl, removed, sees %d projects", n)
	}
	check(t, orgs.Sync(ctx, acme, "eve", acme.Scope()))
	if m := members(acme); m["eve"] != nil {
		t.Errorf("eve, without roles, keeps her seat: %v", m)
	}
	check(t, orgs.Assign(ctx, acme, "fay", acme.Scope(), orgs.AdminRole))
	check(t, orgs.RemoveUser(ctx, "fay"))
	if m := members(acme); m["fay"] != nil {
		t.Errorf("fay, deleted, keeps her seat: %v", m)
	}

	// Each org in turn, with no visibility limit inside.
	seen := map[string]int64{}
	check(t, orgs.Each(ctx, func(ctx context.Context, org *orgs.Org) error {
		seen[org.Slug] = count(ctx, "projects")
		return nil
	}))
	if seen["acme"] != 2 || seen["globex"] != 1 {
		t.Errorf("Each: %v", seen)
	}

	// Carried into jobs; not once the user has left.
	gone := app.Carried(as(acme, "gus"))
	check(t, orgs.Assign(ctx, acme, "gus", acme.Scope(), orgs.AdminRole))
	stillIn := app.Carried(as(acme, "gus"))
	check(t, orgs.RemoveMember(ctx, acme, "gus"))
	for _, c := range []map[string]string{gone, stillIn} {
		if _, ok := orgs.Current(app.WithCarried(context.WithoutCancel(ctx), c)); ok {
			t.Errorf("carried work of a user out of the org has its org: %v", c)
		}
	}
	carried := app.Carried(as(acme, "dan"))
	in := app.WithCarried(context.WithoutCancel(ctx), carried)
	if org, ok := orgs.Current(in); !ok || org.ID != acme.ID || count(in, "projects") != 2 {
		t.Errorf("carried: %v %v", carried, ok)
	}

	// Two owners leaving at once: one of them stays.
	testLastOwnerRace(t, ctx)

	// Teams, personal orgs, In, the commands.
	testOrgTeams(t, ctx, app, o, acme, globex)

	// No events for changes that change nothing; a listener's error
	// undoes the change.
	eventCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, v := range emitted {
			n += v
		}
		return n
	}
	before := eventCount()
	check(t, orgs.Rename(ctx, acme, acme.Name))
	check(t, orgs.Assign(ctx, acme, "dan", acme.Scope(), orgs.OwnerRole)) // dan has it
	check(t, orgs.Unassign(ctx, acme, "dan", acme.Scope(), orgs.AdminRole))
	if n := eventCount(); n != before {
		t.Errorf("%d events for changes that changed nothing", n-before)
	}
	check(t, events.On(bus, func(_ context.Context, e orgs.MemberAdded) error {
		if e.UserID == "vetoed" {
			return errors.New("vetoed")
		}
		return nil
	}))
	if err := orgs.Assign(ctx, acme, "vetoed", acme.Scope(), orgs.AdminRole); err == nil || !strings.Contains(err.Error(), "vetoed") {
		t.Errorf("a listener's error: %v", err)
	}
	if ok, _ := orgs.IsMember(ctx, acme, "vetoed"); ok {
		t.Error("the vetoed member kept their seat")
	}
	if g, err := rbac.Of(ctx, "vetoed"); err != nil || g.CanIn(acme.Scope(), orgs.Manage) {
		t.Errorf("the vetoed member kept their grant: %v", err)
	}

	// The org's routes.
	testOrgRoutes(t, ctx, o, globex)

	// API tokens limited to a resource.
	testOrgTokens(t, ctx, app, o, acme, globex)

	// Invitations.
	testOrgInvitations(t, ctx, o, acme, globex)

	// SQL written by hand on owned tables.
	testOrgRawSQL(t, ctx, acme)

	// The doctor check and the security check's rules.
	testOrgChecks(t, ctx, app, acme)

	// Transfers, deletion, deleting users.
	testOrgChanges(t, ctx, app, o)
	defer func() {
		// Last: every migration's down, orgs' included, once orgchecks.go's
		// table, which isn't a migration's, no longer points at orgs.
		_, _ = db.Exec(orgs.Unfiltered(context.WithoutCancel(ctx), "the test's own table"), "DROP TABLE IF EXISTS st_o_loose")
		_, err := r.Reset(context.WithoutCancel(ctx))
		check(t, err)
		if _, err := db.Exec(context.WithoutCancel(ctx), "SELECT 1 FROM org_changes"); err == nil {
			t.Error("org_changes after the migrations' down")
		}
	}()

	// Events for every change, and audit entries.
	mu.Lock()
	for _, name := range []string{"created", "renamed", "member_added", "member_removed", "roles_changed", "team_created", "team_deleted", "team_members", "staff_entered",
		"invitation_created", "invitation_accepted", "invitation_declined", "invitation_revoked", "invitation_resent"} {
		if emitted[name] == 0 {
			t.Errorf("no %s event", name)
		}
	}
	mu.Unlock()
	entries, err := db.Query[audit.Entry](ctx).Where(db.C("subject_type").Eq("orgs")).Get()
	check(t, err)
	actions := map[string]bool{}
	for _, e := range entries {
		actions[e.Action] = true
	}
	for _, a := range []string{"orgs.created", "orgs.renamed", "orgs.member_added", "orgs.member_removed", "orgs.roles_changed", "orgs.team_created", "orgs.staff_entered",
		"orgs.invitation_created", "orgs.invitation_accepted", "orgs.invitation_declined", "orgs.invitation_revoked"} {
		if !actions[a] {
			t.Errorf("no audit entry %s (have %v)", a, actions)
		}
	}
}

// testOrgTeams checks teams, personal orgs, In and the commands.
func testOrgTeams(t *testing.T, ctx context.Context, app *anetos.App, o *orgs.Orgs, acme, globex *orgs.Org) {
	is := func(what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	projects := func(ctx context.Context) []string {
		t.Helper()
		names, err := db.Pluck(db.Query[stOProject](ctx).OrderBy(db.C("name").Asc()), db.Col[string]("name"))
		check(t, err)
		return names
	}
	if got := projects(orgs.In(ctx, acme)); len(got) != 2 {
		t.Errorf("In acme: %v", got)
	}
	all, err := db.Query[stOProject](orgs.In(ctx, acme)).Get()
	check(t, err)
	var p2 stOProject
	for _, p := range all {
		if p.Name == "beta" {
			p2 = p
		}
	}
	p2Scope := rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", p2.ID))

	// Teams.
	team, err := orgs.CreateTeam(ctx, acme, "Auditors")
	check(t, err)
	_, err = orgs.CreateTeam(ctx, acme, "auditors")
	is("a team's name taken", err, rbac.ErrGroupExists)
	_, err = orgs.FindTeam(ctx, globex, team.ID)
	is("another org's team", err, db.ErrNotFound)
	is("adding a non-member", orgs.AddToTeam(ctx, acme, team.ID, "stranger"), orgs.ErrNotMember)
	is("a team as owner", orgs.AssignTeam(ctx, acme, team.ID, acme.Scope(), orgs.OwnerRole), orgs.ErrTeamOwner)
	gp, err := db.Query[stOProject](orgs.In(ctx, globex)).First()
	check(t, err)
	is("a team's grant on another org's project", orgs.AssignTeam(ctx, acme, team.ID, rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", gp.ID)), "viewer"), db.ErrNotFound)
	is("SyncTeam to the owner role", orgs.SyncTeam(ctx, acme, team.ID, acme.Scope(), orgs.OwnerRole), orgs.ErrTeamOwner)
	check(t, orgs.Assign(ctx, acme, "iris", acme.Scope(), orgs.AdminRole))
	check(t, orgs.AddToTeam(ctx, acme, team.ID, "iris"))
	check(t, orgs.AssignTeam(ctx, acme, team.ID, p2Scope, "viewer"))
	check(t, orgs.Unassign(ctx, acme, "iris", acme.Scope(), orgs.AdminRole))
	if got := projects(orgs.As(ctx, acme, "iris")); len(got) != 1 || got[0] != "beta" {
		t.Errorf("iris through her team sees %v", got)
	}
	if ok, _ := orgs.IsMember(ctx, acme, "iris"); !ok {
		t.Error("iris, in a team, lost her seat")
	}
	if ts, err := orgs.TeamsOf(ctx, acme, "iris"); err != nil || len(ts) != 1 || ts[0].Name != "Auditors" {
		t.Errorf("iris's teams: %v, %v", ts, err)
	}
	check(t, orgs.RenameTeam(ctx, acme, team.ID, "Reviewers"))
	if ts, err := orgs.Teams(ctx, acme); err != nil || len(ts) != 1 || ts[0].Name != "Reviewers" {
		t.Errorf("acme's teams: %v, %v", ts, err)
	}
	check(t, orgs.SyncTeam(ctx, acme, team.ID, p2Scope))
	if got := projects(orgs.As(ctx, acme, "iris")); len(got) != 0 {
		t.Errorf("iris after the team's roles went: %v", got)
	}
	check(t, orgs.RemoveFromTeam(ctx, acme, team.ID, "iris"))
	if ok, _ := orgs.IsMember(ctx, acme, "iris"); ok {
		t.Error("iris, out of her only team, keeps her seat")
	}
	check(t, orgs.Assign(ctx, acme, "jo", acme.Scope(), orgs.AdminRole))
	check(t, orgs.AddToTeam(ctx, acme, team.ID, "jo"))
	check(t, orgs.Unassign(ctx, acme, "jo", acme.Scope(), orgs.AdminRole))
	if m, err := orgs.TeamMembers(ctx, acme, team.ID); err != nil || len(m) != 1 || m[0] != "jo" {
		t.Errorf("the team's members: %v, %v", m, err)
	}
	check(t, orgs.DeleteTeam(ctx, acme, team.ID))
	if ok, _ := orgs.IsMember(ctx, acme, "jo"); ok {
		t.Error("jo, whose only team was deleted, keeps her seat")
	}

	// Personal orgs.
	kim, err := orgs.CreatePersonal(ctx, "kim", "Personal")
	check(t, err)
	if !kim.IsPersonal() || !strings.HasPrefix(kim.Slug, "u-") || len(kim.Slug) != 12 {
		t.Errorf("kim's personal org: %+v", kim)
	}
	again, err := orgs.CreatePersonal(ctx, "kim", "Other")
	check(t, err)
	if again.ID != kim.ID {
		t.Error("a second personal org")
	}
	if found, err := orgs.Personal(ctx, "kim"); err != nil || found.ID != kim.ID {
		t.Errorf("Personal: %v, %v", found, err)
	}
	// Made by another user (an administrator, a logged-in user's request
	// registering someone): its user is its first owner, which takes no
	// proof, as no one else's owner role changes.
	if noa, err := orgs.CreatePersonal(orgs.As(ctx, nil, "ada"), "noa", "Personal"); err != nil || noa == nil {
		t.Errorf("a personal org made by another user: %v, %v", noa, err)
	} else if ms, err := orgs.Members(ctx, noa); err != nil || len(ms) != 1 || ms[0].UserID != "noa" || ms[0].Roles[0] != orgs.OwnerRole {
		t.Errorf("noa's personal org's members: %+v, %v", ms, err)
	}
	// Its user stays its owner, whoever else is.
	check(t, orgs.Assign(ctx, kim, "mal", kim.Scope(), orgs.OwnerRole))
	is("removing a personal org's user", orgs.RemoveMember(orgs.As(ctx, kim, "mal"), kim, "kim"), orgs.ErrPersonalOrg)
	is("demoting a personal org's user", orgs.Unassign(ctx, kim, "kim", kim.Scope(), orgs.OwnerRole), orgs.ErrPersonalOrg)
	is("syncing a personal org's user away", orgs.Sync(ctx, kim, "kim", kim.Scope(), orgs.AdminRole), orgs.ErrPersonalOrg)
	check(t, orgs.RemoveMember(ctx, kim, "mal"))
	if ms, err := orgs.Members(ctx, kim); err != nil || len(ms) != 1 || ms[0].UserID != "kim" || ms[0].Roles[0] != orgs.OwnerRole {
		t.Errorf("kim's personal org's members: %+v, %v", ms, err)
	}

	// The commands.
	run := func(args ...string) (string, error) {
		t.Helper()
		var out bytes.Buffer
		c := slices.IndexFunc(app.Commands(), func(c cmd.Command) bool { return c.Name == args[0] })
		if c < 0 {
			t.Fatalf("no command %s", args[0])
		}
		err := app.Commands()[c].Run(ctx, &cmd.Args{Name: args[0], Args: args[1:], Stdout: &out, Stderr: &out})
		return out.String(), err
	}
	if out, err := run("orgs:list"); err != nil || !strings.Contains(out, "acme") || !strings.Contains(out, kim.Slug) {
		t.Errorf("orgs:list: %q, %v", out, err)
	}
	if out, err := run("orgs:assign", "--resource=project:"+strconv.FormatInt(p2.ID, 10), "acme", "lou", "viewer"); err != nil || !strings.Contains(out, "lou has role viewer") {
		t.Errorf("orgs:assign: %q, %v", out, err)
	}
	if out, err := run("orgs:show", "acme"); err != nil || !strings.Contains(out, "lou") || !strings.Contains(out, orgs.OwnerRole) {
		t.Errorf("orgs:show: %q, %v", out, err)
	}
	if out, err := run("orgs:unassign", "--resource=project:"+strconv.FormatInt(p2.ID, 10), "acme", "lou", "viewer"); err != nil || !strings.Contains(out, "no longer") {
		t.Errorf("orgs:unassign: %q, %v", out, err)
	}
	if _, err := run("orgs:personal"); err == nil {
		t.Error("orgs:personal without SetUsers")
	}
	o.SetUsers(func(ctx context.Context, each func(id, name string) error) error {
		for _, id := range []string{"kim", "lee"} {
			if err := each(id, "Personal"); err != nil {
				return err
			}
		}
		return nil
	})
	if out, err := run("orgs:personal"); err != nil || !strings.Contains(out, "1 personal org(s) created") {
		t.Errorf("orgs:personal: %q, %v", out, err)
	}
	if _, err := orgs.Personal(ctx, "lee"); err != nil {
		t.Errorf("lee's personal org: %v", err)
	}
}

// testLastOwnerRace removes two owners in two transactions at once, the
// second having read before the first commits: one must fail.
func testLastOwnerRace(t *testing.T, ctx context.Context) {
	org, err := orgs.Create(orgs.As(ctx, nil, "r1"), "racers", "Racers")
	check(t, err)
	check(t, orgs.Assign(ctx, org, "r2", org.Scope(), orgs.OwnerRole))
	started, release := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- db.Tx(ctx, func(ctx context.Context) error {
			err := orgs.Unassign(ctx, org, "r1", org.Scope(), orgs.OwnerRole)
			close(started)
			<-release
			return err
		})
	}()
	<-started
	second := make(chan error, 1)
	go func() {
		second <- db.Tx(ctx, func(ctx context.Context) error {
			if _, err := orgs.Members(ctx, org); err != nil { // a read before the lock
				return err
			}
			return orgs.RemoveMember(ctx, org, "r2")
		})
	}()
	time.Sleep(200 * time.Millisecond)
	close(release)
	err1, err2 := <-first, <-second
	if err1 != nil {
		t.Fatalf("the first removal: %v", err1)
	}
	if !errors.Is(err2, orgs.ErrLastOwner) && err2 == nil {
		t.Errorf("both owners removed at once")
	}
	ms, err := orgs.Members(ctx, org)
	check(t, err)
	owners := 0
	for _, m := range ms {
		if slices.Contains(m.Roles, orgs.OwnerRole) {
			owners++
		}
	}
	if owners != 1 {
		t.Errorf("the org has %d owners: %+v (second removal: %v)", owners, ms, err2)
	}
}

// testOrgRoutes checks Orgs.Group: who gets in, and route URLs.
func testOrgRoutes(t *testing.T, ctx context.Context, o *orgs.Orgs, globex *orgs.Org) {
	k, _ := encryption.ParseKey(encryption.GenerateKey())
	enc, _ := encryption.NewEncrypter(k)
	cfg, err := auth.LoadConfig(nil)
	check(t, err)
	a, err := auth.NewWithConfig(cfg, auth.Users[stAuthUser]{
		ByID:    func(_ context.Context, id string) (stAuthUser, error) { return stAuthUser{id}, nil },
		ByLogin: func(context.Context, string) (stAuthUser, error) { return stAuthUser{}, auth.ErrUserNotFound },
	}, enc)
	check(t, err)
	token := func(user string) string {
		tok, _, err := a.CreateToken(ctx, stAuthUser{user}, "t", []string{"*"}, 0)
		check(t, err)
		return tok
	}
	reg, err := rbac.From(ctx)
	check(t, err)
	check(t, reg.DeclareRoles(rbac.Role{Name: "staff", Permissions: []rbac.Permission{orgs.EnterAny, soView}}))
	check(t, rbac.Assign(ctx, "staff", rbac.Global, "staff"))
	r := web.NewRouter()
	var got, link, out string
	in := o.Group(r.With(a.TokenMiddleware))
	in.Get("/projects", func(c *web.Ctx) error {
		org, _ := orgs.Current(c)
		got = org.Slug
		link, _ = c.URL("projects.index")
		out, _ = orgs.URL(c, globex, "projects.index")
		n, err := db.Query[stOProject](c).Count()
		if err != nil {
			return err
		}
		return c.Text(http.StatusOK, strconv.FormatInt(n, 10))
	}).Name("projects.index")
	call := func(path, user string) (int, string) {
		t.Helper()
		got = ""
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		req.Header.Set("Accept", "application/json")
		if user != "" {
			req.Header.Set("Authorization", "Bearer "+token(user))
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	if code, body := call("/orgs/acme/projects", "dan"); code != http.StatusOK || body != "2" || got != "acme" {
		t.Errorf("dan in acme: %d %q %q", code, body, got)
	}
	if link != "/orgs/acme/projects" || out != "/orgs/globex/projects" {
		t.Errorf("URLs: %q, %q", link, out)
	}
	for _, c := range []struct{ path, user string }{
		{"/orgs/globex/projects", "dan"}, // not a member
		{"/orgs/nowhere/projects", "dan"},
		{"/orgs/ACME/projects", "dan"},
	} {
		if code, _ := call(c.path, c.user); code != http.StatusNotFound {
			t.Errorf("%s as %s: %d, want 404", c.path, c.user, code)
		}
	}
	if code, _ := call("/orgs/acme/projects", ""); code != http.StatusUnauthorized {
		t.Errorf("a guest: %d, want 401", code)
	}
	if code, _ := call("/orgs/globex/projects", "staff"); code != http.StatusOK || got != "globex" {
		t.Errorf("staff: %d %q", code, got)
	}
	// orgs.Enter, as the admin's org pages do: a member, staff, not
	// others.
	acme, err := orgs.Find(ctx, "acme")
	check(t, err)
	if ec, err := orgs.Enter(a.WithUser(ctx, "dan"), acme); err != nil {
		t.Errorf("Enter as a member: %v", err)
	} else if cur, ok := orgs.Current(ec); !ok || cur.ID != acme.ID {
		t.Errorf("Enter's org: %+v", cur)
	} else if n, err := db.Query[stOProject](ec).Count(); err != nil || n != 2 {
		t.Errorf("a member's projects after Enter: %d %v", n, err)
	}
	if ec, err := orgs.Enter(a.WithUser(ctx, "staff"), globex); err != nil {
		t.Errorf("Enter as staff: %v", err)
	} else if !rbac.CanIn(ec, globex.Scope(), soView) {
		t.Error("staff in an org they entered: their global roles' permissions")
	}
	if _, err := orgs.Enter(a.WithUser(ctx, "dan"), globex); !errors.Is(err, orgs.ErrNotMember) {
		t.Errorf("Enter as a stranger: %v", err)
	}
	if ec, err := orgs.Enter(orgs.Unfiltered(a.WithUser(ctx, "dan"), "a test"), acme); err != nil {
		t.Errorf("Enter from an unfiltered context: %v", err)
	} else if n, err := db.Query[stOProject](ec).Count(); err != nil || n != 2 {
		t.Errorf("projects after Enter from an unfiltered context: %d %v, want acme's 2", n, err)
	}

	// The subdomain strategy, in an app of its own on the same tables.
	app, err := anetos.New(anetos.WithSource(config.Map{"APP_URL": "https://example.test", "ORGS_STRATEGY": "subdomain"}), anetos.WithLogOutput(io.Discard))
	check(t, err)
	anetos.Provide(app, d(ctx))
	reg2, err := rbac.New(app, []rbac.Permission{soView, soEdit})
	check(t, err)
	o2, err := orgs.New(app)
	check(t, err)
	check(t, reg2.DeclareResource("project", orgs.Kind, soView))
	check(t, o2.Own(stOProject{}, stOTask{}, stOTag{}, stONote{}))
	ctx2 := app.Context(context.WithoutCancel(ctx))
	r2 := web.NewRouter()
	o2.Group(r2.With(a.TokenMiddleware)).Get("/projects", func(c *web.Ctx) error {
		org, _ := orgs.Current(c)
		got = org.Slug
		n, err := db.Query[stOProject](c).Count()
		if err != nil {
			return err
		}
		return c.Text(http.StatusOK, strconv.FormatInt(n, 10))
	})
	host := func(h, user string) (int, string) {
		t.Helper()
		got = ""
		req := httptest.NewRequestWithContext(ctx2, http.MethodGet, "https://"+h+"/projects", nil)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+token(user))
		w := httptest.NewRecorder()
		r2.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	if code, body := host("acme.example.test", "dan"); code != http.StatusOK || body != "2" || got != "acme" {
		t.Errorf("acme's host: %d %q %q", code, body, got)
	}
	for _, h := range []string{"example.test", "globex.example.test", "acme.example.test.evil", "nowhere.example.test"} {
		if code, _ := host(h, "dan"); code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", h, code)
		}
	}
}
