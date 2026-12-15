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

That is the web stack's. In the other stacks the Go is the same, the
pages differ: [By stack](#by-stack) says what each gets, where its
pages live and how to change one.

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
it fails for a route you add there without testing it. In the web,
react, vue and svelte stacks, `orgs_flows_test.go` follows the flows
(invitations, owners, transfers, deletions); an API project, and so each
SPA, has them in `orgs_test.go` and no `orgs_flows_test.go`.

### 3. Try it

```bash
go tool anetos dev
```

Register: you land in your personal org (`/orgs/u-…/overview`); in an
SPA, on your orgs (`/orgs`), where an org's first page is
`/orgs/<slug>`. From `/orgs`, create an org, then invite someone from
its members page. The emails go to the log (`MAIL_DRIVER=log`).

| Page | What it does |
|---|---|
| `/orgs` | The user's orgs, a new org, the invitations to their verified address, the transfers offered to them, the deleted orgs they may restore |
| `/orgs/enter` | Where logging in leads: the last org of the session, else the personal one, else `/orgs` |
| `/orgs/<slug>/overview` | The org's first page: links to the pages below the user may open, and leaving the org |
| `/orgs/<slug>/members` | Its members and their role on the org (owner, admin, member, or guest), the invitations |
| `/orgs/<slug>/teams` | Its teams and their members |
| `/orgs/<slug>/settings` | Its name; to its owners, its transfer and deletion. Only for those who may change one of them |
| `/invitations` | The page an invitation's email links to: it posts the token after `#` |

A guest, someone with roles on some of the org's resources only (invited
to one, or on a team given roles), sees those resources and the overview:
the members and teams take `access.ViewMembers` (`members.view`), which
the `member` role holds, as owners and admins hold every permission. An
invitation into a team, with no role on the org, makes a guest too:
they see what the team is given. On a resource's page a guest who
manages it gives roles to those who hold one there, or invites by
email. Removing a member, a team or an invitation asks first.

In an API project, the same is under `/api/v1`. `{user}` is a user's ID
(a member's `user_id`), and `proof` stands for `password` and, with
two-factor login on, `code`: a wrong one answers 422 on its field.

| Endpoint | Body | What it does |
|---|---|---|
| `GET /orgs`, `POST /orgs` | `{slug, name}` | The user's orgs; a new org (201), the user its owner |
| `GET /orgs/<slug>`, `PUT /orgs/<slug>` | `{name}` | The org, with the roles a member can be given (`roles`) and what the user may do (`can`); its new name |
| `GET …/members` | | Its members and their role, to those who see them (no guest) |
| `PUT …/members/{user}`, `DELETE …/members/{user}` | `{role, proof}`, `{proof}` | A member's role (`org-owner`, `org-admin` or `member`); taking them out. The proof only for making, unmaking or removing an owner |
| `POST …/leave` | | Leaving the org |
| `GET …/invitations`, `POST …/invitations` | `{email, role}` or `{email, team_id}`, and `proof` for an owner | The pending invitations; a new one (201), onto the org or into a team, not both |
| `POST …/invitations/{id}/resend`, `DELETE …/invitations/{id}` | | Sending it again with a new link; revoking it |
| `GET …/teams`, `POST …/teams`; `GET`, `PUT`, `DELETE …/teams/{id}` | `{name}` | The teams; a new one (201); a team, its new name, deleting it |
| `POST …/teams/{id}/members`, `DELETE …/teams/{id}/members/{user}` | `{user}` | Adding a member to the team; taking them off |
| `GET …/change` | | The pending transfer or deletion |
| `POST …/transfer`, `POST …/transfer/confirm` | `{email, slug, proof}`, `{proof}` | Starting a transfer (the org's slug, typed to confirm); confirming it once the recipient accepted |
| `POST …/change/approve` | `{proof}` | Another owner's approval |
| `POST …/change/cancel` | | Cancelling it |
| `POST …/delete` | `{slug, proof}` | Deleting the org, at once or once another owner approves |
| `GET /transfers`; `POST /transfers/{id}/accept`, `/cancel` | `{proof}` to accept | The transfers offered to the user; accepting or declining one |
| `GET /deleted-orgs`, `POST /deleted-orgs/{id}/restore` | | The deleted orgs the user may restore; restoring one |
| `POST /invitations/lookup` | `{token}` | Package `orgs`': the invitation as the invitee sees it, without logging in |
| `POST /invitations/accept`, `/decline` | `{token}` or `{id}` | Accepting (logged in with the invited address) or declining. `{id}` is an invitation's from `GET /invitations` |
| `GET /invitations` | | The invitations to the user's verified address |

`…` is `/orgs/<slug>`. Managing or joining orgs takes a token with every
ability (a login's), not one limited to a resource. `openapi.json`
describes every body and answer.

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

## By stack

Whatever the stack, `orgs.go`, `app/access/access.go`, the handlers in
`app/handlers`, `routes/orgs.go` and the tests are Go, and the text is
in `locales/en/orgs.yaml`: change a message there (and in your other
languages' `orgs.yaml`, which `go tool anetos locale:add` copies for
bn, es and fr). A page's look is the stack's own file.

### Web stack

The pages are templ components: `views/orgs.templ` (the user's orgs,
the invitation's link and the invitation) and `views/org.templ`
(`mainNav`, the org's own nav `orgNav`, the overview, members, teams, a
team and the settings), with their data types in `views/orgs.go` and
`public/static/invitation.js` (it posts the token after `#`). The
layout's nav becomes `@mainNav()`. Change a page in its `.templ` file,
then `go tool templ generate` (or let `anetos dev` do it).

### API project

No pages: JSON under `/api/v1` (step 3's table), `handlers.OrgsAPI` in
`app/handlers/orgs.go`, its routes in `routes/orgs.go`, and
`openapi.json` updated. The org's endpoint (`GET /api/v1/orgs/{org}`)
answers the roles its members page gives (`roles`) and what the user
may do there (`can`: `manage_members`, `invite`, `manage_teams`,
`rename`, `transfer`, `delete`); a pending transfer or deletion says
which step the user may take (`can.approve`, `can.confirm`). A client
shows the buttons its user may use; the API still checks each request.
Point the invitations at your client (step 4).

### React, Vue and Svelte stacks

The handlers are the web stack's, with Inertia's renders: each page is
declared in `app/handlers/org_pages.go` with its props, which carry
what the page shows in its language (a role's name, what an invitation
gives, a pending step) and whether the user may act (`canManage`,
`canInvite`). The pages are the framework's components:
`frontend/src/pages/Orgs/` (`Index`, `InvitationLink`, `Invitation`)
and `frontend/src/pages/Org/` (`Overview`, `Members`, `Teams`, `Team`,
`Settings`), with `frontend/src/components/MainNav` (the header's nav)
`ProofFields` (a step's password and code; in Vue and Svelte, a
table row's are `InlineProof`) and `AskFirst` (around a button or form
that deletes something: it asks first). The shared `org` prop says
whether the user sees the members and teams (`viewMembers`) and the
settings (`settings`). `make:orgs` also updates
`app/handlers/pages.go` (every page gets the current `org` and the
`error` message a handler flashed) and the layout,
`frontend/src/Layout.tsx`, `.vue` or `.svelte` (`<MainNav />`, the
error message under the notice). Links use `route()`: in an org, the
layout gives it the org's slug (`setRouteParams({ org })`; in Svelte,
`frontend/src/routes.ts` calls it), so `route('members.index')` is
`/orgs/acme/members`. Links into an org from outside it (the user's
orgs) come from the server as URLs (`orgs.URL`), on the org's own host
with `ORGS_STRATEGY=subdomain`. Change a page's props in
`org_pages.go`, then `go run . types`; change its look in its
component.

### React SPA

An API project with `--frontend=react` gets the API above and the SPA's
pages in `frontend/src`: `pages/Orgs/` (`Index`, and `InvitationLink`,
the `/invitations` page an invitation's email links to), `pages/Org/`
(`Overview`, `Members`, `Teams`, `Team`, `Settings`), `orgs.tsx` (the
org of the URL, which an org's pages share through `OrgLayout`, and the
text they make of the API's role names and times),
`components/MainNav.tsx` and `ProofFields.tsx`. It updates `frontend/src/routes.tsx` (the
pages' routes, an org's under `orgs/:org`), `frontend/src/Layout.tsx`
(`<MainNav />` in place of the link to the home page) and
`frontend/src/auth.tsx` (a user who logs in lands on their orgs).

### Vue SPA

With `--frontend=vue`: the same pages as `.vue` files, `orgs.ts` (the
shared parts), `components/OrgLayout.vue` (the route of an org's pages),
`MainNav.vue`; the vue stack's `ProofFields.vue` and
`InlineProof.vue`. It updates `frontend/src/router.ts` (the org's pages
as the children of `orgs/:org`, with `meta: { user: true }`),
`frontend/src/Layout.vue` and `frontend/src/auth.ts` (`guardRoutes` and
`loggedIn` send a user who logs in to `/orgs`).

### Svelte SPA

With `--frontend=svelte`, the pages are SvelteKit's folders:
`frontend/src/routes/(user)/orgs/` (the user's orgs and, under
`[org]/`, an org's pages: its `+layout.ts` loads the org, each page's
`+page.ts` its data, again after a change with `refreshAll`) and
`frontend/src/routes/invitations/`; in `frontend/src/lib`,
`orgs.svelte.ts` (the shared parts), `components/MainNav.svelte` (it
reads the org from `page.data`), `ProofFields.svelte` and
`InlineProof.svelte`. It updates `frontend/src/routes/+layout.svelte`
and `frontend/src/lib/auth.svelte.ts` (`guestOnly` and `loggedIn` send
a user who logs in to `/orgs`; `returnAfterLogin` brings a visitor back
to the invitation after logging in).

In the three SPAs, the pages' text is in `locales/en/orgs.yaml` (the
API's with it), and the pages take an org from the path only,
`/orgs/<slug>/…`: keep `ORGS_STRATEGY=path`, the default (`subdomain`
would need the SPA served on each org's host). After changing what the
API answers, run `go run . types` and rebuild the SPA.

## Complete example

[`examples/orgs`](../../../examples/orgs) is a web app with the same
pages, written by hand, with projects and their tasks in each org.

## How it works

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
  created and, outside an API project, `deletingUser` before an account
  is deleted, `handlers.HomeURL` in `setupAuth`, and the home URL's
  redirects in `auth_test.go`. `orgs_flows_test.go` (an API project's
  `orgs_test.go`) fails until those calls are in.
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
