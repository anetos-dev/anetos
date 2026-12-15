---
title: Organizations
since: v0.8.0
group: "Accounts and security"
weight: 403
---

# Organizations

How package `orgs` keeps each organization's data its own: who is in an
org, what they may see in it, and how the database is kept from handing
one org's rows to another.

```mermaid
flowchart LR
    U["request<br/>/orgs/acme/projects/7"] --> G["o.Group's middleware<br/>finds acme, checks the seat"]
    G -->|"not a member: 404"| X["404"]
    G --> H["handler<br/>db.Find[Project](c, 7)"]
    H --> F["package db's filters<br/>org_id = acme<br/>and id in the user's visible projects"]
    F --> D[("database")]
    R["rbac: the user's grants<br/>on acme and its projects"] --> F
```

## Orgs, members and roles

An org is one level, never nested: a customer, a company, a team that
signs up together. It has a **slug**, its name in URLs (`acme`), which
never changes and is unique across the site until the org is purged,
and a **name**, which its owners can change.

A user is a **member** of an org when they have a **seat** in it, a row
of `org_members`. The seat comes with the user's first role in the org,
or their first team, and goes with the last: package `orgs` keeps the
two together, which is why roles in an org are given through it
(`orgs.Assign`, `orgs.Sync`, `orgs.RemoveMember`) and never with rbac's
functions, which refuse to.

Access in an org is rbac's [roles and permissions](roles-and-permissions.md),
given in the org's scope (`org:3`) or in one of its resources' chain
(`org:3/project:7`):

- The org's **owners** (`orgs.OwnerRole`) hold every permission in it,
  the app's included; its **admins** (`orgs.AdminRole`) the same but
  deleting and transferring it. Only owners make or unmake owners, and
  an org always keeps one (`orgs.ErrLastOwner`).
- The app's roles, given on the org (a "member" who may create
  projects) or on a resource (a project's "lead").
- **Teams**: groups of the org's members, given roles together. A
  member of a team has what the team has.

A member with roles on some of the org's resources only, and none on
the org, is a **guest**: someone invited to one project, or on a team
given roles on a few. The generated pages (`make:orgs`, `make:crud
--org`) show a guest those resources and nothing else of the org's (no
open resource, shared data, members or teams), since v0.9; with
package `orgs` alone, what a guest sees is the app's choice (rbac's
`DeclareOpenResource` shows every member an open kind, guests
included).

A user's global roles stop at an org's edge: a site administrator has
no access to customers' orgs. Site staff who must go in hold
`orgs.EnterAny`, given globally; each entry is logged and emitted
(`orgs.StaffEntered`).

Every user has a **personal org** by default (`ORGS_PERSONAL`), created
by the app at registration (`orgs.CreatePersonal`), with a generated
slug (`u-` and random characters, so no username shows in URLs). It
always keeps its user as an owner, isn't transferred, and is deleted
with them.

## Three kinds of data

An app's models are the org's when they embed `orgs.Owned` (the
`org_id` column) and are listed with `o.Own`. They come in three kinds:

| Kind | Example | A user sees |
|---|---|---|
| Owned | The org's labels, its settings | Every row of the org's |
| Resource (`ScopeKind`) | Projects | Those they may view: their view permission on the resource's chain (an org-wide role shows them all) |
| Child of a resource (`orgs:"resource"`) | A project's tasks | Those of the resources they see |

The view permission of a resource is declared with rbac's
`reg.DeclareResource("project", orgs.Kind, ViewProjects)`.

## The filters

Package db filters every statement on an org-owned model, without the
handler naming the org or the user: queries, `Find`, `First`,
`Paginate`, counts and aggregates, updates and deletes (by row or in
bulk), upserts, relations loaded with `With` and filtered with
`WhereHas`, pivots, full-text and vector search, and the `exists` and
`unique` validation rules. A row the user can't
see is "not found" (404), never "forbidden", so its existence isn't
confirmed. An insert gets the current org's `org_id`; another org's is
refused, and so is a child under a resource the user can't see.

The filters fail closed:

- With no current org, every statement on an org-owned model fails
  (`orgs.ErrNoOrg`, a 500): forgetting the org is a bug, not every
  org's rows.
- With no user, every statement on a resource or a child fails, but in
  `orgs.In` and `orgs.Each` (below).
- A model embedding `orgs.Owned` that isn't listed with `o.Own`, or a
  struct mapping an owned table without embedding it, fails every
  statement.
- SQL written by hand (`db.Raw`, `db.Exec`, a query's `Join`,
  `WhereRaw`, `OrderRaw`, `SetRaw`) that names an org-owned table is
  refused (`orgs.ErrRawSQL`): the filters can't see inside it.

The database guards the same edge: `orgs.OwnedColumns` adds `org_id`
with its foreign key, and `orgs.References` makes a child's foreign key
`(org_id, project_id)`, so a row can't point at another org's even past
the filters.

### Working outside a request

Code outside a request picks its org explicitly:

| Function | Package db shows | For |
|---|---|---|
| `orgs.As(ctx, org, userID)` | The org's rows that user may see, as in their request | Seeders, tests, commands acting for someone |
| `orgs.In(ctx, org)` | Every row of the org | Seeders, factories, commands acting on an org as a whole |
| `orgs.Each(ctx, fn)` | Every row of each org in turn | Scheduled tasks and commands that act on every org |
| `orgs.Unfiltered(ctx, reason)` | Every org's rows, and SQL by hand | Upkeep across orgs; logged with its caller |

`orgs.Unfiltered` and SQL written by hand are the escape hatches:
`security:check` reports every `orgs.Unfiltered` (rule
`orgs.unfiltered`) and every SQL written by hand that names an
org-owned table outside it (rule `orgs.raw-sql`). `orgs.In` and
`orgs.Each` aren't reported, but they lift the per-user filter, and a
limited token's limit: keep them out of handlers, where the request
already has its org and user. `doctor` checks members against their
grants and the owned tables' columns and keys. See
[Check your app's security](../guides/security-check.md).

Queue jobs and async event listeners keep the org and the user of the
work that started them: when they run, the user must still have a seat,
and their grants are read again.

## The current org

`o.Group(r)` is the router of an org's pages. With the path strategy
(`ORGS_STRATEGY=path`, the default) the org comes from the path,
`/orgs/{org}/…`; with `subdomain`, from the host, `{org}.example.com`.
Its middleware finds the org by its slug and lets in its members only:
anyone else gets a 404, so slugs can't be probed. Route URLs in the
org's pages fill `{org}` from the current org, so handlers and
templates never pass it; `orgs.URL` links into an org from outside it.

## Invitations

An invitation asks someone into an org by email, with roles on the org,
roles on one of its resources, or a seat in a team. Its token is in the
email's link, after `#`, which browsers don't send, and is stored as a
hash, used once and expiring (`ORGS_INVITE_TTL`, 7 days). Accepting
needs a logged-in user whose verified address is the invited one; the
inviter must still be allowed to give what it gives. See
[Invite people to an org](../guides/org-invitations.md).

## Transfer and deletion

The two changes that can't be undone by the org's own members are slow
on purpose. Each step but canceling needs the user's password (and
two-factor code) in that step's own request, so a stolen session can't
take one (but for users without a password, who log in only with Google
or GitHub: a recent login counts for them); each is emailed, and written
to the audit log when the app has one.

```mermaid
stateDiagram-v2
    [*] --> awaiting_approval: an owner starts (types the slug)
    [*] --> awaiting_acceptance: no other owner
    awaiting_approval --> awaiting_acceptance: another owner approves
    awaiting_acceptance --> awaiting_confirmation: the recipient accepts
    awaiting_confirmation --> waiting: the owner confirms
    waiting --> [*]: after ORGS_TRANSFER_WAIT, orgs:run-due transfers
```

A transfer makes the recipient the org's only owner, and removes its
members, teams, invitations and limited tokens: the org starts clean,
its data stays. Any step can be canceled, by its starter, its recipient
or any owner, until it happens. A deletion waits for another owner's
approval the same way; the org is then "not found" to everyone, its
owners may restore it for `ORGS_DELETE_GRACE` (30 days), and
`orgs:run-due` purges it after: its rows in every owned table, its
grants, teams and members. Its slug is free again; the audit log keeps
its entries. See [Transfer and delete orgs](../guides/org-transfer-and-deletion.md).

## Guarantees and trade-offs

- **Visibility is a list.** A resource's filter is `id IN (…)` of the
  IDs the user's grants name, read once per operation, not a subquery
  repeating rbac's rules in SQL. A user given roles on thousands of
  projects one by one makes long lists: give them an org-wide role or a
  team instead.
- **Unique keys include `org_id`.** A unique key without it lets one
  org learn of another's values ("taken"); `doctor` warns.
- **What the filters don't cover is yours.** Files on disk, cache keys,
  search indexes outside the database, and outside services are the
  app's to keep per org; `o.BeforePurge` is where a purge deletes them.
- **A 404, not a 403, across orgs.** Your checks should keep that: find
  a thing in the org before checking rbac on it (an rbac check on
  another org's team answers 403).

## See also

- [Generate organizations](../guides/organizations-generated.md) with
  `make:orgs` (since v0.9), in a project of any stack and its
  single-page app, and [an org's data](../guides/org-data-generated.md)
  with `make:crud --org`.
- [Manage organizations](../guides/admin.md#6-manage-organizations) in
  the admin: staff holding `orgs.EnterAny` see every org and its
  records, and act where support needs to.
- [Add organizations](../guides/add-organizations.md), step by step, with
  [`examples/orgs`](../../../examples/orgs).
- [Invite people to an org](../guides/org-invitations.md) and
  [Transfer and delete orgs](../guides/org-transfer-and-deletion.md).
- [The orgs reference](../reference/orgs.md) and its
  [settings](../reference/configuration.md#organizations).
