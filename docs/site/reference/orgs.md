---
title: Organizations reference
since: v0.8.0
group: "Packages"
weight: 403
---

# Organizations reference

Package `orgs`. How-to: [Add organizations](../guides/add-organizations.md),
[Invite people to an org](../guides/org-invitations.md),
[Transfer and delete orgs](../guides/org-transfer-and-deletion.md).
Concept: [Organizations](../concepts/organizations.md). Settings:
[configuration reference](configuration.md#organizations). Since v0.8.

## Setup

| API | Does |
|---|---|
| `orgs.New(app)` | `*orgs.Orgs` from the `ORGS_*` settings: declares the package's permissions and roles and the org as an rbac tenant (call `rbac.New` first), installs the filters on the app's database (call `db.Connect` first), keeps the current org in queue jobs and async listeners, adds `orgs:run-due` to the app's schedule and the `orgs:*` commands |
| `orgs.Migrations()` | The `orgs`, `org_members`, `org_invitations` and `org_changes` tables, for `migrate.New`; they need `rbac.Migrations()` |
| `o.Own(models...)` | Lists the org-owned models (each embedding `orgs.Owned`), checked at setup: a resource's kind declared, a child's resource column. A model embedding `orgs.Owned` that isn't listed fails every statement |
| `o.Group(r)` | The router of an org's pages under `r` (after auth's middleware and `Require`): `/orgs/{org}` (`ORGS_PATH_PREFIX`), or `r` on the orgs' hosts with `ORGS_STRATEGY=subdomain`. Members with a seat get in; staff holding `orgs.EnterAny` too, logged; others get 404. Route URLs in it fill `{org}` from the current org |
| `o.SetContacts(fn)` | The users' names and addresses (`orgs.Contacts`, returning an `orgs.Contact{Name, Email, Verified}`): invitations need them, and once set, creating an org and inviting need a verified address |
| `o.SetUsers(fn)` | The app's users, for `orgs:personal` (`orgs.Users`: calls `each(userID, name)` for each) |
| `o.SetInvitationMail(fn)` | Replaces the invitations' email: `fn(ctx, orgs.InvitationMail)` returns the mailable to send, or nil for none |
| `o.SetNoticeMail(fn)` | Replaces the emails of transfers, deletions and owner changes: `fn(ctx, orgs.Notice)` returns the mailable, or nil |
| `o.BeforeTransfer(fn)` | A hook when a transfer starts and before it happens: `fn(ctx, org, from, to)`; an error refuses it |
| `o.BeforePurge(fn)` | A hook before a deleted org's data is purged (files, outside services): `fn(ctx, org)`; an error leaves it for the next run |
| `o.InvitationRoutes(r)` | The JSON endpoints of an invitation's page (an SPA's), under `r`: after the auth middleware, not behind `a.Require`. See [Invitation endpoints](#invitation-endpoints) |
| `o.Config()`, `o.OwnedTables()`, `o.Owns(model)` | The settings; the owned tables, sorted; whether a model is listed |

## Models and migrations

| API | Does |
|---|---|
| `orgs.Owned` | Embedded in a model: its `org_id`, filled on insert, filtering every statement |
| `ScopeKind() string` (the model's method) | Makes the model a resource: roles are given on its rows; declare its kind with `reg.DeclareResource(kind, orgs.Kind, view)` |
| `orgs:"resource"`, `orgs:"resource=board"` (struct tag) | On a child's column naming its resource: the kind from the column's name (`project_id`), or given |
| `orgs.OwnedColumns(t)` | Adds `org_id` (foreign key to `orgs`, indexed) and a unique key on `(org_id, id)` |
| `orgs.References(t, column, table)` | A composite foreign key from `(org_id, column)` to `table`'s `(org_id, id)`: returns the `*migrate.Foreign` (`.CascadeOnDelete()`) |
| `orgs.Org{ID, Slug, Name, PersonalFor, CreatedBy, DeletedAt, PurgeAt…}` | An org; `org.Scope()` is its rbac scope (`org:3`), `org.IsPersonal()` |
| `orgs.Kind` | `"org"`: the scope kind and tenant of orgs |
| `orgs.OrgRef{Slug, Name}` | An org as the endpoints answer it |
| `orgs.StrategyPath`, `orgs.StrategySubdomain` | `"path"`, `"subdomain"`: `Config.Strategy`'s values |

## Orgs

| API | Does |
|---|---|
| `orgs.Create(ctx, slug, name)` | Creates an org, its owner the acting user (the request's or `orgs.As`'s): `ErrInvalidSlug`, `ErrSlugTaken`, `ErrInvalidName`, `ErrEmailNotVerified` |
| `orgs.CreatePersonal(ctx, userID, name)` | The user's personal org (a `u-` slug), or the one they have; nil, nil with `ORGS_PERSONAL=false` |
| `orgs.Personal(ctx, userID)` | The user's personal org, or `db.ErrNotFound` |
| `orgs.Find(ctx, slug)`, `orgs.FindByID(ctx, id)` | An org, or `db.ErrNotFound` (also for a deleted one) |
| `orgs.Rename(ctx, org, name)` | Changes its name; the slug stays. Check `orgs.Manage` first |
| `orgs.Of(ctx, userID)` | The orgs the user has a seat in, by name |
| `orgs.JoinedAt(ctx, userID)` | When the user got their seat in each org, by the org's ID. Since v0.9 |
| `orgs.Current(ctx)` | The current org: the request's, or `As`'s, `In`'s, `Each`'s |
| `orgs.URL(ctx, org, route, args...)` | A link to the named route in the org, from outside it (a path, or an absolute URL with the subdomain strategy) |
| `orgs.Last(ctx)` | The slug of the last org the session's user was in, "" if none |

## Members and roles

Check that the acting user may first: `rbac.AuthorizeIn(ctx, org.Scope(), orgs.ManageMembers)`, and `rbac.AuthorizeRole` and `rbac.AuthorizeRolesOf` as the doc comments say.

| API | Does |
|---|---|
| `orgs.Members(ctx, org)` | `[]orgs.Member{UserID, JoinedAt, InvitedBy, Roles}`, by when they joined; `Roles` are those on the org itself |
| `orgs.IsMember(ctx, org, userID)` | Whether the user has a seat |
| `orgs.Assign(ctx, org, userID, scope, roles...)` | Gives roles in the org's scope or a resource's chain, and a seat if none |
| `orgs.Unassign(ctx, org, userID, scope, roles...)` | Takes roles away; the seat goes with the last grant and team |
| `orgs.Sync(ctx, org, userID, scope, roles...)` | Makes `roles` the user's only roles in `scope` |
| `orgs.RemoveMember(ctx, org, userID)` | Takes the user out: grants, teams, seat, limited tokens (`ErrNotMember`, `ErrLastOwner`); members leave the same way |
| `orgs.RemoveResource(ctx, org, scope)` | Removes everything given on a resource: grants, then the seats left empty, limited tokens, invitations. Call it when deleting the resource |
| `orgs.RemoveUser(ctx, userID)` | Takes the user out of every org, deletes their personal org and the orgs where they're alone, ends their transfers; `ErrLastOwner` while they are the last owner of an org with others. Call it when deleting a user |

Making someone else an owner, or taking the role away from one, takes the
acting user's `auth.Reauthenticate` in the request
(`auth.ErrNotReauthenticated`), and emails every owner.

## Teams

Check `rbac.AuthorizeIn(ctx, org.Scope(), orgs.ManageTeams)` first, and
`rbac.AuthorizeGroup` where the doc comments say.

| API | Does |
|---|---|
| `orgs.CreateTeam(ctx, org, name)` | A team (`orgs.Team{ID, OrgID, Name}`); names unique in the org whatever their case (`rbac.ErrGroupExists`) |
| `orgs.FindTeam(ctx, org, id)` | The org's team, or `db.ErrNotFound` (another org's) |
| `orgs.RenameTeam`, `orgs.DeleteTeam` | Renames; deletes with its grants (members left with nothing lose their seat) |
| `orgs.AddToTeam(ctx, org, teamID, userIDs...)`, `orgs.RemoveFromTeam` | Members of the org only (`ErrNotMember`) |
| `orgs.AssignTeam`, `orgs.UnassignTeam`, `orgs.SyncTeam` | A team's roles in a scope; never the owner role (`ErrTeamOwner`) |
| `orgs.Teams(ctx, org)`, `orgs.TeamsOf(ctx, org, userID)`, `orgs.TeamMembers(ctx, org, teamID)` | The org's teams, a user's, a team's member IDs |

## Outside requests

| API | Does |
|---|---|
| `orgs.As(ctx, org, userID)` | `ctx` in `org`, for that user: what their request would see. `org` may be nil to act as the user outside any org (`orgs.Create`) |
| `orgs.In(ctx, org)` | `ctx` in `org` with no user: every row of the org |
| `orgs.Enter(ctx, org)` | `ctx` in `org` for the request's user, with their grants, as `o.Group` lets them in: a member with a seat, or staff holding `orgs.EnterAny` (recorded as `Group` records them); `ErrNotMember` for others, `auth.ErrUnauthenticated` with no logged-in user, `db.ErrNotFound` for a deleted org, `auth.ErrTokenScope` for a token limited to a resource. The admin's org pages use it. Since v0.9 |
| `orgs.Each(ctx, fn)` | Calls `fn(ctx, org)` in each org in turn (deleted ones left out) |
| `orgs.Unfiltered(ctx, reason)` | No filter on owned models, and SQL by hand allowed; logged with its caller, listed by `security:check` (`orgs.unfiltered`) |

## Tokens

| API | Does |
|---|---|
| `orgs.LimitTo(ctx, org, userID, resource)` | The `auth.TokenOption` limiting a token of the user to one resource's chain, once it checked the resource is the org's and the user sees it. Call it in the transaction of `a.CreateToken` |

## Invitations

| API | Does |
|---|---|
| `orgs.Invite(ctx, org, email, target)` | Invites the address with an `orgs.Target{Scope, Roles}` or `{TeamID}`, and queues its email; the acting user holds `orgs.InviteMembers` there, may give it, has a verified address |
| `orgs.Invitations(ctx, org)` | The org's pending invitations, newest first |
| `orgs.ResendInvitation(ctx, org, id)`, `orgs.RevokeInvitation(ctx, org, id)` | A new link and expiry; deletes it |
| `orgs.LookupInvitation(ctx, token)` | The pending invitation of a token, with its org (`orgs.Invited`); `ErrInvitationInvalid` |
| `orgs.AcceptInvitation(ctx, token)`, `orgs.DeclineInvitation(ctx, token)` | Accepts for the logged-in user (`ErrWrongEmail`, `ErrEmailNotVerified`); declines (the link is enough) |
| `orgs.InvitationsFor(ctx, userID)` | The pending invitations to the user's verified address |
| `orgs.AcceptInvitationByID`, `orgs.DeclineInvitationByID` | One of those, by its ID; any other ID is `ErrInvitationInvalid` |
| `orgs.InvitedEmail(ctx, token)` | The address a token's invitation is for: registration through the link may mark it verified |
| `orgs.PruneInvitations(ctx)` | Deletes the expired ones; run it daily |
| `orgs.Invitation{ID, OrgID, Email, Scope, Roles, TeamID, InvitedBy, ExpiresAt…}` | A pending invitation (its token is only its link's; the row holds its SHA-256); `inv.Target()` |

### Invitation endpoints

`o.InvitationRoutes(r)` adds these. The POSTs are limited to 10 a minute
and 100 an hour per client IP address; every answer has
`Referrer-Policy: no-referrer` and `Cache-Control: no-store`.

| Endpoint | Body | Answers |
|---|---|---|
| `POST /invitations/lookup` | `{"token"}` (`orgs.InvitationLink`) | The invitation as the invited person sees it (`orgs.InvitationView{id, org{slug, name}, email, roles, resource, team, invited_by, expires_at}`); 404 for a wrong, used or expired token. No login |
| `POST /invitations/accept` | `{"token"}` or `{"id"}` (`orgs.InvitationRef`) | The org joined (`orgs.OrgRef{slug, name}`); 403 for another or an unverified address, 404 for an invalid invitation. Logged in |
| `POST /invitations/decline` | `{"token"}` or `{"id"}` | 204. The token alone is enough |
| `GET /invitations` | | The user's pending invitations (`orgs.InvitationList{invitations}`), by their verified address. Logged in |

## Transfer and deletion

Each step but `CancelChange` needs the acting user's `auth.Reauthenticate`
in the request.

| API | Does |
|---|---|
| `orgs.StartTransfer(ctx, org, toUserID, slug)` | An owner starts handing the org over, typing its slug (`ErrSlugMismatch`); not a personal org (`ErrPersonalOrg`) |
| `orgs.ApproveChange(ctx, org)` | Another owner approves a transfer or a deletion; a deletion then happens |
| `orgs.AcceptTransfer(ctx, org)` | The recipient accepts (`orgs.TransfersFor` lists their offers, `orgs.Offer{Change, Org}`) |
| `orgs.ConfirmTransfer(ctx, org)` | Its starter confirms; it happens after `ORGS_TRANSFER_WAIT` |
| `orgs.CancelChange(ctx, org)` | Its starter, its recipient, any owner, or staff holding `orgs.EnterAny` and `orgs.Transfer` (a transfer) or `orgs.Delete` (a deletion) given globally, cancels, until it happens. Staff since v0.9 |
| `orgs.PendingChange(ctx, org)` | The org's `*orgs.Change{Kind, State, StartedBy, To, ApprovedBy, DueAt, ExpiresAt}`, or `ErrNoChange` |
| `orgs.StartDeletion(ctx, org, slug)` | An owner deletes the org, at once (nil change) or once approved |
| `orgs.DeletedOrgs(ctx, userID)`, `orgs.Restore(ctx, org)` | The deleted orgs the user owns; an owner, or staff holding `orgs.EnterAny` and `orgs.Delete` given globally, brings one back within `ORGS_DELETE_GRACE` (`ErrNoOwner` for one deleted with its last member: `orgs:restore --owner=<user-id> <slug>`). Staff and `ErrNoOwner` since v0.9 |
| `orgs.RunDue(ctx)` | Carries out due transfers, ends lapsed changes, purges deleted orgs past their grace: `orgs.Due{Transferred, Lapsed, Purged}` |

`Change.Kind` is `orgs.ChangeTransfer` or `orgs.ChangeDeletion`;
`Change.State` is `orgs.AwaitingApproval`, `orgs.AwaitingAcceptance`,
`orgs.AwaitingConfirmation` or `orgs.Waiting`.

## Permissions and roles

| Name | Value | Allows |
|---|---|---|
| `orgs.OwnerRole` | `org-owner` | Every permission in the org, the app's included |
| `orgs.AdminRole` | `org-admin` | The same, but `orgs.Delete` and `orgs.Transfer`; can't make or remove owners |
| `orgs.Manage` | `orgs.manage` | Renaming the org |
| `orgs.ManageMembers` | `orgs.members` | Giving and taking the org's roles, removing members |
| `orgs.ManageTeams` | `orgs.teams` | Managing teams |
| `orgs.InviteMembers` | `orgs.invite` | Inviting, where it is given (the org, or a resource) |
| `orgs.Delete`, `orgs.Transfer` | `orgs.delete`, `orgs.transfer` | Deleting, transferring: owners only |
| `orgs.EnterAny` | `orgs.enter-any` | Given globally: site staff enter any org, logged, with their global roles' permissions there; with `orgs.Delete` (or `orgs.Transfer`) given globally too, they restore a deleted org and cancel a pending deletion (or transfer), since v0.9. The [admin](../guides/admin.md#6-manage-organizations)'s org pages need it |

## Errors

Errors with a status can be returned by a handler as they are.

| Error | Status | When |
|---|---|---|
| `orgs.ErrNoOrg`, `orgs.ErrNoUser` | 500 | A statement on an owned model with no current org; on a resource or child with no user |
| `orgs.ErrRawSQL` | 500 | SQL by hand names an owned table outside `Unfiltered` |
| `orgs.ErrInvalidSlug`, `orgs.ErrInvalidName`, `orgs.ErrInvalidEmail`, `orgs.ErrSlugMismatch`, `orgs.ErrTeamOwner` | 422 | Bad input |
| `orgs.ErrSlugTaken`, `orgs.ErrLastOwner`, `orgs.ErrPersonalOrg`, `orgs.ErrChangePending`, `orgs.ErrOwnersChanged`, `orgs.ErrNoOwner` (since v0.9) | 409 | A conflict |
| `orgs.ErrEmailNotVerified`, `orgs.ErrWrongEmail` | 403 | The address isn't verified, or isn't the invited one |
| `orgs.ErrNotMember`, `orgs.ErrInvitationInvalid`, `orgs.ErrNoChange` | 404 | No seat; no such pending invitation; no such step pending |
| `auth.ErrNotReauthenticated` (package auth) | 403 | A step of a transfer or a deletion, or a change of another user's owner role, without the acting user's `a.Reauthenticate` in the request; an API may answer it as a 422 on its `password` field |

## Events

Emitted when the app has an event bus, and written to the audit log
(`orgs.<what>`, the org as the subject) when it has one, in the change's
transaction.

| Event | When |
|---|---|
| `OrgCreated`, `OrgRenamed`, `OrgDeleted`, `OrgRestored`, `OrgPurged` | The org's life |
| `MemberAdded`, `MemberRemoved`, `RolesChanged` | A seat given or taken; roles changed (a user's or a team's) |
| `TeamCreated`, `TeamRenamed`, `TeamDeleted`, `TeamMembersChanged` | Teams |
| `InvitationCreated`, `InvitationAccepted`, `InvitationDeclined`, `InvitationResent`, `InvitationRevoked` | Invitations |
| `TransferStarted`, `TransferApproved`, `TransferAccepted`, `TransferConfirmed`, `TransferCompleted`, `DeletionStarted`, `ChangeCanceled` | Transfers and deletions |
| `StaffEntered` | Staff holding `orgs.EnterAny` entered an org, once per session, org and user |

## Emails

`orgs.InvitationMail` (catalog `orgs.invitation.*`) and `orgs.Notice`
(catalog `orgs.notice.<kind>.*`, `Kind` one of the `orgs.Notice…`
constants), in the framework's catalog, queued when the app has a queue
and sent once the change's transaction commits. Replace them with
`o.SetInvitationMail` and `o.SetNoticeMail`.

## Commands

`orgs:list`, `orgs:show`, `orgs:assign`, `orgs:unassign`, `orgs:personal`,
`orgs:invitations:prune`, `orgs:run-due`, `orgs:restore`: see the
[CLI reference](cli.md).

## Checks

`security:check`'s rules `orgs.raw-sql` and `orgs.unfiltered`, and
`doctor`'s `orgs` check: see
[Check your app's security](../guides/security-check.md).
