// SPDX-License-Identifier: Apache-2.0

package admin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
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
	o, err := orgs.New(app)
	if err != nil {
		return nil, err
	}
	if err := o.Own(Project{}); err != nil {
		return nil, err
	}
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
	if err := Activity(p); err != nil {
		return nil, err
	}
	if err := Users(p, Resource[User, struct{}]{Columns: []Column[User]{TextColumn[User]("name", "Name")}}, Accounts[*User]{Auth: a}); err != nil {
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
	app.Get("/admin/projects").AssertOK().AssertSee("Rocket", "Doomsday device", "Org", "2 in all").AssertDontSee(`href="/admin/projects/new"`)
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
