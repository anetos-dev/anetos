# Anetos — Planning & Roadmap

> **Name.** *Anetos*, from Greek άνετος ("at ease, comfortable"), said
> AH-neh-tos. Module `anetos.dev/anetos`, GitHub org `anetos-dev`, site
> anetos.dev, command `anetos` (chosen at [M1](#v03--search-ai--starter-experience), design D185).

| | |
|---|---|
| **Status** | v0.9.0 released 2026-12-16 (v0.5.0, 2026-10-25, was the first public release): organizations, generated in every stack (#31); next, v1.0 through v0.9.x patches (`v1-plan.md`) |
| **Owner** | Samiul Hoque |
| **Last updated** | 2026-12-16 |
| **Related** | [Design document](../design/design.md) · [Documentation guide](../contributing/documentation-guide.md) |

---

## 1. Vision

Anetos is a new, open-source Go web framework that is easy to use and adopt,
easy to extend, highly manageable, and harnesses the power of Go: create a
project with one command, build CRUD and complex applications quickly, add
capabilities by installing packages, and deploy easily. It does this **the Go
way**. It uses static types instead of
runtime magic and code generation instead of reflection. It stays compatible
with the standard library, and the whole application ships as a single binary.

Anetos isn't a port of another framework, nor aimed at one framework's
developers: it uses ideas and names that many frameworks share, so developers
from anywhere feel at home, and makes its own decisions the Go way.

What makes Anetos different from other Go frameworks is that **concurrency is a
core feature, not something you add yourself**. HTTP, queue workers, pub/sub
listeners and the scheduler all run as supervised goroutines inside one
process. They share config, database and logging, and they shut down together
gracefully.

## 2. Goals

1. **Zero to running in one command.** `anetos new blog && cd blog && anetos dev`
   gives you a working app with a database (SQLite by default), migrations and
   hot reload. Nothing else needs installing.
2. **Comfortable CRUD.** A data layer good enough that raw SQL is something you
   *choose*, not something you *need*: relationships, eager loading, scopes,
   soft deletes, pagination, transactions and migrations.
3. **Swappable drivers.** The database, cache, queue, mail, storage, session
   and pub/sub backends are each chosen through `.env`, behind small
   interfaces.
4. **Go-native concurrency.** Workers, listeners, events and the scheduler are
   first-class, typed and supervised.
5. **An open ecosystem.** Third-party packages register routes, migrations,
   config, commands, workers and listeners through one plugin interface and
   one command (`anetos add`).
6. **Single-binary deployment.** Templates, assets and migrations are embedded,
   and one binary runs every role.
7. **Fast by construction.** No reflection in the request path, and benchmarks
   are checked in CI.
8. **Documented as it's built.** No feature is finished until it's documented
   (see the [documentation guide](../contributing/documentation-guide.md)).

## 3. Non-goals

- **Not a port of another framework.** No facades, no global state, no magic
  methods, and no copying of another framework's directory structure for its
  own sake.
- **No custom template language.** We use templ (Plush was a lesson learned).
- **No per-request reflection** in hot paths. Reflection is allowed only at
  startup or registration time.
- **Not a microservices toolkit** (go-kit, Kratos). Anetos targets
  applications. It can still run as a service, but that isn't the design
  centre.
- **No admin panel, debug dashboard or WebSockets before v1.0.** These are in
  the backlog.
- **No attempt to support every driver.** The core ships a few, and plugins
  cover the rest.
- **Not an LLM framework.** The `ai` package connects models to the app
  (typed output, tools, queues, storage, tests); it has no orchestration
  graphs, prompt-template language or vector database of its own.

## 4. Target users

- Go developers who want batteries included without assembling 15 libraries.
- Developers coming to Go from other languages and frameworks who want Go's
  performance and deployment model without giving up productivity.
- Small teams building CRUD-heavy products, internal tools and SaaS back ends,
  including ones that consume event streams (pub/sub, queues).

---

## 5. Release plan

### Versioning rules

- We follow [Semantic Versioning](https://semver.org). Before 1.0, a **minor**
  version (`v0.N.0`) marks a milestone, and **patch** versions (`v0.N.x`)
  extend it.
- **Extending a milestone.** While v0.1 is the latest release, anything added to
  the foundation ships as `v0.1.1`, `v0.1.2` and so on. **Once `v0.2.0` is
  tagged, all further work (including foundation additions) ships as `v0.2.x`.**
  This is how Go modules work: `go get @latest` takes the highest version, so a
  `v0.1.3` tagged after `v0.2.0` would never reach users on the main line. We
  only tag an older line if we deliberately maintain a release branch for it
  (for example, a security fix).
- Breaking changes are allowed before 1.0, but each one must be listed in the
  CHANGELOG with migration notes and an upgrade guide (see the documentation
  guide). From v0.5, a renamed or removed identifier is first deprecated for
  one minor release, with `//go:fix inline` where it applies, and removed in
  the next (design D309).
- **On the way to v1.0** (from v0.9.0, design D571): the releases are
  v0.9.x patches, one after each work package of the v1.0 plan; each only
  adds and deprecates, and v1.0.0 removes every name deprecated since,
  with one upgrade guide.
- We stay below `v2` for as long as possible. In Go, `v2+` requires a `/v2`
  import path, which is disruptive for users.
- Driver modules are versioned and tagged independently, for example
  `drivers/redis/v0.2.0`.

### Overview

| Version | Theme | Audience | Headline outcome |
|---|---|---|---|
| **v0.1** | Foundation | Us | Build a CRUD app with forms, validation, a DB and migrations using only the docs |
| **v0.2** | Batteries | Us + early testers | Auth, social login, queues, events, pub/sub listeners, scheduler, mail, storage, plugins |
| **v0.3** | Search, AI & starter experience | Us + early testers | Full-text search, AI-capable apps (typed LLM calls, tools, streaming), roles and permissions, an admin, a deploy story, and a new app that looks finished (theme, `make:crud`) |
| **v0.4** | API stack | Us + early testers | API-only apps: `anetos new --stack=api`, token auth endpoints, JSON CRUD, an OpenAPI spec generated from typed handlers |
| **v0.5** | Design kits & public release | **Public release** | Bootstrap, Bulma, Pico and Tailwind as kits a developer picks or switches to; API stability pass, release plumbing, versioned docs, launch |
| **v0.6** | Frontends | Public | Vue, React and Svelte two ways: separate frontends on the API (login, types, serving them), and stacks tied to the Go app on Inertia |
| **v0.7** | Frontend scaffolds & CSS kits | Public | An API project with a React, Vue or Svelte SPA scaffolded (`--frontend=`); the six CSS kits for every frontend stack |
| **v0.8** | Organizations: the foundations | Public | Organizations as tenants, teams as groups, grants on resources, isolation enforced by the data layer, invitations, transfer and deletion, used from Go (`examples/orgs`) |
| **v0.9** | Organizations: the generators | Public | `make:orgs` and org-owned `make:crud` in every stack and SPA; the admin |
| **v1.0** | Stable | Public | API stability promise for every published module, after a stability pass, the integrations that test its interfaces, a security review and a real app (`docs/planning/v1-plan.md`, D571–D575) |

The plan changed on 2026-10-07 (design D243): the public release moved from
v0.3 to v0.5, so that it ships with an API-only stack (v0.4) and design
kits (v0.5), and the front-end stacks follow it (v0.6). Generated code
belongs to the app and never updates, so how the generators write
markup (D244) and handlers (OpenAPI) must settle before people generate
real apps.

Estimated effort, part-time, with Claude Code assisting: v0.1 **6–10 weeks**,
v0.2 **6–10 weeks**, v0.3 **4–6 weeks** (plus **4–6 weeks** for the search
and AI work packages added on 2026-10-02), v0.4 **3–5 weeks** (OpenAPI is
the least predictable part), v0.5 **3–5 weeks** with the launch work, v0.6
**4–6 weeks**, v0.7 **5–7 weeks**. These are rough;
the data layer (F7–F9) is the least predictable. We'll re-estimate at the end
of each milestone.

Each work package (WP) below has an ID so issues, PRs and docs can refer to it.
**Every WP includes its own tests and documentation**; that isn't listed
separately.

---

### v0.1 — Foundation

Goal: the core an application stands on.

| WP | Work package | Notes |
|---|---|---|
| F1 | Repository & tooling | Multi-module layout, CI (golangci-lint, `go test -race`, govulncheck), release/tag scripts, CHANGELOG, docs skeleton, PR template with Definition of Done |
| F2 | App kernel | Lifecycle (register → boot → run → shutdown), typed service container, internal provider mechanism (the future plugin API, used internally first) |
| F3 | Configuration | `.env` loading, typed config structs, environments, fail-fast validation at boot |
| F4 | Runtime supervisor | Components (`Run(ctx) error`), roles (`run --only=…`), restart policies, graceful shutdown ordering, supervised `app.Go` |
| F5 | HTTP layer | Router on `net/http` with groups, named routes and URL generation; `web.Ctx`; three handler forms (plain, `func(*Ctx) error`, typed); binding; responses; error handling; dev error page; core middleware |
| F6 | Validation | Rule tags, custom rules, messages, 422 JSON for APIs. (Error bags and old input for HTML forms need sessions: moved to F10. Database rules `unique`/`exists`: F7.) |
| F7 | Data layer core | Connections and dialects (Postgres, MySQL, SQLite), generic query builder, model runtime (CRUD, timestamps, soft deletes), transactions, raw SQL scanning into structs, pagination, `unique`/`exists` validation rules |
| F8 | Migrations & seeders | Go schema builder, runner, embedding, `migrate`, `migrate:rollback`, `migrate:status`, `migrate:fresh` (dev only), seeders. (Commands run through `Runner.Command` until F11 registers them.) |
| F9 | Model code generation | `anetos gen`: typed column references generated from model structs, `-check` for CI. (Relation handles need relations: moved to v0.1.x.) |
| F10 | Views, sessions & forms | templ integration, layouts, view helpers (route URLs, CSRF field, errors, old input, assets), cookie sessions, flash messages, CSRF, method override, bundled htmx; validation failures on HTML forms redirect back with the error bag and old input; `APP_KEY` and encryption |
| F11 | CLI | Global `anetos new`, `anetos dev` (watch, rebuild, restart, browser reload), `make:handler`, `make:model`, `make:migration`, `make:middleware`; app-binary command framework (`serve`, `run`, `migrate*`, `routes:list`, custom commands) |
| F12 | Testing helpers | App bootstrap for tests, fluent HTTP test client, per-test DB transaction rollback, model factories (`factory.New`). (Clock, mail and queue fakes arrive with those features in v0.2.) |
| F13 | Relations (v0.1.1) | has-one, has-many, belongs-to, many-to-many, eager loading with `With`, `Load`, `WhereHas`, pivot writes, generated relation handles |

**Progress**

| WP | Status |
|---|---|
| F1 Repository & tooling | ✅ Done 2026-09-30 |
| F2 App kernel | ✅ Done 2026-09-30 |
| F3 Configuration | ✅ Done 2026-09-30 |
| F4 Runtime supervisor | ✅ Done 2026-09-30 |
| F5 HTTP layer | ✅ Done 2026-09-30 |
| F6 Validation | ✅ Done 2026-09-30 |
| F7 Data layer core | ✅ Done 2026-09-30 (SQLite, PostgreSQL 16 and MariaDB 10.11 tested locally; MySQL 8.4 in CI) |
| F8 Migrations & seeders | ✅ Done 2026-09-30 |
| F9 Model code generation | ✅ Done 2026-09-30 |
| F10 Views, sessions & forms | ✅ Done 2026-09-30 |
| F11 CLI | ✅ Done 2026-09-30 |
| F12 Testing helpers | ✅ Done 2026-09-30 |
| F13 Relations (v0.1.1) | ✅ Done 2026-09-30 |

All v0.1 work packages are done, and the exit criteria were checked on
2026-09-30 (see below). **v0.1.0 was tagged on 2026-09-30** (a private
tag: `v0.1.0`, `cli/v0.1.0`, `drivers/{sqlite,postgres,mysql}/v0.1.0`;
the modules still use `replace` directives until M1b). **v0.1.1**, the
relations patch below, followed the same day. Next: v0.2.

**Patch v0.1.1, work package F13 (✅ done 2026-09-30):** **relations and eager loading**
(has-one, has-many, belongs-to, many-to-many, `With(...)`, `db.Load`,
`WhereHas`, `Attach`/`Detach`/`DetachAll`/`Sync`) and the relation handles `anetos gen`
writes for them (`PostRels.Author`). This was kept out of v0.1.0 so the
core query builder settled first, and had to ship before v0.2 starts. Pop's
weak relations were one of the main reasons for this project. N+1
detection moved to v0.2 (design D87).

**Exit criteria**

- A "blog" (posts with create, edit, delete, validation, flash messages and
  pagination) can be built by following only the docs, on SQLite and Postgres.
- CI is green with `-race` against SQLite, Postgres and MySQL.
- A baseline benchmark against plain `net/http` is recorded (hello world,
  typed JSON handler, single-row DB read).
- Every exported identifier has a doc comment, and every component has a
  concept page.

**Exit criteria check (2026-09-30)**

| Criterion | Result |
|---|---|
| Blog from the docs alone | ✅ Built by a reader who used only `docs/site`, linked examples and `go doc`, in about 25 minutes, on SQLite and then PostgreSQL. No blockers; the gaps it found (HTML pagination links, switching databases, factory locations, checkboxes) are fixed in the docs and API (D80) |
| CI green with `-race` | ✅ with a caveat: the repository has no remote yet, so GitHub Actions has never run. The CI steps pass locally on Go 1.26.8 and 1.27.1 against SQLite, PostgreSQL 16, MariaDB 10.11 and MySQL 8.0.46 (8.4, CI's version, couldn't be installed here). MySQL 8.0 caught a test bug MariaDB didn't |
| Baseline benchmark | ✅ [docs/benchmarks/v0.1-baseline.md](../benchmarks/v0.1-baseline.md) |
| Doc comments | ✅ enforced by `make api-docs` (D82), fields and interface methods included |
| Concept pages | ✅ one per component: lifecycle, configuration, runtime supervisor, HTTP requests, validation, data layer, migrations, code generation, commands, server-rendered HTML, testing |

---

### v0.2 — Batteries

Goal: everything a real application needs beyond CRUD.

**Progress**

| WP | Status |
|---|---|
| B1 Cache | ✅ Done 2026-09-30 (memory, database and Redis stores; locks) |
| B2 Sessions & rate limiting | ✅ Done 2026-09-30 (database and Redis session drivers; `web/ratelimit`) |
| B3 Authentication & authorization | ✅ Done 2026-09-30 (library: login, remember me, throttling, reset and verification tokens, API tokens, policies; scaffolding moved to B14) |
| B4 Social login | ✅ Done 2026-10-01 (Google, GitHub, generic OIDC; `social_accounts` links; `APP_URL`) |
| B5 Queue | ✅ Done 2026-10-01 (sync, memory, database and Redis drivers; workers; failed-job commands; `db.WithTestTx`) |
| B6 Events | ✅ Done 2026-10-01 (sync, async and queued listeners; `queue.RegisterFunc`) |
| B7 Pub/sub listeners | ✅ Done 2026-10-01 (memory, Redis Streams and Google Pub/Sub brokers; typed listeners, retries, dead letters; ordering keys deferred) |
| B8 Scheduler | ✅ Done 2026-10-01 (cron and fluent schedules with time zones; `WithoutOverlapping`, `OnOneServer`, `Timeout`; `schedule:list`, `schedule:run`; in new projects) |
| B9 Mail | ✅ Done 2026-10-01 (mailables with templ bodies; log, SMTP and memory transports; queued mail; Postmark, now the `plugins/postmark` plugin) |
| B10 Storage | ✅ Done 2026-10-01 (local, memory and S3-compatible disks; named disks; signed temporary URLs and a file handler) |
| B11 Plugin system | ✅ Done 2026-10-01 (package `ext`, `ext.Load`, `anetos add` / `anetos remove`, enforced namespaces, `Requires()` checks; `plugins/postmark` adds settings, a migration, a route, a job and commands through the public API) |
| B12 Test fakes | ✅ Done 2026-10-01 (recording of jobs, events, mail and pub/sub messages with typed assertions; queue, event and pub/sub fakes; disk assertions; the app clock with `Freeze`/`Travel`) |
| B13 N+1 detection | ✅ Done 2026-10-02 (units of work in the kernel; repeated-query warnings with the caller, in development and tests by default, for requests, jobs, listeners, messages and tasks; `anetostest` assertions) |
| B14 Auth scaffolding | ✅ Done 2026-10-02 (`anetos make:auth`: model, handlers, templ pages, emails, routes, migration, `setupAuth` and tests written into the app; links emailed with the mailer; `examples/auth` emails its links too; sign-in with Google and GitHub added by the exit check) |

All v0.2 work packages are done, and the exit criteria were checked on
2026-10-02 (see below). **v0.2.0 was tagged on 2026-10-02** (private
tags, as for v0.1: `v0.2.0`, `cli/v0.2.0`,
`drivers/{sqlite,postgres,mysql,redis,s3,gcppubsub}/v0.2.0` and
`plugins/postmark/v0.2.0`; the modules still use `replace` directives
until M1b). The stretch goal, basic i18n, wasn't done: it joins i18n in
the backlog unless v0.3 takes it up. Next: v0.3.

| WP | Work package | Notes |
|---|---|---|
| B1 | Cache | Contract + memory, database and Redis (`drivers/redis`) stores; locks (used by the scheduler); `cache:clear` |
| B2 | Sessions & rate limiting | DB and Redis session drivers; rate limiter middleware and `Allow` for login throttling |
| B3 | Authentication & authorization | Passwords (argon2id), login, logout, remember-me, email verification and password reset tokens, API tokens, typed policies |
| B4 | Social login | OAuth2/OIDC: Google, GitHub, generic OIDC |
| B5 | Queue | Typed jobs, dispatch, delay, retries with backoff, timeouts, failed-jobs store and retry command; drivers: sync, memory, database, Redis |
| B6 | Events | In-process typed events: sync, async (bounded pool), queued (durable) |
| B7 | Pub/sub listeners | `app.Listen` abstraction, typed decode, concurrency, ack/nack, retries, DLQ where supported; drivers: Redis Streams, Google Pub/Sub |
| B8 | Scheduler | Cron and fluent schedules, overlap prevention, single-instance execution through cache locks |
| B9 | Mail | Mailables with templ templates, SMTP and log drivers, plus one API driver shipped as a first-party plugin (Resend or Postmark) |
| B10 | Storage | Contract + local driver, S3-compatible driver module |
| B11 | Plugin system (public) | Stable `Plugin` interface, `anetos add` / `anetos remove`, namespacing, compatibility checks; at least one first-party plugin built **only** through the public API |
| B12 | Test fakes | Mail, queue, events, storage and clock fakes with assertions |
| B13 | N+1 detection | In development, warn when a request runs the same query shape many times (request-scoped query tracking); from v0.1.1 |
| B14 | Auth scaffolding | `anetos make:auth` generates registration, login, logout, email verification, password reset and API token pages into the app, from `examples/auth`; sends verification and reset links with mail (after B9) |

**Stretch:** basic i18n for validation and auth messages.

**Exit criteria**

- An example app has sign-up and login (password and Google), sends a welcome
  email from a queued job, consumes a pub/sub topic, and runs a scheduled task,
  **all from one binary**, with `--only=` role splitting shown working.
- A first-party plugin installs with one command and adds routes, a migration,
  config, a command and a worker.

**Exit criteria check (2026-10-02)**

A reader who used only `docs/site`, the examples and `go doc` built the
app of the first criterion with `anetos new` and `make:auth` and
installed the Postmark plugin, in about 12 minutes, without reading the
framework's source. What it found is fixed: `anetos new --replace` didn't
cover drivers and plugins (D151); adding social login to a `make:auth`
app took guesswork, and its test helper existed only in an example
(D149, D150); jobs logged through Go's default logger (D148); smaller
items (a misleading mail-driver hint, the plugin left `// indirect`, no
plugin README, lower-case provider names on buttons). The app is now
[`examples/saas`](../../examples/saas), with a test that runs it split
by role (D152).

| Criterion | Result |
|---|---|
| Sign-up and login, password and Google | ✅ `make:auth` writes both (Google and GitHub, each on once its settings are set). Tested through the real OAuth/OpenID Connect flow against a stand-in provider (`anetostest.FakeSocial`); the reader checked the redirect to Google with dummy credentials. A real Google account hasn't signed in: there are no credentials here |
| Welcome email from a queued job | ✅ `examples/saas` dispatches `jobs.SendWelcome` after the user commits; split, the `workers` process sends it, not the web process |
| Consumes a pub/sub topic | ✅ `billing.subscription_changed` over Redis Streams, applied by the `listeners` process. Across processes it needs Redis: without `ANETOS_TEST_REDIS_URL` that step of the test is skipped (the memory broker is per process) |
| Runs a scheduled task | ✅ `end-trials`, every minute, run by the `scheduler` process (`OnOneServer` locks in the database cache) |
| All from one binary, `--only=` shown working | ✅ `roles_test.go` builds the binary, runs `http`, `workers`, `listeners` and `scheduler` processes on one SQLite file (and Redis), follows a sign-up across them, then runs everything in one process; an unknown role exits with an error. It takes up to a minute (the scheduler's tick); `-short` skips it |
| Plugin with one command: routes, migration, config, command, worker | ✅ `anetos add anetos.dev/anetos/plugins/postmark`: `POST /postmark/webhook`, the `postmark_suppressions` migration, two settings, two commands, and the `postmark:webhook` job, run by the app's queue workers (in the reader's split run, by the `workers` process). The plugin API has no hook for a component of its own; a plugin starts one with `app.Go` from `Boot` |

---

### v0.3 — Search, AI & starter experience

Goal: good enough for strangers to build and deploy real apps, including
apps with search and AI features. Tagged for us and early testers; the
public release moved to v0.5 on 2026-10-07 (design D243), and with it
the launch work (M1b, M8, M9, versioned docs) and the volunteer test.

**Progress**

| WP | Status |
|---|---|
| S1 Database capabilities & full-text search | ✅ Done 2026-10-02 (`q.Search`, `t.SearchIndex`, `SEARCH_LANGUAGE`/`SEARCH_RANKING`, boot-time capability checks, `search:reindex`; tested on SQLite, PostgreSQL 16, PostgreSQL 17 with pg_textsearch, MySQL 8.0 and MariaDB) |
| A1 AI core | ✅ Done 2026-10-02 (package `ai`: `Generate`, `GenerateObject[T]`, `Stream`, `Func` tools, `Agent`, schemas from struct tags, `ForApp` and `AI_*` settings, the fake; `anetostest.FakeAI`; `examples/ai`; tested with the fake only, the providers come in A2) |
| A2 AI providers | ✅ Done 2026-10-02 (`drivers/anthropic`, `drivers/openai` with `openai-compatible`, `drivers/gemini`; `ai.Reasoning`, `Schema.Map`, the `ai/aitest` conformance suite on cassettes. The cassettes are written by hand from the APIs' documented formats, not yet recorded from the live APIs: that needs the providers' keys, `ANETOS_AI_RECORD=1`) |
| R1 Roles & permissions | ✅ Done 2026-10-02 (package `auth/rbac`: permissions in code, roles in code and in the database, global and scoped grants (teams), checks and middleware for the signed-in user with API token abilities as a ceiling, `AuthorizeRole` against escalation, `rbac:*` commands; `auth.CurrentID`; `examples/teams`; tested on SQLite, PostgreSQL 16 and 17, MySQL 8.0 and MariaDB) |
| A3 AI in the app | ✅ Done 2026-10-02 (stored conversations with `Add`/`Reply`/`StreamReply`, usage records and per-user budgets (`TrackUsage`, `ratelimit.AllowN`), queued replies (`QueueAgents`, `QueueReply`, acting as the user with the new `auth.ActAs`), `ai.SSE` over the new `c.Events()` with the htmx SSE extension bundled, `make:agent`; `examples/assistant`, a help center whose agent searches its articles, checked in a browser against a stand-in OpenAI-compatible server; tested on SQLite, PostgreSQL 16 and 17, MySQL 8.0 and MariaDB. Files as model inputs went to the backlog) |
| S2 Vectors & hybrid search | ✅ Done 2026-10-02 (`t.Vector`, `CreateEmbeddings` (companion `<table>_embeddings`), `q.Similar` and `q.Hybrid` (reciprocal rank fusion), `db.VectorSearch` capability; `ai.Embed`/`EmbedQuery` with an optional `Embedder` contract on the OpenAI, compatible and Gemini drivers and `AI_EMBEDDING_PROVIDER`/`AI_EMBEDDING_MODEL`; `ai.EmbeddingsFor` with `Sync` (queue job), `ai:embed`, `Search` and the agent `Tool`; `examples/assistant` searches its articles by meaning and words; tested on SQLite, PostgreSQL 16 and 17 with pgvector, MariaDB 11.8 (built from source), with the refusals on MySQL 8.0 and MariaDB 10.11. Embedding cassettes are hand-written. Found on MariaDB 11.8 and fixed: binary vector parameters, cascades skipping the vector index, snapshot-isolation errors in pivot writes) |
| I1 Internationalization | ✅ Done 2026-10-03 (§10.6, §14.5). I1a (times and dates) ✅ done 2026-10-03: the database session's zone checked at boot (`DB_ALLOW_LOCAL_TIMEZONE`), `anetos.Date` (columns, forms, JSON, date rules), `APP_TIMEZONE` as the process's zone with the zone database built in, `SCHEDULE_TIMEZONE` defaulting to it; tested on SQLite, PostgreSQL 16 and 17, MySQL 8.0, MariaDB 10.11 and 11.8. I1b (translations) ✅ done 2026-10-03: package `i18n` (YAML catalogs, `T`, `Plural`, fallbacks, `lang:check`), the request's locale (the URL with `LOCALE_URL=prefix` or `subdomain`; otherwise the cookie, session, user's preference, `Accept-Language`, `?locale=` on pages), users' display and communication locales and time zones (`ForUser`), queue jobs carrying them, the framework's messages translated, `anetos new` and `make:auth` with catalogs, `examples/i18n` in English and Bangla. I1c (formatting and languages) ✅ done 2026-10-03: `i18n.Number`, `Fixed`, `Percent`, `Currency` (x/text, the language's digits or `format.numbering`), `Date`, `Time`, `DateTime`, `Format` (CLDR patterns and names in the catalogs, in the user's zone), `Ago`, `Duration`, `Dir`, `LanguageName`, `web.Alternates` for `hreflang`, `anetos lang:add` from `anetos.dev/locales` (bn, es, fr; in the public repository `anetos-dev/locales`) |
| G1 Google Cloud Storage | ✅ Done 2026-10-03 (`drivers/gcs` on the official client: `STORAGE_DRIVER=gcs`, Application Default Credentials or a service account key, V4 signed URLs by the key or the IAM API, generation-pinned reads; the conformance suite against fake-gcs-server; not yet run against a real bucket, which `ANETOS_TEST_GCS_BUCKET` enables) |
| AU1 Audit log & soft deletes | ✅ Done 2026-10-06 (design §10.7, D202–D209): package `audit` (`Track` with `Except`/`Redact`/`Reveal`, entries in the change's transaction, bulk entries with every key, `Record`, `History`, `WithActor`, `Prune`, `Anonymize`, `AUDIT_*`), watched writes in `db` (`DB.Watch`), kernel carriers (the actor follows jobs and async listeners), `UniqueLive` and `unique_live`, `db.PruneTrashed`; `examples/audit`; tested on SQLite, PostgreSQL 16 and 17, MySQL 8.0, MariaDB 10.11 and 11.8 |
| AD1 Admin engine, users & roles | ✅ Done 2026-10-06 (design §12.3, D211–D220): **AD1a** the module `anetos.dev/anetos/admin` (resources with lists, search, filters, sorting, pages and a scope; record pages; forms from form structs with validation and choices from the database; actions, bulk actions; a trash; a permission per resource and action; `ADMIN_*`; pages in `html/template` with htmx under a strict CSP), `Router.Host`, `rbac.Registry.Declare`, `anetos make:admin` and `make:admin:resource`; **AD1b** users (`admin.Users`: disable, verification, sign out everywhere, API tokens, roles by scope, acting as a user with a banner; only by those with every permission the user has, `rbac.AuthorizeOver`) and roles (`admin.Roles`), with auth's disabled accounts, session keys and impersonation, and the audit log's `acting_as`; `examples/admin` |
| AD2 Admin dashboard, activity & security | ✅ Done 2026-10-06 (design §12.3, D221–D226): **AD2a** the dashboard (widgets: figures, bar charts as SVG, tables; built-in sign-ups, queue health, AI usage, recent activity), the activity pages over the audit log with a history on records' pages, failed jobs (`queue.CountFailed`, `queue.FindFailed`), scheduled tasks with their last run (`Scheduler.LastRun`); `make:admin` adds them. **AD2b** two-factor sign-in in `auth` (TOTP, recovery codes, `SignIn` for social login), password confirmation (`RequireConfirmed`), the admin's confirmation before dangerous actions (`ADMIN_CONFIRM`), `ADMIN_TWO_FACTOR=required`, `ADMIN_ALLOW_IPS`, package `qr`; `make:auth`'s pages, translated in `anetos.dev/locales`; `examples/auth`; guide "Two-factor sign-in and password confirmation" |
| AC1 Account settings | ✅ Done 2026-10-06 (design §15, D227, D228): `make:auth`'s settings page (`/settings`, `AUTH_SETTINGS_URL`): name, password (`auth.ChangePassword`), language and time zone (`i18n.TimeZones`), a new email address confirmed by a link to it with the old one told (on by default), deleting the account (off by default); the admin links the user's name to it; translated in `anetos.dev/locales` |
| M5 Build & deploy | ✅ Done 2026-10-06 (design §21, D229–D231): `anetos build` (generation, a static `-trimpath` binary, `--version`, `--cgo`); `anetos new` writes a `Dockerfile` (distroless, non-root, `/data`, a health check), `.dockerignore`, a hardened systemd unit and `deploy/production.env.example`; the `version` and `health:check` app commands; roles declared before their components (`Supervisor.Declare`, so `run --only=workers,scheduler` works without tasks); guide "Deploy" (systemd, Docker, Compose, Fly.io, Render, HTTPS, roles). The images were built and run with SQLite and PostgreSQL, and the Compose example with PostgreSQL; the Fly.io and Render configurations follow their documentation and weren't deployed |
| M3 Reference example app | ✅ Done 2026-10-06 (design D234–D236): `examples/tracker`, an issue tracker: projects with owners, members and viewers (`auth/rbac` scopes), issues numbered per project with labels, priorities and assignees, filters, search and pages, comments and closing with htmx, files, each issue's history from the audit log, emails from queue jobs in each user's language, a weekday digest, an email preference on the settings page, an admin with a trash and the activity, a JSON API with read-only tokens; 40 tests through HTTP (the accounts' included), on SQLite, PostgreSQL 16 and 17, MySQL 8.0, MariaDB 10.11 and 11.8. Found and fixed on the way: `anetostest.ActingAs` (with `auth.Auth.LoginSession`), `lang:check` on keys made at run time, `make:admin:resource`'s imports and articles, the new project's stylesheet |
| M1 Identity | 🟡 Partly done 2026-10-03: name, org, domain and rename (Anetos, from Greek άνετος, "at ease"; GitHub org `anetos-dev`; anetos.dev; module `anetos.dev/anetos`, a vanity import path; command `anetos`, package `anetostest`, `ANETOS_*` variables). Logo ✅: a mark drawn from the founder's sketch with the name in Varela Round, in `anetos-dev/website`'s `brand/` and the READMEs |
| M10 Starter experience | ✅ Done 2026-10-06 (design D237–D241): the starter theme (`public/static/app.css`, plain CSS, light and dark, no build step; `anetos new --css=none` without it), the layout's header with `navLink` (`web.RouteIs`) and `make:auth`'s `AccountMenu` (with `session.Manager.Use`), `make:auth`'s pages restyled, `anetos make:crud` (model, migration, handlers, views, routes, catalog, test; seven field types, `:optional`, `:unique`), the page after signing in from `AUTH_HOME_URL` with a default in code (`auth.DefaultHomeURL`); the tutorial and the tracker restyled; guide "Style your app"; generated tests pass on SQLite, PostgreSQL 16 and 17, MySQL 8.0, MariaDB 10.11 and 11.8 |
| M7 Security | ✅ Done 2026-10-07 (design §20, D245–D250): a self-audit in four parts (HTTP, accounts, data, tools and deployment) with proofs of concept, no critical or high finding; the medium and low ones fixed (verified TLS to remote databases with `DB_TLS`, `X-Real-IP` dropped, form-only method override, `no-store` under `Require`, the dev server's host check, two-factor codes under a lock, daily caps on password confirmation, token creation behind confirmation and not while impersonating, the generated reset revoking more, search term caps, SQLite `_dqs=0`, `LIKE` helpers, mail log bodies hidden in production, storage permissions, `anetos add` asking first, a tighter systemd unit and `.dockerignore`, pinned CI actions and Dependabot) or accepted with reasons in `docs/security/checklist.md`; the dependency review (licenses, govulncheck); `SECURITY.md`; the `doctor` command of every app, with checks the features add (`App.AddCheck`), and `anetos doctor`; guide "Secure your app" and the v0.3 upgrade notes. Tested on SQLite, PostgreSQL 16 and 17, MySQL 8.0, MariaDB 10.11 and 11.8, and Go 1.26; the guide's `systemd-run` command and the hardened unit weren't run here (no systemd). GitHub's private vulnerability reporting must be turned on in the repository's settings |
| M6 Performance | ✅ Done 2026-10-07 (design §22, D251–D253): benchmarks of the page an app made with `anetos new` and `make:auth` serves and of each of its parts, each middleware, lists, and chi, Gin and Echo doing the same work; optimizations (one context value per request for the router's state, request IDs without a system call, sessions tracking their changes, cached derived keys, reused row scanners: a signed-in page 13–15% faster with about 20% fewer allocations); allocation budgets in `make check` and every CI run, and a blocking comparison with the base branch on pull requests (the `Benchmarks` workflow; `benchmark-ok` to accept one); results, method and analysis in `docs/benchmarks/v0.3.md`, the concept page "Performance". The `Benchmarks` workflow wasn't run here (it needs GitHub); the script it runs was. An independent review's findings were fixed (the label didn't re-run the check; a sub-request could overwrite the request's ID and client IP; doc claims the data didn't support) |
| M2 Docs site | 🟡 Partly done 2026-10-06 (design D200, D201): docs.anetos.dev built with Hugo and Hextra by `anetos-dev/docs` from `docs/site` (search, diagrams, edit links, relative links resolved), and anetos.dev with the go-import pages (M1b's vanity path), both live on Cloudflare Pages (www.anetos.dev redirects to anetos.dev; `go-import` checked for `anetos.dev/anetos`, a nested module and `anetos.dev/locales`); the framework's CI triggers a docs rebuild through a deploy hook when `docs/site` changes. The tutorial ✅ done 2026-10-06 (design D234): "Build an issue tracker" in seven parts, from `anetos new` to deploying, every code block a region of `examples/tutorial` (a reader's project, checked against the generators by cli's `TestTutorialProject`). The navigation ✅ reworked 2026-10-06 (design D242): getting started rewritten as the order of a first project (installing, editor, database, a project, its structure, `make:crud`, `make:auth`, testing and building, then the tutorial), and every section's pages grouped in the sidebar (front matter `group` and `weight`, checked by `make docs-check`; URLs unchanged). Versioned docs ✅ done 2026-10-11 in M2v (D320) |

All v0.3 work packages are done but M1's and M2's parts that moved to
v0.5 with the public release (D243), and the exit criteria were checked
on 2026-10-07 (see below). **v0.3.0 was tagged on 2026-10-07**:
`v0.3.0`, `cli/v0.3.0`, `admin/v0.3.0`,
`drivers/{sqlite,postgres,mysql,redis,s3,gcppubsub,gcs,anthropic,openai,gemini}/v0.3.0`
and `plugins/postmark/v0.3.0` (the modules still use `replace`
directives until M1b, in v0.5). Next: v0.4.

The audit log (AU1) and the admin interface (AD1, AD2) were added on
2026-10-06, before the public release and before M4: the audit log
changes the data layer, so it must land before the API stability pass
(M8), and the admin builds on it (its actions are logged). Teams and a
content review workflow went to the backlog (design D210).

The search and AI work packages come first, so the public release has
them (decided 2026-10-02; design §10.5, §14.4, D153–D159). They follow
one order: full-text search in the data layer, then the AI core and its
providers, then vectors and hybrid search, which joins the two. Roles and
permissions (R1) came in after A2, before A3: multi-user apps need them
from the first release, and A3's per-user budgets and tools build on
them (decided 2026-10-02; design §15, D169–D174).

| WP | Work package | Notes |
|---|---|---|
| S1 | Database capabilities & full-text search | Each dialect's capabilities (`FullText`, `BM25`), probed on the server at boot where it matters (extensions, versions); features declare what they need (`d.Require`), and the app refuses to start when the configured database can't provide it, or when a search index was built for other settings, with the alternatives in the message (commands that change the schema still run); `anetos new` writes settings its database supports, and migrations check them. Search indexes declared in migrations (`t.SearchIndex`: PostgreSQL `tsvector` generated column + GIN, SQLite FTS5 with sync triggers, MySQL/MariaDB generated column + `FULLTEXT`), `q.Search(text)` ranked and paginated, `SEARCH_LANGUAGE` (default `simple`, prefix matching), `SEARCH_RANKING=default\|bm25` (BM25: SQLite FTS5 natively, PostgreSQL 17+ with pg_textsearch, refused on MySQL), `search:reindex`; a search box in `examples/forms` |
| A1 | AI core | Package `ai`: the provider contract (`Generate`, `Stream` as an iterator of events), messages (JSON for storage), `ai.Generate` (text), `ai.GenerateObject[T]` (JSON schema from the struct's json, description and validate tags; the answer checked with the `validate` rules, retried once), `ai.Stream`, typed tools (`ai.Func(name, description, fn)`, input validated, run as the current user, 4xx errors told to the model) and `ai.Agent` with a step limit, usage on every response and in total, an escape hatch to the provider's own client and options; `ai.ForApp` with `AI_PROVIDER`, `AI_MODEL`, `AI_MAX_TOKENS`, `AI_TIMEOUT`; a log line per request (no content) and a unit of work per tool call; the `Fake` provider and `anetostest.FakeAI` (forced in tests) with scripted replies and tool calls; `examples/ai`; no provider SDK in the core |
| A2 | AI providers | Driver modules wrapping the official SDKs: `drivers/anthropic`, `drivers/openai` (with an OpenAI-compatible mode: Ollama, OpenRouter, Groq, vLLM…), `drivers/gemini`; per-provider keys and options (`ProviderOptions` types), translation of the common schema to each structured-output dialect (`Schema.Map`), reasoning state kept in conversations (`ai.Reasoning`); each passes an `ai/aitest` conformance suite against recorded HTTP exchanges, and live when its key is set |
| R1 | Roles & permissions | Package `auth/rbac`: permissions declared in code as typed constants; roles declared in code (super roles) and roles administrators store in the database, built from declared permissions; grants of roles and single permissions to users globally or in a scope (`team:42`), a global grant applying everywhere; checks of the signed-in user (`Authorize`/`AuthorizeIn`, `Can`, `HasRole`, `Require`/`RequireIn` middleware) with API token abilities as a ceiling, and of any user (`rbac.Of`); grants read once per unit of work; `AuthorizeRole` so no one gives more than they have; `Assignments`, `UsersWith`; `rbac:*` commands; `examples/teams`; guide, concept, reference |
| A3 | AI in the app | Conversations stored in the database (`ai.Migrations`), usage and cost records with per-user budgets (on the rate limiter), queued replies (generation as a queue job, with retries: `QueueReply`), streaming to the browser (server-sent events, htmx-friendly), `make:agent`; an AI assistant with tools over its data in an example; guides |
| S2 | Vectors & hybrid search | Embeddings in `ai` (`ai.Embed`, A2's providers), vector columns in migrations, `q.Similar(model, vector)` (PostgreSQL with pgvector, MariaDB 11.7+, SQLite by a scan for small data; refused on MySQL Community, whose `DISTANCE()` is HeatWave-only), `q.Hybrid(text, model, vector)` merging keyword and vector rankings by reciprocal rank fusion, a retrieval helper for agents (`ai.Embeddings`, its `Tool`), capability checks as in S1 |
| I1 | Internationalization | Full i18n before the public release (added 2026-10-03; design §10.6, §14.5, D186–D198), in three parts. **I1a** times and dates: the database session's zone checked at boot (`DB_ALLOW_LOCAL_TIMEZONE`), `anetos.Date`, `APP_TIMEZONE` (default UTC) as the process zone. **I1b** translations: YAML catalogs in `locales/`, `i18n.T`/`Plural` with fallbacks, the request's locale (URL prefix or subdomain, user, session, cookie, `Accept-Language`), users' display and communication locales, queue jobs and mail carrying the locale, the framework's messages translated, `make:auth` strings in `locales/`, `lang:check`. **I1c** formatting and languages: numbers, currencies, dates and relative times, time zones per user, `i18n.Dir`, `hreflang` links, `anetos lang:add` from `anetos.dev/locales` (`anetos-dev/locales`) |
| G1 | Google Cloud Storage | A storage driver module for GCS (added 2026-10-03 at the user's request: apps on Google Cloud, such as a dashboard over files in GCS, run without S3 interoperability keys); design §14.3, D199 |
| AU1 | Audit log & soft deletes | Package `audit` (opt-in per model, D202): every create, change (field by field), soft delete, restore and permanent delete of a tracked model, and the app's own events, written in the change's transaction from watched writes in `db` (D203); bulk writes as one entry each with every affected key (D204, D205); the actor (user, carried into jobs, or system), the unit of work, the client IP if configured (D206, D207); redaction, retention, anonymization. Soft deletes: unique indexes over live rows and `unique_live` (D208), pruning trashed rows (D209). Added 2026-10-06 at the user's request, before the public release; design §10.7 |
| AD1 | Admin engine, users & roles | The module `anetos.dev/anetos/admin` and `make:admin`, `make:admin:resource` (design §12.3, D211–D214), in two parts: **AD1a** the engine and resources; **AD1b** users and roles. Scope: mounting at a path or host (host routes in the router), resources (tables with search, filters, sorting, pagination; forms from struct tags with validation; actions, bulk actions), users (search, view, disable, verification, sessions and tokens, acting as a user with a banner, logged), roles and grants (rbac) |
| AD2 | Admin dashboard, activity & security | In two parts (design §12.3, D221–D226): **AD2a** the dashboard, activity, failed jobs and scheduled tasks; **AD2b** two-factor sign-in, password confirmation and the IP allowlist. Dashboard widgets (users and sign-ups, queue health, AI usage, recent activity; apps add their own), activity views (filters, a history tab per record, by permission), failed jobs and scheduled tasks, two-factor sign-in (TOTP, recovery codes), password confirmation for dangerous actions, optional IP allowlist |
| AC1 | Account settings | A settings page for signed-in users from `make:auth` (added 2026-10-06 at the user's request): name, password, language and time zone, email address, deleting the account (a switch, off by default); `auth.ChangePassword`; the admin links to it |
| M1 | Identity | Final name, GitHub org, domain, logo/mascot; rename pass |
| M1b | Release plumbing (moved to v0.5) | Tag the modules independently; remove the `replace` directives from `cli`, the drivers, the plugins, `bench` and the examples' published `go.mod` files (a module with `replace` can't be `go install`ed), so `go install …/cli/cmd/anetos@latest` and `anetos new` without `--replace` work; serve the `go-import` meta tag on anetos.dev for `anetos.dev/anetos` and every path under it (the vanity import path, D185), pointing at `github.com/anetos-dev/anetos` |
| M2 | Docs site | Choose the generator, full tutorial, guides for every feature; versioned docs at the public release (v0.5) |
| M3 | Reference example app | A realistic app with tests, used as living documentation |
| M4 | OpenAPI | Moved to v0.4 (2026-10-07, design D243): AP4 |
| M5 | Build & deploy | `anetos build`, generated Dockerfile, guides for VPS/systemd, Docker and common PaaS |
| M6 | Performance | Published benchmarks with their method; CI regression gate |
| M7 | Security | Self-audit against a checklist, SECURITY.md, dependency review, secure-defaults check in `anetos doctor` |
| M8 | API stability pass (moved to v0.5) | Review every exported identifier, add deprecations, CONTRIBUTING, CODE_OF_CONDUCT, issue templates, governance note (done in v0.5 as M8a–c) |
| M9 | Launch (moved to v0.5) | Announcement post, awesome-go submission, community channels |
| M10 | Starter experience | A new app is usable and good-looking in minutes (added 2026-10-06 at the user's request): a starter theme written by `anetos new` (`--css=none` without it), `make:crud` for a model's pages, `make:auth`'s pages in the theme with account links in the header, the page after signing in configurable (`AUTH_HOME_URL`, `auth.DefaultHomeURL`) |

**Exit criteria**

- An example app has full-text search on its content, on PostgreSQL and
  SQLite, and an AI assistant that answers from that content with typed
  tools and hybrid retrieval, streams its answers, and is tested with
  `anetostest.FakeAI`; a configuration its database can't support stops
  at boot with a clear message.
- A new project with `make:crud` and `make:auth` is styled, tested and
  deployable without hand-written markup.
- No known P0/P1 bugs; every public API documented; the example app's tests
  run in CI.

**Exit criteria check (2026-10-07)**

A reader who used only `docs/site`, the examples and `go doc` made a
shop with `anetos new`, `make:auth` and `make:crud`, added search,
switched it to PostgreSQL and MySQL, and built it for production, in
about 75 steps; an audit checked the other criteria against the code.
What they found is fixed: the container guide migrated a throwaway
SQLite database while the server called itself healthy (readiness now
waits for migrations, and a SQLite image migrates when it starts:
D255); error pages didn't use the app's layout (D256); the documented
members-only step broke the generated test, with no user factory to fix
it (D257); vector search wasn't checked at boot (D258); the assistant
example ran only on SQLite with tests that assumed IDs; the search
guide's markup didn't fit the theme; and smaller items (`doctor` passing
the example settings' `example.com`, `aria-invalid` on `make:auth`'s
forms, a favicon, the version string, `anetos help <command>`, boot
errors printing a memory address). Before it, the same day: tables on a
latin1 MariaDB couldn't store non-Latin text (D254), and a gRPC advisory
in the Gemini driver.

| Criterion | Result |
|---|---|
| Search and an AI assistant over an example's content | ✅ `examples/assistant`: full-text and hybrid search, typed tools (`search_articles`, `read_article`), streamed answers (SSE), tests with `anetostest.FakeAI`; on SQLite, PostgreSQL 16 and 17 with pgvector and MariaDB 11.8, and refused at boot, with the reason, on MySQL 8.0 and MariaDB 10.11. `examples/tracker` has full-text search on every database. CI runs both on PostgreSQL with pgvector |
| A configuration the database can't support stops at boot | ✅ search language and ranking, stale search indexes, vector search (D258), each naming the setting, the database and the fix |
| `make:crud` and `make:auth`: styled, tested, deployable, no hand-written markup | ✅ the pages, the 404 and 500 pages and the header use the starter theme; the generated tests pass on SQLite, PostgreSQL 16 and MySQL 8.0; `anetos build`, the systemd unit, `doctor`, `/health/*` and `health:check` work. The Docker image wasn't built here (no Docker daemon); its migrate path is tested through `MIGRATE_ON_RUN`. Search needs markup, which the search guide gives for `make:crud`'s pages |
| No known P0/P1 bugs | ✅ none known; the security audit's accepted items are low or medium, with reasons (`docs/security/checklist.md`) |
| Every public API documented | ✅ `make api-docs` (every exported identifier), every package has a package comment, every setting is in the configuration reference |
| The examples' tests run in CI | ✅ every example module on SQLite (`make test`), and the tracker and the assistant on PostgreSQL, the tracker on MySQL |

Left for later, from the walkthrough: a money (decimal) field type in
`make:crud`, a confirmation before `make:crud`'s delete, binding errors
("must be a number") as sentences with the field's name and shown with
the other errors of the form, and installing from a checkout before the
modules are published (M1b, v0.5).

---

### v0.4 — API stack

Goal: an API-only app is as quick to start as an HTML one, and its API is
described by a spec generated from the code (design D243).

| WP | Work package | Notes |
|---|---|---|
| AP1 | API project | `anetos new --stack=api` (the HTML stack is `--stack=web`, the default): no views, templ, htmx, theme, sessions or CSRF; JSON errors everywhere; `routes/api.go` under `/api/v1`; CORS settings; health check, Dockerfile and deploy files as today; a test that calls the API. `anetos new` learns to compose stacks, which the design kits (v0.5) and front-end stacks (v0.6) plug into |
| AP2 | API accounts | `make:auth` in an API project: register, log in (issues a token, with abilities), log out (revokes it), `/me`, password change, password reset and email verification by email with links to the client app (`AUTH_CLIENT_URL`), two-factor codes at login, token management; throttling and the same security rules as the HTML pages; tests |
| AP3 | JSON CRUD | `make:crud` in an API project (or `--api`): handlers for list (pages, sorting, filters), show, create, update and delete with validation (422), JSON shapes chosen on purpose rather than the model as is (an output struct per resource, so new columns never leak), routes, tests |
| AP4 | OpenAPI | Was M4 (D232, superseded by D243). OpenAPI 3.1 generated from the routes: typed inputs (path, query, body, with their validate rules as schema constraints) and declared responses (a typed responder or a route option, settled before M8), errors as problem details, security schemes (bearer tokens with abilities); `routes:openapi` (or `anetos openapi`) writes the spec, `-check` in CI; optional served spec and docs page (a static page, no CDN). No client code generation. |
| AP5 | Docs & example | Guide "Build an API", an API example app (the tracker's API as its own project, or a new small one), OpenAPI guide and reference; getting started gains the API path |

**Exit criteria**

- `anetos new shop --stack=api`, `make:auth`, `make:crud Product …` give a
  tested API with token auth whose OpenAPI spec validates and documents
  every route, on SQLite, PostgreSQL and MySQL.

**Progress**

| WP | Status |
|---|---|
| AP1 API project | ✅ Done 2026-10-08 (design §12.2, D259–D262): `anetos new --stack=api` (no views, templ, static files, sessions or CSRF; `routes/api.go` under `/api/v1`; a typed welcome handler (`web.H`) answering its own struct; `HTTP_CORS_ORIGINS` in the settings files; tests of the welcome and of a 404's problem details), `anetos new` composed of template layers (`base`, `web`, `api`; the web stack's output unchanged, byte for byte), `web.JSONErrors` (problem details whatever the client accepts, `WantsJSON` true under it; used by `examples/tracker`'s API), the generators in an API project (`routes/api.go`, no `routes/web.go`: `make:handler` typed, `make:middleware` for the API; `make:auth`, `make:crud` refuse until AP2, AP3; `make:admin` refuses), `Recover` answering a middleware's panic as problem details under `JSONErrors`; an independent review's findings fixed (that panic was plain text; `IsAPI` keyed on `views/`, which AP2's emails may add; untyped handlers AP4 couldn't describe); `develVersion` `v0.4.0-dev`, postmark's `Requires` widened to `< v0.5.0`. The generated project's tests pass on SQLite, PostgreSQL 16 and 17, MySQL 8.0, MariaDB 10.11 and 11.8; `anetos dev`, `anetos build` and `serve` were run with it |
| AP2 API accounts | ✅ Done 2026-10-08 (design §12.2, D263–D268): `make:auth` in an API project writes JSON endpoints under `/api/v1` that sign in with API tokens: registration and login answering a token (30 days, every ability, named after `device_name`), a two-factor challenge and `/login/two-factor` for users with it on, logout revoking the token, `/me`, email verification and password reset by emails linking to the client app (`AUTH_CLIENT_URL`), `PUT /password` revoking the other tokens, `/tokens` (list, make with abilities and the password, revoke), `/two-factor` (status, start and new recovery codes and turning off with the password, confirm with a code); typed handlers answering output structs; emails from an `html/template` file (no templ); 11 tests through HTTP. Package `auth`: `AttemptCredentials`, `TwoFactorChallenge`, `AttemptTwoFactorChallenge`, `CheckPassword`, `RevokeOtherTokens`, `ClientLink` and `AUTH_CLIENT_URL`; `Require`'s 401 behind `TokenMiddleware` names `Bearer` with sessions too (review47's finding). Left out (D268): social sign-in, changing the email address, deleting the account, preferences. Guide "Add accounts to an API". An independent review (review48) found no high-severity issue; fixed: narrow tokens could manage the account (now 403 without `*`), abilities and token names unchecked, a 429 without `Retry-After`, inaccurate throttling docs |
| AP3 JSON CRUD | ✅ Done 2026-10-08 (design §8.2, §12.2, D269–D274): first, how typed handlers declare their responses (D269): `Route.Status(code)` sets a typed result's status (201 on creating routes), `web.Empty` answers 204, so a handler's signature and its route say what it answers, for AP4; AP2's generated accounts and `examples/notes` moved to it. Then `make:crud` in an API project: the model and migration, `<Model>Response` (an output struct; optional dates `null`), `<Model>Input` with the pages' validate rules, the list as `db.Page[<Model>Response]` (new `db.MapPage`) with `?page=`, `?per_page=` (≤ 100), `?sort=` (whitelisted columns, `-` for descending, the ID as tiebreaker) and exact filters on string, email, int, bool and date fields, show, create (201, `Location`), replace (PUT), delete (204), routes added to `routes/api.go`'s `api` group, a test; no PATCH. Generated tests pass on SQLite, PostgreSQL 16 and 17, MySQL 8.0, MariaDB 10.11 and 11.8. The API accounts' tests now stop the clock (a login-throttling test could straddle a minute's window) |
| AP4 OpenAPI | ✅ Done 2026-10-08 (design §12.2, D275–D280): package `web/openapi` writes an OpenAPI 3.1.0 document from the routes' typed handlers: parameters and JSON (or multipart) bodies as `web.H` binds them, with what their `validate` rules say as JSON Schema; results as `encoding/json` writes them, with the route's status; components named after the Go types; errors as problem details (400, 422, the middleware's, `default`); security from the middleware, which now declares itself with `web.Documented` (`auth.Require`: a bearer token; `rbac`, `ratelimit`, `TokenMiddleware`: their statuses; the generated `fullAccess`: the `*` ability). `openapi.ForApp` adds the `openapi` command (`--check`; no database needed) and serves the document; `openapi.Check` in a test keeps the committed `openapi.json` current, which is the CI check. API projects get the config, the file and the test; `anetos new`, `make:auth` and `make:crud` update the file; `examples/tracker` describes its API (its `CreateIssue` and `/api/me` became typed). `RouteInfo` gained `Handler` and `Middleware`. The documents of the tests, the tracker and a generated project validate with `openapi-spec-validator` and Redocly's recommended rules; a generated app's live responses (24 requests: accounts, tokens, CRUD, errors) match its document. An independent review (review51) found no high-severity issue; fixed: validate's empty-value and non-zero `required` semantics, a user type named `Problem`, names under `go test` for package `main`, bodies on GET, durations in parameters, multipart fields, embedded pointers, paths OpenAPI can't tell apart, Windows line ends. No docs page or client generation (D280) |
| AP5 Docs & example | ✅ Done 2026-10-08 (design §12.2, D281–D284): "Tutorial: build an API" in getting started, and `examples/bookmarks`, the JSON API it builds (with the user's choice of a new small example): `anetos new --stack=api`, `make:auth`, `make:crud`, then bookmarks owned by their user, the routes behind a token, abilities per route, an archive action returning `web.Empty`, tests (ownership, abilities) and `openapi.json`; the example is checked against the generators (`TestAPITutorialProject`). Getting started's API path; the OpenAPI reference page (the guide keeps the steps). New `auth.RequireAbilities` (abilities on routes, documented as scopes), which `make:auth`'s API account group now uses in place of a generated `fullAccess`. An independent review (review52), which followed the tutorial step by step, found its tests step incomplete and the archive route ahead of its handler (both fixed), and that the example check missed changes to files the tutorial edits (it now undoes the tutorial's edits and compares whole files); also fixed: `RequireAbilities`' guest 401 names `Bearer` and a user load failure is a 500, the `url` rule's schemes are a `pattern` in the document |

All v0.4 work packages are done, and the exit criterion was checked on
2026-10-08 (see below). **v0.4.0 was tagged on 2026-10-08**: `v0.4.0`,
`cli/v0.4.0`, `admin/v0.4.0`,
`drivers/{sqlite,postgres,mysql,redis,s3,gcppubsub,gcs,anthropic,openai,gemini}/v0.4.0`
and `plugins/postmark/v0.4.0` (the modules still use `replace`
directives until M1b, in v0.5). Next: v0.5.

**Exit criteria check (2026-10-08)**

A reader who used only `docs/site`, the examples and `go doc` made a
shop API with `anetos new --stack=api`, `make:auth` and `make:crud
Product …`, called it as a client would, switched it to PostgreSQL and
MySQL, and validated its document; an audit checked the release against
the code, the docs and v0.3's API (`apidiff`). What they found is fixed:
a JSON body's bad date was "not valid JSON" and only the first wrong
type was reported (D285); a project switched to a database server
without `.env.testing` tested on SQLite (D286); `openapi.Check` passed
with an untyped route under the prefix left out of the document (D287);
browser clients couldn't read `Location` or the rate limits (D288);
the responses handing out tokens could be cached (D289); an optional
date and a `url` rule were wider in the document than the server
(D290); `examples/teams` and `examples/validation` had untyped
handlers; and doc gaps (deploying an API project, the deploy files that
still name SQLite, protecting `make:crud`'s endpoints, the upgrade guide,
the changelog's tense and missing entries).

| Criterion | Result |
|---|---|
| `anetos new shop --stack=api`, `make:auth`, `make:crud Product …` give a tested API | ✅ the generated tests (every account endpoint, the CRUD endpoints, the document) pass; `examples/bookmarks` and `TestAPITutorialProject` check the tutorial's project against the generators |
| with token auth | ✅ register, login with two-factor codes, tokens with abilities (`auth.RequireAbilities`), logout, password reset and verification by links to the client app |
| whose OpenAPI spec validates | ✅ the shop's, `examples/bookmarks`' and `examples/tracker`'s documents pass `openapi-spec-validator` and Redocly's linter (OpenAPI 3.1.0) |
| and documents every route | ✅ `openapi.Check` fails when a route under the prefix is left out (D287); the generated test runs it |
| on SQLite, PostgreSQL and MySQL | ✅ SQLite, PostgreSQL 16 and 17, MySQL 8.0, MariaDB 10.11 and 11.8 |

Left for later: 429s of the login routes and 409s of the two-factor
routes in the document (the handlers answer them, the document doesn't
say); pruning expired tokens; `?page=` past the last int; `doctor`
checks of `AUTH_CLIENT_URL` and CORS; `Vary: Cookie` on API responses;
`expires_at` with nanoseconds; a summary per route (`Route.Summary`);
`make:middleware` mentioning `web.Documented`; validating the documents
in CI; installing from a checkout before the modules are published
(M1b, v0.5).

---

### v0.5 — Design kits & public release

Goal: the developer picks the look (or none) at `anetos new` and can switch
it later; then the public release. **This is the first public release.**

| WP | Work package | Notes |
|---|---|---|
| CI1 | CI in parts | Before the kits, which add a generated project each: CI's tests in parts per Go release, side by side, the required checks keeping their names (design D291) |
| K1 | UI components | `anetos new` writes `views/ui`, a small set of templ components (button, field, card, table, badge, alert, nav, pagination…) in the app; the layout and the generators' pages (`make:auth`, `make:crud`, the tutorial) use them instead of raw class names (design D244), so a kit restyles the generated pages |
| K2 | Kits without a build step | Pico, Bootstrap and Bulma (with Bootstrap's small script for menus): their CSS vendored into `public/`, embedded in the binary, no CDN; each kit's `views/ui` and layout; light and dark where the framework has it |
| K3 | Tailwind | `anetos dev` and `anetos build` run Tailwind's standalone CLI (no Node): pinned version, checked download per platform, cached; `views/ui` with Tailwind classes |
| K4 | Picking and switching | `anetos new --css=anetos\|none\|pico\|bootstrap\|bulma\|tailwind`; `anetos css:use <kit>` swaps the stylesheet and `views/ui` (refusing to overwrite a changed `views/ui` without `--force`). Pages written with their own class names keep them; the docs say so |
| K5 | Docs | Guide per kit in "Style your app", screenshots in the docs |
| M8 | API stability pass | From v0.3: review every exported identifier, add deprecations, CONTRIBUTING, CODE_OF_CONDUCT, issue templates, governance note. In three parts: **M8a** the API guidelines and the API files (`api/*.txt`, checked in CI); **M8b** the review against them and its fixes (renames shimmed with `//go:fix inline` until v0.6, findings agreed with the user first); **M8c** the community files |
| M1b | Release plumbing | From v0.3: tag the modules, remove the `replace` directives from published `go.mod` files, the vanity import paths |
| M2v | Versioned docs | From v0.3 (M2): docs per minor version from v0.5, `main` labeled "unreleased" |
| AX1a | Coding agents: files, docs, check | Added 2026-10-24 at the user's request (`v05-security-and-agents.md`): `AGENTS.md` and skills in every new project and `agent:install`/`agent:update` for Claude Code, Codex, Copilot, Cursor and Gemini CLI; the docs in the tool (`anetos docs`); `anetos check` |
| AX1b-1 | Coding agents: the app describes itself | The app describing itself as JSON (`route:list --json`, `about`, `db:schema`, `--json` on the list commands), the tool's `model:list`, `llms.txt` on docs.anetos.dev (design agreed 2026-10-24, `v05-security-and-agents.md` §9) |
| AX1b-2 | Coding agents: the MCP server | `go tool anetos mcp`: docs, app info, routes, models, schema, migrations, check and doctor as MCP tools (read and check only), with the official Go SDK in `cli`; `agent:install` writes each agent's MCP config |
| SC1a | Security check: settings and routes | `security:check` in the app: unsafe settings and routes (form posts without CSRF, admin routes without a login check, login routes without a rate limit…), reports as text, JSON, SARIF and Markdown, an ignore file with reasons, basic and advanced levels |
| SC1b | Security check: source and dependencies | In the `anetos` tool: framework-aware rules on the project's code (SQL built from strings, unescaped HTML of input, open redirects…) and govulncheck, built in |
| SC1c | Security check: live | `--url`: a running site's headers, cookies, TLS, exposed files and error pages |
| AX1c | Coding agents: the security skill and what dogfooding taught | The security check in `check`, a skill for its findings (AX1c-1); the fixes Samiul's Claude-built apps call for (AX1c-2, moved after the release) |
| M9 | Launch | From v0.3: announcement post, awesome-go submission, community channels; the v0.5.0 GitHub Release, and the install commands back to `@latest` (`releasing.md`) |

**Exit criteria**

- A coding agent builds an app with accounts and a resource in a new
  project, following its `AGENTS.md`, with `anetos check` passing.
  Samiul's apps built this way (the dogfooding of AX1c-2) no longer gate
  the release (2026-10-25): they take months to start. The
  volunteer test is no longer a gate (2026-10-24): `v05-try-it.md` is a
  guide anyone can follow, and what testers find goes into a patch.
- Each kit's generated pages pass the generated tests and look right in
  light and dark (checked in a browser).
- No known P0/P1 bugs; every public API documented.

**Order** (agreed 2026-10-09, changed 2026-10-24): CI1, K1–K5, M8, M1b,
M2v, then AX1a, AX1b-1, AX1b-2, SC1a, SC1b, SC1c, AX1c-1, M9. M1b is real work: the v0.4.0 tags' `go.mod` files
require `anetos.dev/anetos v0.0.0-…` with `replace` directives, which
builds outside the repository ignore, so the modules can't yet be
installed from the module proxy.

**Progress**

| WP | Status |
|---|---|
| CI1 CI in parts | ✅ Done 2026-10-09 (design D291): `test-part` jobs (core with the repository-wide checks and budgets; cli; the other modules with the examples on PostgreSQL and MySQL) for each Go release; `test (…)` jobs under the required names pass when every part does |
| K1 UI components | ✅ Done 2026-10-09 (design §12.2, D292–D297; D244 accepted): `views/ui` in every web project, about 35 templ components (shell, page structure, forms, buttons, data; typed looks and tones; CSRF, method override and field errors built in), written by `anetos new` from a kit (`templates/kits/common` + `<kit>`: `anetos`, the starter theme, and `none`, plain HTML without classes, which `--css=none` now is); the layout, home and error pages and `make:crud`'s and `make:auth`'s pages call them and carry no classes (a test enforces it); older projects get the kit's `views/ui` from the first generator that needs it; `web.MustURL`; the tutorial (example and pages) and the tracker (with its own components) moved to it. Screenshots of a project made with `new`, `make:crud` and `make:auth` match v0.4.0's pixel for pixel in light and dark, except the error page's detail (now muted) and timestamps; the tracker's differ where its components now use the kit's spacing, and where two of its bugs are fixed |
| K2 Kits without a build step | ✅ Done 2026-10-09 (design §12.2, D298–D300): `anetos new --css=pico\|bootstrap\|bulma` (Pico 2.1.1, Bootstrap 5.3.8, Bulma 1.0.4), each kit's `views/ui` in its framework's markup with the framework's files as released and its license vendored into `public/static/` (`scaffold.KitVersions`, `scripts/update-kits.sh`, a test checking the versions), an `app.css` for the rest, Bootstrap's bundle and a dark-mode script, Bulma's menu script; one layout and the same pages for every kit (a test builds the pages against each kit's `views/ui`); `ui.NavItem`; `view.Assets` gzips text files. Checked in screenshots, light and dark and at a phone's width |
| K3 Tailwind | ✅ Done 2026-10-09 (design §12.2, D301–D303): `anetos new --css=tailwind` (Tailwind CSS 4.3.3): `views/ui` with utility classes, `views/ui/tailwind.css`, and the `app.css` compiled from the kit's components, prebuilt and committed; package `cli/internal/tailwind` downloads the standalone CLI per platform (musl detected) from GitHub releases into the user cache, checked against digests in the source, `ANETOS_TAILWIND` to override; `anetos dev` (offline: warns, keeps app.css), `anetos build` and the new `anetos css:build [--check]` compile it; the Dockerfile caches the download; CI's latest Go `cli` part downloads the real binary and checks the prebuilt CSS and a generated project's. Checked in screenshots, light and dark and at a phone's width |
| K4 Picking and switching | ✅ Done 2026-10-09 (design §12.2, D304–D306): `anetos new --css` takes all six kits (K1–K3); `views/ui/kit.json` records the kit and the digest of each file it wrote (`anetos new`, the generators' `WriteUI`); `anetos css:use <kit> [--force]` switches (or, with the same kit, updates) the kit's files, removes the old kit's, refuses without `--force` when a kit file changed or a file in the way isn't the kit's, keeps and lists the app's own `views/ui` files, adds `nav.menu` to older locale files, prints the Dockerfile's Tailwind cache line; a test switches a project with `make:crud` and `make:auth` through every kit, each building and passing its tests, and back to the starter theme's files; the tutorial and the tracker have records (the tracker's kit files, changed, are refused without `--force`) |
| K5 Docs | ✅ Done 2026-10-10 (design §12.2, D307): a guide per kit (starter theme, none, Pico, Bootstrap, Bulma, Tailwind CSS: what it looks like, changing its colors, its other components, common problems), "Style your app" with a table of the kits and a gallery, the Tailwind section moved to its guide; 24 WebP screenshots (list and form, light and dark; the phone menu of Bootstrap and Bulma) made by `scripts/kit-screenshots/run.sh`; `make docs-check` checks images (exist, alt text, every image shown); the documentation guide says how |
| M8a API rules and files | ✅ Done 2026-10-10 (design §23, D308, D309): `docs/contributing/api-guidelines.md` (names, constructors and options, context and errors, types and interfaces, what to export, doc comments, changing the API with `//go:fix inline` deprecations kept one minor); `internal/cmd/apisnap` writes `api/<module>.txt` for the 13 library modules (about 2,900 lines) and `make api-check`, part of `make check` and CI's core part, fails when they differ from the source |
| M8b-1 Constructing services | ✅ Done 2026-10-10 (design D310): every `X.ForApp(app, …)` is `X.New(app, …)` (17 packages; `openapi.Register`), the constructors from parts renamed (`cache.NewWithStore`, `events.NewBus`…, `session.NewSession`), `ForApp` kept deprecated with `//go:fix inline` until v0.6; a second `New`/`db.Connect` for one app is an error in every package (`encryption.New` returns the same one); the guidelines' first rule is the familiar word; the lifecycle page explains `setup`; the upgrade guide's table. Part of M8b, after the API and vocabulary reviews (`docs/planning/m8b-plan.md`) |
| M8b-2 Settings | ✅ Done 2026-10-10 (design §7, D311): every key starts with its area; `DB_DRIVER`, `DB_NAME`, `DB_USER`, `DB_MIGRATE_ON_START`, `DB_MIGRATE_READINESS`, `DB_SEARCH_*`, `CACHE_DRIVER`, `SESSION_TTL`, `SESSION_MAX_TTL`, `AUTH_REMEMBER_TTL`, `QUEUE_POLL_INTERVAL`, `APP_LOCALE_STRATEGY`, the config fields with them (`db.Config.Driver`/`Name`/`User`…); the former names read until v0.6 through `config`'s new `was` tag, logged once and listed by doctor; doctor warns about `.env` keys of a known area that nothing reads, with a pointer for other frameworks' names; `PORT` and `DATABASE_URL` as fallbacks |
| M8b-3 Logging in | ✅ Done 2026-10-10 (design §15, D312): "log in"/"log out" in the API, the pages, the messages and the docs; `Auth.Login` asks for the two-factor code (`SignIn` deprecated); `LogoutOthers`, `LogoutEverywhere`, `Supports…` feature checks, `WithUser` (was `ActAs`), `ErrNoPendingLogin`, `ErrUserNotFound`, `social.NoAccountError`, `anetostest.SocialLogin`; the admin's "Impersonate"; "two-factor authentication"; the locale keys `login_with`, `login_again`, `login_first` (and the bn, es, fr translations in anetos-dev/locales); old names deprecated until v0.6 |
| M8b-4 Commands and the project | ✅ Done 2026-10-10 (design §12.2, §17, D313): CRUD route names = handler names (`create`, `delete`; the admin's `new`/`create`/`delete`); `route:list`, `plugin:list`, `plugin:env`, `locale:check`, `anetos generate`, `locale:add`, `make:admin-resource` (old names as `cmd.Command.Former`, warning until v0.6); `schedule:run` runs the due tasks (`Scheduler.RunDue`), `schedule:test`, `queue:work`, `schedule:work`; `key:generate` writes `.env` (`--force` keeps the old key in `APP_PREVIOUS_KEYS`, `--show`); `--flag` in help; `public/` at `/` with `web.Router.Static` and a `robots.txt`; `loggedIn` group in both stacks; "CSS framework" wording, `views/ui/css.json`, guides named after the frameworks |
| M8b-4b Short command names | ✅ Done 2026-10-10 (design §17, D314): each part of a command's name may be cut short while it still means one command, in the app binary and the `anetos` tool (`./app r:l`, `anetos g`, `anetos m:c`); an ambiguous one lists the candidates |
| M8b-5a The rest of the API: names | ✅ Done 2026-10-10 (design D315, `m8b5-api.md`): constructor options with `With`, `events.Option`/`ListenOption`, `audit.TrackOption`, no SDK types in the s3 and gcppubsub options; request values `web.CurrentRoute`, `web.ClientIP(ctx)`, `session.WithSession`, `storage.DiskFrom`; `anetos.Operation` (was `Unit`); process types `web`, `worker`, `scheduler`, `listener` (were roles `http`, `workers`, `listeners`); `db.AllowRepeatedQueries`, `TxWithOptions`, `Prunable`, `Page.HasNext`, `UniqueWithoutTrashed`; `pubsub.Tries`, `c.EventStream()`, `web.Render`, `web.WrapHandler`, `Session.GetString`, `ai.NewTool`, `cache.Delete`; `i18n.MailLocalePreference`, `storage.TemporaryURLBackend`; the admin's usual admin-panel names; `views/ui` variants and sizes. Old names deprecated until v0.6 |
| M8b-5b The rest of the API: shapes and bugs | ✅ Done 2026-10-11 (design D316): `ai.Request.Options []any` and `ProviderOptions(v...)`, `ai.Embed(ctx, texts, opts...)` with `ai.Dimensions`, `ai.ConstraintKeywords()`, gemini `Params`, `db.Watch` options, sealed `db.Dialect`, `Router.As` derived, `HTTPError.Wrap` copies, `CSRFOption`, `ext.HasListeners.Listeners`, temporary URLs checked for attachments, the unused exports removed; the API review's bugs fixed (nil queue store, negative grace and tool limit, translated budget message, `openapi.Register` twice, `cache.Remember`, `auth.Config.Validate` order, `audit.History` cursor, `anetostest.App.Disk`, session log attribute) and its doc items |
| M8b-6 What a newcomer reads | ✅ Done 2026-10-11 (design D317, `m8b6-newcomer.md`): the website, the docs home and the locales README say v0.5 is the first public release; the docs take v0.5 as their baseline (v0.1–v0.4 "Since" notes, columns and badges removed, old upgrade guides under "Before the first public release"); a glossary page, first in Concepts, with other frameworks' words; an "Operations" section; navigation renamed and Concepts in the top menu; the `anetos` package doc with a compiling `main.go` example; "typed columns", "process type", "background component", `web.H` and `StatusCoder` notes, new "Coming from another framework?" notes |
| M8c Community files | ✅ Done 2026-10-11 (design D318, `m8c-community.md`): a new public `anetos-dev/.github` repository with the organization's defaults (the code of conduct, Contributor Covenant 3.0, reports to conduct@anetos.dev; a short CONTRIBUTING pointing to each repository; SUPPORT; SECURITY; default issue forms; the organization's profile); in anetos, CONTRIBUTING.md (designing first, the Definition of Done, Apache-2.0 §5 without CLA or sign-off, AI assistants), GOVERNANCE.md (the lead maintainer, decisions in public, becoming a maintainer, succession) and issue forms (bug, feature, docs; questions to Discussions); the locales README's commands renamed in M8b-4 |
| M1b Release plumbing | ✅ Done 2026-10-11 (design §23, D319, `m1b-release.md`): every published module (core, cli, admin, drivers, plugins) is released with one version and requires the others at it (`make release VERSION=…` sets them and prints the tags); `cli` builds against the checkout through `cli/go.work` instead of a `replace`, so `go install …/cli/cmd/anetos@vX` works; v0.1.0–v0.4.0 retracted; `anetos new` and `anetos add` (first-party plugins) take the tool's own version; CI's release rehearsal installs the committed tree from a module proxy on disk and builds a new web and API project on every push; `docs/contributing/releasing.md`; `v0.5.0-rc.1` tagged for the volunteer test |
| M2v Versioned docs | ✅ Done 2026-10-11 (design §23, D320, `m2v-versioned-docs.md`): docs.anetos.dev has one site per minor version from v0.5, each from its newest patch tag (the latest release at the root, `main` at `/main/` labeled unreleased, older ones at `/v0.N/`; `main` at the root until v0.5.0, with a banner pointing at the release candidate), found from the tags by `anetos-dev/docs`'s `versions` command; a version menu to the same page in another version, a banner on every version but the latest, search per version, only the latest indexed; the `Docs` workflow also runs on core tags, which `releasing.md` pushes on their own |
| M8d Anetos on its own terms | ✅ Done 2026-10-11 (design §1, D321): every text (docs, READMEs, godoc, the website, the organization profile, design and planning docs, the whole CHANGELOG) describes Anetos as a new Go framework, not aimed at or modeled on another; "Coming from another framework?" notes and the glossary's "Elsewhere" column name several frameworks in alphabetical order; facts without names; the rule is in the documentation guide §8, both CLAUDE.md files and the handoff |
| AX1a Coding agents: files, docs, check | ✅ Done 2026-10-24 (design §17.1, D322–D324, `v05-security-and-agents.md`): `anetos new` writes `AGENTS.md` (the project, commands, layout, conventions, "run `anetos check`"), `CLAUDE.md` and `GEMINI.md` importing it, and nine `anetos-*` skills in `.agents/skills` and `.claude/skills` (`--no-agent` skips them); `agent:install [--agent=…]` and `agent:update` keep the developer's text and skills; `doctor` warns when they're stale; `anetos docs` prints and searches the docs at the project's version (package `anetos.dev/anetos/docs`); `anetos check` generates, builds, vets, tests and runs doctor (`--json`); the guide "Build with a coding agent". Review71's 20 findings fixed (a wrong `c.Render` and API auth middleware in the skills, check without `.env`, the name from the deploy unit, CRLF, pruning with `--agent=`, whole-word search, links as pages; a test that checks the functions and types the agent files name against `api/anetos.txt`) |
| AX1b-1 Coding agents: the app describes itself | ✅ Done 2026-10-24 (design §17.1, D325, D326): `./app about [--json]` (versions, services, components, the settings read with their values, secrets hidden, defaults marked), `./app db:schema [--json] [table…]` (`migrate.Runner.Inspect`, on SQLite, PostgreSQL, MySQL and MariaDB), `--json` on `route:list` (handlers, types, every middleware by name: `MiddlewareDoc.Name`/`Detail`, `Router.GlobalMiddleware`), `migrate:status`, `schedule:list`, `plugin:list` and `help`; `go tool anetos model:list [--json]`; AGENTS.md's "Ask the app"; docs.anetos.dev's `llms.txt`, `llms-full.txt` and pages as Markdown (docs repo) |
| AX1b-2 Coding agents: the MCP server | ✅ Done 2026-10-24 (design §17.1, D327): `go tool anetos mcp` (stdio, the official Go SDK in `cli`): `docs_list`, `docs_read`, `docs_search`, `model_list`, `app_about`, `route_list`, `db_schema`, `migrate_status`, `command_list`, `check`, `doctor`, read and check only; `anetos new` and `agent:install` add it to `.mcp.json`, `.vscode/mcp.json`, `.cursor/mcp.json`, `.gemini/settings.json` and `.codex/config.toml`, keeping other servers |
| SC1a Security check: settings and routes | ✅ Done 2026-10-25 (design §20, D328): `./app security:check` and `go tool anetos security:check`: the doctor's security findings (`Finding.Rule`, `Check.Security`) and the route rules (`route.csrf`, `route.login`, `route.debug`, `route.rate-limit`, advanced `route.api-auth`) and `setting.log-level`, each finding with its place (routes record their file and line), fix and OWASP category; text, JSON, SARIF and Markdown; `security-ignore.yaml`; `route.Public(reason)`; `App.AddSecurityRule` and `web.RouteRule` for apps' and plugins' rules |
| SC1b Security check: code and dependencies | ✅ Done 2026-10-25 (design §20, D329): the tool's `security:check` checks the code (a go/analysis analyzer: request data to SQL, HTML, redirects, commands; `InsecureSkipVerify`, `math/rand` for secrets; advanced: paths, outgoing URLs, models bound from requests, records loaded without an access check, built SQL), secrets in the files, and govulncheck built in, and passes them to the app's report (`--findings`); `doctor --vuln` uses the built-in govulncheck |
| SC1c Security check: the running site | ✅ Done 2026-10-25 (design §20, D330): `security:check --url=URL` checks the deployed site from outside (headers, cookies, TLS, HTTPS, exposed files, stack traces; advanced: CORS, TRACE, versions, certificate expiry), on `APP_URL`'s host or localhost unless `--allow-host`; `--live-only` for CI after a deploy |
| AX1c-1 Coding agents: the security check | ✅ Done 2026-10-25 (design §17.1, D331): `check`'s `security` step (basic rules; the code only without a `.env`), the MCP server's `security_check` tool, the `anetos-security` skill |
| AX1c-2 Coding agents: lessons from real apps | Moved after the release (2026-10-25): see v0.6 |
| M9a Launch: the release | ✅ Done 2026-10-25: v0.5.0 (the CHANGELOGs' `[0.5.0]` sections, the install commands back to `@latest`, the README's and the website's status, `make release`), the GitHub Release's notes, a News section on anetos.dev with the announcement, drafts for Show HN, r/golang and the Gophers Slack (posted by Samiul); questions go to GitHub Discussions |
| M9b Launch: awesome-go | Coverage done 2026-10-25 (design D332): `make cover` merges the published modules' coverage (87.4%), CI's `coverage` job sends it to Codecov on main (enabled; the first upload went through), badges in the README. The submission waits for March 2027: awesome-go takes a project five months after its first commit (2026-09-29), with an open-source license, a SemVer release, docs in English, a coverage report of 80% or more (90% for data packages: `db` is 87%, should a reviewer count it as one) and links to pkg.go.dev and the coverage report |

---

### v0.6 — Frontends

Goal: Vue, React and Svelte work with Anetos two ways (design §12.2,
D333–D337; `docs/planning/v06-plan.md`, agreed with Samiul 2026-10-25):

1. **The app as an API with a separate frontend** (a Vite SPA, Next.js,
   Nuxt, SvelteKit, a mobile app): Anetos supplies what the integration needs:
   login from the browser, TypeScript types from the Go code, one origin
   in development, and optionally one binary in production. v0.6 has one
   complete example frontend (React) and a guide; scaffolds per framework
   (`--frontend=`) come in v0.7.
2. **A frontend tied to the Go app**, on the Inertia protocol: routes,
   handlers, login and validation stay in Go, and the pages are Vue,
   React or Svelte components, scaffolded by `anetos new
   --stack=vue|react|svelte`, `make:auth` and `make:crud`.

The frontend stacks need Node and npm; the web and API stacks stay
Node-free (D337).

| WP | Work package | Notes |
|---|---|---|
| DR1 | Remove v0.5's deprecations | The names v0.5 deprecated (D309), its former settings, command names, process types and `unique_live`, and the tool's support for projects made before v0.5; settings, commands and the rule refused with the new name (D338–D340); the upgrade guide `docs/site/upgrade/v0.6.md` |
| V1 | Vite | A view helper that reads Vite's manifest (or the dev server's hot file) and writes the tags; the build output embedded in the binary; `anetos dev` runs Vite beside the app, `anetos build` and the Dockerfile run `vite build`; a check for dev mode left on in production; usable from the web stack too |
| V2 | Inertia adapter | The server side of Inertia v3's protocol: pages, asset versioning, partial reloads, shared, optional, deferred and merged props, the validation-error bag through the session, 303 and external redirects, CSRF by cookie and header (SSR later) |
| TS1 | TypeScript types | `.ts` types from the typed handlers' inputs and results and from Inertia props, generated in Go; a typed fetch client; `--check` (D336) |
| DOC1 | Cloud platforms | Added 2026-10-26 from Samiul's docs feedback: the guide "Deploy to a cloud platform" (D357–D360) |
| SP1 | Login for SPAs | Session cookies on the API stack for listed first-party origins, CSRF by cookie and header, CORS credentials for them; tokens unchanged (D334) |
| SP2 | Serving an SPA | The built SPA embedded and served by the binary with the client-route fallback; development through Vite's address, which forwards `/api` (D368); the React example frontend with login, registration and reset pages; the guide, also for a separate repository, a CDN, Next.js, Nuxt and SvelteKit (D335) |
| V3 | Inertia stacks | `anetos new --stack=vue\|react\|svelte`: layout and pages, `make:auth`'s and `make:crud`'s pages per framework, the coding agents' files and skills |
| SD1 | Security docs | Added 2026-10-28 (Samiul: "Secure your app" said nothing of the security check's system or v0.6's): the guide as the hub (what Anetos protects in each stack, the tools, the checklist); a new guide, "Protect your app in the browser" (CSRF per stack, the SPA's cookie, CORS, a Content-Security-Policy per stack, escaping). Docs only; its own commit before V4 |
| V4 | Docs and exit check | A guide per stack, the htmx-to-SPA migration guide, the concept page; a docs-only walkthrough and an audit |
| V5 | Release | The dependencies Dependabot proposed, the bugs reported since v0.5 (#27), then v0.6.0 (the CHANGELOGs dated, the README, the website's news, the GitHub Release) |
| AX1c-2 | Coding agents: lessons from real apps | From v0.5 (2026-10-25): as Samiul builds his apps with coding agents (a dogfooding log as a project doc), the fixes they call for, in v0.5.x patches or here |

**Order** (agreed 2026-10-25): DR1, then the shared and API pieces
before the stacks: V1, V2, TS1 (then DOC1), SP1, SP2, V3, SD1, V4, V5; AX1c-2 when Samiul's
apps start. Estimate: 5–7 weeks part-time; V3 (three frameworks' pages,
each tested by building a generated project with `npm install` in CI)
is the largest and least predictable.

**Exit criteria**

- `anetos new shop --stack=vue` (and `react`, `svelte`), `make:auth`,
  `make:crud Product …` give a tested app whose pages are the
  framework's components, on SQLite, PostgreSQL and MySQL, built into
  one binary.
- An API project and the React example frontend log in with a cookie
  from the browser and share TypeScript types generated from the Go
  code, served from one binary.
- No known P0/P1 bugs; every public API documented.

**Progress**

| WP | Status |
|---|---|
| DR1 Remove v0.5's deprecations | ✅ Done 2026-10-26 (design §7, §23, D338–D340): 81 identifiers removed from the core, `admin`, the drivers and postmark (`api/*.txt`); the 13 settings renamed in v0.5 refused when set without their new names (`was:"OLD,removed"`, `config.RenamedError`); the old command names, `schedule:run <task>`, process types, `unique_live`, a plugin's `Listen` and a backend's `SignedURL` refused with the new name; the tool's support for projects made before v0.5 removed (`make:crud` and `make:auth` name `css:use --force` without `views/ui`); the upgrade guide `upgrade/v0.6.md`; also `releasing.md`'s pkg.go.dev check |
| V1 Vite | ✅ Done 2026-10-26 (design §12.2, D341–D345): package `view/vite` (`vite.New`, `@vite.Tags` from the build's manifest, `vite.Handler` for `/build/`, `vite.URL`, `VITE_DEV_URL`); `anetos new --vite[=ts\|js]` and `anetos vite:install [--js]` (`frontend/` with a `go.mod` guard, the app wired, a Node stage in the Dockerfile); `anetos dev` runs Vite and forwards `/build/` (hot reload through its address); `anetos build` builds the frontend (`--no-frontend`), `anetos check`'s `frontend` step; refused where deployed: `VITE_DEV_URL`, a missing build; guide "Bundle JavaScript and CSS with Vite"; CI's latest Go cli part builds a frontend with Node and checks the binary embeds all of it; only web projects (an API project's `frontend/` is SP2's). Review81's findings fixed (files named `_…` left out of the binary, Vite on `::1`, terminal clearing, `vite:install` without `templ generate`, CRLF files). Not run here: the Docker image (no Docker daemon), macOS and Windows, pnpm/yarn/bun |
| V2 Inertia adapter | ✅ Done 2026-10-26 (design §12.2, D346–D351): package `web/inertia` (typed pages `inertia.NewPage[P]`, `inertia.Prop[T]` for optional, deferred, merged, once and always props, shared props, errors and error bags, flash, history encryption, `Location`, the middleware's 409 for asset versions, 303 and fragment redirects, `ErrorPages`); `web.WithXSRFCookie` and `X-XSRF-TOKEN`; error pages that respond themselves; `vite.Vite.Version`; `anetostest`'s Inertia assertions; `examples/inertia` (React) checked with the real client in Chromium; guide and reference. Not here: SSR, infinite scroll, Precognition (backlog) |
| TS1 TypeScript types | ✅ Done 2026-10-26 (design §12.2, D352–D356): package `web/typescript` (`Register`, `Generate`, `Check`; the `types` command) writing `frontend/src/types/api.ts` (the typed handlers' types with the OpenAPI document's schemas, now in `internal/jsonschema`, and a client: `createApi`, a function per route, `ApiError`) and `pages.ts` (the listed pages' props, shared props, `PageProps<C>`, Inertia's `usePage` augmentation); `inertia.WithPages` (unlisted pages fail in development and tests); `anetos generate` and `anetos dev` run the command; `examples/inertia` typed from it. Checked with `tsc --strict` and the client in Node against a Go server. Scaffolding it into projects: V3 and SP2 |
| DOC1 Cloud platforms | ✅ Done 2026-10-26 (design §21, D357–D360; from Samiul's docs feedback): the guide "Deploy to a cloud platform" (Google Cloud Run, Azure Container Apps, Amazon ECS on Fargate, DigitalOcean App Platform, Kubernetes, Fly.io, Render), each section in the page's sidebar; `APP_PROCESS_TYPES`, `HTTP_CLIENT_IP_HEADER` (`web.ClientIPHeader`), `DB_TLS_CA` as PEM text; the tutorial's chapter 5 retitled "Full-text search" |
| SP1 Login for SPAs | ✅ Done 2026-10-27 (design §12.2, D361–D364): `HTTP_SPA_ORIGINS` (first-party requests by `Origin` or `Referer`, CORS with credentials and `X-XSRF-TOKEN`, accepted by `web.CSRF`); `web.FirstPartyOrigins`, `web.IsFirstParty`, `web.FirstParty`; `make:auth` (API) logs the SPA in with a session cookie on the same endpoints (registration, login, two-factor, logout), cookie sessions, inert while the setting is empty; `examples/bookmarks` tests it; guide "Log in from your SPA with a session cookie" |
| SP2 Serving an SPA | ✅ Done 2026-10-27 (design §12.2, D365–D369): `vite.SPA` (the build in `public/spa`, `index.html` for a browser's paths, `vite.Except("/api/")`, `Vary: Accept`; a deployed binary without the build refuses to start; doctor `spa`); `web.Router.Fallback`; `vite:install` and `anetos new --stack=api --vite` write a plain TypeScript or JavaScript SPA (with `make:auth`'s routes: login with two-factor codes, registration, logout, the email links' pages) and wire it (`typescript.Register`, `vite.SPA`, `public/public.go`, `HTTP_SPA_ORIGINS`, the Dockerfile); `anetos dev` runs its Vite at `localhost:5173`, which forwards `/api`; `make:auth` and `make:crud` update its client; `examples/spa`, the bookmarks API with a React SPA (React Router, plain CSS, the generated client); guide "Build a single-page app"; `docsnippets` checks TypeScript regions. Checked in Chromium (Playwright) against the built binary and `anetos dev`: every page of the example, and the scaffold's login, verification and reset. Review86's findings fixed, but the dev proxy's fixed target (`127.0.0.1:8080`, documented). Not run: the Docker image, macOS and Windows |
| V3a Inertia stack: React | ✅ Done 2026-10-27 (design §12.2, D370–D376): `anetos new --stack=react` (the web stack's Go with React pages in TypeScript and the starter theme: `app/handlers/pages.go`, `views/app.templ`, `frontend/` with the layout, `components/ui.tsx`, `i18n.ts`, Home and Error); `make:auth`'s and `make:crud`'s React pages, the layout's account menu and nav links, the shared user; `make:admin`'s banner in the root view; `css:use` refuses; agent files and skills for the stack; `i18n.Messages`, `typescript.Config.Routes` (`routes.ts`), `Page.Responder`, paths in `AssertInertiaProp`. CI builds a generated project with `make:auth` and `make:crud` (`TestNewProjectInertia`); browser-tested by hand (home, errors, the accounts' flows, CRUD with every field type, pagination, `anetos dev` with React refresh). |
| V3b Inertia stack: Vue | ✅ Done 2026-10-28 (design §12.2, D377–D378): `anetos new --stack=vue` (Vue single-file components: `Layout.vue`, `NavLink.vue`, `components/ui/` a component a file with an `index.ts`, Home and Error; `vue-tsc` on TypeScript 6, which TypeScript 7 can't run); `make:auth`'s and `make:crud`'s Vue pages; the stacks' differences in one table (`inertiaStacks`); the CLI's messages, the agent files and the docs for both. `TestNewProjectInertia` builds a project of each stack. Browser-tested by hand as V3a. |
| V3c Inertia stack: Svelte | ✅ Done 2026-10-28 (design §12.2, D379–D380): `anetos new --stack=svelte` (Svelte 5 components with runes: `Layout.svelte`, `NavLink.svelte`, `components/ui/` with `Title`, `routes.ts` following the page's locale prefix; `svelte-check` on TypeScript 6); `make:auth`'s and `make:crud`'s Svelte pages; CI's frontend job (`make test-frontend`), apart from the cli part, which had reached 14 of its 15 minutes. Browser-tested by hand as V3a and V3b |
| SD1 Security docs | ✅ Done 2026-10-28: "Secure your app" rewritten as the hub (what Anetos protects, by stack; the tools: `check`, `doctor`, `security:check`, its live checks, the agents' MCP tool and skill; the checklist before going live); new guide "Protect your app in the browser" (CSRF per stack, the SPA's session cookie, CORS, a Content-Security-Policy that fits every stack's pages, escaping, the session cookie); links from the security check's rules and the frontend guides; the `anetos-security` skill points to both. The policy was tried in the browser on generated web (starter theme, Bootstrap, Pico), React, Vue and Svelte projects and `examples/spa`. Review90's findings fixed, among them the `systemd-run` command of step 1, which now runs as the service's user (not tried on a systemd host). A `web.CSP` helper with nonces is in the backlog |
| V4 Docs and exit check | ✅ Done 2026-10-28 (CI green on V4c). **V4a** (2026-10-28): "Build pages in React", "in Svelte", "in Vue"; "Move htmx pages to Inertia" and "Move htmx pages to an API and an SPA"; the concept page "Frontends" (Samiul's choices: the guides' code illustrative, checked once in generated projects with a browser; both moves as guides; one concept page; four docs-only readers in V4b). Tried while writing: the drafts page in each stack, a web project moved to React page by page then whole, an API project on a web project's database. `inertia.Middleware` loads non-Inertia pages whole for the client's visits (D381); `make:crud`'s formatting fixed. **V4b** (2026-10-28): four docs-only readers (a React shop, a Svelte library in two languages, a web project moved to Vue, an API with a Svelte SPA), each on SQLite, PostgreSQL and MySQL and a production binary, and an audit of the API and the docs; what they found is fixed (below). **V4c**: the coding agents' files (`AGENTS.md`, the crud, page, api and test skills) carry the findings |
| V5 Release | ✅ v0.6.0 released 2026-12-08 (Samiul: v0.6.0 without a release candidate). First (`834c3a3`): the dependencies of Dependabot's open pull requests (#18, #21–#23, #28–#30), gRPC and the Google API client no longer held back (GO-2026-6443 doesn't affect gRPC's releases), templ v0.3.1118; `Schema.Alter` drops and renames columns outside a search index (#27). Then the release commit: the CHANGELOGs dated, the README's status and its v0.6 entry, `make release VERSION=v0.6.0`; the website's news post |


**Exit criteria check (2026-10-28)**

Four readers who used only `docs/site`, the examples and `go doc` built
a shop with the react stack (accounts, products, a page of their own
with a shared prop, guests reading and users writing, a
Content-Security-Policy), a library with the svelte stack in English
and Bengali with the locale in the URL, an events app moved from the
web stack to Vue page by page with "Move htmx pages to Inertia", and a
notes API with a Svelte SPA logged in by its session cookie and a curl
client with a token; each switched to PostgreSQL and MySQL, ran its
tests there, and ran its built binary with production settings, checked
in a browser. An audit checked the release's API against v0.5.0
(`api/*.txt`), the upgrade guide, the CHANGELOG, the references and the
exit criteria. What they found is fixed: `anetos check` and `build`
type-checked the frontend against stale types (D384); the guides' search
box matched case-sensitively on PostgreSQL only (`ContainsFold`, D383);
CI had no evidence for the Inertia stacks on PostgreSQL and MySQL, nor
for the examples' frontends (D382); `make:crud`'s comments said "a
event"; and the docs gained guests-read-users-write routes, a locale
switcher for the Inertia stacks, Inertia in the testing guide, the
stacks in the getting-started pages, MySQL `DB_URL`s, and the moves'
missing steps (a model's pages move together, the home page, your own
changes, social-login users, the API's routes behind the login).

| Criterion | Result |
|---|---|
| `anetos new --stack=vue\|react\|svelte`, `make:auth`, `make:crud`: a tested app of components, on SQLite, PostgreSQL and MySQL, in one binary | ✅ CI's frontend job: each stack built, type-checked, tested and embedded (`TestNewProjectInertia`), and a react project's tests on PostgreSQL and MySQL (`TestNewProjectInertiaServerDatabases`, D382); the readers' apps on all three databases, built and run |
| An API project and the React example frontend log in with a cookie and share generated types, from one binary | ✅ `examples/spa`'s tests (the session login, the XSRF cookie, two-factor codes, another origin refused; `typescript.Check`), its frontend built and type-checked in CI with the tests run on the build (D382); a reader's API with its own SPA, in a browser against the binary |
| No known P0/P1 bugs; every public API documented | ✅ none known; `make api-docs`, the configuration and CLI references complete (the audit), the upgrade guide covering every removed name |

Not run: macOS and Windows, pnpm, yarn and bun, the Docker image's Node
stage (no Docker daemon here); the dev proxy's address stays
`127.0.0.1:8080` unless `vite.config.ts` is changed (documented).
Left for later, from the readers: a fixed port for Vite under `anetos
dev`, warning when a page's prop takes a shared prop's name, a locale
switcher written by the stacks, a decimal type in `make:crud`.
---

### v0.7 — Frontend scaffolds and CSS kits

Goal: finish v0.6's frontend work (`docs/planning/v07-plan.md`, agreed
with Samiul 2026-12-08). Organizations (#31) come after v0.7, discussed
first.

1. **SPA scaffolds for API projects**: `anetos new --stack=api
   --frontend=react|vue|svelte` (D333's second half): the SPA with
   `make:auth`'s and `make:crud`'s pages, on the generated client,
   served by the binary. React with React Router, Vue with Vue Router,
   Svelte on SvelteKit in SPA mode; each reuses its framework's Inertia
   components.
2. **CSS kits for the frontend stacks**: all six of the web stack's
   kits (`anetos`, `none`, `pico`, `bootstrap`, `bulma`, `tailwind`)
   for the react, vue and svelte stacks and the SPAs, their CSS from npm
   through Vite.
3. **v0.6's readers' leftovers**: a fixed Vite port under `anetos dev`,
   a warning when a page's prop takes a shared prop's name, a locale
   switcher written by the stacks.

| WP | Work package | Notes |
|---|---|---|
| DEP1 | Dependencies (#32) | Dependabot's grouped bumps, with `examples/inertia` and `examples/spa` tidied: Dependabot has skipped those two modules (the only ones with a nested `frontend/go.mod`) in every group, so each group failed CI |
| L1 | Readers' leftovers | A fixed Vite port under `anetos dev`; a development-time warning when a page's prop takes a shared prop's name; the stacks write a locale switcher |
| SP3 | SPA scaffolds: design and React | The flag and its rules, the SPA's layout (router, layout, login state, the Inertia stack's components), `make:auth`'s and `make:crud`'s pages on the generated client, serving, the agent files; React first |
| SP4a | Vue SPA | The same for Vue (Vue Router) |
| SP4b | Svelte SPA | The same for Svelte, on SvelteKit in SPA mode (its build set for `//go:embed` and `vite.SPA`) |
| K5 | CSS kits for the frontend stacks | `--css` (six kits) for the three stacks and their SPAs, the CSS from npm through Vite (Tailwind through `@tailwindcss/vite`); `css:use` for an existing frontend; CI builds each |
| E7 | Docs and exit check | The guides and the concept page; docs-only readers and an audit; the SPAs' own account messages (`auth.spa.*`, `auth.status.logged_out`) translated in `anetos-dev/locales` (Samiul's choice, 2026-12-09) |
| R7 | Release | R7a: the generated inputs' labels as catalog keys, translated (D418; Samiul's choice, 2026-12-09). R7b: the dependencies Dependabot proposes then, the bugs reported since v0.6, v0.7.0 (directly, no release candidate) |

**Order** (agreed 2026-12-08): DEP1, L1, SP3, SP4a, SP4b, K5, E7, R7.
Estimate: 5–7 weeks part-time; K5 (six kits on six frontends) and the
Svelte SPA are the least predictable.

**Exit criteria**

- `anetos new notes --stack=api --frontend=react` (and `vue`,
  `svelte`), `make:auth`, `make:crud Note …` give a tested app whose
  SPA logs in by its session cookie, built into one binary, on SQLite,
  PostgreSQL and MySQL.
- Each frontend stack and SPA builds with each of the six kits.
- No known P0/P1 bugs; every public API documented.

**Progress**

| WP | Status |
|---|---|
| DEP1 Dependencies (#32) | ✅ Done 2026-12-08: Dependabot's bumps (`golang.org/x/crypto` v0.60.0, the MySQL driver v1.11.0, go-redis v9.24.1, `modernc.org/sqlite` v1.64.0, genai v1.80.0, openai-go v3.111.0, Google's auth v0.24.5, gofakes3 v1.4.0) with `examples/inertia` and `examples/spa` tidied |
| L1 Readers' leftovers | ✅ Done 2026-12-08 (design D388–D390): a language switcher in every page stack's footer (`ui.LanguageSwitcher` and `ui.LocaleLinks` in the web stack's six kits, a `languages` shared prop in the react, svelte and vue stacks), shown once the app supports a second locale; `inertia.New` warns in development and tests of a page's plain prop named as a shared one; the Vite port stays free behind `anetos dev` (Samiul's choice) and the stack guides' sentence about it is corrected |
| SP3 SPA scaffolds: React | ✅ Done 2026-12-08 (design D391–D397): `--frontend=react` on `anetos new --stack=api` and `vite:install` writes a React SPA (React Router 8, the react stack's components and theme, a layout with the language switcher, a client that sends the page's language, a `Form` that shows the API's errors by field); `make:auth` writes its account pages (all but API tokens) and `make:crud` a model's pages; the text comes from the app's catalogs through `typescript.Config.Messages` (`messages.ts`); checked by type-check and build (`TestNewAPIProjectReactSPA`) and by hand in Chrome |
| SP4a Vue SPA | ✅ Done 2026-12-08 (design D398–D401): `--frontend=vue` writes the Vue SPA (Vue Router 5 with one route table, `router.ts`; `App.vue`, `Layout.vue`, the vue stack's components with `RouterLink`; the language as module state in `i18n.ts` with `useT()`; a `Form` component with a scoped slot; `notice.ts`, `title.ts`); `make:auth`'s pages guarded by route `meta` in a `beforeEach` guard, `AuthGate` for an API that can't be reached; `make:crud`'s pages; the frameworks' differences in one table (`spaKits`), the catalogs and the API client shared (`spa-common`); the SPAs' sort links styled; checked by `vue-tsc` and build (`TestNewAPIProjectVueSPA`) and by hand in Chrome. Review95's findings fixed (the guard's redirect replaced the page before it in the history; an SPA of the developer's own taken for the scaffold's, now known by its route table's comment; new and edit sharing a form's typed values; errors kept across items; the lists of what to add by hand lost when the build fails; a check for the catalogs' keys) |
| SP4b Svelte SPA | ✅ Done 2026-12-09 (design D402–D406): `--frontend=svelte` writes the Svelte SPA, SvelteKit 3 in SPA mode (`ssr = false`; adapter-static into `public/spa`, `appDir: 'app'` and base-36 hashes for `//go:embed`; set in `vite.config.ts`), its pages SvelteKit's folders (Samiul's choice), the shared modules and the svelte stack's components in `src/lib` imported as `#lib/...`, the types in `src/lib/types`; data from each page's `load` on the generated client, errors through `+error.svelte`; `make:auth`'s pages guarded by the `(user)` and `(guest)` groups' layouts (Samiul's choice); `make:crud`'s pages as folders; `spaKits`' Svelte row without a route table; checked by `svelte-check` and build (`TestNewAPIProjectSvelteSPA`, which also checks every built file is embedded) and by hand in Chrome; `view/vite` caches SvelteKit's `app/immutable/` for a year (Samiul's choice). Review96's findings fixed (Back or Forward to a redirected entry left its address in the address bar; a page's load under `(user)` ran beside the login check; the return path outlived the login pages; a failed `/me` was kept; `goto`'s deprecated `replaceState`; the agent files' types path and `#lib`; the docs' wording) |
| K5 CSS kits for the frontends | ✅ Done 2026-12-09 (design D407–D412): `--css` with the six kits for the react, vue and svelte stacks and the three SPAs (`anetos new`, `vite:install --frontend`); one component set per framework whose markup the kit chooses (a Go table of classes by role, Samiul's choice), the layouts made of shell components (`Header`, `Nav`, `HeaderLink`, `NavEnd`, `NavItem`, `Main`, `Footer`, `Languages`) with no classes of their own; the CSS from npm imported by `theme.css`, Tailwind through `@tailwindcss/vite`; Bootstrap's dark mode and Bootstrap's and Bulma's phone menu as the frameworks' own code (Samiul's choice); `frontend/css.json` and `css:use` for frontends with the web stack's rules (Samiul's choice); the agent files name the kit; a CI job per framework builds its stack and SPA with `make:auth` and `make:crud` in every kit (`make test-kits`, Samiul's choice); a generic type's name in a hyphenated module fixed (core). Review97's findings fixed (a reformatted Tailwind import kept quietly; the frontends' Tailwind Dockerfile; the Svelte SPA's title renamed by `css:use`; a layout made before K5 not named; packages taken from `dependencies`; a wrapped components import missed by `make:auth`; the agent files' reminder; the docs' paths; the kits jobs required) |
| E7 Docs and exit check | ✅ Done 2026-12-09 (design D413–D417): "Build a single-page app in React", "in Vue", "in Svelte" (Samiul's choice: a guide each), "Build a single-page app" keeping what the SPAs share, the upgrade guide `upgrade/v0.7.md`, the concept page and the guides that name the SPAs; the SPAs' catalogs (`spa.yaml`, `spa-auth.yaml`) in Bangla, Spanish and French in `anetos-dev/locales` (Samiul's choice: all of them), which `locale:add` copies with the keys of the app's English file; a React SPA's generated tests on PostgreSQL and MySQL in CI (`TestNewAPIProjectSPAServerDatabases`, Samiul's choice). Four docs-only readers (Samiul's choice: a React SPA with Bootstrap, a Vue SPA in English and Spanish with Tailwind CSS, a Svelte SPA with Pico, a v0.6.0 react-stack project upgraded and switched to Bulma), each on SQLite, PostgreSQL and MySQL with a production binary, and an audit; what they found is fixed (`make:auth` refusing a frontend made before v0.7, a table's hidden header widening the page with four CSS frameworks, the upgrade guide's steps, the agent files' database with several drivers, the ports of an SPA, `key:generate --show`'s line, a Bulma checkbox, the docs' gaps), review98's too. Left then, done in R7a: validation messages named a field by its key in every stack |
| R7a Generated labels | ✅ Done 2026-12-09 (design D418; Samiul's choice: lowercase labels): `make:crud` and `make:auth` give the form fields `label` tags that are catalog keys (`<table>.labels.<field>`, `auth.labels.<field>`) with a lowercase `labels:` block in the catalogs they write, so validation messages name a field in the page's language; none for an API project's models without an SPA (no catalog); `auth.labels` in bn, es and fr in `anetos-dev/locales`; the tutorial, bookmarks, spa and tracker examples. Review99's findings fixed: `validate` names another field in a rule's message (`after:`, `same:`, `required_with`…) as that field's own messages do, `locale:check` reports label tags that are keys no catalog has, a test that every generated label is a catalog key, the settings' `locale` and `time_zone` labeled, the docs on validating without the app's context |
| R7b Release | ✅ v0.7.0 released 2026-12-09 (Samiul: v0.7.0 without a release candidate). No Dependabot pull requests or bug reports were open; the release commit: the CHANGELOGs dated, the README's status and its v0.7 entry, `make release VERSION=v0.7.0` (locales too); the website's news post |

---

### v0.8 — Organizations: the foundations

Goal: organizations as tenants (#31), designed in O1 with Samiul
(design §15.1, D419–D439; `docs/planning/orgs-plan.md`): the org is the
tenant; resources belong to it; access through roles granted to users
and the org's teams, on the org or a resource; isolation between orgs and
within one enforced by the data layer, failing closed. v0.8 builds what
everything rests on, used from Go; v0.9 generates it.

| WP | Work package | Notes |
|---|---|---|
| O1 | Design | ✅ Done 2026-12-11 (design §15.1, D419–D439) |
| RB1 | rbac | Checks on a resource's chain (chains as scopes, `rbac.ChainOf`); generic groups and group grants; roles listing where they may be granted; grants recording their tenant; global grants stopping at an org's edge; the user's visible resources for the filters; migrations and the upgrade guide |
| DF1 | Data-layer filters | The generic, fail-closed model filter in `db` on every entry point (queries, `Find`, writes by row, inserts, `Upsert`, relations, pivots, search, vector chunks); "not found" for invisible rows; explicit escape hatches; the org and user carried into jobs; every database; allocation budgets on Go 1.26 and 1.27 |
| OR1a | Package `orgs`: the core | Orgs and slugs, members and their seats, org roles and the last-owner rule, grants only through `orgs`, the current org (path or subdomain) and its routes, `o.Own` and the filters, work outside requests (`As`, `Each`, `Unfiltered`, jobs), migration helpers (design D452–D460) |
| OR1b | Package `orgs`: the rest | Teams, personal orgs, events, audit, commands; the framework's own code with filters on (embeddings, `search:reindex`, seeders and factories, the admin showing staff every org's rows) |
| TK1 | Resource tokens | A user's API token limited to one resource, never above the user's permissions there; deleted when the user leaves the org or the resource goes (OR3's transfer and deletion call the same) |
| OR2 | Invitations | Three targets, acceptance at the org's edge, hashed tokens, queued localized mail, sign-up and social log-in, the endpoints an SPA uses, rate limits, pruning |
| OR3 | Transfer and deletion | The transfer's steps, approvals, waiting period and reset; deletion's grace period, restore and purge; the last owner's account |
| SC1 | Checks | `security:check` (raw SQL on owned tables, escape hatches), `doctor` (members against grants) |
| E8 | Docs and exit check | ✅ Done 2026-12-13 (design D489–D494): `examples/orgs` (web pages), `examples/teams` renamed `examples/rbac`, the concept page, three guides, reference, glossary, `upgrade/v0.8.md`; two docs-only readers and an audit |
| R8 | Release | ✅ v0.8.0 released 2026-12-13: Dependabot's proposals, bugs reported since v0.7, the agent files, v0.8.0 |

**Order:** O1, RB1, DF1, OR1a, OR1b, TK1, OR2, OR3, SC1, E8, R8 (RB1 before DF1:
the filter within an org reads rbac's visible resources). Sizes are
relative in `orgs-plan.md`; DF1 and RB1 are the least predictable.

**Exit criteria**

- `examples/orgs` (two orgs, teams, projects with tasks): a test per entry
  point shows no row crosses orgs or reaches a user without a grant, on
  SQLite, PostgreSQL and MySQL.
- A query on an org-owned model without a current org fails; every escape
  hatch is reported by `security:check`.
- Invitations, transfer (each step, and cancelling at each) and deletion
  (restore, purge) tested end to end.
- Apps using rbac today upgrade by the guide; `examples/rbac` behaves as
  `examples/teams` did.
- No known P0/P1 bugs; every public API documented.

**Progress**

| WP | Status |
|---|---|
| O1 Design | ✅ Done 2026-12-11 (design §15.1, D419–D439): the structure, isolation, `orgs`' rules and the two releases, decided with Samiul over 2026-12-09 and 2026-12-11 |
| RB1 rbac | ✅ Done 2026-12-11 (design D440–D445; Samiul's choices: visibility by a view permission per kind, no groups in groups): chains as scopes (`rbac.ChainOf(org, project)`, so every function taking a scope works on resources), tenant and resource kinds (`DeclareTenant`, `DeclareResource`, `DeclareOpenResource`) with global grants stopping at a tenant's edge and resources' bare scopes refused, groups (`CreateGroup`, `AddToGroup`, `AssignGroup`, `AuthorizeGroup`…), `Role.In`, `Grants.Visible`, `RemoveTenant`, `RemoveUserIn`, a second migration; the guide's steps 8 and 9, the concept page, the reference, `upgrade/v0.8.md`. Review100's findings fixed (a deleted role revived for groups, a grant in one tenant overwriting another's on the same ID, group roles changed without a check, a narrowed role that couldn't be taken away, a stale cache after `Sync` with no roles, group names' case, the docs) |
| DEP2 Dependencies | ✅ Done 2026-12-12: `golang.org/x/net` v0.64.0 in the 14 modules that had v0.63.0 (GO-2026-7051, GO-2026-7052, published after v0.7.0, failed both `vuln` jobs from O1 on); `govulncheck` clean on Go 1.27.5 and 1.26.12 |
| DF1 Data-layer filters | ✅ Done 2026-12-12 (design D446–D451; Samiul's choices: the hook internal, the escape hatch taking a logged reason): `internal/rowfilter` and its use in `db` on every entry point (reads, aggregates, pagination, search, bulk and row writes, inserts, `Upsert`, eager loads, `WhereHas`, pivots, the `unique` and `exists` rules, vector chunks), failing closed; tested with stand-in filters (a tenant column, visibility lists as values and as a subquery) on every database. OR1 plugs in the org filters and carries the org and user into jobs (`anetos.Carrier`) |
| OR1a Package `orgs`: the core | ✅ Done 2026-12-12 (design D452–D460; Samiul's choices: OR1 in two parts, owners and admins holding every permission in their org, the admin until AD2): orgs with permanent slugs, members' seats kept with their grants (grants in an org only through `orgs`: rbac refuses them otherwise), owners (`org-owner`) and admins (`org-admin`, with rbac's new `Role.Except`), the last-owner rule with locking reads, `o.Own` and the filters (owned models, resources, children), `o.Group` (path or subdomain, 404 for non-members) with `{org}` filled in URLs (`web.Router.ParamFromContext`), `orgs.As`, `Each`, `Unfiltered`, the org carried into jobs, migration helpers with composite foreign keys; tested on every database. Review102's findings fixed (an org left without an owner by two transactions at once on MySQL, a bulk update moving a child under a hidden resource, structs and table names bypassing the filter, seats outliving their grants, jobs running after the user left, and more) |
| OR1b Package `orgs`: the rest | ✅ Done 2026-12-12 (design D461–D464; Samiul's choices: personal orgs created by the app at sign-up and deleted in OR3, teams managed with `orgs.ManageTeams` only, audit entries written by `orgs`): teams (the org's rbac groups, members only, no team owners, seats following them), personal orgs (`orgs.CreatePersonal`, `orgs:personal` with `o.SetUsers`, their user always their owner), events for every change and audit entries, `orgs.In`, the `orgs:*` commands; `ai:embed` across orgs; the admin showing staff with `orgs.EnterAny` every org's records and activity, others neither. Review103's findings fixed (the admin's activity showing org data to other staff, seats drifting through unlocked reads on MySQL, a personal org taken over, a migration that couldn't roll back on SQLite, and more) |
| TK1 Resource tokens | ✅ Done 2026-12-12 (design D465–D468; Samiul's choices: a token is limited to a resource, never an org; it sees none of the org's own data; it goes when its user leaves the org): `auth.LimitTo` and `orgs.LimitTo`, `api_tokens.limited_to` (auth's second migration), the token's user refused outside its org (`auth.ErrTokenScope`), `rbac.Grants.LimitTo`, the filters limited to the resource and its children, tokens it creates limited the same (no wider abilities, no later expiry), `orgs.As` keeping the limit, its jobs and queued AI replies limited too, `auth.RevokeTokensIn` from `RemoveMember`, the seat's other ways out, `RemoveUser` and `RemoveResource`; the admin shows a token's limit |
| OR2 Invitations | ✅ Done 2026-12-12 (design D469–D474; Samiul's choices: `orgs` sends the email, replaceable; the invitee's endpoints only; an `orgs.invite` permission; a user's pending invitations listed by verified address): `orgs.Invite` (one target: roles on the org or a resource, or a team), `ResendInvitation`, `RevokeInvitation`, `Invitations`, `LookupInvitation`, `AcceptInvitation`/`AcceptInvitationByID`, `DeclineInvitation`/`DeclineInvitationByID`, `InvitationsFor`, `InvitedEmail`, `PruneInvitations` and `orgs:invitations:prune`; hashed single-use tokens, `ORGS_INVITE_TTL`, `ORGS_INVITE_URL`, `ORGS_INVITE_ANY_EMAIL`; the inviter checked at invite and again at acceptance (rbac's new `Grants.AuthorizeRole` and `AuthorizeGroup`); the users' addresses from `o.SetContacts`; `orgs.InvitationMail` (translated in bn, es, fr), replaceable with `o.SetInvitationMail`; `o.InvitationRoutes` (lookup, accept, decline, the user's list; rate-limited); events and audit entries |
| OR3 Transfer and deletion | ✅ Done 2026-12-12 (design D475–D482; Samiul's choices: every step proven in its own request, `orgs` sends the emails, an org whose only member is deleted goes with them; after the review, proof, a cooldown and emails for changes of owners): `auth.Reauthenticate` and `auth.Reauthenticated`; transfers (`StartTransfer`, `ApproveChange`, `AcceptTransfer`, `ConfirmTransfer`, `CancelChange`, `PendingChange`, `TransfersFor`, `BeforeTransfer`; `ORGS_CHANGE_APPROVAL`, `ORGS_CHANGE_TTL`, `ORGS_TRANSFER_WAIT`), carried out after the wait by resetting the org's access to the recipient alone; deletion (`StartDeletion`, `DeletedOrgs`, `Restore`, `ORGS_DELETE_GRACE`) and the purge of every org-owned table (`BeforePurge`); `RunDue` and `orgs:run-due` (hourly in the schedule), `orgs:restore`; `orgs.Notice` emails for every step (translated); `RemoveUser` deleting the user's personal org and their sole orgs; changing another user's owner role proven and emailed, new owners unable to approve and transfers and deletions unable to start for `ORGS_CHANGE_TTL` after an owner's removal (`ErrOwnersChanged`) |
| SC1 Checks | ✅ Done 2026-12-12 (design D483–D488; Samiul's choices: SQL on owned tables refused at run time too, doctor checking seats, grants and schema, escape hatches as notes): SQL written by hand (`db.Raw`, `db.Exec`, `Join`, `WhereRaw`, `db.SQL`, `OrderRaw`, `db.Select`'s terms, `SetRaw`) naming an org-owned table refused outside `orgs.Unfiltered` (`orgs.ErrRawSQL`; `internal/sqlscan` finds the tables; migrations run unfiltered); `security:check`'s `orgs.raw-sql` (the tool passes the app the constant SQL it found, with its tables, `//anetos:unfiltered` marks and `orgs.Unfiltered` contexts) and `orgs.unfiltered` (every escape hatch with its reason, as notes); doctor's `orgs` check (seats against grants, owners, `org_id` and unique keys); `source.owner` skipping models embedding `orgs.Owned` |
| E8 Docs and exit check | ✅ Done 2026-12-13 (design D489–D494; Samiul's choices: a web example, three guides, two readers and an audit): `examples/teams` renamed `examples/rbac`; `examples/orgs`, a web app (`anetos new`, `make:auth`, orgs by hand) with personal orgs, members, teams, projects and tasks, invitations, transfer and deletion, a limited token, a test calling every route of `routes/orgs.go` as another org's owner and as members with and without the grant, and the flows end to end, on SQLite, PostgreSQL and MySQL (in CI too); the concept page, three guides, the reference, the glossary, `upgrade/v0.8.md`. Reader 1 (an org API from the guides, three databases) found `orgs.CreatePersonal` refused in another user's request (fixed, D493) and the API project's gaps (documented); reader 2 upgraded a v0.7 rbac app on SQLite and PostgreSQL, its access unchanged, and found the gaps in adding orgs to an existing app (documented: the three migrations, global roles at an org's edge, existing routes; doctor now reports a half-done `org_id`, D494); review110's findings fixed (a team invitation that always failed, the members page's owner forms, account deletion through `orgs.RemoveUser`, the tests' weak assertions and missing cases, the docs' claims) |
| R8 Release | ✅ v0.8.0 released 2026-12-13 (Samiul's choices: the agent files updated, v0.8.0 without a release candidate, Dependabot's bump in both modules). First (`943d8d9`): `AGENTS.md`'s conventions and the `anetos-auth` skill point to the org guides and their rules, the `anetos-security` skill explains `orgs.raw-sql`, `orgs.unfiltered` and `check.orgs` (SC1's gap), the `anetos-upgrade` skill migrates before the new binary serves; `klauspost/compress` v1.20.2 in `drivers/s3` and `examples/files` (#33). No bugs reported since v0.7. Then the release commit: the CHANGELOGs dated, the README's status and its v0.8 entry, `make release VERSION=v0.8.0` (locales too); the website's news post |

All v0.8 work packages are done, and the exit criteria were checked on
2026-12-13 (E8). **v0.8.0 was released on 2026-12-13.** #31 stays open
until v0.9. Next: v0.9.

**Exit criteria check (2026-12-13)**

| Criterion | Result |
|---|---|
| `examples/orgs`: a test per entry point, no row across orgs or to a user without a grant, on SQLite, PostgreSQL and MySQL | ✅ `isolation_test.go` calls every route of `routes/orgs.go` (failing for one it doesn't test) as another org's owner (404, at the org's URL and with its IDs at their own), a member without the grant (403, or 404 for a project they can't see) and one with it, IDs in forms included; on SQLite, PostgreSQL 16 and 17, MySQL 8.0, MariaDB 10.11 and 11.8, and in CI on PostgreSQL and MySQL |
| A query with no current org fails; every escape hatch reported by `security:check` | ✅ `orgs.ErrNoOrg` (tested in the example and the conformance tests); `orgs.unfiltered` lists every `orgs.Unfiltered` and marked line, `orgs.raw-sql` SQL on owned tables (SC1) |
| Invitations, transfer (each step, cancel at each) and deletion (restore, purge) end to end | ✅ `flows_test.go`: invitations into the org, a team and a project (link, list, decline, wrong address, resend, revoke, expiry), the transfer's four steps with a cancel at each and each step refused without the password, lapses, deletion approved, canceled, restored and purged |
| rbac apps upgrade by the guide; `examples/rbac` as `examples/teams` | ✅ reader 2 upgraded a v0.7 rbac app on SQLite and PostgreSQL by `upgrade/v0.8.md`, its access unchanged; `examples/rbac`'s code and tests unchanged |
| No known P0/P1 bugs; every public API documented | ✅ none known after two readers and review110; `make api-docs`, the orgs reference |

### v0.9 — Organizations: the generators

Goal: v0.8's organizations generated in every stack, as `make:auth` is.

| WP | Work package | Notes |
|---|---|---|
| GEN1a | `make:orgs`: web and api | `make:orgs` (pages or endpoints, OpenAPI, `orgs.yaml`, tests), `make:auth`'s hooks creating the personal org and removing a deleted user from their orgs (design D495–D500, D502, D503) |
| GEN1b | Org-owned `make:crud`: web and api | `make:crud … --org` (resources with three roles each, people, invitations, limited tokens), `--parent` (children at any depth, `--nesting=shallow\|full\|inline`), `--org=open`, `--org=shared` (D501, D504–D513) |
| CT1 | Conformance windows | The queue and cache suites' delay, lease and ttl checks tolerate a stalled machine (D514) |
| GEN2a | Inertia stacks: React | `make:orgs` and org-owned `make:crud` in the react stack, with the Go they share (D515–D522) |
| GEN2b | Inertia stacks: Vue | The same pages for Vue |
| GEN2c | Inertia stacks: Svelte | The same pages for Svelte |
| GEN3a | SPAs: React | The org pages in the React SPA, with the org API's `can` fields and what the SPAs share (D530–D537) |
| GEN3b | SPAs: Vue | The same for the Vue SPA |
| GEN3c | SPAs: Svelte | The same for the Svelte SPA |
| AD3a | Admin: the orgs pages | Orgs, members, teams, invitations and pending changes in the admin, with support's actions; the user's orgs on their page (D547–D551) |
| AD3b | Admin: org-owned records | An Org filter on org-owned records' lists, the org picked on their create form; `make:admin` and `make:orgs` wiring |
| E9a | Docs | The two org guides with a section per stack, an Organizations section in each stack's guide, the concept page, `upgrade/v0.9.md`, the `anetos-orgs` skill and `AGENTS.md`, `orgs.yaml` and `org_resources.yaml` in bn, es, fr (D560–D562, D564) |
| E9b | Exit check | Eight docs-only readers (one per stack and SPA, three databases, a production binary) and an audit; their fixes to the generated code (D563, D565–D569) |
| E9c | Docs | The docs the readers and the audit found wrong or missing (D570) |
| R9 | Release | ✅ v0.9.0 released 2026-12-16: Dependabot's proposals, two flaky tests, v0.9.0 |

The plan's G1–G3 and AD2 were renamed GEN1–GEN3 and AD3 (D495): G1
was the GCS driver and AD2 the admin dashboard.

**Exit criteria**

- `anetos new` in each stack and SPA, `make:auth`, `make:orgs`,
  `make:crud Project … --org` and a child resource give a tested app with
  orgs, teams, invitations, transfer and deletion, on the three databases.
- A docs-only reader per stack builds it from the guides.

**Progress**

| WP | Status |
|---|---|
| GEN1 Design | ✅ Designed 2026-12-13 (design §15.1's generators, D495–D502; Samiul's choices: hooks in `make:auth`, three roles per resource kind, people, invitations and tokens on a resource's pages, `orgs`' own emails, children at any depth, open and shared kinds, two parts, the IDs) |
| GEN1a `make:orgs` | ✅ Done 2026-12-13 (design D495–D503): `make:orgs [--no-personal]` after `make:auth` in the web stack (templ pages: the user's orgs, an org's overview, members, teams, invitations, settings, transfer and deletion with the password in each step's request, the invitation link's page, `@mainNav`) and the api stack (JSON under `/api/v1` with `o.InvitationRoutes` and `openapi.json`, for full tokens only); `setupOrgs`, `app/access`, the English text, tests calling every route of `routes/orgs.go` and the flows; `make:auth`'s `app/handlers/accounts.go` hooks (personal orgs, `orgs.RemoveUser`, `/orgs/enter`), written where missing in older projects; `make:admin` in either order; guide "Generate organizations". Review111's 9 findings and most nits fixed (a broken `FRONTEND_TESTS` check, projects from before v0.9, narrow tokens joining orgs through invitations, the Inertia auth test, untested controls, two existence leaks) |
| GEN1b Org-owned `make:crud` | ✅ Done 2026-12-13 (design D501, D504–D513): `make:crud … --org[=open\|shared]` and `--parent=<Model> [--nesting=shallow\|full\|inline]` in the web and api stacks: the model, migration, `app/access/<table>.go` (permissions; a resource's three roles, its children's permissions added to them), handlers, views (a resource's people, invitation and token cards; a parent's page linking to or listing its children), routes in the org's group (in the api, the `res` group taking limited tokens), text and tests calling every route across orgs and permissions; `ownedModels`, `routes/orgs.go` and the org's nav edited; children tested to five deep; guide "Generate an org's data". The web stack keeps the token card (D509, Samiul's choice). Review112's 10 findings fixed (a guessed parent column, empty flags making plain CRUD, open and shared reads by narrow tokens, the `roles` key, reserved field names, a helper's name clash, unique fields in a child's test, view checks the tests didn't cover, parents' view, a guide's name) and most nits |
| CT1 Conformance windows | ✅ Done 2026-12-14 (design D514): MySQL's queue Lease test failed in CI's coverage job on GEN1b's push, a stall of more than its 300 ms lease. `internal/windowtest` runs each window check of `queue/queuetest` (Delay, Lease, Release) and `cache/cachetest` (Expiry, Replace, Increment, Locks) again on fresh state with a window twice as long when the check ran after the window could have ended, four tries in all, and checks each window halfway through, so a store that ends one early fails (Samiul's choices: elapsed time, both suites). Review113's findings fixed: a lock test's release goroutine that could free a later hold, the stores' millisecond clocks (5 ms slack), testFail's `FailedAt` check after a stall, a store cutting windows to a quarter that passed the queue suite |
| GEN2 Design | ✅ Designed 2026-12-14 (design D515–D522; Samiul's choices: three parts by framework, an `orgs` CI job per framework): the Go stays GEN1's with Inertia renders, an Inertia page per templ page, the org in the shared props and the Layout's nav, children through the parent's props, the existing components |
| GEN2a | ✅ Built 2026-12-14 (design D523–D527, review114): `make:orgs` and `make:crud --org`/`--parent` in the react stack (org, member, team, settings and invitation pages; a kind's Index/Show/Form, a child's section, the people cards); `routes.ts` fills `{org}` (`RouteInfo.Filled`, `setRouteParams`); the generated tests read the props; `make test-orgs` and CI's `orgs` job build the pages; checked in a browser (found the invitation page's CSRF cookie and the slug pattern, fixed) |
| GEN2b | ✅ Built 2026-12-14 (design D528): `make:orgs` and `make:crud --org`/`--parent` in the vue stack, the react stack's pages as Vue components (`InlineProof` a component of its own); the layout's unused `NavLink` import taken out; CI's `orgs` job for vue; checked in a browser, switching orgs included |
| GEN2c | ✅ Built 2026-12-14 (design D529): `make:orgs` and `make:crud --org`/`--parent` in the svelte stack, the same pages as Svelte 5 components; `routes.ts`'s `route()` gets the org's slug; no stack refused; CI's `orgs` job for svelte; checked in a browser, switching orgs included |
| GEN3 Design | ✅ Designed 2026-12-14 (design D530–D537; Samiul's choices: three parts by framework, the API saying what the user may do (`can`), `ORGS_STRATEGY=path` only for the SPAs, the limited-token card kept): the Inertia stacks' pages on the generated client, the org from the URL, keys and times shown from the catalogs, children's sections loaded by the parent's page |
| GEN3a | ✅ Built 2026-12-14 (design D538–D541, review117): `make:orgs` and `make:crud --org`/`--parent` in an API project's React SPA (the user's orgs, the invitation link's page, an org's overview, members, teams, a team and settings; a kind's Index/Show/Form, a child's link on its parent's page, the people cards), `orgs.tsx` shared by them; the org API's `can` and names; `make test-orgs ORGS_FRAMEWORK=react` and CI's react `orgs` job build the SPA too; checked in a browser (found an empty lookup on `/invitations`, fixed) |
| GEN3b | ✅ Built 2026-12-15 (design D542, review118): `make:orgs` and `make:crud --org`/`--parent` in an API project's Vue SPA, GEN3a's pages as Vue components (`orgs.ts`, `OrgLayout.vue`); CI's vue `orgs` job builds the SPA too; checked in a browser (found removing oneself reading the dropped org, fixed) |
| GEN3c | ✅ Built 2026-12-15 (design D543–D546, review119): `make:orgs` and `make:crud --org`/`--parent` in an API project's Svelte SPA, as SvelteKit folders under `routes/(user)/orgs/` (the org loaded by the `[org]` folder's layout, each page's data by its `+page.ts`); `auth.svelte.ts` gains `returnAfterLogin` for the invitation's page; CI's svelte `orgs` job builds the SPA too; checked in a browser |
| AD3 Design | ✅ Designed 2026-12-15 (design D547–D551; Samiul's choices: support actions without starting a transfer or deletion, `admin.orgs.*` with `orgs.EnterAny`, an Org filter and the org picked on create for org-owned records, the user's orgs on their page, owner changes behind the staff member's password, two parts) |
| AD3a | ✅ Built 2026-12-15 (design D552, D553, review120): `admin.Orgs(p)`, the orgs pages for staff holding `admin.orgs.view`/`.update` and `orgs.EnterAny` (every org, searched and filtered by kind and status; an org's members and roles, teams, invitations, pending change, a deleted org's grace), with support's actions (rename, a member's role or removal, team membership, resend and revoke, cancel the change, restore; owner changes behind the staff member's password); the user page's Organizations section; `orgs.Enter`, `orgs.ErrNoOwner`, `orgs.JoinedAt`, and `Restore`/`CancelChange` for staff holding `orgs.Delete`/`orgs.Transfer` too; staff entries once per session, org and user; admin guide step "Manage organizations"; checked in a browser |
| AD3b Design | ✅ Designed 2026-12-15 (design D554–D558; Samiul's choices: the org picked in two steps, an edit run in its record's org, a Records section on the org's page, the org's name in the list) |
| AD3b | ✅ Built 2026-12-15 (design D559, review121): org-owned records in the admin (the Org column as the org's name, linked; an Org filter; creating in the org picked first; editing in the record's org, so selects list its records; an org's Records section); `make:admin` and `make:orgs` add `admin.Orgs(p)` in either order, and `make:orgs` after `make:admin` sets up the roles in `setupOrgs`, called first (org-owned admin resources failed in that order); checked in a browser. AD3 done |
| E9 Design | ✅ Designed 2026-12-15 (design D560–D564; Samiul's choices: shared guides with a section per stack, an `anetos-orgs` skill, eight readers) |
| E9a | ✅ Built 2026-12-15 (design D560–D562, review122): the two org guides with a section per stack and SPA; a last step "Add organizations" in each stack's guide; `upgrade/v0.9.md`; the `anetos-orgs` skill and `AGENTS.md`'s rows; `orgs.yaml` and `org_resources.yaml` in bn, es and fr (`anetos-dev/locales`), copied by `locale:add` |
| E9b | ✅ Built 2026-12-15 (design D565–D569, review123): eight readers and the audit, every reader done on three databases and a production binary, isolation held; guests see only what they're given (open kinds and shared data take a view permission the `member` role holds, `access.ViewMembers`), deletes ask first, the token card takes the password, and the bugs they found (the SPAs' form errors, the steps' hidden errors, the guest's role select, an inline child's text, the SPAs' child lists, durations in texts, the verification link, `make:admin` after `make:orgs`) |
| E9c | ✅ Built 2026-12-15 (design D570, review124): the docs the readers and the audit found wrong or missing: the CHANGELOG and the upgrade guide, "Since v0.9" in the references and guides, `admin.Orgs`'s and `orgs.Enter`'s errors in godoc, `help make:admin`, four glossary rows, the API's org endpoints and bodies, each stack's test files and landing, `anetos new`'s flags and port, the editor's templ command, the home URL with orgs, the handlers' form errors for the 409s, a limited token's 403s, an API project's database sessions, and more |
| R9 Release | ✅ v0.9.0 released 2026-12-16 (Samiul's choices: Dependabot's bump first, v0.9.0 without a release candidate, the flaky tamper test fixed, a news post). First, R9a (`66e345d`, review125): Dependabot's go-modules group (#34) on main; auth's and session's tamper tests change each of a token's last two characters to one it isn't (a fixed `"xx"` or `"AA"` left it unchanged at least once in 4,096 runs). Then the release commit: the CHANGELOGs dated, the README's status, its v0.9 entry and `make:orgs` in its commands, `make release VERSION=v0.9.0` (locales too); the website's news post and home page |

All v0.9 work packages are done. **v0.9.0 was released on 2026-12-16**,
which closes #31.

**Exit criteria check (2026-12-16)**

| Criterion | Result |
|---|---|
| `anetos new` in each stack and SPA, `make:auth`, `make:orgs`, `make:crud Project … --org` and a child resource give a tested app with orgs, teams, invitations, transfer and deletion, on the three databases | ✅ CI's `orgs` jobs build and test the react, vue and svelte stacks and SPAs with the org kinds; the cli's tests the web stack and the API project (`TestMakeCrudOrg`; `TestMakeOrgsServerDatabases` and `TestMakeCrudOrgServerDatabases` on PostgreSQL and MySQL); E9b's readers built each on SQLite, PostgreSQL, MySQL and a production binary |
| A docs-only reader per stack builds it from the guides | ✅ E9b's eight readers, one per stack and SPA, finished every step; their findings fixed in E9b and E9c |

### v1.0 — Stable

Goal: the API stability promise (`docs/planning/v1-plan.md`, agreed with
Samiul 2026-12-16; design D571–D575). Within v1.x no exported identifier
of a published module breaks, and the contract beyond Go holds. The
releases on the way are v0.9.x patches that only add and deprecate, one
after each work package; v1.0.0 removes every deprecated name.

| WP | Work package | Notes |
|---|---|---|
| R9c | After the release | `develVersion` `v0.9.1-dev`, the CHANGELOGs' `Unreleased` sections, this section, design D571–D575 |
| TR1 | Triage | Every "left for later" item decided: in v1.0, in v1.x, or dropped |
| QA1 | Platforms in CI | macOS and Windows jobs, the Docker image built and started |
| CP1 | Compatibility | S3-compatible storage (MinIO in CI; R2, B2, Spaces documented), Valkey, the OpenAI-compatible providers (Ollama in a test) |
| ML1 | Mail: SES and Resend | Two mail transports, with bounces and webhooks as postmark's |
| QU1 | Queue: SQS | The queue store on SQS, against an emulator |
| QU2 | Queue: Cloud Tasks | Push delivery, fitted to the queue's lease model in its design |
| PS1 | Pub/sub: NATS | A NATS JetStream broker |
| EN1 | Social login: Microsoft | `social.Microsoft(tenant)`, `make:auth`'s button |
| SE1 | Search engine | An engine interface behind `q.Search` and one engine module |
| OT1 | OpenTelemetry | Designed (OT1a), then built (OT1b): requests, queries, jobs, listeners, tasks, mail, storage, AI |
| ST1 | Stability pass | M8b again over everything since v0.5, in parts by area; renames deprecated in v0.9.x |
| CN1 | The contract beyond Go | Settings, commands and flags, the generated layout, the framework's tables, the client's and document's shapes |
| SR1 | Security review | Everything since M7, with proofs of concept |
| PL1 | Policies and docs | A stability page, security support, the Go version policy, deprecation within v1, the non-goals |
| DG1 | A real app | Samiul's dashboard (orgs, projects, teams) on v0.9.x, from v0.9.1; the gate for RC1 |
| RC1 | Release candidates | `v1.0.0-rc.N`, a few weeks of feedback |
| R10 | Release | v1.0.0 |

**Order** (agreed 2026-12-16): R9c, TR1, QA1, CP1, ML1, QU1, QU2, PS1,
EN1, SE1, OT1a, OT1b, ST1 (in parts), CN1, SR1, PL1, RC1, R10; DG1 from
v0.9.1.

**Exit criteria**

- Every published module's API reviewed (ST1), its `api/` file current;
  the contract beyond Go written and checked (CN1).
- CI green on Linux, macOS and Windows; the Docker image built and
  started.
- SR1's findings fixed or accepted with reasons; no known P0/P1 bugs.
- DG1's app runs on the release candidate; the candidates' feedback
  handled.
- Every deprecated name removed, with the v1.0 upgrade guide; every
  public API documented.

**Progress**

| WP | Status |
|---|---|
| R9c After the release | ✅ Done 2026-12-16 (design D571–D575): `develVersion` `v0.9.1-dev`, the CHANGELOGs' `Unreleased` sections, this section, `releasing.md`'s step 8 for patches |
| DEP3 Dependencies and Vite | ✅ Done 2026-12-22 (review127), before TR1, released as v0.9.1: Dependabot's #37 (the Google drivers, the cli, s3) with `examples/files` tidied (Dependabot skipped it, which failed CI); Vite 8.4.4 in `examples/inertia` (#36) and `examples/spa`, new frontends asking for `^8.4.4`, for GHSA-p4f5-76q4-ffq7 (Vite before 8.3.7: a network-exposed dev server runs an attacker's code; `anetos dev` keeps Vite on 127.0.0.1, so a project is exposed only when `anetos dev` listens on another address); the CLI reference's `--addr` row corrected (a host-less `--addr` you give listens on every interface) |
| DEP4 Dependencies | ✅ Done 2026-12-25, before TR1, to go out in v0.9.2: Dependabot's #38 (`cloud.google.com/go/auth` v0.24.8, the Gemini SDK v1.85.0) and #39 (`es-toolkit` 1.54.0 in `examples/inertia`, for GHSA-mc5p-3gj7-h877; nothing Anetos writes calls the affected `template`) |

---

### Backlog (after v0.9, unordered)

a Content-Security-Policy helper (`web.CSP`, with nonces for inline scripts; `anetos new` setting a policy per stack; SD1 documents one by hand) · OpenAPI client code generation for languages other than TypeScript · WebSockets/broadcasting · debug dashboard (requests, queries, jobs and mail of a running app) · notifications (mail, SMS, Slack channels) · multi-tenancy · feature
flags · search engine drivers behind `Search` (Meilisearch, Typesense, OpenSearch) · Inertia SSR, infinite scroll and Precognition · read/write DB splitting ·
roles and permissions: roles an org defines for itself, `make:auth` with roles · organizations: tokens owned by a resource (service accounts), joining by email domain, SSO and SCIM, the SPAs' org pages with `ORGS_STRATEGY=subdomain` (D532) · content review workflow (drafts, reviewers, a review queue in the admin) · soft deletes that cascade to related rows · audit log: tamper evidence (hash chain), database triggers for raw SQL on PostgreSQL, pivot writes ·
AI: MCP server (the app's tools to MCP clients) and client (remote tools for agents), provider failover, images and files as model inputs, speech and transcription, providers' own tools (web search, code execution), more providers (as plugins), Vertex AI, Bedrock and Azure OpenAI authentication for the drivers ·
pub/sub ordering keys (Google) · more drivers (NATS, Kafka, SQS, RabbitMQ, GCS, Azure Blob), mostly as plugins ·
`make:crud`: money (decimal) fields, a confirmation before deleting · binding errors as sentences with the field's name, shown with the form's other errors.

---

## 6. First-party packages

The plugin system has to be good enough for our own use, so any first-party
feature that isn't core ships as a plugin built through the **public** API.
Candidates:

- Mail API drivers (Resend, SES, Mailgun; Postmark is done, in `plugins/postmark`)
- Queue and pub/sub drivers beyond the core pair (SQS, NATS, Kafka)
- Storage drivers (GCS, Azure)
- AI providers beyond the first three (Mistral, Bedrock, Azure OpenAI…),
  as plugins or driver modules
- Later: debug dashboard, admin panel, notifications

If a first-party package needs a private hook, the plugin API is missing
something, and we fix the API rather than add the hook.

## 7. How we work

- **One WP → one issue** (or a small set). PRs reference the WP ID.
- **Definition of Done** for every PR (enforced by the PR template):
  code + tests + docs + CHANGELOG entry, all passing CI. See the
  [documentation guide](../contributing/documentation-guide.md#2-definition-of-done).
- **Write the docs first for public APIs.** Draft the guide page or example
  before implementing a new API. If it's awkward to explain, it's awkward to
  use.
- **Decisions** that change the design get an ADR (`docs/design/adr/`) and are
  reflected in the design doc's decision log.
- **Milestone review** at the end of each version: update this roadmap,
  re-estimate, and move items between versions if needed (bumping versions
  as described in the versioning rules).
- **Dependencies:** adding a third-party dependency to the *core* module needs
  a short justification in the PR. Heavy dependencies go in driver or plugin
  modules.

## 8. Risks & mitigations

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Data layer takes far longer than planned | High | High | Narrow v0.1 scope (relations in v0.1.x); keep the query API behind a small interface; fallback plan: adapter over Bun if we stall badly |
| Scope creep | High | High | Non-goals list; backlog instead of "quick additions"; milestone reviews |
| Single maintainer (bus factor, part-time) | High | High | Docs-first culture, ADRs, clean contribution path from the public release (v0.5) so others can join |
| Go community wariness of frameworks | Medium | High | `net/http` compatibility everywhere, a way out of the framework at any point, honest benchmarks, no magic |
| API churn upsets early users | Medium | Medium | Public release only at v0.5; API stability pass (M8); upgrade guides |
| Third-party dependency risk (templ, drivers) | Medium | Medium | Views behind a renderer interface; heavy dependencies isolated in modules |
| Naming/trademark conflict found late | Low | Medium | Name settled at M1 (D185): no ANETOS mark found in the US or Australia, nothing in software by that name; a professional search (EUIPO, WIPO, national offices) before any trademark filing, where the Greek meaning ("comfortable") may count as descriptive |
| A crowded field of Go frameworks (Gin, Echo, Fiber, Buffalo, Goravel) | Medium | Medium | Different positioning: batteries included, typed, concurrency-first, stdlib-compatible |
| Being seen as a copy of another framework | Medium | Medium | Anetos on its own terms in every text: Go-native, typed, concurrency-first, stdlib-compatible; other frameworks named only in neutral comparisons (documentation guide §8) |
| AI provider APIs change fast; three provider drivers to maintain | High | Medium | A thin common contract with an escape hatch to each provider's own client; official SDKs in driver modules; recorded-response conformance tests; more providers as plugins |
| Search and AI work delays the public release | Medium | High | Fixed MVP scope (S1, A1–A3, R1, S2, I1), everything else in the backlog; re-estimate after A1 |
| Search behaves differently per database (stemming, stop words, scores) | High | Low | One API, documented differences, capability checks at boot, tests on the deployed database |

## 9. Open questions

| # | Question | Decide by |
|---|---|---|
| Q1 | ~~Final name, org, domain~~ **Decided 2026-10-03: Anetos** (Greek άνετος, "at ease, comfortable"), GitHub org `anetos-dev`, domain anetos.dev, module `anetos.dev/anetos` (design D185) | Decided |
| Q2 | ~~License: MIT vs Apache-2.0~~ **Decided 2026-09-30: Apache-2.0**, for its explicit patent grant, patent retaliation clause, trademark clarification and contribution terms (design D16) | Decided |
| Q3 | ~~Minimum Go version~~ **Decided 2026-09-30:** the older of the two Go-supported releases, currently **Go 1.26**; CI tests minimum + latest (design D18) | Decided |
| Q4 | ~~Docs site generator (VitePress, Hugo, Starlight…)~~ **Decided: Hugo with the Hextra theme**, hosted on Cloudflare Pages; the pages stay in `docs/site` (design D200) | Decided |
| Q5 | ~~Which mail API driver is first-party first (Resend vs Postmark)~~ **Decided 2026-10-01: Postmark**, for its transactional focus, a stable documented API with error codes that tell permanent from temporary failures, and a test token (`POSTMARK_API_TEST`) that checks requests without sending; Resend can follow as a plugin | Decided |
| Q6 | ~~Public repo from day one, or private until v0.3?~~ **Decided 2026-09-30:** private until ready for public release (v0.3; v0.5 since 2026-10-07, D243). A private repo can use the working codename; GitHub redirects renamed repos, and the module path is a find-and-replace while nobody depends on it | Decided |
| Q7 | ~~Search: the default `SEARCH_LANGUAGE`~~ **Decided 2026-10-02: `simple`**, with every word matched as a prefix; languages are opt-in, and an index built for another language stops the app until `search:reindex` (design D160) | Decided |
| Q8 | ~~Embeddings: a column on the model's table, or a table per model~~ **Decided 2026-10-02: a table per model**, one row per chunk, filled by queue jobs (design D161) | Decided |

## 10. Change log for this document

| Date | Change |
|---|---|
| 2026-09-29 | Initial plan: v0.1–v0.4, Vite/Inertia moved to v0.4, v0.3 is the public MVP |
| 2026-09-30 | Q6 decided: private repo until public release |
| 2026-09-30 | Q2 decided: Apache-2.0 license |
| 2026-09-30 | F1–F4 done; Q3 proposal recorded |
| 2026-09-30 | Q3 decided: minimum Go 1.26 |
| 2026-09-30 | F5 done |
| 2026-09-30 | F6 done; HTML error bags and old input moved to F10, `unique`/`exists` rules to F7 |
| 2026-09-30 | F7 done |
| 2026-09-30 | F8 done; factories moved to F12 |
| 2026-09-30 | F9 done; relation handles moved to v0.1.x |
| 2026-09-30 | F10 done |
| 2026-09-30 | F11 done |
| 2026-09-30 | F12 done; all v0.1 work packages complete; fakes moved to the v0.2 features they fake |
| 2026-09-30 | v0.1 exit criteria checked; pagination links, `migrate --seed --force`, concept pages, benchmarks and doc-comment check added |
| 2026-09-30 | v0.1.0 tagged |
| 2026-09-30 | v0.1.1 (relations) done; N+1 detection moved to v0.2 |
| 2026-09-30 | B1 (cache) done; database store added to its scope |
| 2026-09-30 | B2 (sessions and rate limiting) done |
| 2026-09-30 | B3 (authentication library) done; `make:auth` and emailed links split into B14, after mail (B9) |
| 2026-10-01 | B4 (social login) done |
| 2026-10-01 | B5 (queue) done; memory driver added to its scope |
| 2026-10-01 | B6 (events) done; function jobs added to the queue |
| 2026-10-01 | B7 (pub/sub listeners) done; ordering keys deferred to the backlog |
| 2026-10-01 | B8 (scheduler) done |
| 2026-10-01 | B9 (mail) done; Q5 decided (Postmark); the Postmark driver ships as a driver module until the plugin system (B11) |
| 2026-10-01 | B10 (storage) done |
| 2026-10-01 | B11 (plugin system) done; Postmark moved from `drivers/postmark` to `plugins/postmark`, the first first-party plugin |
| 2026-10-01 | B12 (test fakes) done; pub/sub recording and a fake added to its scope; the app clock (`anetos.Now`) |
| 2026-10-02 | B13 (N+1 detection) done; jobs, listeners, messages and tasks tracked too, through units of work |
| 2026-10-02 | B14 (auth scaffolding) done; social login and policies left out of the scaffolding (library and examples cover them) |
| 2026-10-02 | v0.2 exit criteria checked; social login added to `make:auth`, `anetostest.FakeSocial`, `anetos.Logger`, `examples/saas` with a role-splitting test; v0.2.0 tagged; basic i18n (stretch) to the backlog |
| 2026-10-02 | Search and AI added to v0.3, before the public release: S1 (database capabilities, full-text search), A1–A3 (AI core, Anthropic/OpenAI/Gemini providers, app integration), S2 (vectors, hybrid search); exit criterion and risks added; AI extras and search engines in the backlog |
| 2026-10-02 | S1 (database capabilities, full-text search) done; Q7 and Q8 decided |
| 2026-10-02 | A1 (AI core) done; `ai.ForApp` and the `AI_*` settings moved into A1 from A2, and a unit of work per tool call and a log line per request done in A1 (removed from A3); scope of A2, A3 and S2 unchanged |
| 2026-10-02 | A2 (AI providers) done; `ai.Reasoning` and `Schema.Map` added to the core for it; the conformance cassettes are hand-written from the APIs' formats until they're recorded with keys; Vertex AI, Bedrock and Azure OpenAI authentication to the backlog |
| 2026-10-02 | R1 (roles and permissions) added to v0.3 after A2 and before A3, at the user's request: multi-user apps need it from the first public release |
| 2026-10-02 | R1 (roles and permissions) done; scope hierarchies, team-defined roles and `make:auth` with roles to the backlog |
| 2026-10-02 | A3 (AI in the app) done; `ai.Queue` became queued replies on stored conversations (`QueueReply`); files as model inputs to the backlog |
| 2026-10-03 | I1 (internationalization) added to v0.3, before the public release, from the backlog |
| 2026-10-03 | I1 designed and split into I1a (times and dates), I1b (translations), I1c (formatting and languages); I1a done |
| 2026-10-03 | I1b (translations) done; the order of the request's locale per `LOCALE_URL` strategy (a choice made on the device before the user's preference), `?locale=` switches on pages |
| 2026-10-03 | I1c (formatting and languages) done, so I1 is done; `anetos add lang` became `anetos lang:add` (`add lang` kept as an alias); translations for bn, es and fr in a new module `anetos.dev/locales`, its repository to be created under `anetos-dev` |
| 2026-10-03 | G1 (Google Cloud Storage driver) added to v0.3 and done, at the user's request |
| 2026-10-03 | Q1 decided: Anetos (`anetos-dev`, anetos.dev); M1 rename done, the logo/mascot still open; the `go-import` meta tag on anetos.dev added to M1b |
| 2026-10-02 | S2 (vectors, hybrid search) done; `q.SearchSimilar` and `Search(…).Hybrid(…)` became `q.Similar` and `q.Hybrid` (a hybrid search needs the vector and its model); switching embedding models re-embeds in place (D161) |
| 2026-10-06 | M1 logo done; M2 docs site and anetos.dev built and live; Q4 decided (Hugo, Hextra) |
| 2026-10-06 | AU1 (audit log, soft deletes), AD1 and AD2 (admin interface) added to v0.3 before M4, at the user's request; teams, content review and soft-delete cascades to the backlog |
| 2026-10-06 | AD1a (admin engine and resources) done; the form struct's function is `Apply` (D213 said `Save`); `make:admin` sets up roles when the app doesn't |
| 2026-10-06 | AD1b (users and roles) done, so AD1 is done |
| 2026-10-06 | AD2a (dashboard, activity, jobs and scheduled tasks) done |
| 2026-10-06 | AD2b (two-factor sign-in, password confirmation, the admin's protections) done, so AD2 is done |
| 2026-10-06 | AC1 (account settings) added and done, at the user's request |
| 2026-10-06 | M5 (build and deploy) done; M4 (OpenAPI) moved to the backlog, after the public release; the order of the rest: M2 tutorial with M3, M7, M6, M8, M1b, M9 |
| 2026-10-06 | M2's tutorial and M3 (reference app, an issue tracker chosen by the user) done |
| 2026-10-06 | M10 (starter experience: theme, `make:crud`, account links, configurable home page) added and done; V3 gains the CSS frameworks; M2's docs navigation grouped |
| 2026-10-07 | Release plan changed with the user (design D243): v0.4 the API stack (OpenAPI back from the backlog as AP4), v0.5 design kits and the public release (M1b, M8, M9, versioned docs and the volunteer test moved there), v0.6 the front-end stacks |
| 2026-10-07 | M7 (security) done: review, fixes, `SECURITY.md`, `doctor`; next M6 |
| 2026-10-07 | M6 (performance) done: benchmarks, optimizations, budgets and the pull-request gate |
| 2026-10-07 | v0.3 exit criteria checked (a docs-only walkthrough and an audit; gaps fixed, D254–D258); v0.3.0 tagged; next v0.4 |
| 2026-10-08 | v0.4 started: AP1 (API project) done (design D259–D262) |
| 2026-10-08 | AP2 (API accounts) done (design D263–D268) |
| 2026-10-08 | AP3 (JSON CRUD) done, with typed results' status (design D269–D274) |
| 2026-10-08 | AP4 (OpenAPI) done (design D275–D280) |
| 2026-10-08 | AP5 (API docs and example) done (design D281–D284) |
| 2026-10-08 | v0.4 exit criteria checked (a docs-only walkthrough and an audit; gaps fixed, D285–D290); v0.4.0 tagged; next v0.5 |
| 2026-10-09 | v0.5 started: the order agreed; CI1 (CI in parts, D291) done |
| 2026-10-09 | K1 (UI components) done (design D292–D297) |
| 2026-10-09 | K2–K4 (kits, switching) done (design D298–D306) |
| 2026-10-10 | K5 (kit docs) done (design D307) |
| 2026-10-10 | M8 split into M8a–c; M8a (API guidelines, API files) done (design D308, D309) |
| 2026-10-10 | M8b in six parts after the API and vocabulary reviews (`m8b-plan.md`); M8b-1 (`ForApp` → `New`) done (design D310) |
| 2026-10-10 | M8b-2 (settings) done (design D311) |
| 2026-10-10 | M8b-3 (logging in) done (design D312) |
| 2026-10-10 | M8b-4 (commands and the project) done (design D313) |
| 2026-10-10 | M8b-4b (short command names) done (design D314) |
| 2026-10-10 | M8b-5 split in two; M8b-5a (names) done (design D315) |
| 2026-10-11 | M8b-5b (shapes and bugs) done (design D316) |
| 2026-10-11 | M8b-6 (what a newcomer reads) done (design D317) |
| 2026-10-11 | M8c (community files) done (design D318); M8 finished |
| 2026-10-11 | M1b (release plumbing) done (design D319); v0.5.0-rc.1 tagged |
| 2026-10-11 | M2v (versioned docs) done (design D320) |
| 2026-10-11 | Vision and non-goals reworded: Anetos on its own terms, no framework as the model or the audience (M8d) |
| 2026-10-24 | Before v0.5.0, at the user's request: coding agents (AX1a–AX1c) and a security check (SC1a–SC1c); the volunteer test no longer gates v0.5; AX1a done (design D322–D324) |
| 2026-10-24 | AX1b split in AX1b-1 (the app describes itself, llms.txt) and AX1b-2 (the MCP server); AX1b-1 done (design D325, D326) |
| 2026-10-24 | AX1b-2 done (design D327) |
| 2026-10-25 | SC1a done (design D328) |
| 2026-10-25 | SC1b done (design D329) |
| 2026-10-25 | SC1c done (design D330) |
| 2026-10-25 | AX1c split in AX1c-1 (the security check for agents) and AX1c-2 (lessons from Samiul's apps, after them); AX1c-1 done (design D331) |
| 2026-10-25 | AX1c-2 moved after the release (v0.6), at the user's request; M9 split in M9a (the v0.5.0 release, done) and M9b (awesome-go, March 2027) |
| 2026-10-25 | M9b's coverage done (design D332); the submission stays in March 2027 |
| 2026-10-26 | v0.6 planned with Samiul (`v06-plan.md`, design D333–D337): frontends two ways, the work packages DR1, V1, V2, TS1, SP1, SP2, V3, V4 in that order, exit criteria; DR1 done (D338–D340) |
| 2026-10-26 | V1 (Vite) done (design D341–D345) |
| 2026-10-26 | V2 (Inertia adapter) done (design D346–D351) |
| 2026-10-26 | TS1 (TypeScript types) done (design D352–D356) |
| 2026-10-26 | DOC1 (cloud platforms guide, three settings) done (design D357–D360) |
| 2026-10-27 | SP1 (login for SPAs) done (design D361–D364) |
| 2026-10-27 | SP2 (serving an SPA, `examples/spa`) done (design D365–D369) |
| 2026-10-27 | V3a (Inertia stack: React) done (design D370–D376) |
| 2026-10-28 | V3b (Inertia stack: Vue) done (design D377–D378) |
| 2026-10-28 | V3c (Inertia stack: Svelte) done, and CI's frontend job (design D379–D380) |
| 2026-10-28 | SD1 (security docs) added and done, before V4 |
| 2026-12-08 | v0.7 planned with Samiul (`v07-plan.md`): SPA scaffolds for API projects (`--frontend=`; Svelte on SvelteKit in SPA mode), the six CSS kits for the frontend stacks (from npm through Vite), the readers' leftovers; the work packages DEP1, L1, SP3, SP4a, SP4b, K5, E7, R7 in that order, exit criteria; organizations (#31) after v0.7. DEP1 (#32) done |
| 2026-12-08 | L1 (the readers' leftovers) done (design D388–D390) |
| 2026-12-08 | SP3 (the React SPA scaffold) done (design D391–D397) |
| 2026-12-08 | SP4a (the Vue SPA scaffold) done (design D398–D401) |
| 2026-12-09 | SP4b (the Svelte SPA scaffold) done (design D402–D406) |
| 2026-12-09 | K5 (CSS kits for the frontend stacks and SPAs) done (design D407–D412) |
| 2026-12-09 | E7 (docs and exit check) designed with Samiul (design D413–D417): a guide per SPA framework, four readers and an audit, a CI test of an SPA on PostgreSQL and MySQL, the SPAs' catalogs translated |
| 2026-12-09 | E7 done: v0.7's exit criteria met (design D413–D417); next R7 |
| 2026-12-09 | R7 split: R7a, the generated inputs' labels as catalog keys (design D418), then R7b, v0.7.0 directly (Samiul's choices) |
| 2026-12-09 | R7a done (design D418); v0.7.0 released (R7b); organizations (#31) next, discussed first |
| 2026-12-11 | Organizations (#31) discussed and designed with Samiul (O1, design §15.1, D419–D439): v0.8 the foundations, v0.9 the generators; the backlog's teams item folded in |
| 2026-12-11 | RB1 (rbac: chains, tenants, groups) done (design D440–D445) |
| 2026-12-12 | DEP2 (`golang.org/x/net` v0.64.0 for two new advisories) done, before DF1 |
| 2026-12-12 | DF1 (data-layer filters: the internal hook and every entry point of `db`) done (design D446–D451) |
| 2026-12-12 | OR1 split in OR1a and OR1b (Samiul's choice); OR1a designed (design D452–D460) |
| 2026-12-12 | OR1a (package `orgs`'s core) done (design D452–D460) |
| 2026-12-12 | OR1b (the rest of package `orgs`) done (design D461–D464) |
| 2026-12-12 | TK1 (API tokens limited to a resource) done (design D465–D468) |
| 2026-12-12 | OR2 (invitations) done (design D469–D474) |
| 2026-12-12 | OR3 (transfer and deletion) done (design D475–D482) |
| 2026-12-12 | SC1 (checks for organizations) done (design D483–D488) |
| 2026-12-13 | E8 (`examples/orgs`, the organizations docs, the exit check) done (design D489–D494) |
| 2026-12-13 | R8: the agent files know organizations; v0.8.0 released; next v0.9 |
| 2026-12-13 | v0.9 started: GEN1 designed (D495–D502); the plan's G1–G3 and AD2 renamed GEN1–GEN3 and AD3 (the IDs were taken) |
| 2026-12-13 | GEN1a (`make:orgs`, `make:auth`'s hooks) done (design D503); GEN1b designed (D504–D508) |
| 2026-12-13 | GEN1b (org-owned `make:crud`: web and api) done (design D509–D513) |
| 2026-12-14 | CT1 (stall-tolerant window checks in the queue and cache conformance suites) added and done, after a flaky test in CI's coverage job (design D514) |
| 2026-12-14 | GEN2 designed (D515–D522) and split in GEN2a (React), GEN2b (Vue), GEN2c (Svelte) |
| 2026-12-14 | GEN2a built: the react stack's organizations (D523–D527) |
| 2026-12-14 | GEN2b built: the vue stack's organizations (D528) |
| 2026-12-14 | GEN2c built: the svelte stack's organizations (D529); GEN2 done |
| 2026-12-14 | GEN3 designed (D530–D537) and split in GEN3a (React), GEN3b (Vue), GEN3c (Svelte) |
| 2026-12-14 | GEN3a built: the React SPA's organizations (D538–D541) |
| 2026-12-15 | GEN3b built: the Vue SPA's organizations (D542) |
| 2026-12-15 | GEN3c built: the Svelte SPA's organizations (D543–D546); GEN3 done |
| 2026-12-15 | AD3 designed (D547–D551) and split in AD3a (the orgs pages) and AD3b (org-owned records) |
| 2026-12-15 | AD3a built: the admin's orgs pages (D552, D553) |
| 2026-12-15 | AD3b designed (D554–D558) |
| 2026-12-15 | AD3b built: org-owned records in the admin, the wiring (D559); AD3 done |
| 2026-12-15 | E9 designed (D560–D564) and split in E9a (docs) and E9b (readers, audit) |
| 2026-12-15 | E9a built: the org guides by stack, the anetos-orgs skill, the translations, the upgrade guide |
| 2026-12-15 | E9b built: the readers, the audit, the generated code's fixes; E9c (their docs) next |
| 2026-12-15 | E9c built: the readers' and the audit's docs; E9 done, R9 (v0.9.0) next |
| 2026-12-16 | R9: Dependabot's bump and two flaky tests (R9a); v0.9.0 released |
| 2026-12-16 | v1.0 planned with Samiul (`v1-plan.md`, design D571–D575): v0.9.x patches that add and deprecate, every module promised, a real app and release candidates first, the integrations that test the interfaces, the order; R9c done |
| 2026-12-22 | DEP3 (Dependabot's #36 and #37, Vite 8.4.4 for GHSA-p4f5-76q4-ffq7), released as v0.9.1 |
