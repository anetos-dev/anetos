// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"strconv"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/db/migrate"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/session"
	"anetos.dev/anetos/web"

	"anetos.dev/anetos/examples/orgs/app/access"
	"anetos.dev/anetos/examples/orgs/app/models"
	"anetos.dev/anetos/examples/orgs/routes"
)

// region: setup

// setupOrgs adds organizations: the rbac and orgs tables, the app's roles,
// package orgs with the org-owned models, the users' addresses (for
// invitations), and the org's pages. setup calls it after setupAuth.
func setupOrgs(app *anetos.App, r *web.Router, sessions *session.Manager, a *auth.Auth[*models.User]) (*orgs.Orgs, error) {
	runner, err := anetos.Resolve[*migrate.Runner](app)
	if err != nil {
		return nil, err
	}
	if err := runner.Add(rbac.Migrations(), orgs.Migrations()); err != nil {
		return nil, err
	}
	reg, err := rbac.New(app, access.Permissions, access.Roles...)
	if err != nil {
		return nil, err
	}
	o, err := orgs.New(app) // ORGS_* settings; after rbac.New and db.Connect
	if err != nil {
		return nil, err
	}
	// Projects live in orgs, and ViewProjects makes one visible.
	if err := reg.DeclareResource("project", orgs.Kind, access.ViewProjects); err != nil {
		return nil, err
	}
	// Every query, write and load of these models is the current org's,
	// and the projects (and their tasks) the user may view.
	if err := o.Own(models.Project{}, models.Task{}); err != nil {
		return nil, err
	}
	o.SetContacts(contact)
	o.SetUsers(eachUser) // for the orgs:personal command
	routes.Orgs(r, sessions, a, o)
	return o, nil
}

// endregion

// region: contacts

// contact gives package orgs a user's name and address, which package
// auth doesn't know: invitations go to addresses, and creating an org or
// inviting needs a verified one.
func contact(ctx context.Context, id string) (orgs.Contact, error) {
	u, err := models.Users.ByID(ctx, id)
	if err != nil {
		return orgs.Contact{}, err
	}
	return orgs.Contact{Name: u.Name, Email: u.Email, Verified: u.EmailVerifiedAt != nil}, nil
}

// endregion

// eachUser walks the users, for orgs:personal, which creates the
// personal orgs of those who registered before the app had orgs.
func eachUser(ctx context.Context, each func(userID, name string) error) error {
	for u, err := range db.Query[models.User](ctx).All() {
		if err != nil {
			return err
		}
		if err := each(strconv.FormatInt(u.ID, 10), "Personal"); err != nil {
			return err
		}
	}
	return nil
}
