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
| `--org=open` | A resource every member sees | Every member | Its managers and editors |
| `--org=shared` | The org's data, with no roles of its own | Every member | Members (`<table>.manage`) |
| `--parent=<Model>` | A child of a resource or of another child | Those who see its resource | Its resource's roles |

A resource gets three roles of its own: `<kind>-manager` (changing and
deleting it, its people, inviting people to it, and everything on its
children), `-editor` (changing it and its children) and `-viewer`
(seeing it and its children). The org's owners and admins
hold every permission.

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
limited to it (after the password). The org's nav links to the list.

The `org_resources` files are the helpers every resource kind shares:
the first `make:crud --org` writes them.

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
an API project, `inline` is `shallow`; its SPA's pages are at the
endpoints' paths without `/api/v1`, and a parent's page links to each
child's list (at the line `{/* make:crud --parent adds the children's
links and lists here. */}`).

### 4. Add the org's own data

```bash
go tool anetos make:crud Tag name:string:unique --org=shared
```

Every member sees the tags. Changing them takes `tags.manage`, which
`make:crud` gives to the `member` role in `app/access/access.go`. A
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
  `DeclareResource`, with its view permission, or `DeclareOpenResource`)
  and lists every org-owned model in `o.Own`.
- `app/access/<table>.go` holds the kind's permissions and roles; their
  `init` adds them to `access.Permissions` and `access.Roles`, which
  `setupOrgs` gives `rbac.New`.
- `routes/orgs.go` calls each kind's routes with the org's group, so
  `/orgs/{org}` and its membership check come first. In an API project
  that group is `res`: a token limited to a resource works there, and
  sees only that resource and its children. A resource's people,
  invitations and tokens take a token with every ability that isn't
  limited (`fullTokens`), or the app's session. rbac caps a token's
  permissions by its abilities; reading open resources and shared data
  checks no permission, so it takes the token ability `<table>.view`
  (`access.ReadTags`), or every ability (`*`).
- Deleting a resource deletes its children (their foreign keys
  cascade), and its roles, invitations and limited tokens
  (`orgs.RemoveResource`), in one transaction.
- In the react, vue and svelte stacks, the handlers are the web stack's with
  Inertia's renders, and each kind's pages are in
  `frontend/src/pages/<Models>`.
  Their props, in `app/handlers/<table>_pages.go`, carry the URLs of the
  links and buttons the user's roles allow (`editUrl`, `deleteUrl`,
  `newUrl`: empty for those they don't), so a page shows a button only
  when the server would accept it. A resource's page shows
  `frontend/src/components/ResourceCards` (people, invitation, token).
  A parent's page gets each child's section through its props:
  `make:crud --parent` adds a field to the parent's props, its loading
  to the parent's `Show` handler, and its section
  (`frontend/src/components/TasksSection`: `<TasksSection
  section={p.tasksSection} />` in React and Svelte, `<TasksSection
  :section="tasksSection" />` in Vue) to its page, each before the line
  `make:crud --parent adds … here`. The org's nav is
  `frontend/src/components/MainNav`, which each kind's list joins.
- In an API project, each answer says what the user may do (`can`): an
  item `update` and `delete`, a list `create`, a resource's people
  `give`, `give_teams`, `invite` and `token`, from the same checks as
  the handlers'. Its SPA's pages (`frontend/src/pages/<Models>`, a
  child's link on its parent's page in
  `frontend/src/components/<Models>Section.tsx` or `.vue`, the people
  cards in `ResourceCards`) show only those buttons; their routes go in
  the org's, in `frontend/src/routes.tsx` or `router.ts`, and the org's
  nav (`components/MainNav`) links to a resource's or shared kind's
  list. In the Svelte SPA, the pages are folders under
  `frontend/src/routes/(user)/orgs/[org]/`, at the endpoints' paths (a
  task's list in `projects/[project]/tasks/`, its pages in
  `tasks/[id]/`), each loading its data in `+page.ts`; the form, a
  child's section and the people cards are in `frontend/src/lib/components`
  (`TasksForm.svelte`, `TasksSection.svelte`, `ResourceCards.svelte`).
  The kind's text is in `locales/en/<table>.yaml`, as in the other
  stacks.

### Change who may do what

Edit `app/access`:

- Let members create projects: add `CreateProjects` to the `member`
  role in `access.go`.
- Leave tags to owners and admins: take `ManageTags` off the `member`
  role.
- Keep viewers off a child: take `ViewTasks` off `ProjectViewer` in
  `projects.go`. Its children are out of sight too: loading a child's
  URL checks each parent's own view permission.

In the web, react, vue and svelte stacks, a resource's token card gives a token for
the org's API routes; make those routes yourself (the endpoints of an API
project's `make:crud --org` show how), or remove the card from the
resource's page.

## Testing it

The tests build on `orgs_test.go`'s world (`newOrgsWorld`): Ada owns
Acme, Fay is an admin there, Dan a member, Eve on a team with no role on
the org, and Carl owns Globex. Each kind adds a world of its own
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
