<p align="center">
  <img alt="Anetos" src=".github/assets/anetos-logo-neutral.svg" width="320">
</p>

<p align="center">
  <a href="https://github.com/anetos-dev/anetos/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/anetos-dev/anetos/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://pkg.go.dev/anetos.dev/anetos"><img alt="Go Reference" src="https://pkg.go.dev/badge/anetos.dev/anetos.svg"></a>
  <a href="https://codecov.io/gh/anetos-dev/anetos"><img alt="Coverage" src="https://codecov.io/gh/anetos-dev/anetos/graph/badge.svg?branch=main"></a>
</p>

> *Anetos* (Greek άνετος, "at ease, comfortable"; say **AH-neh-tos**).
> Module `anetos.dev/anetos`, command `anetos`.

A new, batteries-included Go web framework: easy to start with, easy to
extend, and easy to run. It's built the Go way: typed, `net/http`-compatible,
code generation instead of runtime magic, and a supervised runtime where HTTP,
queue workers, pub/sub listeners and the scheduler run together in **one
binary**.

**Status:** early. v0.9.1 is the latest release, and v0.5.0 was the
first public one: it installs with `go install`, and the [upgrade
guides](docs/site/upgrade/) say what changes between releases. APIs
will still change before v1.

- **v0.1, the foundation:** the app, configuration, runtime
  supervisor, HTTP layer, validation, data layer with relations,
  migrations, model code generation, views, sessions, forms, the CLI and
  testing helpers.
- **v0.2, the batteries:** the cache, server-side sessions and rate
  limiting, authentication, social login, queues, events, pub/sub
  listeners, the scheduler, mail, file storage, plugins (`anetos add`),
  test fakes, N+1 detection and `anetos make:auth`;
  [`examples/saas`](examples/saas) runs them as one binary or split by
  process type.
- **v0.3, search, AI and the starter experience:** full-text search and
  search by meaning with hybrid ranking (PostgreSQL with pgvector,
  MariaDB 11.7+ or SQLite); AI with Anthropic, OpenAI (and compatible
  servers) and Gemini: typed calls, tools that run as the user, agents,
  stored conversations, streaming, budgets and a test fake
  ([`examples/assistant`](examples/assistant)); roles and permissions,
  global and per team ([`examples/rbac`](examples/rbac));
  internationalization, with Bangla, French and Spanish translations of
  the framework ([`examples/i18n`](examples/i18n)); an audit log and
  soft deletes ([`examples/audit`](examples/audit)); the admin (module
  `anetos.dev/anetos/admin`, [`examples/admin`](examples/admin)) with
  two-factor authentication; account settings; Google Cloud Storage; `anetos
  build`, a Dockerfile and a systemd unit
  ([Deploy](docs/site/guides/deployment.md)); a starter theme,
  `make:crud` and error pages in the app's layout; a security review
  ([checklist](docs/security/checklist.md), [SECURITY.md](SECURITY.md))
  and a `doctor` command in every app; [benchmarks](docs/benchmarks/v0.3.md)
  against plain `net/http`, chi, Gin and Echo, with CI holding every
  change to allocation budgets.
- **v0.4, the API stack:** `anetos new --stack=api`, an app that serves
  JSON only; accounts that log in with API tokens, with two-factor
  codes and abilities; `make:crud` JSON endpoints with pages, sorting
  and filters; typed results with the route's status; an OpenAPI 3.1
  description generated from the handlers, served and checked in a
  test ([`examples/bookmarks`](examples/bookmarks)).
- **v0.5, the first public release:** installs from the module proxy
  with `go install`; interface components in every web project
  (`views/ui`) and a choice of CSS framework (Pico, Bootstrap, Bulma,
  Tailwind CSS or none; `css:use` switches); one vocabulary across
  settings, commands and the API, with a
  [glossary](docs/site/concepts/glossary.md); projects ready for
  coding agents (`AGENTS.md`, skills, the docs offline in the tool,
  `anetos check`, the app describing itself as JSON, an MCP server,
  `llms.txt`;
  [guide](docs/site/getting-started/coding-agents.md)); a security
  check of the app's code, dependencies, routes, settings and running
  site
  (`security:check`, with
  reports for GitHub's code scanning;
  [guide](docs/site/guides/security-check.md));
  contributor docs, governance and a code of conduct
  ([Contributing](#contributing)).
- **v0.6, frontends:** pages written as React, Svelte or Vue
  components and rendered by Inertia, with the Go side unchanged
  (`anetos new --stack=react`, `svelte` or `vue`; `make:auth` and
  `make:crud` write the stack's pages); Vite for web projects;
  TypeScript types and a client generated from the Go code; a
  single-page app served by an API project's binary and logged in
  with a session cookie ([`examples/spa`](examples/spa)); guides for
  each stack, for moving from htmx, and for deploying to cloud
  platforms ([Frontends](docs/site/concepts/frontends.md)).
- **v0.7, single-page apps and CSS frameworks everywhere:** an API
  project with a React, Vue or Svelte single-page app (`anetos new
  --stack=api --frontend=react`, `vue` or `svelte`), with `make:auth`'s
  and `make:crud`'s pages, logged in with a session cookie and served
  by its binary ([Build a single-page
  app](docs/site/guides/spa.md)); the six CSS frameworks for the
  react, svelte and vue stacks and the SPAs (`--css`, `css:use`); a
  language switcher in every page stack; validation messages that name
  a form's fields in the page's language.
- **v0.8, organizations, the foundations:** package `orgs`: members
  with roles on the org and its resources, teams, personal orgs,
  invitations, a guarded transfer and deletion, API tokens limited to
  one resource; each org's data kept its own by package db, which
  filters every statement on an org's models and fails closed;
  `security:check` and `doctor` report what the filters can't cover;
  rbac's chains, tenants and groups
  ([`examples/orgs`](examples/orgs),
  [Add organizations](docs/site/guides/add-organizations.md)).
- **v0.9, organizations, generated:** `make:orgs` in every stack and
  single-page app (the user's orgs, an org's members and roles, teams,
  invitations, transfer and deletion, or their JSON endpoints, with the
  app's roles and tests); org-owned resources with `make:crud --org`,
  their people, invitations and API tokens on their pages (also open
  and shared kinds, and children with `--parent`); guests who see only what
  they're given; the orgs and org-owned records in the admin
  (`admin.Orgs`); the `anetos-orgs` skill for coding agents
  ([Generate organizations](docs/site/guides/organizations-generated.md),
  [Upgrading to v0.9](docs/site/upgrade/v0.9.md)).

The [tutorial](docs/site/getting-started/tutorial/README.md) builds an
issue tracker step by step, and [`examples/tracker`](examples/tracker),
the reference app, is a bigger one; the
[API tutorial](docs/site/getting-started/build-an-api.md) builds
[`examples/bookmarks`](examples/bookmarks), a JSON API. The docs are at
[docs.anetos.dev](https://docs.anetos.dev).

## Documents

- [Planning & roadmap](docs/planning/roadmap.md): vision, milestones v0.1–v0.9, work packages, risks
- [Design document](docs/design/design.md): architecture, principles and decisions
- [Documentation guide](docs/contributing/documentation-guide.md): how docs are written alongside code
- [API guidelines](docs/contributing/api-guidelines.md): how the public API is named, shaped and changed; `api/` lists it
- [Releasing](docs/contributing/releasing.md): how the modules are versioned, tagged and published
- [Benchmarks](docs/benchmarks/README.md): overhead compared with plain `net/http`

## Developer experience

```bash
go install anetos.dev/anetos/cli/cmd/anetos@latest  # the anetos command (Go 1.26+)

anetos new blog && cd blog # templ views in a starter theme (light/dark), sessions, CSRF, SQLite
go tool anetos make:crud Post title:string body:text published:bool  # pages to list, show, create, edit, delete
go tool anetos make:auth   # accounts: password, Google, GitHub, API tokens
go tool anetos make:orgs   # organizations: members, teams, invitations; make:crud … --org for their data
go tool anetos make:admin  # an admin at /admin; make:admin-resource Post adds posts
go run . migrate
go tool anetos css:use pico # restyle the app's pages: Pico, Bootstrap, Bulma, Tailwind CSS or none
go tool anetos dev         # rebuild and reload on every change
go tool anetos check       # generate, build, vet, test, doctor, security: does it work?
go tool anetos docs queues # the docs at your Anetos version, offline

go tool anetos build       # bin/blog: one static binary, everything in it
./bin/blog                 # everything: web, queue workers and the scheduler
./bin/blog run --only=web # or split by process type when you scale
./bin/blog run --only=worker
./bin/blog doctor          # unsafe settings, pending migrations
./bin/blog help            # migrate, route:list, your own commands, …
docker build -t blog .     # or the image, from the generated Dockerfile

anetos new shop --stack=api # or JSON only: routes under /api/v1, errors as problem details,
                            # an OpenAPI 3.1 description (openapi.json) a test keeps current;
                            # there, make:auth writes accounts that log in with API tokens,
                            # and make:crud JSON endpoints (pages, sorting, filters)
```

## Contributing

Issues, questions and pull requests are welcome. Read
[CONTRIBUTING.md](CONTRIBUTING.md) first; questions go to
[Discussions](https://github.com/anetos-dev/anetos/discussions), and
vulnerabilities privately, as [SECURITY.md](SECURITY.md) says.
[GOVERNANCE.md](GOVERNANCE.md) says how decisions are made, and everyone
follows the
[code of conduct](https://github.com/anetos-dev/.github/blob/main/CODE_OF_CONDUCT.md).

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
