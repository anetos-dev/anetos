---
title: Generate an org's data
since: v0.9.0
group: "Organizations"
weight: 350
---

# Generate an org's data

Add the data that lives in an org (projects, their tasks, the org's
tags) with `anetos make:crud --org`: the model, its table, its pages or
endpoints, who may do what, and tests that cross orgs and permissions.

The code is yours to change. Package `orgs` keeps the rules: every query
sees only the current org's rows, and the resources a user may view
([Organizations](../concepts/organizations.md) explains them). [Add
organizations](add-organizations.md#3-make-the-models-org-owned) makes a
model org-owned by hand.

## Before you start

- A project of any stack with organizations: `go tool anetos
  make:auth`, then `go tool anetos make:orgs` ([Generate
  organizations](organizations-generated.md)).
- In an API project with a single-page app in React, Vue or Svelte,
  `make:crud --org` writes the app's pages too.

## Steps

### 1. Choose the kind

| Flag | What it makes | Who sees a row | Who changes it |
|---|---|---|---|
| `--org` | A resource, with roles given on each row | Those with a role on it (or on the org) | Its managers and editors |
| `--org=open` | A resource every org role sees | Every org role (a guest: those they have a role on) | Its managers and editors |
| `--org=shared` | The org's data, with no roles of its own | Every org role (`<table>.view`) | Members (`<table>.manage`) |
| `--parent=<Model>` | A child of a resource or of another child | Those who see its resource | Its resource's roles |

A resource gets three roles of its own: `<kind>-manager` (changing and
deleting it, its people, inviting people to it, and everything on its
children), `-editor` (changing it and its children) and `-viewer`
(seeing it and its children). The org's owners and admins
hold every permission. A guest, a member with roles on some resources
only (invited to one, or on a team with roles), sees those and nothing
else of the org's: no open resource or shared data, no members or
teams. An open resource's view permission is the `member` role's, so
every org role sees it.

### 2. Make a resource

```bash
go tool anetos make:crud Project name:string description:text:optional --org
```

```text
created app/models/project.go
created database/migrations/2026_12_13_123310_create_projects_table.go
created app/access/projects.go
created app/handlers/projects.go
created views/projects.templ
created routes/projects.go
created projects_test.go
created locales/en/projects.yaml
created org_routes_test.go
created app/handlers/org_resources.go
created views/org_resources.go
created views/org_resources.templ
created locales/en/org_resources.yaml
updated orgs.go: ownedModels declares the project kind and owns models.Project
updated routes/orgs.go: Orgs calls Projects(in, a)
updated views/org.templ: the org's nav links to the projects
wrote app/models/models_gen.go
```

The org's owners and admins create projects; the creator becomes the
project's manager. A project's page lists who has a role on it, gives
and takes roles (to members, and to teams for those who manage them),
invites someone by email to that project alone, and creates an API token
limited to it (with the password). Deleting asks first. The org's nav
links to the list.

The `org_resources` files are the helpers every resource kind shares:
the first `make:crud --org` writes them. That is the web stack's output;
[By stack](#by-stack) says what the others get.

### 3. Add children

```bash
go tool anetos make:crud Task title:string done:bool --parent=Project
go tool anetos make:crud Subtask title:string --parent=Task --nesting=full
go tool anetos make:crud Note body:string --parent=Project --nesting=inline
```

A child lives under its parent, at any depth: each row carries its
resource's id and its parent's, and the database deletes it with its
parent. Its permissions (`tasks.view`, `.create`, `.edit`, `.delete`)
are checked on its resource and go to that resource's roles: the
manager and the editor get them all, the viewer `tasks.view`.

`--nesting` picks where its pages go:

| `--nesting` | Its list and form | Its own pages |
|---|---|---|
| `shallow` (default) | `/orgs/<slug>/projects/7/tasks` | `/orgs/<slug>/tasks/12` |
| `full` | `/orgs/<slug>/projects/7/tasks/12/subtasks` | `/orgs/<slug>/projects/7/tasks/12/subtasks/30` |
| `inline` | On the parent's page | An edit page each, `/orgs/<slug>/notes/5/edit` |

A parent's page links to its children (or lists them, for `inline`):
`make:crud` adds the call above the line
`// make:crud --parent adds the children's links and lists here.` of the
parent's page. A child's pages under `full` nesting load each id of the
URL in the one before it, so a URL mixing two chains finds nothing. In
an API project, `inline` is `shallow` ([By stack](#by-stack)).

### 4. Add the org's own data

```bash
go tool anetos make:crud Tag name:string:unique --org=shared
```

Every org role sees the tags, and a guest doesn't: seeing them takes
`tags.view`, and changing them `tags.manage`, which `make:crud` gives
to the `member` role in `app/access/access.go`. A
`:unique` field is unique within the org.

> **Warning:** the `unique` rule checks every row of the org, before the
> handler checks who may see what: a member can learn that a value is
> taken in a resource they can't see. Keep unique fields to values that
> aren't secret, or check them in the handler after authorizing.

### 5. Create the tables and run the tests

```bash
go run . migrate
go test ./...
```

Each kind's test (`projects_test.go`) calls every route of its routes
file as another org's owner (a 404, at your org's URL and at theirs with
your ids), as a member without the permission it needs (a 403, where a
viewer lacks it) and as one with it, and fails for a route you add there
without testing it; then it follows who sees and changes what: a child's
test takes its view permission off the viewer role and expects nothing
seen, and a `full` child's swaps each id of its URL for another row's.

## By stack

In every stack, the model, the migration, `app/access/<table>.go`, the
handlers, the routes and the tests are Go, `orgs.go`'s `ownedModels` and
`routes/orgs.go` gain the kind, and the text is in
`locales/en/<table>.yaml` (and `org_resources.yaml`, the people cards',
which `go tool anetos locale:add` copies for bn, es and fr); an API
project writes these only with its SPA.

### Web stack

A kind's pages are templ components in `views/<table>.templ`, its
handlers in `app/handlers/<table>.go`; a resource's page shows the
people, invitation and token cards of `views/org_resources.templ`. The
org's nav (`orgNav` in `views/org.templ`) links to a resource's or
shared kind's list. A parent's page links to its children, or lists
them, at the line `make:crud --parent adds the children's links and
lists here`.

### API project

A kind's endpoints are under `/api/v1/orgs/{org}`, in the `res` group
(a token limited to a resource works there); `openapi.json` describes
them. Each answer says what the user may do (`can`): an item `update`
and `delete`, a list `create`, a resource's people `give`,
`give_teams`, `invite` and `token`, from the same checks as the
handlers'. A resource's people are at `…/<table>/{id}/people`: `PUT` and
`DELETE …/people/{who}` give a role (`{"role"}`) and take it away, where
`{who}` is `user:<id>` or `team:<id>`, as each person's `who` in the
list says. `--nesting=inline` is `shallow`: an API has no parent's page
to list a child on.

### React, Vue and Svelte stacks

The handlers are the web stack's with Inertia's renders, and each
kind's pages are in `frontend/src/pages/<Models>` (`Index`, `Show`,
`Form`; an `inline` child, `Form` alone). Their props, in `app/handlers/<table>_pages.go`, carry the
URLs of the links and buttons the user's roles allow (`editUrl`,
`deleteUrl`, `newUrl`: empty for those they don't), so a page shows a
button only when the server would accept it. A resource's page shows
`frontend/src/components/ResourceCards` (people, invitation, token). A
parent's page gets each child's section through its props: `make:crud
--parent` adds a field to the parent's props, its loading to the
parent's `Show` handler, and its section
(`frontend/src/components/TasksSection`: `<TasksSection
section={p.tasksSection} />` in React and Svelte, `<TasksSection
:section="tasksSection" />` in Vue) to its page, each before the line
`make:crud --parent adds … here`. The org's nav is
`frontend/src/components/MainNav`, which each kind's list joins.

### React and Vue SPAs

An API project's SPA gets the kind's pages at the endpoints' paths
without `/api/v1`: `frontend/src/pages/<Models>/` (`Index`, `Show`,
`Form`), a child's link in `frontend/src/components/<Models>Section.tsx`
or `.vue`, which goes on its parent's `Show` page at the line
`make:crud --parent adds the children's links and lists here`, and the
people cards in `frontend/src/components/ResourceCards`. The pages show
only the buttons the API's `can` allows. Their routes go in the org's,
in `frontend/src/routes.tsx` (React) or `frontend/src/router.ts` (Vue),
and the org's nav (`components/MainNav`) links to a resource's or
shared kind's list.

### Svelte SPA

The pages are folders under `frontend/src/routes/(user)/orgs/[org]/`,
at the endpoints' paths (a task's list in `projects/[project]/tasks/`,
its pages in `tasks/[id]/`; a `full` child's both under its chain, a
subtask's list in `projects/[project]/tasks/[task]/subtasks/` and its
pages in `projects/[project]/tasks/[task]/subtasks/[id]/`), each loading
its data in `+page.ts`; the
form, a child's section and the people cards are in
`frontend/src/lib/components` (`TasksForm.svelte`,
`TasksSection.svelte`, `ResourceCards.svelte`). `MainNav.svelte` links
to a resource's or shared kind's list.

After changing what a kind's API answers, in an SPA project, run `go
run . types` and rebuild the SPA.

## Complete example

[`examples/orgs`](../../../examples/orgs) is a web app with projects and
their tasks in each org, written by hand: a resource and a child as
`make:crud --org` and `--parent` write them, with roles named its own
way (lead, contributor, viewer) and its tasks on the project's page.

## How it works

- The model embeds `orgs.Owned` (the `org_id` column, which package `db`
  fills and filters by). A resource has `ScopeKind` (its kind, as rbac
  names it, `project`) and `Scope` (its chain from its org,
  `org:3/project:7`); a child tags the column naming its resource
  `orgs:"resource"`, and its `Scope` is its resource's. Below the
  resource's children, the column naming its parent is marked
  `// its parent`, which `make:crud --parent` reads to find a chain.
- `orgs.go`'s `ownedModels` declares each resource kind (rbac's
  `DeclareResource`, with its view permission; an open kind's is the
  `member` role's) and lists every org-owned model in `o.Own`.
- `app/access/<table>.go` holds the kind's permissions and roles; their
  `init` adds them to `access.Permissions` and `access.Roles`, which
  `setupOrgs` gives `rbac.New`.
- `routes/orgs.go` calls each kind's routes with the org's group, so
  `/orgs/{org}` and its membership check come first. In an API project
  that group is `res`: a token limited to a resource works there, and
  sees only that resource and its children. A resource's people,
  invitations and tokens take a token with every ability that isn't
  limited (`fullTokens`), or the app's session. rbac caps a token's
  permissions by its abilities: a token reads a kind with the ability
  `<table>.view` (or every ability, `*`), and changes a record with the
  ability of that change: a resource's `<table>.edit` (with
  `<table>.view`, to find it), shared data's `<table>.manage`.
- Deleting a resource deletes its children (their foreign keys
  cascade), and its roles, invitations and limited tokens
  (`orgs.RemoveResource`), in one transaction.

### Change who may do what

Edit `app/access`:

- Let members create projects: add `CreateProjects` to the `member`
  role in `access.go`.
- Leave tags to owners and admins: take `ManageTags` off the `member`
  role.
- Keep viewers off a child: take `ViewTasks` off `ProjectViewer` in
  `projects.go`. Its children are out of sight too: loading a child's
  URL checks each parent's own view permission.

Change the generated tests with them: a test asserts what each role may
do (`<table>_test.go`, and the routes' table in it), and fails after
such a change until it says the new rule.

In the web, react, vue and svelte stacks, a resource's token card gives a token for
the org's API routes; make those routes yourself (the endpoints of an API
project's `make:crud --org` show how), or remove the card from the
resource's page.

## Testing it

The tests build on `orgs_test.go`'s world (`newOrgsWorld`): Ada owns
Acme, Fay is an admin there, Dan a member, Eve on a team with no role on
the org (a guest), and Carl owns Globex. Each kind adds a world of its own
(`newProjectsWorld`): a project Fay created, on which Dan is a viewer.
A child's world builds on its parent's, so a child's test needs its
parent's world function.

## Common problems

- **"Change by hand (the app's own edits moved what make:crud looks
  for)"**: `make:crud` edits `orgs.go`, `routes/orgs.go`,
  `views/org.templ`, the parent's page and `app/access` (in the react,
  vue and svelte stacks, `frontend/src/components/MainNav` in place of
  `views/org.templ`, and the parent's `app/handlers/<table>_pages.go`,
  its `Show` handler and its `Show` page) only where they are as the
  generators wrote them, and says what to add where you changed them.
- **"`<Parent>` has no page of its own"**: an `inline` child has no page
  for children to go on; make it `shallow` or `full`.
- **"`<Parent>`'s pages are under its chain: its children's are too,
  with `--nesting=full`"**: a child of a `full` child is `full` too.
- **"the tests of `<parents>` have no `new<Parents>World`"**: a parent
  made by hand needs a test world function returning the app,
  `orgs_test.go`'s world and one of its rows.
- **"`<Model>` is org-wide data, not a resource or a child"**: a child's
  parent is a resource or another child, whose roles its rows follow.
- **"`--nesting=full`: the tests of `<parents>` have no …"**: a `full`
  child's test makes a second row of each model of its chain, with that
  model's test helpers (`projectOtherForm`, `lastProject`,
  `taskListPath`); a model made by hand needs them too.
- **"it would read as a column naming a `<Model>`"**: a field named
  `<model>_id` for a model of `app/models` is refused; `--parent` links
  the rows.

## Next steps

- [Roles and permissions](roles-and-permissions.md): how rbac checks
  them.
- [Invite people to an org](org-invitations.md): invitations to an org
  and to one of its resources.
