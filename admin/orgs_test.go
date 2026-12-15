// SPDX-License-Identifier: Apache-2.0

package admin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"anetos.dev/anetos"
	"anetos.dev/anetos/anetostest"
	"anetos.dev/anetos/audit"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/cache"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/db/migrate"
	"anetos.dev/anetos/drivers/sqlite"
	"anetos.dev/anetos/mailer"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/session"
	"anetos.dev/anetos/web"
)

// Project is an org-owned model (package orgs).
type Project struct {
	db.Model
	orgs.Owned
	Name string `db:"name"`
}

// ProjectForm edits a project.
type ProjectForm struct {
	Name string `json:"name" validate:"required"`
}

// Task is an org-owned model whose form picks one of the org's projects.
type Task struct {
	db.Model
	orgs.Owned
	ProjectID int64  `db:"project_id"`
	Title     string `db:"title"`
}

// TaskForm edits a task.
type TaskForm struct {
	ProjectID int64  `json:"project_id" admin:"select"`
	Title     string `json:"title" validate:"required"`
}

var orgMigrations = migrate.NewSet("orgapp")

func init() {
	orgMigrations.AddFunc("2026_12_12_100000_create_projects", func(s *migrate.Schema) error {
		return s.Create("projects", func(t *migrate.Table) {
			t.ID()
			orgs.OwnedColumns(t)
			t.String("name", 100)
			t.Timestamps()
		})
	}, nil)
	orgMigrations.AddFunc("2026_12_15_100000_create_tasks", func(s *migrate.Schema) error {
		return s.Create("tasks", func(t *migrate.Table) {
			t.ID()
			orgs.OwnedColumns(t)
			t.BigInteger("project_id")
			t.String("title", 100)
			t.Timestamps()
		})
	}, nil)
}

func setupOrgs(app *anetos.App) (*web.Server, error) {
	if _, err := db.Connect(context.Background(), app, sqlite.Driver()); err != nil {
		return nil, err
	}
	if _, err := migrate.New(app, []*migrate.Set{migrations, auth.Migrations(), rbac.Migrations(), orgs.Migrations(), audit.Migrations(), orgMigrations}); err != nil {
		return nil, err
	}
	if _, err := cache.New(app); err != nil {
		return nil, err
	}
	if _, err := audit.New(app); err != nil {
		return nil, err
	}
	a, err := auth.New(app, users)
	if err != nil {
		return nil, err
	}
	if _, err := rbac.New(app, nil, rbac.Role{Name: "admin", Super: true}); err != nil {
		return nil, err
	}
	if _, err := mailer.New(app); err != nil {
		return nil, err
	}
	o, err := orgs.New(app)
	if err != nil {
		return nil, err
	}
	if err := o.Own(Project{}, Task{}); err != nil {
		return nil, err
	}
	// Every user's address is verified: "<id>@example.com".
	o.SetContacts(func(ctx context.Context, id string) (orgs.Contact, error) {
		return orgs.Contact{Name: "User " + id, Email: id + "@example.com", Verified: true}, nil
	})
	srv, err := web.NewServer(app)
	if err != nil {
		return nil, err
	}
	sessions, err := session.New(app)
	if err != nil {
		return nil, err
	}
	r := srv.Router()
	mws := []web.Middleware{sessions.Middleware, web.CSRF(), a.Middleware}
	r.With(mws...).Post("/test/login/{id}", func(c *web.Ctx) error {
		u, err := users.ByID(c, c.Param("id"))
		if err != nil {
			return err
		}
		if err := a.LoginSession(c.Session(), u); err != nil {
			return err
		}
		if u.Password != "" {
			if err := a.ConfirmPassword(c, "secret"); err != nil {
				return err
			}
		}
		return c.NoContent()
	})
	// An owner's transfer and deletion, which take their proof (the
	// admin never starts them).
	owner := func(c *web.Ctx) (*orgs.Org, error) {
		if err := a.Reauthenticate(c, "secret", ""); err != nil {
			return nil, err
		}
		return orgs.Find(c, c.Param("slug"))
	}
	r.With(mws...).Post("/test/orgs/{slug}/delete", func(c *web.Ctx) error {
		org, err := owner(c)
		if err != nil {
			return err
		}
		if _, err := orgs.StartDeletion(c, org, org.Slug); err != nil {
			return err
		}
		return c.NoContent()
	})
	r.With(mws...).Post("/test/orgs/{slug}/transfer/{to}", func(c *web.Ctx) error {
		org, err := owner(c)
		if err != nil {
			return err
		}
		if _, err := orgs.StartTransfer(c, org, c.Param("to"), org.Slug); err != nil {
			return err
		}
		return c.NoContent()
	})
	p, err := New(app, a)
	if err != nil {
		return nil, err
	}
	if err := Add(p, Resource[Project, ProjectForm]{
		Name:    "projects",
		Columns: []Column[Project]{TextColumn[Project]("name", "Name")},
		Edit:    func(p Project) ProjectForm { return ProjectForm{Name: p.Name} },
		Apply:   func(_ context.Context, in ProjectForm, p *Project) error { p.Name = in.Name; return nil },
	}); err != nil {
		return nil, err
	}
	if err := Add(p, Resource[Task, TaskForm]{
		Name:    "tasks",
		Columns: []Column[Task]{TextColumn[Task]("title", "Title")},
		Edit:    func(t Task) TaskForm { return TaskForm{ProjectID: t.ProjectID, Title: t.Title} },
		Apply: func(_ context.Context, in TaskForm, t *Task) error {
			t.ProjectID, t.Title = in.ProjectID, in.Title
			return nil
		},
		// The org's projects: the form runs in the record's org.
		Choices: map[string]func(context.Context) ([]Choice, error){
			"project_id": func(ctx context.Context) ([]Choice, error) {
				list, err := db.Query[Project](ctx).OrderBy(db.C("name").Asc()).Get()
				var out []Choice
				for _, p := range list {
					out = append(out, Choice{strconv.FormatInt(p.ID, 10), p.Name})
				}
				return out, err
			},
		},
	}); err != nil {
		return nil, err
	}
	if err := Activity(p); err != nil {
		return nil, err
	}
	if err := Orgs(p); err != nil {
		return nil, err
	}
	if err := Users(p, Resource[User, struct{}]{Columns: []Column[User]{TextColumn[User]("name", "Name")},
		RecordTitle: func(u User) string { return u.Name }}, Accounts[*User]{Auth: a}); err != nil {
		return nil, err
	}
	return srv, p.Mount(r, mws...)
}

// TestOrgOwnedResource checks that staff holding orgs.EnterAny see every
// org's records of an org-owned model, with the org's column, and others
// don't.
func TestOrgOwnedResource(t *testing.T) {
	app := anetostest.New(t, setupOrgs)
	ctx := app.Context()
	acme, err := orgs.Create(orgs.As(ctx, nil, "ada"), "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	globex, err := orgs.Create(orgs.As(ctx, nil, "bob"), "globex", "Globex")
	if err != nil {
		t.Fatal(err)
	}
	for org, name := range map[*orgs.Org]string{acme: "Rocket", globex: "Doomsday device"} {
		if err := db.Create(orgs.In(ctx, org), &Project{Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	rocket, err := db.Query[Project](orgs.In(ctx, acme)).Where(db.C("name").Eq("Rocket")).First()
	if err != nil {
		t.Fatal(err)
	}
	rocketURL := "/admin/projects/" + strconv.FormatInt(rocket.ID, 10)

	login(t, app, "Vera", Access, "admin.projects.view", "admin.projects.update", "admin.projects.delete", ViewActivity)
	app.Get("/admin").AssertOK().AssertDontSee(`href="/admin/projects"`)
	app.Get("/admin/projects").AssertStatus(http.StatusForbidden)
	app.Get(rocketURL).AssertStatus(http.StatusForbidden)
	app.Get(rocketURL + "/edit").AssertStatus(http.StatusForbidden)
	app.PostForm(rocketURL+"/delete", nil).AssertStatus(http.StatusForbidden)
	app.PostForm("/admin/projects/bulk", url.Values{"action": {"delete"}, "ids": {strconv.FormatInt(rocket.ID, 10)}}).AssertStatus(http.StatusForbidden)
	// The activity: nothing about orgs or their records.
	app.Get("/admin/activity").AssertOK().AssertDontSee("orgs.created", "Rocket")
	entries, err := db.Query[audit.Entry](ctx).Where(db.C("subject_type").Eq("orgs")).Get()
	if err != nil || len(entries) == 0 {
		t.Fatalf("no orgs entries: %v", err)
	}
	app.Get("/admin/activity/" + strconv.FormatInt(entries[0].ID, 10)).AssertNotFound()

	login(t, app, "Sam", Access, "admin.projects.view", "admin.projects.create", orgs.EnterAny, ViewActivity)
	app.Get("/admin").AssertOK().AssertSee(`href="/admin/projects"`)
	app.Get("/admin/projects").AssertOK().AssertSee("Rocket", "Doomsday device", "Org", "2 in all", `href="/admin/projects/new"`)
	app.Get(rocketURL).AssertOK().AssertSee("Rocket")
	app.Get("/admin/activity").AssertOK().AssertSee("orgs.created")

	// Deleting a user goes through orgs, which refuses the last owner of
	// an org with others, and deletes their personal org and the orgs
	// they're alone in.
	kim := &User{Name: "Kim"}
	if err := db.Create(ctx, kim); err != nil {
		t.Fatal(err)
	}
	if _, err := orgs.CreatePersonal(ctx, kim.AuthID(), "Personal"); err != nil {
		t.Fatal(err)
	}
	kimco, err := orgs.Create(orgs.As(ctx, nil, kim.AuthID()), "kimco", "Kimco")
	if err != nil {
		t.Fatal(err)
	}
	if err := orgs.Assign(orgs.As(ctx, nil, kim.AuthID()), kimco, "lee", kimco.Scope(), orgs.AdminRole); err != nil {
		t.Fatal(err)
	}
	login(t, app, "Ada", "admin")
	app.PostForm("/admin/users/"+kim.AuthID()+"/delete", nil).Follow().AssertSee("last owner")
	if _, err := db.Find[User](ctx, kim.ID); err != nil {
		t.Errorf("Kim was deleted: %v", err)
	}
	if err := orgs.RemoveMember(orgs.As(ctx, nil, kim.AuthID()), kimco, "lee"); err != nil {
		t.Fatal(err)
	}
	app.PostForm("/admin/users/"+kim.AuthID()+"/delete", nil).Follow()
	if _, err := db.Find[User](ctx, kim.ID); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Kim wasn't deleted: %v", err)
	}
	if _, err := orgs.Personal(ctx, kim.AuthID()); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Kim's personal org: %v", err)
	}
	if _, err := orgs.Find(ctx, "kimco"); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("the org Kim was alone in: %v", err)
	}
}

// orgUser creates a user who logs in with the password "secret".
func orgUser(t *testing.T, app *anetostest.App, name string) *User {
	t.Helper()
	u := &User{Name: name, Password: testPassword}
	if err := db.Create(app.Context(), u); err != nil {
		t.Fatal(err)
	}
	return u
}

// loginAs logs in an existing user.
func loginAs(app *anetostest.App, u *User) {
	app.PostForm("/test/login/"+u.AuthID(), nil).AssertNoContent()
}

func orgURL(org *orgs.Org, suffix string) string {
	return "/admin/orgs/" + strconv.FormatInt(org.ID, 10) + suffix
}

func rolesOf(t *testing.T, ctx context.Context, org *orgs.Org, user string) []string {
	t.Helper()
	members, err := orgs.Members(orgs.In(ctx, org), org)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.UserID == user {
			return m.Roles
		}
	}
	return nil
}

// TestOrgsPages checks the orgs pages: who sees them, the list, an org's
// page, and the user page's organizations.
func TestOrgsPages(t *testing.T) {
	app := anetostest.New(t, setupOrgs)
	ctx := app.Context()
	olive, mo := orgUser(t, app, "Olive"), orgUser(t, app, "Mo")
	acme, err := orgs.Create(orgs.As(ctx, nil, olive.AuthID()), "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	as := orgs.As(ctx, acme, olive.AuthID())
	if err := orgs.Assign(as, acme, mo.AuthID(), acme.Scope(), orgs.AdminRole); err != nil {
		t.Fatal(err)
	}
	team, err := orgs.CreateTeam(as, acme, "Rocketry")
	if err != nil {
		t.Fatal(err)
	}
	if err := orgs.AddToTeam(as, acme, team.ID, mo.AuthID()); err != nil {
		t.Fatal(err)
	}
	if _, err := orgs.Invite(as, acme, "new@example.com", orgs.Target{Scope: acme.Scope(), Roles: []string{orgs.AdminRole}}); err != nil {
		t.Fatal(err)
	}
	if _, err := orgs.CreatePersonal(ctx, olive.AuthID(), "Olive's"); err != nil {
		t.Fatal(err)
	}
	if _, err := orgs.Create(orgs.As(ctx, nil, mo.AuthID()), "globex", "Globex"); err != nil {
		t.Fatal(err)
	}

	// Without EnterAny: no orgs pages, and no organizations on a user's.
	login(t, app, "Vera", Access, "admin.orgs.view", "admin.orgs.update", "admin.users.view")
	app.Get("/admin").AssertOK().AssertDontSee(`href="/admin/orgs"`)
	app.Get("/admin/orgs").AssertForbidden()
	app.Get(orgURL(acme, "")).AssertForbidden()
	app.PostForm(orgURL(acme, "/rename"), url.Values{"name": {"Hacked"}}).AssertForbidden()
	app.Get("/admin/users/"+olive.AuthID()).AssertOK().AssertDontSee("Organizations", "Acme")

	// Viewing only: the pages, no forms.
	login(t, app, "Val", Access, "admin.orgs.view", "admin.users.view", orgs.EnterAny)
	app.Get("/admin").AssertOK().AssertSee(`href="/admin/orgs"`)
	app.Get("/admin/orgs").AssertOK().AssertSee("Acme", "Globex", "Olive&#39;s", "Personal", "Shared", "In use").AssertDontSee(`href="/admin/orgs/new"`)
	app.Get("/admin/orgs?q=glob").AssertOK().AssertSee("Globex").AssertDontSee("Acme")
	app.Get("/admin/orgs?kind=personal").AssertOK().AssertSee("Olive&#39;s").AssertDontSee("Acme", "Globex")
	app.Get(orgURL(acme, "")).AssertOK().
		AssertSee("Olive", "Mo", "Owner", "Rocketry", "new@example.com").
		AssertDontSee("/rename", "/members/role", "/remove", "/resend", "/revoke", "/delete")
	app.PostForm(orgURL(acme, "/rename"), url.Values{"name": {"Hacked"}}).AssertForbidden()
	app.PostForm(orgURL(acme, "/members/"+mo.AuthID()+"/remove"), nil).AssertForbidden()
	// Their user page lists their orgs, linked.
	app.Get("/admin/users/"+olive.AuthID()).AssertOK().
		AssertSee("Organizations", `href="`+orgURL(acme, "")+`"`, "Acme", "Owner", "(personal)").AssertDontSee("Globex")

	// Entering an org they have no seat in is recorded, once per session.
	entered := func() int {
		n, err := db.Query[audit.Entry](ctx).Where(db.C("action").Eq("orgs.staff_entered")).Count()
		if err != nil {
			t.Fatal(err)
		}
		return int(n)
	}
	before := entered()
	app.Get(orgURL(acme, "")).AssertOK()
	if got := entered(); got != before {
		t.Errorf("staff entries after a second visit: %d, want %d", got, before)
	}
	if before == 0 {
		t.Error("no orgs.staff_entered entry")
	}
}

// TestOrgsActions checks staff's support actions on an org.
func TestOrgsActions(t *testing.T) {
	app := anetostest.New(t, setupOrgs)
	ctx := app.Context()
	olive, mo, lee := orgUser(t, app, "Olive"), orgUser(t, app, "Mo"), orgUser(t, app, "Lee")
	acme, err := orgs.Create(orgs.As(ctx, nil, olive.AuthID()), "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	as := orgs.As(ctx, acme, olive.AuthID())
	for _, u := range []*User{mo, lee} {
		if err := orgs.Assign(as, acme, u.AuthID(), acme.Scope(), orgs.AdminRole); err != nil {
			t.Fatal(err)
		}
	}
	team, err := orgs.CreateTeam(as, acme, "Rocketry")
	if err != nil {
		t.Fatal(err)
	}
	inv, err := orgs.Invite(as, acme, "new@example.com", orgs.Target{Scope: acme.Scope(), Roles: []string{orgs.AdminRole}})
	if err != nil {
		t.Fatal(err)
	}
	page := orgURL(acme, "")

	// Staff whose roles don't include managing members: refused, with
	// the reason.
	login(t, app, "Sid", Access, "admin.orgs.view", "admin.orgs.update", orgs.EnterAny, orgs.Manage)
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {mo.AuthID()}, "role": {orgs.OwnerRole}}).
		AssertRedirect(page).Follow().AssertSee("Your roles don&#39;t allow that in this organization.")
	app.PostForm(orgURL(acme, "/rename"), url.Values{"name": {"Acme Corp"}}).Follow().AssertSee("Organization renamed.", "Acme Corp")
	acme, err = orgs.FindByID(ctx, acme.ID)
	if err != nil || acme.Name != "Acme Corp" {
		t.Fatalf("renamed: %v %v", acme, err)
	}

	sam := login(t, app, "Sam", "admin")
	app.PostForm("/admin/orgs/999/rename", url.Values{"name": {"X"}}).AssertNotFound()
	app.PostForm("/admin/orgs/abc/members/role", url.Values{"user": {mo.AuthID()}, "role": {orgs.AdminRole}}).AssertNotFound()
	app.Get(page).AssertOK().AssertSee(page+"/rename", page+"/members/role", page+"/teams/", "/resend", "/revoke")

	// A role that isn't the org's.
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {mo.AuthID()}, "role": {"admin-ish"}}).Follow().AssertSee("Choose one of the organization&#39;s roles.")
	// Making an owner takes the staff member's password, in the request.
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {mo.AuthID()}, "role": {orgs.OwnerRole}}).Follow().AssertSee("Type your password")
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {mo.AuthID()}, "role": {orgs.OwnerRole}, "password": {"wrong"}}).Follow().AssertSee("The password or the code is wrong.")
	if r := rolesOf(t, ctx, acme, mo.AuthID()); slices.Contains(r, orgs.OwnerRole) {
		t.Fatalf("Mo is an owner without proof: %v", r)
	}
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {mo.AuthID()}, "role": {orgs.OwnerRole}, "password": {"secret"}}).Follow().AssertSee("Role saved.")
	if r := rolesOf(t, ctx, acme, mo.AuthID()); !slices.Equal(r, []string{orgs.OwnerRole}) {
		t.Fatalf("Mo's roles: %v", r)
	}
	// Unmaking one too; the org keeps an owner.
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {olive.AuthID()}, "role": {orgs.AdminRole}}).Follow().AssertSee("Type your password")
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {olive.AuthID()}, "role": {orgs.AdminRole}, "password": {"secret"}}).Follow().AssertSee("Role saved.")
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {mo.AuthID()}, "role": {orgs.AdminRole}, "password": {"secret"}}).Follow().AssertSee("The org&#39;s last owner can&#39;t go")
	if r := rolesOf(t, ctx, acme, mo.AuthID()); !slices.Equal(r, []string{orgs.OwnerRole}) {
		t.Fatalf("the last owner was unmade: %v", r)
	}
	// An owner's removal takes the password, an admin's doesn't; the
	// last owner stays.
	app.PostForm(orgURL(acme, "/members/"+mo.AuthID()+"/remove"), url.Values{"password": {"secret"}}).Follow().AssertSee("last owner")
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {olive.AuthID()}, "role": {orgs.OwnerRole}, "password": {"secret"}}).Follow().AssertSee("Role saved.")
	app.PostForm(orgURL(acme, "/members/"+olive.AuthID()+"/remove"), nil).Follow().AssertSee("Type your password")
	// A password the browser filled in doesn't get in the way of other
	// changes.
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {lee.AuthID()}, "role": {orgs.AdminRole}, "password": {"wrong"}}).Follow().AssertSee("Role saved.")
	app.PostForm(orgURL(acme, "/members/"+lee.AuthID()+"/remove"), url.Values{"password": {"wrong"}}).Follow().AssertSee("Member removed.")
	if ok, err := orgs.IsMember(orgs.In(ctx, acme), acme, lee.AuthID()); err != nil || ok {
		t.Fatalf("Lee is still a member: %v %v", ok, err)
	}
	app.PostForm(orgURL(acme, "/members/role"), url.Values{"user": {lee.AuthID()}, "role": {orgs.AdminRole}}).Follow().AssertSee("They aren&#39;t a member of the organization any more.")

	// Teams.
	teamURL := orgURL(acme, "/teams/"+strconv.FormatInt(team.ID, 10))
	app.PostForm(teamURL+"/members", url.Values{"user": {olive.AuthID()}}).Follow().AssertSee("Added to the team.")
	members, err := orgs.TeamMembers(orgs.In(ctx, acme), acme, team.ID)
	if err != nil || !slices.Equal(members, []string{olive.AuthID()}) {
		t.Fatalf("the team's members: %v %v", members, err)
	}
	app.PostForm(teamURL+"/members/"+olive.AuthID()+"/remove", nil).Follow().AssertSee("Taken off the team.")
	app.PostForm(orgURL(acme, "/teams/999/members"), url.Values{"user": {olive.AuthID()}}).Follow().AssertSee("It&#39;s no longer there")

	// Invitations: resent (a new email), then revoked.
	sent := len(app.Mail())
	invURL := orgURL(acme, "/invitations/"+strconv.FormatInt(inv.ID, 10))
	app.PostForm(invURL+"/resend", nil).Follow().AssertSee("Invitation sent again to new@example.com.")
	if got := len(app.Mail()); got != sent+1 {
		t.Errorf("mail after resending: %d, want %d", got, sent+1)
	}
	app.PostForm(invURL+"/revoke", nil).Follow().AssertSee("Invitation revoked.")
	app.Get(page).AssertOK().AssertSee("No pending invitations.")

	// A pending transfer, canceled by staff (in another org: the owners'
	// changes above hold transfers off for a while).
	initech, err := orgs.Create(orgs.As(ctx, nil, olive.AuthID()), "initech", "Initech")
	if err != nil {
		t.Fatal(err)
	}
	if err := orgs.Assign(orgs.As(ctx, initech, olive.AuthID()), initech, mo.AuthID(), initech.Scope(), orgs.AdminRole); err != nil {
		t.Fatal(err)
	}
	page = orgURL(initech, "")
	loginAs(app, olive)
	app.PostForm("/test/orgs/initech/transfer/"+mo.AuthID(), nil).AssertNoContent()
	loginAs(app, sam)
	app.Get(page).AssertOK().AssertSee("Pending change", "Transfer", "Waiting for the new owner to accept", page+"/change/cancel")
	app.PostForm(page+"/change/cancel", nil).Follow().AssertSee("Canceled; its owners are emailed.").AssertDontSee("Pending change")
	app.PostForm(page+"/change/cancel", nil).Follow().AssertSee("It has no pending transfer or deletion any more.")

	// A deleted org: its page says so, actions are refused, staff restore it.
	loginAs(app, olive)
	app.PostForm("/test/orgs/initech/delete", nil).AssertNoContent()
	loginAs(app, sam)
	app.Get(page).AssertOK().AssertSee("Deleted", "Its data goes for good", page+"/restore").AssertDontSee("<h2>Members", page+"/rename")
	app.PostForm(page+"/rename", url.Values{"name": {"X"}}).Follow().AssertSee("The organization is deleted: restore it first.")
	app.Get("/admin/orgs?status=deleted").AssertOK().AssertSee("Initech").AssertDontSee("Acme")
	app.PostForm(page+"/restore", nil).Follow().AssertSee("Organization restored; its owners are emailed.", "<h2>Members")
	app.PostForm(page+"/restore", nil).Follow().AssertSee("The organization isn&#39;t deleted.")

	// An org deleted with its last member's account has no owner left:
	// the command line restores it, giving it one.
	kim := orgUser(t, app, "Kim")
	kimco, err := orgs.Create(orgs.As(ctx, nil, kim.AuthID()), "kimco", "Kimco")
	if err != nil {
		t.Fatal(err)
	}
	if err := orgs.RemoveUser(ctx, kim.AuthID()); err != nil {
		t.Fatal(err)
	}
	app.Get(orgURL(kimco, "")).AssertOK().AssertSee("Nobody (its last member")
	app.PostForm(orgURL(kimco, "/restore"), nil).Follow().AssertSee("orgs:restore --owner=&lt;user-id&gt; kimco.")

	// A personal org's user can't be removed from it.
	personal, err := orgs.CreatePersonal(ctx, olive.AuthID(), "Olive's")
	if err != nil {
		t.Fatal(err)
	}
	app.Get(orgURL(personal, "")).AssertOK().AssertSee("Personal organization of").AssertDontSee("/remove")
	app.PostForm(orgURL(personal, "/members/"+olive.AuthID()+"/remove"), url.Values{"password": {"secret"}}).Follow().AssertSee("personal")
	app.PostForm(orgURL(personal, "/members/role"), url.Values{"user": {olive.AuthID()}, "role": {orgs.AdminRole}, "password": {"secret"}}).Follow().AssertSee("personal")
	if r := rolesOf(t, ctx, personal, olive.AuthID()); !slices.Equal(r, []string{orgs.OwnerRole}) {
		t.Fatalf("Olive's roles in her personal org: %v", r)
	}
	if ok, err := orgs.IsMember(orgs.In(ctx, personal), personal, olive.AuthID()); err != nil || !ok {
		t.Fatalf("Olive left her personal org: %v %v", ok, err)
	}
}

// TestOrgsStaffRoles checks staff with some of the orgs' permissions:
// they get only what their roles allow, as members would.
func TestOrgsStaffRoles(t *testing.T) {
	app := anetostest.New(t, setupOrgs)
	ctx := app.Context()
	olive, mo := orgUser(t, app, "Olive"), orgUser(t, app, "Mo")
	acme, err := orgs.Create(orgs.As(ctx, nil, olive.AuthID()), "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	if err := orgs.Assign(orgs.As(ctx, acme, olive.AuthID()), acme, mo.AuthID(), acme.Scope(), orgs.AdminRole); err != nil {
		t.Fatal(err)
	}
	page := orgURL(acme, "")

	// Members' managers who aren't super can't give the org's owner or
	// admin roles (both are super in the org), nor change who has them.
	login(t, app, "Sid", Access, "admin.orgs.view", "admin.orgs.update", orgs.EnterAny, orgs.ManageMembers)
	app.Get(page).AssertOK().AssertSee("<td>Admin</td>").AssertDontSee(page+"/members/role", `value="org-owner"`)
	app.PostForm(page+"/members/role", url.Values{"user": {mo.AuthID()}, "role": {orgs.AdminRole}}).Follow().AssertSee("Your roles don&#39;t allow that in this organization.")
	app.PostForm(page+"/members/"+mo.AuthID()+"/remove", url.Values{"password": {"secret"}}).Follow().AssertSee("Your roles don&#39;t allow that in this organization.")
	if r := rolesOf(t, ctx, acme, mo.AuthID()); !slices.Equal(r, []string{orgs.AdminRole}) {
		t.Fatalf("Mo's roles: %v", r)
	}

	// Restoring and canceling take orgs.delete (or orgs.transfer) given
	// globally, besides EnterAny.
	loginAs(app, olive)
	initech, err := orgs.Create(orgs.As(ctx, nil, olive.AuthID()), "initech", "Initech")
	if err != nil {
		t.Fatal(err)
	}
	app.PostForm("/test/orgs/initech/delete", nil).AssertNoContent()
	login(t, app, "Val", Access, "admin.orgs.view", "admin.orgs.update", orgs.EnterAny)
	app.PostForm(orgURL(initech, "/restore"), nil).Follow().AssertSee("It can&#39;t be restored")
	login(t, app, "Dee", Access, "admin.orgs.view", "admin.orgs.update", orgs.EnterAny, orgs.Delete)
	app.PostForm(orgURL(initech, "/restore"), nil).Follow().AssertSee("Organization restored; its owners are emailed.")

	// Staff with a seat in the org enter it as members: not recorded.
	entered := func() int64 {
		n, err := db.Query[audit.Entry](ctx).Where(db.C("action").Eq("orgs.staff_entered")).Count()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	ada := login(t, app, "Ada", "admin")
	if err := orgs.Assign(orgs.As(ctx, acme, olive.AuthID()), acme, ada.AuthID(), acme.Scope(), orgs.AdminRole); err != nil {
		t.Fatal(err)
	}
	before := entered()
	app.Get(page).AssertOK()
	if got := entered(); got != before {
		t.Errorf("a member's visit recorded as staff: %d entries, want %d", got, before)
	}
	// Others are recorded once per session and org, however they go
	// between orgs.
	login(t, app, "Bo", "admin")
	before = entered()
	app.Get(page).AssertOK()
	app.Get(orgURL(initech, "")).AssertOK()
	app.Get(page).AssertOK()
	if got := entered(); got != before+2 {
		t.Errorf("staff entries after visiting two orgs three times: %d, want %d", got-before, 2)
	}
}

// TestOrgOwnedRecords checks an org-owned model's records in the admin
// (D554–D557): the Org column and filter, the two-step create, the edit
// in the record's org, and an org's Records section.
func TestOrgOwnedRecords(t *testing.T) {
	app := anetostest.New(t, setupOrgs)
	ctx := app.Context()
	olive := orgUser(t, app, "Olive")
	acme, err := orgs.Create(orgs.As(ctx, nil, olive.AuthID()), "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	globex, err := orgs.Create(orgs.As(ctx, nil, olive.AuthID()), "globex", "Globex")
	if err != nil {
		t.Fatal(err)
	}
	project := func(org *orgs.Org, name string) Project {
		p := Project{Name: name}
		if err := db.Create(orgs.In(ctx, org), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	rocket, doomsday := project(acme, "Rocket"), project(globex, "Doomsday device")
	task := Task{ProjectID: rocket.ID, Title: "Paint it"}
	if err := db.Create(orgs.In(ctx, acme), &task); err != nil {
		t.Fatal(err)
	}
	id := func(v int64) string { return strconv.FormatInt(v, 10) }
	taskURL := "/admin/tasks/" + id(task.ID)

	// Staff who don't see the orgs pages see the org's name, unlinked.
	login(t, app, "Pat", Access, "admin.projects.view", orgs.EnterAny)
	app.Get("/admin/projects").AssertOK().AssertSee("</a></td><td>Acme</td>", "</a></td><td>Globex</td>").AssertDontSee(`href="/admin/orgs/`)

	login(t, app, "Sam", "admin")
	// The Org column: the name, linked; the filter: one org's records.
	app.Get("/admin/projects").AssertOK().AssertSee(`<a href="/admin/orgs/`+id(acme.ID)+`">Acme</a>`, "Globex (globex)")
	app.Get("/admin/projects?org="+id(acme.ID)).AssertOK().AssertSee("Rocket", "1 in all", `href="/admin/projects/new?org=`+id(acme.ID)+`"`).
		AssertDontSee("Doomsday device", "?sort=org_id")
	app.Get("/admin/projects?org=abc").AssertOK().AssertSee("Rocket", "Doomsday device")
	app.Get("/admin/projects/" + id(rocket.ID)).AssertOK().AssertSee(`<a href="/admin/orgs/` + id(acme.ID) + `">Acme</a>`)

	// Creating takes the org first.
	app.Get("/admin/projects/new").AssertOK().AssertSee("which organization?",
		`href="/admin/projects/new?org=`+id(acme.ID)+`"`, `href="/admin/projects/new?org=`+id(globex.ID)+`"`)
	app.Get("/admin/projects/new?q=glob").AssertOK().AssertSee("Globex").AssertDontSee(">Acme<")
	app.Get("/admin/projects/new?org="+id(acme.ID)).AssertOK().
		AssertSee("In the organization <strong>Acme (acme)</strong>", `action="/admin/projects?org=`+id(acme.ID)+`"`)
	app.PostForm("/admin/projects", url.Values{"name": {"Lost"}}).AssertStatus(http.StatusBadRequest)
	app.PostForm("/admin/projects?org=999", url.Values{"name": {"Lost"}}).AssertNotFound()
	app.PostForm("/admin/projects?org="+id(globex.ID), url.Values{"name": {"Moonbase"}}).Follow().AssertSee("Project created.", "Moonbase", "Globex")
	moon, err := db.Query[Project](orgs.In(ctx, globex)).Where(db.C("name").Eq("Moonbase")).First()
	if err != nil || moon.OrgID != globex.ID {
		t.Fatalf("Moonbase: %+v %v", moon, err)
	}
	// A task's form in an org lists that org's projects only, and refuses
	// another org's.
	app.Get("/admin/tasks/new?org="+id(acme.ID)).AssertOK().AssertSee(">Rocket<").AssertDontSee("Doomsday device", "Moonbase")
	app.PostForm("/admin/tasks?org="+id(acme.ID), url.Values{"title": {"Sneak"}, "project_id": {id(doomsday.ID)}}).
		AssertStatus(http.StatusSeeOther)
	if n, _ := db.Query[Task](orgs.Unfiltered(ctx, "a test")).Where(db.C("title").Eq("Sneak")).Count(); n != 0 {
		t.Fatal("a task created with another org's project")
	}

	// Editing runs in the record's org.
	app.Get(taskURL+"/edit").AssertOK().AssertSee("In the organization <strong>Acme (acme)</strong>", ">Rocket<").
		AssertDontSee("Doomsday device", "Moonbase")
	app.PostForm(taskURL, url.Values{"title": {"Paint it red"}, "project_id": {id(moon.ID)}}).AssertStatus(http.StatusSeeOther)
	if got, err := db.Query[Task](orgs.In(ctx, acme)).Find(task.ID); err != nil || got.ProjectID != rocket.ID || got.Title != "Paint it" {
		t.Fatalf("the task after another org's project: %+v %v", got, err)
	}
	app.PostForm(taskURL, url.Values{"title": {"Paint it red"}, "project_id": {id(rocket.ID)}}).Follow().AssertSee("Saved.")
	got, err := db.Query[Task](orgs.In(ctx, acme)).Find(task.ID)
	if err != nil || got.Title != "Paint it red" || got.ProjectID != rocket.ID {
		t.Fatalf("the task: %+v %v", got, err)
	}

	// An org's page: its records, with links.
	app.Get("/admin/orgs/"+id(acme.ID)).AssertOK().AssertSee("<h2>Records</h2>",
		`href="/admin/projects?org=`+id(acme.ID)+`"`, `href="/admin/projects/new?org=`+id(acme.ID)+`"`,
		`href="/admin/tasks?org=`+id(acme.ID)+`"`, "New task")

	// A deleted org's records: listed, not edited, and it isn't offered.
	loginAs(app, olive)
	app.PostForm("/test/orgs/acme/delete", nil).AssertNoContent()
	login(t, app, "Ada", "admin")
	app.Get("/admin/projects").AssertOK().AssertSee("Rocket", "(deleted)")
	app.Get(taskURL + "/edit").AssertStatus(http.StatusConflict)
	app.Get("/admin/projects/new").AssertOK().AssertDontSee(`new?org=` + id(acme.ID) + `"`)
	app.Get("/admin/projects/new?org=" + id(acme.ID)).AssertNotFound()
}
