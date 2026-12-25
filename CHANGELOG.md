# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/) (see the roadmap's versioning rules).

## [Unreleased]

### Changed
- An Anetos built from this source reports `v0.9.2-dev` (after v0.9.1).
- Dependencies updated in the Google drivers and the examples (DEP4,
  Dependabot, #38): `cloud.google.com/go/auth` v0.24.8, the Gemini SDK
  v1.85.0.

### Security
- `examples/inertia` locks `es-toolkit` 1.54.0 (DEP4, Dependabot, #39):
  before 1.53.1, `template` from `es-toolkit/compat` compiles
  attacker-controlled options into code (GHSA-mc5p-3gj7-h877, high).
  `es-toolkit` comes with `@inertiajs/core`; neither Anetos nor the code
  it generates calls `template`, and a fresh install already gets a
  fixed version. An older react, vue or svelte stack project can update
  it with `npm update es-toolkit` in `frontend/`.

## [0.9.1] - 2026-12-22

The first patch on the way to v1.0 (a v0.9.x release only adds and
deprecates, design D571): Vite 8.4.4 for GHSA-p4f5-76q4-ffq7, a critical flaw in
Vite's development server (see Security for whether a project is
exposed, and how to update an older frontend), and dependency updates.

### Changed
- Until v1.0, a v0.9.x release only adds and deprecates: none removes or
  breaks an API, and v1.0.0 removes every deprecated name at once, with
  its upgrade guide (R9c, design D571). An Anetos built from this source
  reports `v0.9.1-dev` (after v0.9.0).
- New frontends ask for Vite 8.4.4 or later (`^8.4.4`, was `^8.3.5`), and
  `examples/inertia` and `examples/spa` lock 8.4.4 (DEP3, Dependabot,
  #36).
- Dependencies updated in the cli, the Google drivers, `drivers/s3` and
  the examples (DEP3, Dependabot, #37): among them `golang.org/x/term`
  v0.49.0, `golang.org/x/net` v0.65.0,
  `google.golang.org/api` v0.319.0, `google.golang.org/grpc` v1.86.0,
  the Pub/Sub client v2.10.0, the Cloud Storage client v1.72.0,
  `cloud.google.com/go/auth` v0.24.7, the Gemini SDK v1.84.0.

### Security
- Vite before 8.3.7 lets anyone who can reach its development server run
  code on the machine (GHSA-p4f5-76q4-ffq7, critical). It doesn't affect
  production builds (`vite build`), and `anetos dev` keeps Vite on
  127.0.0.1 and serves on 127.0.0.1 by default; a project is exposed
  when `anetos dev` listens on another address (`--addr=:8080`,
  `--addr=0.0.0.0:8080`, or an `HTTP_ADDR` whose host isn't a loopback
  one), as it then forwards `/build/` to Vite, or when an SPA's
  `vite.config` sets `server.host`. A frontend whose `package-lock.json`
  predates 2026-11-09 (Vite 8.3.7), or was copied from
  `examples/inertia` or `examples/spa`, may lock an affected Vite: check
  with `npm ls vite`, and run `npm install --save-dev vite@^8.4.4` in
  `frontend/` (DEP3).

## [0.9.0] - 2026-12-16

Organizations, generated. `make:orgs` writes an app's organizations in
every stack and single-page app: the user's orgs, an org's overview,
members and roles, teams, invitations, and its settings with the
transfer and the deletion, or the same as JSON endpoints in an API
project, with the app's roles and tests. `make:crud --org` makes a
resource the org's, with roles on each record and its people,
invitations and API tokens on its page; `--org=open` makes one every
member sees, `--org=shared` the org's own data, and `--parent` a
resource's children. Guests see only what they're given. The admin
gains the orgs pages (`admin.Orgs`) and org-owned records. A project
made with v0.8 builds and runs on v0.9, with one breaking change in the
admin (below); see [Upgrading to v0.9](docs/site/upgrade/v0.9.md).

### Added
- `anetos make:orgs` (GEN1a): organizations generated in a web or API
  project, after `make:auth`. In the web stack, the pages of the user's
  orgs (create, invitations, transfer offers, deleted orgs to restore)
  and of an org's (overview, members and their roles, teams, invitations
  by email, name, transfer and deletion, each step taking the password
  in its own request), the invitation link's page, an org-aware nav
  (`@mainNav`); in the api stack, the same as JSON endpoints under
  `/api/v1` with package orgs' invitee endpoints and `openapi.json`;
  in both, `setupOrgs` (`orgs.go`), the app's roles (`app/access`), the
  English text, the prune job and tests calling every route of
  `routes/orgs.go` (failing for one they don't call) and the flows end
  to end. Personal orgs at registration (`--no-personal`: none), and
  `ORGS_INVITE_URL` pointing at the client in an API project; managing
  or joining orgs through the API takes a token with every ability, not
  limited to a resource. A guest, a member with roles on some of the
  org's resources only, sees those and the overview, not the members or
  teams (`access.ViewMembers`, held by the member role), and the settings
  page is for those who may change it (E9b). Removing a member, a team
  or an invitation asks first (E9b). With `make:admin`, in either order,
  the project builds, passes its tests and has the admin's `admin` role
  in `setupOrgs` (AD3b, E9b). Guide "Generate organizations".
- `make:auth` writes `app/handlers/accounts.go`, the account hooks
  (GEN1a): `HomeURL` (where logging in leads), `userCreated` (in the
  transaction that creates a user: registration, a first social login)
  and `deletingUser` (first in the one that deletes an account; its
  `accountKept` error goes back to the settings page), doing nothing
  until the app or `make:orgs` fills them in; in an API project,
  `userCreated` only. In a project whose
  `make:auth` is from before v0.9, `make:orgs` writes the file and prints
  where to call the hooks (and the home URL's redirects in
  `auth_test.go`); until those edits, `orgs_flows_test.go` (an API
  project's `orgs_test.go`) fails.
- `anetos make:crud --org` and `--parent` (GEN1b): an org's data
  generated in a web or API project with `make:orgs`. `--org` makes a
  resource with three roles of its own (`<kind>-manager`, `-editor`,
  `-viewer`, in `app/access/<table>.go`), created by the org's owners
  and admins (the creator becomes its manager), whose page or endpoints
  give and take its roles to members and teams, invite by email to the
  one row and create API tokens limited to it (with the password, E9b);
  `--org=open` a resource every org role sees (the member role holds its
  view permission; a guest sees those they have a role on); `--org=shared`
  the org's data, seen with `<table>.view` and changed with
  `<table>.manage`, which the member role holds (E9b). Deleting asks
  first (E9b). `--parent=<Model>` makes
  a child at any depth, with its own permissions given to its resource's
  roles and its rows deleted with their parent's; `--nesting=shallow`
  (the default), `full` or `inline` places its pages. Each kind's test
  calls every route of its routes file across orgs and permissions
  (failing for one it doesn't call), then who sees and changes what. In
  an API project, the resources' routes take tokens limited to them.
  Guide "Generate an org's data".
- `make:orgs` and `make:crud --org`/`--parent` in the react stack
  (GEN2a): the web stack's Go with Inertia's renders (the pages' props
  in `app/handlers/org_pages.go` and `<table>_pages.go`, carrying the
  URLs the user's roles allow), and React pages: the user's orgs, the
  invitation, an org's overview, members, teams and settings, a kind's
  list, page and form, a resource's people, invitation and token cards,
  a child's section on its parent's page; `MainNav` and the shared `org`
  and `error` props. The vue and svelte stacks get the same pages as
  their components (GEN2b, GEN2c); in Svelte, `routes.ts`'s `route()`
  gets the org's slug.
- `make:orgs` and `make:crud --org`/`--parent` in an API project's
  React, Vue and Svelte SPAs (GEN3a, GEN3b, GEN3c): the same pages on
  the client, the org from the URL (`/orgs/<slug>/…`: an `OrgLayout`
  route; in SvelteKit, the `[org]` folder's layout load), its name
  and what the user may do loaded from the org's endpoint, the
  nav in the layout (`MainNav`), and a user who logs in landing on their
  orgs. The org API's answers say what the user may do (`can`: on the
  org, a pending change, a kind's list and items, a resource's people)
  and give names (a change's starter and recipient), so a client shows
  only the buttons its user may use; the pages make their text of the
  API's keys and times with the catalogs and `Intl`.
- `routes.ts` (`web/typescript`) makes optional the parameters the
  server fills from the request (an org's `{org}`), and
  `setRouteParams` gives `route()` their values (GEN2a);
  `web.RouteInfo.Filled` lists them.
- `admin.Orgs(p)` (AD3a): the app's organizations in the admin, for
  staff holding `admin.orgs.view` and `orgs.EnterAny`. Every org,
  searched by name and slug and filtered by kind and status; an org's
  page with its members and their roles, its teams, its pending
  invitations, its pending transfer or deletion, or a deleted org's
  grace. With `admin.orgs.update`, staff rename the org, change a
  member's role or remove them, add members to a team or take them off,
  resend or revoke an invitation, cancel the pending change and restore
  a deleted org; making someone an owner, or unmaking or removing one,
  takes the staff member's password (and two-factor code) in that
  request. They never start a transfer or a deletion. Each action takes the org's permission too
  (`orgs.manage`, `orgs.members`, `orgs.teams`, `orgs.invite`,
  `orgs.delete`, `orgs.transfer`), given globally. With `admin.Users`, a
  user's page lists their orgs and their roles in each.
- Org-owned records in the admin (AD3b): their list's Org column shows
  the org's name, linked to its admin page, and an Org filter (`?org=`)
  narrows it to one org; creating one asks for the org first and runs
  the form in it, editing one runs in its org, so a select's choices are
  that org's; an org's admin page lists its records of each resource,
  with links. `make:admin` with organizations, and `make:orgs` with the
  admin, add `admin.Orgs(p)` to `setupAdmin`.
- The `anetos-orgs` coding-agent skill (E9a): `make:orgs`, an org's
  kinds and the isolation rules, in new projects and with
  `agent:install` and `agent:update`; `AGENTS.md` lists `make:orgs` and
  `make:crud --org`. `locale:add` copies `orgs.yaml` and
  `org_resources.yaml` (translated in bn, es and fr in
  `anetos.dev/locales`) where the app has the English file. The org
  guides have a section per stack, each stack's guide a step adding
  organizations, and `upgrade/v0.9.md` says what v0.9 changes for an
  app.
- `orgs.Enter(ctx, org)` (AD3a): `ctx` in the org for the request's
  user, with their grants, as `Orgs.Group` lets them in (a member, or
  staff holding `EnterAny`, recorded); `orgs.ErrNoOwner` (409) for
  restoring an org deleted with its last member; `orgs.JoinedAt`, when
  a user got their seat in each org.

### Changed
- `orgs.Restore` and `orgs.CancelChange` accept staff holding
  `orgs.EnterAny` and `orgs.Delete` (or, to cancel a transfer,
  `orgs.Transfer`) given globally (AD3a), as themselves, recorded as a
  staff entry; the owners are emailed as when one of them acts.
- Staff entering orgs are recorded once per session, org and user,
  however they go between orgs (AD3a). Before, a staff member was
  recorded again on each return to an org, and not at all after another
  user logged in to the same session.
- `plugins/postmark` works with Anetos v0.9 too (`Requires`:
  `>= v0.2.0, < v0.10.0`) (after v0.8.0).
- **BREAKING:** editing an org-owned record in the admin runs in its
  org (AD3b), so the form's choices are that org's: a resource whose
  `Query` has SQL written by hand naming an org-owned table now fails to
  edit with `orgs.ErrRawSQL`, where v0.8 edited it across orgs. Keep
  such a resource read-only, or write its query with the query builder
  (`upgrade/v0.9.md`).
- `make:auth`'s email verification link leads to `HomeURL`
  (`AUTH_HOME_URL`), as logging in does, not to `/dashboard`: after
  `make:orgs`, the user's org (E9b).
- Dependencies updated in the core, `admin`, the cli, the drivers,
  postmark and the examples (R9, Dependabot, #34): among them
  `golang.org/x/crypto` v0.61.0, `golang.org/x/text` v0.45.0, the MCP
  Go SDK v1.9.1, `golang.org/x/vuln` v1.11.0, `golang.org/x/tools`
  v0.54.0, `google.golang.org/api` v0.318.0, `google.golang.org/grpc`
  v1.85.1 and the Gemini SDK v1.82.0.

### Fixed
- The single-page apps of `anetos new --frontend=react|vue|svelte` (since
  v0.7) showed no error that wasn't a field's, such as a 403, a 404 or
  too many attempts: their `Form` took the submit button, which has no
  name, for the field of such a message (E9b). `upgrade/v0.9.md` gives
  the line to change in an existing project.
- The vue stack's and the Vue SPA's `Select` with Bulma (since v0.7) put
  the attributes it was given (`name`, `id`, `aria-label`) on its
  wrapper, not on the `<select>`: a select outside a `Field` posted
  nothing (GEN2b). `upgrade/v0.9.md` gives the change for an existing
  project.
- The queue and cache conformance suites (`queue/queuetest`,
  `cache/cachetest`) tolerate a stalled machine: a check that a delay,
  lease or ttl still lasts counts only when it ran before the window
  could have ended, and otherwise runs again with a longer window, up to
  four tries (CT1). They now check halfway through each window too, so
  a store that ends one early fails.

## [0.8.0] - 2026-12-13

Organizations, the foundations. Package `orgs` gives an app
organizations: members with roles on the org and on its resources,
teams, personal orgs, invitations by email, a guarded transfer and
deletion with a grace period, and API tokens limited to one resource.
Each org's data is its own: once a model is listed, package db filters
every statement on it to the current org and to the rows the user may
see, and fails without a current org; SQL written by hand on those
tables is refused, and `security:check` and `doctor` report what the
filters can't cover. rbac gains chains, tenants and groups. Used from
Go in v0.8 (`examples/orgs`, three guides); v0.9 generates it. See
[Upgrading to v0.8](docs/site/upgrade/v0.8.md).

### Added
- Roles and permissions for organizations (RB1): a scope can be a chain,
  a resource's scope with those it lives in (`rbac.ChainOf(org,
  project)`, `org:3/project:7`; `s.Parts()`, `s.Last()`), and a check in
  a chain passes by a grant in any of its scopes; tenant and resource
  kinds (`reg.DeclareTenant`, `reg.DeclareResource`,
  `reg.DeclareOpenResource`), whose grants and checks take the chain
  from the tenant, with global grants counting in a tenant only for
  users holding its entry permission; groups given roles as users are
  (`rbac.CreateGroup`, `AddToGroup`, `AssignGroup`, `GrantGroup`,
  `SyncGroup`, `AuthorizeGroup`, `GroupsOf`…), whose members have them;
  where a role may be given (`rbac.Role.In`, `r.AllowedIn`,
  `rbac.ErrRoleNotAllowed`); which resources a user sees
  (`g.Visible(tenant, kind)`); `rbac.RemoveTenant`, `rbac.RemoveUserIn`;
  a second migration for the tenants, the roles' places and the groups'
  tables.

- Package `orgs`, the core of organizations (OR1a): orgs with permanent
  slugs (`orgs.Create`, `Find`, `Rename`, `Of`), members' seats kept
  with their grants (`orgs.Assign`, `Unassign`, `Sync`, `RemoveMember`,
  `RemoveUser`, `Members`), owners and admins holding every permission
  in their org (`orgs.OwnerRole`, `orgs.AdminRole`) and an org that
  always has an owner (`orgs.ErrLastOwner`); the org-owned models
  (`orgs.Owned`, `o.Own`), which package db filters to the current
  org's rows, and of resources and their children to those the user
  may see, failing without a current org (`orgs.ErrNoOrg`); the org's
  routes (`o.Group`: `/orgs/{org}/…` or `{org}.example.com`, 404 for
  non-members), `orgs.Current`, `orgs.URL`, `orgs.Last`; `orgs.As`,
  `orgs.Each`, `orgs.Unfiltered` (logged), the org carried into jobs
  while the user is still in it; `orgs.RemoveResource`;
  `orgs.Migrations`, `orgs.OwnedColumns`, `orgs.References`; the
  settings `ORGS_STRATEGY`, `ORGS_PATH_PREFIX`, `ORGS_RESERVED_SLUGS`.
- The rest of package `orgs` (OR1b): teams, groups of an org's members
  given roles together (`orgs.CreateTeam`, `AddToTeam`, `AssignTeam`,
  `SyncTeam`, `DeleteTeam`, `Teams`, `TeamsOf`, `TeamMembers`…, the
  `orgs.ManageTeams` permission; no team owners); personal orgs
  (`orgs.CreatePersonal`, `orgs.Personal`, `ORGS_PERSONAL`, `Org.IsPersonal`);
  events for every change (`orgs.OrgCreated`, `MemberAdded`,
  `RolesChanged`, `TeamMembersChanged`, `StaffEntered`…) and audit
  entries when the app has an audit log; `orgs.In` for seeders and
  commands; `o.Owns`; the commands `orgs:list`, `orgs:show`,
  `orgs:assign`, `orgs:unassign` and `orgs:personal` (`o.SetUsers`).
- The admin shows staff holding `orgs.EnterAny` every org's records of
  an org-owned model, with an Org column (others see neither the
  resource nor the activity entries about orgs and their records; such
  records aren't created there yet); deleting a user removes them from
  their orgs (`orgs.RemoveUser`, whose refusals it shows); a role in an
  org's scope is refused there with a message (OR1b).
- Super roles that lack some permissions (`rbac.Role.Except`), roles
  declared after `rbac.New` (`reg.DeclareRoles`),
  `reg.ResourceTenant`; `rbac.ErrManagedTenant` for grants and groups
  written directly in an org's scopes, which package orgs writes, and for
  `CreateRole` and `DeleteRole` of a role given in one (OR1a). A super
  role counts only in the scopes its `In` allows.
- Route URLs filling a wildcard from the request's context
  (`web.Router.ParamFromContext`) (OR1a).
- API tokens limited to one resource of an org (TK1): `orgs.LimitTo`
  checks the resource and the user and gives `CreateToken`'s new option
  (`auth.LimitTo`, `auth.TokenOption`, `Token.LimitedTo`); such a token works
  only in its org's routes (elsewhere `auth.Current`, `CurrentID` and
  `User` refuse its user with `auth.ErrTokenScope`, 403), sees only the
  resource and its children there with at most its user's permissions
  on it (`rbac.Grants.LimitTo`, `g.Limit`), creates only tokens limited
  the same (no ability it lacks, no later expiry) and no org, keeps the limit in the work it starts (`auth.WithLimitTo`),
  and is deleted when its user leaves the org or the resource is removed
  (`auth.RevokeTokensIn`). auth's second migration adds
  `api_tokens.limited_to`; the admin shows each token's limit.
- Invitations into an org (OR2): `orgs.Invite` gives one target (roles
  on the org or a resource, or a team) to an address, by holders of the
  new `orgs.invite` permission (`orgs.InviteMembers`) who could give it
  themselves, checked again at acceptance; a single-use token in the
  email's link, stored as a hash (`ORGS_INVITE_TTL`, `ORGS_INVITE_URL`);
  accepted by a logged-in user whose verified address is the invited one
  (`orgs.AcceptInvitation`, `AcceptInvitationByID`,
  `ORGS_INVITE_ANY_EMAIL`), declined with the link
  (`orgs.DeclineInvitation`); `orgs.LookupInvitation`,
  `orgs.InvitationsFor`, `orgs.InvitedEmail`, `ResendInvitation`,
  `RevokeInvitation`, `Invitations`, `PruneInvitations` and
  `orgs:invitations:prune`; the users' addresses from `o.SetContacts`
  (with it, creating an org needs a verified address); the email
  (`orgs.InvitationMail`, translated), replaceable with
  `o.SetInvitationMail`; the invitee's JSON endpoints
  (`o.InvitationRoutes`); events `orgs.InvitationCreated`,
  `InvitationResent`, `InvitationAccepted`, `InvitationDeclined`,
  `InvitationRevoked`, and
  audit entries. rbac: `g.AuthorizeRole`, `g.AuthorizeGroup`.
- Transferring and deleting orgs (OR3): `orgs.StartTransfer` (an owner,
  typing the slug), `ApproveChange` (another owner, when there is one:
  `ORGS_CHANGE_APPROVAL`), `AcceptTransfer` (the recipient, a verified
  address), `ConfirmTransfer`, then after `ORGS_TRANSFER_WAIT` the org's
  access reset to the recipient alone (`RunDue`); `CancelChange`,
  `PendingChange`, `TransfersFor`, `o.BeforeTransfer`,
  `ORGS_CHANGE_TTL`. `orgs.StartDeletion`, `DeletedOrgs`, `Restore`
  within `ORGS_DELETE_GRACE`, then the purge of the org's rows in every
  org-owned table, its grants, teams and members (`o.BeforePurge`).
  Every step but canceling and restoring needs the user's password (and
  two-factor code) in its own request: `auth.Reauthenticate`,
  `auth.Reauthenticated`, `auth.ErrNotReauthenticated`. Emails for
  every step (`orgs.Notice`, translated), replaceable with
  `o.SetNoticeMail`; events and audit entries. `orgs:run-due` (hourly
  in the app's schedule) and `orgs:restore`. `orgs.RemoveUser` deletes
  the user's personal org and the orgs where they are the only member.
  Making another user an owner or taking their owner role away needs
  the acting user's proof and emails every owner and the user; a new
  owner can't start or approve a transfer or deletion, and after an
  owner's removal none can start, for `ORGS_CHANGE_TTL`
  (`orgs.ErrOwnersChanged`; not with `ORGS_CHANGE_APPROVAL=false`).
- Checks for organizations (SC1): SQL written by hand (`db.Raw`,
  `db.Exec`, a query's `Join`, `WhereRaw`, `db.SQL`, `OrderRaw`,
  `db.Select`'s terms, `SetRaw`) that names an org-owned
  table is refused at run time outside `orgs.Unfiltered`
  (`orgs.ErrRawSQL`). `security:check` reports such SQL in the code
  (`orgs.raw-sql`) unless the line says why (`//anetos:unfiltered
  <reason>`) or its context comes from `orgs.Unfiltered`, and lists
  every `orgs.Unfiltered` call and marked line with its reason
  (`orgs.unfiltered`, notes). `doctor` checks members against their
  grants, the orgs' owners and the org-owned tables' `org_id` and
  unique keys (`orgs`). `source.owner` skips models embedding
  `orgs.Owned`. `orgs.As`, `In` and `Each` filter again inside
  `orgs.Unfiltered`.

- `examples/orgs` (E8): a web app with organizations added by hand to a
  `make:auth` project: personal orgs, members, teams, projects with
  tasks, invitations (into the org, a team or a project), transfer and
  deletion, tokens limited to a project; a test of every entry point
  proving no row crosses orgs or reaches a user without a grant, on
  SQLite, PostgreSQL and MySQL. The guides
  [Add organizations](docs/site/guides/add-organizations.md),
  [Invite people to an org](docs/site/guides/org-invitations.md) and
  [Transfer and delete orgs](docs/site/guides/org-transfer-and-deletion.md),
  the concept page [Organizations](docs/site/concepts/organizations.md)
  and the [orgs reference](docs/site/reference/orgs.md).
  `orgs.CreatePersonal` asks no proof of a request's other user (an
  administrator creating accounts): its user is its first owner.
  `doctor`'s `orgs` check reports an owned table's `org_id` that takes
  NULL (problem) or has no foreign key to `orgs` (warning), as a table
  made org-owned in steps leaves it until the last.

### Changed
- `examples/teams` is now `examples/rbac`, unchanged (E8): "team" means
  a group of an org's members.
- The coding agents' files know organizations (R8): `AGENTS.md`'s
  conventions and the `anetos-auth` skill point to the org guides and
  their rules; the `anetos-security` skill explains `orgs.raw-sql`,
  `orgs.unfiltered` and `check.orgs`; the `anetos-upgrade` skill runs the
  migrations before the new binary serves. `go tool anetos agent:update`
  refreshes them in a project.
- `github.com/klauspost/compress` v1.20.2 in `drivers/s3` and
  `examples/files` (#33, R8).
- `rbac.ScopeOf` escapes `/` and `%` in IDs, and refuses the kind
  `global` (RB1).
- Migrations run without row filters (SC1): a migration's queries and
  SQL act on every org's rows.
- `rbac.GivenTo`, `rbac.Holders` and `g.Scopes` give a resource's scope
  as its chain; `g.Roles`, `g.HasRoleIn`, `g.CanIn`, `rbac.UsersWith`
  count what the user's groups were given (RB1).
- `plugins/postmark` works with Anetos v0.8 too (`Requires`:
  `>= v0.2.0, < v0.9.0`) (after v0.7.0).

### Security
- `golang.org/x/net` v0.64.0 in the driver and example modules
  (GO-2026-7051: CPU use in IDNA processing; GO-2026-7052: in HTTP/2
  trailers), where v0.7.0 had v0.63.0 (DEP2). Apps decide the version
  they build with: run
  `go get golang.org/x/net@v0.64.0` if `go.mod` lists an older one. The
  standard library's fixes come with Go 1.27.5 and 1.26.12: build with
  those or later.

## [0.7.0] - 2026-12-09

Single-page apps and CSS frameworks for every frontend. An API project
can start with a React, Vue or Svelte single-page app (`anetos new
--stack=api --frontend=react`, `vue` or `svelte`, or `vite:install
--frontend=…` later), with `make:auth`'s account pages and
`make:crud`'s pages on the generated client, logged in with a session
cookie and served by the project's binary. The react, svelte and vue
stacks and the SPAs take the six CSS frameworks the web stack has
(`--css`; `css:use` switches). Every page stack writes a language
switcher; the SPAs' messages are translated in `anetos.dev/locales`;
the generated forms name their fields in validation messages through
the catalogs. Upgrading from v0.6:
[the upgrade guide](docs/site/upgrade/v0.7.md).

### Added
- A language switcher in every new project (L1): the layout's footer
  links to the current page in each other language the app supports
  (`APP_LOCALES`; by default every locale with a catalog), named in
  itself, and shows nothing while the app has one. The web
  stack's `views/ui` gains `LanguageSwitcher(label)`, styled by each CSS
  framework, and `LocaleLinks(ctx)`; the react, svelte and vue stacks'
  shared props gain `languages`, which their layouts link to (plain links,
  so a subdomain's URL loads whole). The
  catalog key `nav.languages` names it. Projects made before keep
  theirs, or add one as the translations guide shows.
- `web/inertia`: in development and tests, `inertia.New` logs a warning
  for each listed page's prop named as a shared prop
  (`inertia.WithShared`'s struct), which takes its place; for shared
  props given as `inertia.Props`, the first render of such a page warns.
  A page's `inertia.Prop` field is taken as an intended override, and
  isn't warned of (L1).
- A React single-page app for API projects (SP3): `anetos new
  --stack=api --frontend=react`, or `vite:install --frontend=react` in an
  API project, writes a React app in TypeScript (React Router, the react
  stack's starter components and theme) that the binary serves at `/`,
  with a layout, a language switcher, a client that sends the page's
  language, and a form helper that shows the API's validation errors by
  field. `make:auth` then writes its account pages (registration, login
  with two-factor codes, the emailed links' pages, the account page with
  the profile, the password and two-factor codes) and `make:crud` a
  model's list, page and form. Its text is in the app's catalogs
  (`locales/en/spa.yaml`). It needs Node.js 22.22 or later.
- A Vue single-page app for API projects (SP4a): `--frontend=vue` on
  `anetos new --stack=api` and `vite:install` writes the same app in
  Vue, with Vue Router (one route table, `src/router.ts`), the vue
  stack's components, and the accounts' pages guarded by their routes'
  `meta` (`user`, `guest`); `make:auth` and `make:crud` write its pages.
  The SPAs' catalogs have the same keys, so one translation serves both.
  It needs Node.js 20.19 or 22.12 or later.
- A Svelte single-page app for API projects (SP4b): `--frontend=svelte`
  writes the same app with SvelteKit 3 in SPA mode, which
  `adapter-static` builds into `public/spa`: its pages are the folders
  of `src/routes`, the account pages guarded by the `(user)` and
  `(guest)` groups' layouts, the shared modules and the svelte stack's
  components in `src/lib` (imported as `#lib/...`), and the types in
  `src/lib/types`; `make:auth` and `make:crud` write its pages as
  folders. It needs Node.js 22.17 or later.
- CSS frameworks for the React, Vue and Svelte frontends (K5): the
  react, vue and svelte stacks and the single-page apps take `--css`
  (`anetos new --stack=vue --css=bulma`, `anetos new --stack=api
  --frontend=react --css=tailwind`, `vite:install --frontend=svelte
  --css=pico`), as the web stack does: the starter theme, `none`, Pico,
  Bootstrap, Bulma or Tailwind CSS. The frontend's components write the
  framework's markup, with the same names and props in each, so the
  layout and `make:auth`'s and `make:crud`'s pages are the same; the
  layouts are now made of them (`Header`, `Nav`, `HeaderLink`,
  `NavEnd`, `NavItem`, `Main`, `Footer`, `Languages`, `LanguageLink`), and with
  Bootstrap and Bulma the header has a menu button on phones.
  `frontend/src/theme.css` (`src/lib/` in the Svelte SPA) imports the
  framework from npm, a development dependency (Tailwind CSS built by
  `@tailwindcss/vite`), and `frontend/css.json` records it. `css:use`
  switches a frontend's framework (its components, `theme.css`,
  `package.json` and, for Tailwind, `vite.config.ts`) under the web
  stack's rules, then installs the packages unless `--skip-install`.
  Projects made before keep their components and the starter theme.
  `css:use --force` writes the new components and theme, but not the
  layout, `AccountMenu` or `SocialButtons`, which keep the starter
  theme's classes: it says so; remake them as a new project's are
  ("Upgrading to v0.7" lists the steps). `make:auth` refuses such a
  frontend until then: its components need the new ones.
- "Build a single-page app in React", "in Vue" and "in Svelte", a
  guide each (E7); "Build a single-page app" keeps what the SPAs share,
  and the upgrade guide "Upgrading to v0.7".
- `locale:add` copies the single-page apps' translations, `spa.yaml` and
  `spa-auth.yaml`, when the app has their English files (E7); Bangla,
  French and Spanish are in `anetos-dev/locales`.
- `web/typescript`: `Config.Messages`, the app's translator, also writes
  `messages.ts` and `messages/<locale>.json`: each supported locale's
  app messages, its names and writing directions, and `loadMessages`,
  for a frontend that translates its own pages (SP3).

### Changed
- `make:crud` and `make:auth` give the form fields `label` tags that are
  catalog keys (`notes.labels.title`, `auth.labels.email`), with a
  lowercase `labels:` block in the model's catalog and `auth.yaml`, so a
  validation message names the field in the page's language ("The title
  field is required." in English; initialisms in capitals, "image URL",
  where the key gave "image url"; the settings' `locale` is "language").
  An API project without a single-page app has no catalog for its
  models, so `make:crud` writes no labels there. The locales module
  translates `auth.labels` (R7a).
- `validate`: a rule that names another field (`after:`, `before:`,
  `same:`, `different:`, `required_if`, `required_with` and the like)
  names it as that field's own messages do: its `validation.attributes`
  entry, or its `label` tag translated when a catalog has it as a key
  (R7a).
- `locale:check` also reports a `label` tag that is a key
  (`label:"posts.labels.title"`) no catalog has (R7a).
- `locale:add` copies `auth.yaml` (and the SPA's files) with the keys of
  the app's English file only: an API project's `auth.yaml` no longer
  gets the web pages' text (E7).
- `view/vite`: `vite.Handler` and `vite.SPA` cache the files under
  `app/immutable/` for a year, as those under `assets/`: SvelteKit's
  hashed files with `appDir: 'app'`, as the Svelte SPA has it (SP4b).
- An Anetos built from this source reports `v0.7.0-dev`, and
  `plugins/postmark` works with Anetos v0.7 too (`Requires`:
  `>= v0.2.0, < v0.8.0`) (after v0.6.0).
- Dependencies updated in the core, `admin`, the drivers, postmark and
  the examples (DEP1, Dependabot, #32): among them `golang.org/x/crypto`
  v0.60.0, the MySQL and Redis clients, `modernc.org/sqlite` v1.64.0 and
  the Gemini and OpenAI SDKs.

### Fixed
- A table's visually hidden header (`make:crud`'s actions column) could
  widen the page on a phone with Pico, Bootstrap, Bulma or Tailwind CSS:
  the table's scroll box is positioned now, in the web stack's
  `views/ui` and the frontends' components (E7). An existing project
  gets it from `css:use` with its own framework.
- The React components' checkbox in Bulma and without a CSS framework
  had no space before its label (E7).
- The agent files of a project whose `go.mod` requires several
  database drivers named any one of them; they name the one `.env`'s
  `DB_DRIVER` selects (else SQLite, as the app does), and the upgrade
  skill raises every driver (E7).
- `anetos dev` named Vite's default port for an SPA whose
  `vite.config.ts` sets another; an `APP_KEY` holding `APP_KEY=` too
  (`key:generate --show`'s whole line) is named in the error (E7).
- **BREAKING:** `openapi` and `web/typescript`: in a project whose
  module path has a hyphen or a tilde, a generic type's name took part
  of the path: `db.Page[NoteResponse]` was `PageAreactNoteResponse` in
  the module `a-react`; it is `PageNoteResponse`, as in any other
  module, once `go run . openapi` or `go run . types` runs again (K5;
  see "Upgrading to v0.7").
- The React, Svelte and Vue guides said the pages load their scripts
  from Vite's own port under `anetos dev`; they load them through the
  app's address, which forwards `/build/` to Vite. The Vite guide now
  says Vite's port changes from run to run and how to run Vite yourself
  (L1).

## [0.6.0] - 2026-12-08

Frontends in React, Svelte and Vue, two ways. Pages written as
components and rendered by Inertia, with the routes, handlers, sessions,
validation and logins in Go (`anetos new --stack=react`, `svelte` or
`vue`; `make:auth` and `make:crud` write the stack's pages); or a
single-page app in front of an API project, served by its binary and
logged in with a session cookie (`examples/spa`, in React). Vite in
web projects; TypeScript types and a client generated from the Go types;
guides for each stack, for moving from htmx, for deploying to cloud
platforms, and for security in the browser. The names v0.5 deprecated
are removed. Upgrading from v0.5:
[the upgrade guide](docs/site/upgrade/v0.6.md).

### Added
- `db`: `col.ContainsFold(s)` and `col.StartsWithFold(s)`, the
  case-insensitive `Contains` and `StartsWith`, alike on every database
  (`LOWER(col) LIKE LOWER(…)`): for search boxes, where `Contains`
  followed the database (case-sensitive on PostgreSQL) (V4, D383).
- Guides for v0.6's frontends (V4): "Build pages in React", "in
  Svelte" and "in Vue" (a page of your own, step by step: its props in
  Go, the component, a filter, a shared prop, forms, logins, tests,
  the build); "Move htmx pages to Inertia" (a web project's pages, one
  at a time); "Move htmx pages to an API and an SPA" (a new API project
  beside the old app, on its database); and the concept page
  "Frontends" (the three ways, what each keeps in Go, how to choose).
- The coding agents' files (V4c): `AGENTS.md` says that `check` writes
  the frontend's types and type-checks it, which development doesn't;
  the `anetos-crud` skill splits a resource for guests to read and
  users to write, and moves an API's endpoints to the `loggedIn` group
  for the SPA's session; `anetos-page` covers shared props' names, a
  language switcher and `ContainsFold` for search boxes; `anetos-api`
  the SPA's client and per-user records; `anetos-test` `anetostest.Env`
  and a guest's 401. Existing projects get them with
  `go tool anetos agent:update`.
- Security docs (SD1): the guide "Secure your app" starts with what
  Anetos protects in each stack and the tools that check the rest
  (`check`, `doctor`, `security:check` and its live checks, the coding
  agents' `security_check` tool and `anetos-security` skill), then the
  checklist before going live. A new guide, "Protect your app in the
  browser": CSRF protection in each stack, the SPA's session cookie,
  CORS, a Content-Security-Policy that fits the pages of every stack,
  escaping, and the session cookie's settings. The `anetos-security`
  skill points to both.
- The svelte stack (V3c, D379–D380): `anetos new --stack=svelte`, the
  react and vue stacks' Go side with pages that are Svelte 5 components
  in TypeScript (`src/Layout.svelte`, `src/components/ui/` with `Title`
  for the pages' titles, `src/routes.ts`, whose `route()` follows the
  page's locale prefix), type-checked by `svelte-check` on TypeScript 6
  in `npm run build`; `make:auth` and `make:crud` write Svelte pages in
  such a project. `make test-frontend` runs the cli tests that build
  frontends with Node, which CI runs in a job of its own,
  `test (latest Go, frontend)`; it also tests a react project on
  PostgreSQL and MySQL, and builds and type-checks the examples'
  frontends (V4, D382).
- The vue stack (V3b, D377–D378): `anetos new --stack=vue`, the react
  stack's Go side with pages that are Vue single-file components in
  TypeScript (`src/Layout.vue`, `src/components/ui/`, a component a
  file, `src/i18n.ts`'s `useT()` and `useFormat()`), type-checked by
  `vue-tsc` on TypeScript 6 in `npm run build`; `make:auth` and
  `make:crud` write Vue pages in such a project, and patch
  `src/Layout.vue`. In both stacks: the CRUD pages of a model without
  numbers or dates (or with only texts and booleans) import only what
  they use, so the type check passes; the shared flash message is
  `notice` (an error page's `status` took its place), and the settings
  page's `localePreference` and `timeZonePreference` no longer replace
  the shared `locale` and `timeZone`.
- The react stack (V3a, D370–D376): `anetos new --stack=react` writes
  the web stack's Go side (routes, handlers, sessions, CSRF protection,
  validation, translations) with pages that are React components in
  TypeScript, which Inertia's client renders: `app/handlers/pages.go`
  (`page[P](component)`, the shared props: the app's name, the locale,
  the flashed status, the logged-in user, the page text), the root view
  `views/app.templ`, and `frontend/` (`Layout.tsx`, `components/ui.tsx`
  writing the starter theme's markup, `i18n.ts` with `useT()` and
  `useFormat()`, `pages/Home.tsx` and `pages/Error.tsx`). `make:auth`
  and `make:crud` write the same Go in such a project, with React pages
  (`frontend/src/pages/Auth/`, `frontend/src/pages/<Models>/`), patch
  the layout and the shared user, and run `go run . types`; `make:admin`
  puts its banner in the root view; `css:use` refuses (the starter theme
  only, for now); the agent files describe the stack. New
  `i18n.Messages(ctx, prefix)`, the app's messages of a locale for a
  frontend's own translations; `typescript.Config.Routes`, which writes
  `routes.ts` with `route(name, params, query)` over the named routes,
  typed (`ExcludeRoutes` leaves some out, as the stack does the
  admin's); `Page.Responder(props)`, a page for a typed handler; and paths
  in `AssertInertiaProp` (`"page.data.0.title"`). Guide section "Start
  a project with it".
- Single-page apps served by an API project (SP2, D365–D369): new
  `vite.SPA(app, files, vite.Except("/api/"))`, the handler of an SPA
  that Vite built into `public/spa`, which the binary embeds: its files
  (those under `assets/` cached for a year), `index.html` for `/` and
  any other path a browser opens, 404 problem details for the rest and
  for the paths under `Except`'s prefixes; a binary without the build
  refuses to start where it is deployed (production or staging), and
  `doctor` warns unless
  `HTTP_SPA_ORIGINS` lists `APP_URL`'s origin. New `Router.Fallback(h)`,
  the router's handler for the requests no route or `Static` file takes.
  `anetos new --stack=api --vite` and `anetos vite:install` in an API
  project write a single-page app without a framework, in TypeScript or
  JavaScript (with `make:auth`'s routes, a login, registration, and the
  pages the account emails link to, calling the API with the generated
  client), and wire it: `typescript.Register` and `vite.SPA` in
  `main.go`, `public/public.go`, `HTTP_SPA_ORIGINS` in the settings
  files, the Dockerfile's Node stage. `anetos dev` runs its Vite at
  `http://localhost:5173`, which forwards `/api` to the app; `anetos
  build` and `check` build it; `make:auth` and `make:crud` update its
  client. New example `examples/spa`: the bookmarks
  API with a React SPA (login with two-factor codes, registration,
  password reset, email verification, the bookmarks). Guide "Build a
  single-page app".
- Login for SPAs (SP1, D361–D364): the app's own single-page app logs in
  to an API project with a session cookie, while other clients keep
  tokens. `HTTP_SPA_ORIGINS` lists its origins: their requests are
  first-party (`web.FirstPartyOrigins`, `web.IsFirstParty`, by `Origin`
  or `Referer`), allowed CORS with credentials and the `X-XSRF-TOKEN`
  header, and accepted by `web.CSRF`; `web.FirstParty(mws...)` runs
  middleware for them only. `make:auth` in an API project wires it
  (`session.New`, `web.FirstParty(sessions.Middleware,
  web.CSRF(web.WithXSRFCookie()))` on the API's group;
  `MiddlewareDoc.Inner` shows tools what it runs), and its
  handlers log the SPA in with the session (registration, login,
  two-factor login without a challenge, logout); `HTTP_SPA_ORIGINS` in
  the API project's settings files; `doctor` warns of an `http://` or
  `localhost` SPA origin where the app is deployed
  (`setting.spa-origins`). Guide "Log in from your SPA with a session
  cookie".
- Deploying to cloud platforms (DOC1, D357–D360): a new guide, "Deploy
  to a cloud platform", for Google Cloud Run, Azure Container Apps,
  Amazon ECS on Fargate, DigitalOcean App Platform, Kubernetes (GKE,
  EKS, AKS, DigitalOcean Kubernetes), Fly.io and Render (moved from
  "Deploy"), each with its configuration, migrations before each
  release, separate web and background processes, health checks,
  shutdown, the database's TLS and the client's IP. For them:
  `APP_PROCESS_TYPES`, the process types `run` starts without `--only`
  (`AppConfig.ProcessTypes`); `HTTP_CLIENT_IP_HEADER`, a platform's
  header holding the client's IP (`do-connecting-ip`, `Fly-Client-IP`),
  with `web.ClientIPHeader`; and `DB_TLS_CA` as PEM text as well as a
  file (`db.Config.TLSCAPEM`, `TLSCAInline`), for a CA a platform gives
  in a variable. The tutorial's chapter 5 is now "Full-text search".
- TypeScript types for the frontend, generated from the Go types (TS1,
  D352–D356): new package `web/typescript`. `typescript.Register(app,
  srv, cfg)` adds the app's `types` command, which writes
  `frontend/src/types/api.ts` (the typed handlers' inputs and results,
  with the OpenAPI document's schemas and names, and, for the routes
  under `Config.Prefix`, a client: `createApi()` with a function per
  route, `ApiError` with the problem details, cookies, the XSRF header
  or a bearer token) and `pages.ts` (the props of the Inertia pages
  `inertia.WithPages` lists, the shared props, `PageProps<C>`, and the
  augmentation that types `usePage()`); `--check` and
  `typescript.Check` for tests. `go tool anetos generate` and `anetos
  dev` run the command, and so do `anetos check` and `anetos build`
  before the frontend's build, which type-checks against the types as
  they are (V4, D384). `inertia.WithPages`: in development and tests,
  rendering a page the app doesn't list is an error.
- Pages in Vue, React or Svelte with Inertia (V2, D346–D351): new package
  `web/inertia`, the server side of Inertia's protocol (v3):
  `inertia.New(app, root, …)` with the root view (`inertia.App()` writes
  the page into it), `NewWithRoot` without an app. Pages are
  declared with their props' Go type (`inertia.NewPage[P]("Posts/Index")`)
  and rendered by handlers (`page.Render(c, props)`): the root view's
  HTML on a first visit, the page object as JSON for the client's
  visits. Optional, deferred (grouped, rescued), merged (appended,
  prepended, deep, matched on a key), once and always props
  (`inertia.Prop[T]`); shared props (`inertia.WithShared`); the
  validation errors of the redirect back in the `errors` prop, with
  error bags; flash data, history encryption, `inertia.Location`;
  `inertia.Middleware` for asset versions (409 after a new build), 303
  after PUT, PATCH and DELETE, redirects to fragments, and a visit to
  a page that isn't Inertia's (a templ page in its group), which the
  client loads whole, keeping what was flashed, so a web project's
  pages can move to Inertia one at a time (V4, D381);
  `inertia.ErrorPages` for error pages in the frontend. With
  `APP_LOCALE_STRATEGY=prefix`, a page's URL and the reload after a new
  build keep the locale's prefix. `web.CSRF`
  accepts `X-XSRF-TOKEN`, and `web.WithXSRFCookie()` sets the
  `XSRF-TOKEN` cookie Inertia's client reads; `session.ManagerFrom` and
  `Manager.NewCookie`. An error page component that is a `web.Responder`
  responds itself. `vite.Vite.Version`. `anetostest`: `AsInertia`,
  `AssertInertia`, `AssertInertiaProp`, `InertiaPage`. Example
  `examples/inertia` (React); guide "Pages in Vue, React or Svelte with
  Inertia".
- A frontend that Vite builds, in a web project (V1, D341–D345): `anetos
  new --vite` (TypeScript; `--vite=js` for JavaScript) and `anetos
  vite:install [--js]` write `frontend/` (`package.json`, `vite.config`,
  `src/main.ts`, a `go.mod` that keeps the go command out of
  `node_modules`) and connect the app: `vite.New(app, public.Files)` in
  setup, the `/build/` route, `@vite.Tags("src/main.ts")` in the layout,
  a Node stage in the Dockerfile. New package `view/vite`: the tags of an
  entry from the build's manifest (its stylesheets, its module script,
  `modulepreload` links), `vite.URL`, and `vite.Handler`, which serves
  the build with year-long caching of hashed files. `anetos dev` runs
  Vite and forwards `/build/` to it, hot reload included
  (`VITE_DEV_URL=/build/`); `anetos build` builds the frontend into
  `public/build`, which the binary embeds (`--no-frontend` when it's
  built already); `anetos check` has a `frontend` step. `VITE_DEV_URL`,
  or a missing build, stops the app where it's deployed. Node.js 20.19
  or 22.12 or later is needed for the frontend only. Guide "Bundle
  JavaScript and CSS with Vite".
- `config`: a `was:"OLD,removed"` tag names a setting's former name that
  is no longer read; when it is set and the setting isn't, binding fails
  with a `*config.RenamedError` naming the setting (`config.Key.Removed`)
  (DR1, D339).

### Changed
- `make:auth` (API): `POST /api/v1/login/two-factor`'s `challenge` is
  no longer required by validation (the SPA's login has none); a token
  client without one gets the "log in again" error (SP1).
- **BREAKING:** in a web project with `frontend/package.json`, `anetos
  dev` now runs its Vite, and `anetos build` and `anetos check` install
  its packages and run its `build` script (V1, D342, D343). A web
  project with a `frontend/` of another kind: see the upgrade guide.

  ```sh
  # a frontend/ that isn't Vite's (another app's sources, say), before
  # upgrading the tool: rename it, or anetos build runs its build script
  mv frontend web-client
  ```
- An Anetos built from this source reports `v0.6.0-dev`, and
  `plugins/postmark` works with Anetos v0.6 too (`Requires`:
  `>= v0.2.0, < v0.7.0`) (after v0.5.0).
- `make cover` measures the published modules' test coverage together,
  each module's tests counting the code of the Anetos modules they use,
  into one `coverage.out`; CI's new `coverage` job runs it on the main branch
  and sends it to Codecov, and the README shows its badge (M9b, D332).
- Dependencies updated in the core, `admin`, the drivers, postmark and
  the examples (V5, Dependabot): among them `golang.org/x/crypto` v0.59.0,
  pgx, the MySQL and Redis clients and `modernc.org/sqlite`; in the
  Google drivers, gRPC v1.85.0 and the Google API client v0.317.0, no
  longer held back (GO-2026-6443 doesn't affect gRPC's releases from
  v1.84.0), and go-jose v4.1.6 (GHSA-mgcc-cww5-fp2q). `anetos new` pins
  templ v0.3.1118 (was v0.3.1070), as the examples now use.

### Fixed
- `migrate`: `Schema.Alter` refused to drop or rename any column of a
  table with a search index, even one outside the index ("already has
  a search index"); only a second `SearchIndex` is refused now, and a
  column in the index still needs `DropSearchIndex` in the same Alter
  (V5, #27).
- `make:crud`: in a web project, the handlers' `fill` method followed
  the input struct's closing brace on its line; a second model's
  `routes/web.go` call wasn't aligned as gofmt aligns it (the routes'
  file is now gofmt'd after the call is added); its comments said "a
  event" for a model whose name starts with a vowel (V4).
- Docs (SD1): "Secure your app"'s `systemd-run` command, which runs
  `doctor` as the service does, gives it the service's user (`-p
  User=blog`): without it, the command got a dynamic user of its own,
  and systemd could hand it the state directory of the running
  service. `Check.Security`'s godoc named the report's rule
  `setting.<Name>`; it is `check.<Name>`.
- `web/openapi`: a result's fields promoted through an embedded pointer
  to an unexported struct, which `encoding/json` writes, are in its
  schema (TS1).

### Removed
- **BREAKING:** the names v0.5 deprecated (DR1, D338): every `ForApp`
  (use `New`, or `openapi.Register`), the renamed options (`mailer.BaseURL`,
  `storage.Public`, `web.TrustedOrigins`, `postmark.Stream`…), methods
  (`Auth.SignIn`, `ActAs`, `CanTwoFactor`, `Page.HasMore`,
  `Table.UniqueLive`, `Router.HandleStd`, `Ctx.Events`,
  `Session.String`…), functions (`ai.Func`, `admin.Field`,
  `db.PruneTrashed`, `web.View`…), types (`anetos.Unit`,
  `social.ErrNoAccount`, `events.BusOption`…), the interfaces
  `storage.URLSigner` and `i18n.CommunicationPreference`, gemini's
  `Options.Config` and storagetest's `Features.SignedURLs`. Run `go fix
  ./...` on v0.5 before upgrading; [the upgrade guide](docs/site/upgrade/v0.6.md)
  lists every name and what `go fix` can't rewrite:

  ```go
  // v0.5 (deprecated)
  c, err := cache.ForApp(app)
  // v0.6
  c, err := cache.New(app)
  ```
- **BREAKING:** the settings renamed in v0.5 (`DB_CONNECTION`,
  `CACHE_STORE`, `SESSION_LIFETIME`, `MIGRATE_ON_RUN`…) are no longer
  read: a service whose former setting is set, without the new one,
  refuses to start, naming the new one, instead of using a default
  (DR1, D339):

  ```sh
  # v0.5 (a former name, still read)
  DB_CONNECTION=postgres
  # v0.6
  DB_DRIVER=postgres
  ```
- **BREAKING:** the command names before v0.5 (`routes:list`,
  `plugins:list`, `plugins:env`, `lang:check`, the tool's `lang:add`,
  `add lang` and `make:admin:resource`), `schedule:run <task>`, the
  process types `http`, `workers` and `listeners`, and the validation
  rule `unique_live` are refused, each naming the one to use; a plugin
  with `Listen` but not `Listeners` and a storage backend with
  `SignedURL` but not `TemporaryURL` are refused too, and a user's
  `CommunicationLocale` is ignored with an error logged once (use
  `PreferredMailLocale`) (DR1, D340):

  ```sh
  # v0.5
  ./blog routes:list
  ./blog run --only=http,workers
  # v0.6
  ./blog route:list
  ./blog run --only=web,worker
  ```
- **BREAKING:** the tool no longer writes `views/ui` into a web project
  without one (`make:crud` and `make:auth` stop, naming `css:use
  --force`), nor reads `views/ui/kit.json` or the generated files'
  header before v0.5 (DR1, D338):

  ```sh
  # v0.5: make:crud wrote views/ui into a web project without one
  go tool anetos make:crud Post title:string
  # v0.6: it stops; write views/ui first
  go tool anetos css:use anetos --force
  go tool anetos make:crud Post title:string
  ```

## [0.5.0] - 2026-10-25

The first public release: it installs from the module proxy with `go
install`. Interface components in every web project (`views/ui`) and a
choice of CSS framework (Pico, Bootstrap, Bulma, Tailwind CSS or none;
`css:use` switches); one vocabulary across settings, commands and the
API, with a glossary; projects ready for coding agents (`AGENTS.md`,
skills, the docs offline in the tool, `anetos check`, the app
describing itself as JSON, an MCP server, `llms.txt`); a security check
of the code, dependencies, routes, settings and running site
(`security:check`, with reports for GitHub's code scanning); versioned
docs; contributor docs, governance and a code of conduct. Upgrading
from v0.4: [the upgrade guide](docs/site/upgrade/v0.5.md).

### Added
- Coding agents (AX1a, D322–D324): `anetos new` writes `AGENTS.md`
  (the project, its commands, where things go, the conventions, and
  "run `go tool anetos check` before calling a change done"), `CLAUDE.md`
  and `GEMINI.md` importing it, and skills for the common tasks in
  `.agents/skills` and `.claude/skills`, for Claude Code, Codex, GitHub
  Copilot, Cursor and Gemini CLI (`--no-agent` skips them).
  `anetos agent:install [--agent=…]` writes them into an existing
  project and `anetos agent:update` refreshes them after an upgrade,
  keeping your own text and skills; `doctor` warns when they're out of
  date. Guide: Build with a coding agent.
- `anetos docs [<page>] [--search <words>]` prints the documentation as
  Markdown, at the project's Anetos version, without a network; the
  pages are in the new package `anetos.dev/anetos/docs` (AX1a, D323).
- `anetos check [--short] [--json]`: generate, build, vet, test and
  doctor, stopping at the first failure; without a `.env` (a fresh
  clone), doctor checks the project's files only (AX1a, D324).
- `anetos doctor` checks the coding agents' files too (AX1a).
- The app describes itself, for coding agents (AX1b-1, D325): `./app
  about [--json]` (versions, services, components and the settings read,
  secrets hidden, defaults marked), `./app db:schema [--json] [table…]`
  (columns, indexes and foreign keys as the database has them;
  `migrate.Runner.Inspect`), `--json` on `route:list` (handlers, types
  and every middleware, by name), `migrate:status`, `schedule:list`,
  `plugin:list` and `help`; `go tool anetos model:list [--json]` reads
  the models from the code. `web.MiddlewareDoc` has `Name` and
  `Detail`; `Router.GlobalMiddleware()`; `config.DefaultReporter`.
- docs.anetos.dev has `/llms.txt`, `/llms-full.txt` and every page as
  Markdown (`index.md`), per version (AX1b-1, D326).
- `go tool anetos mcp`, an MCP server for coding agents (AX1b-2, D327):
  the docs, the models, the app's `about`, routes, schema, migrations
  and commands, `check` and `doctor` as tools, read and check only.
  `anetos new` and `agent:install` add it to each agent's MCP settings
  (`.mcp.json`, `.vscode/mcp.json`, `.cursor/mcp.json`,
  `.gemini/settings.json`, `.codex/config.toml`), keeping your own
  servers.
- `./app security:check` and `go tool anetos security:check` (SC1a,
  D328): the app's settings and routes checked against security rules
  (CSRF on forms' routes, logins on admin routes and debug endpoints,
  rate limits on account routes, cookies, TLS, proxies, CORS, limits;
  `--level=advanced` adds API routes without a login and debug logs),
  each finding with its place (the line that registered the route),
  fix and OWASP Top 10:2025 category; reports as text, JSON, SARIF
  2.1.0 (GitHub's code scanning) or Markdown; `security-ignore.yaml`
  for findings kept on purpose, with a reason and an expiry date.
  `app.AddSecurityRule`, `anetos.SecurityRule`, `SecurityFinding`,
  `SecurityBasic`, `SecurityAdvanced`, `web.RouteRule` and
  `RouteInfo.Uses` add rules; `route.Public(reason)` marks a route open
  on purpose; `anetos.Finding.Rule` and `Check.Security` put a doctor
  check's findings in the report; `web.RouteInfo` has the route's
  `File`, `Line` (the app's line that registered it) and `Public`, and
  `route:list --json` too; `anetos.Severity` marshals as its name.
- `go tool anetos security:check` checks the code and the dependencies
  too (SC1b, D329): request data reaching SQL, unescaped HTML, redirects
  and commands, `InsecureSkipVerify`, `math/rand` for secrets, and
  secrets written in the project's files; at the advanced level, file
  paths and URLs from the request, `web.H` with a model as input,
  records loaded by ID without an access check, and SQL built from
  non-constant strings; and govulncheck, built in (`--no-vuln` skips
  it). Its findings join the app's report (the app's `--findings`).
- Coding agents and the security check (AX1c-1, D331): `go tool anetos
  check` runs the security check's basic rules as its last step
  (`security`; a problem fails it; without a `.env`, the code's rules
  only); the MCP server has a `security_check` tool; new projects (and
  `agent:update`) get the `anetos-security` skill: run the check, read a
  finding, fix it, and when `Public` or the ignore file is right.
- `go tool anetos security:check --url=URL` checks the running site too
  (SC1c, D330): security headers, cookie flags, TLS, the redirect to
  HTTPS, `/.env`, `/.git/` and `/debug/` served, stack traces in error
  pages; advanced: CORS echoing any origin, `TRACE`, version headers,
  certificates about to expire. Only `APP_URL`'s host or localhost,
  unless `--allow-host`; `--live-only` (or outside a project) scans the
  site alone, without `.env` or a build, for CI after a deploy.
- `ai.Dimensions(n)`; `db.WatchBulkValues(n)`; `HTTPError.Is`, so a
  wrapped sentinel still matches (`errors.Is(web.ErrCSRF.Wrap(err),
  web.ErrCSRF)`) (M8b-5, D316).
- `web.WrapHandler(h)` makes an `http.Handler` a route's handler
  (Echo's name): `r.Get("/metrics", web.WrapHandler(h))`; the router
  serves it as it is, as `HandleStd` did. `storage.DiskFrom(ctx, name)`
  returns a named disk; `storage.TemporaryURLBackend`, the interface of
  backends with temporary URLs of their own; `admin.TextColumn(column,
  label)`; `gcppubsub.WithClientOptions` (M8b-5, D315).
- Short command names: each part of a command's name may be cut short
  while it still means one command with as many parts, in the app binary and the `anetos` tool (`./app
  r:l` is `route:list`, `anetos g` is `generate`, `anetos k:g` is
  `key:generate`); a part written whole breaks a tie (`m:admin`); an
  ambiguous one lists the commands it could be (M8b-4b, D314).
- `web.Router.Static(prefix, fsys)` serves a file system's files for
  GET and HEAD requests no route matches; new web projects serve
  `public/` at `/` with it (`public.Files`, and a `robots.txt`), so
  `public/robots.txt` and `.well-known/` work; `public/static/` stays at
  `/assets/` (M8b-4, D313).
- `schedule:run` without a task runs the tasks due this minute, once
  (`schedule.Scheduler.RunDue`), for cron or a Kubernetes CronJob;
  `schedule:test <task>` runs one task; `queue:work` and `schedule:work`
  run the workers or the scheduler alone; `cmd.Command.Former` keeps a
  renamed command's old names (M8b-4, D313).
- `config`'s `was:"OLD"` tag reads a renamed setting's former name;
  `config.RenameReporter` and `config.Lister`; `config.Key.Was`. The app
  logs each former name in use once, and `doctor` lists them and points
  at `.env` keys that are another framework's name
  (`QUEUE_CONNECTION`: use `QUEUE_DRIVER`), a former name beside its new
  one, or a typo of a setting (M8b-2, D311).
- `PORT`, which hosting platforms set, is the port when `HTTP_ADDR`
  isn't set; a platform's `postgres://` `DATABASE_URL` is the database
  when nothing else says where it is (no `DB_URL`, `DB_HOST` or
  `DB_NAME`; `DB_DRIVER` unset or `postgres`), and the app logs that it
  uses it. Tests ignore a `DATABASE_URL` in the shell (M8b-2).
- `views/ui`, the app's interface components (K1, D292–D297): `anetos
  new` writes the components (`ui.Header`, `ui.Nav`,
  `ui.PageHeader`, `ui.Card`, `ui.Form`, `ui.Field`, `ui.Input`,
  `ui.Button`, `ui.PostButton`, `ui.Table`, `ui.Badge`,
  `ui.Pagination`… about 35, typed variants, sizes and tones) into the app, and
  the layout and the pages of `make:crud` and `make:auth` call them,
  with no classes of their own, so another CSS framework restyles every
  generated page.
  The package is the app's: change a component's markup, or add your
  own. Guide "Style your app" rewritten; the UI components reference.
- `web.MustURL`: `web.URL` for a component's arguments, panicking on a
  route that doesn't exist (K1, D295).
- CSS frameworks (K2, D298–D300): `anetos new
  --css=pico`, `--css=bootstrap` and `--css=bulma` write `views/ui` in
  Pico 2.1.1's, Bootstrap 5.3.8's or Bulma 1.0.4's markup, with the
  framework's files as released (and its MIT license) in
  `public/static/`; no build step or CDN, light and dark from the
  system, a menu button on a small screen (Bootstrap, Bulma). The
  pages are the same with each. `scripts/update-kits.sh` fetches
  a framework's release.
- `ui.NavItem`, a header entry that isn't a link (the logout button),
  which `make:auth`'s `AccountMenu` uses; and `nav.menu` in a new
  project's `locales/en/app.yaml` (K2, D299).
- Tailwind CSS (K3, D301–D303): `anetos new --css=tailwind`
  writes `views/ui` with Tailwind 4.3.3's utility classes, the source
  stylesheet `views/ui/tailwind.css` and the `app.css` it compiles to,
  prebuilt so a new project's pages are styled before Tailwind runs.
  `anetos dev` and `anetos build` compile it with Tailwind's standalone
  CLI (no Node.js), downloaded on first use into the user cache
  directory and checked against SHA-256 digests written in the CLI
  (`ANETOS_TAILWIND` names a binary to use instead); offline, `anetos
  dev` keeps the `app.css` there is. `anetos css:build [--check]`
  compiles it alone. A Tailwind project's `Dockerfile` caches the
  download.
- `anetos css:use <framework> [--force]` switches a project's CSS
  framework (K4, D304–D306, M8b-4): it writes the framework's
  components and stylesheets, removes the old one's files, and records
  the framework in `views/ui/css.json` (the SHA-256 of each file it
  wrote), so it refuses to replace a file you changed unless `--force`.
  With the project's own framework, it updates its files to the CLI's
  version. `anetos new` and the generators (in a project made before
  v0.5) write `css.json`; `css:use` adds
  `nav.menu` to older projects' `locales/en/app.yaml`.
- A guide per CSS framework, with screenshots of its pages in light and
  dark: the starter theme, no styles, Pico, Bootstrap, Bulma and
  Tailwind CSS (how to change its colors, its other components, common
  problems); "Style your app" shows them side by side (K5, D307).
  `scripts/kit-screenshots/run.sh` makes the screenshots, and `make
  docs-check` checks a page's images: they exist, have alt text, and
  every image is shown.
- Every published module installs from the module proxy, from
  v0.5.0-rc.1 (`@latest` from v0.5.0): `go install
  anetos.dev/anetos/cli/cmd/anetos@…`, and `anetos new` without
  `--replace`. The modules are released together with one version and
  require each other at it (`make release`); `cli` builds against the
  checkout through `cli/go.work`; CI rehearses a release on every push
  (`make release-rehearsal`); v0.1.0–v0.4.0 are retracted; see
  `docs/contributing/releasing.md` (M1b, D319).
- CONTRIBUTING.md, GOVERNANCE.md and issue forms for bugs, proposals and
  the docs (questions go to GitHub Discussions); the code of conduct,
  Contributor Covenant 3.0, is the organization's, in anetos-dev/.github
  (M8c, D318).
- A glossary page in the docs (Concepts → The app → Glossary): the words
  Anetos uses, and other frameworks' words for the same thing; an "Operations"
  section in the application lifecycle page; the `anetos` package's
  documentation, with a compiling example of `main.go` (M8b-6, D317).
- Docs per version: docs.anetos.dev shows the latest release, with
  `main` at `/main/` (labeled unreleased) and older minor versions at
  `/v0.N/`; a version menu goes to the same page in another version
  (M2v, D320).
- The exported API of each library module is listed in
  `api/<module>.txt`; `make api-check` (in `make check` and CI) fails
  when the list differs from the source, and `make api-update` writes
  it. New API follows `docs/contributing/api-guidelines.md` (M8a, D308).
- `view.Assets` serves a text file of 1 KiB or more gzipped to a client
  that accepts it, compressed once, the first time it's requested (K2,
  D300).

### Changed

- `web.RouteInfo.Middleware` has an entry for every middleware of the
  route, with its name, not only the documented ones; `about` and
  `db:schema` are taken command names (AX1b-1, D325).
- `anetos doctor --vuln` runs govulncheck built in, without installing
  it (SC1b).
- `security:check` is a taken command name; the admin's stylesheet route
  and its impersonation's stop route are marked `Public` (SC1a, D328).
- The docs, the READMEs, the website and the code's comments describe
  Anetos on its own terms: "Coming from another framework?" notes and
  the glossary name several frameworks, and no text treats one as the
  model (M8d).
- `anetos new` installs the core and the driver at the tool's own
  version instead of the latest, and `anetos add` a first-party plugin
  (`anetos.dev/anetos/plugins/…`) at it too: a tool makes projects of its
  own release (M1b, D319).
- The docs take v0.5, the first public release, as their baseline: the
  "Since" notes and columns for v0.1–v0.4 are gone, and the v0.3 and
  v0.4 upgrade guides are listed under "Before the first public
  release". Navigation: Concepts in the top menu; "Mail, files, search
  and cache" (with Cache, from Production); "Commands and the app
  binary", "How testing works", "Translation file formats"; the
  reference's "Commands and settings" and "Packages" groups (M8b-6,
  D317).
- **BREAKING:** The API's shapes that couldn't change after v0.5 (M8b-5, D316; see
  the [upgrade guide](docs/site/upgrade/v0.5.md)):
  - `ai.Request.Options` is a `[]any`, and `ai.ProviderOptions(v...)`
    adds to it: each provider uses its own options and ignores the
    others, so a call can carry every provider's; `gemini.Options.Params`
    (was `Config`), as anthropic's and openai's; `ai.Fake.EmbedRequests`
    (was `Embeddings`);
  - `ai.Embed(ctx, texts, opts...)` and `ai.EmbedQuery(ctx, text,
    opts...)` take options (`ai.Dimensions`, and `Using`, `ForUser` and
    `Timeout`, which they ignored) where they took a size;
    `ai.ConstraintKeywords()` is a function;
  - `db.DB.Watch(table, w, opts...)` takes options (`db.WatchBulkValues`);
    `db.Dialect` is sealed (only `Postgres`, `MySQL` and `SQLite`
    implement it);
  - `web.Router.As` returns a router of its own, as `Group` and `With`
    (it renamed the routes of the router it was called on);
    `HTTPError.Wrap` returns a copy (it changed the error, a shared
    one such as `web.ErrCSRF` too); `web.CSRFOption` takes an internal
    type;
  - `ext.HasListeners`'s method is `Listeners` (a plugin's `Listen` is
    still called, with a warning, until v0.6);
  - `storage.TemporaryURLBackend`'s URLs must serve HTML, SVG and
    JavaScript as attachments, which `storagetest` checks;
  - removed, as no app used them: `db.WithTestTx`,
    `db.SQLiteTimeFormat`, `db.SearchIndexesTable`, `db.Plural`,
    `migrate.Runner.Command` and `migrate.Commands` (the app binary
    runs the commands), the drivers' `DSN`, `storage.DiskSource`,
    `storage.AppConfig`, `ai.SearchResult`, `ext.Info`,
    `postmark.Event`.
- The rest of the API uses the words developers already know (M8b-5,
  D315); most old names stay, deprecated, until v0.6, and `go fix ./...`
  rewrites most calls; struct fields, `web.ClientIP(r)`, `storage.From`
  with a name and `events.Option` (now the bus's) change without one
  (see the [upgrade guide](docs/site/upgrade/v0.5.md)):
  - constructor options start with `With`: `auth.WithDefaultHomeURL`,
    `mailer.WithAppURL`, `mailer.WithDefaultFrom`, `i18n.WithWarnMissing`,
    `storage.WithBaseURL`, `WithPublic`, `WithSigner`,
    `admin.WithDefaultTitle`, `admin.WithUserName`,
    `web.WithTrustedOrigins`, `gcs.WithClientOptions`,
    `s3.WithTransport`, `postmark.WithBaseURL`, `WithHTTPClient`,
    `WithStream`; `events.Option` is the bus's option (was `BusOption`)
    and `events.ListenOption` a listener's (was `Option`), as in
    `pubsub`; `audit.TrackOption` (was `Option`);
  - values of the request are `web.CurrentRoute(ctx)` (was
    `RouteFromContext`), `web.ClientIP(ctx)` (was `ClientIPFrom`; it
    replaces `ClientIP(r)`: `web.ClientIP(r.Context())`, and gives the
    peer's address without `RealIP` too) and `session.WithSession` (was
    `NewContext`);
  - an app's request, job, listener, task or tool call is an
    *operation*, OpenTelemetry's word (a "unit of work" is change
    tracking in an ORM): `anetos.Operation`, `OperationFunc`,
    `App.StartOperation`, `AroundOperations`, `HasAroundOperations`,
    `db.RepeatedQuery.Operation`; the repeated-query warning's
    attribute is `operation` (was `unit`);
  - "process type", Heroku's word, for what `run --only` selects
    ("role" is RBAC's): `--only=web`, `worker`, `scheduler`, `listener`
    (were `http`, `workers`, `listeners`, which still work, with a
    warning, until v0.6), `anetos.ProcessTypes` (was `Roles`),
    `supervisor.Spec.ProcessTypes`, `ComponentStatus.ProcessTypes`,
    `Supervisor.ProcessTypes()`; the supervisor's log attribute is
    `process_types`;
  - `db.AllowRepeatedQueries` (was `Untracked`), `db.TxWithOptions`
    (was `TxWith`), `db.Prunable` (was `PruneTrashed`),
    `db.Page.HasNext` (was `HasMore`), `migrate`'s
    `UniqueWithoutTrashed` and the rule `unique_without_trashed` (were
    `UniqueLive` and `unique_live`, which still works with a warning),
    `db.Chunk.EmbeddingModel` (was `Model`), and `Q.Similar`'s and
    `Hybrid`'s `embeddingModel` parameter;
  - `pubsub.Tries` (was `MaxAttempts`), `c.EventStream()` (was
    `c.Events()`), `web.Render` (was `web.View`), `Session.GetString`
    (was `String`), `ai.NewTool` (was `ai.Func`), `cache.Delete` (was
    `Forget`), `schedule.Config.TimeZone` (was `Timezone`);
  - `i18n.MailLocalePreference` and its `PreferredMailLocale()`, as
    `PreferredLocale` and `PreferredTimeZone` (were
    `CommunicationPreference` and `CommunicationLocale()`, still read
    until v0.6); storage backends' `TemporaryURL`, as
    `Disk.TemporaryURL` (was `SignedURL`, still used until v0.6;
    `storagetest.Features.TemporaryURLs`);
  - the admin uses the usual admin-panel words: `Label` on columns, actions,
    filters and links (was `Title`); a resource's `PluralLabel`,
    `Label` and `RecordTitle` (were `Title`, `Singular` and the
    function `Label`).
- `storage.From(ctx)` returns the default disk only; a named one is
  `storage.DiskFrom(ctx, name)` (M8b-5).
- `gcppubsub.Driver` takes its own options (`WithClientOptions`), and
  `s3.Option` no longer exposes the MinIO client's options: no SDK
  types in the drivers' options (M8b-5, D315).
- Commands use singular groups and existing tools' names: `route:list`,
  `plugin:list`, `plugin:env`, `locale:check`, and in the `anetos`
  tool `generate` (was `gen`, which stays as a short form; generated
  files say `Code generated by anetos generate`), `locale:add` (was
  `lang:add`) and `make:admin-resource` (was `make:admin:resource`);
  the other old names run, with a warning, until v0.6. `schedule:run <task>` is `schedule:test
  <task>`. Help texts write `--flag` (M8b-4, D313).
- `anetos key:generate` writes `APP_KEY` into `.env` when it is missing
  or empty (it printed it), refuses a set key unless `--force`, which
  moves the old one to `APP_PREVIOUS_KEYS`, and prints a key with
  `--show` (M8b-4).
- Route names follow the handlers: `make:crud` names `create` and
  `delete` what it named `store` and `destroy`, `make:auth`'s token
  routes are `tokens.create` and `tokens.delete`, and the admin's form,
  save and delete routes are `admin.<resource>.new`, `.create` and
  `.delete` (were `.create`, `.store`, `.destroy`), and its password
  confirmation posts to `admin.confirm.check` (was `.store`). `make:auth`'s group
  of logged-in routes is `loggedIn` in both stacks (was `members` and
  `me`) (M8b-4, D313).
- **BREAKING:** Logging in has one vocabulary, "log in" and "log out" (M8b-3, D312):
  `auth.Auth.Login` asks for the two-factor code of a user who has it
  on (it logged them in without one; `SignIn` did), and a user without a
  password it logs in counts as having confirmed it lately, and
  `LogoutOthers`, `LogoutEverywhere`, `SupportsTwoFactor`,
  `SupportsRemember`, `SupportsLogoutEverywhere`, `WithUser` (and
  `auth.WithUser`, `auth.UserOption`), `ErrNoPendingLogin`,
  `ErrUserNotFound` (its text is `auth: user not found`; other texts say
  log in and impersonate, `auth: not logged in`…),
  `social.NoAccountError` and `anetostest.App.SocialLogin` replace the
  `SignIn`, `SignOut…`, `Can…`, `ActAs`, `ErrNoUser` and
  `ErrNoAccount` names. `make:auth`'s pages and messages, the
  framework's social login messages, the admin ("Impersonate", "Log
  out everywhere", whose action is `logout` and audit action
  `user.logged_out_everywhere`) and the docs say log in; the API
  stack's `SignInResponse` is `LoginResponse`; the locale keys
  `auth.social.sign_in_with`, `auth.errors.sign_in_again` and
  `sign_in_first` are `login_with`, `login_again`, `login_first`. See
  the [upgrade guide](docs/site/upgrade/v0.5.md).
- Settings have one prefix per area and one word per idea (M8b-2,
  D311): `DB_DRIVER`, `DB_NAME`, `DB_USER` (were `DB_CONNECTION`,
  `DB_DATABASE`, `DB_USERNAME`), `DB_MIGRATE_ON_START`,
  `DB_MIGRATE_READINESS`, `DB_SEARCH_LANGUAGE`, `DB_SEARCH_RANKING`,
  `CACHE_DRIVER`, `SESSION_TTL`, `SESSION_MAX_TTL`, `AUTH_REMEMBER_TTL`,
  `QUEUE_POLL_INTERVAL`, `APP_LOCALE_STRATEGY` (was `LOCALE_URL`). The
  former names are
  read, with a warning, until v0.6. The config structs' fields follow
  (`db.Config.Driver`, `Name`, `User`; `cache.Config.Driver`;
  `session.Config.TTL`, `MaxTTL`; `auth.Config.RememberTTL`;
  `queue.Config.PollInterval`; `migrate.Config.OnStart`;
  `i18n.Config.Strategy` and `i18n.StrategyNone`…). See the
  [upgrade guide](docs/site/upgrade/v0.5.md).
- **BREAKING:** Services are built from the app's settings by their package's `New`:
  `cache.New(app)`, `queue.New(app)`, `session.New(app)`… (16 packages)
  instead of `ForApp`; `openapi.ForApp` is `openapi.Register`;
  `db.Connect` and `redis.Connect` keep their names (M8b-1, D310). The
  constructors from explicit parts that were called `New` are renamed:
  `cache.NewWithStore`, `queue.NewWithStore`, `pubsub.NewWithBroker`,
  `mailer.NewWithTransport`, `storage.NewWithDisks`,
  `ai.NewWithProvider`, `events.NewBus`, `schedule.NewScheduler`,
  `i18n.NewTranslator`, `rbac.NewRegistry`, `encryption.NewEncrypter`,
  `auth.NewWithConfig`, `social.NewWithConfig`, `session.NewSession`.
  See the [upgrade guide](docs/site/upgrade/v0.5.md).
- **BREAKING:** A second `New` (or `db.Connect`, `admin.New`) for one app returns an
  error in every package; cache, queue, pub/sub and migrate used to open
  a second store first, and sessions, social login and the database
  replaced the first silently. `encryption.New(app)` returns the same
  encrypter each time (M8b-1, D310).
- From v0.5, an identifier renamed or removed is kept one minor release,
  marked `// Deprecated:` (with `//go:fix inline` where it can be, so
  `go fix ./...` rewrites your calls), then removed; the rule used to
  start at v1.0 (M8a, D309).
- `anetos new --css=none` writes components of plain HTML, without the
  starter theme's class names it used to keep (K1, D293).
- In a project made before v0.5 (without `views/ui`), `make:crud` and
  `make:auth` write `views/ui` first: the starter theme's when
  `public/static/app.css` has its `.card` rules, else the plain one
  (K1, D294). See the [upgrade guide](docs/site/upgrade/v0.5.md).
- The starter theme's `.flash` is neutral; `.flash.success`,
  `.warning`, `.error` (or `.danger`) and `.info` color it (K1, D293).
- `web.PageURL` encodes a colon in the query (`%3A`): a page link of
  `?q=a:b` was read as a URL with a scheme, and templ replaced it with
  `about:invalid` (K1).
- `examples/tutorial` and `examples/tracker` build their pages from
  `views/ui`; the tracker adds its own components (K1, D297), which
  fixed its tabs (the current one wasn't highlighted) and its
  dashboard's token table.
- CI runs each Go release's tests in three parts side by side (CI1,
  D291).
- An Anetos built from this source reports `v0.5.0-dev`, and
  `plugins/postmark` works with Anetos v0.5 too (`Requires`:
  `>= v0.2.0, < v0.6.0`) (after v0.4.0).

### Deprecated
- The names the M8b-5 entry above replaces (`auth.DefaultHomeURL`,
  `mailer.BaseURL`, `mailer.DefaultFrom`, `i18n.WarnMissing`,
  `storage.BaseURL`, `Public`, `SignWith`, `admin.Title`,
  `admin.UserName`, `admin.Field`, `web.TrustedOrigins`,
  `gcs.ClientOptions`, `s3.Transport`, `postmark.BaseURL`,
  `HTTPClient`, `Stream`, `events.BusOption`, `audit.Option`,
  `session.NewContext`, `web.RouteFromContext`, `web.ClientIPFrom`,
  `anetos.Unit`, `UnitFunc`, `App.StartUnit`, `AroundUnits`,
  `HasAroundUnits`, `anetos.Roles`, `Supervisor.Roles`, `db.Untracked`,
  `db.TxWith`, `db.PruneTrashed`, `Page.HasMore`, `UniqueLive`, the rule
  `unique_live`, `pubsub.MaxAttempts`, `Ctx.Events`, `web.View`,
  `Router.HandleStd`, `Session.String`, `ai.Func`, `cache.Forget`,
  `i18n.CommunicationPreference`, `storage.URLSigner`,
  `storagetest.Features.SignedURLs`, the s3 and gcs backends'
  `SignedURL`) and the process types `http`, `workers`, `listeners`.
  Removed in v0.6 (M8b-5).
- `ai.Fake.Embeddings`, `gemini.Options.Config`, and a plugin's
  `Listen` (`ext.HasListeners` is `Listeners`): use the names in the
  entry above. Removed in v0.6 (M8b-5).
- The commands `routes:list`, `plugins:list`, `plugins:env`,
  `lang:check`, `schedule:run <task>`, and the `anetos` tool's
  `lang:add`, `add lang` and `make:admin:resource`: use the names above
  (`gen` stays, a short form of `generate`).
  Removed in v0.6 (M8b-4).
- `auth.Auth`'s `SignIn`, `SignOutOthers`, `SignOutEverywhere`,
  `CanTwoFactor`, `CanRemember`, `CanSignOutEverywhere`, `ActAs`;
  `auth.ActAs`, `auth.ActOption`, `auth.ErrNoPendingSignIn`,
  `auth.ErrNoUser`; `social.ErrNoAccount`;
  `anetostest.App.SocialSignIn`: use the names above. Removed in v0.6
  (M8b-3).
- `i18n.URLNone`, `URLPrefix`, `URLSubdomain`: use `StrategyNone`,
  `StrategyPrefix`, `StrategySubdomain` (M8b-2).
- `ForApp` in every package (`cache.ForApp`… `openapi.ForApp`): use
  `New` (`openapi.Register`); `go fix ./...` rewrites the calls, except
  `auth.ForApp` and `social.ForApp`. Removed in v0.6 (M8b-1).

### Fixed
- From the API review (M8b-5): `queue.CountFailed` and `FindFailed`
  panicked on a queue without a store, and the admin's Jobs page read
  the store of a run-at-once queue whose driver isn't called `sync`;
  `schedule.WithShutdownGrace` took a negative value; the AI
  embeddings tool took a negative limit (every call then failed: it
  now panics at startup); a spent AI budget's message was English in
  `ai.SSE` and a queued reply's `Conversation.Error`; a second
  `openapi.Register` panicked; `cache.Remember` returned a value with
  an encode error; `auth.Config.Validate` listed bad paths in random
  order; `audit.History` gave a cursor to an empty page after a full
  last page; `anetostest.App.Disk` ignored names after the first (now
  a test failure); `session.New`'s logger lacked the `component`
  attribute; the generated settings page checked for a translator
  that is always there.
- `storage.From` panicked on a context holding a nil `*storage.Storage`
  (M8b-5).
- `social.New` without a configured provider returned a service without a
  logger (M8b-1).
- `events.Bus.Close`, when its context ends with listeners still
  running, counts those it cancels before canceling them: a listener
  that returned at once was missed, and the error (and the shutdown
  log) said "0 canceled" (after K2).

### Security
- `golang.org/x/net` v0.60.0 in the driver and example modules
  (GO-2026-6612, GO-2026-6617: HTTP/2), where v0.4.0 had v0.59.0 or
  older. Apps decide the version they build with: run
  `go get golang.org/x/net@v0.60.0` if `go.mod` lists an older one. The
  standard library's fixes (GO-2026-6612, GO-2026-6613, GO-2026-6617
  in `net/http`) come with Go 1.27.2 and 1.26.9: build with those or
  later.

## [0.4.0] - 2026-10-08

The API stack: `anetos new --stack=api`, an app that serves JSON only;
`make:auth` accounts that sign in with API tokens (two-factor codes,
emails linking to the client app, token management); `make:crud` JSON
endpoints with pages, sorting and filters; typed results with the
route's status; an OpenAPI 3.1 description generated from the typed
handlers, served and checked in a test; "Tutorial: build an API" and
`examples/bookmarks`. Upgrading from v0.3: [the upgrade
guide](docs/site/upgrade/v0.4.md).

### Added
- `anetos new --stack=api` writes an app that serves JSON only (AP1,
  D259–D262): no views, templ, static files, sessions or CSRF; routes
  under `/api/v1` in `routes/api.go`, a `GET /api/v1` welcome answered
  by a struct of its own, every error as JSON problem details,
  `HTTP_CORS_ORIGINS` in the settings files, and a test that calls the
  API. Its handlers are typed (`web.H`), so `web/openapi` describes
  them. The database, queue, mail, storage, scheduler, plugins, health
  routes, `doctor`, `anetos build` and deploy files are the web
  stack's. `--stack=web` is the default and writes what it did; `--css`
  is refused with `api`.
- `web.JSONErrors` middleware: the errors of the requests it handles are
  problem details whatever the client accepts (`Accept: */*` or none got
  the HTML page), never a page or a redirect back; under it `WantsJSON`
  is true, so `auth.Require` answers 401 rather than redirecting to the
  login page. Global (`UseGlobal`), it covers unmatched URLs and the
  server's middleware too: `Recover` answers a middleware's panic as
  problem details under it (AP1, D261). `examples/tracker`'s API uses it.
- In an API project (`routes/api.go`, no `routes/web.go`),
  `make:handler` (a typed handler answering a struct) and
  `make:middleware` write for the API; `make:admin` refuses (AP1, D262).
- `make:auth` in an API project writes accounts that sign in with API
  tokens (AP2, D263–D268): `POST /api/v1/register` and `/login` answer
  with a token (with a two-factor challenge and `/login/two-factor`
  for users who have it on), `/logout` revokes it, `/me`, email
  verification and password reset by emails linking to the client app
  (`AUTH_CLIENT_URL`, added to the settings files), `PUT /password`
  (revoking the other tokens), `/tokens` to list, make and revoke
  tokens, and `/two-factor` to turn two-factor sign-in on and off;
  making a token and changing two-factor sign-in take the password,
  and the account's routes need a token with every ability (`*`,
  `auth.RequireAbilities`); responses carrying a token are
  `Cache-Control: no-store`. Typed handlers answering output structs
  (201 on the routes that create, `web.Empty` for the actions), emails
  from an `html/template` file (no templ), tests of every endpoint.
  Guide "Add accounts to an API".
- `auth.Auth.AttemptCredentials`, `AttemptTwoFactorChallenge` and
  `*auth.TwoFactorChallenge`: an API's login, with two-factor codes,
  without a session; `CheckPassword`, the password checked again with
  `ConfirmPassword`'s limits, without a session; `RevokeOtherTokens`;
  `ClientLink` and the `AUTH_CLIENT_URL` setting (`auth.Config.ClientURL`)
  (AP2, D264–D266).
- `web.Route.Status(code)`: the status of a typed handler's result on a
  route (201 for a creation), and `web.Empty`, a result without a body
  (204): typed results say in their signature what a route answers,
  which `web/openapi` reads (AP3, D269); `Route.RouteStatus` reads it
  back. `make:auth`'s API handlers and `examples/notes`,
  `examples/teams` and `examples/validation` use them.
- `make:crud` in an API project writes JSON endpoints under
  `/api/v1/<path>` (AP3, D270–D273): a page of rows (`?page=`,
  `?per_page=` up to 100, `?sort=` from a list of columns with `-` for
  descending, exact filters on string, email, int, bool and date
  fields, where an empty value doesn't filter; so no field may be named
  `page`, `per_page` or `sort`), show, create (201 with `Location`),
  replace (PUT) and delete (204); each row answered as
  `<Model>Response`, an output struct, never the model; the routes
  added to `routes/api.go`'s `api` group; a test.
- `web.RouteInfo.Input`, `Output` and `Status`: `Router.Routes` reports
  a `web.H` route's input and result types and its status, for tools
  that describe the API (AP3, D274).
- `db.MapPage(page, fn)`: a page of rows made a page of responses,
  keeping the counts (AP3, D273).
- Package `web/openapi` (AP4, D275–D280): an OpenAPI 3.1 document of
  an app's typed routes (`web.H`) under a prefix, built from the routes
  when asked: parameters and JSON or multipart bodies as `web.H` binds
  them, with their `validate` rules as JSON Schema (required, bounds,
  `in`, formats, `distinct`); results as `encoding/json` writes them,
  with the route's status; components named after the Go types; errors
  as problem details; security from the routes' middleware
  (`Config.SecuritySchemes` for schemes besides `bearer`; `Config.Servers`).
  `openapi.Spec` returns the document and its warnings;
  `openapi.ForApp` adds the `openapi` command (`--check`, `--out`; it
  needs no database) and serves the document at `Config.Path`;
  `openapi.Check` fails a test when the committed file is out of date
  or a route under the prefix isn't a typed handler. Guide "Describe an
  API with OpenAPI" and the OpenAPI reference.
- `web.Documented(h, web.MiddlewareDoc{…})`: a middleware says what it
  asks of requests (a security scheme and scopes) and the errors it may
  answer; `RouteInfo.Middleware` reports it per route, and
  `RouteInfo.Handler` names a typed handler's function. `auth.Require`
  (a bearer token, 401), `auth.TokenMiddleware` (401), `rbac.Require`
  and `RequireIn` (401, 403) and `ratelimit.Middleware` (429) document
  themselves (AP4, D278).
- An API project (`anetos new --stack=api`) has `openapi.json`, written
  by `go run . openapi` after the install, served at
  `/api/v1/openapi.json`, its config in `routes/api.go`
  (`routes.OpenAPI`) and a test that it's up to date; `make:auth` and
  `make:crud` update it (AP4, D279). `examples/tracker` describes its
  API the same way.
- `auth.RequireAbilities(abilities...)`: middleware letting through
  requests whose token has the abilities (a session's request may do
  anything its user may); 403 for a token without them, 401 for a
  guest. API descriptions list the abilities as the bearer token's
  scopes (AP5, D283).
- "Tutorial: build an API" in getting started, with
  `examples/bookmarks`, the JSON API it builds:
  `anetos new --stack=api`, `make:auth`, `make:crud`, bookmarks that are
  each user's, tokens limited to reading, an action of its own, tests
  and the OpenAPI description; getting started gains the API path; the
  OpenAPI reference (AP5, D281, D282, D284).

### Changed
- **BREAKING:** `web.RouteInfo` has a slice field (`Middleware`), and
  `web.Route` an unexported one, so neither can be compared with `==`
  (AP4, D278). Compare the fields you need:

  ```go
  // before
  routes[0] == web.RouteInfo{Method: "GET", Pattern: "/posts", Name: "posts.index"}
  // after
  routes[0].Method == "GET" && routes[0].Pattern == "/posts" && routes[0].Name == "posts.index"
  ```
- `plugins/postmark` works with Anetos v0.4 too (`Requires`:
  `>= v0.2.0, < v0.5.0`); an Anetos built from this source reports
  `v0.4.0-dev` (AP1).
- `auth.Auth.Require`, `TokenMiddleware`, `rbac.Require`/`RequireIn` and
  `ratelimit.Middleware` return a documented handler (`web.Documented`)
  rather than an `http.HandlerFunc`; they serve the same (AP4, D278).
- `HTTP_CORS_EXPOSE` defaults to
  `X-Request-ID,Location,Retry-After,X-RateLimit-Limit,X-RateLimit-Remaining`
  (was `X-Request-ID`), so browser apps read a creation's `Location` and
  the rate limits (v0.4 exit).
- A JSON body is read into a pooled buffer and decoded with
  `json.Unmarshal`, so a JSON request allocates less (its budget is 7
  allocations, was 9; 4 on Go 1.27) (v0.4 exit).
- `examples/tracker`'s `POST /api/projects/{project}/issues` is a typed
  handler with `Status(201)`, and `GET /api/me` a typed handler, so the
  document describes them (AP4).
- `anetos new` pins templ v0.3.1070 (was v0.3.1020), as the examples
  now use (M10).
- Dependencies updated in the driver and example modules (Dependabot,
  before AP1); the Google API client stays below v0.299.0, which
  requires gRPC 1.84 (GO-2026-6443, no fixed release yet).

### Fixed
- `auth.Auth.Require` sends `WWW-Authenticate: Bearer` with its 401 on
  routes behind `TokenMiddleware` that also have sessions, as it did
  on routes without (AP2, D267).
- `make:crud` refuses field names that would write code that doesn't
  build: two names with the same Go name (`a_1` and `a1`), `id_`, and
  names with a leading, trailing or double `_` (AP3).
- A JSON body's values of the wrong type, and values a field's type
  refuses (a date that isn't one), are each their field's error in the
  400's `errors`, every one of them; a bad date was "The request body
  is not valid JSON." and only the first wrong type was listed (v0.4
  exit).
- `anetostest.New` stops a test when `.env` uses a database server and
  the test settings name no `DB_CONNECTION` (no `.env.testing`, say),
  rather than testing on an in-memory SQLite database (v0.4 exit).

## [0.3.0] - 2026-10-07

Search, AI and the starter experience: full-text search and search by
meaning with hybrid ranking; package `ai` with Anthropic, OpenAI (and
compatible servers) and Gemini, typed tools, agents, stored
conversations, budgets and streaming; roles and permissions;
internationalization; Google Cloud Storage; the audit log and soft
deletes; the admin; account settings; `anetos build`, a Dockerfile and a
systemd unit; the starter theme, `make:crud` and app error pages; the
security review and `doctor`; benchmarks and the performance gate.
Upgrading from v0.2: [the upgrade guide](docs/site/upgrade/v0.3.md).

### Added
- Error pages in the app's layout (M10, D256):
  `Router.ErrorPages` makes the HTML error page an app's component, fed
  a `web.ErrorPage` (status, translated title, the visitor-safe message,
  request ID); JSON clients, form redirects, logging and the debug page
  of a 5xx stay as they were. `anetos new` writes `views/errors.templ`
  and sets it in `routes/web.go`, with a test of the 404 page, and an
  icon (`public/static/favicon.svg`).
- `MIGRATE_ON_RUN=true` runs the pending migrations when the app starts
  with `run` or `serve`, before its components (M5, D255). A SQLite
  project's `Dockerfile` sets it.
- `make:auth` writes `database/factories/users.go`: `factories.Users`,
  verified users whose password is `factories.UserPassword`, for tests
  with `anetostest.ActingAs` (M10, D257).
- `anetos help <command>` shows the command's usage (M10).
- `doctor` warns, in production and staging, about settings still
  holding an example's domain (`example.com`, `.test`): `APP_URL`,
  `MAIL_SMTP_URL`'s server, `MAIL_FROM_ADDRESS` (M7).
- Benchmarks of v0.3 (M6, D251–D253): the page of an app made with
  `anetos new` and `make:auth` and the cost of each of its parts, each
  middleware, a list of 20 rows, and chi, Gin and Echo doing the same
  hello and JSON work; results, method and analysis in
  `docs/benchmarks/v0.3.md`, and the concept page "Performance".
- The performance gate (M6, D251): allocation budgets of requests and
  queries (`bench/budget_test.go`, `make bench-check`, in `make check`
  and every CI run), and on pull requests a comparison with the base
  branch run in turns on one runner (the `Benchmarks` workflow,
  `scripts/bench-compare.sh`, `bench/cmd/benchcmp`, `make
  bench-compare`), failing on more allocations or a median over 20%
  slower in every sample; the label `benchmark-ok` accepts one.
- `doctor`, a command of every app (M7, D245): runs the checks of the
  app's settings and prints problems, warnings and notes; exit 1 on a
  problem (`--strict`: on a warning). Features add their checks as they
  are set up: `APP_*` (key, URL, debug), `db.Connect` (TLS of a remote
  database, the query log), `migrate.ForApp` (pending migrations, after
  booting), `session.ForApp` (`SESSION_SECURE`, `SameSite`, domain),
  `web.NewServer` (trusted proxies, CORS, limits), `mailer.ForApp`,
  `cache.ForApp`, `queue.ForApp`. `app.AddCheck(anetos.Check{…})` adds
  an app's or a plugin's; `anetos.Finding`, `Note`, `Warning`,
  `Problem`; `Environment.Deployed()`; `db.Driver.InspectURL` reads a
  `DB_URL`'s host and TLS mode (PostgreSQL and MySQL drivers).
  **BREAKING:** an app that adds its own `doctor` command now fails at
  start ("registered twice"): rename it.
- `anetos doctor [--strict] [--vuln]` (M7, D245): checks `.env`'s
  permissions and that git tracks no file of secrets, runs
  `govulncheck` with `--vuln`, then builds the app and runs its
  `doctor`.
- `DB_TLS` (`verify`, `skip-verify`, `none`) and `DB_TLS_CA` (which
  means `verify`, also through a tunnel on localhost) for connections
  built from `DB_HOST` (M7, D246).
- `Column.Contains(s)`, `Column.StartsWith(s)` and `db.EscapeLike(s)`:
  `LIKE` conditions with the user's `%` and `_` taken literally (M7).
- `anetos dev --host=<name>`: another host name the dev server answers
  (M7, D247); `anetos add --yes` (M7, D249).
- `SECURITY.md` (how to report a vulnerability, supported versions),
  the framework's security review in `docs/security/checklist.md`, the
  guide "Secure your app", and Dependabot for the CI's actions and the
  modules' dependencies (M7, D249).
- A starter theme (M10, D240): `anetos new` writes
  `public/static/app.css`, plain CSS with no build step, light and dark,
  styling plain HTML and a few classes (layout, cards, fields, buttons,
  tables, badges, flash messages, pagination); the layout has a header
  with the app's nav. `anetos new --css=none` writes an almost empty
  stylesheet instead. Guide "Style your app".
- `anetos make:crud <Model> <field:type>...` (M10, D241): a model, its
  migration, handlers to list (with pages), show, create, edit and delete
  rows, a form with validation, templ views in the theme, routes, the
  pages' English text and a test; the routes join `routes/web.go`'s page
  group and the layout's nav links to the list. Types `string`, `text`,
  `email`, `int`, `float`, `bool`, `date`, with `:optional` and
  `:unique`.
- `session.Manager.Use(mw...)`: middleware that run inside the session
  middleware on every route that has it (M10, D238).
- `web.RouteIs(ctx, names...)`: whether the request's route has one of
  the names (`"issues.*"` for a prefix), for current-page links (M10,
  D239).
- Docs: getting started rewritten in the order of a first project
  (install, editor, database, a project, its structure, `make:crud`,
  `make:auth`, test and build); the docs site groups each section's
  pages in the sidebar, from the pages' `group` and `weight` front
  matter, which `make docs-check` checks (M2, D242).
- `auth.DefaultHomeURL(path)`, an option of `auth.ForApp` (which now
  takes options): `AUTH_HOME_URL`'s default, the page signing in leads
  to when there's no page the user asked for (M10, D237).
- The tutorial, "Build an issue tracker" (M2, D234): seven parts, from
  `anetos new` to deploying, in `docs/site/getting-started/tutorial`;
  its code is `examples/tutorial`.
- `examples/tracker`, the reference app (M3, D234): an issue tracker
  with projects and roles, labels, comments with htmx, files, history,
  search, emails from queue jobs, a weekday digest, an admin and a JSON
  API, tested on every database.
- `anetostest.ActingAs(app, u)` signs a user in for the requests that
  follow (dropping an earlier user's remember-me cookie), and
  `auth.Auth.LoginSession(s, u)` writes a signed-in session without a
  request; `auth.Auth.RememberCookie` names the remember-me cookie (M3,
  D235).
- `anetos build` (M5, D229): the production build, with `templ
  generate` and `anetos gen` first, then a static binary
  (`CGO_ENABLED=0`, `-trimpath`, `-ldflags="-s -w"`) at
  `bin/<module name>`; `--target=os/arch` for another system,
  `--version` for builds without the git repository, `--cgo`, `-o`, and
  `go build` flags after `--`.
- `anetos new` writes a `Dockerfile` (built in the Go image, run on
  distroless as a non-root user, `/data` for files and SQLite, a health
  check), `.dockerignore`, a systemd unit (`deploy/<name>.service`) and
  `deploy/production.env.example` (M5, D230). Its `main.go` prints the
  version before `setup`, so `version` needs no settings.
- The `version` command in every app (`anetos.VersionText`: the app's
  version, commit, Anetos and Go versions) and `health:check` from
  `web.NewServer` (asks the running server for `/health/ready`), for
  container health checks (M5, D231). **BREAKING:** an app that adds
  its own `version` or `health:check` command now fails at start
  ("registered twice"): rename it, or drop it for the built-in one.
- `supervisor.Supervisor.Declare`: roles known before a component has
  them. `schedule.ForApp` declares `scheduler` and `pubsub.ForApp`
  `listeners`, so `run --only=workers,scheduler` works in an app without
  tasks yet (M5, D233).
- Guide "Deploy": systemd, Docker and Compose, Fly.io, Render, HTTPS,
  splitting roles (M5).
- Module `anetos.dev/anetos/admin`: an admin interface. `admin.New(app,
  a)` for the users of an `auth.Auth[U]`, `admin.Add` with an
  `admin.Resource[T, F]` per model (list columns with sorting, search,
  filters, pages and a scope; a record's page; forms from a form struct
  `F`, rendered from its types and `admin` tags and validated by its
  `validate` tags, applied with `Edit` and `Apply`; choices from the
  database; actions and bulk actions; a trash for soft-deleted models),
  `Panel.Mount` under `ADMIN_PATH` or at `ADMIN_HOST`. Only users with
  `admin.access` get in; each resource has `admin.<name>.view`, `.create`,
  `.update` and `.delete` permissions (`admin.PermissionsOf`). Pages are
  embedded `html/template` with htmx and their own stylesheet, under a
  strict CSP. `anetos make:admin` and `anetos make:admin:resource
  <Model>`; guide "Add an admin panel", `examples/admin` (AD1a, D211–D214).
- An account settings page from `anetos make:auth` (AC1, D227):
  `/settings` (`AUTH_SETTINGS_URL`) for the name, the password, the
  language and time zone, the email address (the new one confirmed by a
  link to it; the old one told, with a link that undoes the change and
  secures the account; `Accounts.AllowEmailChange`, on) and
  deleting the account (`Accounts.AllowAccountDeletion`, off); columns
  `pending_email`, `locale` and `time_zone`, and `User.PreferredLocale`
  and `PreferredTimeZone`. The admin links the user's name to it.
- `auth.Auth.ChangePassword`: the current password checked, the user's
  other sessions and remember-me cookies ended; `auth.Auth.SignOutOthers`
  (AC1, D228).
- `web.Ctx.ForgetLocale`: back to the user's or browser's language (AC1).
- `auth.Auth.EmailRevertToken` and `CheckEmailRevertToken`, for the link
  that undoes a change of email address (`AUTH_REVERT_TTL`) (AC1).
- `i18n.TimeZones`: the time zones to choose from, from the IANA
  database's `zone.tab` (AC1, D228).
- Two-factor sign-in in package `auth` (AD2b, D224): TOTP codes from an
  authenticator app and recovery codes, the state stored encrypted with
  `APP_KEY` through `Users.TwoFactor` and `SetTwoFactor`;
  `StartTwoFactor`, `StartedTwoFactor`, `ConfirmTwoFactor`,
  `NewRecoveryCodes`, `DisableTwoFactor`, `TwoFactor`; `Attempt` and the
  new `SignIn` return `ErrTwoFactorRequired` for users who have it on,
  and `AttemptTwoFactor` finishes the sign-in (`AUTH_CHALLENGE_URL`,
  `AUTH_TWO_FACTOR_URL`); `auth.TwoFactorCode` for tests. Social login
  asks for the code too. Guide "Two-factor sign-in and password
  confirmation", `examples/auth`.
- Password confirmation (AD2b, D225): `Auth.ConfirmPassword`,
  `PasswordConfirmed` and the `RequireConfirmed` middleware
  (`AUTH_CONFIRM_URL`, `AUTH_CONFIRM_TTL`).
- Package `qr`: QR codes as SVG (AD2b, D226).
- The admin's protections (AD2b, D225, D226): the password asked again
  before dangerous actions (`ADMIN_CONFIRM`, default on),
  `ADMIN_TWO_FACTOR=required`, `ADMIN_ALLOW_IPS`; a user's page shows
  their two-factor sign-in, which can be turned off for them.
- `anetos make:auth` adds two-factor sign-in (the code after the
  password, a page to turn it on with a QR code and off, recovery
  codes) and the password confirmation page; a `two_factor` column in
  the users table (AD2b). Apps made before add the column and the two
  `Users` functions by hand.
- The admin's dashboard and operations (AD2a, D221–D223): widgets on its
  first page (`Panel.Dashboard`, `admin.Widget` with figures, a bar chart
  as SVG, a table, any component and a link; built in `admin.SignUps`,
  `admin.QueueHealth`, `admin.AIUsage`, `admin.RecentActivity`); the
  activity pages over the audit log, filtered, with an entry's changes
  field by field and a record's history on its page (`admin.Activity`);
  failed jobs to retry or forget (`admin.Jobs`); scheduled tasks with
  their next and last run, run now in the background (`admin.Schedule`).
  `make:admin` adds them as the app has a queue, a scheduler, an audit
  log and AI usage.
- `schedule`: each task's last run is kept in the cache
  (`Scheduler.LastRun`, `schedule.Run`) (AD2a, D223).
- `audit.Tracked(ctx, table)` (AD2a).
- `queue.CountFailed` and `queue.FindFailed`, with the optional store
  interfaces `queue.FailedCounter` and `queue.FailedFinder`, implemented
  by the memory, database and Redis stores; `queuetest` checks them
  (AD2a).
- The admin's users and roles (AD1b, D215–D220): `admin.Users` adds the
  app's users with their accounts managed on their pages (disable and
  enable, verification and reset emails, sign out everywhere, API tokens,
  roles and permissions by scope, acting as the user with a banner,
  `admin.Banner`), only by those with every permission the user has;
  `admin.Roles` lists the roles and manages those stored in the database;
  `admin.UserName`; `admin.AssignRoles`. Every step is recorded in the
  audit log. `make:admin` writes `app/admin/users.go`, adds the roles,
  and puts the banner in `views/layout.templ`.
- `auth`: disabled accounts (`Users.Disabled`, `auth.ErrDisabled`),
  signing out everywhere (`Users.SessionKey`, `SetSessionKey`,
  `Auth.SignOutEverywhere`), acting as another user
  (`Auth.Impersonate`, `StopImpersonating`, `auth.Impersonator`,
  `auth.ErrNotImpersonating`) (AD1b, D215–D217).
- `rbac`: `AuthorizeOver` (may the signed-in user manage this user),
  `GivenTo`, `RoleCounts`, `Holders` (AD1b, D218).
- `audit`: entries name the user an actor was acting as (`ActingAs`, the
  `acting_as` column, added by a new migration); `audit.Enabled`;
  `session_key` columns are redacted by default (AD1b, D217).
- `make:auth`: the users table has `disabled_at` and `session_key`, and
  `models.Users` reads them; signing in to a disabled account says so;
  `handlers.SendVerification` and `handlers.SendPasswordReset` are
  exported for the admin (AD1b, D220).
- `web.Router.Host(host)`: routes for one host, with absolute URLs;
  `RouteInfo.Host` (AD1, D214).
- `rbac.Registry.Declare`: permissions declared by packages at setup
  (AD1, D213).
- `db.SoftDeleting[T]()` reports whether a model embeds `db.SoftDeletes`
  (AD1).
- Package `audit`: an audit log of the models an app tracks
  (`audit.ForApp`, `audit.Track[T]` with `Except`, `Redact`, `Reveal`):
  who created, changed (the columns that changed, from what to what),
  soft-deleted, restored and permanently deleted each row, in which
  request, job, task or command, written in the change's transaction;
  bulk writes as one entry each (`audit_bulk`) with every row's key
  (`audit_bulk_items`); `audit.Record` for the app's own events,
  `audit.History` for a row's events, `audit.WithActor`, `audit.Prune`
  and `audit:prune` (`AUDIT_RETENTION_DAYS`), `audit.Anonymize` and
  `audit:anonymize` for erasure requests; client IPs only if `AUDIT_IP`
  says so. Guide "Keep an audit log", concept "The audit log",
  `examples/audit` (AU1, D202–D206).
- Watched writes in `db`: `DB.Watch(table, watcher, bulkValues)` tells a
  `db.Watcher` about every write to a table, in its transaction, with the
  values before and after (`db.Write`, `db.Bulk`); `db.KeyOf` (AU1,
  D203, D204).
- Soft deletes: `migrate.Table.UniqueLive` and `Column.UniqueLive`, unique
  indexes over the rows that aren't deleted (PostgreSQL and SQLite), and
  the validation rule `unique_live`; `db.PruneTrashed[T]`,
  `db.PruneAllTrashed` and the `db:prune-trashed` command delete rows
  soft-deleted longer ago than a model allows (AU1, D208, D209).
- Carriers: `anetos.Carrier` and `App.AddCarrier` move a value from the
  context of the code that dispatches a queue job or emits an event to an
  async listener into the job's or listener's (`App.Carried`,
  `App.WithCarried`); `web.ClientIPFrom(ctx)` (AU1, D207).
- Module `drivers/gcs`: Google Cloud Storage disks (`gcs.Driver()`,
  `STORAGE_DRIVER=gcs`, `STORAGE_GCS_*`), with Application Default
  Credentials and V4 signed temporary URLs (G1, D199). The storage
  package's error for a driver that wasn't passed to `storage.ForApp`
  names the driver's module; a `File`'s `Info().Size` may be -1 (unknown
  before reading), and `Disk.Serve` then sends no Content-Length.
- Formatting in the user's language: `i18n.Number`, `Fixed`, `Percent`,
  `Currency` (CLDR data from `golang.org/x/text`; the language's digits,
  or the catalog's `format.numbering`), `i18n.Date`, `Time`, `DateTime`
  and `Format` (CLDR patterns and month and day names from the catalogs'
  `format` section, times in the context's zone, `anetos.Date` as it
  is, pointers to either; styles `Short`, `Medium`, `Long`, `Full`),
  `i18n.Ago`, `Duration` and `DurationUp` (`relative.*` keys). Formats
  come from the locale's catalogs or English, never from a fallback in
  another language. Reference "Formats in catalogs", guide "Numbers,
  dates and languages" (I1c, D193, D196).
- `i18n.Dir` and `DirOf` (`rtl` for right-to-left scripts),
  `i18n.LanguageName` (`format.language`), `i18n.LocalNumber`;
  `web.Alternates` for `hreflang` links with `LOCALE_URL=prefix` or
  `subdomain`; error pages and `anetos new`'s layout set `<html dir>`,
  and the layout adds the `hreflang` links (I1c, D198).
- `anetos lang:add <locale>…` (alias `anetos add lang`): copies the
  framework's translations (`framework.yaml`, and `auth.yaml` for
  `make:auth`'s pages) from the module `anetos.dev/locales` (bn, es, fr)
  into `locales/<locale>/`, leaving out keys the app's catalogs for the
  locale define (I1c, D197).
- `lang:check` compares the placeholders of the framework's messages a
  locale translates with the English ones, reports lists of month and
  day names of the wrong length, and notes keys neither the fallback
  locale nor the framework has (a misspelling) and plural forms a
  language never uses (I1c).
- Package `i18n`: translations in YAML catalogs (a file or a folder per
  locale, nested keys, `{name}` placeholders, CLDR plural forms), loaded
  by `i18n.ForApp(app, fsys)` with `APP_LOCALE`, `APP_FALLBACK_LOCALE`,
  `APP_LOCALES` and `LOCALE_URL`; `i18n.T`, `i18n.Plural`, `Lookup`, `Has`;
  lookup through the locale's parents, the fallback locale and the
  framework's English catalog; missing keys logged in development;
  `lang:check`, `Translator.Check`. Guide "Translations", concept
  "Internationalization", `examples/i18n` (I1b, D189–D195).
- The request's locale, resolved on first use: with `LOCALE_URL=prefix`
  or `subdomain`, the URL's (pages without one redirect to the visitor's
  locale); with `none`, the `locale` cookie, the session, the signed-in
  user's preference, `Accept-Language` (`?locale=` on pages switches;
  `Vary: Accept-Language, Cookie`); `c.SetLocale`, `web.LocaleURL`,
  `web.LocalePath`, `web.ErrUnsupportedLocale`; route URLs keep the
  locale. Locales match exactly, by parent, or a close regional variant
  (I1b, D190).
- Users' preferences: `i18n.LocalePreference`, `CommunicationPreference`,
  `TimeZonePreference`; `i18n.ForUser` for mail; `i18n.TimeZone`,
  `WithLocale`, `WithTimeZone`, `WithResolver`, `SetCurrentUser`
  (`auth.ForApp` calls it), `Preferences`. Queue jobs run in the locale
  and time zone of the context that dispatched them (I1b, D191).
- `web.HTTPError.Key` and `Args`: a catalog message shown to clients in
  their language (I1b, D192).
- `anetos.Date`, a calendar date without time or zone, for `DATE` columns,
  forms (`<input type="date">`) and JSON; `NewDate`, `DateOf`, `Today`,
  `ParseDate`; the date rules (`after`, `before`…) compare dates, `now`
  being today in the app's zone. Guide "Times and dates" (I1a, D187).
- `APP_TIMEZONE` (default `UTC`), the app's zone; `App.Location`,
  `anetos.Location`. The time zone database is built in (`time/tzdata`)
  (I1a, D188).
- `DB.CheckTimeZone`, `DB_ALLOW_LOCAL_TIMEZONE` (`db.WithLocalTimeZone`),
  `dbtest.RunLocalTimeZone` (I1a, D186).
- Full-text search: `q.Search(text)` keeps the rows matching every word
  (as prefixes) of text in a search index's columns and orders them by
  relevance, with `Where`, soft deletes, `Paginate`, `Count` and the
  aggregates; `t.SearchIndex(cols...)` and `t.DropSearchIndex()` in
  migrations build each database's own index (PostgreSQL `tsvector` + GIN,
  MySQL/MariaDB `FULLTEXT`, SQLite FTS5 kept in sync by triggers), with
  column weights, recorded in the `search_indexes` table
  (`db.SearchIndexes`); `s.Drop` removes it with the table (S1, design
  §10.5, D154, D160, D162).
- `SEARCH_LANGUAGE` (`simple`, the default, or a language: `english` on
  PostgreSQL and SQLite, any text search configuration on PostgreSQL) and
  `SEARCH_RANKING` (`default` or `bm25`: SQLite's FTS5, PostgreSQL 17+ with
  pg_textsearch); the `search:reindex` command rebuilds indexes for them
  (S1, D155, D160).
- Database capabilities checked when the app boots: `db.Capability`
  (`db.FullText`, `db.BM25`), `d.Supports`, `d.Require(feature, caps...)`,
  `d.Check` and `d.CheckSearch`; `db.Connect` refuses to start when the
  database can't serve the `SEARCH_*` settings or a requirement, or when a
  search index was built for other settings, naming the setting, the
  database and the way out (S1, D153).
- `cmd.Command.ChangesSchema`, and `cmd.WithCommand`/`cmd.Running` to know
  at boot which command runs: the migration commands and `search:reindex`
  run even when the search indexes are out of date (S1, D162).
- `anetos new` writes `SEARCH_LANGUAGE` and `SEARCH_RANKING` to `.env` and
  `.env.example`, with what the chosen database supports (S1).
- `examples/forms` has a search box; guide "Add full-text search",
  references for the migration methods, the query builder, the settings
  and the command (S1).
- AI (`ai` package): `ai.Generate` (text), `ai.GenerateObject[T]` (an
  answer decoded into a struct and checked with its `validate` tags,
  retried once with the problems, else an `*ai.OutputError`, 502) and
  `ai.Stream` (an iterator of events), with options (`System`, `Model`,
  `MaxTokens`, `Temperature`, `Timeout`, `Messages`, `Tools`,
  `MaxSteps`, `ProviderOptions`, `Using`); every call returns an
  `*ai.Result` with the steps, their total usage and the conversation,
  which marshals to JSON (A1, design §14.4, D156, D157, D163).
- AI tools: `ai.Func(name, description, fn)` with a typed input whose
  JSON schema comes from its json, description and validate tags
  (`ai.SchemaFor[T]`), validated before fn runs; tools run with the
  caller's context, as the current user; a tool error with a 4xx status
  is told to the model as a web client would see it, others stop the
  call; `ai.Agent` bundles instructions, tools and options (A1, D157,
  D164).
- `ai.ForApp(app, drivers...)` with `AI_PROVIDER`, `AI_MODEL`,
  `AI_MAX_TOKENS` and `AI_TIMEOUT`; the `ai.Provider` contract for driver
  modules, `Request.Options`, `Response.Raw` and `Client.Provider()` for
  what it doesn't cover; each model request is logged with its tokens
  (never its content), and each tool call is a unit of work (kind
  `tool`) (A1, D156, D165).
- `ai.Fake` (`AI_PROVIDER=fake`) with scripted replies (`ai.FakeText`,
  `FakeObject`, `FakeToolCall`, `FakeError`); `anetostest` forces it, and
  `anetostest.FakeAI(replies...)`, `app.AI()`, `app.AssertPrompted` and
  `app.AssertNotPrompted` test what the app asks a model (A1, D158,
  D165).
- `examples/ai`, a support desk API with a typed summary, an agent with
  a tool over the customer's orders and a streamed answer; guide "Add AI
  to your app", concept and reference pages (A1).
- `web.HTTPError.ClientMessage()` and `ClientFields()`: the message and
  field messages clients see (A1).
- AI providers, each a driver module on the provider's official SDK:
  `drivers/anthropic` (`AI_PROVIDER=anthropic`, `ANTHROPIC_API_KEY`),
  `drivers/openai` (`openai`, `OPENAI_API_KEY`; and `openai-compatible`
  for Ollama, vLLM, LM Studio, OpenRouter, Groq…:
  `OPENAI_COMPATIBLE_URL`, `OPENAI_COMPATIBLE_KEY`) and `drivers/gemini`
  (`gemini`, `GEMINI_API_KEY`), with text, streaming, tools, structured
  output and usage; `Options` for thinking budgets and reasoning effort,
  and a hook to the SDK's request parameters; `AI_MODEL` is required
  (A2, design §14.4, D166–D168).
- `ai.Reasoning`, the reasoning a model needs back after tool calls
  (Claude's thinking, Gemini's thought signatures), kept in
  conversations (A2, D166).
- `Schema.Map(ai.SchemaOptions{…})` and `ai.ConstraintKeywords`, to adapt
  a schema to a provider's JSON Schema dialect (A2, D167).
- `ai/aitest`, the providers' conformance suite on recorded HTTP
  exchanges, with record, live and update modes (A2, D168).

- Roles and permissions (`auth/rbac` package): permissions declared in
  code as `rbac.Permission` constants, roles of them (`rbac.Role`, super
  roles) checked by `rbac.ForApp`; users get roles and single permissions
  globally or in a scope such as a team (`rbac.ScopeOf("team", id)`),
  stored in `rbac_grants` (`rbac.Migrations`): `Assign`, `Unassign`,
  `Sync`, `Grant`, `Revoke`, `RemoveUser`, `RemoveScope`, `Assignments`,
  `UsersWith`. A global grant applies in every scope (R1, design §15,
  D169, D170).
- Checks of the signed-in user: `rbac.Authorize`/`AuthorizeIn` (401, 403),
  `Can`/`CanIn`, `HasRole`/`HasRoleIn`, `Require`/`RequireIn` middleware
  with `PathScope`, `rbac.Current` and `rbac.Of` (`*rbac.Grants`: roles,
  permissions and scopes of a user). Grants are read in one query per user
  per unit of work; a token-authenticated request may use only the
  permissions among its abilities; checking an undeclared permission is an
  error (R1, D171, D172, D174).
- `rbac.AuthorizeRole`: a user may give a role only if they have its
  permissions in the scope; `rbac.AuthorizeRolesOf`: and change or take
  away a user's roles only if they could give them (R1, D173).
- Roles of the database, which administrators add from the declared
  permissions: `rbac.CreateRole`, `UpdateRole`, `DeleteRole`, `Roles`,
  `FindRole` (R1, D169).
- `rbac:roles`, `rbac:user`, `rbac:assign` and `rbac:unassign` commands
  (R1).
- `auth.CurrentID(ctx)`: the signed-in user's `AuthID`, for code that
  works with any user type (R1).
- `examples/teams`: a JSON API with team roles, global roles, roles
  administrators add and API tokens; guide "Roles and permissions", a
  concept page, and the reference (R1).

- AI conversations stored in the database (`ai.Migrations`:
  `ai_conversations`, `ai_messages`): `ai.StartConversation`,
  `FindConversation` (the user's only), `Conversations`; `conv.Prompt`,
  `Stream`, `Add`, `Reply`, `StreamReply`, `Messages`, `Delete`. A call
  stores its messages once it succeeds, or refuses with
  `ai.ErrConversationChanged` (409) if another call added to the
  conversation (A3, design §14.4, D175).
- AI usage and budgets: `client.TrackUsage(ai.UsageConfig{Prices,
  Budget})` records every model response in `ai_usage` (`ai.UsageRecord`)
  with its cost, and refuses calls over a user's `ai.Budget` (tokens or
  cost per period) with an `*ai.BudgetError` (429); streams stopped
  partway count with an estimate; `ai.ForUser`,
  `ai.Price`, `ai.TotalUsage` (A3, D176).
- Queued replies: `ai.QueueAgents(app, agents...)` and
  `conv.QueueReply(ctx, agent)`, answered by a queue job as the
  conversation's user, with the conversation's `Status` and `Error` to
  poll (A3, D177).
- `auth.ActAs(ctx, userID, opts...)` and `a.ActAs`: a context signed in
  as a user, for jobs and commands working for them, with
  `auth.WithAbilities` for the limits of an API token (A3, D177).
- `AI_QUEUE_TIMEOUT` (default 15m) bounds a queued reply (A3, D177).
- Server-sent events: `c.Events()` (`*web.EventStream`: `Send`,
  `Comment`), without the request's or the server's write timeout;
  `web.WithoutTimeout(ctx)` for other streams; `ai.SSE(c, events)` sends a
  streamed answer as `text`, `tool`, `error` and `done` events for htmx.
  The htmx SSE extension is bundled in `view/htmx`
  (`htmx-ext-sse.min.js`, `htmx.SSEVersion`) (A3, D178).
- `ratelimit.AllowN`, counting an amount at once (A3, D176).
- `anetos make:agent <Name>` writes an AI agent with a typed tool to
  `app/agents` (A3, D179).
- `examples/assistant`: a help center whose assistant searches and reads
  its articles, with stored conversations, streamed answers, background
  replies and a daily budget; guide "Build an AI assistant" (A3).
- Vector search: `q.Similar(model, v)` orders records by their nearest
  chunk of an embedding model, and `q.Hybrid(text, model, v)` merges that
  with full-text search by reciprocal rank fusion; both combine with
  `Where`, scopes, `Count` and `Paginate`. `db.Vector`,
  `db.CosineDistance`, `db.Chunks`, `db.ReplaceChunks`,
  `db.NearestChunks`, `db.PruneChunks`, `db.RecordID`, `db.TableOf`, `db.EmbeddingsTable`,
  `q.WhereKeys`; the `db.VectorSearch` capability and
  `d.CheckCapabilities` (PostgreSQL with pgvector, MariaDB 11.7+,
  SQLite; refused on MySQL Community) (S2, design §10.5, D159, D182).
- Migrations: `t.Vector(name, dims)` and `s.CreateEmbeddings(table,
  dims)`/`s.DropEmbeddings(table)`, the companion table of a model's
  chunks with a vector index (HNSW on PostgreSQL, MariaDB's vector
  index) (S2, D161, D183).
- Embeddings in package `ai`: `ai.Embed`, `ai.EmbedQuery`, the optional
  `ai.Embedder` contract, `AI_EMBEDDING_PROVIDER` and
  `AI_EMBEDDING_MODEL`, `Client.EmbeddingModel`, `Client.SetEmbedder`;
  usage recorded and budgets enforced; the fake embeds by words, and
  `Fake.Embeddings` lists its requests (S2, D180).
- `ai.EmbeddingsFor` keeps a model's embeddings: `Sync` (queue jobs of
  a hundred records after the commit), `SyncNow`, `SyncAll` and the
  `ai:embed` command re-embed only changed chunks (`FixedSize` for models
  that make one size of vector); `Search` (hybrid with a search index)
  returns passages, and `Tool` gives agents the search, under the
  config's `Scope` (S2, D181, D184). With `db.Connect`, the app refuses
  to boot when its database can't search vectors (MySQL, MariaDB before
  11.7, PostgreSQL without pgvector), saying why (D258).
- `aitest.Config.EmbeddingModel` runs an `Embed` conformance test (S2).
- `examples/assistant` searches its articles by meaning and words; guide
  "Search by meaning" (S2). It runs on SQLite, PostgreSQL with pgvector
  and MariaDB 11.7+, and CI runs it and `examples/tracker` on
  PostgreSQL (with pgvector, which the driver's conformance suite now
  uses too) and the tracker on MySQL (A3).

### Changed
- With `migrate.ForApp`, the server isn't ready (`/health/ready`
  answers 503, `health:check` exits 1) while the database has migrations
  the app hasn't run, and logs which (M5, D255); `MIGRATE_READINESS=false`
  turns it off. See the upgrade guide.
- Boot errors name the database's provider `db.Connect(<driver>)`,
  without a memory address that changed on every run (S1).
- The deploy guide's container migration mounts the data volume (it
  migrated a throwaway SQLite database); the search guide shows a search
  box for `make:crud`'s pages in the starter theme, and the clean-up of a
  MySQL search test; members-only pages explain the test's sign-in (M5,
  M10).
- `make:auth`'s forms mark invalid fields (`aria-invalid`) as
  `make:crud`'s do, and its `SOCIAL_*` settings go to
  `deploy/production.env.example` too (M10).
- The version of a development build is `v0.3.0-dev` (it said
  `v0.2.0-dev`).
- Faster requests (M6, D252): a signed-in page 13–15% faster with about
  a fifth fewer allocations. `RequestIDs`, `RealIP` and the locale
  middleware keep their results in the router's request state instead
  of a context value each (a sub-request served through the router
  again gets a state of its own); request IDs come from `math/rand/v2`
  (the same format; they were never secrets); a session notes its changes
  rather than encoding itself twice per request to compare (storing a
  value it already holds still writes nothing); `encryption` caches the
  keys of the last 1024 to 2048 messages it sealed or opened; the row scanner
  reuses its scanners, so `Query.Get` allocates no more than a
  hand-written scan.
- `make:auth`'s pages use the starter theme (a card for the forms,
  cards on the dashboard and settings), and it adds `AccountMenu` to the
  layout's header (log in and register, or the user's name, settings and
  logout); `setupAuth` calls `sessions.Use(a.Middleware)` so every page
  knows the signed-in user (M10, D238).
- `make:auth`'s handlers send users to `AUTH_HOME_URL` after logging
  in, registering, the two-factor code and confirming the password (they
  went to `/dashboard` whatever the setting); `setupAuth` gives
  `/dashboard` as the default with `auth.DefaultHomeURL`, so a new app
  behaves as before until the setting or the default changes (M10,
  D237).
- `lang:check` treats a key the code completes at run time
  (`i18n.T(ctx, "issues.status."+s)`) as a prefix some catalog key must
  start with, instead of reporting it missing (M3, D236).
- `make:admin:resource` keeps the standard library's imports in their
  own group, and writes "an" before a vowel (M3).
- `storage.Disk.Serve` keeps an `attachment` Content-Disposition the
  handler set, with the uploaded file's name, for files a browser would
  run (it used to replace it with the stored name) (M3).
- `lang:check` matches key prefixes against the framework's messages
  too (`"validation."+rule`) (M3).
- Fixed: `web.Ctx.SetLocale` raced with database drivers that watch the
  request's context from goroutines of their own (SQLite's interrupt
  watcher): the request's context is now replaced atomically, as
  `Ctx.Events` already did, and error pages after `SetLocale` use the new
  locale (M3).
- Password-reset tokens stop working when the user's session key changes
  (signed out everywhere, or elsewhere), as well as when the password
  does (AC1).
- `auth/social`'s callback signs in with `Auth.SignIn`: users with
  two-factor sign-in on are sent to `AUTH_CHALLENGE_URL` for their code
  (AD2b).
- The admin asks for the user's password again before dangerous actions
  (`ADMIN_CONFIRM=false` turns it off) (AD2b).
- Writes to a table watched with `db.DB.Watch` (the audit log) run in a
  transaction, a savepoint inside an open one, so model hooks run inside
  it; on MySQL, `CreateMany` on such a table inserts rows one by one so
  their keys are known (AU1, D203, D204).
- `i18n.Plural` formats `{count}` for the locale (`1,234 posts`;
  Bangla and Arabic digits for `bn` and `ar`), and the numbers in size
  rules' validation messages (`min`, `max`, `size`, `between`…) follow
  the locale's digits and decimal separator (not grouped); the AI budget
  message's wait is in the user's language, rounded up
  (`i18n.DurationUp`: 89 minutes is "2 hours", was "89 minutes") (I1c,
  D196).
- The framework's messages come from the i18n catalogs, in the request's
  language: validation messages and labels (`validation.*`), error page
  titles and texts (`http.*`, `<html lang>`), CSRF, sign-in and AI budget
  messages (I1b, D192).
- **BREAKING:** values that can't be converted while binding report the
  catalog's `binding.<kind>` message. Before: `"page": "invalid integer
  \"x\""`, `"draft": "must be a boolean"`. After: `"page": "must be an
  integer"`, `"draft": "must be true or false"` (I1b).
- `anetos new` writes `locales/` (`locales.go`, `en/app.yaml`) and calls
  `i18n.ForApp`; its pages take their text from the catalog. `make:auth`
  writes `locales/en/auth.yaml`, sends its emails with `i18n.ForUser`, and
  needs the `locales` folder. `anetos dev` rebuilds when a catalog
  changes (I1b).
- `go.yaml.in/yaml/v3` and `golang.org/x/text` are dependencies of the core
  module (I1b, D195).
- **BREAKING:** an app whose `DB_URL` sets a session time zone other than
  UTC refuses to start, and so do its commands. Before:
  `DB_URL=postgres://…/app?timezone=Asia/Dhaka` started. After: remove
  `timezone=`/`time_zone=`, or set `DB_ALLOW_LOCAL_TIMEZONE=true` to keep
  it ([upgrade guide](docs/site/upgrade/v0.3.md)) (I1a, D186).
- Importing Anetos sets the process's local zone (`time.Local`) to
  `APP_TIMEZONE` from the environment, UTC when unset, and the first app
  to its configured zone; `TZ` is ignored. `time.Now()` and log times on
  a machine in another zone change accordingly (I1a, D188).
- `anetos.Now` and `App.Now` return times in the app's zone (I1a).
- `SCHEDULE_TIMEZONE` defaults to the app's zone (`APP_TIMEZONE`, itself
  UTC by default) (I1a).
- `ai` schemas describe an `anetos.Date` as a `date` string (I1a).
- The framework is named **Anetos** (M1, D185): module `anetos.dev/anetos`,
  command `anetos`, test package `anetostest`, environment variables
  `ANETOS_*`. The encryption key derivation and the signing contexts carry
  the name, so values encrypted by v0.2 (also under `APP_PREVIOUS_KEYS`)
  can't be decrypted, and sessions, remember-me cookies, password-reset and
  verification links and signed storage URLs issued by v0.2 are invalid.
- On MariaDB 11.6+, error 1020 ("Record has changed since last read",
  from `innodb_snapshot_isolation`) is retried like a deadlock by the
  database cache and queue stores, and many-to-many `Attach`, `Detach`
  and `Sync` outside a transaction retry it (S2, D183).
- `anetostest` clears `AI_EMBEDDING_PROVIDER`, so embeddings are the
  fake's (S2).
- `examples/ai` streams without the request timeout (`web.WithoutTimeout`) (A3).
- `examples/ai` is its own module, with the provider drivers (A2).
- `s.Rename` refuses a table with a search index, `Alter` refuses to drop
  or rename an indexed column unless it drops the index too, and
  `Update`, `Delete` and `CursorPaginate` refuse a query with `Search`
  (S1).
- `Count`, `Exists` and the count of `Paginate` no longer order the rows
  they count (S1).

### Fixed
- On MySQL and MariaDB, the tables the schema builder creates (and the
  migrations and search index tables) are utf8mb4 even when the
  database defaults to another character set: on MariaDB's latin1
  default (before 11.6, without a distribution's settings), queue jobs,
  search and any non-Latin text failed with error 1366. `doctor` warns
  about tables whose text columns aren't utf8mb4 (F8, D254). Existing
  tables: see the upgrade guide.

### Security
- A remote database is reached over TLS with its certificate checked by
  default (`DB_TLS=verify` for any `DB_HOST` but this machine;
  PostgreSQL used `sslmode=prefer`, MySQL no TLS). The production
  settings `anetos new` writes use `sslmode=verify-full` (M7, D246).
  Breaking for servers without TLS or with a private CA: see the
  upgrade guide.
- The client's address no longer comes from `X-Real-IP`, which a
  client could set itself when a proxy didn't; only `X-Forwarded-For`
  from `HTTP_TRUSTED_PROXIES` counts (M7, D247).
- `web.MethodOverride` overrides only urlencoded and multipart form
  posts, never cross-site ones (`Sec-Fetch-Site`, else an `Origin`
  other than the host); local redirect paths refuse control characters
  (M7, D247).
- `auth.Require` sets `Cache-Control: no-store` on the responses it lets
  through, so shared caches and the back button don't keep signed-in
  pages (M7, D247).
- `anetos dev` answers 403 to host names other than localhost, IP
  addresses, `APP_URL`'s host and `--host` (DNS rebinding), and warns
  when it listens beyond this machine (M7, D247).
- Two-factor sign-in: two requests with the same TOTP or recovery code
  at the same moment could both succeed; the check and its record now
  run under a lock per user (`cache.WithLock`), which every change of
  the state takes (`ConfirmTwoFactor`, `NewRecoveryCodes`,
  `DisableTwoFactor`), reading it again, so a change made meanwhile
  isn't undone (M7, D248).
- `ConfirmPassword` and `ChangePassword` allow 50 wrong passwords per
  account a day, so a stolen session can't be used to guess the
  password (M7, D248).
- `auth.CreateToken` refuses while acting as another user (403); the
  code `make:auth` writes puts token creation behind
  `RequireConfirmed`, and its password reset changes the password only
  once per link (in a transaction), revokes API tokens and, for an
  address never verified, verifies it and turns off two-factor sign-in
  and social links (M7, D248). Existing apps: see the upgrade guide.
- Search takes at most 10 terms, and matches a term as a prefix from 3
  letters; on MySQL, short words InnoDB skips are dropped (M7).
- SQLite connections refuse double-quoted strings (`_dqs=0`) (M7).
- The `log` mail driver leaves out messages' bodies (and their links)
  in production (M7).
- Local storage writes files 0640 and folders 0750 (M7).
- `anetos add` says that it runs the plugin's code to read its
  settings, and asks first in a terminal (M7, D249).
- The systemd unit `anetos new` writes is sandboxed further
  (`systemd-analyze security`: 1.2), and its `.dockerignore` leaves out
  `.env` files at any depth (M7).
- CI: actions pinned by commit, checkouts without persisted
  credentials, timeouts, govulncheck on the minimum and latest Go
  releases, each at its latest patch (M7, D249).

## [0.2.0] - 2026-10-02

Batteries: the cache, server-side sessions and rate limiting,
authentication with API tokens and policies, social login (Google,
GitHub, OpenID Connect), queues, events, pub/sub listeners, the
scheduler, mail, file storage, plugins, test fakes and the app clock,
N+1 detection, and `anetos make:auth`. `examples/saas` puts them in one
app that runs as one binary or split by role. Like v0.1, this is a
private pre-release: the modules still use `replace` directives (roadmap
M1b). New modules: `drivers/redis`, `drivers/s3`, `drivers/gcppubsub`
and `plugins/postmark`, tagged `<path>/v0.2.0` with the others.

### Added
- Cache (`cache` package): `cache.ForApp` picks a store with
  `CACHE_STORE` (`memory`, `database`, or a driver's such as `redis`) and
  adds the cache to the app's contexts; `Get[T]`, `Has`, `Set`, `Add`,
  `Forget`, `Increment` (fixed-window counters), `Remember[T]` (one
  computation per key in a process; falls back to computing when the
  store fails) and `Flush`, with values encoded as JSON and keys prefixed
  by `CACHE_PREFIX` (default `APP_NAME` + `:cache:`); the `cache:clear`
  command (B1, design D88–D90).
- Locks across instances: `cache.NewLock` (`TryAcquire`, `Acquire`,
  `Release`, `Extend`), `cache.WithLock` and `cache.TryWithLock`
  (`cache.ErrLockHeld`), owned by a random token and expiring after a ttl
  (B1, design D91).
- The memory store and the database store (`cache.Migrations` creates its
  table, `CACHE_TABLE`); the `cache.Store` interface and the
  `cache/cachetest` conformance suite for other stores, run by `db/dbtest`
  on every database (B1, design D90).
- `db.WithoutTx`: queries that leave the context's transaction, so their
  writes stay after a rollback (B1, design D90).
- `anetostest.New` gives each test app its own `CACHE_PREFIX` and clears
  its cache items when the test ends (B1, design D92).
- `examples/database` caches `GET /stats` and forgets it when posts
  change; guide "Cache values", configuration reference sections for the
  cache and Redis (B1).
- Server-side sessions: `SESSION_DRIVER` (`cookie`, the default, or
  `database`; `redis` from `drivers/redis`) with `session.Driver`,
  `session.DatabaseDriver`, `session.Migrations` (`SESSION_TABLE`) and
  `session.WithStore` for any `cache.Store`, `SESSION_PREFIX` and
  `Manager.Store`. The cookie then holds only the encrypted session ID;
  the store holds the session encrypted, under a hash of the ID;
  `Regenerate` and `Invalidate` remove the old session, revoking every
  copy of its cookie, and a request still running with it can't bring it
  back; up to 1 MB per session (B2, design D93).
- `cache.Store` has `Replace` (set only if present), implemented by every
  store and checked by `cachetest` (B2, design D88).
- Rate limiting (`web/ratelimit`): `ratelimit.Middleware(name, limits...)`
  with `PerSecond`, `PerMinute`, `PerHour`, `PerDay`, `Per` and `By`
  (default key: client IP, IPv6 per /64), counted shortest window first
  without counting blocked requests against longer windows, 429 with
  `Retry-After` and `X-RateLimit-*` headers; `ratelimit.Allow` and
  `ratelimit.Clear` for actions such as logins; keys stored as hashes;
  counted with the app's cache (B2, design D94).
- `cache.CreateTable`, the table of a `cache.DatabaseStore`, for other
  packages' migrations (B2).
- `anetos new` projects set up the cache and include the cache and
  sessions tables (B2, design D95).
- `anetostest.New` also gives each test app its own `SESSION_PREFIX`,
  removes its server-side sessions when the test ends, and runs session
  helpers (`WithSession`, `AssertSessionHas`) in the test's context (B2).
- Authentication (`auth`): `auth.Authenticatable` and `auth.Users[U]`
  describe the app's users; `auth.ForApp`, `a.Middleware`, `a.Require`,
  `a.Guest`, `a.Attempt` (argon2id check, login throttling per login and
  IP, hash upgrades), `a.Login` (new session ID, remember-me cookie),
  `a.Logout` (signs out remembered browsers), `auth.User`,
  `auth.Current`, `auth.Check`, `auth.Intended`; a password change signs
  out other sessions; throttling per login, per account and per IP;
  `AUTH_*` settings (B3, design D96–D98).
- Password-reset and email-verification tokens, encrypted rather than
  stored; a reset token stops working once the password changes (B3,
  design D97).
- API tokens: `auth.Migrations` (`api_tokens`), `a.CreateToken`,
  `a.Tokens`, `a.RevokeToken`, `a.RevokeAllTokens`, `a.TokenMiddleware` (Bearer),
  `auth.CurrentToken`, `auth.TokenCan`; secrets stored as SHA-256 hashes
  (B3, design D99).
- Typed policies: `auth.Authorize`, `auth.AuthorizeUser`, `auth.Allows`,
  `auth.AllowsUser` (401/403 errors) (B3, design D100).
- `auth/password`: argon2id `Hash`, `Verify` (argon2id and bcrypt; a
  bounded number at once), `NeedsRehash` (weaker hashes), `Defaults`,
  `IsBcrypt`, `Dummy`; the core module now requires
  `golang.org/x/crypto` (B3, design D96).
- `web.WantsJSON(r)` for middleware; `ratelimit.Check` (without
  counting) and `ratelimit.Hit` (B3).
- Social login (`auth/social`): Google, GitHub (`GitHubAt` for
  Enterprise) and any OpenID Connect provider (`social.OIDC`, with
  discovery); `social.ForApp` and `social.Configured`
  (`SOCIAL_<NAME>_CLIENT_ID`/`_CLIENT_SECRET`), `s.Redirect` and
  `s.Callback` (state, PKCE and nonce; ID token issuer, audience, expiry
  and nonce checked); an app `Resolver` finds or creates the user;
  `social_accounts` links with `FindLink`, `Link`, `Links`, `Unlink`;
  the core module now requires `golang.org/x/oauth2` (B4, design
  D101–D103).
- `APP_URL`, the app's public URL; `a.CanRemember()` (B4).
- `examples/auth` signs in with configured providers (a fake OpenID
  Connect provider in its tests); guide "Social login" (B4).
- `examples/auth`: registration, login, remember me, logout, email
  verification, password reset, API tokens and policies; guides
  "Authentication" and "Authorization", concept page and reference (B3).
- `examples/database` rate-limits its API; `examples/forms` has the
  sessions table and a test with `SESSION_DRIVER=database`; guide "Rate
  limiting", sessions guide step "Keep sessions on the server" (B2).
- Queues (`queue` package): typed jobs (`Handle(ctx) error`) registered
  with `queue.Register[J]` (`queue.Tries`, `queue.Timeout`,
  `queue.Backoff`, `queue.Name`) and dispatched with `queue.Dispatch`
  (`queue.OnQueue`, `queue.Delay`, `queue.AfterCommit`); `queue.ForApp`
  picks a driver with `QUEUE_DRIVER` (`sync`, the default, `memory`,
  `database`, or a driver's such as `redis`); workers with `q.Work`
  (`queue.Queues` in priority order, `queue.Concurrency`,
  `queue.ShutdownGrace`), role `workers`, or `q.Run`; retries with
  exponential backoff and jitter, `queue.Permanent`, a `Failed` method,
  `queue.Current` (the job's ID, attempt and tries); at-least-once
  delivery with leased reservations (B5, design D104–D107).
- Failed jobs are kept by the store; the `queue:failed`, `queue:retry`,
  `queue:forget`, `queue:flush` and `queue:clear` commands (B5, design
  D107).
- Queue stores: memory, database (`queue.Migrations(table, failedTable)`,
  `queue.CreateTables`, `QUEUE_TABLE`, `QUEUE_FAILED_TABLE`; dispatches
  join the context's transaction) and Redis (`redis.QueueDriver`, `redis.NewQueueStore`,
  `QUEUE_PREFIX`); the `queue.Store` interface and the `queue/queuetest`
  conformance suite, run by `db/dbtest` on every database and by
  `drivers/redis` (B5, design D105, D106).
- `Supervisor.ShutdownDeadline`: when the components' shutdown budget
  runs out, for components that plan their stop, such as queue workers
  (B5, design D107).
- `db.WithTestTx`, for test helpers' transactions: `AfterCommit`
  callbacks run at once in it, or when a `db.Tx` directly inside it
  commits (B5, design D108).
- `anetostest.New` gives each test app its own `QUEUE_PREFIX` and removes
  its Redis jobs when the test ends (B5, design D108).
- `anetos new` projects set up the queue with workers, and include the
  jobs tables; `.env` sets `QUEUE_DRIVER=database` (B5).
- `examples/queue`: orders charged by a job, with retries, a declined
  card failing for good, and tests with the sync driver and with workers;
  guide "Queues" (B5).
- Events (`events` package): `events.ForApp` (or `events.New`),
  listeners of any event type added with `events.On` (in `Emit`, in its
  transaction; the first error stops `Emit`), `events.OnAsync` (a bounded
  goroutine pool per listener, after the commit; `Concurrency`, `Buffer`,
  `Timeout`; drained at shutdown, lost if the process stops) and
  `events.OnQueued` (a queue job per listener, `event:<name>`; `Job`,
  `Dispatch`), `events.Name`; `events.Emit`; `bus.Wait` and `bus.Close`
  (B6, design D109–D111).
- Function jobs: `queue.RegisterFunc` registers a function of a typed
  payload under a name, dispatched with `queue.DispatchFunc` (B6, design
  D111).
- `examples/queue` emits `OrderPlaced`, with an audit log (`On`), sales
  counts (`OnAsync`) and receipts (`OnQueued`); guide "Events" (B6).
- Pub/sub (`pubsub` package): `pubsub.ForApp` picks a broker with
  `PUBSUB_DRIVER` (`memory`, the default, or a driver's: `redis`, `gcp`);
  `pubsub.Publish` (JSON, or raw bytes; `Attributes`, `AfterCommit`);
  typed listeners with `pubsub.Listen[T]` (`Subscription`, default
  `<topic>.<APP_NAME>`; `Concurrency`, `Timeout`, `MaxAttempts`,
  `Backoff`, `DeadLetter`, `ShutdownGrace`), run as components with the
  role `listeners`, or with `ps.Run`; `pubsub.Permanent`,
  `pubsub.Current`; subscriptions prepared when the app boots; the
  `pubsub:publish` command (B7, design D112–D114).
- The `pubsub.Broker` contract, the memory broker and the
  `pubsub/pubsubtest` conformance suite (B7, design D112).
- New module `drivers/gcppubsub`: the Google Cloud Pub/Sub broker (B7).
- `anetostest.New` gives each test app its own `PUBSUB_PREFIX` and
  removes its Redis streams (B7).
- `examples/pubsub`: a billing service listening to `orders.created`,
  with a dead-letter topic; guide "Pub/sub listeners" (B7).
- Scheduler (`schedule` package): `schedule.ForApp` (or `schedule.New`
  and `Run`) runs named tasks, `func(ctx) error`, on schedules: `Cron`
  expressions (five fields, names, macros) and `EveryMinute`, `Every`,
  `Hourly`, `HourlyAt`, `Daily`, `DailyAt`, `WeeklyOn`, `MonthlyOn`, in
  `SCHEDULE_TIMEZONE` (default UTC) or `.In(tz)`; task options
  `WithoutOverlapping` and `OnOneServer` (cache locks) and `Timeout`;
  `schedule.Dispatch` for queue jobs; a component with the role
  `scheduler`; the `schedule:list` and `schedule:run` commands (B8,
  design D116–D119).
- `anetos new` projects set up the scheduler, with a `schedules` function
  for the tasks (B8).
- `examples/queue` prunes its audit log every night and dispatches an
  hourly sales report job; guide "Scheduling" (B8).
- Mail (`mailer` package): mailables (`Build(ctx) (*mailer.Message,
  error)`) with HTML bodies from templ components and a text body (a
  string, or made from the HTML), attachments (inline with a content
  ID), headers, tags and metadata; `mailer.Send`, `mailer.Queue` (rendered
  now, sent by the `mail:send` queue job), `mailer.URL` (links on
  `APP_URL`) and `mailer.Preview`; `mailer.ForApp` picks a transport with
  `MAIL_DRIVER`: `log` (the default), `smtp` (`MAIL_SMTP_URL`, STARTTLS or
  TLS, AUTH PLAIN or LOGIN, SMTPUTF8) or `memory`, with
  `MAIL_FROM_ADDRESS` and `MAIL_FROM_NAME` (B9, design D120–D123).
- New module `plugins/postmark`: the Postmark transport (B9), and the
  plugin `postmark.Plugin()`: a webhook (`POST /postmark/webhook`, basic
  auth from `POSTMARK_WEBHOOK_USER`/`PASSWORD`) that queues bounces,
  spam complaints and subscription changes for the job
  `postmark:webhook`, which keeps the `postmark_suppressions` list;
  `postmark.Suppressed`; the commands `postmark:suppressions` and
  `postmark:unsuppress` (B11, design D135).
- `anetostest` sets `MAIL_DRIVER=memory`, and defaults `APP_URL` to
  `http://localhost` and `MAIL_FROM_ADDRESS` to `test@example.com` (B9,
  design D123).
- `anetos new` projects set up the mailer (`MAIL_DRIVER=log`) (B9).
- Storage (`storage` package): disks on a `storage.Backend` (local
  directory through an `os.Root`, memory) with `Put`, `PutBytes`,
  `PutUpload`, `Get`, `Open`, `Stat`, `Exists`, `List` (by prefix, in
  path order), `Delete`, `DeleteAll`, `Copy`, `Move`, `URL` (public
  disks) and `TemporaryURL` (signed with `APP_KEY` for local disks,
  presigned on S3), `Serve` and `Handler` (a range, conditional
  requests; active content, `storage.IsActive`, sent as sandboxed
  downloads); `storage.ForApp` with `STORAGE_DRIVER`,
  `STORAGE_ROOT`, `STORAGE_URL`, `STORAGE_PUBLIC`, and named disks
  (`STORAGE_DISKS`, `STORAGE_<NAME>_*`); `storage.From(ctx, name...)`;
  path checking (`storage.CheckPath`, `ErrInvalidPath`); the
  `storage/storagetest` conformance suite (B10, design D124–D127).
- New module `drivers/s3`: S3 and S3-compatible stores (R2, MinIO, …)
  on minio-go (B10, design D128).
- `anetostest` sets `STORAGE_DRIVER=memory`; `app.PostMultipart` sends
  multipart forms with files (`anetostest.Upload`) (B10).
- `anetos new` projects set up storage (`STORAGE_DRIVER=local`) and
  ignore `storage/` (B10).
- `examples/files`: documents behind temporary URLs and public avatars;
  guide "Store files" (B10).
- Plugins (`ext` package): `ext.Plugin` (`Name`) and the optional
  `Compat`, `HasConfig`, `HasMigrations`, `HasRoutes`, `HasCommands`,
  `HasJobs`, `HasSchedule`, `HasListeners` and `HasBoot`; `ext.Load`
  wires them into an app in their namespaces (routes under `/<name>`
  named `<name>.…`, `ext.Mount`; commands `<name>:…`; a migration set
  per plugin; settings `<NAME>_…`, outside other plugins' prefixes;
  the framework's names reserved) after checking `Requires()` with
  `ext.Satisfies`, and adds the `plugins:list` and `plugins:env`
  commands, which don't boot the app (B11, design D129–D133).
- `anetos.Version()`: the core module's version in the app's build info
  (B11, design D132).
- `config.Keys`: the settings a struct reads, with their defaults (B11).
- `migrate.Runner.Add`: adds migration sets after `migrate.ForApp`
  (B11).
- `web.NewServer` provides the server as a service
  (`anetos.Resolve[*web.Server]`) (B11).
- `anetos add <module>[@version]` and `anetos remove <module>`: install
  and uninstall plugins (`go get`, the generated `plugins.go`, a build
  check and a load check that restore the project when the plugin is
  refused, settings appended to `.env.example`) (B11, design D134).
- `anetos new` projects have `plugins.go` and load it with `ext.Load`
  at the end of `setup` (B11).
- `examples/queue` uses the Postmark plugin and skips receipts to
  suppressed addresses; guides "Use plugins" and "Write a plugin" (B11).
- `anetos make:auth`: writes accounts into an `anetos new` project
  (registration, login with "remember me" and throttling, logout, email
  verification, password reset, API tokens): the `User` model, handlers,
  templ pages, verification and reset emails, routes, the users
  migration, `setupAuth` and tests, and wires `setupAuth` into `setup`;
  guide "Add accounts with make:auth" (B14, design D145–D147).
- Units of work: `anetos.Unit`, `App.AroundUnits`, `App.HasAroundUnits` and `App.StartUnit`,
  called for each request, queue job, async listener, pub/sub message
  and scheduled task (B13, design D141).
- Repeated-query (N+1) detection: `DB_REPEATED_QUERIES` (default 5 in
  development and testing, off elsewhere) logs a warning when a unit of
  work runs the same query that many times, with the app's line that ran
  it; `db.RepeatedQuery`, `DB.Track`, `DB.OnRepeatedQuery`,
  `db.WithRepeatedQueries`, `db.Untracked`; `anetostest`'s
  `app.RepeatedQueries()` and `app.AssertNoRepeatedQueries()`; guide
  "Find N+1 queries" (B13, design D142–D144).
- The app's clock: `anetos.Now(ctx)`, `App.Now`, `App.SetClock` and
  `anetos.WithClock`. Model timestamps, session lifetimes, auth tokens,
  `APP_KEY`-signed temporary URLs, memory cache expiry, rate-limit
  windows, `after:now`-style rules and emails' Date read it (B12, design
  D136).
- `Observe` hooks on the queue (`queue.Dispatched`), the event bus, the
  mailer (`mailer.Record`) and pub/sub (`pubsub.Published`), and
  `Fake()` on the queue, the bus (by event type) and pub/sub, which make
  them record only; `queue.Queue.NameOf`; `queue.OnDispatched` (B12,
  design D137).
- `anetostest` records the jobs, events, email and pub/sub messages of
  each test app; options `FakeQueue()`, `FakeEvents(…)`, `FakePubSub()`;
  typed assertions `AssertDispatched[J]`, `AssertNotDispatched[J]`,
  `AssertEmitted[E]`, `AssertNotEmitted[E]`, `AssertMailSent[M]`,
  `AssertMailQueued[M]`, `AssertMailNotSent[M]`, `AssertPublished[T]`,
  `AssertNotPublished[T]`, values `Jobs[J]`, `Events[E]`,
  `Mailables[M]`, `Messages[T]`, `app.Dispatched()`, `app.Emitted()`,
  `app.Mail()`, `app.Published()` and `app.AssertNothing…`; disk
  assertions (`app.Disk(name).AssertExists`, `AssertMissing`,
  `AssertContent`, `Files`); `app.Freeze`, `app.Travel`, `app.Unfreeze`
  (B12, design D138–D140).
- Examples: `examples/queue` tests with a faked queue and events and
  mail assertions, `examples/files` disk assertions and an expiring
  link, `examples/database` frozen timestamps, `examples/auth` an
  expired reset link; the examples read the time with `anetos.Now`
  (B12).
- `examples/queue` emails a receipt for each order from its queued event
  listener, with a templ template, queues one again with `POST
  /orders/{id}/receipt`, and previews it in development; guide "Send
  email" (B9).
- `anetos.Logger(ctx)`: the app's logger, from its contexts, for jobs,
  listeners and tasks (`slog.Default()` without an app) (v0.2 checks,
  design D148).
- `anetostest.FakeSocial()` signs social login in through a stand-in
  OpenID Connect provider, for every provider (through an internal hook,
  honored only with `APP_ENV=testing`); `app.SocialSignIn(redirect,
  anetostest.SocialAccount{…})`. `anetostest` now imports `auth/social`,
  so modules that use it list `golang.org/x/oauth2` and
  `golang.org/x/crypto` as indirect requirements (already the core's)
  (v0.2 checks, design D149).
- `social.Provider.Title` ("Google", "GitHub"; `OIDC`'s defaults to its
  name) and `Social.Title(name)`, for sign-in buttons;
  `social.WithHomeURL(path)`; `social.ForApp` checks its options also
  when no provider is configured (v0.2 checks).
- `anetos make:auth` adds sign-in with Google and GitHub: `handlers.SocialUser`,
  buttons on the login and registration pages, the `social.redirect` and
  `social.callback` routes, the `social_accounts` migration, the empty
  `SOCIAL_GOOGLE_*` and `SOCIAL_GITHUB_*` settings in `.env` and
  `.env.example`, and tests with `FakeSocial` (v0.2 checks, design D150).
- `examples/saas`: an `anetos new` + `make:auth` app with a welcome email
  from a queue job, a listener on a billing topic and a scheduled task
  that ends trials, and a test that runs the binary as `http`,
  `workers`, `listeners` and `scheduler` processes, then as one (v0.2
  checks, design D152).
- `plugins/postmark` has a README (v0.2 checks).

### Changed
- `anetos new --replace` also replaces the checkout's driver and plugin
  modules, so `go get` and `anetos add` take them from it; `anetos add`
  runs `go mod tidy` after writing `plugins.go`, so the plugin is a direct
  requirement (v0.2 checks, design D151).
- `auth` refuses `AUTH_LOGIN_URL` and `AUTH_HOME_URL` values, and
  intended pages, with control characters, which browsers drop
  (`/\t/host`) (v0.2 checks).
- `examples/auth` doesn't link a second account of the same provider to
  a user by email (a reused address) (v0.2 checks).
- The mailer's unknown-`MAIL_DRIVER` error suggests `postmark.Driver()`
  only for `MAIL_DRIVER=postmark` (v0.2 checks).
- `examples/auth` tests social login with `anetostest.FakeSocial` (its
  package variables for a fake provider are gone) and labels its buttons
  with the providers' titles; `examples/queue` and the queue and
  scheduling guides log with `anetos.Logger(ctx)` (v0.2 checks).
- `examples/auth` emails its verification and reset links with the
  mailer instead of logging them (B14).
- `pubsub.Publish` copies a byte-slice message, so the caller may reuse
  its buffer (B12).
- `ratelimit.Result.RetryAfter` counts from the time of the hit, on the
  app's clock (B12).
- The test client's cookies expire on the app's clock (B12).
- The Postmark transport moved from `drivers/postmark` to
  `plugins/postmark` (unreleased) (B11).
- `make docs-check` also checks regions claimed from first-party plugins
  (`plugins/…`) (B11).
- `anetostest`'s default `APP_URL` is `http://example.test`, the test
  client's own site, so absolute URLs a test gets can be fetched (B10).
- The cache conformance suite's lease test releases leases with
  `DeleteIf` and races Adds on an expired key separately, so it no
  longer depends on timing (B9).
- `anetostest` runs `db.AfterCommit` callbacks registered in a test's
  transaction (with a SQLite file, PostgreSQL or MySQL): when a `db.Tx`
  inside it commits, as in a request, or at once outside one. They never
  ran before, unlike in production (B5, design D108).
- `queue.IsPermanent` (and `pubsub.IsPermanent`) recognize any error with
  a `Permanent() bool` method, so each package's `Permanent` works in the
  other's handlers (B7).
- `anetostest` removes its test app's cache items, sessions and Redis jobs
  in shutdown hooks rather than test cleanups, so it also works when a
  test runs the app (whose shutdown closes the connections) (B7).
- The SQL clock and deadlock retries of the database cache store moved
  to an internal package shared with the queue; no change in behavior
  (B5).

## [0.1.1] - 2026-09-30

Relations and eager loading (the v0.1.x patch, work package F13).

### Added
- Relations (`db`): fields with a `rel` tag, `belongs_to` and `has_one`
  (`*R`), `has_many` and `many_to_many` (`[]R`), with conventional keys and
  pivot names and `fk`, `references`, `local`, `pivot` and `related_fk`
  options; typed handles `db.Rel[T, R]` (`db.RelOf`, checked at first
  use) with `With` (nested), `Where`, `OrderBy`, `WithTrashed`, `Name` and
  `Err` (F13, design D83–D85).
- Eager loading: `q.With(rels...)` for `Get`, `First`, `Find`,
  `Paginate` and `CursorPaginate`, and `db.Load`/`db.LoadMany` for rows you
  have: one query per relation and 1,000 parents, keys checked before the
  main query runs (F13, design D84).
- `q.WhereHas` and `q.WhereDoesntHave` (`EXISTS` subqueries), and
  `db.Attach`, `db.Detach`, `db.DetachAll` and `db.Sync` for many-to-many
  pivots; `Attach` is safe to repeat and to run concurrently (F13, design
  D86, D87).
- `anetos gen` writes `<Model>Rels`, one handle per relation field, and
  reports bad `rel` tags (F13).
- `examples/database` loads each post's author and lists authors with
  published posts; guide "Relations and eager loading", models reference
  section (F13).

### Changed
- A field with a `rel` tag and a `db` tag is an error; a `rel` tag with an
  unknown kind, an unknown option or the wrong field type is an error when
  the model is first used (F13).

## [0.1.0] - 2026-09-30

The foundation: the app kernel, configuration, runtime supervisor, HTTP
layer, validation, data layer with PostgreSQL, MySQL and SQLite drivers,
migrations and seeders, model code generation, server-rendered views with
sessions and forms, the `anetos` developer tool and app-binary commands,
and testing helpers. This is a private pre-release: the modules still
point at each other with `replace` directives, so `go install` from the
module proxy arrives with the public release (roadmap M1b). The driver
modules and the `cli` module are tagged `drivers/<name>/v0.1.0` and
`cli/v0.1.0`.

### Added
- Planning & roadmap, design document, documentation guide, ADR template.
- Apache-2.0 `LICENSE` and `NOTICE`.
- Repository tooling: Go module, Makefile (`make check`), golangci-lint config,
  SPDX header check, CI workflow, docs site skeleton, `examples/` (F1).
- Configuration (`config` package): `.env` parser with quoting, escapes and
  `${VAR}` expansion; layered loading (environment > `.env.<APP_ENV>` >
  `.env`); typed binding with `env`, `default` and `prefix` tags; every
  missing or invalid key reported at once; `Validate()` hook (F3).
- Runtime supervisor (`supervisor` package): components, roles, restart
  policies with exponential backoff and jitter, panic recovery, staged
  graceful shutdown with a deadline, readiness and status (F4).
- App kernel (`anetos` package): `anetos.New`, `AppConfig` (`APP_*`,
  `LOG_*`), structured logging with `log/slog`, typed service container
  (`Provide`, `Resolve`), providers with Register/Boot phases, `app.Go` and
  `app.Component`, shutdown hooks within one total shutdown budget,
  `app.Run` with roles, `app.Close` for boot-only programs (F2).
- Docs: configuration guide and reference, background tasks guide,
  application lifecycle and runtime supervisor concepts, `examples/lifecycle`.

- HTTP layer (`web` package, F5): router on `net/http.ServeMux` with groups,
  `With`, named routes and URL generation, exact trailing-slash patterns,
  404/405/`OPTIONS` handling; `web.Ctx` (a `context.Context`) with response
  helpers; typed handlers via `web.H` with body/query/header/path/file
  binding (plan built at registration) and a `Validate` hook; responders
  (`Created`, `NoContent`, `Redirect`, `RedirectRoute`, …); `HTTPError` and
  RFC 9457 problem JSON or HTML error pages, with a debug page in
  `APP_DEBUG`; middleware `Recover`, `RequestIDs`, `RealIP`, `AccessLog`,
  `SecureHeaders`, `CORS`, `BodyLimit`, `Timeout`; `web.NewServer` as a
  supervised component with `/health/live`, `/health/ready`, bounded
  graceful shutdown and `Stopping()`; `HTTP_*` configuration.
- `config.ByteSize` for sizes like `10MB` (F5).
- `make docs-check`: verifies that doc code blocks match their example
  regions (F1 follow-up).
- Docs: routing and handlers guides, HTTP request lifecycle concept, binding
  reference, HTTP configuration reference, `examples/notes`.
- Validation (`validate` package, F6): `validate` tags
  (`required|email|max:200`) compiled once per type; presence, size, string
  format, choice, comparison, date and file rules (content-sniffed
  `mimetypes` and `image`); nested structs, slices and maps with dotted
  keys; labels and per-struct message overrides; custom rules with
  `validate.Register`; `validate.Struct` for use outside HTTP;
  `*validate.Errors` (422, one message per field) and `validate.Fail`. No
  allocations for valid input with built-in rules.
- `web.H` runs validation rules after binding and before the `Validate`
  method; tag mistakes panic at registration. `web.FieldErrorer` lets any
  error fill the `errors` member of problem responses (F6).
- Docs: validation guide, validation rules reference, `examples/validation`;
  `make docs-check` ignores indentation shared by a whole snippet (F6).

- Data layer (`db` package, F7): `db.Connect` (DB_* config, driver chosen
  by `DB_CONNECTION`, ping at startup, DB in every app context), models as
  structs with `db.Model`, `db.Timestamps`, `db.SoftDeletes`, JSON and
  read-only columns and hooks; `Create`, `CreateMany`, `Update`, `Save`,
  `Delete`, `ForceDelete`, `Restore`, `Upsert`, `Find`; immutable typed
  query builder (`db.Query[T]`, `db.Col[T]`, `And`/`Or`/`Not`, `db.SQL`,
  joins, grouping, scopes, row locks) with `Get`, `First`, `All`
  iterator, `Count`, `Exists`, aggregates, `Pluck`, `Select`, offset and
  cursor pagination, mass updates and deletes; transactions carried in the
  context with savepoints and `AfterCommit`; `db.Raw`/`RawFirst`/`Exec`
  with `?` rebinding and `db.Named`; query and slow-query logging;
  `unique` and `exists` validation rules; `db/dbtest` conformance suite.
- Driver modules `drivers/sqlite` (pure Go, modernc.org/sqlite),
  `drivers/postgres` (pgx) and `drivers/mysql` (MySQL and MariaDB) (F7).
- `App.AddContextValue` and `App.Context`: values in every context the app
  creates (F7).
- Docs: database, models, queries, transactions and raw SQL guides; data
  layer concept; models and query builder references; DB_* configuration;
  `examples/database` (F7).

- Migrations (`db/migrate` package, F8): schema builder (portable column
  types, modifiers, indexes, foreign keys, `Alter` with rename, drop and
  `Change`, raw SQL), migration sets with Go and embedded SQL migrations,
  a runner with batches, rollback, reset, fresh (development only),
  status, per-migration transactions and cross-process locking, seeders,
  and the `migrate`, `migrate:rollback`, `migrate:reset`, `migrate:fresh`,
  `migrate:status` and `db:seed` commands via `Runner.Command`.
- `db.Plural`, the table-name pluralizer, and `db.WithTx` to share a
  `*sql.Tx` you manage (F8).
- Docs: migrations and seeders guides, migrations reference;
  `examples/database` uses migrations and seeders; `make docs-check`
  accepts links to example files other than `main.go` (F8).

- `anetos gen` (new `cli` module, `go tool anetos gen`, F9): writes
  `models_gen.go` with a typed column per field of every model
  (`PostCols.Title`), using the runtime's column rules; `-check` for CI;
  `//anetos:model` and `//anetos:skip` directives.
- `db.JSONCol` (JSON-encoded arguments, decoded by `db.Pluck`),
  `Column.Of` to qualify a column with a table, and `db.Columns[T]` (F9).
- Docs: typed columns guide and `anetos gen` reference; the guides and
  `examples/database` use generated columns (F9).

- Views (`view` package, F10): `view.Component` (templ components work as
  they are), `c.Render` and `web.View` with buffered rendering, helpers
  `CSRFField`, `CSRFToken`, `MethodField`, `Errors`, `Old`, `Flash`,
  `String`, `Template` (html/template); `view.Assets` for static files with
  content-hash URLs; bundled htmx 2.0.11 (`view/htmx`); `web.URL(ctx, …)`,
  `c.IsHTMX()`, `c.HTMX()`.
- Sessions (`session` package, F10): encrypted cookie sessions (`__Host-`
  names when Secure) with idle and absolute expiry,
  `Put`/`Get`/`Value`/`Flash`/`Keep`/`Reflash`, `Regenerate`, `Invalidate`,
  masked CSRF tokens, flashed form errors and input, `Cache-Control:
  private` for responses with a session; `SESSION_*` settings.
- Forms (F10): `web.CSRF` (cross-origin checks plus session token),
  `web.MethodOverride`, `c.Back()`/`web.Back()`, `c.Session()`,
  `web.WriteError` for middleware; browser form posts that fail validation
  redirect back with errors and old input; form posts key errors by `form`
  name (design D68).
- Encryption (`encryption` package, F10): AES-256-GCM with per-message keys,
  `APP_KEY` and `APP_PREVIOUS_KEYS` rotation, `GenerateKey`; `anetos
  key:generate`; `anetos.Secret` for values that must not be printed or
  logged.
- Docs: views, sessions and forms guides and reference; session and key
  settings; `examples/forms` (templ, htmx); `make docs-check` checks templ
  blocks (F10).

- App binary commands (F11): `app.Command`, `app.AddCommand`,
  `app.Commands`, `app.Execute` and `app.ExecuteArgs` (package `cmd`:
  `Command`, `Args.Parse`, `ErrUsage`, `Usagef`); built-in `run
  [--only=roles]` (the default) and `help`; `web.NewServer` adds `serve` and
  `routes:list`; `migrate.ForApp` adds the migration commands
  (`Runner.AppCommands`).
- `anetos new` (F11): creates a working project (templ layout and home
  page, sessions, CSRF, migrations, assets with htmx, a test, `.env` with
  a key) for SQLite, PostgreSQL or MySQL, and finishes it with the go
  commands.
- `anetos dev` (F11): rebuilds on changes (templ generate, anetos gen, go
  build), restarts the app on a free port behind a proxy on a stable
  address, reloads open pages, and shows build errors in the browser.
- `anetos make:handler`, `make:model [--migration]`, `make:migration`,
  `make:middleware` (F11).
- Docs: getting-started tutorial, commands guide, `anetos` tool and app
  commands reference; the examples use `app.Execute` (F11).
- Testing helpers (`anetostest`, F12): `anetostest.New(t, setup)` boots
  the app with test settings (`.env.testing`, never `.env`), runs its
  migrations and isolates the database (in-memory SQLite per test, or a
  transaction rolled back per test with a savepoint per request); a
  browser-like client (cookies, automatic CSRF token, `Referer`) with form
  and JSON methods and `Do`; chainable assertions for status, redirects,
  headers, text, JSON paths, validation errors and session values;
  `AssertDatabaseHas[T]`, `AssertDatabaseMissing[T]`,
  `AssertDatabaseCount[T]`, `AssertSoftDeleted[T]`, `Create`,
  `CreateMany` (design D74–D79).
- Model factories (`db/factory`, F12): `factory.New(func(n int) T)`,
  `With`, `Make`, `MakeMany`, `Create`, `CreateMany`.
- `session.Manager.Load` and `Edit` read and change the session a request
  carries, for test clients (F12).
- `dbtest.RunApp` tests a driver with an `anetostest` app (F12).
- `anetos new` projects test with `anetostest`; PostgreSQL and MySQL
  projects get a `.env.testing` for a `<name>_test` database (F12).
- Docs: testing guide and reference; the guides' "Testing it" sections
  use `anetostest` (F12).

- Pagination links for HTML lists: `web.PageURL(ctx, n)` (a relative
  link to page n that keeps the other query parameters), a trailing `url.Values` argument to
  `Router.URL`, `web.URL`, `RedirectRoute` and friends for query strings,
  and `db.Page.HasPrev`; `view.OldChecked` for checkboxes after a failed
  post; `db.Config` masks passwords when printed or logged (`String`,
  `GoString`, `LogValue`); runnable godoc examples for `config`, `validate`, `view`,
  `web` and `db/factory` (v0.1 checks, design D80).
- `examples/forms` stores its notes in SQLite and shows a paginated list,
  a seeder and a factory; `anetos new` projects get a `database/factories`
  package (v0.1 checks).
- `anetostest` stops a test whose settings name a database without
  `DB_CONNECTION` while `.env` uses another database (it would otherwise
  open SQLite instead; also for `DB_URL`) (v0.1 checks).
- Baseline benchmarks against plain `net/http` (`bench/`, results in
  `docs/benchmarks/`); `make api-docs` checks that every exported
  identifier, struct field and interface method has a doc comment
  (v0.1 checks, design D82).
- Docs: concept pages for configuration, validation, migrations, code
  generation, commands, server-rendered HTML and testing; switching a
  project to PostgreSQL or MySQL; HTML pagination; factories in seeders
  (v0.1 checks).

### Changed
- `migrate --seed` needs `--force` in production, like `db:seed`;
  `migrate` alone doesn't (v0.1 checks, design D81).
- `db.Find` and other model queries reuse each model's quoted column list
  (101 → 74 allocations for a `Find`) (v0.1 checks).
- The conformance suite's fixture models are unexported (v0.1 checks).
- `session.ForApp` and `migrate.ForApp` also provide the manager and the
  runner to the app's container (`anetos.Resolve`) (F12).
- The examples' `setup` functions take only the app, like `anetos new`
  projects' (F12).
- Migration flag errors wrap `cmd.ErrUsage` (exit status 2 from the
  binary) (F11).
- `db.Connect` pings the database when the app boots (at once if it has
  already booted) instead of immediately, so commands like `help` work
  without a database; `App.Booted` reports whether boot has started (F11,
  design D73).
- `anetos.AppConfig` has `Key` and `PreviousKeys` (`anetos.Secret` values;
  a slice), so it is no longer comparable with `==` (F10).
- Generated Go files (`// Code generated … DO NOT EDIT.`) are exempt from
  the SPDX header check; `make check` also runs `gen-check` (F9).
- Raw SQL without arguments is sent exactly as written (no `?`
  processing) (F8, design D56).
- A plain error returned from an input's `Validate(ctx)` method is now a 500
  (its text is not sent to clients); use `validate.Fail` for messages (F6,
  design D37).
- Booleans in configuration also accept `yes`/`no` and `on`/`off`.
- The repository is now several Go modules (core, `drivers/*`,
  `examples/database`); make targets and CI run in each, with PostgreSQL
  and MySQL services for the driver tests (F7).
- Minimum Go version is now 1.26 (the older of the two supported releases);
  code modernized for it (`errors.AsType`, `slices.Backward`,
  `sync.WaitGroup.Go`, …) and the `modernize` linter enabled (design D18).

### Fixed
- `db.LoadConfig` with a prefix names the prefixed keys in its errors
  (`ANALYTICS_DB_PORT`, not `DB_PORT`) (v0.1 checks).
- The conformance suite used `rank`, a reserved word in MySQL 8, unquoted
  in raw SQL; it fails on MySQL 8.0 but not on MariaDB (v0.1 checks).
- `db.Pluck`, `db.Min` and `db.Max` on `*time.Time` columns return UTC
  times, and read SQLite's text times (F9).
