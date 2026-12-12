---
title: Roles and permissions
since: v0.3.0
group: "Accounts and security"
weight: 401
---

# Roles and permissions

How package `auth/rbac` decides what a user may do, and where it keeps
what it needs.

```mermaid
flowchart LR
    C["code<br/>permissions (constants)<br/>roles"] --> R["Registry<br/>(rbac.New)"]
    D["database<br/>rbac_grants: user, scope, role or permission<br/>rbac_roles: roles administrators add"] -->|"one query per user<br/>per operation"| G["the user's grants"]
    R --> G
    T["API token's abilities"] -->|narrows| G
    G --> Q{"rbac.CanIn(ctx, team:42, projects.create)"}
```

## Permissions in code, grants in the database

Permissions are what the code checks, so they live in the code: typed
constants, declared once and passed to `rbac.New`. A misspelled
constant doesn't compile, and checking a permission that isn't declared
(a string, say) is reported as a bug (an error, a 500), never as a quiet
"no".

Roles are sets of permissions. Those the app is built around (owner,
member, admin) are declared in code too, and need no syncing: they're
not in the database. Administrators can add their own at run time,
stored in `rbac_roles`, but only from declared permissions: a role of
the database can't invent a permission the code doesn't check, and only
code can declare a super role, which has every permission. A role
removed from the code allows nothing to those who still have it
(`rbac:roles` lists them), and creating a role of the database with its
name takes it from them first, so it doesn't come back to life. A role
declared in code replaces a stored one of the same name.

Who has what is data: `rbac_grants` holds one row per user, scope and
role (or single permission). A user is identified by the `AuthID` of
package `auth`, so any user type works, and the tables don't reference
the users table. User IDs and scopes compare exactly on every database:
on MySQL and MariaDB, whose text comparisons ignore case, accents and
trailing spaces, the columns are binary.

## Scopes

Every grant has a scope: global, or one such as `team:42`, made by
`rbac.ScopeOf(kind, id)`. A grant applies in its scope only, except a
global one, which applies in every scope: an administrator is an
administrator in every team.

Since v0.8, a scope can also be a chain: a resource's scope with those
it lives in, outermost first, `rbac.ChainOf(org, project)` or
`org:3/project:7`. A check in a chain passes by a grant in any of its
scopes, so an org's admins may edit its projects and someone given a
role on one project may edit that one. A grant given in a chain is
stored on its last scope. The chain is given by the code that checks,
from the record it loaded: there is no table of parents, and a project
that moves changes its chain, not its grants.

## Tenants

An org whose data belongs to its customer is a tenant. Declaring its
kind (`reg.DeclareTenant("org", EnterAnyOrg)`) and the kinds that live
in it (`reg.DeclareResource("project", "org", ViewProjects)`) changes
two things in their scopes. Global grants stop at the org's edge: a
site administrator doesn't see a customer's projects by being one, but
a user holding the entry permission (`EnterAnyOrg`, support staff, and
super roles) does, with what their global roles allow. And every grant
and check there must name the org: a check in a bare `project:7`, which
would skip the org's grants, is an error, and a grant there is refused,
so removing everything given in an org (`rbac.RemoveTenant`) misses
nothing. Each resource kind names the permission that shows it in
lists; `g.Visible(org, "project")` says which ones the user sees.

## Groups

Since v0.8, a group (an org's team, say) is given roles as a user is,
and its members have them, with their own: a user's permissions in a
scope are the union of everything they and their groups were given
there. A group belongs to a tenant, or to none, and gets grants only in
its tenant's scopes; it holds users, not other groups. Someone may
change who is in a group only if they could give everything it has
(`rbac.AuthorizeGroup`).

## Members without a table

A scope is just a key, so a team's members need no table of their own:
they're the users with a role in its scope, and a user's teams are the
scopes of kind `team` they have a grant in. Nor does it know whether the
team exists: grants in a team's scope apply to whichever team has its
ID, so give them only in existing teams, and remove them
(`rbac.RemoveScope`) when a team is deleted.

## When grants are read

A user's grants (every scope's) are read in two queries (their own, and
their groups'; a third when they are in groups, and one more when they
have roles of the database), the first time a request, a job, a
listener or a tool call checks them, and kept until it ends: a page that
checks a dozen permissions in a dozen teams reads them once. Adding a
user to a group, or taking them out, drops that user's from the
operation's cache; changing what a group was given, or deleting it,
drops everyone's, since any member's may change. An operation started inside
another (a tool call in a request, a job run synchronously) shares them.
Changes made through the package in that operation are seen at once;
others are seen by the next one. What a transaction reads is kept only
once it commits, so a rolled-back grant never lingers; checks inside a
transaction read each time, so check before a loop that runs in one. Outside an operation (a
command, a test's own context), every check reads again. This suits users with grants in up to a few thousand
scopes; staff who see everything get a global role instead of one in
each team.

## Who asks

The package functions (`rbac.Can`, `rbac.AuthorizeIn`, `rbac.Require`…)
check the request's logged-in user, as package `auth` finds them, in the
context. Anything that has the request's context can ask: handlers,
templates, policies, and the tools an AI model calls, which run with the
context of the call, so a model can't do more than its user. Jobs and
other code without a logged-in user check a user by ID: `rbac.Of(ctx,
id)`.

A request logged in with an API token may use only the permissions that
are also the token's abilities (a token with `*` has its user's). A
permission's name is the ability, so a token made with
`projects.view` can view projects, whatever roles its user has. Role
checks (`rbac.HasRole`, `Grants.Roles`) see no roles for a token without
`*`, since a role says nothing about what the token was given; gate
actions with permissions.

A token can also be limited to one resource (`auth.LimitTo`, a
project's chain from its org). Its checks then pass only in that
project's chain, with what its user may do there: an org's admin's
token limited to one project can edit that project, not the org's
settings or its other projects, and a global check, staff's entry
included, fails. `Grants.Visible` lists only that project, so package
`orgs` shows the token nothing else of the org.

## Giving roles safely

A user who may manage a team's members could give a role with more than
they have. `rbac.AuthorizeRole(ctx, scope, role)` refuses unless the
logged-in user has, in that scope, every permission the role allows (and
is super there, for a super role): an owner can make owners, not
administrators. `rbac.AuthorizeRolesOf(ctx, scope, userID)` applies the
same rule to the roles someone has, before changing or removing them, so
a user who may manage members can't demote an owner unless they could
make one. Neither replaces the check that the user may manage members at
all, which is one of the app's permissions. Both compare permissions,
not names: a role without permissions is anyone's to give, so gate
actions with permissions, not role names.

## Roles or policies

Policies (`auth.Authorize`) decide from the thing acted on: an author
edits their own posts. Roles decide from who the user is: an editor
edits every post in the team. Apps use both, and a policy can ask about
roles: `return p.AuthorID == u.ID || rbac.CanIn(ctx, teamScope(p.TeamID), EditPosts)`.

## Not in scope

Stored parents of scopes (a chain is given by the code that checks),
groups in groups, roles inheriting from roles, permissions with
wildcards, roles that one org defines for itself, conditions on a
grant, and denying a permission a role allows are out of scope.

## See also

- [Roles and permissions](../guides/roles-and-permissions.md)
- [Organizations](organizations.md): tenants built on these roles
- [Authentication and authorization](authentication.md)
- [Authentication reference](../reference/auth.md#roles-and-permissions)
