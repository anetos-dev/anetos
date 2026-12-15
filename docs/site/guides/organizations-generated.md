---
title: Generate organizations
since: v0.9.0
group: "Organizations"
weight: 349
---

# Generate organizations

Give a project of any stack organizations, with members, teams,
invitations, transfer and deletion, in one command: `anetos make:orgs`.

The code it writes is yours to change; the rules (who may do what, each
org seeing only its own data, the emails) stay in package `orgs`, which
[Organizations](../concepts/organizations.md) explains. [Add
organizations](add-organizations.md) builds the same by hand.

## Before you start

- A project of any stack (`anetos new`, `anetos new --stack=api`,
  `--stack=react`, `--stack=vue`, `--stack=svelte`; since v0.9). An API
  project's single-page app in React, Vue or Svelte (`--frontend=react`,
  `vue` or `svelte`) gets the pages too.
- Accounts: run `go tool anetos make:auth` first. Users need a verified
  email address to create orgs and invite.

## Steps

### 1. Run make:orgs

```bash
go tool anetos make:orgs
```

```text
created orgs.go
created orgs_test.go
created orgs_flows_test.go
created app/access/access.go
created app/handlers/orgs_common.go
created app/handlers/orgs.go
created app/handlers/members.go
created app/handlers/teams.go
created app/handlers/org_settings.go
created views/orgs.go
created views/orgs.templ
created views/org.templ
created routes/orgs.go
created locales/en/orgs.yaml
created public/static/invitation.js
updated app/handlers/accounts.go: the account hooks know orgs
updated main.go: setup calls setupOrgs
updated main.go: schedules prunes expired invitations
updated views/layout.templ: the nav is the org's (@mainNav)
updated views/layout.templ: it shows error messages
updated .env: ORGS_* settings
updated .env.example: ORGS_* settings
updated deploy/production.env.example: ORGS_* settings
```

In an API project it writes `orgs.go`, `orgs_test.go`, `app/access`,
`app/handlers/orgs.go`, `routes/orgs.go` and `locales/en/orgs.yaml`, and
updates `openapi.json`. The org's endpoint (`GET /api/v1/orgs/{org}`)
answers the roles its members page gives (`roles`) and what the user
may do there (`can`), and
a pending transfer or deletion says which step the user may take: a
client shows the buttons its user may use, and the API still checks
each request.

With the API project's React SPA it also writes the SPA's pages, as
the stacks' below, in `frontend/src`: `pages/Orgs` (the user's orgs, and
`/invitations`, the page an invitation's email links to), `pages/Org`
(the overview, members, teams, a team and the settings), `orgs.tsx`
(the org of the URL, which an org's pages share, and the text they make
of the API's role names and times), `components/MainNav.tsx` and
`ProofFields.tsx`. It updates `frontend/src/routes.tsx` (the pages'
routes, an org's under `orgs/:org`), `frontend/src/Layout.tsx`
(`<MainNav />` in place of the link to the home page) and
`frontend/src/auth.tsx` (a user who logs in lands on their orgs). With
the Vue SPA, the same pages as `.vue` files, `orgs.ts` (the shared
parts) and `components/OrgLayout.vue` (the route of an org's pages),
`components/MainNav.vue`, `ProofFields.vue` and `InlineProof.vue`; it
updates `frontend/src/router.ts` (the org's pages as the children of
`orgs/:org`, with `meta: { user: true }`), `frontend/src/Layout.vue`
and `frontend/src/auth.ts` (`guardRoutes` and `loggedIn` send a user who
logs in to `/orgs`). With the Svelte SPA, the pages are SvelteKit's
folders: `routes/(user)/orgs` (the user's orgs and, under `[org]`, an
org's pages, whose `+layout.ts` loads the org: each page's data has it,
and the header reads it from `page.data`), `routes/invitations`, and in
`lib`, `orgs.svelte.ts` (the shared parts), `components/MainNav.svelte`,
`ProofFields.svelte` and `InlineProof.svelte`; a page loads its data in
its `+page.ts`, and again after a change (`refreshAll`). It updates
`frontend/src/routes/+layout.svelte` and `frontend/src/lib/auth.svelte.ts`
(`guestOnly` and `loggedIn` send a user who logs in to `/orgs`;
`returnAfterLogin` brings a visitor back to the invitation after logging
in). Its
`locales/en/orgs.yaml` is the pages' text, the API's with it. The
pages take an org from the path only, `/orgs/<slug>/…`: keep
`ORGS_STRATEGY=path`, the default, with them (`subdomain` would need
the SPA served on each org's host).

In a project of the react, vue or svelte stack it writes the same Go, with the
pages' props in `app/handlers/org_pages.go` in place of `views/`, and
the framework's pages: `frontend/src/pages/Orgs` (the user's orgs, the
invitation's link and the invitation) and `frontend/src/pages/Org` (the
overview, members, teams, a team and the settings), with
`frontend/src/components/MainNav` (the header's nav) and `ProofFields`
(a step's password and code; in Vue and Svelte, a table row's are
`InlineProof`). It updates `app/handlers/pages.go` (every page gets the
current `org` and the `error` message a handler flashed) and the
frontend's layout, `frontend/src/Layout.tsx`, `.vue` or `.svelte`
(`<MainNav />` in the header, the error message under the notice, and
the org's slug given to `route()`, which in Svelte goes in
`frontend/src/routes.ts`), then the frontend's types (`go run .
types`).

Every user gets a personal org when they register; users from before
get theirs with `go run . orgs:personal`. `go tool anetos make:orgs
--no-personal` leaves them out (`ORGS_PERSONAL=false`).

### 2. Create the tables and run the tests

```bash
go run . migrate
go test ./...
```

`migrate` creates the tables of roles (package `auth/rbac`) and of orgs.
`orgs_test.go` calls every route of `routes/orgs.go` as another org's
owner, as a member without the permission it needs, and as one with it;
it fails for a route you add there without testing it.

### 3. Try it

```bash
go tool anetos dev
```

Register: you land in your personal org (`/orgs/u-…/overview`). From
`/orgs`, create an org, then invite someone from its members page. The
emails go to the log (`MAIL_DRIVER=log`).

| Page | What it does |
|---|---|
| `/orgs` | The user's orgs, a new org, the invitations to their verified address, the transfers offered to them, the deleted orgs they may restore |
| `/orgs/enter` | Where logging in leads: the last org of the session, else the personal one, else `/orgs` |
| `/orgs/<slug>/overview` | The org's first page |
| `/orgs/<slug>/members` | Its members and their role on the org (owner, admin, member), the invitations, leaving |
| `/orgs/<slug>/teams` | Its teams and their members |
| `/orgs/<slug>/settings` | Its name; to its owners, its transfer and deletion |
| `/invitations` | The page an invitation's email links to: it posts the token after `#` |

In an API project, the same is under `/api/v1`: `GET`, `POST /orgs`;
`/orgs/<slug>` (`GET`, `PUT` its name), `/members`, `/invitations`,
`/teams`, `/change` (the pending transfer or deletion), `/transfer`,
`/delete` and the steps' endpoints; `/transfers` and `/deleted-orgs`
outside any org; and package `orgs`' endpoints for the invitee
(`POST /invitations/lookup`, `accept`, `decline`, `GET /invitations`).
Managing or joining orgs takes a token with every ability (a login's),
not one limited to a resource.
`openapi.json` describes them all.

### 4. Point invitations at your client (API)

In an API project, the invitation's email links to `ORGS_INVITE_URL`,
which `make:orgs` sets to your client app's page: `AUTH_CLIENT_URL`
followed by `/invitations#{token}`. That page reads the token after `#`
and posts it to `/api/v1/invitations/lookup`, then `accept` (logged in
with the invited address) or `decline`.

### 5. Add the org's data

`make:orgs` gives orgs, people and roles; the data that lives in an org
is yours. `make:crud --org` writes it, with roles of its own on each
row, children at any depth, and the org's shared data ([Generate an
org's data](org-data-generated.md)):

```bash
go tool anetos make:crud Project name:string --org
go tool anetos make:crud Task title:string done:bool --parent=Project
```

By hand, embed `orgs.Owned` in a model and list it in `ownedModels` in
`orgs.go`, as [Add organizations](add-organizations.md#3-make-the-models-org-owned)
shows.

## Complete example

[`examples/orgs`](../../../examples/orgs) is a web app with the same
pages, written by hand, with projects and their tasks in each org.

## How it works

- In the react, vue and svelte stacks, the handlers are the web stack's,
  with Inertia's renders: each page is declared in `org_pages.go` with
  its props, which
  carry what the page shows in the page's language (a role's name, what
  an invitation gives, a pending step) and whether the user may act
  (`canManage`, `canInvite`). The pages' links use `route()`: in an org,
  the layout (Svelte's `routes.ts`) gives it the org's slug
  (`setRouteParams({ org })`), so
  `route('members.index')` is `/orgs/acme/members`, as `web.URL` is in
  Go. Links into an org from outside it (the user's orgs) come from the
  server as URLs (`orgs.URL`), on the org's own host with
  `ORGS_STRATEGY=subdomain`.

- `setupOrgs` (`orgs.go`) adds the migrations, sets up roles with
  `rbac.New` and the roles of `app/access`, then package `orgs`, and
  calls `routes.Orgs`. `main.go`'s `setup` calls it after `setupAuth`.
  In a project with `make:admin`, whose `admin.go` sets up roles
  already, `make:orgs` moves its `admin` role into `setupOrgs`, calls
  `setupOrgs` before `setupAdmin` (the admin finds the org-owned models
  when they're added), and adds the orgs pages (`admin.Orgs`) to
  `setupAdmin`; `make:admin` after `make:orgs` adds them too. See the
  admin guide's [Manage organizations](admin.md#6-manage-organizations).
- `app/access/access.go` holds the app's permissions and its org role
  `member`; package `orgs` adds the owners' and admins' roles, which hold
  every permission in their org.
- `make:auth` (since v0.9) writes `app/handlers/accounts.go`, the
  account hooks, doing nothing; `make:orgs` fills them in: `userCreated`
  creates the personal org (`orgs.CreatePersonal`), `deletingUser` takes
  the user out of their orgs (`orgs.RemoveUser`; an org's last owner
  can't delete their account), and `HomeURL` becomes `/orgs/enter`.
- Each step of a transfer or a deletion, and making or removing an
  owner, takes the password (and the two-factor code) in its own
  request: the handlers call `a.Reauthenticate` before package `orgs`
  acts.
- The emails (invitations, and the notices of transfers and deletions)
  are package `orgs`' own, translated; `o.SetInvitationMail` and
  `o.SetNoticeMail` replace them.

## Testing it

`orgs_test.go` builds two orgs and their people (`newOrgsWorld`), and
`orgs_flows_test.go` follows invitations, owners, transfers and
deletions end to end. Run them on your app's database too: they create
every table they need in it.

```bash
DB_DRIVER=postgres DB_URL="postgres://localhost/myapp_test?sslmode=disable" go test ./...
```

## Common problems

- **"main.go doesn't call setupAuth: run go tool anetos make:auth
  first"**: organizations need accounts.
- **"Change by hand, where your edits … moved things"**: `make:orgs`
  edits `main.go`, `app/handlers/accounts.go` and `views/layout.templ`
  (in the react, vue and svelte stacks, `app/handlers/pages.go`, the
  frontend's layout and, in Svelte, `frontend/src/routes.ts`) only where they are as the generators wrote them,
  and lists what to add where you changed them. In a project whose
  `make:auth` predates v0.9 (no `accounts.go`), it writes `accounts.go`
  and lists where to call its hooks: `userCreated` where users are
  created, `deletingUser` before an account is deleted, `handlers.HomeURL` in `setupAuth`, and the home
  URL's redirects in `auth_test.go`. `orgs_flows_test.go` fails until
  those calls are in.
- **An invitation's link opens the API, not the client**: set
  `ORGS_INVITE_URL` to your client's page (step 4).
- **In the react, vue and svelte stacks, the invitation's page or a new API token's page
  doesn't open, over plain HTTP from another machine (a phone on the
  LAN)**: these pages encrypt their history entry, which holds the token,
  and the browser allows that only over HTTPS or on `localhost`. Serve
  the app over HTTPS, or open it on `localhost`.
- **In the react, vue and svelte stacks, the org pages' links go to the wrong place after
  deploying with another `ORGS_STRATEGY`**: `go run . types` writes the
  routes' paths into `frontend/src/types/routes.ts` as the strategy of
  `.env` makes them (`/orgs/{org}/members` with `path`, `/members` with
  `subdomain`), and the build carries them. Set `ORGS_STRATEGY` in
  `.env` to the one you deploy with, then run `go run . types` and
  build.
- **With `ORGS_STRATEGY=subdomain`, the app doesn't start (a duplicate
  route)**: the org's routes then share the app's paths; rename one of
  each pair in `routes/orgs.go` (the org's `/settings` and `make:auth`'s,
  say).

## Next steps

- [Generate an org's data](org-data-generated.md): projects, their
  tasks, the org's tags.
- [Invite people to an org](org-invitations.md) and [Transfer and delete
  orgs](org-transfer-and-deletion.md): how those flows work.
- [Roles and permissions](roles-and-permissions.md): roles of your own
  in `app/access`.
