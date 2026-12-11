// SPDX-License-Identifier: Apache-2.0

// Package rbac gives users roles and permissions, globally or in a scope
// such as a team, and checks them for the request's logged-in user.
//
// The app declares its permissions as typed constants, and the roles
// built from them, in code:
//
//	const (
//		ViewProjects   rbac.Permission = "projects.view"
//		CreateProjects rbac.Permission = "projects.create"
//	)
//
//	reg, err := rbac.New(app, []rbac.Permission{ViewProjects, CreateProjects},
//		rbac.Role{Name: "owner", Permissions: []rbac.Permission{ViewProjects, CreateProjects}},
//		rbac.Role{Name: "viewer", Permissions: []rbac.Permission{ViewProjects}},
//	)
//
// Users get roles (and single permissions) in the database, from the
// tables [Migrations] creates, globally or in a [Scope]; administrators
// can add roles of their own ([CreateRole]), built from the declared
// permissions:
//
//	team := rbac.ScopeOf("team", t.ID) // "team:42"
//	err := rbac.Assign(ctx, u.AuthID(), team, "owner")
//
// Handlers and middleware check the logged-in user (package auth):
//
//	if err := rbac.AuthorizeIn(c, team, CreateProjects); err != nil {
//		return nil, err // 401 for a guest, 403 without the permission
//	}
//	r.With(rbac.RequireIn(rbac.PathScope("team", "team"), ViewProjects)).Get("/teams/{team}/projects", h.Projects)
//
// A global grant applies in every scope. A user's grants are read once
// per operation (a request, a job, a tool call), with those of their
// groups. A request logged in with an API token may use only the
// permissions that are also among the token's abilities.
//
// Since v0.8, a scope can be a chain ([ChainOf]): a resource's scope with
// those it lives in, so a grant on an org or on one of its projects
// allows on the project. Declaring an org as a tenant
// ([Registry.DeclareTenant]) and its projects as resources
// ([Registry.DeclareResource]) stops global grants at the org's edge and
// makes every grant and check there name the org. Groups ([CreateGroup],
// an org's teams) are given roles as users are, and their members have
// them:
//
//	org := rbac.ScopeOf("org", o.ID)
//	project := rbac.ChainOf(org, rbac.ScopeOf("project", p.ID)) // "org:3/project:7"
//	err := rbac.Assign(ctx, carl, project, "editor")
//	auditors, err := rbac.CreateGroup(ctx, org, "Auditors")
//	err = rbac.AssignGroup(ctx, auditors.ID, project, "auditor")
//
// See docs/site/guides/roles-and-permissions.md.
package rbac
