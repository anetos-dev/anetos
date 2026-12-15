---
title: Add organizations
since: v0.8.0
group: "Organizations"
weight: 351
---

# Add organizations

Give your app organizations: members with roles, teams, and data that
each org sees as its own, with package `orgs`.

This guide builds them by hand, to show how they work and for apps that
need their own: in a project of any stack, `anetos make:orgs` (since
v0.9) writes these pages or endpoints for you
([Generate organizations](organizations-generated.md)). The code here
comes from [`examples/orgs`](../../../examples/orgs), a web app made
with `anetos new` and `anetos make:auth`, where people work on projects
and their tasks in orgs. How it works underneath is in
[Organizations](../concepts/organizations.md).

## Before you start

- Accounts: `make:auth` ([Add user accounts](accounts.md)) or your own
  users with package `auth`. Users need a verified email address to
  create orgs and invite.
- [Roles and permissions](roles-and-permissions.md): access in an org
  is rbac's roles.
- The models you want in orgs. A project made with `make:crud` is a
  good start: this guide moves one into the org.

## Steps

### 1. Declare the roles

Declare the app's permissions and roles as usual. `In` says where each
role may be given: on an org (`orgs.Kind`) or on a project. Package
`orgs` adds its own, the org's owners and admins, who hold every
permission in it.

```go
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
```

(Copied from [`examples/orgs/app/access/access.go`](../../../examples/orgs/app/access/access.go), region `permissions`.)

### 2. Set up the package

Add rbac's and orgs' migrations, set up rbac, then `orgs.New`, after
`db.Connect`. Declare the resource kind and the permission that makes
one visible, and list the org-owned models with `o.Own`:

```go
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
```

(Copied from [`examples/orgs/orgs.go`](../../../examples/orgs/orgs.go), region `setup`.)

In an API project (`anetos new --stack=api`), `setupAuth` has no
session manager: leave out the `sessions` parameter, and build the
groups from the token middleware (step 4).

`setup` calls it after `setupAuth`, and `go run . migrate` creates the
tables (`orgs`, `org_members`, `org_invitations`, `org_changes`, and
rbac's).

`o.SetContacts` gives the package the users' addresses, which package
auth doesn't know:

```go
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
```

(Copied from [`examples/orgs/orgs.go`](../../../examples/orgs/orgs.go), region `contacts`.)

### 3. Make the models org-owned

Embed `orgs.Owned` in each model that belongs to an org. A resource,
on which roles are given, has a `ScopeKind` method and a `Scope` method
giving its chain from the org:

```go
// Project is a project of an org: a resource, on which roles are given
// (ScopeKind). Embedding orgs.Owned adds org_id, which package db fills on
// insert and filters every statement by; setupOrgs lists the model with
// Orgs.Own.
type Project struct {
	db.Model // id, created_at, updated_at
	orgs.Owned
	Name        string `db:"name"`
	Description string `db:"description"`
}

// ScopeKind makes projects a resource: the rbac scope kind of their
// grants ("project:7"), declared with Registry.DeclareResource.
func (Project) ScopeKind() string { return "project" }

// Scope is the project's chain from its org ("org:3/project:7"): what
// rbac's checks and orgs' functions take.
func (p Project) Scope() rbac.Scope {
	return rbac.ChainOf(rbac.ScopeOf(orgs.Kind, p.OrgID), rbac.ScopeOf("project", p.ID))
}
```

(Copied from [`examples/orgs/app/models/project.go`](../../../examples/orgs/app/models/project.go), region `project`.)

A child of a resource names the column of its resource with
`orgs:"resource"` (the kind comes from its name, `project_id`; write
`orgs:"resource=board"` for another):

```go
// Task is a task of a project: a child of a resource. A user sees the
// tasks of the projects they may view, and none other; the orgs:"resource"
// tag names the column that points at the project.
type Task struct {
	db.Model
	orgs.Owned
	ProjectID int64  `db:"project_id" orgs:"resource"`
	Title     string `db:"title"`
	Done      bool   `db:"done"`
}
```

(Copied from [`examples/orgs/app/models/task.go`](../../../examples/orgs/app/models/task.go), region `task`.)

A model the org owns that isn't a resource nor a child (its labels, say)
only embeds `orgs.Owned`: every member sees all of the org's.

In the migration, `orgs.OwnedColumns` adds `org_id` with its foreign
key, and `orgs.References` makes the child's foreign key include it, so
the database refuses a task under another org's project:

```go
func init() {
	All.AddFunc("2026_12_12_210633_create_projects_and_tasks_tables",
		func(s *migrate.Schema) error {
			return errors.Join(
				s.Create("projects", func(t *migrate.Table) {
					t.ID()
					orgs.OwnedColumns(t) // org_id, its foreign key, and a unique (org_id, id)
					t.String("name", 255)
					t.Text("description")
					t.Timestamps()
				}),
				s.Create("tasks", func(t *migrate.Table) {
					t.ID()
					orgs.OwnedColumns(t)
					t.ForeignID("project_id")
					// (org_id, project_id) to the project's (org_id, id): the
					// database refuses a task under another org's project.
					orgs.References(t, "project_id", "projects").CascadeOnDelete()
					t.String("title", 255)
					t.Boolean("done").Default(false)
					t.Timestamps()
				}))
		},
		func(s *migrate.Schema) error {
			return errors.Join(s.DropIfExists("tasks"), s.DropIfExists("projects"))
		},
	)
}
```

(Copied from [`examples/orgs/database/migrations/2026_12_12_210633_create_projects_and_tasks_tables.go`](../../../examples/orgs/database/migrations/2026_12_12_210633_create_projects_and_tasks_tables.go), region `migration`.)

> **Note:** A table that has rows already needs its `org_id` filled
> before the column can be required: add it nullable, set each row's
> org in a migration, then make it `NOT NULL`. See [Existing
> tables](../upgrade/v0.8.md#existing-tables).

### 4. Put the routes in the org

`o.Group` returns the router of an org's pages, under the logged-in
group: `/orgs/{org}/…`. Its middleware finds the org by its slug and
lets its members in; anyone else gets a 404.

```go
// In an org: o.Group finds it from the path and lets in its members
// only (404 for anyone else). Route URLs fill {org} from the current
// org: web.URL(ctx, "projects.index") is /orgs/acme/projects.
in := o.Group(loggedIn)
projects := handlers.Projects{Auth: a}
in.Get("/projects", web.H(projects.Index)).Name("projects.index")
in.Get("/projects/new", projects.New).Name("projects.new")
in.Post("/projects", web.H(projects.Create)).Name("projects.create")
in.Get("/projects/{id}", web.H(projects.Show)).Name("projects.show")
in.Get("/projects/{id}/edit", web.H(projects.Edit)).Name("projects.edit")
in.Put("/projects/{id}", web.H(projects.Update)).Name("projects.update")
in.Delete("/projects/{id}", web.H(projects.Delete)).Name("projects.delete")
in.Post("/projects/{id}/tasks", web.H(projects.CreateTask)).Name("tasks.create")
in.Put("/projects/{id}/tasks/{task}", web.H(projects.UpdateTask)).Name("tasks.update")
in.Delete("/projects/{id}/tasks/{task}", web.H(projects.DeleteTask)).Name("tasks.delete")
in.Post("/projects/{id}/people", web.H(projects.Give)).Name("projects.people.give")
in.Post("/projects/{id}/people/remove", web.H(projects.TakeAway)).Name("projects.people.remove")
in.Post("/projects/{id}/invitations", web.H(projects.Invite)).Name("projects.invite")
// A token works without the browser: the password again first.
in.With(a.RequireConfirmed).Post("/projects/{id}/tokens", web.H(projects.CreateToken)).Name("projects.tokens.create")
```

(Copied from [`examples/orgs/routes/orgs.go`](../../../examples/orgs/routes/orgs.go), region `in-org`.)

In an API project, the org's group is under the token group, and its
route names can take a prefix as the API's do:

```go
// illustrative
api := r.Group("/api/v1", a.TokenMiddleware, a.Require).As("api.")
in := o.Group(api) // /api/v1/orgs/{org}/…
in.Get("/projects", web.H(projects.Index)).Name("projects.index") // api.projects.index
```

The routes outside any org list the user's orgs, create one, and take
invitations and transfers:

```go
// Outside any org: the user's orgs, a new org, their invitations and
// transfer offers, and the orgs they may restore.
home := handlers.Orgs{Auth: a}
loggedIn.Get("/orgs", home.Index).Name("orgs.index")
loggedIn.Post("/orgs", web.H(home.Create)).Name("orgs.create")
loggedIn.Post("/invitations/{id}/accept", web.H(invite.Accept)).Name("invitations.accept")
loggedIn.Post("/invitations/{id}/decline", web.H(invite.Decline)).Name("invitations.decline")
loggedIn.Post("/transfers/{id}/accept", web.H(home.AcceptTransfer)).Name("transfers.accept")
loggedIn.Post("/transfers/{id}/cancel", web.H(home.CancelOffer)).Name("transfers.cancel")
loggedIn.Post("/deleted-orgs/{id}/restore", web.H(home.Restore)).Name("orgs.restore")
```

(Copied from [`examples/orgs/routes/orgs.go`](../../../examples/orgs/routes/orgs.go), region `outside`.)

### 5. Query as if there were one org

The handlers get the org that `o.Group` found with `orgs.Current`; the
example wraps it in a helper (its other helpers, such as `prove` and
`formError`, are in the same file):

```go
// current returns the request's org, which o.Group found from the path.
func current(ctx context.Context) (*orgs.Org, error) {
	org, ok := orgs.Current(ctx)
	if !ok {
		return nil, errNoOrg
	}
	return org, nil
}
```

(Copied from [`examples/orgs/app/handlers/orgs_common.go`](../../../examples/orgs/app/handlers/orgs_common.go), region `current`.)

In the org's routes, package db filters every statement: the handler
names no org and no grant. A user gets the org's projects they may
view, and Ada, an owner, all of them:

```go
// Index lists the projects the user may view, newest first, 20 a page:
// the query names no org and no grant, package orgs adds both.
func (Projects) Index(c *web.Ctx, in ProjectList) (web.Responder, error) {
	page, err := db.Query[models.Project](c).OrderBy(models.ProjectCols.ID.Desc()).Paginate(in.Page, 20)
	if err != nil {
		return nil, err
	}
	return web.Render(views.ProjectsPage(page)), nil
}
```

(Copied from [`examples/orgs/app/handlers/projects.go`](../../../examples/orgs/app/handlers/projects.go), region `index`.)

`db.Find` of a project of another org, or one the user may not view,
is `db.ErrNotFound`, a 404:

```go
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
```

(Copied from [`examples/orgs/app/handlers/projects.go`](../../../examples/orgs/app/handlers/projects.go), region `show`.)

An insert gets the current org's `org_id`. Who may create is the app's
check, on the org; here the creator becomes the project's lead in the
same transaction:

```go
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
```

(Copied from [`examples/orgs/app/handlers/projects.go`](../../../examples/orgs/app/handlers/projects.go), region `create`.)

A child is created under its resource. Package db refuses one whose
project the user can't see, or that isn't the org's; the check is for
the permission:

```go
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
```

(Copied from [`examples/orgs/app/handlers/projects.go`](../../../examples/orgs/app/handlers/projects.go), region `tasks`.)

Deleting a resource takes `orgs.RemoveResource` too: the roles given on
it, the tokens limited to it and the invitations to it go with it.

```go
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
```

(Copied from [`examples/orgs/app/handlers/projects.go`](../../../examples/orgs/app/handlers/projects.go), region `delete`.)

### 6. Check permissions on a resource's chain

`rbac.AuthorizeIn` with a resource's `Scope()` passes by a grant on the
project or on the org. Find the project first, so another org's, or one
the user can't see, is a 404 rather than a 403:

```go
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
```

(Copied from [`examples/orgs/app/handlers/projects.go`](../../../examples/orgs/app/handlers/projects.go), region `visible`.)
 Roles in an org are given through package
`orgs`, which keeps each member's seat with their grants; check first
that the user may give the role (`rbac.AuthorizeRole`):

```go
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
```

(Copied from [`examples/orgs/app/handlers/projects.go`](../../../examples/orgs/app/handlers/projects.go), region `give`.)

### 7. Create orgs

`orgs.Create` makes the logged-in user the org's owner. Its slug is in
its URLs for good; its name can change. `orgs.URL` links into an org
from outside it:

```go
// Create creates an org, the user its owner, and goes to its projects.
// An app that limits or charges for orgs checks that first.
func (Orgs) Create(c *web.Ctx, in NewOrg) (web.Responder, error) {
	org, err := orgs.Create(c, in.Slug, in.Name)
	if err != nil {
		return nil, formError(c, err) // the slug taken, the address not verified…
	}
	url, err := orgs.URL(c, org, "projects.index") // a link into an org from outside it
	if err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.created", "org", org.Name))
	return web.Redirect(url), nil
}
```

(Copied from [`examples/orgs/app/handlers/orgs.go`](../../../examples/orgs/app/handlers/orgs.go), region `create`.)

Give each user a personal org when they register, in the same
transaction as the user (`ORGS_PERSONAL=false` turns them off):

```go
// Each user has an org of their own (ORGS_PERSONAL=false: none).
if _, err := orgs.CreatePersonal(ctx, u.AuthID(), i18n.T(ctx, "orgs.personal")); err != nil {
	return err
}
```

(Copied from [`examples/orgs/app/handlers/auth.go`](../../../examples/orgs/app/handlers/auth.go), region `personal`.)

The name is the app's words, from its catalog: add the key
(`orgs.personal: "Personal"` in `locales/en/orgs.yaml`) or pass a
string. Creating the personal org takes no password, even in a request
of another user's (an administrator creating accounts): its user is its
first owner, and nobody else's role changes.

For users who registered before, `go run . orgs:personal` creates
theirs; it walks the users `o.SetUsers` gives.

### 8. Manage members and teams

The org's members page gives roles on the org. Making someone an owner,
or taking the role from one, takes the acting user's password in the
request (step 1 of [Transfer and delete orgs](org-transfer-and-deletion.md#1-ask-for-the-password-in-the-request)):

```go
// SetRole makes role the member's only role on the org. Only owners make
// or unmake owners (rbac.AuthorizeRole, rbac.AuthorizeRolesOf), with
// their password; the org keeps an owner (orgs.ErrLastOwner).
func (h Members) SetRole(c *web.Ctx, in RoleInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeIn(c, org.Scope(), orgs.ManageMembers); err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeRole(c, org.Scope(), in.Role); err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeRolesOf(c, org.Scope(), in.User); err != nil {
		return nil, err
	}
	if ok, err := orgs.IsMember(c, org, in.User); err != nil || !ok {
		return nil, notMember(err)
	}
	if in.Password != "" {
		if err := prove(c, h.Auth, in.Proof); err != nil {
			return nil, err
		}
	}
	if err := orgs.Sync(c, org, in.User, org.Scope(), in.Role); err != nil {
		return nil, formError(c, err) // the last owner; an owner changed without the password
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.role_saved"))
	return web.RedirectRoute("members.index"), nil
}
```

(Copied from [`examples/orgs/app/handlers/members.go`](../../../examples/orgs/app/handlers/members.go), region `set-role`.)

Teams are managed by those holding `orgs.ManageTeams` (owners and
admins):

```go
// Create creates a team in the org.
func (Teams) Create(c *web.Ctx, in TeamInput) (web.Responder, error) {
	org, err := manageTeams(c)
	if err != nil {
		return nil, err
	}
	team, err := orgs.CreateTeam(c, org, in.Name)
	if err != nil {
		return nil, formError(c, err)
	}
	return web.RedirectRoute("teams.show", team.ID), nil
}
```

(Copied from [`examples/orgs/app/handlers/teams.go`](../../../examples/orgs/app/handlers/teams.go), region `create-team`.)

Find a team in the org before rbac's check on it: another org's team is
then "not found", where the check alone would answer "forbidden" and
confirm it exists.

```go
// manageTeam checks that the user may manage the org's team id: it must
// be the org's (another org's is "not found", before rbac's check could
// say "forbidden" and tell that it exists), and the user must hold what
// it gives, as no one gives more than they have (rbac.AuthorizeGroup).
func manageTeam(c *web.Ctx, id int64) (*orgs.Org, error) {
	org, err := manageTeams(c)
	if err != nil {
		return nil, err
	}
	if _, err := orgs.FindTeam(c, org, id); err != nil {
		return nil, err
	}
	return org, rbac.AuthorizeGroup(c, id)
}
```

(Copied from [`examples/orgs/app/handlers/teams.go`](../../../examples/orgs/app/handlers/teams.go), region `team-check`.)

Only the org's members join a team; others are
[invited](org-invitations.md).

```go
// AddMember adds a member of the org to the team: they get the team's
// roles. Only the org's members join teams; others are invited.
func (Teams) AddMember(c *web.Ctx, in TeamMemberInput) (web.Responder, error) {
	org, err := manageTeam(c, in.ID)
	if err != nil {
		return nil, err
	}
	if err := orgs.AddToTeam(c, org, in.ID, in.User); err != nil {
		if errors.Is(err, orgs.ErrNotMember) {
			return nil, validate.Fail("user", i18n.T(c, "orgs.errors.not_member"))
		}
		return nil, err
	}
	return web.RedirectRoute("teams.show", in.ID), nil
}
```

(Copied from [`examples/orgs/app/handlers/teams.go`](../../../examples/orgs/app/handlers/teams.go), region `add-to-team`.)

### 9. Work outside requests

Seeders, commands and tests have no URL: `orgs.As` gives package db the
org and the user it works for, as their request would. `orgs.In(ctx,
org)` acts on the whole org, and `orgs.Each` on every org in turn.

```go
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
```

(Copied from [`examples/orgs/database/demo/demo.go`](../../../examples/orgs/database/demo/demo.go), region `seed`.)

Queue jobs and async event listeners keep the org and user of the
request that started them; nothing to pass.

### 10. Give tokens limited to a project

An API token can be limited to one resource: it then works only in its
org's routes, and sees that project and its tasks, with at most its
user's roles there. Create it in the same transaction as
`orgs.LimitTo`:

```go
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
```

(Copied from [`examples/orgs/app/handlers/projects.go`](../../../examples/orgs/app/handlers/projects.go), region `token`.)

Anywhere else, such a token gets 403: on the user's other orgs, on
`/me`, on creating tokens or orgs. The API's routes are in the org too,
under the token group:

```go
// The API, with tokens: a token limited to a project
// (projects.tokens.create) works only in its org's routes, and sees
// that project and its tasks there.
api := o.Group(r.Group("/api", a.TokenMiddleware, a.Require))
api.Get("/projects/{id}/tasks", web.H(handlers.ListTasks)).Name("api.tasks.index")
api.Post("/projects/{id}/tasks", web.H(handlers.AddTask)).Name("api.tasks.create")
```

(Copied from [`examples/orgs/routes/orgs.go`](../../../examples/orgs/routes/orgs.go), region `api`.)

## Complete example

[`examples/orgs`](../../../examples/orgs): `go run . migrate`,
`go run . db:seed` and log in as `ada@example.com`, `bob@example.com`
or `carl@example.com` (password `password`) to compare what each sees.

## How it works

`o.Own` gives package db a filter per listed model. In an org's request
it adds `org_id = <the org>`, and for a resource the IDs the user may
view, to every statement: queries, writes by row or in bulk, inserts,
relations, search. Without a current org, a statement on an owned model
fails. See [Organizations](../concepts/organizations.md#the-filters).

## Testing it

Test each entry point as people of two orgs: another org's owner gets a
404 at your org's URLs, and at their own org's with your org's IDs; a
member without the grant gets a 403, or a 404 for a project they can't
see. `examples/orgs` keeps the routes in a table and fails for a route
of the org's that isn't in it:

```go
// TestEveryEntryPoint proves, for each of the org's routes, that no row
// crosses orgs and none reaches a user without a grant: Globex's owner
// gets a 404 at each of Acme's URLs, and at Globex's own with Acme's IDs;
// an Acme member without the grant gets a 403 or a 404 (for a project
// they can't see); and one with it gets through.
func TestEveryEntryPoint(t *testing.T) {
	covered := map[string]bool{}
	for _, e := range entries {
		covered[e.route] = true
		t.Run(e.route, func(t *testing.T) {
			app, w, inv := world(t)
			v := acmeIDs(e, w, inv)
			// Another org's owner, at Acme's URL.
			e.call(t, app, w, w.Carl, e.url(v)).AssertNotFound()
			// The same, at their own org's URL with Acme's IDs.
			cross := v
			cross.org = "globex"
			if hasID(e.path) {
				e.call(t, app, w, w.Carl, e.url(cross)).AssertNotFound()
			}
			if e.denied != nil {
				e.call(t, app, w, e.denied(w), e.url(v)).AssertStatus(e.deny)
			}
			if e.allowed != nil {
				r := e.call(t, app, w, e.allowed(w), e.url(v)).AssertStatus(e.allow)
				if !e.api && e.method != "GET" {
					r.AssertNoValidationErrors() // a failed form answers 303 too
				}
			}
		})
	}
	for _, name := range outside {
		covered[name] = true
	}
	app := anetostest.New(t, setup)
	for _, r := range app.Router().Routes() {
		if strings.HasSuffix(r.File, "routes/orgs.go") && !covered[r.Name] {
			t.Errorf("route %s %s (%s) of routes/orgs.go isn't tested", r.Method, r.Pattern, r.Name)
		}
	}
}

// outside are the routes of routes/orgs.go outside any org, each tested
// by TestOutsideRoutes (and the flows).
var outside = []string{"orgs.index", "orgs.create", "invitations.link", "invitations.open", "invitations.decline-link",
	"invitations.accept-link", "invitations.accept", "invitations.decline", "transfers.accept", "transfers.cancel", "orgs.restore"}

// TestOutsideRoutes checks the routes outside any org: each acts on the
// user's own orgs, invitations and offers only, by whatever ID is given.
func TestOutsideRoutes(t *testing.T) {
	app, w, inv := world(t)
	// The orgs page lists the user's own.
	as(t, app, w.Carl).Get("/orgs").AssertOK().AssertSee("Globex").AssertDontSee("Acme")
	app.PostForm("/orgs", url.Values{"slug": {"acme"}, "name": {"Mine"}}).AssertValidationErrors("slug")
	// Another address's invitation, by its ID or its link: as good as none.
	token := lastInvitation(t, app, "new@example.com")
	app.PostForm("/invitations/"+itoa(inv.ID)+"/accept", nil).AssertRedirect("/orgs").
		AssertSessionHas("error", "This invitation has expired, or was used or revoked.")
	app.PostForm("/invitations/"+itoa(inv.ID)+"/decline", nil).AssertStatus(http.StatusNotFound)
	app.PostForm("/invitations/accept", url.Values{"token": {token}}).AssertRedirect("/orgs").
		AssertSessionHas("error", "This invitation is for another email address: log in with that one.")
	// Its link's page opens for anyone with it, and declines with it.
	app.Get("/invitations").AssertOK().AssertHeader("Cache-Control", "no-store").AssertHeader("Referrer-Policy", "no-referrer")
	app.PostForm("/invitations/open", url.Values{"token": {token}}).AssertOK().AssertSee("Join Acme")
	app.PostForm("/invitations/open", url.Values{"token": {"not-a-token"}}).AssertOK().AssertSee("expired, or was used or revoked")
	app.PostForm("/invitations/decline", url.Values{"token": {token}}).AssertRedirect("/")
	// A transfer offered to someone else, a deleted org someone else owns.
	withCoOwner(t, app, w)
	as(t, app, w.Ada).PostForm("/orgs/acme/transfer", with(proof, "email", "carl@example.com", "slug", "acme")).AssertNoValidationErrors()
	as(t, app, w.Fay).PostForm("/orgs/acme/change/approve", proof).AssertNoValidationErrors()
	offers, err := orgs.TransfersFor(app.Context(), w.Carl.AuthID())
	if err != nil || len(offers) != 1 {
		t.Fatalf("offers: %v, %v", offers, err)
	}
	as(t, app, w.Dan).PostForm("/transfers/"+itoa(offers[0].Change.ID)+"/accept", proof).AssertNotFound()
	app.PostForm("/transfers/"+itoa(offers[0].Change.ID)+"/cancel", nil).AssertNotFound()
	as(t, app, w.Ada).PostForm("/orgs/acme/change/cancel", nil)
	app.PostForm("/orgs/acme/delete", with(proof, "slug", "acme")).AssertRedirect("/orgs/acme/settings") // waits for Fay
	as(t, app, w.Fay).PostForm("/orgs/acme/change/approve", proof).AssertRedirect("/orgs")
	as(t, app, w.Dan).PostForm("/deleted-orgs/"+itoa(w.Acme.ID)+"/restore", nil).AssertNotFound()
	as(t, app, w.Carl).PostForm("/deleted-orgs/"+itoa(w.Acme.ID)+"/restore", nil).AssertNotFound()
}

// TestIDsInFormsCrossingOrgs checks the IDs a form sends in its body:
// another org's member, team or invitation target is refused, in an org
// where the user may do the rest.
func TestIDsInFormsCrossingOrgs(t *testing.T) {
	app, w, _ := world(t)
	rockets := "/orgs/globex/projects/" + itoa(w.Rockets.ID)
	as(t, app, w.Carl)
	app.PostForm(rockets+"/people", url.Values{"who": {"user:" + w.Dan.AuthID()}, "role": {"viewer"}}).AssertValidationErrors("who")
	app.PostForm(rockets+"/people", url.Values{"who": {"team:" + itoa(w.Design.ID)}, "role": {"viewer"}}).AssertNotFound()
	app.PostForm(rockets+"/people/remove", url.Values{"who": {"team:" + itoa(w.Design.ID)}}).AssertNotFound()
	app.PostForm("/orgs/globex/invitations", url.Values{"email": {"x@example.com"}, "target": {"team:" + itoa(w.Design.ID)}}).AssertNotFound()
	team, err := orgs.CreateTeam(orgs.As(app.Context(), w.Globex, w.Carl.AuthID()), w.Globex, "Ops")
	if err != nil {
		t.Fatal(err)
	}
	app.PostForm("/orgs/globex/teams/"+itoa(team.ID)+"/members", url.Values{"user": {w.Dan.AuthID()}}).AssertValidationErrors("user")
	app.PutForm("/orgs/globex/members/"+w.Dan.AuthID(), url.Values{"role": {"member"}}).AssertNotFound()
	if ok, _ := orgs.IsMember(app.Context(), w.Globex, w.Dan.AuthID()); ok {
		t.Error("Dan got into Globex")
	}
}
```

(Copied from [`examples/orgs/isolation_test.go`](../../../examples/orgs/isolation_test.go), region `entry-points`.)

Run the tests on each database you deploy to (`DB_DRIVER` and `DB_URL`).

An API's routes take tokens, not the session: create one per user in
the test (`a.CreateToken`, in a transaction with `orgs.LimitTo` for a
limited one) and set it with `app.WithHeader("Authorization", "Bearer
"+token)`, which replaces the header of the requests before.

## Common problems

**"orgs: no current org"** (500): a statement on an org-owned model
outside the org's routes. In a request, put the route in `o.Group`; in
a command, seeder or test, use `orgs.As`, `orgs.In` or `orgs.Each`.

**403 when making someone an owner** (`auth.ErrNotReauthenticated`):
the request didn't carry the acting user's password. Ask for it in that
form and call `a.Reauthenticate` first; an API can answer it as a 422 on
the `password` field, as the example's `formError` does for its pages.

**"orgs: SQL written by hand names an org-owned table"** (500): a
`Join`, `WhereRaw`, `db.Raw` or `db.Exec` names an owned table. Use a
relation (`With`, `WhereHas`), or, for upkeep across orgs,
`orgs.Unfiltered(ctx, "reason")`, which `security:check` lists.

**"orgs: … embeds orgs.Owned but isn't listed"**: the model isn't in
`o.Own`'s list, so every statement on it fails. List it.

**A new project doesn't show up**: its creator has no role on it. Give
one in the same transaction (step 5), or give the user an org-wide role.

**403 for another org's team, project or invitation**: a check ran
before finding the thing in the org. Find it first (`db.Find`,
`orgs.FindTeam`), so another org's is a 404.

**`doctor` warns of a unique key without `org_id`**: two orgs can't
both have the value, and one learns that the other does. Add `org_id`
to the key.

## Next steps

- [Invite people to an org](org-invitations.md).
- [Transfer and delete orgs](org-transfer-and-deletion.md).
- [The orgs reference](../reference/orgs.md).
