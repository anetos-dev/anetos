// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/validate"
	"anetos.dev/anetos/web"

	"anetos.dev/anetos/examples/orgs/app/access"
	"anetos.dev/anetos/examples/orgs/app/models"
	"anetos.dev/anetos/examples/orgs/views"
)

// Projects serves an org's projects and their tasks (made with anetos
// make:crud, then moved into the org). Package orgs filters every query:
// a user finds only the org's projects they may view, and their tasks;
// any other is "not found".
type Projects struct {
	Auth *auth.Auth[*models.User]
}

// ProjectList is the input of the list: the page number, from ?page=.
type ProjectList struct {
	Page int `query:"page"`
}

// ProjectID reads {id} from the path.
type ProjectID struct {
	ID int64 `path:"id"`
}

// ProjectInput is the project form. Its validate tags are checked before
// the handler runs: an invalid form goes back with its errors and what
// was typed.
type ProjectInput struct {
	ID          int64  `path:"id"` // when editing
	Name        string `json:"name" label:"projects.labels.name" validate:"required|max:255"`
	Description string `json:"description" label:"projects.labels.description" validate:"max:10000"`
}

// fill copies the form to the row.
func (in ProjectInput) fill(row *models.Project) {
	row.Name = in.Name
	row.Description = in.Description
}

// region: index

// Index lists the projects the user may view, newest first, 20 a page:
// the query names no org and no grant, package orgs adds both.
func (Projects) Index(c *web.Ctx, in ProjectList) (web.Responder, error) {
	page, err := db.Query[models.Project](c).OrderBy(models.ProjectCols.ID.Desc()).Paginate(in.Page, 20)
	if err != nil {
		return nil, err
	}
	return web.Render(views.ProjectsPage(page)), nil
}

// endregion

// New shows the form for a new project.
func (Projects) New(c *web.Ctx) error {
	org, err := current(c)
	if err != nil {
		return err
	}
	if err := rbac.AuthorizeIn(c, org.Scope(), access.CreateProjects); err != nil {
		return err
	}
	return c.Render(http.StatusOK, views.ProjectForm(models.Project{}))
}

// region: create

// Create saves a new project in the org (package db fills org_id) and
// makes its creator its lead, in one transaction.
func (Projects) Create(c *web.Ctx, in ProjectInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeIn(c, org.Scope(), access.CreateProjects); err != nil {
		return nil, err
	}
	me, err := auth.CurrentID(c)
	if err != nil {
		return nil, err
	}
	var row models.Project
	in.fill(&row)
	err = db.Tx(c, func(ctx context.Context) error {
		if err := db.Create(ctx, &row); err != nil {
			return err
		}
		return orgs.Assign(ctx, org, me, row.Scope(), access.Lead)
	})
	if err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "projects.created"))
	return web.RedirectRoute("projects.show", row.ID), nil
}

// endregion

// region: show

// Show shows a project with its tasks and who has a role on it. A
// project of another org, or one the user may not view, is a 404.
func (Projects) Show(c *web.Ctx, in ProjectID) (web.Responder, error) {
	project, err := db.Find[models.Project](c, in.ID)
	if err != nil {
		return nil, err
	}
	tasks, err := db.Query[models.Task](c).Where(models.TaskCols.ProjectID.Eq(project.ID)).OrderBy(models.TaskCols.ID.Asc()).Get()
	if err != nil {
		return nil, err
	}
	people, err := projectPeople(c, project)
	if err != nil {
		return nil, err
	}
	return web.Render(views.ProjectPage(project, tasks, people)), nil
}

// endregion

// projectPeople returns who has a role on the project, and whom it may
// be given to.
func projectPeople(c *web.Ctx, project models.Project) (views.ProjectPeople, error) {
	var p views.ProjectPeople
	org, err := current(c)
	if err != nil {
		return p, err
	}
	grants, err := rbac.Assignments(c, project.Scope())
	if err != nil {
		return p, err
	}
	teamGrants, err := rbac.GroupAssignments(c, project.Scope())
	if err != nil {
		return p, err
	}
	members, err := orgs.Members(c, org)
	if err != nil {
		return p, err
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.UserID)
	}
	users, err := usersByID(c, ids)
	if err != nil {
		return p, err
	}
	teams, err := orgs.Teams(c, org)
	if err != nil {
		return p, err
	}
	for _, g := range grants {
		p.Grants = append(p.Grants, views.Grant{Who: "user:" + g.UserID, Name: users[g.UserID].Name, Role: g.Role})
	}
	for _, g := range teamGrants {
		for _, t := range teams {
			if t.ID == g.GroupID {
				p.Grants = append(p.Grants, views.Grant{Who: "team:" + strconv.FormatInt(t.ID, 10), Name: t.Name, Role: g.Role, Team: true})
			}
		}
	}
	for _, m := range members {
		p.Choices = append(p.Choices, views.PersonChoice{Who: "user:" + m.UserID, Name: users[m.UserID].Name})
	}
	if rbac.CanIn(c, org.Scope(), orgs.ManageTeams) {
		for _, t := range teams {
			p.Choices = append(p.Choices, views.PersonChoice{Who: "team:" + strconv.FormatInt(t.ID, 10), Name: t.Name, Team: true})
		}
	}
	return p, nil
}

// region: visible

// visible returns the project with the ID if the user may view it, and
// may do perm on it: found first (another org's, or one the user can't
// see, is a 404), then checked (403).
func visible(c *web.Ctx, id int64, perm rbac.Permission) (models.Project, error) {
	project, err := db.Find[models.Project](c, id)
	if err != nil {
		return project, err
	}
	return project, rbac.AuthorizeIn(c, project.Scope(), perm)
}

// endregion

// Edit shows the form to edit a project.
func (Projects) Edit(c *web.Ctx, in ProjectID) (web.Responder, error) {
	row, err := visible(c, in.ID, access.EditProjects)
	if err != nil {
		return nil, err
	}
	return web.Render(views.ProjectForm(row)), nil
}

// Update saves the changes to a project.
func (Projects) Update(c *web.Ctx, in ProjectInput) (web.Responder, error) {
	row, err := visible(c, in.ID, access.EditProjects)
	if err != nil {
		return nil, err
	}
	in.fill(&row)
	if err := db.Update(c, &row); err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "projects.updated"))
	return web.RedirectRoute("projects.show", row.ID), nil
}

// region: delete

// Delete deletes a project, its tasks (the foreign key cascades), and
// every role given on it, the API tokens limited to it and the
// invitations to it (orgs.RemoveResource).
func (Projects) Delete(c *web.Ctx, in ProjectID) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	row, err := visible(c, in.ID, access.DeleteProjects)
	if err != nil {
		return nil, err
	}
	err = db.Tx(c, func(ctx context.Context) error {
		if err := db.Delete(ctx, &row); err != nil {
			return err
		}
		return orgs.RemoveResource(ctx, org, row.Scope())
	})
	if err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "projects.deleted"))
	return web.RedirectRoute("projects.index"), nil
}

// endregion

// TaskInput is a new task.
type TaskInput struct {
	ID    int64  `path:"id"`
	Title string `json:"title" label:"tasks.labels.title" validate:"required|max:255"`
}

// region: tasks

// CreateTask adds a task to a project. Package db refuses a task whose
// project the user can't see, or that isn't the org's; the check is for
// the permission to edit its tasks.
func (Projects) CreateTask(c *web.Ctx, in TaskInput) (web.Responder, error) {
	project, err := visible(c, in.ID, access.EditTasks)
	if err != nil {
		return nil, err
	}
	if err := db.Create(c, &models.Task{ProjectID: project.ID, Title: in.Title}); err != nil {
		return nil, err
	}
	return web.RedirectRoute("projects.show", project.ID), nil
}

// endregion

// TaskPath is a task of a project: /projects/{id}/tasks/{task}.
type TaskPath struct {
	ID   int64 `path:"id"`
	Task int64 `path:"task"`
}

// task returns the project's task, if the user may edit its tasks.
func task(c *web.Ctx, in TaskPath) (models.Task, error) {
	project, err := visible(c, in.ID, access.EditTasks)
	if err != nil {
		return models.Task{}, err
	}
	return db.Query[models.Task](c).Where(models.TaskCols.ID.Eq(in.Task), models.TaskCols.ProjectID.Eq(project.ID)).First()
}

// UpdateTask checks a task off, or back on.
func (Projects) UpdateTask(c *web.Ctx, in TaskPath) (web.Responder, error) {
	t, err := task(c, in)
	if err != nil {
		return nil, err
	}
	t.Done = !t.Done
	if err := db.Update(c, &t); err != nil {
		return nil, err
	}
	return web.RedirectRoute("projects.show", t.ProjectID), nil
}

// DeleteTask deletes a task.
func (Projects) DeleteTask(c *web.Ctx, in TaskPath) (web.Responder, error) {
	t, err := task(c, in)
	if err != nil {
		return nil, err
	}
	if err := db.Delete(c, &t); err != nil {
		return nil, err
	}
	return web.RedirectRoute("projects.show", t.ProjectID), nil
}

// GiveInput gives a member or a team a role on the project: Who is
// "user:<id>" or "team:<id>".
type GiveInput struct {
	ID   int64  `path:"id"`
	Who  string `json:"who" validate:"required|max:40"`
	Role string `json:"role" validate:"required|in:lead,contributor,viewer"`
}

// region: give

// Give gives a member, or a team, a role on the project, replacing the
// one they had there. Its leads give members roles; giving a team one
// takes managing the org's teams. No one gives a role they couldn't
// have (rbac.AuthorizeRole).
func (Projects) Give(c *web.Ctx, in GiveInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	project, err := visible(c, in.ID, access.ManagePeople)
	if err != nil {
		return nil, err
	}
	scope := project.Scope()
	if err := rbac.AuthorizeRole(c, scope, in.Role); err != nil {
		return nil, err
	}
	if err := setRole(c, org, scope, in.Who, in.Role); err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "projects.people.given"))
	return web.RedirectRoute("projects.show", project.ID), nil
}

// endregion

// WhoInput names a member or a team of the project's people.
type WhoInput struct {
	ID  int64  `path:"id"`
	Who string `json:"who" validate:"required|max:40"`
}

// TakeAway takes the role of a member or a team on the project away.
func (Projects) TakeAway(c *web.Ctx, in WhoInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	project, err := visible(c, in.ID, access.ManagePeople)
	if err != nil {
		return nil, err
	}
	if err := setRole(c, org, project.Scope(), in.Who, ""); err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "projects.people.removed"))
	return web.RedirectRoute("projects.show", project.ID), nil
}

// setRole makes role ("": none) the member's or the team's only role in
// scope. A member must be one of the org's; a team, the org's.
func setRole(c *web.Ctx, org *orgs.Org, scope rbac.Scope, who, role string) error {
	var roles []string
	if role != "" {
		roles = []string{role}
	}
	kind, id, _ := strings.Cut(who, ":")
	switch kind {
	case "user":
		if ok, err := orgs.IsMember(c, org, id); err != nil {
			return err
		} else if !ok {
			return validate.Fail("who", i18n.T(c, "orgs.errors.not_member"))
		}
		if err := rbac.AuthorizeRolesOf(c, scope, id); err != nil {
			return err
		}
		return orgs.Sync(c, org, id, scope, roles...)
	case "team":
		teamID, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return db.ErrNotFound
		}
		if _, err := manageTeam(c, teamID); err != nil { // the org's, and the user holds what it has
			return err
		}
		return orgs.SyncTeam(c, org, teamID, scope, roles...)
	}
	return validate.Fail("who", i18n.T(c, "orgs.errors.not_member"))
}

// InviteInput invites someone to the project with a role.
type InviteInput struct {
	ID    int64  `path:"id"`
	Email string `json:"email" label:"orgs.labels.email" validate:"required|email|max:255"`
	Role  string `json:"role" validate:"required|in:lead,contributor,viewer"`
}

// region: invite-project

// Invite invites someone to the project: they join the org with the role
// on this project only. orgs.Invite checks that the user may invite there
// (the lead role has orgs.InviteMembers on its project) and give the
// role.
func (Projects) Invite(c *web.Ctx, in InviteInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	project, err := db.Find[models.Project](c, in.ID)
	if err != nil {
		return nil, err
	}
	target := orgs.Target{Scope: project.Scope(), Roles: []string{in.Role}}
	if _, err := orgs.Invite(c, org, in.Email, target); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.invited", "email", in.Email))
	return web.RedirectRoute("projects.show", project.ID), nil
}

// endregion

// NewProjectToken names a new API token limited to the project.
type NewProjectToken struct {
	ID   int64  `path:"id"`
	Name string `json:"name" label:"projects.labels.token" validate:"required|max:100"`
}

// region: token

// CreateToken issues the user an API token limited to the project: it
// works only in the org's routes, and sees this project and its tasks,
// with the user's roles on it, never more.
func (h Projects) CreateToken(c *web.Ctx, in NewProjectToken) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	project, err := visible(c, in.ID, access.EditProjects)
	if err != nil {
		return nil, err
	}
	u, err := auth.Current[*models.User](c)
	if err != nil {
		return nil, err
	}
	// In one transaction: LimitTo locks the user's seat, so removing them
	// from the org waits for the token, and deletes it.
	var plain string
	err = db.Tx(c, func(ctx context.Context) error {
		limit, err := orgs.LimitTo(ctx, org, u.AuthID(), project.Scope()) // checks the project and the user
		if err != nil {
			return err
		}
		plain, _, err = h.Auth.CreateToken(ctx, u, in.Name, []string{"*"}, 90*24*time.Hour, limit)
		return err
	})
	if err != nil {
		return nil, err
	}
	c.Session().Flash("token", plain)
	return web.RedirectRoute("projects.show", project.ID), nil
}

// endregion
