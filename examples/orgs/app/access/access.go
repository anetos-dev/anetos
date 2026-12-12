// SPDX-License-Identifier: Apache-2.0

// Package access declares who may do what in an org (package auth/rbac):
// the app's permissions and roles. Package orgs adds its own: the org's
// owners and admins (orgs.OwnerRole, orgs.AdminRole) hold every
// permission in it, these included.
package access

import (
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/orgs"
)

// region: permissions

// The app's permissions. ViewProjects is the one that makes a project
// visible: package orgs shows a user only the projects they may view, and
// those projects' tasks.
const (
	ViewProjects   rbac.Permission = "projects.view"    // see the project and its tasks
	CreateProjects rbac.Permission = "projects.create"  // create projects in the org
	EditProjects   rbac.Permission = "projects.edit"    // rename the project, create its API tokens
	DeleteProjects rbac.Permission = "projects.delete"  // delete the project
	ManagePeople   rbac.Permission = "projects.members" // give and take the project's roles
	EditTasks      rbac.Permission = "tasks.edit"       // add, check off and delete tasks
)

// Permissions are the app's, for rbac.New, with orgs.InviteMembers, which
// the lead role holds on its project (package orgs declares it too).
var Permissions = []rbac.Permission{ViewProjects, CreateProjects, EditProjects, DeleteProjects, ManagePeople, EditTasks, orgs.InviteMembers}

// The app's roles. Member is given on an org; the others on a project.
const (
	Member      = "member"
	Lead        = "lead"
	Contributor = "contributor"
	Viewer      = "viewer"
)

// Roles are the app's roles. In says where each may be given: an org
// ("org") or a project ("project").
var Roles = []rbac.Role{
	{Name: Member, Title: "Member", Permissions: []rbac.Permission{CreateProjects}, In: []string{orgs.Kind}},
	{Name: Lead, Title: "Lead", Permissions: []rbac.Permission{ViewProjects, EditProjects, DeleteProjects, ManagePeople, EditTasks, orgs.InviteMembers}, In: []string{"project"}},
	{Name: Contributor, Title: "Contributor", Permissions: []rbac.Permission{ViewProjects, EditTasks}, In: []string{"project"}},
	{Name: Viewer, Title: "Viewer", Permissions: []rbac.Permission{ViewProjects}, In: []string{"project"}},
}

// endregion

// OrgRoles are the roles the members page gives on the org, from most to
// least.
var OrgRoles = []string{orgs.OwnerRole, orgs.AdminRole, Member}

// ProjectRoles are the roles a project's page gives, from most to least.
var ProjectRoles = []string{Lead, Contributor, Viewer}
