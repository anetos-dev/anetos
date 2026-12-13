---
title: Generate organizations
since: v0.9.0
group: "Organizations"
weight: 349
---

# Generate organizations

Give a web or API project organizations, with members, teams,
invitations, transfer and deletion, in one command: `anetos make:orgs`.

The code it writes is yours to change; the rules (who may do what, each
org seeing only its own data, the emails) stay in package `orgs`, which
[Organizations](../concepts/organizations.md) explains. [Add
organizations](add-organizations.md) builds the same by hand.

## Before you start

- A project of the web or api stack (`anetos new`, `anetos new
  --stack=api`). The react, vue and svelte stacks, and an API project's
  single-page app, don't get pages yet: `make:orgs` refuses the first,
  and writes only the endpoints for the second.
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
updates `openapi.json`.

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

- `setupOrgs` (`orgs.go`) adds the migrations, sets up roles with
  `rbac.New` and the roles of `app/access`, then package `orgs`, and
  calls `routes.Orgs`. `main.go`'s `setup` calls it after `setupAuth`.
  In a project with `make:admin`, whose `admin.go` sets up roles
  already, `make:orgs` adds the app's roles to that `rbac.New` and calls
  `setupOrgs` after `setupAdmin`.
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
  only where they are as the generators wrote them, and lists what to add
  where you changed them. In a project whose `make:auth` predates v0.9
  (no `accounts.go`), it writes `accounts.go` and lists where to call its
  hooks: `userCreated` where users are created, `deletingUser` before an
  account is deleted, `handlers.HomeURL` in `setupAuth`, and the home
  URL's redirects in `auth_test.go`. `orgs_flows_test.go` fails until
  those calls are in.
- **An invitation's link opens the API, not the client**: set
  `ORGS_INVITE_URL` to your client's page (step 4).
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
