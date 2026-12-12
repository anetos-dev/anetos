// SPDX-License-Identifier: Apache-2.0

// Package demo fills the database with two orgs, their members, teams,
// projects and tasks: `go run . db:seed`, and the tests' world. Everyone
// logs in with the password "password".
package demo

import (
	"context"
	"strings"

	"anetos.dev/anetos/db"
	"anetos.dev/anetos/orgs"

	"anetos.dev/anetos/examples/orgs/app/access"
	"anetos.dev/anetos/examples/orgs/app/models"
	"anetos.dev/anetos/examples/orgs/database/factories"
)

// World is what Seed made.
type World struct {
	// Acme's people: Ada owns it; Fay is an admin; Bob, a member, leads
	// the website and views the mobile app; Eve is on the Design team
	// (contributors on the mobile app), with no role on the org; Dan is a
	// member with no project. Carl owns Globex.
	Ada, Bob, Carl, Dan, Eve, Fay models.User
	Acme, Globex                  *orgs.Org
	Design                        *orgs.Team
	// Acme's projects (Billing has no one's role: its owners and admins
	// see it), and Globex's.
	Website, Mobile, Billing, Rockets models.Project
	// A task of each project.
	WebsiteTask, MobileTask, BillingTask, RocketsTask models.Task
}

// region: seed

// Seed creates the world. Outside a request, orgs.As gives the org and
// the user that package db works for, as a request in the org would.
func Seed(ctx context.Context) (*World, error) {
	w := &World{}
	for _, u := range []*models.User{&w.Ada, &w.Bob, &w.Carl, &w.Dan, &w.Eve, &w.Fay} {
		var err error
		if *u, err = person(ctx, u, w); err != nil {
			return nil, err
		}
	}
	ada, bob, carl := w.Ada.AuthID(), w.Bob.AuthID(), w.Carl.AuthID()
	var err error
	if w.Acme, err = orgs.Create(orgs.As(ctx, nil, ada), "acme", "Acme"); err != nil {
		return nil, err
	}
	if w.Globex, err = orgs.Create(orgs.As(ctx, nil, carl), "globex", "Globex"); err != nil {
		return nil, err
	}
	acme := orgs.As(ctx, w.Acme, ada) // Ada, Acme's owner, sees all of it
	for _, m := range []struct {
		id, role string
	}{{bob, access.Member}, {w.Dan.AuthID(), access.Member}, {w.Eve.AuthID(), access.Member}, {w.Fay.AuthID(), orgs.AdminRole}} {
		if err := orgs.Assign(acme, w.Acme, m.id, w.Acme.Scope(), m.role); err != nil {
			return nil, err
		}
	}
	if w.Design, err = orgs.CreateTeam(acme, w.Acme, "Design"); err != nil {
		return nil, err
	}
	if err := orgs.AddToTeam(acme, w.Acme, w.Design.ID, w.Eve.AuthID()); err != nil {
		return nil, err
	}
	// Eve keeps her seat through the team, without a role on the org.
	if err := orgs.Unassign(acme, w.Acme, w.Eve.AuthID(), w.Acme.Scope(), access.Member); err != nil {
		return nil, err
	}
	for _, p := range []struct {
		row  *models.Project
		task *models.Task
		name string
	}{{&w.Website, &w.WebsiteTask, "Website"}, {&w.Mobile, &w.MobileTask, "Mobile app"}, {&w.Billing, &w.BillingTask, "Billing"}} {
		if err := project(acme, p.row, p.task, p.name); err != nil {
			return nil, err
		}
	}
	if err := orgs.Assign(acme, w.Acme, bob, w.Website.Scope(), access.Lead); err != nil {
		return nil, err
	}
	if err := orgs.Assign(acme, w.Acme, bob, w.Mobile.Scope(), access.Viewer); err != nil {
		return nil, err
	}
	if err := orgs.AssignTeam(acme, w.Acme, w.Design.ID, w.Mobile.Scope(), access.Contributor); err != nil {
		return nil, err
	}
	if err := project(orgs.As(ctx, w.Globex, carl), &w.Rockets, &w.RocketsTask, "Rockets"); err != nil {
		return nil, err
	}
	return w, nil
}

// endregion

// person creates a verified user, named after their field, with a
// personal org.
func person(ctx context.Context, u *models.User, w *World) (models.User, error) {
	names := map[*models.User]string{&w.Ada: "Ada", &w.Bob: "Bob", &w.Carl: "Carl", &w.Dan: "Dan", &w.Eve: "Eve", &w.Fay: "Fay"}
	name := names[u]
	row := factories.Users.Make()
	row.Name, row.Email = name, strings.ToLower(name)+"@example.com"
	if err := db.Create(ctx, &row); err != nil {
		return row, err
	}
	_, err := orgs.CreatePersonal(ctx, row.AuthID(), "Personal")
	return row, err
}

// project creates a project with a task in ctx's org.
func project(ctx context.Context, p *models.Project, t *models.Task, name string) error {
	p.Name = name
	if err := db.Create(ctx, p); err != nil {
		return err
	}
	*t = models.Task{ProjectID: p.ID, Title: "Plan " + strings.ToLower(name)}
	return db.Create(ctx, t)
}
