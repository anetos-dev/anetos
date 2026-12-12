# Orgs: organizations by hand

A web app where people work in organizations, each seeing only its own
data, made with `anetos new` and `anetos make:auth`, then package `orgs`
added by hand:

- **Organizations** (`/orgs`): every user has a personal one, made at
  registration; anyone with a verified address creates more. An org's
  pages are under `/orgs/<slug>/`, open to its members only (404 to
  everyone else).
- **Projects and their tasks** (made with `make:crud`, then moved into
  the org): package db filters every query, so a user finds only the
  projects of the org they may view, and those projects' tasks. The
  handlers name no org and no grant.
- **Roles**: on the org (owner, admin, member) and on a project (lead,
  contributor, viewer) ([`app/access`](app/access/access.go)); the org's
  owners and admins hold every permission in it.
- **Teams**: groups of members, given roles on projects together.
- **Invitations**: into the org (a role, or a team) or to one project,
  by email; the link's page posts its token, which stays after `#`.
- **Transfer and deletion**: each step takes the password (and the
  two-factor code) in its own request; another owner approves; a
  transfer happens a day after its confirmation, and a deleted org can
  be restored for 30 days.
- **API tokens limited to a project** (`/api/orgs/<slug>/projects/<id>/tasks`).

Every member sees the org's members and teams pages, a guest invited to
one project included; an app that keeps its directory from guests
checks a permission there.

[`orgs.go`](orgs.go) sets it up; [`routes/orgs.go`](routes/orgs.go) has
the routes; [`database/demo`](database/demo/demo.go) makes two orgs with
their people. The guide [Add organizations](../../docs/site/guides/add-organizations.md)
explains it step by step.

## Run it

```sh
cp .env.example .env
go tool anetos key:generate   # APP_KEY
go run . migrate
go run . db:seed              # Acme and Globex, their people and projects
go tool anetos dev            # http://localhost:8080
```

Log in as `ada@example.com` (Acme's owner), `bob@example.com` (a member
who leads the website), `eve@example.com` (on the Design team) or
`carl@example.com` (Globex's owner), each with the password `password`,
and compare what each sees. Emails, invitations included, go to the log
(`MAIL_DRIVER=log`).

## Tests

```sh
go test ./...
DB_DRIVER=postgres DB_URL="postgres://postgres@localhost/orgs_test?sslmode=disable" go test ./...
DB_DRIVER=mysql DB_URL="root@tcp(localhost:3306)/orgs_test?parseTime=true" go test ./...
```

[`isolation_test.go`](isolation_test.go) calls every route of
[`routes/orgs.go`](routes/orgs.go), proving that none crosses orgs and
none reaches a user without a grant, IDs in forms included; it fails for
a route it doesn't test. [`flows_test.go`](flows_test.go)
follows invitations, transfers (canceled at each step) and deletions
(restored, purged) from end to end.
