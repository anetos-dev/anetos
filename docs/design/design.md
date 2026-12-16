# Anetos — Design Document

> **Name.** *Anetos*, from Greek άνετος ("at ease, comfortable"), said
> AH-neh-tos. Module `anetos.dev/anetos`, GitHub org `anetos-dev`, command
> `anetos` (D185).
>
> **Code in this document is illustrative.** It shows the intended developer
> experience, not final signatures. The source of truth for APIs is the code
> and its godoc; this document records *intent and decisions*.

| | |
|---|---|
| **Status** | Living document: the decisions up to v0.7.0, and the next version's as they are made |
| **Owner** | Samiul Hoque |
| **Last updated** | 2026-12-11 |
| **Related** | [Roadmap](../planning/roadmap.md) · [Documentation guide](../contributing/documentation-guide.md) · [ADRs](adr/) |

## Contents

1. [Summary](#1-summary)
2. [Design principles](#2-design-principles)
3. [Architecture overview](#3-architecture-overview)
4. [Application lifecycle](#4-application-lifecycle)
5. [Repository & module layout](#5-repository--module-layout)
6. [Generated application layout](#6-generated-application-layout)
7. [Configuration](#7-configuration)
8. [HTTP layer](#8-http-layer)
9. [Validation](#9-validation)
10. [Data layer](#10-data-layer)
11. [Migrations, seeders & factories](#11-migrations-seeders--factories)
12. [Views & frontend](#12-views--frontend)
13. [Runtime & concurrency](#13-runtime--concurrency)
14. [Services, contracts & drivers](#14-services-contracts--drivers)
15. [Authentication & authorization](#15-authentication--authorization)
16. [Plugin system](#16-plugin-system)
17. [CLI](#17-cli)
18. [Testing](#18-testing)
19. [Observability](#19-observability)
20. [Security defaults](#20-security-defaults)
21. [Build & deployment](#21-build--deployment)
22. [Performance strategy](#22-performance-strategy)
23. [Compatibility & versioning](#23-compatibility--versioning)
24. [Decision log](#24-decision-log)
25. [Open questions](#25-open-questions)

---

## 1. Summary

Anetos is a new, batteries-included Go web framework: easy to start with
and adopt, easy to extend, highly manageable, and built the Go way to
harness Go's strengths. It gives a fast path to a working web application
(scaffolding, a capable data layer, swappable drivers, queues, auth, an
ecosystem of plugins) while staying idiomatic Go: static types, explicit
wiring, the standard `net/http`, and code generation in place of runtime
reflection.

It isn't a port of another framework or a competitor aimed at one
framework's developers. Familiar ideas and names are used where
frameworks share them, so developers from anywhere feel at home; the
design follows Go's conventions. The docs describe Anetos on its own
terms, and name other frameworks only in a neutral comparison of
several, in benchmarks, or for a fact (where a name comes from, a
precedent, a clash to avoid), never as the model or the audience
(documentation guide §8).

Its defining feature is a **supervised runtime**. One application binary runs
HTTP, queue workers, pub/sub listeners, event handlers and the scheduler as
goroutines under one supervisor. They share configuration and resources and
shut down together. The same binary can run a single process type (`--only=web`)
when you scale out.

### Lessons carried over from Buffalo

These come from building production apps with Buffalo. Each maps to a design
response:

| Buffalo pain point | Anetos response | Section |
|---|---|---|
| Pop/Fizz too primitive; raw SQL often needed | Relations, eager loading, scopes and soft deletes in the data layer, with raw SQL as a pleasant escape hatch | §10 |
| Plush templates | templ: compiled, type-checked, IDE support | §12 |
| Features outside the core (e.g. Google login) were a lot of work | Social login built in; plugin system for everything else | §15, §16 |
| Goroutines and channels not used at the core; pub/sub needed a separate app | Supervised runtime with workers, listeners, events and scheduler | §13 |
| Vue integration was difficult | Vue, React and Svelte two ways: stacks on Inertia, and separate frontends on the API (v0.6, D333) | §12 |

---

## 2. Design principles

Principles settle arguments. When two good options conflict, the higher
principle wins.

1. **Standard library first.** Every handler is ultimately an `http.Handler`.
   Every middleware is `func(http.Handler) http.Handler`. Any Go middleware
   works in Anetos, and any Anetos handler works outside it.
2. **Explicit over magic.** No facades, no package-level mutable state, no
   hidden global container. Dependencies arrive through constructors, the
   `App`, or the request `Ctx`. If you can't *go to definition* on something,
   it's too magic.
3. **Let the types do the work.** Typed handlers, typed jobs, typed events and
   typed config. Binding, validation and API docs come from types, not
   strings.
4. **Code generation over runtime reflection.** Reflection that inspects
   types (walking fields, parsing tags) is allowed at startup and
   registration time and must never run per request or per message; per
   request, only precomputed plans run. Generated code is plain, readable
   Go, committed to the repo.
5. **Batteries included, all swappable.** Every service is an interface
   (contract) with drivers selected by config. Defaults work with zero setup.
6. **Small core, modular drivers.** Heavy dependencies (cloud SDKs, broker
   clients, DB drivers) live in separate Go modules so you only pull what you
   use.
7. **Concurrency is a first-class citizen.** Background work is a normal part
   of an application, not a separate service.
8. **One binary.** Views, assets, migrations and all process types in a single
   deployable file.
9. **Escape hatches everywhere.** Raw SQL, plain handlers, custom drivers and
   plain Go. The framework never blocks you from dropping down a level.
10. **Documentation is part of the feature.** An API that's hard to document
    is hard to use; redesign it.

---

## 3. Architecture overview

```mermaid
flowchart TB
    subgraph Binary["Application binary"]
        CLI["App commands<br/>serve · run · work · listen · schedule · migrate · custom"]
        subgraph Kernel["App kernel"]
            Cfg["Config"]
            Ctr["Service container"]
            Plg["Plugins / providers"]
        end
        subgraph Runtime["Runtime supervisor"]
            HTTP["HTTP server"]
            WRK["Queue workers"]
            LSN["Pub/sub listeners"]
            SCH["Scheduler"]
            BG["Supervised goroutines<br/>(app.Go)"]
        end
        subgraph Services["Services (contracts)"]
            DB["DB"]; CA["Cache"]; QU["Queue"]; PS["PubSub"]
            ML["Mail"]; ST["Storage"]; SE["Session"]; EV["Events"]; AU["Auth"]
        end
    end
    Drivers["Driver modules<br/>postgres · mysql · sqlite · redis · gcp-pubsub · s3 · gcs · smtp · …"]
    CLI --> Kernel --> Runtime
    Runtime --> Services --> Drivers
```

**Layers, from the bottom up:**

- **Drivers** implement contracts. Heavy ones are separate modules.
- **Services** are the contracts the app uses (`db`, `cache`, `queue`,
  `pubsub`, `mailer`, `storage`, `session`, `events`, `auth`).
- **Kernel** loads config, builds the service container and registers
  plugins.
- **Runtime** supervises long-running *components* (HTTP, workers, listeners,
  scheduler, ad-hoc goroutines).
- **App commands** are the binary's CLI: choose which components to run, or
  run one-off tasks (migrate, seed, custom commands).

The **global `anetos` CLI** sits outside the binary. It creates projects,
generates code, runs the dev loop and builds releases.

---

## 4. Application lifecycle

```
New → Register → Boot → Run → Shutdown
```

| Phase | What happens | Who participates |
|---|---|---|
| **New** | Load `.env` and typed config; create the logger | Kernel |
| **Register** | Plugins and providers bind services and default config. No I/O. | Framework providers, plugins, app |
| **Boot** | Open connections, register routes, workers, listeners, schedules and commands; validate everything (fail fast) | Same |
| **Run** | Supervisor starts the selected components | Runtime |
| **Shutdown** | On SIGINT/SIGTERM or fatal error, stop components stage by stage (§13.3), then run shutdown hooks in reverse registration order | Runtime |

Every provider's Register runs before any provider's Boot, so Boot may use
services from providers added later. If Register or Boot fails, the shutdown
hooks registered so far run before the error is returned. *(Implemented in
v0.1: F2. `Provider`, `App`, `Provide`/`Resolve` live in the root package
`anetos`.)*

A generated app's `main.go` stays short and readable. Wiring lives in
ordinary Go files the developer owns:

```go
// main.go (illustrative)
func main() {
    app, err := anetos.New()           // loads config, validates, builds logger
    if err != nil {
        log.Fatal(err)
    }

    app.Use(plugins.All()...)          // generated by `anetos add`
    srv, err := web.NewServer(app)     // HTTP component (process type web)
    if err != nil {
        log.Fatal(err)
    }
    routes.Register(srv.Router())      // routes/web.go, routes/api.go
    q, _ := queue.New(app)             // QUEUE_DRIVER (B5)
    queue.Register[jobs.SendWelcome](q)
    q.Work(queue.Queues("emails"), queue.Concurrency(10))
    ps, _ := pubsub.New(app, redis.PubSubDriver()) // PUBSUB_DRIVER (B7)
    pubsub.Listen(ps, "orders.created", listeners.OrderCreated, pubsub.Concurrency(20))
    mailer.New(app, postmark.Driver()) // MAIL_DRIVER (B9)
    storage.New(app, s3.Driver())      // STORAGE_DRIVER, STORAGE_DISKS (B10)
    s, _ := schedule.New(app)          // SCHEDULE_TIMEZONE (B8)
    s.Add(schedule.DailyAt("02:00"), "prune-sessions", tasks.PruneSessions, schedule.OnOneServer())

    app.Execute() // parses os.Args: run (default) | serve | migrate | route:list | … (F11)
}
```

F11 implemented `app.Execute` and the generated `main.go` (with a
`setup` function the project's test reuses), and B5 the queue's workers
(§13.4), B7 the pub/sub listeners (§13.5), B8 the scheduler (§13.7) and
B9 the mailer (§14.2), B10 storage (§14.3);
`app.Use(plugins.All()...)` arrives later in v0.2.

**Operations** (B13, D141). A request, a queue job, an async or
queued event listener's handling, a pub/sub message, a scheduled
task and a model's call of an AI tool (inside another unit, §14.4) are
each an *operation* (`anetos.Operation{Kind, Name}`). The
packages that run them call `app.StartOperation(ctx, op)`, which runs the
functions added with `app.AroundOperations(fn)`: each may wrap the operation's
context and be told when it ends. `db.Connect` uses it for
repeated-query detection (§10.3); tracing and per-operation metrics can use
it later. With no functions, `StartOperation` returns the context unchanged.

---

## 5. Repository & module layout

A multi-module monorepo. The **core module** has few dependencies; drivers and
first-party plugins are **separate modules** with their own `go.mod`, tagged
independently (e.g. `drivers/redis/v0.2.0`).

```
anetos.dev/anetos/       ← core module (github.com/anetos-dev/anetos)
├── app.go …              kernel (root package `anetos`): App, New, options,
│                        AppConfig, Provider, Provide/Resolve, app.Go
├── config/              .env loading, typed config
├── supervisor/          runtime supervisor, components, roles, app.Go
├── web/                 router, Ctx, handler forms, binding, responses, middleware, server
├── validate/            rules, messages, error bags
├── db/                  query builder, model runtime, dialects, tx, raw SQL
│   ├── dbtest/          conformance suite every driver module runs
│   ├── factory/         model factories for tests and seeders (F12)
│   └── migrate/         schema builder, runner (F8)
├── view/                Component interface, helpers, assets (F10); view/htmx: bundled htmx and its SSE extension
├── session/             encrypted cookie sessions, flash, CSRF token (F10)
├── encryption/          AES-256-GCM with APP_KEY and key rotation (F10)
├── cache/               cache, memory and database stores, locks (B1); cache/cachetest: store conformance suite
├── auth/                login, remember me, API tokens, reset/verification tokens, policies (B3); two-factor authentication, password confirmation (AD2b); auth/password: argon2id; auth/social: OAuth/OIDC login (B4); auth/rbac: roles and permissions (R1)
├── audit/               the audit log: tracked models' writes, bulk entries, recorded events, history, retention, anonymization (AU1)
├── queue/               jobs, workers, sync/memory/database stores, failed jobs (B5); queue/queuetest: store conformance suite
├── events/              typed in-process events: sync, async (bounded pools), queued listeners (B6)
├── pubsub/              topics, subscriptions, typed listeners, memory broker (B7); pubsub/pubsubtest: broker conformance suite
├── schedule/            cron and fluent schedules, the scheduler component, overlap and single-instance locks (B8)
├── qr/                  QR codes as SVG, for two-factor setup (AD2b)
├── mailer/              mailables, rendering, log/SMTP/memory transports, queued mail (B9)
├── storage/             disks: local (os.Root) and memory backends, signed URLs, file handler (B10); storage/storagetest: backend conformance suite
├── ai/                  provider contract, messages, Generate/GenerateObject/Stream, tools and agents, schemas, the fake (A1); stored conversations, usage and budgets, queued replies, SSE (A3); embeddings, Embeddings[T] sync and search, the search tool (S2); ai/aitest: provider conformance suite on recorded exchanges (A2)
├── ext/                 public plugin API (package `ext`)
├── cmd/                 app-binary command types (F11); App.Execute dispatches
├── anetostest/          test app, browser-like client, assertions (F12); recording, fakes and the test clock (B12)
├── internal/            everything not part of the public API
│   ├── convert/         string → typed value conversion (config and web binding)
│   ├── dbutil/          the database server's clock and deadlock retries in SQL (cache, queue), index names (db, migrate)
│   ├── htmltext/        HTML to plain text (emails' text bodies)
│   ├── naming/          column and table naming rules (db and `anetos generate`)
│   ├── appkey/          APP_KEY parsing and generation (kernel, encryption, cli)
│   └── cmd/docsnippets/ checks doc code blocks against example regions
├── cli/                 ← separate module: the `anetos` developer tool (cmd/anetos: new, dev, make:*, generate, add, remove, key:generate)
├── drivers/             ← each a separate module
│   ├── postgres/ mysql/ sqlite/   database/sql driver + DSN; dialects are in db/
│   ├── redis/           shared client (redis.Connect), cache store with locks (B1), sessions (B2), queue (B5), pub/sub on Streams (B7)
│   ├── gcppubsub/       Google Cloud Pub/Sub broker (B7)
│   ├── s3/              S3-compatible storage backend on minio-go (B10)
│   ├── gcs/             Google Cloud Storage backend on the official client (G1)
│   ├── anthropic/ openai/ gemini/   AI providers on the official SDKs; openai also for OpenAI-compatible servers (A2)
│   └── …
├── plugins/             ← first-party plugins, each a separate module, built only on the public API (B11)
│   ├── postmark/        Postmark mail transport (B9) and the ext plugin: webhook, suppression list (B11)
├── examples/            compiled examples used by the docs
└── docs/
```

**Module path.** `anetos.dev/anetos` is a vanity import path: anetos.dev
answers `go get` with a `go-import` meta tag pointing at
`github.com/anetos-dev/anetos`, for the root and every path under it (the
driver, plugin and `cli` modules are `anetos.dev/anetos/drivers/postgres`
and so on). Imports don't name the code host, so the repository can move
without breaking them; the domain must stay registered and the tag served
for as long as anyone builds against the module (the Go module proxy keeps
released versions, not new lookups). Serving the tag is part of M1b (D185):
the anetos.dev site (`anetos-dev/website`) has one page per repository,
and Cloudflare Pages rewrites every path under it to that page (D201).

**Package naming.** No framework package shares a name with a standard
library package, so users never need import aliases. That's why the HTTP
package is **`web`** (not `http`), the runtime is **`supervisor`** (not
`runtime`), mail is **`mailer`** (not `net/mail`'s `mail`), encryption is
**`encryption`** (not `crypto`), password hashing is **`auth/password`** (not
`hash`), and the plugin API is **`ext`** (not `plugin`). We don't provide a
`log` package; we use `log/slog`. The app's logger travels in its
contexts, like its clock: `anetos.Logger(ctx)` returns it, and the app
never replaces `slog.Default()` (D148).

**Why the database drivers are modules too:** `pgx`, the MySQL driver and a
SQLite implementation are each sizeable. A Postgres app shouldn't compile or
download MySQL code.

---

## 6. Generated application layout

What `anetos new blog` produces (F11). Its layout is familiar to anyone who
has used a batteries-included framework, without copying one. Directories for later features (jobs, events,
mail, policies, tasks, factories, plugins) are added when those arrive;
seeders live with the migrations (`migrations.Seeders`), and settings
the framework doesn't cover go in typed config structs you add.

```
blog/                        (F11 generates the unmarked lines)
├── main.go                  wiring (see §4)
├── go.mod
├── .env / .env.example
├── main_test.go             a test of the home page
├── routes/                  web.go (api.go when you add an API)
├── app/
│   ├── handlers/            HTTP handlers
│   ├── middleware/          (make:middleware)
│   ├── agents/              AI agents (make:agent)
│   ├── models/              model structs (+ generated models_gen.go)
│   ├── jobs/ events/ listeners/ mailers/ policies/ tasks/   (v0.2)
├── database/
│   └── migrations/          Go migrations (the All set) and Seeders
├── views/                   templ components: layout, pages (+ generated *_templ.go)
├── public/                  public.Assets; static/ files (embedded) and htmx
├── plugins.go               the plugins, generated by `anetos add` and `anetos remove` (B11)
└── tmp/                     anetos dev's builds (gitignored)
```

With `--stack=api` (v0.4, AP1, §12.2), `routes/api.go` replaces
`routes/web.go`, `app/handlers/welcome.go` the home page, and there is
no `views/` or `public/`.

Everything under `app/`, `routes/`, `views/` and `database/` is the
developer's code.
Generated files end in `_gen.go` or carry a `// Code generated … DO NOT EDIT.`
header.

---

## 7. Configuration

- `.env` holds per-environment values; typed Go structs define the shape.
  No stringly-typed `config("app.name")` lookups in application code.
- Loaded and validated at startup: `AppConfig` in **New**, each package's
  own settings (`HTTP_*`, `DB_*`, `SESSION_*`) when the app wires it
  (`web.NewServer`, `db.Connect`, `session.New`), all before `Run`.
  Invalid config stops startup with a
  message listing **every** missing or invalid key.
- Tags: `env:"KEY"` / `env:"KEY,required"`, `default:"…"`, and `prefix:"P_"`
  on nested structs. Rules tags can't express go in a `Validate() error`
  method. A key set to the empty string counts as unset (D20). A
  `was:"OLD"` tag reads a renamed key's former name when it's unset; the
  app's source logs it once and `doctor` lists it (D311). After the
  minor release that keeps it, the tag becomes `was:"OLD,removed"`: the
  former name is no longer read, and when it is set without the new one
  binding fails with a `*config.RenamedError` naming the new key, so the
  app stops instead of using a default (D339).
- Names (D311): every key starts with its area (`DB_`, `CACHE_`…); the
  backend is `<AREA>_DRIVER`; a driver's keys are `<AREA>_<DRIVER>_*`;
  validity is `_TTL`; names an ecosystem already uses stay
  (`OPENAI_API_KEY`, `REDIS_URL`); `PORT`, which hosting platforms set,
  when `HTTP_ADDR` isn't, and their `postgres://` `DATABASE_URL` when
  nothing else says where the database is.
  The app's source records the keys read and the former names, so
  `doctor` points at a `.env` key that is another framework's name, a
  former name beside its new one, or a typo of a setting.
- Real environment variables override `.env`. In production, `.env` is
  optional and secrets come from the environment.
- `APP_URL` (B4) is the app's public base URL, for absolute links that
  leave the app (OAuth callbacks, mail); nothing derives it from the
  request's Host (D103).

```go
// illustrative: an app's own settings
type Billing struct {
    StripeKey anetos.Secret `env:"STRIPE_KEY,required"`
    Currency  string        `env:"BILLING_CURRENCY" default:"usd"`
}

func (b Billing) Validate() error {
    if len(b.Currency) != 3 {
        return fmt.Errorf("BILLING_CURRENCY %q must be a 3-letter code", b.Currency)
    }
    return nil
}

billing, err := config.Get[Billing](app.Source())
```

Plugins (B11) bring their own config structs, filled the same way by
`ext.Load` from namespaced variables (`STRIPE_KEY`; D133).

---

## 8. HTTP layer

*(Implemented in v0.1: F5, package `web`. User docs: routing and handlers
guides, HTTP request lifecycle concept, binding reference.)*

`web` imports `anetos`; the kernel doesn't import `web` (D25). Worker-only
binaries don't link the HTTP stack, and the router works standalone
(`web.NewRouter`) for tests and libraries.

```go
// main.go (illustrative)
srv, err := web.NewServer(app) // reads HTTP_*, adds the "http" component
routes.Register(srv.Router())
```

### 8.1 Router

- Built **on `net/http.ServeMux`** (Go 1.22+ method and wildcard patterns)
  with a thin layer: groups with prefixes and middleware, `With` for
  per-route middleware, **named routes** with name prefixes (`As`), **URL
  generation** (`r.URL("posts.show", id)`, path-escaped, rejecting dot
  segments), and `Routes()` for `route:list` (D3, accepted: the layer adds
  about 5 allocations and no measurable latency over raw `ServeMux` in
  benchmarks).
- Patterns ending in `/` are **exact** (`{$}` is appended); inside a group,
  `""` and `"/"` mean the group's own path (D26).
- A catch-all route gives 404, 405 with an `Allow` header (probing every
  method used by registered routes, custom ones included) and automatic
  `OPTIONS` 204.
- Middleware rules: `UseGlobal` wraps everything (before routing, including
  404s) and must be set before serving; `Use` applies to routes registered
  afterwards and panics if the router *or any group derived from it*
  already has routes, so middleware can't silently miss routes.

### 8.2 Handler forms

Three forms, all ending up as `http.Handler`:

| Form | Signature | Use it for |
|---|---|---|
| Plain | `r.Get(pattern, web.WrapHandler(http.Handler))` | Existing code, full control |
| Context | `func(c *web.Ctx) error` | Pages and small handlers |
| Typed | `web.H(func(c *web.Ctx, in In) (Out, error))` | Forms and APIs: automatic binding, validation and response |

Go methods can't have type parameters, so typed handlers go through the
generic function `web.H` (D15). The output is written by its `Responder`
method if it has one (`web.Created`, `web.NoContent`, `web.Redirect`,
`web.RedirectRoute`, `web.JSON`, `web.Text`, or your own), otherwise as JSON
with the route's status: 200 unless `Route.Status` sets another (201 for
a creation); a `web.Empty` result answers 204 without a body, and so does
a nil Responder. Redirect helpers default to 303 See Other (D27). APIs
return typed results (a struct, a slice, `web.Empty`) with the status on
the route, so the signature and the route say what a request answers,
for people and for the OpenAPI spec (AP4); Responders are for pages and
answers chosen at run time (D269). `Router.Routes` reports each `web.H`
route's input and result types and its status (`RouteInfo.Input`,
`Output`, `Status`, and `Handler`, the function's name), which `H`
records when it is called (D274), and what each route's middleware
declared with `web.Documented` (`RouteInfo.Middleware`, D278): what
package `web/openapi` describes the API from.

```go
// illustrative
func (h *Posts) Store(c *web.Ctx, in StorePost) (web.Responder, error) {
    post, err := h.posts.Create(c, in.Title, in.Body)
    if err != nil {
        return nil, err
    }
    return web.RedirectRoute("posts.show", post.ID), nil
}
```

### 8.3 `web.Ctx`

A per-request value wrapping the response writer and request, with access to
the app, route, logger (annotated with request ID and route name) and
response helpers. It **implements `context.Context`** by delegating to the
request context, so it can be passed straight to the data layer (open
question O1, resolved). Ctx values are **not pooled** (D24): the saving is
small, and pooling would turn a retained Ctx into a data race instead of a
stale value. Sessions, auth user and view helpers join the Ctx in F10 and
v0.2.

### 8.4 Binding

- Sources: JSON body (`json`), forms (`form`, falling back to the JSON name
  for form-representable types), `query`, `header`, `path`, and multipart
  files.
- **Precedence** (D29): body first, then query, header and path, which the
  body can never set: after JSON decoding those fields are cleared, and form
  values are applied before URL and header values. File fields are never
  taken from JSON. Embedded *pointer* structs carrying source tags are
  rejected at startup.
- **Reflection happens once at route registration**: `web.H` builds a bind
  plan (field indexes and converters from `internal/convert`, shared with
  the config binder). Per request, only values are converted and set.
- Friendly form semantics: empty values count as absent for non-strings;
  booleans accept `on`/`off` and `yes`/`no`.
- Failures: 400 with per-field messages, 413 for oversized bodies, 415 for
  unsupported content types, 400 for trailing JSON data. A JSON body's
  values of the wrong type, or that a field's type refuses, are each their
  field's message, under the key the client sent (D285). Validation follows
  (§9): tag rules, then a `Validate(ctx) error` method.

### 8.5 Errors

- Handlers return errors: `web.Error(status, msg)`, `*web.HTTPError` with
  `Fields`, or any error implementing `HTTPStatus() int`. Everything else is
  a 500.
- `DefaultErrorHandler` negotiates the format (q-value aware `Accept`, JSON
  body, `X-Requested-With`): RFC 9457 problem JSON with `request_id`, or an
  HTML page. For 5xx, the message and fields are hidden unless debug mode is
  on. The debug page shows the cause chain, the stack for panics, and
  request details with credentials and sensitive query values redacted (D28).
- The HTML page can be the app's own (`Router.ErrorPages`, fed a
  `web.ErrorPage`), which `anetos new` sets to `views.ErrorPage` in the
  app's layout; JSON, form redirects, logging and the debug page of a
  5xx don't change (D256).
- `web.JSONErrors` (middleware, D261) makes every error of the requests
  it handles problem JSON whatever the client accepts: no HTML page, no
  redirect back of a form post; the debug details (APP_DEBUG) go in the
  problem's `debug` member, as they do for JSON clients. Under it
  `WantsJSON` is true, so middleware treating API clients differently
  (auth's `Require`: 401, not the login page) does so. An API project
  puts it on every request (`UseGlobal`); a web app with an API puts it
  on the API's group.
- If an error occurs **after the response started**, it is logged and the
  connection is aborted (`http.ErrAbortHandler`), so a truncated body can't
  look successful.
- Cancellation: 499 and nothing written only if the *client* went away; a
  `context.Canceled` from inside the app is a 500. Deadlines are 503.
- Multipart temp files are removed after every request (net/http only cleans
  the original request, not `WithContext` copies).

### 8.6 Middleware & server

- Standard `func(http.Handler) http.Handler`. Built in (F5): `Recover`,
  `RequestIDs`, `RealIP` (forwarding headers trusted only from
  `HTTP_TRUSTED_PROXIES`), `AccessLog`, `SecureHeaders` (HSTS in
  production), `CORS` (refuses `*` with credentials), `BodyLimit`, `Timeout`.
  F10: `CSRF`, `MethodOverride`, and the session middleware (package
  `session`). Middleware reports errors through the router's error handler
  with `web.WriteError`. B2: `ratelimit.Middleware` (package
  `web/ratelimit`, D94). Later: auth (v0.2), compression, maintenance mode.
- `web.NewServer` adds the server as the `http` component (process type `web`,
  `StageIngress`, `StopOnFailure`), plus `/health/live` and `/health/ready`
  (supervisor readiness).
- **Shutdown** (D30): stop accepting, give in-flight requests
  `HTTP_SHUTDOWN_GRACE` (capped at half of `APP_SHUTDOWN_TIMEOUT` so later
  stages keep their time), then cancel request contexts and close
  connections. `srv.Stopping()` lets streaming handlers end immediately.
- **Server-sent events** (A3, D178): `c.EventStream()` starts a
  `text/event-stream` response (`Send(event, data)`, `Comment`), flushed
  per event; it lifts the server's write deadline for the response and
  the `Timeout` middleware's deadline for the request
  (`web.WithoutTimeout`: the request's context from before the
  middleware, with the current values, so the stream still stops when the
  client leaves or the server shuts down).

---

## 9. Validation

Package `validate` (F6). `web.H` runs it automatically; `validate.Struct`
works on any struct (job payloads, CLI input).

- **Tag syntax** (D31): `validate:"required|max:200|in:a,b"`.
  Rules are separated by `|`, parameters follow `:` and are comma-separated.
  Rule names are the usual ones (`required`, `email`, `max`), and a
  default message reads: "The email field must be a valid email address" A `label` tag changes the field name in messages;
  otherwise it is derived from the request key (`first_name` → "first
  name").
- **Compiled once** (D12): the first use of a type parses its tags into a
  cached `Plan` of compiled checks; nested types without rules are pruned.
  Unknown rules (with hints for rules other validators have that aren't
  needed here, like `nullable`), bad parameters, rules on the wrong kind of field, references
  to missing fields, undetectable media types and unknown message keys are
  errors then, so `web.H` panics at registration. Per request only the plan
  runs: precomputed field indexes and closures, keys built only on failure,
  and no allocation for valid input with the built-in rules (maps of
  structs and file rules excepted; enforced by a test).
- **Fields follow `encoding/json`** (D36): embedded structs and pointers to
  structs without a json name are flattened, a shadowed field is ignored,
  and a field inside a nil embedded pointer counts as empty (so `required`
  still fails). Rules that could never apply as written (on a field json
  drops as ambiguous, or two fields reporting under one key) are startup
  errors. Keys are the json name, then `form`/`query`/`path`/`header`,
  then the Go name.
- **Empty fields** (D32): only the `required` family and `accepted` run on
  an empty field (nil pointer, blank string, empty slice or map, zero
  struct or array such as a time or UUID); other rules pass, so optional
  fields need no extra marker. Element-wise rules skip empty elements.
  Numbers and booleans are never empty; pointers express "not sent".
  `required` additionally rejects zero numbers and `false` in non-pointer
  fields.
- **Rule set:** presence (`required`, `required_if`, `required_unless`,
  `required_with`, `required_without`, `accepted`), size (`min`, `max`,
  `size`, `between`, measured by kind), string formats (`email`, `url`,
  `uuid`, `alpha…`, `numeric`, `ip`, `date`, …, applied element-wise to
  `[]string`), choice (`in`, `not_in`, `distinct`), comparison (`same`,
  `different`, `confirmed`, `after`/`before` with `now` or a field) and files
  (`max_size`, `mimetypes` and `image` by content sniffing, `extensions`).
  Safety defaults: `url` allows only http and https unless schemes are
  listed, `ip` rejects zones, `image` excludes SVG. Numbers compare exactly
  (integers never go through float64). The full list is in the
  [rules reference](../site/reference/validation-rules.md).
- **Nesting:** struct fields, slices and string-keyed maps of structs are
  validated recursively with dotted keys (`items.0.name`). Recursive types
  are supported; cyclic data returns an error after 10,000 struct levels
  (`encoding/json`'s limit) instead of overflowing the stack.
- **Custom rules** (D33): `validate.Register(name, message, fn)` from an
  `init` function, like `sql.Register`. A rule gets the field's key, label,
  dereferenced value, parameters and parent struct, plus the request
  context. Returning an error aborts validation (500), distinct from a
  failed check (422).
- **Order in `web.H`** (D34): bind (400 on conversion errors) → tag rules
  (422, handler not called) → `Validate(ctx) error` method, only if the tags
  passed → handler. Checks that need the database or several fields go in
  the method or the handler and report with `validate.Fail(field, msg)` or
  a `*validate.Errors`. Any other error from `Validate` is a 500 (D37), so
  a failing database check never leaks its text as a "validation message".
- **Result:** `*validate.Errors`, one message per field in field order
  (first failing rule wins). It implements `HTTPStatus() int` (422) and
  `FieldErrors() map[string]string`; any error implementing the latter
  (`web.FieldErrorer`) fills the `errors` member of problem JSON and the
  HTML error page, also when wrapped in an `HTTPError` without `Fields`.
  `*validate.Errors` marshals to a JSON object in field order.
- **Messages:** English defaults; a struct can override templates with
  `ValidationMessages() map[string]string` keyed by `key.rule` or `rule`.
  Templates use `{label}`, `{0}`…, `{list}`. They are catalog keys,
  translated with the rest of the app (§14.5, I1b).
- **HTML forms** (F10): a browser's form post that fails validation (422,
  or 400 with field errors) on a route with a session is redirected back
  with the errors and **old input** flashed; `view.Errors` and `view.Old`
  render them. Form posts key errors by
  `form` name where it differs from the json name (D68, resolving O7).

---

## 10. Data layer

The part of the framework that matters most, and the riskiest.
**Target:** the comfort of a mature ORM for about 90% of queries, fully typed, with
raw SQL as a first-class option for the remaining 10%. The core (F7) is
package `db`; model code generation came in F9, relations and eager
loading in v0.1.1.

### 10.1 Models

Models are plain structs. Embedding gives common behaviour; nothing is
required.

```go
// illustrative
type Post struct {
    db.Model                  // id, created_at, updated_at
    db.SoftDeletes            // deleted_at + default scope
    Title    string `db:"title"`
    Body     string `db:"body"`
    AuthorID int64            // untagged: column author_id
    Meta     map[string]any `db:"meta,json"`

    Author   *User     `rel:"belongs_to"` // v0.1.1; untagged structs are never columns
    Comments []Comment `rel:"has_many"`
    Tags     []Tag     `rel:"many_to_many"` // pivot post_tag
}
```

- Columns are `db` tags or snake_case field names; options `pk`, `json`,
  `readonly`. Untagged struct, pointer-to-struct and slice-of-struct
  fields are reserved for relations.
- Tables are the snake_case plural of the type name, or `TableName()`.
- Timestamps and soft deletes are enabled **only by embedding**
  `db.Timestamps`/`db.Model` and `db.SoftDeletes` (D46), not by column-name
  convention.
- Metadata is computed once per type and cached (D12); scanning uses a
  plan cached per (type, result columns).

Queries use **typed columns**, so conditions are checked by the compiler.
`anetos generate` (F9) writes them: for each model `Post`, a `models_gen.go`
declares `PostCols`, one `db.Column[T]` per column, with `T` the field's
type (D58–D62). They can also be declared by hand (`db.Col[int]("views")`)
or left untyped (`db.C("views")`). Relation handles (`PostRels`, v0.1.1)
join them:

```go
// illustrative
posts, err := db.Query[models.Post](c).
    Where(models.PostCols.AuthorID.Eq(user.ID)).
    Where(models.PostCols.Title.Like("%go%")).
    With(models.PostRels.Author, models.PostRels.Comments). // eager load, no N+1
    OrderBy(models.PostCols.CreatedAt.Desc()).
    Paginate(page, 20)
```

### 10.2 Capabilities

| Capability | Design | Status |
|---|---|---|
| CRUD | `db.Create`, `db.Update`, `db.Save`, `db.Delete`, `db.Find[T]`; `Get`, `First`, `Count`, `Exists`, streaming `All()` (`iter.Seq2`) | F7 |
| Timestamps | Set automatically (UTC, µs) when `db.Timestamps`/`db.Model` is embedded, including mass updates | F7 |
| Soft deletes | Default scope; `WithTrashed()`, `OnlyTrashed()`, `Restore`, `ForceDelete` | F7 |
| Scopes | Plain functions: `func(q *db.Q[Post]) *db.Q[Post]`, applied with `.Scope(published)` | F7 |
| Conditions | Typed columns (`Eq`, `In`, `Between`, `Like`, `IsNull`…), `And`/`Or`/`Not`, `db.SQL` fragments; `Eq(nil)` is `IS NULL` | F7 |
| Relations | has-one, has-many, belongs-to, many-to-many (pivot) declared with `rel` tags (D83); loaded **explicitly** with `With(...)`, `db.Load` or `db.LoadMany`, one query per relation (D84), nested and constrained through typed handles (D85); `WhereHas`/`WhereDoesntHave` (D86); `Attach`/`Detach`/`DetachAll`/`Sync` for pivots (D87) | v0.1.1 (F13) |
| Lazy loading | **Not supported by design.** Go has no property-access hooks, and hidden queries are the N+1 bug | — |
| Hooks | Opt-in interfaces on the pointer type: `BeforeSave`, `BeforeCreate`, `AfterCreate`, `BeforeUpdate`, `AfterUpdate`, `AfterSave`, `BeforeDelete`, `AfterDelete`. Not run by mass writes | F7 |
| Transactions | `db.Tx(ctx, fn)`: the transaction travels in the context, so nested calls join it; nested `Tx` uses savepoints; `db.AfterCommit`; `ForUpdate`/`ForShare` | F7 |
| Pagination | Offset (`Paginate`, JSON `data`, `current_page`…) and cursor (`CursorPaginate`, keyset with next/prev cursors) | F7 |
| Aggregates | `db.Sum`, `Avg`, `Min`, `Max`, `Pluck`; `GroupBy`, `Having`, `db.Select[R]` for grouped rows | F7 |
| Raw SQL | `db.Raw[T]`, `db.RawFirst[T]`, `db.Exec`; `?` everywhere (rebound per dialect, `??` escapes), `:name` with `db.Named` | F7 |
| Upserts, bulk insert | `db.Upsert` (`ON CONFLICT` / `ON DUPLICATE KEY`), `db.CreateMany` in batches; generated keys set where `RETURNING` exists | F7 |
| Validation | `unique` and `exists` rules registered by importing `db` | F7 |
| Mass writes | `q.Update(col.Set(v))`, `q.Delete()`; refuse `Join`/`OrderBy`/`Limit` (D49) | F7 |

### 10.3 Dialects, drivers & connections

- Built on `database/sql`. A **dialect** (in core `db`) handles
  placeholders, quoting, `RETURNING` vs `LastInsertId`, upsert syntax,
  `LIMIT` forms, row locks and argument conversion. **Driver modules**
  (`drivers/postgres` with pgx, `drivers/mysql` with go-sql-driver,
  `drivers/sqlite` with modernc.org/sqlite) pair a dialect with a
  `database/sql` driver and build connection strings (D40). The
  `db/dbtest` conformance suite runs against each in CI.
- The default dev driver is SQLite in **pure Go** (modernc.org/sqlite, D10,
  D38): WAL, busy timeout, foreign keys, immediate transactions.
- **The connection travels in the context** (D39): `db.Connect(ctx, app,
  drivers...)` reads `DB_*`, picks the driver named by `DB_DRIVER`,
  pings when the app boots (fail fast; `help` needs no database, D73),
  adds the DB to every context the app creates
  (`App.AddContextValue`), provides `*db.DB`, and closes it at shutdown.
  Extra connections: `db.LoadConfig(src, "PREFIX_")` + `db.Open` +
  `db.WithDB(ctx, d)`. Read/write splitting stays in the backlog.
- Queries are **immutable** builders (D41) and **times are UTC** on write
  and read (D43). NULL into a non-pointer field is an error (D44).
- Query log at debug level in development (`DB_LOG_QUERIES`), slow-query
  warnings everywhere (`DB_SLOW_QUERY`). Relations can't cause hidden
  N+1 queries (no lazy loading); hand-written ones are detected (B13,
  D142–D144): `db.Connect` tracks every operation (§4) when
  `DB_REPEATED_QUERIES` is set (default 5 in development and testing, off
  elsewhere), counts each query's SQL text in the operation, and when it
  ends logs a warning for each one run at least that many times, with
  the first frame of app code that ran it; `anetostest` records them
  (`app.AssertNoRepeatedQueries()`).

### 10.4 Build vs. buy

We build our own thin layer (decision D5) because relations, eager loading,
typed columns, soft deletes and pagination have to feel like one designed
thing, and existing Go ORMs each force trade-offs (GORM's heavy runtime
reflection, `sqlc`'s SQL-first model, `ent`'s schema DSL). **Fallback:** if
the layer stalls badly, an adapter over Bun behind the same public API. The
public API is kept deliberately small to make that possible. F7 landed
without needing it.

### 10.5 Search (v0.3: S1 and S2 done)

Full-text search is part of the data layer, not an add-on: a blog gets a
ranked search box from one migration line and one query method, on every
supported database (D154). Vector search (S2) is on the same query
builder, over a companion table of chunks, and the two combine into
hybrid search (D159, D161); package `ai` fills the chunks and gives
agents the search as a tool (§14.4).

```go
// illustrative
s.CreateEmbeddings("articles", 1536) // articles_embeddings: a row per chunk
articles, _ := ai.EmbeddingsFor(app, ai.EmbeddingsConfig[Article]{Text: articleText, Dimensions: 1536})
articles.Sync(ctx, article)                          // a queue job after the commit
found, _ := articles.Search(ctx, "how much is the team plan", 5) // hybrid: meaning and words
db.Query[Article](ctx).Where(published).Hybrid(q, model, v).Limit(10).Get() // the query builder's own
```

```go
// illustrative
s.Alter("posts", func(t *migrate.Table) {
    t.SearchIndex("title", "body") // most important first: weighs more
})
posts, err := db.Query[Post](ctx).Where(published).Search(q).Paginate(page, 20) // best first
```

The migration is the one declaration (D162): models carry no search tags,
and the query side needs only the table and the settings, because each
database's objects follow fixed names.

| | PostgreSQL | SQLite | MySQL / MariaDB |
|---|---|---|---|
| Index | generated `search_vector` (`tsvector`, columns weighted A–D) + GIN | `<table>_search` FTS5 table (external content, rowid) kept in sync by triggers, column weights as its `rank` | generated `search_text` (`LONGTEXT`) + `FULLTEXT` |
| Match | `@@ to_tsquery(language, 'w1':* & 'w2':*)` | a join on `MATCH '"w1"* "w2"*'` | `MATCH … AGAINST ('+w1* +w2*' IN BOOLEAN MODE)`; words it doesn't index are optional (`w*`), or all required when no other word remains |
| Default ranking | `ts_rank_cd` (no corpus statistics) | `bm25()` | InnoDB's relevance (TF-IDF style), no column weights |
| BM25 (`DB_SEARCH_RANKING=bm25`) | PostgreSQL 17+ with pg_textsearch: generated `search_text` + `bm25` index, `COALESCE(<@>, 0)` ranks first (wrapped so the planner never scans the bm25 index, which returns only whole-word matches), `ts_rank_cd` breaks ties (prefix-only matches score 0 in BM25) | built in | refused |
| `DB_SEARCH_LANGUAGE` | `simple`, `english`, any text search configuration (checked in `pg_ts_config`) | `simple`, `english` (porter) | `simple` |
| Vectors (S2) | pgvector: `vector(n)`, `<=>` (cosine), an HNSW index (`vector_cosine_ops`) up to 2000 dimensions; the migration creates the extension | `BLOB` of little-endian float32s, compared by a deterministic Go function the driver registers (`anetos_vec_distance_cosine`): every chunk is scanned (the pure-Go driver can't load `sqlite-vec`) | MariaDB 11.7+: `VECTOR(n)`, `VEC_DISTANCE_COSINE`, `VECTOR INDEX … DISTANCE=cosine`; vectors sent as text through `VEC_FromText(?)`; no foreign key, chunks deleted by a trigger (D183). Refused on MySQL Community (`DISTANCE()` is HeatWave-only) |

- **Words** (D160): text becomes at most 32 lower-case words of letters,
  digits and combining marks (so Bangla and Hindi words stay whole); every
  word must match, as a prefix (on MySQL, words its index skips are
  optional next to indexed ones). That recovers most of what stemming gives,
  the same way on every database, with `simple` as the default.
- **Capabilities, checked at boot** (D153): each dialect's capabilities
  (`db.Capability`: `FullText`, `BM25`, `VectorSearch`) are probed on
  the server where they depend on it (version, extensions);
  features declare needs with `d.Require`. `db.Connect` runs `d.Check` at
  boot: the `SEARCH_*` settings, the requirements, and the
  `search_indexes` records against the settings. Any mismatch stops the
  app with the setting, the database and the way out; only the last check
  is skipped for commands that change the schema
  (`cmd.Command.ChangesSchema`: `migrate…`, `search:reindex`), which is
  how a mismatch gets fixed. Migrations check the settings before
  building an index; `anetos new` writes settings its database supports.
- **One API, documented differences:** stemming, stop words (dropped by
  PostgreSQL languages other than `simple`; not indexed by MySQL), short
  words (MySQL skips words under three characters; they and its stop
  words only match longer words they start), accent folding (SQLite and
  MySQL's default collation fold, PostgreSQL doesn't) and scores differ
  by database; scores are never compared across databases. MySQL's
  full-text index sees only committed rows, so search tests there run
  without the test's transaction.
- **Query shapes:** `Count`, `Exists` and count subqueries drop the
  ordering; `Distinct` and `GroupBy` queries search without the relevance
  order (their rows aren't the rows it scores, and PostgreSQL and MySQL
  refuse an ORDER BY outside a DISTINCT select list); `CursorPaginate`,
  `Update` and `Delete` refuse `Search`.
- **Schema safety:** `Alter` refuses to drop or rename an indexed column
  unless the same `Alter` drops the index; `Rename` refuses an indexed
  table; `search:reindex` checks every indexed column exists before it
  drops anything (MySQL's DDL isn't transactional). Index object names
  are shortened like other index names, by one shared function, so
  queries name the BM25 index the way migrations created it.
- **Ranking** (D155): `DB_SEARCH_RANKING=default` uses each database's best
  built-in ranking; `bm25` is a requirement checked at boot.
- **Vectors** (D159, D182): `q.Similar(embeddingModel, v)` joins a derived table of
  the 200 chunks of `model` nearest `v` (`ORDER BY distance LIMIT 200`,
  the shape vector indexes serve), grouped per record by its nearest
  chunk; the records' own conditions, scopes and soft deletes apply, and
  `Count` and `Paginate` work. Writes and `CursorPaginate` refuse it.
  Vectors of another size are an error on every database (pgvector and
  the SQLite function fail; on MariaDB, whose distance is NULL, the
  table's size is read from `information_schema` and checked first).
- **Hybrid** (D159): `q.Hybrid(text, embeddingModel, v)` ranks the 200 nearest
  records and the 200 best full-text matches with `ROW_NUMBER()`, and
  orders by the sum of `1/(60 + rank)` over both lists (reciprocal rank
  fusion, which needs no score normalization). Text without words is
  `Similar`. `Search`, `Similar` and `Hybrid` replace each other.
- **Embeddings** (S2, D161): a companion table per searchable model,
  `<table>_embeddings` (`CreateEmbeddings`): one row per chunk with its
  text, SHA-256, model name and vector, unique by record and position,
  deleted with the record. Package `ai` fills it (D181); `db.Chunks`,
  `db.ReplaceChunks` and `db.NearestChunks` are the primitives.
- **Scale:** database search serves most apps; search engines
  (Meilisearch, Typesense, OpenSearch) can later sit behind the same
  `Search` API as drivers (backlog).

### 10.6 Times and dates (v0.3: I1a done)

The rule is **UTC in storage, the user's time zone on display**, and the
framework enforces the first half so an app can't drift into local time
by forgetting a setting at the start. D43 already converts every time
argument to UTC (query builder, `db.Create`, raw SQL), opens PostgreSQL
and MySQL sessions in UTC and reads times back in UTC. I1a closes the
remaining gaps (D186–D188):

- **The session's time zone is checked at boot.** `DB.Check` asks the
  server (PostgreSQL `SHOW TimeZone`; MySQL `@@session.time_zone`, and
  `@@system_time_zone` when that is `SYSTEM`) and stops the app unless it
  is UTC. The drivers open sessions with `timezone=UTC`/`time_zone='+00:00'`,
  which win over server and role defaults, so a zone can only come from
  `DB_URL`, and the message says so. `DB_ALLOW_LOCAL_TIMEZONE=true`
  is the explicit way out, for a legacy database. SQLite has no session
  zone; its `CURRENT_TIMESTAMP` is UTC.
- **`anetos.Date` is a calendar date** (year, month, day) without a time
  or a zone, for `DATE` columns, `<input type="date">` and JSON
  (`"2026-10-03"`). A `time.Time` at midnight in Dhaka is 18:00 the day
  before in UTC, so a date kept in a `time.Time` changes day when it is
  stored; a `Date` can't. It is written as `YYYY-MM-DD` text and read from
  text or from a time (the day in that time's own zone). The date rules
  (`after`, `before`…) compare dates, with `now` meaning today in the
  app's zone. It is in the root package because `validate`, `db`, `web`
  and `i18n` all need it and `db` imports `validate`.
- **`APP_TIMEZONE` (default `UTC`) is the app's zone** and the process's
  local zone (`time.Local`), so `time.Now`, logs and formatting agree on
  a laptop in Dhaka and a server in UTC; `TZ` is ignored. It is a
  process-wide setting, written only while nothing else can read it: the
  root package's `init` sets it from `APP_TIMEZONE` in the environment
  (UTC when unset), in every binary that imports Anetos, and the first app
  `New` creates sets it again if its configuration (a `.env` file) names
  another zone, except in a test binary (`testing.Testing()`), where tests
  create apps while others run. Later apps don't change it. `anetos.Now`
  returns times in the app's zone either way, `SCHEDULE_TIMEZONE` defaults
  to it, and `i18n` shows times in it when the user has no zone of
  their own (§14.5). The
  core embeds the time zone database (`time/tzdata`, about 450 KB), so
  zones load in minimal containers.

### 10.7 Audit log & soft deletes (v0.3: AU1)

Sites that must answer "who changed this, and when?" (data governance,
health and finance rules) get an audit log built in, off until an app
turns it on for the models it names. It records who created, changed
(which fields, from what to what), deleted, restored and permanently
deleted each row, and the app's own events ("invoice.exported"). Its
guarantee is the reason for its shape: **an entry is written in the
transaction of the change it describes**, so a committed change always
has its entry and a rolled-back one never does (D202).

**Watched writes, in the data layer.** `db` doesn't know about auditing;
it lets a package watch the writes to a table (`DB.Watch(table, w,
db.WatchBulkValues(n))`, D203). For a watched table, every write the `db` package
makes runs in a transaction (a savepoint inside one already open, so
model hooks run inside it too), and:

| Write | What the watcher gets |
|---|---|
| `Create` | the new row's values |
| `Update` | the row's values before (read `FOR UPDATE` in the transaction, just before the write) and after; the watcher decides what changed |
| `Delete` (soft) / `Restore` | the key |
| `Delete` without `SoftDeletes`, `ForceDelete` | the values the row had |
| `CreateMany`, `Upsert`, and `Update`/`Delete`/`ForceDelete`/`Restore` on a query | one bulk write: the condition, the assignments, every affected row's key, and the values before (and, for upserts and creates, after) of up to `db.WatchBulkValues(n)` rows |

A bulk write on a watched table first selects the matching rows' keys
(and values) `FOR UPDATE`, then writes in chunks of 1,000 keys, each
`WHERE <the condition> AND key IN (…)`, and fails, rolling back, if a
chunk changes fewer rows than it selected: what is logged is exactly what
was written (D204). `CreateMany` on MySQL, which can't report the keys of
a multi-row insert, inserts a watched table's rows one by one. A watched
`Upsert` reads the conflicting rows `FOR UPDATE`, upserts, reads the rows
back and tells created from updated by primary key; a conflict value
that is NULL or a zero generated key (which never conflicts) is refused.
An update's values after are those before with the columns `Update`
wrote, so readonly columns and `deleted_at` are never reported changed. Raw SQL
(`db.Exec`), pivot writes (`Attach`, `Sync`) and the database's own
cascades aren't seen; the documentation says so.

**Package `audit`** (core module; opt-in):

```go
// illustrative
trail, err := audit.New(app)                       // after db.Connect
err = audit.Track[models.Post](trail, audit.Redact("ssn"), audit.Except("view_count"))
err = audit.Record(ctx, "invoice.exported", subject, map[string]any{"format": "pdf"})
events, next, err := audit.History(ctx, audit.Subject{Type: "posts", ID: "42"}, 50, "")
```

- **Tables** (`audit.Migrations`): `audit_log`, one entry per single-row
  write or recorded event; `audit_bulk`, one entry per bulk write;
  `audit_bulk_items`, one slim row (`bulk_id`, subject type and key) per
  row a bulk write touched, so "who deleted post 42?" is an indexed
  lookup on every database (D205). A record's history merges its own
  entries with the bulk writes that touched it.
- **An entry** holds when; the actor (type and ID: `user:42`, `system`,
  or one the app names: `service:stripe`); the action (`created`,
  `updated`, `deleted` = soft-deleted, `restored`, `force_deleted` = gone
  from the database, `upserted`, or the app's own); the subject (the
  table and key, as text); the changes (`{"old": {"title": "Old"}, "new": {"title":
  "New"}}`: creates keep the new values, permanent deletes the old ones;
  an update that changes nothing but timestamps, or only columns left
  out with `Except`, is not logged); what did it (the
  operation: request, job, listener, task, or the command) and the
  request ID; and the client's IP if `AUDIT_IP` asks (`none`, the
  default, `masked`, `full`): an IP address is personal data (D206).
- **A bulk entry** holds the same, the condition (SQL and arguments), the
  assignments, the row count, and the rows' values before (and after) up
  to `AUDIT_BULK_MAX_VALUES` rows (default 10,000), with a flag saying
  whether it kept them all. Keys are always kept (D205).
- **The actor** is, in order: one set with `audit.WithActor`; the logged-in
  user (`auth.CurrentID`, which `auth.WithUser` sets in jobs); for a queue job
  or async event listener, the actor of the work that dispatched it,
  carried with it (kernel carriers, D207); otherwise `system`. An error
  loading the user fails the write: the log doesn't guess.
- **Fields:** `Except` leaves columns out entirely; `Redact` records that
  they changed, not their values. Columns whose names contain `password`,
  `secret` or `token` are redacted unless `Reveal` says otherwise.
- **Retention and erasure:** `AUDIT_RETENTION_DAYS` (default 0: forever)
  and `audit:prune` (or `audit.Prune` in a scheduled task) delete older
  entries in batches, recording that they did; `audit:anonymize <type>
  <id>` (`audit.Anonymize`) replaces an actor with a placeholder and drops
  its IP addresses, for erasure requests, and records that too.

**Soft deletes.** Models embedding `db.SoftDeletes` have had soft deletes
since v0.1 (§10.2). AU1 adds two things the audit log and the admin
(AD1) need:

- **Unique indexes over live rows:** `t.UniqueWithoutTrashed(cols…)` creates a
  unique index `WHERE deleted_at IS NULL` on PostgreSQL and SQLite, so a
  soft-deleted user doesn't keep their email from a new sign-up; MySQL
  and MariaDB have no partial indexes, and the migration fails there with
  the reason. The validation rule `unique_without_trashed` checks the same (D208).
- **Pruning:** `db.Prunable[T](app, after)` registers a model whose
  rows soft-deleted longer than `after` ago are permanently deleted by
  `db:prune-trashed` (or `db.PruneAllTrashed` in a scheduled task), 1,000
  rows per transaction; on a tracked model each batch is a logged bulk
  `force_deleted` (D209).

Soft deletes don't cascade to related rows (backlog).

---

## 11. Migrations, seeders & factories

Package `db/migrate` (F8).

```go
// database/migrations/2026_10_01_120000_create_posts.go (illustrative)
func init() { All.Add("2026_10_01_120000_create_posts", createPosts{}) }

type createPosts struct{}

func (createPosts) Up(s *migrate.Schema) error {
    return s.Create("posts", func(t *migrate.Table) {
        t.ID()
        t.String("title", 200)
        t.Text("body")
        t.ForeignID("author_id").Constrained().CascadeOnDelete()
        t.Timestamps()
        t.SoftDeletes()
        t.Index("author_id", "created_at")
    })
}

func (createPosts) Down(s *migrate.Schema) error { return s.Drop("posts") }
```

- **Sets, not a global registry** (D51): migrations are added to a
  `migrate.Set` owned by the app (`All = migrate.NewSet("app")`) or by a
  plugin (its own set, named after it). IDs are explicit strings starting
  with a timestamp; all sets run in ID order. `set.AddFS` adds embedded
  `ID.up.sql`/`ID.down.sql` files.
- **Compiled into the binary:** a deploy ships exactly the migrations its
  code expects.
- **Schema builder:** portable column types, modifiers, indexes and
  foreign keys named `<table>_<columns>_<kind>` (`posts_slug_unique`), `Alter` with `Change`, and raw SQL
  via `s.Exec` (split into statements) and `s.Dialect()`. `t.ID()`,
  `t.Timestamps()` and `t.SoftDeletes()` match `db.Model`,
  `db.Timestamps` and `db.SoftDeletes`; timestamps default to the current
  time so SQL inserts get them too. Operations SQLite can't do are
  errors, not silent no-ops. On MySQL and MariaDB the tables it creates
  are utf8mb4 whatever the database's default; the doctor warns about
  text columns in other character sets (D254).
- **Runner:** records applied migrations with their source and **batch**
  in the `migrations` table. `Up` applies pending ones as one batch,
  `Rollback(n)` undoes the last n batches, `Reset`, `Status` (applied,
  pending, missing), `Fresh` (drop every table; development and testing
  only, D53), `Seed`. Each migration runs in its own transaction on
  PostgreSQL and SQLite (MySQL commits DDL immediately); `WithoutTransaction`
  opts out. A PostgreSQL advisory lock or MySQL named lock serializes
  concurrent runs (D52).
- **Commands:** `migrate [--seed]`, `migrate:rollback --step`,
  `migrate:reset`, `migrate:fresh --seed`, `migrate:status`,
  `db:seed --seeder`, registered on the app binary by `migrate.New`
  (F11). Rollback, reset, `db:seed` and `migrate --seed` need `--force` in
  production (any `APP_ENV` but development, testing and staging);
  `migrate:fresh` runs only in development and testing.
- **Seeders** are named functions run in order, each in a transaction.
  **Factories** (`db/factory`, F12) make valid model values for tests and
  seeders: `factory.New(func(n int) Post {…})` with a sequence number,
  `With(func(*Post))` for states (a new factory each time), `Make`,
  `Create(ctx)` through `db.Create` (D77).

---

## 12. Views & frontend

### 12.1 Server-rendered (default, v0.1)

Implemented in F10 (packages `view`, `session`, `encryption`; helpers in
`web`).

- **templ** for all HTML: compiled, type-checked, component-based. Apps add
  it as a Go tool; `anetos dev` (F11) will run `templ generate` on change.
- **`view.Component`** (D63) is `Render(ctx, io.Writer) error`, which templ
  components already implement, so the core doesn't depend on templ and
  other engines plug in (`view.Template` adapts `html/template`).
  `c.Render(status, comp)` renders into a pooled buffer with the `*web.Ctx`
  as context (a render error becomes an error page) and `web.Render` is the
  responder. Layouts are templ components with `{ children... }`.
- **View helpers** read the request context: `web.URL(ctx, name, args...)`
  (route paths, `(string, error)`, which templ accepts),
  `view.CSRFField`, `view.CSRFToken`, `view.MethodField`, `view.Errors`,
  `view.Old`, `view.Flash`. Auth user and pagination links come with auth
  (v0.2) and later.
- **Assets** (D66): `view.NewAssets(prefix, fsys...)` hashes files once at
  startup; `assets.URL(name)` adds `?v=<hash>`, and requests with the current
  hash are cacheable for a year. The app declares its `*view.Assets` and
  templates use it directly (no context lookup). Text files of 1 KiB or
  more are gzipped once, the first time they're requested, and served
  gzipped to clients that accept it (D300).
- **The web root** (D313): a project's `public/` folder is served at
  `/` by `web.Router.Static(prefix, fsys)`, for GET and HEAD requests no
  route matches (a path with routes for other methods stays 405), with
  the app's error pages for a missing file; it never serves directories,
  `.go` files, or hidden files other than `.well-known/`. `public/static/`
  stays the hashed `/assets/`.
- **htmx** 2.0.11 is bundled (`view/htmx`, 0BSD) and served through
  `view.NewAssets(…, htmx.FS)`, with its server-sent events extension
  (`htmx-ext-sse.min.js` 2.2.4, 0BSD, A3). `c.IsHTMX()` (adds `Vary: HX-Request`) and
  `c.HTMX()` support partial rendering; the layout passes the CSRF token in
  `hx-headers`.
- **Sessions** (D64): the whole session is an encrypted cookie (AES-256-GCM
  with a per-message HKDF key from `APP_KEY`, authenticated with the cookie
  name), holding values, flash data, the CSRF token, and flashed errors and
  input. Idle (`SESSION_TTL`) and absolute (`SESSION_MAX_TTL`,
  7 days, restarted by `Regenerate` and `Invalidate`) expiry are enforced from timestamps
  inside the cookie, since a cookie session can't be revoked on the server.
  A Secure cookie is named `__Host-…`. No cookie is set until something is
  stored; unchanged sessions are rewritten at most every tenth of
  `SESSION_TTL` (at least a minute apart); responses of requests with a session get
  `Cache-Control: private` and `Vary: Cookie`. About 4 KB: oversized old
  input is dropped first, then the save is skipped and logged.
- **Server-side sessions** (B2, D93): `SESSION_DRIVER=database` (table from
  `session.Migrations`) or `redis` (`drivers/redis`) keeps the session
  payload, encrypted with `APP_KEY` and without the ID, in a `cache.Store`
  under `SESSION_PREFIX` (default `APP_NAME:session:`) plus the SHA-256 of
  the session ID, for `SESSION_TTL`; the cookie holds only the
  encrypted ID. The idle and absolute checks still use the payload's
  timestamps. An existing session is saved with `Replace`, so one ended
  meanwhile stays ended; a new or regenerated one with `Set`, after which
  the old entry is deleted, so `Regenerate` and `Invalidate` revoke every
  copy of the cookie (a late request whose `Replace` fails leaves the
  cookie alone). Entries are encrypted with the key in the context, so a
  value copied to another key doesn't load. Failed-form input over 64 KB is dropped; sessions
  over 1 MB aren't saved. A store read failure answers 503 through the
  router's error handler (via `internal/httperr`, which `web` wires up); a
  write failure is logged. Concurrent requests of one session are
  last-write-wins.
- **CSRF** (D65): `web.CSRF` combines Go's `http.CrossOriginProtection`
  (Sec-Fetch-Site / Origin) with a session token (masked per render against
  BREACH) from `_token` or `X-CSRF-Token`; 403 on failure.
  `web.MethodOverride` routes `_method` posts as PUT/PATCH/DELETE, reading
  URL-encoded bodies (restored for handlers) or the query string, never
  multipart bodies.
- **Redirect back** goes to the same-origin `Referer` (else `/`); the
  session doesn't track pages. htmx requests get the 422 unless boosted.

### 12.2 API stack, design kits and SPA-style (v0.4–v0.6, D243)

- **API stack (v0.4)**: `anetos new --stack=api` (AP1, below),
  `make:auth` and `make:crud` writing JSON endpoints in such a project
  (AP2, AP3), and an OpenAPI 3.1 spec generated from the routes and the
  typed handlers (inputs from their tags, responses declared), checked
  in CI (AP4, below).
- **Design kits (v0.5, D244)**: the generators' pages call a small
  `views/ui` package the app owns; each kit (the starter theme, Pico,
  Bootstrap, Bulma, Tailwind through its standalone CLI) is a stylesheet
  plus its `views/ui`, chosen at `anetos new --css=…` and switched with
  `anetos css:use`.

**UI components (K1, D292–D297).** A web project's `views/ui` package
(templ, written by `anetos new`, the app's own) holds every bit of
markup a design kit decides; the layout and the pages call it and use
plain HTML elements, never `class=`:

- **The components:** the shell (`Head`, `Header`, `Nav`, `NavLink`,
  `NavEnd`, `NavItem` (K2), `Main`, `Footer`, `Flash`), page structure (`PageHeader`,
  `Narrow`, `Stack`, `Cluster`, `Card`, `CardHeader`, `AuthCard`,
  `Empty`, `Note`, `SROnly`), forms (`Form`, `InlineForm`, `Field`,
  `Input`, `Textarea`, `Select`, `Checkbox`, `FieldError`, `Actions`,
  `Button`, `LinkButton`, `PostButton`) and data (`Table`,
  `ActionsCell`, `Details`, `Detail`, `Multiline`, `Badge`,
  `Pagination`). A button's `Variant` (`Primary`, `Secondary`,
  `Danger`, `Ghost`) and optional `Size`s (`Small`, `FullWidth`), and a badge's or message's `Tone`
  (`Neutral`, `Success`, `Warning`, `Error`, `Info`) are typed
  constants; controls take `templ.Attributes` for the rest. Forms add
  the CSRF token and the method override; fields show their messages
  and mark controls invalid from `view.Errors`. `ui.PagesOf` makes a
  `db.Page`'s links.
- **Kits:** `templates/kits/common` (the types and helpers every kit
  shares) plus `templates/kits/<kit>` (the components' markup and
  `public/static/app.css`). `anetos` is the starter theme; `none`
  writes plain HTML without classes and an almost empty stylesheet.
  Every kit has the same components and signatures, so the pages build
  with any (a test builds a `none` project with `make:crud` and
  `make:auth`). v0.5's other kits (K2, K3) and `css:use` (K4) add to
  this.
- **CSS frameworks' kits (K2, D298–D300):** `pico` (2.1.1), `bootstrap`
  (5.3.8) and `bulma` (1.0.4) write their framework's markup, and its
  files as released (`scaffold.KitVersions`, fetched by
  `scripts/update-kits.sh`, checked by a test) with its license into
  `public/static/`, beside an `app.css` for what the framework has no
  style of; Bootstrap and Bulma add a small script (dark mode, the menu
  button). A kit's `classes.go` maps variants, sizes and tones to its classes.
  `NavItem` wraps a header entry that isn't a link as each kit's menus
  need. A test builds a project's pages against each kit's
  `views/ui`.
- **The tailwind kit (K3, D301–D303):** `views/ui` with Tailwind CSS
  4.3.3's utility classes (`classes.go` holds the variants', sizes', tones' and
  controls'), `views/ui/tailwind.css` (the source: `@import
  "tailwindcss" source("..")`, the accent color in `@theme`, the pages'
  plain elements in `@layer base`) and `public/static/app.css`, compiled
  from it and committed. The kit carries that `app.css` prebuilt from
  its own components (a CI test compiles them and compares), so `anetos
  new` needs no Tailwind. Package `cli/internal/tailwind` downloads the
  standalone CLI for the platform from GitHub's releases, checks it
  against digests in its source, caches it under the user cache
  directory (`ANETOS_TAILWIND` overrides), and compiles: `anetos dev`
  before each build (offline it warns once and keeps `app.css`),
  `anetos build` (fails without it), `anetos css:build [--check]`. A
  project is Tailwind's when `views/ui/tailwind.css` exists.
- **Switching kits (K4, D304–D306):** `views/ui/css.json` (D313; the
  development builds' `kit.json` is still read) records a
  project's kit (name, framework version, the CLI's version, and the
  SHA-256 of every file the kit wrote), written by `anetos new` and by
  the generators' `WriteUI`. `anetos css:use <kit> [--force]`
  (`scaffold.UseKit`) writes the new kit's files, removes the old kit's
  files it lacks, rewrites the record, adds `nav.menu` to older locale
  files, runs `templ generate` (and `css:build` for Tailwind), and
  reports the app's own files in `views/ui` and the Dockerfile's cache
  line; it refuses, writing nothing, when a recorded file changed or a
  file in the way isn't the old kit's, unless `--force`. The same kit
  again updates its files.
- **Docs (K5, D307):** a guide per kit (`docs/site/guides/kit-*.md`)
  with screenshots of `make:crud`'s pages in a project with `make:auth`,
  in light and dark, WebP in `docs/site/images/kits/`, made by
  `scripts/kit-screenshots/run.sh` (Playwright). `make docs-check`
  (`internal/cmd/docnav`) checks that every image a page shows exists
  and has alt text, and that every image is shown.
- **Projects made before v0.5** (no `views/ui`): `make:crud` and
  `make:auth` write the kit their stylesheet looks like first, and say
  so; the layout is left as it is.
- **URLs as arguments:** `web.MustURL`, the single-value `web.URL`.
- The examples follow: `examples/tutorial` (generated, and the
  reader's pages), `examples/tracker`, which adds its own components to
  its `views/ui`.

**The API project (AP1, D259–D262).** `anetos new <dir> --stack=api`
writes an app that serves JSON only:

- **What it leaves out:** views, templ, htmx, `public/`, the starter
  theme, sessions (and their table), CSRF and the `_method` override.
  `--css` is refused with it. Everything else is the web stack's: the
  database, migrations, cache, queue and workers, events, mail, storage,
  the scheduler, translations, plugins, the health routes, `doctor`,
  `anetos build`, the `Dockerfile`, the systemd unit and the production
  settings.
- **`routes/api.go`**: `Register(r)` puts `web.JSONErrors` on every
  request (`UseGlobal`, so unmatched URLs answer JSON too) and routes
  the group `api := r.Group("/api/v1").As("api.")`, versioned by path:
  a v2 is a second group, the first kept as long as clients need it. Its
  one route, `GET /api/v1` (`handlers.Welcome`), is a typed handler
  (`web.H`) answering a struct of its own (`{"name", "message"}`, the
  message from the catalog in the request's language), the shape later
  generators follow (AP3: an output struct per resource, never the
  model as is) and that AP4's spec can describe from the types.
- **Errors**: RFC 9457 problem details for every error, whatever the
  client's `Accept` (D261), titles and validation messages in the
  request's language (`Accept-Language`).
- **CORS**: `HTTP_CORS_ORIGINS` (and the other `HTTP_CORS_*` settings of
  F5) in `.env`, `.env.example` and `deploy/production.env.example`,
  empty: browsers on other origins are refused until the developer lists
  theirs. Token auth (AP2) sends no cookies, so `HTTP_CORS_CREDENTIALS`
  stays off.
- **Tests**: `main_test.go` calls `GET /api/v1` and checks its JSON, and
  a missing URL's problem details.

**API accounts (AP2, D263–D268).** `make:auth` in an API project writes
accounts whose login is an API token: no sessions, cookies or CSRF.

- **Endpoints** (`routes/auth.go`, in the `api` group, `/api/v1`):
  guests `POST /register` (201: a token and the user), `POST /login`
  (a token and the user; or, for a user with two-factor authentication,
  `{"two_factor": true, "challenge": …}`), `POST /login/two-factor`
  (the challenge and a code: a token), `POST /forgot-password`,
  `POST /reset-password`, `POST /verify-email` (the token of an emailed
  link); with a token, `GET /me`, `POST /logout` (revokes the token),
  `POST /email/verification-notification`, `PUT /password`,
  `GET`/`POST /tokens`, `DELETE /tokens/{id}`, and `GET /two-factor`,
  `POST /two-factor`, `/two-factor/confirm`, `/two-factor/recovery-codes`
  and `/two-factor/disable`. Actions without content answer 204; the
  others answer output structs (`UserResponse`, `LoginResponse`,
  `TokenResponse`…), never the model (D263). Registration and token
  creation answer `web.Created(…)` and actions a nil `web.Responder`
  (204) were settled by D269 with AP3: typed results (`LoginResponse`,
  `NewTokenResponse`, `web.Empty`) and `Route.Status(201)` on the
  routes that create. The login's two shapes (a token, or a challenge)
  are one struct with optional members.
- **Tokens:** a login's token has every ability (`*`), is named after
  the client's `device_name` (default "API"), and expires in 30 days;
  `POST /tokens` names its abilities (default `*`) and lasts 90 days.
  `POST /logout` revokes the request's token; a new password revokes
  every other token of the user, keeping the request's (D265).
- **The password again** (the web pages' `RequireConfirmed`): creating
  a token, starting or turning off two-factor authentication and new recovery
  codes take the current password in the request, checked with
  `ConfirmPassword`'s budget (`AUTH_THROTTLE` a minute, 50 wrong a day);
  confirming a started setup takes its code, and revokes the user's
  other tokens, as the pages log out other sessions (D265).
- **Two-factor authentication at login** without a session: `AttemptCredentials`
  checks the password as `Attempt` does (its throttling and timing) but
  logs no one in; with two-factor authentication on it fails with a
  `*TwoFactorChallenge` (an `ErrTwoFactorRequired`) whose `Token` the
  client gets: encrypted, naming the user, a fingerprint of the password
  hash and session key, 10 minutes; `AttemptTwoFactorChallenge` checks
  it and the code under `AttemptTwoFactor`'s lock and limits (D264).
- **Emails** link to the client app: `AUTH_CLIENT_URL` (the address of
  the app the users see; `http://localhost:5173` in a new `.env`; the
  generated `setupAuth` refuses to boot without it in production and
  staging) plus
  `/verify-email?token=…` or `/reset-password?token=…`, built by
  `Auth.ClientLink`; the client posts the token back. The bodies are
  `html/template` files of the app (`app/mailers/auth.html`, through
  `view.Template`), so the API project stays without templ (D266).
- **Throttling** as the pages': registration 10 a minute per client
  address, reset requests 5 a minute per client address and 3 links an
  hour per email address, verification links 3 a minute per client
  address and 6 an hour per user, logins and codes in package `auth`;
  429s say when to try again (`Retry-After`).
- **Abilities:** the account's own routes (`/password`, `/tokens`,
  `/two-factor`) take a token with every ability (`*`, a login's); a
  token made for a program, with narrower ones, gets 403 there, so it
  can't make tokens, revoke the others or change how the account logs
  in (review48). `/me`, `/logout` and the verification link work with
  any token.
- **401s** of `Require` behind `TokenMiddleware` carry
  `WWW-Authenticate: Bearer`, as RFC 6750 asks, with or without a
  session (D267).
- **Not in AP2** (D268): login with Google and GitHub, changing the
  email address, deleting the account and the settings page's
  preferences. They are the web pages' or need a redirect flow; the
  generated code is the place to add them.

**JSON CRUD (AP3, D270–D273).** `make:crud <Model> <fields>` in an API
project writes the model and its migration (the web stack's), and
`app/handlers/<table>.go`, `routes/<table>.go` and `<table>_test.go`:

- **Endpoints** (in the `api` group, `/api/v1`; `Register` in
  `routes/api.go` gains `<Models>(api)`): `GET /<path>` (a page),
  `POST /<path>` (201, with `Location`), `GET`, `PUT` and `DELETE
  /<path>/{id}` (200, 200, 204). PUT replaces the whole row; no PATCH,
  whose partial updates need optional inputs the developer designs.
- **Shapes:** `<Model>Response`, an output struct (the ID, every field,
  `created_at`, `updated_at`), built by `<model>Response(row)`;
  optional dates are `null` when empty. `<Model>Input` binds the JSON
  body with the web form's validate rules (422 with the fields' errors;
  `unique` ignores the row being updated).
- **Lists:** `db.Page[<Model>Response]` (`data`, `current_page`,
  `per_page`, `total`, `last_page`) through the new `db.MapPage`;
  `?page=`, `?per_page=` (20 by default, at most 100), `?sort=` (a
  column: `id`, `created_at`, `updated_at` or a field other than text;
  `-` for descending; `-id` by default, then the ID for a stable order;
  other values are a 422), and an exact filter per field of type string,
  email, int, bool or date (`?status=open`; not text or float; an empty
  value doesn't filter). Fields named `page`, `per_page` or `sort` are
  refused. Where an optional date's `NULL` sorts is the database's
  (first ascending in SQLite and MySQL, last in PostgreSQL); the guide
  says so.
- **Access:** open, like the web stack's pages; the routes' comment says
  to call `<Models>(me)` from `routes/auth.go` for token-only access and
  `auth.TokenCan` for abilities.

**OpenAPI (AP4, D275–D280).** Package `web/openapi` writes an OpenAPI
3.1.0 document from `Router.Routes()`, when asked: nothing runs per
request.

- **What it describes (D275):** the typed routes (`web.H`, whose types
  D274 records) at or below `Config.Prefix` (`/api/v1`), each an
  operation: `operationId` the route's name (else the handler's,
  `Products.Index`, else method and path), `tags` the handler's receiver
  type (`RouteInfo.Handler`, the function's name recorded by `web.H`).
  Plain handlers, any-method routes and the document's own route are
  left out; the first two with a warning.
- **Schemas (D276):** as `encoding/json` reads and writes the types
  (field resolution shared with package `ai` through
  `internal/jsonfield`): named structs are components, recursion
  allowed; results list every field without `omitempty` as required,
  pointers nullable; inputs take what their `validate` rules can say
  (required, bounds, `in`, formats, `distinct`). A type used as a body
  and as a result has two components, the body's `…Input`; generic
  instances append their arguments' names (`PageProductResponse`); a
  name two packages share gets the package's first.
- **Operations (D277):** parameters from `path`, `query` and `header`
  fields (as `web.H` binds them), the other fields as a JSON body
  (multipart with files); the success response from the route's status
  (D269), none for `web.Empty` and 204; a `web.Responder` result is an
  unknown `2XX`, warned about. Errors are problem details: 400 when
  there are values to bind, 422 with rules or a `Validate` method, the
  middleware's statuses, and `default`; the common ones are
  `components/responses`.
- **Middleware (D278):** `web.Documented(h, web.MiddlewareDoc{Security,
  Scopes, Responses})` marks the handler a middleware returns; the
  router records the docs while composing each route's chain
  (`RouteInfo.Middleware`, outermost first). `auth.Require` documents a
  bearer token and 401, `TokenMiddleware` 401, `rbac.Require` 401 and
  403, `ratelimit.Middleware` 429; `auth.RequireAbilities` (AP5) the
  abilities as scopes. Scheme `bearer` is built in, others are
  `Config.SecuritySchemes`; when some operations need credentials, the
  others have `security: []`.
- **The file (D279):** `openapi.Register` adds the `openapi` command
  (`--check`, `--out`; it builds no app, so it needs no database) and
  serves the document at `Config.Path`. The document is committed
  (`openapi.json`) and byte-stable; `openapi.Check` in a test is the CI
  check. An API project has the config (`routes.OpenAPI`), the call,
  the file and the test; `anetos new`, `make:auth` and `make:crud` run
  `go run . openapi`. `examples/tracker` describes its API. `Check` also
  fails when a route under `Prefix` isn't a typed handler (D287).
- **Not in v0.4 (D280):** a page that renders the document, client
  generation.

**The API's docs and example (AP5, D281–D284).** Getting started has
an API path: create a project with `--stack=api`, `make:crud`'s
endpoints, the API's accounts, then "Tutorial: build an API", one page
that builds `examples/bookmarks`: `anetos new --stack=api`,
`make:auth`, `make:crud Bookmark …`, then bookmarks owned by their user
(a `user_id` column, queries scoped to it, another user's a 404), the
routes in `make:auth`'s `loggedIn` group, abilities per route with the new
`auth.RequireAbilities`, an action returning `web.Empty`, tests and
`openapi.json`. The tutorial quotes the example's regions; cli's
`TestAPITutorialProject` checks the example against the generators, as
`TestTutorialProject` does `examples/tutorial` (D281, D282). The
OpenAPI guide keeps the steps and the reference page the rules (D284).

**Composing stacks (D259).** `anetos new` builds a project from layers of
templates: `base` (every project: `go.mod`, `main.go`, settings,
migrations, models, factories, plugins, deploy files, README) and one
layer per stack (`web`: views, `public/`, `routes/web.go`, the home page
and its test; `api`: `routes/api.go`, the welcome handler and its test).
A stack is a list of layers; no two layers of a stack write the same
file (a test checks every stack), and the base's files that differ
between stacks do so through the template data (`.Web`, `.API`), not by
one layer overriding another. The design kits (v0.5) and front-end
stacks (v0.6) are further layers.

**The generators in an API project (D262).** A project is an API
project when it has `routes/api.go` and no `routes/web.go`.
`make:handler` writes a typed handler there (`web.H`, answering a
struct of its own), its comment routing it in `api`; `make:middleware`'s
comment routes it in `api` too; `make:auth` writes the API's accounts
(AP2, above) and `make:crud` its JSON endpoints (AP3); `make:admin`
refuses (the admin is HTML pages).

**Frontends, two ways (v0.6, D333–D337;
`docs/planning/v06-plan.md`).** Vue, React and Svelte work with Anetos in
two ways, and v0.6 builds both:

1. **The app as an API, with a separate frontend** (a Vite SPA, Next.js,
   Nuxt, SvelteKit, a mobile app). The API stack (v0.4) is the server;
   Anetos supplies what the integration needs: a first-party SPA in the browser
   logs in with an HttpOnly session cookie and CSRF by cookie and header,
   for origins listed in a setting, while mobile apps, third parties and
   other domains keep API tokens (D334); the frontend lives in the
   project (`frontend/`), proxied by Vite in development and optionally
   embedded and served by the binary with a fallback to `index.html`, or
   anywhere else (D335). v0.6 ships one complete example (React) and a
   guide; scaffolds per framework (`--frontend=`) follow in v0.7.
2. **A frontend tied to the Go app**, on the Inertia protocol (v3):
   routes, handlers, login, validation and redirects stay in Go, and the
   pages are components rendered by Inertia's own client adapters.
   `anetos new --stack=vue|react|svelte` writes such a project, with
   `make:auth`'s and `make:crud`'s pages for each framework. These pages
   use the web stack's sessions, not the JSON API.

Shared by both: **Vite** (in development its dev server beside the app;
in production the manifest read and hashed assets embedded in the
binary), and **TypeScript types generated in Go** from the schemas the
OpenAPI document uses, for API inputs and results and for Inertia page
props, with `--check` for CI (D336). The frontend stacks need Node (20
or later) and npm, which `anetos new` runs; an existing frontend's
lockfile (pnpm, yarn, bun) is respected; the web and API stacks stay
Node-free (D337). Each part is designed in its work package (V1 Vite,
V2 the Inertia adapter, TS1 the types, SP1 SPA login, SP2 serving an
SPA, V3 the stacks).

**Vite (V1, D341–D345).** A web project can have a frontend that Vite
builds:

- **The package** `view/vite` (core, no dependencies): `vite.New(app,
  public.Files)` reads `public/build/manifest.json` from the embedded web
  root at startup, joins the app's contexts (`vite.From`) and container,
  and adds a doctor check. `@vite.Tags("src/main.ts")` writes an entry's
  tags as Vite's backend integration guide says: the stylesheets of the
  entry and of the chunks it imports (recursively, each once), its
  `<script type="module">` (a stylesheet link for a CSS entry), then
  `modulepreload` links for the imported chunks; `vite.URL` gives a
  built file's URL by its source path. `vite.Handler()` serves the build
  under `/build/` (`vite.Base`): `assets/`' hashed files cached for a
  year, others `no-cache` with an ETag, text gzipped (with the code
  `view.Assets` uses, now shared in `internal/gzipfile`), the manifest
  and dot files not served (D341).
- **The manifest is `build/manifest.json`** (`build.manifest:
  'manifest.json'` in `vite.config`): Vite's default, `.vite/manifest.json`,
  is in a dot folder, which `//go:embed` leaves out (D341).
- **Development** (D343): `VITE_DEV_URL` makes the tags load Vite's
  `@vite/client` and the entries' sources from there (and React's
  refresh preamble with `vite.WithReactRefresh()`). `anetos dev`, in a
  web project with `frontend/package.json` (an API project's
  `frontend/` is an app of its own: dev, build and check leave it
  alone), installs the packages when `node_modules` is missing or older
  than `package.json` or the lockfile (updating the lockfile), runs
  `node frontend/node_modules/vite/bin/vite.js --host 127.0.0.1 --port
  <free> --strictPort --clearScreen false` before it serves (flags win
  over `vite.config`, so it needs no settings there; node itself, so
  stopping it stops Vite on Windows too), forwards `/build/` to it
  (WebSocket upgrades too, with Vite's host name), and gives the app
  `VITE_DEV_URL=/build/`: one origin for the page, its modules and the
  hot reload, whose client uses the page's port. Frontend changes don't
  rebuild the app.
- **Where the app is deployed** (APP_ENV production or staging),
  `vite.New` refuses `VITE_DEV_URL` and a missing manifest; elsewhere a
  missing manifest makes the tags an HTML comment (tests need no build),
  and doctor warns in development (D344).
- **The project** (D342, D345): `frontend/` holds `package.json` (Vite;
  TypeScript with its type check in the `build` script),
  `vite.config.ts` or `.js` (`base: '/build/'`, `outDir:
  '../public/build'`, the inputs, and output names stripped of a
  leading `_` or `.`, which `//go:embed` would leave out), `src/main.ts` importing
  `src/main.css`, `tsconfig.json` (TypeScript), and a `go.mod` that keeps
  `go build ./...` and `go vet ./...` out of `node_modules`. `anetos new
  --vite[=ts|js]` and `anetos vite:install [--js]` write it with
  `scaffold.AddVite`, which also wires `vite.New` into setup (before
  `web.NewServer`), the `/build/` route (after `/assets/`),
  `@vite.Tags` after `@ui.Head()` in the layout (only once `main.go` has
  `vite.New`: the tags fail without it), `.gitignore` and
  `.dockerignore`, and the Dockerfile's `node:22-alpine` stage (`npm ci`,
  `npm run build`, `public/build` copied into the Go stage, `anetos build
  --no-frontend`); a file whose anchor it can't find is left alone and
  named with what to add; CRLF files keep their line endings. Then
  `vite:install` runs `templ generate`, and both install the packages
  with npm (the lockfile's manager later: pnpm, yarn, bun). `anetos build` builds the
  frontend before the binary, and `anetos check` has a `frontend` step.
  AGENTS.md describes `frontend/` when the project has one.

**Inertia (V2, D346–D351).** Package `web/inertia` (core, no
dependencies) is the server side of Inertia's protocol, v3:

- **Pages are typed** (D346): `var postsIndex =
  inertia.NewPage[PostsIndex]("Posts/Index")` at package level reads the
  props struct once (the fields `encoding/json` writes: names, embedded
  structs, depth precedence, `omitempty`/`omitzero`; two fields tagged
  with one name at one depth or a prop named `errors` panic there) into a plan; per request only the plan runs
  (`reflect.Value.FieldByIndex`, principle 4). `postsIndex.Render(c,
  props)` answers a visit of the client (`X-Inertia: true`) with the page
  object as JSON (`X-Inertia: true`), and a first visit with the root
  view, a templ component given to `inertia.New(app, root, opts...)`
  that places `@inertia.App()` (`<script data-page="app"
  type="application/json">` with `/` escaped, and `<div id="app">`).
  `inertia.Render(c, component, inertia.Props{…})` is the untyped escape
  hatch. TS1 generates the pages' TypeScript types from the props types.
- **Props** (D346, D347): a plain field is a regular prop;
  `inertia.Prop[T]` fields are set by `Value`, `Func` (computed only
  when included), `Always`, `Optional`, `Defer` (`.Group`, `.Rescue`),
  `Merge` and `Once`, refined by `.Append(paths...)`, `.Prepend`,
  `.DeepMerge`, `.MatchOn`, `.Once`, `.OnceAs`, `.ExpiresIn`, `.Until`,
  `.Fresh`; an unset one is left out. Resolution follows the protocol's
  table for full visits and partial reloads (`X-Inertia-Partial-*`,
  `X-Inertia-Reset`, `X-Inertia-Except-Once-Props`), top-level props
  only (asking for a nested path sends its top-level prop, leaving one
  out leaves the prop in; once keys are matched whole). A deep merge is
  listed in `deepMergeProps` only (the client would append twice).
  An unset `Prop` field leaves a shared prop of its name in place. `WithShared(fn)` adds
  shared props (a struct or `Props`; a page's prop wins), listed in
  `sharedProps`. `errors` is always there: the session's flashed field
  errors, one message per field, under the error bag the failed post
  named (`X-Inertia-Error-Bag`, kept in the session across the redirect
  back).
- **The middleware** (D350): `inertia.Middleware` answers a GET visit
  with an old asset version 409 (`X-Inertia-Location`, `X-Inertia-Version`)
  after reflashing the session; turns a 302 after PUT, PATCH or DELETE
  into 303, and a redirect to a URL with a fragment into 409 with
  `X-Inertia-Redirect` (not for prefetches); adds `Vary: X-Inertia`; and
  reads what the previous request left for this page before the handler
  runs. The asset version is the Vite build's (`vite.Vite.Version`, a
  hash of the manifest, "" in development; `vite.New` first) unless
  `WithVersion` sets one. `Flash`, `ClearHistory` and `PreserveFragment` (which need the
  middleware's state, and do nothing without it) keep their data in
  the session's flash for the next page Inertia renders (and drop it when
  this response is that page); `EncryptHistory` and `WithEncryptHistory`
  set the page's flag; `Location` is the 409 for a full page load.
- **CSRF** (D348): `web.CSRF(web.WithXSRFCookie())` sets an `XSRF-TOKEN`
  cookie holding the session's masked token, with the session cookie's
  attributes (`session.ManagerFrom(ctx)`, `Manager.NewCookie`) but readable
  by scripts, when the response starts (so a login's response carries
  the regenerated token) and only if the request's cookie doesn't hold
  that token; `web.CSRF`
  accepts `X-XSRF-TOKEN` beside `X-CSRF-Token` and `_token`. These are
  the names Inertia's client, Axios and Angular use without setup; SP1
  reuses them for SPAs.
- **Error pages** (D349): a component that `Router.ErrorPages`' function
  returns and that is also a `web.Responder` responds itself, with the
  error's status. `inertia.ErrorPages("Error")` returns such components:
  the page `Error` with `inertia.ErrorProps` (status, title, detail,
  request ID) and the error's field errors in `errors`, as JSON for the
  client's visits and in the root view otherwise, so the client renders
  errors as pages, not in its dialog. Debug mode's 5xx page is unchanged.
- **Tests** (D351): `anetostest`'s `app.AsInertia()` (the client's
  headers and the app's version), `AssertInertia`, `AssertInertiaProp`
  and `InertiaPage`, on `inertia.ReadPage`; an Inertia page response
  counts as a page for the next request's `Referer`, as in a browser.
  `examples/inertia` is a React app over the package, its Go tests
  without Node; its frontend was checked with Inertia's React client
  3.9.1 in Chromium (navigation, deferred and merged props, validation
  errors, flash, 303 after DELETE, error pages, the 409 after a new
  build, React's hot reload through `anetos dev`). A frontend's
  `go.mod` has no Go: the Makefile and CI leave `examples/*/frontend`
  out of their module loops.
  Server-side rendering, infinite scroll (`scrollProps`) and
  Precognition are left for later.

**TypeScript types (TS1, D352–D356).** Package `web/typescript` writes
the frontend's types from the app's Go types, at run time, as the
OpenAPI document is written:

- **The schemas** (D352): web/openapi's JSON Schema builder moved to
  `internal/jsonschema` (the document is unchanged: its golden files
  pass); `typescript.Generate(r, cfg)` builds schemas of the typed
  routes' inputs, bodies and results, names the components as the
  document does, and writes `api.ts` (an interface per component,
  `Problem`, and, under `Config.Prefix`, each route's `<Op>Input` and
  the client) and, with `Config.Inertia`, `pages.ts`. The names are
  made TypeScript identifiers apart from each other, TypeScript's own
  and the files' (`handlers.Order` is `HandlersOrder`; `Record`,
  `Pages`, a second `PostsCreateInput` get a number). An input's path
  parameters are the pattern's wildcards, as in the document; its
  fields' schemas come from the document's per-field rules
  (`json:",string"`, `description`); a result's fields are those
  `encoding/json` writes, through an embedded pointer to an
  unexported struct too (`jsonfield.Written`, which the document's
  results now use as well). An input's
  `validate` rules shape it where TypeScript can (`required`, `in`'s
  union with `""` when not required). The files go to
  `frontend/src/types` (`Config.Dir`); `typescript.Register` adds the
  `types` command (only changed files are written, so Vite doesn't
  reload), `--check` and `typescript.Check` fail on stale files.
- **Pages** (D353): `inertia.WithPages(pages...)` lists them
  (`inertia.AnyPage`: `Component()`, `PropsType()`); `in.Pages()`,
  `in.SharedTypes()` and `inertia.PropType` let the generator read them.
  In development and tests (`NewWithRoot` too), once the app lists
  pages, rendering a typed page it doesn't list is an error naming the
  fix; untyped `inertia.Render` and error pages aren't checked, and an
  empty list checks nothing. `inertia`'s props plan now uses
  `jsonfield.Written`, the rules the types use (D356); two fields
  tagged with one name at one depth still panic in `NewPage`.
- **pages.ts** (D356): a `type` (not an interface: `usePage<T>` needs an
  index signature) per page's and shared props' Go type, a `Prop[T]`
  field optional (a deferred or optional prop is absent from the first
  visit), `inertia.Props` as `Record<string, unknown>`, `ErrorProps`,
  `SharedProps`, `Errors`, `Pages`, `PageProps<C>`, and the augmentation
  of `@inertiajs/core`'s `InertiaConfig.sharedPageProps` (with a
  type-only import of the module, which the augmentation needs).
- **The client** (D354): `createApi(options)` returns an object of
  functions grouped by the dots of the operation's name, as the
  document names it (the route's name, the handler's method or
  function, else the method and path; the functions under a name that
  is also a function's are joined with it, `edgeSub`, whatever the
  routes' order); each takes one object (optional when nothing in it is
  required)
  (parameters by name, the body's fields by JSON name), sends JSON or a
  multipart form, resolves to the result (`void` for 204) and rejects
  with `ApiError` (`status`, `problem`). Options: `baseUrl`, `token`
  (bearer), `credentials` (`same-origin`), `headers`, `fetch`; the
  `XSRF-TOKEN` cookie becomes `X-XSRF-TOKEN` on non-GET calls.
- **The tool** (D355): `go tool anetos generate` runs `go run . types`
  (`--check` with `--check`), and `anetos dev` runs the built app's
  `types` after each build, logging a failure, when a Go file of the
  app's root calls `typescript.Register(` (as `make:crud` detects
  `openapi.Register(`).
- Checked: the files compile under `tsc --strict` (TypeScript 7.0.2)
  with `@inertiajs/react` 3.9.1's types, `usePage<Pages[C]>()` and the
  augmentation included, and with names that clash (`TestNames`); the
  client ran in Node 22 against a Go server (query arrays, headers,
  path, a `{path...}` wildcard with `?` and `#`, bearer, JSON, a
  `,string` field, 201, 204, 404 and 422 as `ApiError`, a multipart
  upload). A list header is sent as one value (the generator warns). `examples/inertia` types its pages
  from `pages.ts`. A nil slice or map is written as `null` while its
  type says array or object (documented). Scaffolding the command
  into projects is V3's and SP2's.

**Login for SPAs (SP1, D361–D364).** D334's first-party SPA, built:

- **The origins** (D361): `HTTP_SPA_ORIGINS` (web's settings) lists
  them, origins only (a scheme, a host and a port; default ports
  dropped, lower case; a host in ASCII); empty, nothing changes. The
  server's global middleware `web.FirstPartyOrigins` marks a request
  whose `Origin`, or without one its `Referer`'s origin, is listed, or
  that the browser says is same-origin (`Sec-Fetch-Site`) on a listed
  host, but never one with an API token (`Authorization: Bearer`)
  (`web.IsFirstParty`); `doctor` warns of an `http://` or `localhost`
  origin where the app is deployed;
  its CORS allows those origins with credentials and the `X-XSRF-TOKEN`
  header, other origins keeping `HTTP_CORS_*`'s rules; `web.CSRF`
  accepts them in its cross-origin check, the token check unchanged.
- **The routes** (D362): `web.FirstParty(mws...)` runs middleware for
  first-party requests only, so an API group takes
  `web.FirstParty(sessions.Middleware, web.CSRF(web.WithXSRFCookie()))`
  before `a.TokenMiddleware`, which already accepted a session's user:
  token clients keep no session and no CSRF. Its `MiddlewareDoc` lists
  what it runs (`Inner`), which `RouteInfo.Uses` searches, so route
  listings, the OpenAPI document's responses and `route.csrf` see the
  session and CSRF middleware.
- **The endpoints** (D363): the same as the tokens', answering the SPA
  with its session: registration logs in (`Auth.Login`), the login is
  `Auth.Attempt` (a two-factor login waits in the session, as the
  pages'), the second step `Auth.AttemptTwoFactor` with the code alone,
  the logout `Auth.Logout`; the answer is the user, never a token.
  Changing the password and turning on two-factor authentication
  already log out the other sessions (`LogoutOthers`) beside revoking
  the other tokens.
- **Scaffolding** (D364): `make:auth` in an API project always writes
  it (`session.New` in `setupAuth`, cookie sessions by default, so no
  table), inert while `HTTP_SPA_ORIGINS` is empty; the API project's
  settings files list it empty; `examples/bookmarks` follows, with a
  test logging in as the SPA. The SPA's own pages are SP2's.

**Single-page apps in the project (SP2, D365–D369).** D335's SPA,
built:

- **Serving** (D365, D366): `vite.SPA(app, public.Files,
  vite.Except("/api/"))` serves the build Vite writes into `public/spa`
  (base `/`, files named without `_` or `.` as in D342), and
  `Router.Fallback(h)` hands it the requests no route or `Static` file
  takes, before the 404 (a path with routes for other methods still
  answers 405); global middleware applies, route and group middleware
  don't, and there is one, the whole router's (set on the router
  itself, not a group, `With` or `Host` router). A file of the build is
  served as `vite.Handler` serves one; `/`, and any other path a
  browser opens (`Accept` naming `text/html`), get `index.html` (with
  `Vary: Accept`, as their 404 has); the rest, and every path under `Except`'s prefixes, the app's 404 (problem
  details with `web.JSONErrors`). Without the build, the app refuses to
  start where it is deployed and answers a page saying to build it
  elsewhere, so tests run without Node; `doctor` warns, deployed, unless
  `HTTP_SPA_ORIGINS` lists `APP_URL`'s origin (D367).
- **Development** (D368): the SPA is Vite's address
  (`http://localhost:5173`, `strictPort`), which forwards `/api` to the
  app at `anetos dev`'s address; `anetos dev` runs that Vite as its
  `vite.config` says rather than proxying it. The page and the API are
  then one origin, as in production, and the address
  `HTTP_SPA_ORIGINS` and `AUTH_CLIENT_URL` name is fixed.
- **Scaffolding** (D369): `vite:install` in an API project, and `anetos
  new --stack=api --vite`, write a plain TypeScript (or JavaScript) SPA
  (a login with two-factor codes, a registration, a logout and the
  pages the account emails link to when `make:auth`'s routes are there,
  else the welcome; `make:auth` after it points production's
  `AUTH_CLIENT_URL` at `APP_URL` and says the page doesn't log in), `public/public.go`,
  `typescript.Register` and `vite.SPA` in `main.go`, the settings files'
  `HTTP_SPA_ORIGINS` (Vite's address and `APP_URL`'s origin;
  production's `APP_URL`, and `AUTH_CLIENT_URL` with `make:auth`), and
  the V1 Dockerfile stage. The tool tells an API project's SPA from an
  app of its own in `frontend/` by a call of `vite.SPA` in the main
  package: only then do `dev`, `build` and `check` run its Node side.
  `examples/spa` is the bookmarks API with a React SPA (React Router,
  plain CSS, the generated client); framework scaffolds stay v0.7's.

**SPA scaffolds (SP3, SP4, D391–D397; since v0.7).** D333's second
half: an API project whose SPA is a React, Vue or Svelte app,
scaffolded as the Inertia stacks' pages are. SP3 designs it and builds
React; SP4a and SP4b add Vue and Svelte (SvelteKit in SPA mode, D386).

- **The flag** (D391): `anetos new --stack=api --frontend=react` and
  `anetos vite:install --frontend=react` in an existing API project;
  `--vite` keeps writing the plain TypeScript or JavaScript SPA (D369).
  Both refuse a web or Inertia project and each other. The SPA is
  served as SP2's (`vite.SPA`, `public/spa`, `localhost:5173` under
  `anetos dev`, the Dockerfile's Node stage).
- **The project** (D392): `frontend/` holds `index.html`,
  `src/main.tsx` (the router), `src/routes.tsx` (the route table, which
  generators add to), `src/Layout.tsx` (the header's links and account
  menu, the flash message, the footer's language switcher),
  `src/auth.tsx` (`AuthProvider` asks `GET /api/v1/me`; `RequireUser`
  and `GuestOnly` guard routes), `src/form.tsx` (a form's state, its
  submit and the API's 422 errors by field), `src/api.ts` (the
  generated client with the language header), `src/i18n.tsx`, the React
  stack's `components/ui.tsx` with React Router's `Link` in place of
  Inertia's, its `theme.css`, and `pages/Home.tsx` and
  `pages/NotFound.tsx`. Data goes through the generated client with no
  query library (D386).
- **Translations** (D393): `typescript.Config.Messages`, an
  `*i18n.Translator`, makes `types` write each supported locale's app
  messages as `types/messages/<locale>.json` (as `i18n.Messages` gives
  them, fallbacks applied) and `types/messages.ts` (the locales, the
  default, each one's direction and name in itself, and a loader per
  locale, so a bundle holds one language). The SPA's locale is the one
  chosen in its footer (kept in `localStorage`), else the browser's
  best match, else the default; it sets `<html lang dir>` and sends
  `Accept-Language` with every request, so the API's validation errors
  and emails come in it (an API project sets no locale cookie or
  session, which would come first). `t(key, args)` is the Inertia
  stacks' (D373).
- **Accounts** (D394): `make:auth` writes the SPA's pages for the API's
  endpoints: login with the two-factor step, registration, forgot and
  reset password, email verification (the emails' links), and an
  account page (the email's verification reminder, the profile, the
  password, two-factor authentication on with its QR code and recovery
  codes, new codes, off); the account menu in the
  layout; their routes and catalog keys. No tokens page: tokens are for
  other clients.
- **CRUD** (D395): `make:crud` writes the list (pages and sorting by
  the API's `?page=` and `?sort=`), show, create and edit (one form) and
  delete pages on the generated client, their routes and nav link, and
  catalog keys, read from the project's files as the stacks' (D375).
- **Tests** (D396): CI's frontend job builds a generated SPA with
  `make:auth` and `make:crud` (type check, Vite build, the binary
  embedding it, the Go tests); no JavaScript test runner in projects.
- **Vue** (SP4a, D398–D401): `--frontend=vue` writes the same app in
  Vue with Vue Router: `src/main.ts` (starts loading the language, then
  mounts), `src/App.vue` (the root: nothing until the language's
  messages load, a message if they can't, then the router's view),
  `src/router.ts` (one route table, `createWebHistory`, which the
  generators add to before NotFound's catch-all; Samiul's choice over
  routes from files), `src/Layout.vue` (the parent route: header, nav,
  the notice, footer), `src/i18n.ts` (the language as module state:
  `useT()`, `useI18n()`, `useFormat()`, Samiul's choice over
  vue-i18n), `src/components/Form.vue` and `src/form.ts`, `NavLink.vue`,
  `title.ts`, `notice.ts`, the Vue stack's `components/ui/` with Vue
  Router's `RouterLink`, `api.ts` and `theme.css` as React's. Accounts
  guard routes by their `meta` (`user`, `guest`) in a `beforeEach`
  guard that waits for the first `GET /me` (`auth.ts`'s `guardRoutes`,
  which `make:auth` adds to `main.ts`), and `AuthGate` in `App.vue`
  shows an API that can't be reached. The catalogs' keys are React's,
  so one translation serves both. Type-checked by `vue-tsc` on
  TypeScript 6, as the Vue stack (D377).
- **Svelte** (SP4b, D402–D406): `--frontend=svelte` writes a SvelteKit
  3 app in SPA mode (`ssr = false`; adapter-static writing
  `public/spa` with `index.html` as the fallback page), served as the
  others. Its pages are SvelteKit's folders (Samiul's choice over one
  route table): `make:auth` and `make:crud` write files under
  `src/routes` and only edit the layout's header; a page's data comes
  from its `+page.ts` `load` on the generated client, and
  `+error.svelte` shows a missing page or record. Its modules are in
  `src/lib` (the client, `i18n.svelte.ts`, `notice.svelte.ts`,
  `form.ts`, the Svelte stack's components with plain links, which
  SvelteKit's router follows), imported as `#lib/...` (`package.json`'s
  `imports`: SvelteKit 3 has no `$lib`), and `go run . types` writes
  into `src/lib/types`. Accounts are route groups (Samiul's choice):
  `src/routes/(user)/` and `(guest)/`, whose `+layout.ts` checks the
  user; a page's load that calls the API awaits `parent()` first, so it
  runs after the check, as `make:crud`'s do; protecting a model's pages is moving its
  folder into `(user)`. Type-checked by `svelte-check` on TypeScript 6.

**Kits for the frontends (v0.7's K5, D407–D412).** The react, vue and
svelte stacks and the three SPAs take `--css` with the web stack's six
kits (`anetos`, `none`, `pico`, `bootstrap`, `bulma`, `tailwind`), and
`anetos css:use` switches them (Samiul's choices, 2026-12-09):

- **The CSS comes from npm through Vite** (v0.7's plan): the kit's
  package pinned in `package.json` at `scaffold.KitVersions`
  (`@picocss/pico`, `bootstrap`, `bulma`; `tailwindcss` with
  `@tailwindcss/vite` in `vite.config.ts`), imported at the top of the
  frontend's `theme.css` (`@import 'bootstrap/dist/css/bootstrap.min.css'`;
  Tailwind's `@import 'tailwindcss'` with the kit's `@theme`), which is
  the kit's own stylesheet as the web stack's `app.css`. The entry
  imports `theme.css` whatever the kit, so a switch doesn't touch it.
- **One component set per framework** (Samiul's choice over a set per
  kit): React's `components/ui.tsx`, Vue's and Svelte's
  `components/ui/` stay one template set each, and the kit's markup is
  chosen when it is written: each kit's classes by role in one Go table
  (`frontKitClasses`), read by all three frameworks' templates, and `[[if]]`
  where a kit's structure differs (Bulma's `control` around a field's
  input, Bootstrap's `form-check`, the headers). The functions of a
  button's variant and a tone's classes are TypeScript in every
  framework, so one shared template writes each kit's. What's written
  holds the chosen kit's markup only.
- **The layouts' markup moves into the components:** `Header`, `Nav`,
  `HeaderLink`, `NavEnd`, `NavItem`, `Main`, `Footer`, `Languages` and
  `LanguageLink`, and `ErrorText`, as the web stack's `views/ui` shell
  (K1), so the layouts, `make:auth`'s and `make:crud`'s pages and the
  SPAs' failure screens carry no classes; a test checks it. Svelte's
  `Title`, without kit markup, isn't the kit's: `css:use` leaves it (the
  SPA's has the app's name). A layout made before K5 keeps the starter
  theme's classes; `css:use` names it, to remake.
- **No kit scripts** (Samiul's choice): Bootstrap's and Bulma's
  `Header` opens its links on a small screen with the framework's state
  (closed again by a click on a link or button in it), and Bootstrap's `Header` sets
  `data-bs-theme` from the system's light or dark setting.
- **Switching** (Samiul's choice: as the web stack): `frontend/css.json`
  records the kit, its version, the CLI's and the SHA-256 of every file
  the kit wrote (the components, `theme.css`). `anetos css:use <kit>
  [--force]` in a frontend stack or an SPA project rewrites them,
  changes the kit's lines in `package.json`'s `devDependencies` (the
  recorded kit's out, a package the app has in `dependencies` left)
  and, to or from Tailwind,
  `vite.config.ts` (else it says what to change), and installs the
  packages; it refuses, writing nothing, when a recorded file changed,
  unless `--force`.
- **CI** (Samiul's choice): a job per framework builds its stack and
  its SPA, with `make:auth` and `make:crud`, in every kit
  (`css:use --force` between builds, which installs each kit's
  packages); the
  required `test` checks wait for it.

**v0.7's docs and exit check (E7, D413–D417).** As V4 did for v0.6:

- **A guide per SPA framework** (Samiul's choice over one long page):
  "Build a single-page app in React", "in Vue", "in Svelte"
  (`guides/spa-react.md`, `spa-vue.md`, `spa-svelte.md`), each the
  stacks' guides' shape: what `--frontend` writes, a page of the
  developer's own on the generated client, the account pages and
  guards, `make:crud`'s pages, the language, the CSS framework, testing
  and building. "Build a single-page app" (`spa.md`) keeps what every
  SPA shares (the flag, serving from the binary, the session cookie,
  `anetos dev`'s addresses, an SPA elsewhere) and the plain Vite SPA
  (`--vite`), and links to the three. The concept page "Frontends" and
  the upgrade guide `upgrade/v0.7.md` (the layouts of K5, `css:use` on
  an older frontend, the generic type names) come with them.
- **Four docs-only readers and an audit** (Samiul's choice): each
  builds an app from the docs, `go doc` and the examples alone, on
  SQLite, PostgreSQL and MySQL, runs its tests and its built binary
  with production settings, checked in a browser: a React SPA with
  Bootstrap; a Vue SPA in two languages with Tailwind CSS; a Svelte SPA
  with Pico; a project made by v0.6.0's react stack, upgraded to this
  version and switched with `css:use`. The audit checks the API against
  v0.6.0 (`api/*.txt`), the upgrade guide, the CHANGELOG, the
  references and the exit criteria. What they find is fixed in E7.
- **CI evidence on the server databases** (Samiul's choice): a React
  SPA project with `make:auth` and `make:crud`, its Go tests run on
  PostgreSQL and MySQL in the frontend job
  (`TestNewAPIProjectSPAServerDatabases`), as D382 did for the stacks.
- **The SPAs' catalogs translated** (Samiul's choice: all of them):
  `spa.yaml` and `spa-auth.yaml` in Bangla, Spanish and French in
  `anetos-dev/locales`; `locale:add` copies each when the app has its
  English file, as it does `auth.yaml` (D197); the locales module's
  test checks the folders against the scaffold's English catalogs.

**Inertia stacks (V3, D370–D376).** D333's second way, scaffolded:
`anetos new --stack=react|vue|svelte` (React in V3a, Vue in V3b, Svelte
in V3c):

- **Layers** (D370): the web stack's Go side (sessions, CSRF, the
  handlers, `make:auth`'s and `make:crud`'s logic and routes) with
  Inertia in place of the templ pages: a root view
  (`views/app.templ`, which `@vite.Tags` the entry), `inertia.New` in
  setup, the page groups behind `inertia.Middleware` and
  `web.CSRF(web.WithXSRFCookie())`, the error pages the frontend's
  `Error` page; `frontend/` holds the framework's entry, layout, pages
  and a small `components/` set mirroring `views/ui` (pages have no
  classes of their own, as the web stack's views). TypeScript only,
  styled by the starter theme (its stylesheet imported by the entry;
  `--css` other than `anetos` refused until v0.7); no server-side
  rendering (the Go binary stays the only server). templ stays, for the
  root view and the emails.
- **Pages** (D371): a handler renders a page declared next to it with
  its props' type; the handlers package's `page[P](component)` adds it
  to `handlers.Pages`, which setup passes to `inertia.WithPages`, so a
  generator adds pages without changing `main.go`. The handlers stay the
  web stack's (validation errors go back through Inertia's errors bag;
  redirects and the session's flash messages are unchanged): only the
  renders differ, so one template serves both stacks.
- **Shared props** (D372): `handlers.Shared` gives every page the app's
  name, the session's `status` flash (as `notice`: a page's props take
  the place of shared ones of their names, and the error page has a
  `status`), the logged-in user (`null` until
  `make:auth` patches `currentUser`), the locale and its direction, the
  current page in the app's other languages (`languages`, which the
  layout's footer links to, since v0.7: D390), and the page text
  (below), the last as a once prop. In development and tests,
  `inertia.New` warns of a listed page's plain prop named as a shared
  one (D389).
- **Page text** (D373): the pages' strings stay in the app's catalogs
  (`locales/<locale>/*.yaml`), with the web stack's keys;
  `i18n.Messages(ctx, "")` sends the request's locale's (with its
  fallbacks; not the framework's own catalog) to the frontend, whose
  `t(key, args)` fills placeholders as `i18n.T` does and picks plural
  forms with `Intl.PluralRules`. Translating a page is the web stack's workflow;
  validation errors and flashes come translated from Go.
- **Links** (D374): `typescript.Config.Routes` also writes `routes.ts`, a
  `route(name, params, query)` of the named routes (names and parameters
  typed), so a renamed route breaks the frontend's build rather than a
  link. `ExcludeRoutes` (name prefixes) keeps routes the pages don't link
  to out of the bundle: the stack's `main.go` leaves out `admin.`.
- **Generators** (D375): `make:auth` and `make:crud` in an Inertia
  project write the same Go (renders as pages) and the framework's pages;
  the project's stack is read from `frontend/package.json`'s Inertia
  adapter and `app/handlers/pages.go`'s `page`. Social login's links are full page visits (they leave the
  site). `make:admin` puts its banner in the root view, `css:use`
  refuses, and the agent files describe the stack's pages and skills.
- **Checks** (D376, D380): CI's frontend job creates a project of each stack with
  `make:auth` and `make:crud`, installs, type-checks and builds the
  frontend, and runs the Go tests; browser tests run before each commit,
  not in CI.
- **Vue** (V3b, D377–D378): the same Go and the same layer of files,
  with Vue's single-file components: `components/ui/` holds one per
  component (an `index.ts` exports them, so pages import them as React's
  do from `ui.tsx`), `Layout.vue` and `NavLink.vue`. The frontend pins
  TypeScript 6 for `vue-tsc`, which checks the templates too (D377); a
  page declares its props with their named type from `pages.ts` (D378).
  What differs between the stacks' generators (extensions, the entry,
  the layout's lines that `make:auth` and `make:crud` patch) is one
  table, `inertiaStacks`.
- **Svelte** (V3c, D379–D380): Svelte 5's components (runes), laid out as
  the vue stack's, with TypeScript 6 and `svelte-check`; Inertia's Svelte
  client has no `Head`, so the pages set their titles with a `Title`
  component (`<svelte:head>`), and import `route()` from `src/routes.ts`,
  which reads the page's `routePrefix` (D379). CI builds the stacks'
  projects, and the other frontends, in a job of its own (D380).
- **Moving from templ** (V4, D381): a web project's pages move to an
  Inertia stack one at a time, both kinds in one group. A visit of the
  client to a page that isn't Inertia's (a templ page in its group)
  gets 409 with `X-Inertia-Location` from `inertia.Middleware`, and the
  client loads it whole; the guides "Move htmx pages to Inertia" and
  "Move htmx pages to an API and an SPA" (a new API project beside the
  old app, on its database) are the two ways.

### 12.3 Admin interface (v0.3: AD1, AD2)

An admin for the people who run a site: its records, its users and their
roles, and (AD2) a dashboard and the activity log. Apps that don't want
one don't import it and pay nothing.

**A library plus generated glue (D211).** The engine is the module
`anetos.dev/anetos/admin` (directory `admin/` of the framework's
repository, no dependencies beyond the core). Its pages need the app's
own types (the user type of `auth.Auth[U]`, the models), which a plugin
loaded by `ext.Load` can't name, so it isn't an `ext` plugin: `anetos
make:admin` adds the module and writes the code the app owns, as
`make:auth` does:

```go
// illustrative: admin.go, written by make:admin
func setupAdmin(app *anetos.App, r *web.Router, sessions *session.Manager, a *auth.Auth[*models.User]) error {
	// … rbac.New with an admin role, unless the app sets up roles itself
	p, err := admin.New(app, a)
	if err != nil {
		return err
	}
	for _, add := range appadmin.Resources { // app/admin: Posts, …
		if err := add(p); err != nil {
			return err
		}
	}
	return p.Mount(r, sessions.Middleware, web.CSRF(), a.Middleware)
}
```

`anetos make:admin-resource Post` writes a resource for a model
(`app/admin/posts.go`, the function `Posts`, added to `Resources`): its
columns, search, and a form struct with the model's editable fields,
which the app edits like any code (validation, filters, actions).

**Where it lives.** `ADMIN_PATH` (default `/admin`) or `ADMIN_HOST`
(`admin.example.com`, with the path `/`): the router gets host routes
(`Router.Host`), and URLs of host routes are absolute (D214). Login is
the app's (`make:auth`): the admin's routes require a logged-in user
(`auth.Require`, so guests go to `AUTH_LOGIN_URL`) with the permission
`admin.access`.

**Resources** (`admin.Resource[T, F]`, D213): for model `T`,

- a list: columns (`admin.TextColumn`, or a function returning a value or a
  `view.Component`), search over columns (`LIKE`), filters, sortable
  columns, pagination, and the model's own scope (`Query`);
- a page per record (its fields);
- create and edit forms from the form struct `F`: its fields, in order,
  become inputs by Go type (text, number, checkbox, date and time, a
  select for `admin:"select=draft|published"`, a textarea for
  `admin:"textarea"`), bound and validated with its `validate` tags like
  any handler's input (errors and old input on the page), then applied
  to the model by the resource's `Apply` function;
- delete: soft for models with `SoftDeletes`, with a trash to restore
  from or delete for good;
- actions on one record and bulk actions on the selected ones, with a
  confirmation.

Each resource has the permissions `admin.<name>.view`, `.create`,
`.update` and `.delete`; `admin.New` declares them and `admin.access`
in the app's rbac registry (`Registry.Declare`), so roles in the
database can be built from them (D213); roles declared in code name
them with `admin.PermissionsOf("posts")` among the app's permissions. Writes go through the `db`
package, so tracked models land in the audit log (§10.7).

**Pages** are `html/template`, embedded, with htmx (bundled) and the
admin's own stylesheet: no templ, no Node, nothing to build (D212).
Columns and fields can render a `view.Component`, so templ works where
the app wants it.

**Users (AD1b).** `admin.Users(p, resource, admin.Accounts{…})` adds the
app's users as a resource (the app's columns and form, as any resource)
with account management on top (D220):

- **Status:** filters for active and disabled accounts and for verified
  and unverified addresses, from the columns named in `Accounts`
  (`DisabledAt`, `VerifiedAt`, both `*time.Time` fields).
- **Disable and enable** (D215): package `auth` learns of disabled
  accounts through `Users.Disabled`. A disabled user is logged out on
  their next request, can't log in (`auth.ErrDisabled`, said only once
  the password checks out), and their API tokens and remember-me cookies
  stop working; `WithUser` treats them as a guest.
- **Verification:** mark an address verified; send the verification
  email or a password-reset link again through the app's own mail code
  (`Accounts.SendVerification`, `SendPasswordReset`), which `make:auth`
  exports for this.
- **Sessions and tokens** (D216): "log out everywhere" replaces the
  user's session key (`Users.SessionKey`, `SetSessionKey`), which every
  session and remember-me cookie is bound to with the password hash, so
  all of them end at once; the API tokens are listed (name, abilities,
  last use, expiry) and revoked one by one or all together.
- **Impersonating the user** (D217): `auth.Auth.Impersonate` logs the admin
  in as the user, keeping who they are in the session; a banner
  (`admin.Banner`, in the app's layout and the admin's) says so and stops
  it. It needs `admin.users.impersonate`, isn't possible for disabled
  users, oneself, through API tokens, while already impersonating someone, or
  with `ADMIN_HOST` (the app's pages are on another host, with another
  session), and is logged: its start and its stop, and every change
  made meanwhile, which the audit log attributes to the admin, impersonating
  the user (`acting_as`); logging out ends it too, unlogged.
- **Who may manage whom** (D218): changing a user (editing, disabling,
  logging out, impersonating, deleting, their roles) needs every permission
  they have, in every scope (`rbac.AuthorizeOver`), so support staff
  can't take over an administrator's account; and no one disables,
  impersonates, deletes or changes the roles of themselves.
- **Roles and permissions** of the user, by scope: roles given and taken
  away (`rbac.AuthorizeRole`: no one gives more than they have), direct
  permissions revoked.

Deleting a user for good also removes their roles and API tokens.

**Roles (AD1b, D219).** `admin.Roles(p)` lists the roles, those declared
in code and those stored in the database, with their permissions and
how many users have them, and creates, edits and deletes the stored ones,
with the permissions the admin has (grouped by their prefix). Its
permissions are `admin.roles.view`, `.create`, `.update`, `.delete`, and
`admin.roles.assign` to give and take away roles.

`make:admin` writes `app/admin/users.go` for `make:auth`'s users, adds
`admin.Roles`, and puts the banner in the app's layout.

**Dashboard (AD2a, D221).** The admin's first page shows widgets above
the resources: `p.Dashboard(widgets...)`. A widget has a title, the
permission it needs (`admin.access` by default) and a `Load` function
returning its content: figures (`Stat`), a bar chart (`Bar`, drawn as
inline SVG: no script), a table, any `view.Component`, and a link. A
widget that fails to load (or panics) says so in its place; the rest of
the page works. Built in: `admin.SignUps[T](title, column)` (records, new in 7 and 30 days,
sign-ups a day), `admin.QueueHealth(q, queues...)` (waiting and failed
jobs), `admin.AIUsage()` (tokens and cost, from `ai_usage`) and
`admin.RecentActivity(n)` (the audit log's latest entries).

**Activity (AD2a, D222).** `admin.Activity(p)` adds pages over the audit
log: entries and bulk writes, newest first, filtered by who, what, which
kind of record, which record and when; an entry's page shows its changes
field by field. A resource whose model is tracked shows a record's
history on its page. Permission: `admin.activity.view`. Read only.

**Jobs and scheduled tasks (AD2a, D223).** `admin.Jobs(p, q)`: the
queues' sizes and the failed jobs (error, payload, attempts), retried or
forgotten one by one or all at once (`admin.jobs.view`, `.update`).
`admin.Schedule(p, s)`: the scheduled tasks, their schedule, next run and
last run (the scheduler keeps each task's last run in the cache:
`Scheduler.LastRun`; not known without a cache), and running one now, in
the background: not twice at once from one process, and waited for at
shutdown (`admin.schedule.view`, `.run`). Retrying, forgetting and
running are logged. Counting and finding a failed job are optional store
methods (`queue.FailedCounter`, `queue.FailedFinder`, with
`queue.CountFailed` and `queue.FindFailed` reading the list otherwise).

**Security (AD2b, D224–D226).** Two-factor authentication with TOTP (RFC 6238:
six digits, 30-second steps, HMAC-SHA-1, a step either side, each step
used once) and recovery codes (eight, 50 bits, hashed, each used once)
in package `auth`: `Users.TwoFactor` and `SetTwoFactor` store one value,
encrypted with `APP_KEY` for that user; `StartTwoFactor`,
`StartedTwoFactor`, `ConfirmTwoFactor`, `NewRecoveryCodes`,
`DisableTwoFactor`. `Attempt` (and `Login`, which package `social`
uses) stops at `ErrTwoFactorRequired` for users who have it on, the
session holding a login that waits ten minutes; `AttemptTwoFactor`
finishes it with a code (throttled per user: `AUTH_THROTTLE` a minute,
50 wrong codes a day). Turning it on ends the user's other sessions and
remember-me cookies. Password confirmation:
`Auth.ConfirmPassword`, `PasswordConfirmed` and the `RequireConfirmed`
middleware (`AUTH_CONFIRM_URL`, `AUTH_CONFIRM_TTL`, default 15 minutes;
for users without a password, a fresh `Login` counts),
which the admin asks for on its own page before dangerous actions
(deleting, disabling, roles and permissions, impersonating a user,
forgetting every failed job, actions marked `Danger`; `ADMIN_CONFIRM`).
`ADMIN_TWO_FACTOR=required` sends admins without two-factor authentication to
turn it on (`AUTH_TWO_FACTOR_URL`); `ADMIN_ALLOW_IPS` lets in only some
addresses (others get 404). Package `qr` draws QR codes as SVG (for
the setup). `make:auth` adds the pages: the code at login, turning
two-factor authentication on and off, and confirming the password.

---

## 13. Runtime & concurrency

The feature that sets Anetos apart from other Go frameworks.

### 13.1 Components & the supervisor

Everything long-running is a **component**:

```go
type Component interface {
    Name() string
    Run(ctx context.Context) error // returns when ctx is canceled or on failure
}
```

The HTTP server, each worker pool, each listener, the scheduler and every
`app.Go` goroutine is a component. The **supervisor**:

- starts the components selected for this process's **process types**
  (Heroku's word: `web`, `worker`, `scheduler`, `listener`; "roles"
  named `http`, `workers`, `listeners` before v0.5, D315);
- applies a **restart policy** per component (HTTP: fail the process; workers
  and listeners: restart with backoff; `app.Go`: configurable);
- recovers panics, logs them with stack traces and counts restarts;
- exposes liveness and readiness state for health endpoints;
- on shutdown, stops components **in order within a deadline**.

### 13.2 Process types

```bash
./blog run                         # everything (dev, small deployments)
./blog run --only=web              # web nodes
./blog run --only=worker,listener
./blog serve | queue:work | schedule:work   # shortcuts
```

### 13.3 Graceful shutdown order

Components belong to **stages**. On shutdown the supervisor cancels stages in
ascending order and waits for each to drain before canceling the next. The
rule is **producers of work stop before its consumers** (D21):

1. Mark not-ready (load balancers stop routing new traffic).
2. `StageIngress` (HTTP): stop accepting connections; finish in-flight
   requests.
3. `StageScheduler`: don't start new runs; give running tasks half of
   the budget, then cancel them (D119).
4. `StageListeners`: stop pulling new messages; finish or nack in-flight ones.
5. `StageWorkers`: stop reserving jobs; give in-flight jobs (including
   ones produced in steps 2–4) the shutdown grace period (half of the
   budget by default), then cancel them and put those that stop back on
   the queue without counting the attempt (D107).
6. `StageBackground`: ad-hoc `app.Go` tasks.
7. Shutdown hooks, in reverse registration order: flush logs and traces,
   close pools (DB, Redis).

`APP_SHUTDOWN_TIMEOUT` (default 30s) is the total budget: components use it
first, and hooks always keep the smaller of 5s and a fifth of it, so a hung
component can't prevent cleanup and the whole shutdown fits a Kubernetes
default grace period. Anything still running after the
deadline is logged by name and reported in `Run`'s error. *(Implemented in
v0.1: F4, package `supervisor`.)*

### 13.4 Queue & jobs

```go
// app/jobs/send_welcome.go (illustrative)
type SendWelcome struct {
    UserID int64 `json:"user_id"`
}

func (j SendWelcome) Handle(ctx context.Context) error {
    user, err := db.Find[models.User](ctx, j.UserID)
    if err != nil { return err }
    return mailer.Send(ctx, mailers.Welcome{User: user})
}

// setup
q, err := queue.New(app, redis.QueueDriver())       // QUEUE_DRIVER
err = queue.Register[jobs.SendWelcome](q, queue.Tries(5))
err = q.Work(queue.Queues("emails", "default"), queue.Concurrency(10))

// dispatching
queue.Dispatch(ctx, jobs.SendWelcome{UserID: user.ID},
    queue.OnQueue("emails"), queue.Delay(time.Minute))
```

*(Implemented in B5: package `queue`, `drivers/redis`.)*

- **Jobs** are typed structs with `Handle(ctx) error`, registered at
  startup with `queue.Register[J]` (D104). A dispatch is a JSON envelope
  `{"id", "job", "data"}`: a UUIDv7, the registered name (the Go type by
  default, `queue.Name` to keep it across renames) and the fields. The
  worker finds the type by name in the registry map and decodes into a
  new value; nothing else is reflective. Dispatching an unregistered type
  is an error. Jobs get their dependencies from `ctx`, which carries the
  app's context values (`db`, `cache`, the queue, `app.AddContextValue`),
  `queue.Info` and the timeout.
- **Workers** are a component (`q.Work`; process type `worker`,
  `StageWorkers`, restarted on failure) that reserves jobs from its
  queues in priority order, runs up to `Concurrency` at once and polls
  every `QUEUE_POLL_INTERVAL` when idle. `q.Run` runs them in a component of your
  own.
- **Delivery is at-least-once** (D17). Reserved jobs are leased, with a
  token per reservation; outcomes are recorded only with the token (D105).
- **Retries**: `QUEUE_TRIES` (3) attempts, exponential backoff with
  jitter (`QUEUE_BACKOFF` 10s doubling to `QUEUE_BACKOFF_MAX` 10m), or
  per type `queue.Tries`, `queue.Backoff`, `queue.Timeout`;
  `queue.Permanent(err)` fails at once. A job out of tries is kept as
  failed (also when its worker died during the last try: it isn't run
  again), and its `Failed(ctx, err)` method (if any) runs; `queue:failed`,
  `queue:retry`, `queue:forget`, `queue:flush` and `queue:clear` manage
  them (D107).
- **Function jobs**: `queue.RegisterFunc(q, name, fn)` registers a
  function of a typed payload under a name, dispatched with
  `queue.DispatchFunc`; queued event listeners use it (D111).
- **Drivers** (D105, D106): `sync` (runs at once in `Dispatch`, for
  development and tests; the default), `memory`, `database` (dispatches
  join the context's transaction) and `redis`. SQS, NATS and others come
  as plugins implementing `queue.Store`; `queue/queuetest` is its
  conformance suite.

### 13.5 Pub/sub listeners

For consuming *external* streams, the case that needed a separate app with
Buffalo:

```go
ps, err := pubsub.New(app, redis.PubSubDriver(), gcppubsub.Driver()) // PUBSUB_DRIVER
err = pubsub.Listen(ps, "orders.created", listeners.OrderCreated,
    pubsub.Concurrency(20), pubsub.Tries(5), pubsub.DeadLetter("orders.created.dlq"))

// app/listeners/order_created.go
func OrderCreated(ctx context.Context, msg OrderCreated) error {
    // typed message, decoded for you; nil → ack, error → redelivered after a backoff
}

err = pubsub.Publish(ctx, "invoices.created", InvoiceCreated{ID: inv.ID})
```

*(Implemented in B7: package `pubsub`, `drivers/redis` (Streams),
`drivers/gcppubsub`.)*

- A `pubsub.Broker` contract: `Publish`, `Prepare` (create the
  subscription if the broker can), `Subscribe` (deliver with bounded
  concurrency, settle each message with an `Outcome`: ack, or redeliver
  after a delay) (D112). Brokers: memory (core), Redis Streams, Google
  Pub/Sub; `pubsub/pubsubtest` is the conformance suite, with feature flags
  for what brokers differ on (delivery counts, delays, ack timeouts,
  ordering). NATS, Kafka and SQS come as plugins.
- A subscription is named `<topic>.<APP_NAME>` by default: each app gets
  every message; an app's processes share them. Subscriptions are
  prepared when the app boots (D113).
- Listeners are typed (`Listen[T]`, JSON; `[]byte` for raw bodies), run as
  components (process type `listener`, `StageListeners`), with `Concurrency`,
  `Timeout`, `Tries`, `Backoff`, `DeadLetter` and `ShutdownGrace`;
  retries and dead-lettering are done by the framework, uniformly, where
  the broker counts deliveries (D114).
- At-least-once (D17); ordering keys aren't supported yet.

### 13.6 Events (in-process)

```go
bus, err := events.New(app)
events.On(bus, recordAudit)                                    // sync, in Emit's transaction
events.OnAsync(bus, sales.countSale, events.Concurrency(8))    // goroutine pool, after the commit
events.OnQueued(bus, emailReceipt, events.Job(queue.Tries(5))) // durable: a queue job

events.Emit(ctx, OrderPlaced{OrderID: o.ID})
```

*(Implemented in B6: package `events`.)*

- Events are any type; listeners are `func(ctx, E) error`, added with
  generic functions, so the event type is checked by the compiler. `Emit`
  looks the event's dynamic type up in a map; nothing else is reflective
  (D109).
- **On** listeners run in `Emit`, in order, with its context and
  transaction; the first error stops them and is returned.
- **OnAsync** listeners run in a bounded pool of their own (`Concurrency`,
  `Buffer`; `Emit` waits for room), after the transaction commits, with a
  fresh context carrying the app's values. Errors and panics are logged.
  They are **lost if the process stops** before handling them; at
  shutdown the bus gives them the rest of the budget (a shutdown hook)
  (D110, resolving O4).
- **OnQueued** listeners are queue jobs (`queue.RegisterFunc`, named
  `event:<listener>`), dispatched with `queue.AfterCommit()`: durable and
  retried (D111).

### 13.7 Scheduler

```go
s, err := schedule.New(app) // SCHEDULE_TIMEZONE, default APP_TIMEZONE (UTC)
err = s.Add(schedule.Cron("*/5 * * * *"), "sync-inventory", tasks.SyncInventory)
err = s.Add(schedule.DailyAt("02:00").In("Asia/Dhaka"), "prune-sessions", tasks.PruneSessions,
    schedule.WithoutOverlapping(), schedule.OnOneServer(), schedule.Timeout(10*time.Minute))
err = s.Add(schedule.Hourly(), "sales-report", schedule.Dispatch(jobs.SalesReport{}))
```

*(Implemented in B8: package `schedule`.)*

- Schedules are five-field cron expressions (numbers, ranges, lists,
  steps, names, macros) parsed by the framework, to the minute, with
  helpers (`EveryMinute`, `Every`, `Hourly`, `DailyAt`, `WeeklyOn`,
  `MonthlyOn`); each has a time zone (`In`, or `SCHEDULE_TIMEZONE`).
  Clock changes follow the wall clock: skipped times don't run, repeated
  ones run twice (D116).
- Tasks are named `func(ctx) error`; failures are logged, not retried;
  `schedule.Dispatch` turns a queue job into a task for retries. The
  scheduler is one component (process type `scheduler`, `StageScheduler`), added
  once it has tasks; each due run starts in its own goroutine. Missed
  runs are skipped; a late wake-up runs each task once (D117).
- `WithoutOverlapping` and `OnOneServer` use cache locks (§14.1): a lock
  per task while it runs (a lease it extends), and one per run (task and
  minute, kept an hour), so running the scheduler on several instances is safe with a
  shared store (database or Redis) (D118).
- `schedule:list` shows tasks and their next runs; `schedule:run <task>`
  runs one now. At shutdown runs get half the budget (D119).

### 13.8 Ad-hoc background work

`app.Go(name, func(ctx context.Context) error, opts...) error` starts a
**supervised** goroutine: it recovers panics, is canceled on shutdown, can be
restarted (`anetos.Restart(supervisor.RestartOnFailure)`), and appears in
`app.Supervisor().Status()`. It works before or during `Run`. This replaces bare `go func()` calls that leak or
get killed mid-work on deploy.

---

## 14. Services, contracts & drivers

Each service is an interface in the core module. Drivers are chosen in
`.env`, and heavy drivers live in separate modules.

| Service | Contract package | Core drivers | Driver modules / plugins | Version |
|---|---|---|---|---|
| Database | `db` | — | `drivers/postgres`, `drivers/mysql`, `drivers/sqlite` | v0.1 |
| Session | `session` | cookie (encrypted), database | `drivers/redis` | v0.1 / v0.2 (B2 done) |
| Cache (+ locks) | `cache` | memory, database | `drivers/redis` | v0.2 (B1 done) |
| Queue | `queue` | sync, memory, database | `drivers/redis`; SQS, NATS (plugins) | v0.2 (B5 done) |
| Pub/sub | `pubsub` | memory (tests/dev) | `drivers/redis` (Streams), `drivers/gcppubsub`; NATS, Kafka (plugins) | v0.2 (B7 done) |
| Mail | `mailer` | log (dev), SMTP, memory (tests) | `plugins/postmark`; Resend, SES, Mailgun (plugins) | v0.2 (B9 done) |
| Storage | `storage` | local, memory | `drivers/s3` (S3-compatible, incl. R2/MinIO), `drivers/gcs` (Google Cloud Storage); Azure (backlog) | v0.2 (B10 done); GCS v0.3 (G1 done) |
| Password hashing | `auth/password` | argon2id, bcrypt | — | v0.2 (B3 done) |
| Encryption | `encryption` | AES-GCM with `APP_KEY`, key rotation | — | v0.1 |
| Rate limiting | `web/ratelimit` | on the app's cache | (the cache's stores) | v0.2 (B2 done) |
| Logging | `log/slog` (stdlib) | text, JSON handlers | OpenTelemetry bridge (module) | v0.1 |
| AI (LLMs) | `ai` | fake (tests) | `drivers/anthropic`, `drivers/openai` (and OpenAI-compatible servers), `drivers/gemini`; more as plugins | v0.3 (A1–A2 done; A3 planned, §14.4) |

**Rule:** a driver belongs in the core module only if it uses nothing but the
standard library (or a tiny, stable dependency). Everything else is a module.

Switching the database is a config change plus an import:

```env
DB_DRIVER=postgres
DB_URL=postgres://app:secret@localhost:5432/blog
```

The generated project imports the selected driver in `main.go`, and
`anetos new --db=postgres` and `anetos add driver postgres` manage that
import.

### 14.1 Cache

```go
c, err := cache.New(app, redis.CacheDriver()) // CACHE_DRIVER: memory | database | redis
stats, err := cache.Remember(ctx, "stats", time.Minute, computeStats)
err = cache.TryWithLock(ctx, "reports:monthly", 10*time.Minute, buildReport)
```

- **Contract.** `cache.Store` is bytes in, bytes out: `Get`, `Set`, `Add`
  (atomic add-if-absent), `Replace` (atomic set-if-present, B2), `Delete`, `Increment` (atomic; the ttl applies
  when the counter is created), `DeleteIf`/`ExpireIf` (atomic
  compare-and-delete/expire, for locks), `Flush(prefix)` and `Close`. A
  ttl of 0 is forever. `cache/cachetest` is the conformance suite every
  store runs (D88).
- **Use.** Like `db`, the cache travels in the context: `cache.New`
  adds it to every context the app creates, and package functions
  (`Get[T]`, `Set`, `Add`, `Has`, `Forget`, `Increment`, `Remember[T]`,
  `Flush`) find it there (`cache.WithCache` for other contexts). Values are
  JSON; keys are prefixed with `CACHE_PREFIX` (default `APP_NAME:cache:`,
  so `cache:clear` doesn't touch sessions or queues sharing a Redis
  database) and must be UTF-8 text without NUL, at most 250 bytes with it,
  so every store accepts the same keys. Counters are canonical decimal
  text; a non-integer or an overflow is an error (D88).
- **Remember** runs the function once per key per process for concurrent
  misses (a waiter whose leader's context ended computes itself; a panic
  reaches waiters as an error), stores nothing on error, and treats the
  cache as an optimization: a store error or a value that no longer
  decodes is logged and the function runs (D89).
- **Stores.** Memory (per process, lazy expiry plus a periodic sweep);
  database (`cache.Migrations` table: key, value, expires_at in Unix ms
  by the database server's clock; exact key comparison, `VARBINARY` on
  MySQL; `Add` is an insert-or-nothing plus removal of an expired row,
  `Increment` a row lock in a short transaction; deadlocks are retried;
  own connections on PostgreSQL and MySQL, the context's transaction on
  SQLite) (D90); Redis in `drivers/redis`, on the app's shared client from
  `redis.Connect`, with `SET NX PX`, `MULTI` for counters, Lua scripts for
  the owner-checked operations and `SCAN`+`UNLINK` for flushes (D92).
- **Locks** are keys (`lock:<name>`) holding a random owner token, taken
  with `Add` and a ttl, released and extended only by their owner through
  `DeleteIf`/`ExpireIf`. `Acquire` polls with backoff until the context
  ends; `WithLock` waits, `TryWithLock` returns `ErrLockHeld`. They are
  leases, not fenced: work longer than the ttl must `Extend` (D91).

### 14.2 Mail

```go
m, err := mailer.New(app, postmark.Driver()) // MAIL_DRIVER: log | smtp | memory | postmark

type Welcome struct{ User models.User }

func (w Welcome) Build(ctx context.Context) (*mailer.Message, error) {
    return &mailer.Message{
        To:      []mailer.Address{{Name: w.User.Name, Address: w.User.Email}},
        Subject: "Welcome",
        HTML:    views.WelcomeEmail(w.User), // templ
    }, nil
}

err = mailer.Send(ctx, Welcome{User: u})                          // now
err = mailer.Queue(ctx, Welcome{User: u}, queue.OnQueue("emails")) // rendered now, sent by a worker
```

*(Implemented in B9: package `mailer`, `plugins/postmark`.)*

- **Mailables** are types with `Build(ctx) (*Message, error)`; a
  `*Message` is one too. The HTML body is a `view.Component` (templ),
  rendered with the send's context; the text body is a string, or made
  from the HTML (an internal converter: paragraphs, lists, links with
  their URLs). Rendering fills the sender (`MAIL_FROM_*`) and a
  `Message-ID`, and validates: addresses, a recipient, no line breaks in
  the subject, names or headers, no overriding of the message's own
  headers, lengths that keep header lines within 998 characters (values
  are folded, non-ASCII ones encoded as RFC 2047 words). The result,
  `mailer.Outgoing`, is what transports get (and check again), and is
  JSON (D120).
- **Transports** (`Send(ctx, *Outgoing) error`): log (default; a warning
  in production), SMTP (standard library; `MAIL_SMTP_URL`; one connection
  per email; STARTTLS required for remote hosts; passwords only over TLS
  or to a local host; non-ASCII addresses only with SMTPUTF8), memory
  (tests; `anetostest` sets it), and Postmark in a driver module. Errors
  retrying won't fix are permanent, so queued mail fails at once (D121).
- **Queued mail** is rendered when queued and sent by the `mail:send`
  function job, which `mailer.New` registers when the app has a queue
  (`queue.New` before or after it); the `Message-ID` is kept across
  retries, the `Date` set when sent (D122).
- **Links**: `mailer.URL(ctx, path)` joins `APP_URL` and a path, returning
  `(string, error)` as templ accepts; `mailer.Preview` shows an email's
  HTML in the browser during development (D123).

### 14.3 Storage

```go
st, err := storage.New(app, s3.Driver()) // STORAGE_DRIVER: local | memory | s3; STORAGE_DISKS=avatars

disk, err := storage.From(ctx)               // or storage.DiskFrom(ctx, "avatars")
err = disk.PutUpload(ctx, "documents/"+name, in.File)
url, err := disk.TemporaryURL(ctx, "documents/"+name, 15*time.Minute)
r.Get("/files/{path...}", web.WrapHandler(st.Default().Handler()))
```

*(Implemented in B10: package `storage`, `drivers/s3`.)*

- **Backends and disks.** A `storage.Backend` keeps files: `Put`
  (whole-file replace), `Open`, `Stat`, `Delete`, `List` (by prefix, in
  byte order) and `Copy`, plus `TemporaryURLBackend` where the store signs URLs;
  `storage/storagetest` is the conformance suite. A `*storage.Disk` wraps
  one: it checks paths (rejecting rather than cleaning), sets content
  types (extension, else sniffed), and adds helpers and URLs.
  `ErrNotFound` and `ErrInvalidPath` are 404s for the web package (D124).
- **Configuration.** The default disk reads `STORAGE_*`; `STORAGE_DISKS`
  names more, each reading `STORAGE_<NAME>_*` and inheriting the driver
  and the driver's credential settings; `anetostest` sets the memory
  driver (D125).
- **Local disks** confine every access to `STORAGE_ROOT` with an
  `os.Root`, and write through a synced temporary file renamed into place
  (D126).
- **URLs.** Visibility is per disk: `STORAGE_URL` and `STORAGE_PUBLIC`
  give permanent URLs; temporary URLs are presigned by the store (S3) or
  carry an `APP_KEY`-encrypted token that the disk's handler checks. The
  handler serves with ranges and conditional requests, and sends active
  content (HTML, SVG, XML, scripts) as sandboxed downloads (D127).
- **S3** is `drivers/s3`, on minio-go: AWS, R2, MinIO and other
  S3-compatible stores (D128).
- **Google Cloud Storage** is `drivers/gcs`, on the official client
  (`cloud.google.com/go/storage`): Application Default Credentials by
  default (a service on Cloud Run needs no settings), a service account
  key by file or JSON otherwise; V4 signed URLs signed by the key or,
  without one, by the IAM API as the service account (D199).

### 14.4 AI (v0.3: A1–A3 done)

Go has capable LLM libraries (the providers' official SDKs, LangChainGo,
Genkit, Eino); what none has is the rest of a web app. Package `ai`
connects models to it, and stays thin (D156):

```go
// illustrative
type Summary struct {
    Title string   `json:"title" validate:"required|max:80"`
    Tags  []string `json:"tags" description:"Lower-case topics" validate:"max:5"`
}
sum, res, err := ai.GenerateObject[Summary](ctx, "Summarize: "+post.Body) // typed, checked; res.Usage

support := ai.Agent{
    Instructions: "You answer questions about the customer's orders.",
    Tools:        []ai.Tool{ai.NewTool("find_order", "Look up an order by its number", findOrder)},
}
res, err = support.Prompt(ctx, "Where is order 1042?")   // tool calls run as the current user
for ev, err := range support.Stream(ctx, question) { … }  // the answer as it's written
```

- **Contract in the core, providers in modules** (D156): the core has the
  `Provider` interface (`Generate`, and `Stream`: an iterator of events
  ending with the whole response), `Request`/`Response`, messages (a
  closed set of parts: text, tool call, tool result, reasoning; JSON for
  storage),
  `Usage` (input tokens including cached ones, output, cache reads and
  writes), the tool loop, schemas, `New` with `AI_PROVIDER`,
  `AI_MODEL`, `AI_MAX_TOKENS`, `AI_TIMEOUT` (default 10 minutes, the
  SDKs' own; in a stream, the reader's time counts) and the `Fake`; no provider
  SDK. Providers' features move monthly (reasoning, prompt caching,
  citations, hosted tools), so `ProviderOptions` passes drivers' own
  request types (a list: each provider takes its own, D316),
  `Response.Raw` keeps the provider's response, and
  `Client.Provider()` leads to the SDK client: the contract never has to
  grow to everything.
- **Providers** (A2, D166–D168): `drivers/anthropic` (Messages API),
  `drivers/openai` (Chat Completions, which OpenAI-compatible servers
  have: `AI_PROVIDER=openai-compatible` for Ollama, vLLM, LM Studio,
  OpenRouter, Groq; `max_tokens` there, `max_completion_tokens` at
  OpenAI) and `drivers/gemini` (the Gemini API; Vertex AI later) wrap
  the official SDKs. Each reads its key (`ANTHROPIC_API_KEY`,
  `OPENAI_API_KEY`, `GEMINI_API_KEY`; `OPENAI_COMPATIBLE_URL` and
  `_KEY`) and requires `AI_MODEL` at boot: model names change too often
  for a default. Structured output uses each provider's own;
  `Schema.Map` adapts a schema to its dialect, writing constraints it
  doesn't take into descriptions (D167); OpenAI's strict mode when the
  schema allows. Reasoning that a model needs back (Claude's thinking
  blocks, Gemini's thought signatures) is an `ai.Reasoning` part, kept
  in the conversation and left out by other providers (D166); Gemini
  gets a placeholder signature on another model's tool calls, as it
  documents. The Anthropic and compatible providers send nothing the
  SDKs read from the environment (keys, auth tokens, organization,
  custom headers): a compatible server never sees OpenAI's, and keys go
  only over HTTPS or to this machine. Rate limits and server errors are
  retried twice (the Gemini driver turns the SDK's retries on); the
  Anthropic driver gives non-streamed requests the context's deadline,
  as the SDK requires for long answers. Each driver's `Options` cover a provider's common extras
  (thinking budgets, reasoning effort) plus a function that changes the
  SDK's parameters.
- **Calls** (D163): `ai.Generate` (text), `ai.GenerateObject[T]` (a
  typed T) and `ai.Stream` (events) take the context's client
  (`New`, `WithClient`, or `Using`) and options applied in order:
  the client's defaults, an `Agent`'s, the call's. An `Agent` is
  reusable settings (instructions, tools, model, step limit) and an
  `Option` itself. Every call returns a `Result`: the steps' responses,
  their total usage and the whole conversation, to continue it
  (`Messages`).
- **Typed output and tools** (D157): schemas come from structs (json
  names, `description` tags, and the `validate` rules JSON Schema can
  express), built once per type; model output and tool input are checked
  with the same `validate` rules. A wrong typed answer goes back once
  with its problems; then an `OutputError` (502). Answers cut off at the
  token limit or refused aren't retried. A tool is a Go function of a
  typed input (`ai.NewTool`), made at startup (bad names or types panic).
- **Tools act as the user** (D157, D164): tools run with the call's
  context, so `auth.Current` and policies apply. A tool's error with a
  4xx status is told to the model as a web client would see it (status
  text, an `HTTPError`'s message, field messages; never the internal
  cause), and the model can correct itself; any other error stops the
  call. Tools run in order, each an operation (`anetos.Operation` kind
  `tool`), so N+1 detection covers them; the loop stops at a step limit
  (`ErrMaxSteps`).
- **Logs** (D165): each model request is logged with provider, model,
  step, stop reason, tokens and duration; each tool call with its name,
  duration and error. Prompts and answers never are.
- **Conversations** (A3, D175): `ai.Conversation`, a row of
  `ai_conversations` (user, title, status, error) with its messages in
  `ai_messages` as JSON (`ai.Migrations`); `FindConversation(ctx, userID,
  id)` finds only the user's. `Prompt`/`Stream` ask and store; `Add`
  stores the question and `Reply`/`StreamReply` answer the last one, so a
  page can store a question and stream its answer in another request. A
  call stores its new messages (question, answers, tool results) in one
  transaction once it succeeds, under a lock on the conversation, and
  refuses (`ErrConversationChanged`, 409) if another call added messages
  meanwhile; a failed call stores nothing.
- **Usage and budgets** (A3, D176): `client.TrackUsage(UsageConfig{Prices,
  Budget})` writes each response's usage to `ai_usage` (user,
  conversation, agent, provider, model, tokens, cost at the app's prices,
  by model name) and enforces per-user `Budget`s (tokens or cost per
  period, from a function of the user, so plans differ), counted with
  `ratelimit.AllowN` in the app's cache and checked before each request:
  over budget, a `*BudgetError` inside a 429 `HTTPError` with a message for
  the user. Streams stopped partway are counted with an estimate. A call is for `ForUser`'s user, else the logged-in one
  (`auth.CurrentID`); `TotalUsage` sums a user's records.
- **Queued replies** (A3, D177): `ai.QueueAgents(app, agents...)`
  registers the `ai.reply` job (30-minute timeout) with the agents, by
  name; `conv.QueueReply(ctx, agent)` sets the status to `queued` and
  dispatches after commit. The job acts as the conversation's user
  (`auth.WithUser`, new in A3, with the queuing request's token abilities),
  so tools see them as in a request; retries rerun the tools; it does
  nothing if the conversation's message count changed since dispatch
  (answered by an earlier attempt, or a newer question), 4xx errors fail
  it at once, and a final failure sets `failed` with a message for the
  user.
- **Streaming to the browser** (A3, D178): `ai.SSE(c, events)` writes a
  stream as server-sent events through `c.EventStream()`: `text` and `tool`
  (HTML-escaped, for htmx's SSE extension, now bundled), `error` (a 4xx
  error's message, else a general one), and `done`, always last, so the
  page closes the stream instead of reconnecting.
- **`make:agent`** (A3, D179) writes `app/agents/<name>.go`: an
  `ai.Agent` and a typed tool to replace. Files (images, documents) as
  model inputs moved to the backlog.
- **Testing** (D158, D165): `anetostest` forces `AI_PROVIDER=fake` (an
  `Env` option can choose another; `FakeAI` swaps the fake back in);
  `anetostest.FakeAI(...)` scripts replies (text, objects, tool calls,
  errors), one per request, and the fake records requests for
  assertions (`app.AI()`, `AssertPrompted`); a request with no reply
  fails. Everything around the model runs for real. Providers pass the
  `ai/aitest` conformance suite (D168): text, streams, conversations,
  tool calls and their results, structured output, the token limit and
  errors, replayed from recorded HTTP exchanges whose requests must
  match what the driver sends; with a key, `ANETOS_AI_RECORD=1` records
  them from the live API (never the headers) and `ANETOS_AI_LIVE=1`
  runs against it.
- **Embeddings and retrieval** (S2, §10.5, D180–D181, D184):
  `ai.Embed` and `ai.EmbedQuery` (with the call options, `ai.Dimensions`
  among them, D316) call an optional `Embedder` contract
  (OpenAI and compatible servers, Gemini with task types; Anthropic has
  none), possibly another provider than chat's (`AI_EMBEDDING_PROVIDER`,
  `AI_EMBEDDING_MODEL`), in batches of 96, with usage recorded and
  budgets enforced like model calls. `ai.EmbeddingsFor` keeps a model's
  chunks: `Sync` dispatches a queue job after the commit (or embeds
  inline without a queue), splits the text by paragraphs, sentences and
  words, and embeds only chunks whose hash or model changed; `ai:embed`
  syncs everything after a change of model. `Search` is hybrid when the
  table has a full-text index and returns each record's nearest passage;
  `Tool` gives agents the search, under the config's `Scope` (the
  user's records only). The fake embeds texts by their words,
  deterministically, so retrieval runs in tests without a model.
- **Not in scope:** multi-agent orchestration graphs, prompt-template
  languages, a vector database of its own (roadmap non-goals). MCP
  (exposing the app's tools, using remote ones), provider failover,
  images, speech and transcription are in the backlog.

### 14.5 Internationalization (v0.3: I1 done)

Every page, validation message, error page and email can speak the
user's language, and adding a language to an app is adding a file
(D189–D195).

```yaml
# locales/bn/app.yaml (or locales/bn.yaml)
nav:
  home: "হোম"
welcome: "স্বাগতম, {name}"
posts:
  count:
    one: "{count}টি পোস্ট"
    other: "{count}টি পোস্ট"
```

```go
// illustrative
i18n.T(ctx, "welcome", "name", user.Name)  // "স্বাগতম, Ada"
i18n.Plural(ctx, "posts.count", n)         // {count} filled with n
i18n.Date(ctx, order.PlacedAt, i18n.Long)  // in the user's zone and language
mailer.Send(i18n.ForUser(ctx, u), mails.Welcome{User: u}) // the user's mail language
```

- **Catalogs** are YAML files in the app's `locales/` folder, embedded in
  the binary (`anetos new` writes `locales/locales.go`): one file per
  locale (`bn.yaml`) or a folder of files (`bn/*.yaml`). Nested keys join
  with dots. A value is a message, or a plural map with the CLDR
  categories the language uses (`zero`, `one`, `two`, `few`, `many`,
  `other`; `other` required). Placeholders are `{name}`, as in validation
  messages. Locales are BCP 47 tags (`bn`, `pt-BR`).
- **Lookup and fallback.** A key is looked up in the locale, its parents
  (`bn-BD` → `bn`), `APP_FALLBACK_LOCALE` (default `en`), then the core
  catalog, which comes right after the app's English catalogs for an
  English locale, so a non-English fallback never answers an English
  visitor with a framework message in its language; a missing key shows
  the key, and development logs it once. A plural message's form takes
  the plural rules of the catalog it came from, and `<key>.<form>` names
  one form.
  The core's English catalog (validation, error pages, auth, dates)
  is embedded in package `i18n`; an app overrides any of its keys by
  defining the key. Without `i18n.New`, `i18n.T` uses the core catalog,
  so validation and error pages work in every app.
- **The request's locale** is resolved on first use and kept for the
  request (concurrent first uses wait for one resolution). Locales are
  matched against the supported ones (`APP_LOCALES`; default:
  `APP_LOCALE` and every locale with a catalog): the locale itself or its
  nearest supported parent, else a supported locale of the same language
  and script the matcher rates at least High (`fr-CH` → `fr-CA`; never
  `zh` → `zh-Hant`, nor `hy` → `ru`, a fallback the matcher offers). `APP_LOCALE_STRATEGY`
  chooses the strategy:
  - `none` (default): the `locale` cookie, the session, the logged-in
    user's preference, `Accept-Language`, `APP_LOCALE`. The cookie and
    session hold a choice made on this device (a switcher, `c.SetLocale`),
    which beats the account's default; a settings page that changes the
    preference calls `c.SetLocale` too. The cookie comes before the
    session because every switch writes it, the session only
    `c.SetLocale`. `?locale=bn` on a page request (a GET for HTML, not
    htmx) for a supported locale sets the cookie and redirects without
    the parameter, the rest of the query untouched. Responses carry
    `Vary: Accept-Language, Cookie`.
  - `prefix` (`/bn/about`; the default locale has none, and a GET for
    `/en/about` remembers the choice and redirects to `/about`) or
    `subdomain` (`bn.example.com`; APP_URL's host is the default, and
    `en.example.com` remembers and redirects to it): the URL decides, so
    each address has one language (search engines, shared links); else
    `APP_LOCALE`. A page request without a locale in its URL, from someone
    whose cookie or browser prefers another supported locale, is
    redirected to that locale's URL; visiting a locale's URL remembers it
    in the cookie. Redirect targets are built from the escaped path with a
    single leading slash, so no path becomes another host.

  Route URLs (`web.URL`, `c.URL`) keep the current locale,
  `web.LocalePath` does it for a literal path, `web.LocaleURL` gives the
  current page in another locale (a switcher's link), and `c.SetLocale`
  stores a choice in the cookie and the session. The resolution is a
  global middleware of the HTTP server, after CORS (so its redirects are
  logged and carry the security headers) and before the body limit and
  timeout (whose error pages are then translated), inactive
  without `i18n.New`; `i18n.WithResolver` lets other code supply its
  own. The session and the logged-in user are consulted only if the
  first use comes after their middleware, as in handlers.
- **Users' preferences.** A user model may implement `PreferredLocale()`,
  `PreferredMailLocale()` and `PreferredTimeZone()` (each optional): the
  site shows the first, mail and notifications use the second (default:
  the first), times are shown in the third (default `APP_TIMEZONE`).
  `auth` makes the logged-in user's preference part of the request's
  locale (with `APP_LOCALE_STRATEGY=none`) and zone, and `i18n.ForUser(ctx, u)` returns ctx in the user's
  communication locale and zone. Queue jobs carry the locale and zone of
  the context that dispatched them, so a job, and mail rendered in it,
  speaks the language of the request or user that caused it.
- **The framework's messages** come from the catalog: validation messages
  and field labels (`validation.attributes.<field>`, then the `label`
  tag, then the humanized name), rule parameters
  (`validation.values.<parameter>`), error pages (`http.status.<code>`,
  `<html lang>`), conversion errors of binding (`binding.<kind>`), CSRF,
  login and AI budget messages. A struct's `ValidationMessages` value
  that is a catalog key is translated, and a `web.HTTPError` with a `Key`
  shows that key's message (its `Message` stays for logs). Errors meant
  for logs (`Error()` strings) stay English. `make:auth` writes its pages'
  and emails' strings to `locales/en/auth.yaml`, which the app owns, and
  sends its emails with `i18n.ForUser`.
- **Formatting (I1c).** `i18n.Number`, `Fixed`, `Percent` and `Currency`
  come from `golang.org/x/text` (CLDR number data, plural rules). Digits
  follow CLDR's numbering system for the language (Bangla digits for
  `bn`), or the catalog's `format.numbering` (`latn`); dates, a plural's
  `{count}` and the numbers of size rules' messages (ungrouped, exact)
  use the same digits (D196). The `format` and `relative` sections come
  from the locale's catalogs, then English (the app's, then the
  core's), never from a fallback locale in another language. `Currency` takes an ISO 4217 code and an amount in main units,
  rounds to the currency's digits, and places x/text's symbol with the
  catalog's `format.currency` pattern, with CLDR's spacing next to a
  symbol of letters. Dates use CLDR patterns (`d MMMM y`, a subset of
  the fields) and month and day names from the catalog's `format`
  section, so a language brings its own and the core needs no date
  library: `i18n.Date` and `i18n.Format` take a `time.Time` (shown in
  the context's zone, the user's) or an `anetos.Date` (shown as it is),
  or a pointer to one, through a type constraint; `Time` and `DateTime` take a time; styles
  `Short`, `Medium` (default), `Long`, `Full`. Relative times
  (`i18n.Ago`, `i18n.Duration`, `i18n.DurationUp` for waits) are plural
  catalog keys (`relative.units.<unit>`), measured from the app's clock. `i18n.Dir`
  gives `ltr` or `rtl` (from the locale's script) for `<html dir>`;
  `i18n.LanguageName` the language's own name from its catalog
  (`format.language`), for switchers and prompts (D198).
  `web.Alternates` lists the page's address per locale and `x-default`
  for `hreflang` links, with URL strategies.
- **Languages.** The core ships English only. Other languages' messages
  live in the open-source module `anetos.dev/locales`
  (`anetos-dev/locales`): a folder per locale with `framework.yaml` (the
  core's keys, with CLDR-derived formats) and `auth.yaml` (`make:auth`'s
  keys), checked in its CI against both English catalogs. `anetos
  locale:add fr` copies a folder into
  `locales/fr/`, where the app owns it, leaving out the keys the app's
  catalogs for the locale define (D197); v0.3 brings `bn`, `es` and
  `fr`. `locale:check` reports keys missing
  from a locale, placeholders that differ from the fallback's, plural
  forms the language needs (and notes forms it never uses), framework
  messages whose placeholders differ from English, month and day lists
  of the wrong length, keys neither English nor the framework has (a
  note), and keys used in the source (`i18n.T(ctx,
  "…")` literals in `.go` and `.templ` files) that no catalog defines;
  a literal followed by `+` is a prefix some key must start with (D236).
- **Not in I1:** translating model content (a post's title in several
  languages) is in the backlog. A search index has one language (§10.5),
  so content in several languages needs an index per language.

---

## 15. Authentication & authorization

Implemented in B3 (packages `auth` and `auth/password`) and B4
(`auth/social`); scaffolding, with the verification and reset emails,
in B14; roles and permissions in R1 (`auth/rbac`).

```go
a, err := auth.New(app, users) // users: auth.Users[*models.User]{ByID, ByLogin, …}
pages := r.Group("", sessions.Middleware, web.CSRF(), a.Middleware)
pages.Group("", a.Require).Get("/dashboard", h.Dashboard)
u, err := a.Attempt(c, in.Email, in.Password, in.Remember)
if err := auth.Authorize(c, policies.Post.Update, &post); err != nil { return nil, err } // 401/403
```

- **Users** are the app's type, implementing `AuthID()` and
  `AuthPassword()`; `auth.Users[U]` is a struct of functions (find by ID
  and login; optionally store remember tokens and upgraded hashes), so
  the app keeps its model and queries (D96).
- **Sessions:** the session holds the user ID and a fingerprint of the
  password hash (a password change logs out other sessions). `Login`
  regenerates the session ID; `Logout` invalidates it. The user loads
  lazily, once per request (D96).
- **Words** (D312): users log in and log out, in the code as in the
  pages (`Login`, `Logout`, `LogoutOthers`, `LogoutEverywhere`,
  `ErrNoPendingLogin`; "login" as a noun). `Login` asks for the
  two-factor code of a user who has it on, whatever logged them in
  (a password through `Attempt`, a provider, registration). A feature
  check is `Supports…` (`SupportsTwoFactor`, `SupportsRemember`), as
  `Can` checks a permission; seeing the app as another user is
  impersonating (`Impersonate`, the admin's **Impersonate**).
- **Password auth:** argon2id (OWASP parameters, at most GOMAXPROCS
  computations at once) via `golang.org/x/crypto`, bcrypt verified for
  migrated users; weaker hashes upgraded after login; `Attempt` throttles
  per login and IP and per account and IP (`AUTH_THROTTLE`), and failures
  per IP (`AUTH_THROTTLE_IP`), through `ratelimit` (cache), and spends a
  dummy hash for unknown and passwordless users (D96).
- **Remember me:** an encrypted cookie with the user ID, a remember token
  stored with the user, the password fingerprint and an expiry; `Logout`
  rotates the token (D98). One Auth per app (fixed session keys and
  cookie).
- **Reset and verification tokens** are encrypted (not stored), with an
  expiry; reset tokens include the password fingerprint, so they're
  single-use (D97).
- **API tokens:** personal access tokens with abilities,
  `<id>|<secret>`, SHA-256 of the secret stored in `api_tokens`; Bearer
  middleware; session users pass `TokenCan` (D99). An API's login
  issues one (AP2, §12.2): `AttemptCredentials`, `TwoFactorChallenge` and
  `AttemptTwoFactorChallenge` log in without a session, `CheckPassword`
  confirms the password per request, `RevokeOtherTokens` keeps only the
  request's, and `ClientLink` builds emailed links to `AUTH_CLIENT_URL`
  (D264–D266).
- **Social login** (B4, package `auth/social`): the authorization-code
  flow via `golang.org/x/oauth2` with state, PKCE (S256) and, for OpenID
  Connect, a nonce, kept in the session for ten minutes and used once.
  Built-in **Google** and **GitHub** (profile and primary verified
  address from the API) and **generic OIDC** (endpoints from discovery).
  ID tokens are checked for issuer, audience (and `azp`), expiry and
  nonce (and `azp` when present), not signature: they come from the token
  endpoint over TLS (OIDC Core 3.1.3.7), so every provider URL must be
  https and redirects to anything else are refused (D101). Discovery runs
  once in the background, with a 30-second backoff after a failure. An app
  `Resolver` maps a profile to its user; `social_accounts` links accounts
  to users, and email is used only when verified on both sides (D102).
  Credentials come from `SOCIAL_<NAME>_*`, callbacks from the new
  `APP_URL` (D103). Failures return to the login page with a `social`
  field error; success logs in with `a.Login` and goes to the intended
  page, else `AUTH_HOME_URL` or `WithHomeURL`. Providers carry a `Title`
  for buttons. Tests swap every provider for a stand-in: an internal
  stub provided to the app before `New`, honored only with
  `APP_ENV=testing`, points them at it (D149).
- **Authorization:** typed policies, `func(ctx, U, T) bool`, checked by
  generic `auth.Authorize` (and `AuthorizeUser`, `Allows`); errors carry
  401/403 (D100).
- **Roles and permissions** (R1, package `auth/rbac`): permissions are
  `rbac.Permission` constants declared in code and passed to
  `rbac.New` with the roles built from them (`Super` for every
  permission); administrators add roles of declared permissions in the
  database (`rbac_roles`, `CreateRole`), never super (D169). Users (by
  `AuthID`, through the new `auth.CurrentID`) get roles and single
  permissions globally or in a scope, `rbac.ScopeOf("team", 42)`, one row
  each in `rbac_grants`; a global grant applies in every scope; no scope
  hierarchy; a scope's members are its grants (D170). A user's grants are
  read in one query (a second for roles of the database) once per
  operation, cached in the operation's context (`AroundOperations`), refreshed by the
  package's own writes (D171). The logged-in user is checked by
  `rbac.Authorize`/`AuthorizeIn` (401/403), `Can`/`CanIn`,
  `HasRole`/`HasRoleIn`, `Require`/`RequireIn` with `PathScope`; any user
  by `rbac.Of`; a token-authenticated request may use only the permissions
  among the token's abilities, and role checks need `*` (D172).
  `AuthorizeRole` lets a user give only roles whose permissions they have
  in the scope, `AuthorizeRolesOf` change only roles they could give
  (D173).
- **A user without a session** (A3, D177, D312): `a.WithUser(ctx, userID)` and
  `auth.WithUser(ctx, userID)` (the app's Auth from the context) give work
  done for a user outside their requests (queue jobs, commands) a
  logged-in user, loaded by ID when first asked for, with no session or
  token: `auth.Current`, policies, `rbac` checks and AI tools see them. Checking an undeclared permission is an error, not
  a no (D174). Commands: `rbac:roles`, `rbac:user`, `rbac:assign`,
  `rbac:unassign`. `examples/rbac` (`examples/teams` before v0.8) shows team and global roles.
- **Scaffolding** (B14, D145–D147, D150): `anetos make:auth` generates the
  `User` model (with `models.Users`), `handlers.Accounts` (and
  `handlers.SocialUser`), templ pages and emails (`app/mailers`),
  `routes.Auth`, the users migration, `setupAuth` (the `api_tokens` and
  `social_accounts` sets via `Runner.Add`, `auth.New`, Google and
  GitHub through `social.New`, each on once its settings are set, the
  routes) and `auth_test.go` **into the app**, where the developer owns
  them, adapted from `examples/auth` to a
  `anetos new` project. It writes nothing over existing files, adds one
  `setupAuth` call after `routes.Register` in `setup` (or prints it), and
  runs `go mod tidy`, `anetos generate` and `templ generate`. Verification and
  reset links go out with `mailer.Queue`, absolute on `APP_URL`.
  Security-critical pieces (hashing, tokens, session handling,
  throttling) stay in the library so fixes reach everyone through
  `go get -u`. Since v0.3 (M10, D237, D238): logging in leads to the
  page asked for, else `AUTH_HOME_URL`, whose default `setupAuth` sets
  in code (`auth.WithDefaultHomeURL("/dashboard")`; the setting wins); the
  layout's header shows `AccountMenu`, and `sessions.Use(a.Middleware)`
  makes every page with a session know its user.

### 15.1 Organizations, teams and isolation (designed in O1; v0.8–v0.9)

Designed with Samiul on 2026-12-09 and 2026-12-11 (issue #31; the
discussion in the project's `orgs-teams-discussion.md`, the plan in
`orgs-plan.md`). v0.8 builds the foundations (rbac, the data layer,
package `orgs`), v0.9 the generators (D439). Built so far: rbac's part
(RB1, D440–D445), the data layer's filter mechanism (DF1,
D446–D451), package `orgs` (OR1a, D452–D460; OR1b, D461–D464) and
tokens limited to a resource (TK1, D465–D468), invitations (OR2,
D469–D474) and transfer and deletion (OR3, D475–D482).

**The model** (D419). An **organization** is the tenant: one level,
never nested; whose data a row is. **Resources** (an app's projects,
say) belong to one org, and **children** of a resource (a project's
tasks) follow it. Access inside an org comes from grants of roles to
**users** and to the org's **teams** (groups of the org's users), on the
org or on a resource; a user's permissions are the union of all of them.
Teams are grantees, not levels: a team receives roles on several
resources, a user is in several teams. The precedent is Google Cloud's
IAM (bindings of a principal, a role and a resource, inherited downward,
only adding; its groups are teams). Not in the model: nested orgs or
folders, deny rules, conditional grants, teams across orgs, tokens owned
by a resource (later), billing, SSO and SCIM, joining by email domain,
a database per tenant (the backlog's "multi-tenancy").

```go
type Project struct {
	db.Model
	orgs.Owned          // org_id, set from the current org
	Name string
}
func (Project) ScopeKind() string { return "project" } // a resource

type Task struct {
	db.Model
	orgs.Owned
	ProjectID int64 `db:"project_id" orgs:"resource"` // a child of a project
	Title     string
}

projects, err := db.Query[Project](ctx).Get()                 // this org's, the ones the user may see
err = rbac.AuthorizeIn(ctx, project.Scope(), perms.EditProject) // org:3/project:7: grants on either
```

**rbac** (D420–D424; built in RB1, D440–D445):

```go
reg.DeclareTenant("org", EnterAnyOrg)              // global grants stop at an org's edge
reg.DeclareResource("project", "org", ViewProjects) // lives in an org; listed by ViewProjects
p7 := rbac.ChainOf(rbac.ScopeOf("org", 3), rbac.ScopeOf("project", 7)) // "org:3/project:7"
err := rbac.Assign(ctx, carl, p7, "editor")         // stored on project:7, tenant org:3
team, err := rbac.CreateGroup(ctx, rbac.ScopeOf("org", 3), "Auditors")
err = rbac.AssignGroup(ctx, team.ID, p7, "auditor") // its members are auditors of p7
all, ids, err := g.Visible(rbac.ScopeOf("org", 3), "project") // what lists show the user
```

- **Checks on a resource** use its **chain**, an ordinary `rbac.Scope`
  (`rbac.ChainOf(org, project)`, "org:3/project:7"), so every function
  that takes a scope (`CanIn`, `AuthorizeIn`, `RequireIn`, `Assign`,
  `AuthorizeRole`…) takes one: a grant in any of its scopes allows.
  Grants stay keyed `kind:id`: no parent table, no lookups; a resource
  that moves changes its chain, not its grants (D440).
- **Tenants and resources are declared** on the registry: the tenant's
  kind with the global permission that lets staff in, each resource's
  kind with its tenant's kind and its view permission (or open). A
  resource's scope without its tenant first is refused: a grant
  (`ErrInvalidScope`), and a check (an error, the app's bug) (D441).
- **Groups** are generic rbac, usable without orgs (an "auditors" group
  in a single-tenant app): groups, their members, and group grants in a
  table of their own, shaped as `rbac_grants`; users only, no groups in
  groups. A user's grants are their own and their groups', read once per
  operation as today (D442).
- **Visible resources** come from the kind's view permission, on the
  tenant (all of them) or on each resource (D443).
- **Roles say where they may be granted:** a role lists scope kinds
  (`org`, `project`, `global`); none means anywhere, as before. Roles
  stored in the database get the field by a migration (D444).
- **Grants and groups record their tenant** (`tenant`, "" without orgs),
  so everything in an org is one query (members, reset, purge:
  `RemoveTenant`, `RemoveUserIn`) (D445).
- **Global grants stop at an org's edge.** Inside an org's scopes, only
  the org's own grants count; site staff enter an org only with a
  declared permission (`orgs.EnterAny`), every entry audited, and then
  have their global roles' permissions there.

**Isolation** (D426–D430) is automatic and fails closed, in `db`:

- `db` gets a generic **model filter** hook (`db` can't import `orgs`):
  a filter registered for a model adds conditions from the context to
  every query, write and load. `orgs` registers two layers. **Between
  orgs:** `org_id` is the current org. **Within an org:** a resource is
  visible with a grant on it (own or a team's) or an org-wide role; a
  child follows its resource (`project_id IN (…)`, the IDs from the
  user's grants: D456). A resource kind can be marked **open**:
  every member sees it, grants still needed to change it.
- **Fail closed:** a query on an org-owned model with no current org, or
  a resource with no user, is an error, not every row. A row that exists
  but isn't visible is "not found". Inserts set `org_id` from the
  current org and refuse another; a child can't be written under a
  resource the user can't see; `Upsert`'s conflict keys and unique keys
  on owned tables include `org_id`; pivots keep both sides in one org;
  search and vector chunks are filtered. Generated migrations use
  composite foreign keys `(org_id, x_id)`, so the database refuses links
  across orgs.
- **Declarations:** `orgs.Owned` adds `org_id`; a resource names its kind
  (`ScopeKind`); a child tags the column naming its resource. Children
  at any depth carry the resource's ID directly, as every owned row
  carries `org_id`: the filter is one subquery, never a walk.
- **Outside a request:** jobs carry the org and the user (an
  `anetos.Carrier`, as the audit actor), and the user's grants are read
  again when the job runs; scheduled tasks and commands say which orgs
  they act on (`orgs.Each(ctx, fn)`: each org, no visibility limit
  inside). Escape hatches are explicit and listed by `security:check`.
- **Raw SQL** (`Raw`, `Exec`, `Join`) on an org-owned table fails
  `security:check` unless the line says why (`//anetos:unfiltered
  <reason>`).

**The filter mechanism** (DF1, D446–D451), which `orgs` plugs into:

- The hook is internal (`internal/rowfilter`; apps can't register
  filters). A resolver installed on a `*db.DB` gives each model's
  filter, once per model. A filter gives a statement's conditions (a
  column's values, or a subquery for long lists), checks a row about to
  be inserted or updated and sets the columns it owns, and names those
  columns; it refuses with an error when the context lacks what it
  needs. `rowfilter.Unfiltered(ctx)` turns filters off; apps will reach
  it only through `orgs.Unfiltered(ctx, reason)`, which logs the reason
  and which `security:check` reports (OR1, SC1) (D446).
- Filtered: queries, `Find`, counts, `Exists`, aggregates, `Pluck`,
  `Select`, both paginations, search, `Similar` and `Hybrid` (their
  candidates chosen among visible rows), bulk updates, deletes and
  restores, writes by row (a hidden row is `ErrNotFound`), inserts,
  eager loads and `WhereHas` (the related model's filter, in the running
  query's context), pivot writes (both rows visible; links to hidden
  rows left alone) (D447); `Upsert` (D448); the `unique` and `exists`
  rules (D449); vector chunks (D450). Not filtered: `Raw`, `Exec`, a
  `Join`'s SQL, and the framework's upkeep of every tenant's rows
  (`PruneAllTrashed`, `PruneChunks`) (D450).
- With no resolver, a statement costs a context lookup and an atomic
  load more, and no allocation (D451).

**Package `orgs`** (D425, D431–D438):

- **The current org is in the URL:** `ORGS_STRATEGY=path` (default,
  `/orgs/{slug}/…`, the prefix configurable; with the locale prefix
  `/{locale}/orgs/{slug}/…`) or `subdomain` (`{slug}.example.com`;
  refused with the locale's subdomain strategy). The session only
  remembers the last org, to land there after logging in. Links work,
  and two tabs can be in two orgs.
- **The slug** is permanent and unique across the site, like a Google
  Cloud project ID: lowercase letters, digits and hyphens, 3–40, a letter
  first, reserved words refused (`admin`, `api`, `www`, `new`,
  `settings`, …). It's held while the org exists, grace period included,
  and released when the org is purged. The display name is editable.
- **Members:** anyone with any access in the org (an org role, a team, a
  resource) has a row in `org_members` (`joined_at`, `invited_by`), their
  seat: created on the first access, removed with the last. Only `orgs`
  writes members and grants, in one transaction; `doctor` reports any
  that disagree.
- **Org roles:** `org-owner` and `org-admin`, granted only on an org (the
  app names them in its pages); at least one owner always (the last can't
  leave, be removed or be demoted); owners and admins manage teams; a
  team can't hold the owner role.
- **Invitations** have one of three targets: an org role, a team, a role
  on a resource. Acceptance is needed only at the org's edge: someone not
  yet in the org gets an emailed link; a member is added to teams and
  resources directly. The token is 32 random bytes stored as its SHA-256,
  single-use, expiring (7 days); lookups are rate-limited; the page sends
  `Referrer-Policy: no-referrer`. The link opens the app's page (an
  SPA's route), which shows a short summary and accepts through the API
  once the visitor has logged in; signing up with the invited email
  verifies it. Social log-in accepts when the provider's verified email
  is the invited one; otherwise the invitation is refused (a setting
  allows any logged-in user). The inviter must be allowed to grant that
  role there (D173), checked again at acceptance. Creating orgs and
  inviting need a verified email.
- **Ownership transfer** resets the org's access: every grant, team,
  member, pending invitation and resource token goes; the new owner is
  the only owner; the data stays. Steps: the owner starts it (seeing what
  will be removed, typing the slug); any one other owner approves, when
  there is one (a setting); the recipient accepts (a verified email; two-factor if the
  app requires it); the owner confirms again; after a waiting period (24
  hours, a setting), during which either side or any owner can cancel, a
  queued job resets. Each step asks for the password again (and the
  two-factor code when on), is audited and emailed to both sides and to
  every owner and admin; the offer expires after 7 days;
  `BeforeTransfer` can refuse.
- **Deletion:** started like a transfer (an owner, the password, the
  slug; one other owner's approval when there is one); the org is soft
  deleted for a grace period (30 days, a setting), "not found" to
  everyone, restorable by its owners; invitations, a pending transfer and
  resource tokens end at once and members are emailed. Then a scheduled
  job purges the org's rows in every owned table, its grants, teams and
  members (a hook for the app's files and outside services); the audit
  log stays. A user who is the last owner of an org with other members
  can't delete their account until they transfer or delete it.
- **Personal org:** created for each user by default (a setting turns it
  off); a generated slug (`u-` and random characters, so no username
  shows), a name from the catalog, renamable; not transferable, deleted
  with the user. No limit on creating more orgs by default; a setting
  and a `BeforeCreate` hook for apps that limit or charge.
- **Tokens:** an org has none. A user's API token can be limited to one
  resource, never above the user's permissions there; tokens owned by a
  resource (as Google Cloud's service accounts) come later.

**How `orgs` is built** (OR1a, D452–D460; OR1 split in two, Samiul's
choice, D452):

```go
o, err := orgs.New(app)                       // tables, roles, filters, carrier, settings
err = o.Own(Project{}, Task{}, Tag{})         // the org-owned models, checked at setup
org, err := orgs.Create(ctx, "acme", "Acme")  // the current user becomes its owner
err = orgs.Assign(ctx, org, carl, project.Scope(), "editor") // the grant and carl's seat
in := o.Group(loggedIn)                       // /orgs/{org}/…, or {org}.example.com
in.Get("/projects", h.Projects).Name("projects.index")
u, err := orgs.URL(ctx, org, "projects.index") // a link into an org from outside it
```

- **Owners and admins hold every permission in their org**, the app's
  included (Samiul's choice): `org-owner` is a super role given only on
  an org; `org-admin` the same but for the owner-only permissions
  (deleting and transferring the org), with rbac's new `Role.Except`;
  only owners make or remove owners, as `rbac.AuthorizeRole` lets only a
  super role give one. `orgs` declares its permissions (`orgs.EnterAny`,
  `orgs.Manage`, `orgs.ManageMembers`, `orgs.Delete`, `orgs.Transfer`)
  and roles on the app's registry (`Registry.DeclareRoles`). A super role
  counts only where its `In` lets it be given, so a role stored under
  the same name before, given globally, makes no one a super user (D453).
- **Grants in an org go through `orgs`:** `orgs.Assign`, `Unassign`,
  `Sync`, `RemoveMember`, `RemoveResource` (a deleted resource's grants)
  and `RemoveUser` write the grants and the seat in one transaction; rbac
  refuses a write in an org's scopes made directly, and `CreateRole` and
  `DeleteRole` of a role given in one (the app's bug, pointing to
  `orgs`), so the two can't drift. The seat comes with the first grant or
  group, and goes with the last; the last owner can't lose the role,
  leave or be removed (`orgs.ErrLastOwner`). Each change locks the org's
  row first and reads owners and access with locking reads, so two at
  once can't leave an org without an owner, whatever the transaction
  read before (MySQL's snapshot) (D454).
- **The org-owned models are listed** (`o.Own`), so their declarations
  are checked when the app starts (the resource kind declared, the
  child's resource column) and the validation rules find a table's
  filter by name; a model embedding `orgs.Owned` but not listed fails
  every query, naming the fix (D455).
- **The filters:** an owned model's rows are the current org's
  (`org_id`); a resource's, the IDs `Grants.Visible` gives (all of them
  with an org-wide role), as `IN (…)` values converted to the key's
  type, not a subquery: rbac has them loaded, and a subquery would
  repeat its rules in SQL (a user with thousands of separate grants on
  one kind should get an org-wide role or a team instead); a child's,
  those whose resource is visible (the column `orgs:"resource"` tags,
  the kind from its name, `project_id`, or the tag's `resource=board`).
  Inserts get `org_id`; another org's is refused, and so is a child
  under a resource the user can't see or that isn't the org's (checked
  in the resource's table when it's listed); a bulk update can't set a
  child's resource column. With no current org every owned model fails,
  and with no user every resource and child; a struct mapping an owned
  table without embedding `orgs.Owned` fails too, and the validation
  rules find a table's filter whatever its case or schema prefix (D456).
- **The current org:** `o.Group(r)` is the org's router: `/orgs/{org}`
  under r (`ORGS_PATH_PREFIX`), or, with `ORGS_STRATEGY=subdomain`, r
  for the hosts under `APP_URL`'s. Its middleware finds the org by its
  slug and answers 404 to anyone without a seat in it (no probing of
  slugs), but staff holding `orgs.EnterAny`, logged. Route URLs fill
  `{org}` from the current org (`web.Router.ParamFromContext`), so
  handlers and templates never pass it; `orgs.URL` links into an org
  from outside it, under either strategy; other routes' `{org}` is never
  filled. With the subdomain strategy the org's routes answer on every
  host (404 off an org's), so the app's own site can't have the same
  paths. The session remembers the last org (`orgs.Last`) (D457).
- **Outside a request:** `orgs.As(ctx, org, userID)` (seeders, tests,
  commands), `orgs.Each(ctx, fn)` (each org; no user, so no visibility
  limit), `orgs.Unfiltered(ctx, reason)` (logged with its caller); jobs
  and async listeners carry the org and the user (the `orgs` carrier):
  when they run, the user must still have a seat (or hold
  `orgs.EnterAny`), and their grants are read again; an API token's
  abilities aren't carried, so the work has the user's grants (D458).
- **Migrations:** `orgs.Migrations()` (`orgs`, `org_members`);
  `orgs.OwnedColumns(t)` adds `org_id` (a foreign key to `orgs`, an
  index) and a unique `(org_id, id)`; `orgs.References(t, "project_id",
  "projects")` the composite foreign key `(org_id, project_id)`, so the
  database refuses a link across orgs (D459).
- **The admin until AD2:** staff holding `orgs.EnterAny` see every
  org's records of an org-owned model, with an Org column, unfiltered
  and logged; others don't see the resource, nor the activity entries
  about orgs and their records (Samiul's choice). Records of an
  org-owned model aren't created there until AD2 asks for the org (D460).

**The rest of `orgs`** (OR1b, D461–D464; Samiul's choices):

```go
team, err := orgs.CreateTeam(ctx, org, "Auditors")
err = orgs.AddToTeam(ctx, org, team.ID, carl)                 // members only
err = orgs.AssignTeam(ctx, org, team.ID, project.Scope(), "viewer")
personal, err := orgs.CreatePersonal(ctx, userID, "Personal") // at sign-up
err = db.Create(orgs.In(ctx, org), &Project{Name: "Seeded"})  // seeders, commands
```

- **Personal orgs** are created by the app when a user registers
  (`orgs.CreatePersonal`, which `make:auth` will call in v0.9), and for
  users from before by `orgs:personal`, which walks the users the app
  gives (`o.SetUsers`); `ORGS_PERSONAL=false` turns them off. The slug
  is generated (`u-` and ten random letters and digits; other orgs can't
  take a `u-` slug). Its user always stays its owner: others may join
  it, even as owners, but can't remove or demote them. A personal org
  is deleted with its user (`orgs.RemoveUser`) and purged at the next
  `orgs:run-due` (D461, D481).
- **Teams** are rbac groups whose tenant is the org, managed only
  through `orgs` (`CreateTeam`, `RenameTeam`, `DeleteTeam`, `AddToTeam`,
  `RemoveFromTeam`, `AssignTeam`, `UnassignTeam`, `SyncTeam`, `Teams`,
  `TeamsOf`, `TeamMembers`) by those holding `orgs.ManageTeams` on the
  org (owners and admins; the app can give it in a role). Only members
  join a team directly; a team can't be an owner; a member whose last
  access was a team loses their seat with it (D462).
- **Events and audit:** every change emits an event (`OrgCreated`,
  `OrgRenamed`, `MemberAdded`, `MemberRemoved`, `RolesChanged`,
  `TeamCreated`, `TeamRenamed`, `TeamDeleted`, `TeamMembersChanged`,
  `StaffEntered`, once per session and org) when the app has an event
  bus, and is written to the audit log (`orgs.<what>`, the org as
  subject, `orgs.As`'s user the actor outside requests) in the change's
  transaction when it has one; a change that changes nothing emits
  nothing, and an On listener's error undoes the change (D463).
- **The framework's own code with filters on:** `ai:embed` embeds every
  org's records (upkeep, unfiltered); `search:reindex` rebuilds index
  columns through the schema, untouched by the filters; seeders,
  factories and commands work in an org with `orgs.In` (no user, no
  visibility limit, as `Each`); the admin as D460 says, its deletion of
  a user through `orgs.RemoveUser`, and roles in an org's scope refused
  in its user pages with a message until AD2; the commands `orgs:list`,
  `orgs:show`, `orgs:assign`, `orgs:unassign`, `orgs:personal` (D464).

**Tokens limited to a resource** (TK1, D465–D468; Samiul's choices):

```go
limit, err := orgs.LimitTo(ctx, org, u.AuthID(), project.Scope()) // checks the project and the user
plain, _, err := a.CreateToken(ctx, u, "deploy", []string{"deploy"}, 90*24*time.Hour, limit)
```

- **What a token is limited to:** one resource of an org, never the org
  itself, stored as the resource's chain in `api_tokens.limited_to` (auth's
  second migration; `auth.LimitTo` is the option, `orgs.LimitTo` gives it
  after checking that the resource is the org's and that the user has a
  seat and sees it) (D465).
- **Where it works:** in its org's routes only. `orgs.Group` enters the
  org (`internal/tokenscope`), and anywhere else `auth.Current`,
  `CurrentID` and `User` refuse the token's user (`auth.ErrTokenScope`,
  403); `a.Require` and `auth.RequireAbilities` let it through, since
  they give out no user and come before the org's middleware. At
  another org's URL it gets 404, and never enters as staff, nor does work
  it started (D466).
- **What it sees and does there:** rbac limits its grants to the
  resource's chain (`Grants.LimitTo`): no global check, none on the org,
  `Visible` lists only that resource, and within it the user's own
  grants, never more. The filters then show the resource and its
  children and none of the org's own data (Samiul's choice), and refuse
  a new resource, a row of the org's own and a child without the
  resource; `orgs.As` keeps the limit (`In`, `Each` and `Unfiltered`, the
  app's escape hatches, lift it), and it creates no org. A token it
  creates is limited to the same resource, with none of abilities it
  lacks and expiring no later. Within the org, code that asks only who
  the user is (`auth.Current`, policies, the user's records that aren't
  org-owned) still gets the user (D466).
- **When it goes:** with its user's seat in the org (`RemoveMember`, the
  last grant taken away, `RemoveUser`) and with the resource
  (`RemoveResource`), through `auth.RevokeTokensIn` (Samiul's choice);
  OR3's transfer and deletion call it too. A member who loses the
  resource but keeps a seat keeps the token, which allows nothing until
  their access comes back (D467).
- **Work it starts:** the org's carrier keeps the limit for jobs and
  async listeners (the filters stay limited), and queued AI replies keep
  it with the token's abilities (`auth.WithLimitTo`); checks by
  `rbac.Of` in a job aren't limited, as abilities aren't (D458) (D468).

**Invitations** (OR2, D469–D474; Samiul's choices):

```go
o.SetContacts(func(ctx context.Context, id string) (orgs.Contact, error) { … }) // addresses: auth doesn't know them
inv, err := orgs.Invite(c, org, "ada@example.com", orgs.Target{Scope: rbac.ChainOf(org.Scope(), project.Scope()), Roles: []string{"editor"}})
o.InvitationRoutes(api) // POST /invitations/lookup, accept, decline; GET /invitations
```

- **An invitation** gives one target (roles on the org or a resource, or
  a team), to one address, in `org_invitations`: a 32-byte token in the
  email's link (after `#` by default, `ORGS_INVITE_URL`, so it stays out
  of access logs and referrers), stored as its SHA-256, single-use,
  expiring after `ORGS_INVITE_TTL` (7 days); a second invitation of the
  address into the org replaces the first, if the inviter could revoke
  it. Addresses compare with ASCII letters in lowercase and every other
  character as it is (Unicode folding would match other addresses).
  `orgs` doesn't know a member by their address, so a member who accepts
  just gets the target (D469).
- **Who invites:** holders of the new `orgs.invite` permission
  (`InviteMembers`; owners and admins, and roles the app gives it, a
  project's lead on that project), checked where the target is, who could
  give it themselves (rbac's new `Grants.AuthorizeRole` and
  `AuthorizeGroup`, D173) and have a verified address. The same checks
  run again at acceptance, on the inviter's grants then (Samiul's choice)
  (D470).
- **Accepting** needs a logged-in user whose verified address is the
  invited one (`ORGS_INVITE_ANY_EMAIL` lifts it for the link); it gives
  the seat (invited by the inviter) and the target in one transaction,
  the invitation read again locked, so it is used once. Declining needs
  only the link. The app gives the users' addresses (`o.SetContacts`);
  with them, creating an org needs a verified address too, and a user
  sees their pending invitations by address (`orgs.InvitationsFor`,
  accepted or declined by ID, any other ID "not found"; Samiul's
  choice). `orgs.InvitedEmail` lets a registration through the link mark
  the address verified, which makes the link work for whoever holds it
  while the address has no account (D471).
- **The email** is `orgs`' own (`orgs.InvitationMail`, the framework's
  catalog `orgs.invitation.*` in the inviter's language), queued when the
  app has a queue, linking to `ORGS_INVITE_URL`; `o.SetInvitationMail`
  replaces it (Samiul's choice) (D472).
- **The invitee's endpoints** (`o.InvitationRoutes`): the token in the
  body, rate-limited per client IP, `no-referrer`; managing an org's
  invitations (`Invite`, `ResendInvitation`, `RevokeInvitation`,
  `Invitations`) stays Go functions until v0.9 generates its pages
  (Samiul's choice) (D473).
- **The rest:** events and audit entries (`orgs.invitation_*`, resending
  included, never the token; a queued email's job holds the link until
  it is sent), `orgs:invitations:prune`, invitations deleted with their
  resource or team, refused to a token limited to a resource; OR3 ends an
  org's pending invitations at transfer and deletion (D474).

**Transfer and deletion** (OR3, D475–D482; Samiul's choices):

```go
if err := a.Reauthenticate(c, in.Password, in.Code); err != nil { // in this request
	return err
}
change, err := orgs.StartTransfer(c, org, in.To, in.Slug) // then ApproveChange, AcceptTransfer, ConfirmTransfer
change, err = orgs.StartDeletion(c, org, in.Slug)         // nil change: deleted at once
```

- **Proof in the step's request:** every step but canceling needs the
  user to have proven who they are in that same request
  (`auth.Reauthenticate`: the password, and the two-factor or a recovery
  code when on; `auth.Reauthenticated`), never a confirmation from
  earlier; `orgs.As` can't take a step (Samiul's choice) (D475).
- **A transfer** (`org_changes`, one pending change per org): an owner
  starts it, typing the slug, to a user with a verified address (by ID;
  no token in a link: they accept while logged in, `TransfersFor` lists
  their offers); another owner approves when there is one
  (`ORGS_CHANGE_APPROVAL`; refused once the starter no longer owns
  it); the recipient accepts; the owner confirms;
  after `ORGS_TRANSFER_WAIT` (24 hours) `RunDue` carries it out. Unless
  confirmed, it lapses after `ORGS_CHANGE_TTL` (7 days); the starter,
  the recipient or any owner cancels it until it happens.
  `BeforeTransfer` runs at the start and at the end; a personal org isn't
  transferred (D476).
- **Carrying it out** checks again that the starter still owns the org,
  the recipient's address is verified and the hook agrees, else the
  transfer ends (another error, the contacts unreachable, is tried at
  the next run); then every grant, team, seat, invitation and limited
  token of the org goes, and the recipient is its only owner. The data
  stays (D477).
- **Deletion** waits for approval as a transfer does; then the org is
  soft-deleted (`deleted_at`, `purge_at`): "not found" to `Find`, `Of`,
  `Each`, the org's routes and carried work; its invitations, pending
  change and limited tokens end; its members are emailed. Its owners
  list it (`DeletedOrgs`) and restore it (`Restore`) until
  `ORGS_DELETE_GRACE` (30 days), never after (the purge may have begun)
  nor a personal org; its grants wait meanwhile (D478).
- **The purge** (`RunDue`, past the grace): `BeforePurge` first (an
  error retries at the next run), then the org's rows in every table
  listed with `Own` (children, the rest, resources; a table others still
  point at is tried again after them, each try in a savepoint), its grants, teams,
  seats, invitations, change and tokens, and the org, whose slug is free
  again; the audit log stays. `orgs:run-due` runs hourly in the app's
  schedule when it has a scheduler, on one server and without overlap
  when the app has a cache (D479).
- **Emails:** `orgs.Notice` for each step (thirteen kinds, the framework's
  catalog `orgs.notice.*`), to the owners and admins and the recipient
  where they take part, every member for a deletion; replaceable with
  `SetNoticeMail`; sent once the step's transaction (the caller's)
  commits, as an invitation is; a failure is logged, the step stands
  (Samiul's choice) (D480).
- **Deleting a user** (`RemoveUser`) deletes their personal org (purged
  at the next run) and the orgs where they are the only member,
  restorable by staff during the grace (`orgs:restore --owner=…`;
  Samiul's choice), and ends the transfers they take part in; the last
  owner of an org with others is still refused. It locks every org the
  user is in, owns or takes part in a change of, by ID, and tries again
  if that set grew meanwhile (D481).
- **Owners can't skip the approval** by demoting the others or adding
  an accomplice first: making someone else an owner (`Assign`, `Sync`,
  an invitation) or taking their owner role away (`Unassign`, `Sync`,
  `RemoveMember`) needs the acting user's proof in the request (not
  through `orgs.As`; leaving needs none), and emails every owner and the
  user (`owner_added`, `owner_removed`; not a new org's creator); a new
  owner of an org that had one can neither start nor approve a change for
  `ORGS_CHANGE_TTL` (`org_members.owner_since`; an approval also needs
  its starter settled); after someone takes another's owner role away,
  no transfer or deletion starts for as long, or until the removed owner
  would have been settled if they were new (`orgs.owner_removed_at`;
  `ErrOwnersChanged`, 409). None of this applies with
  `ORGS_CHANGE_APPROVAL=false`, which has no approval to bypass. Code
  without an acting user (seeders, commands) is unchanged (D482).

**Checks** (SC1, D483–D488; Samiul's choices):

- **SQL written by hand is refused at run time** when it names an
  org-owned table, outside `orgs.Unfiltered`: `db.Raw`, `db.Exec`, and a
  query's own SQL (`Join`, `WhereRaw` and `db.SQL` conditions at any
  depth, `OrderRaw`, `db.Select`'s terms, `SetRaw`), with or without a
  current org (`orgs.ErrRawSQL`). `orgs` installs a guard with its
  resolver (`rowfilter.Guard`); `internal/sqlscan` finds the tables
  where SQL names them: every table reference of a `FROM`, `USING` or
  `UPDATE` clause (its list, joins, parentheses), and the table after
  `JOIN`, `INTO`, `INSERT`/`REPLACE` (MySQL's `INTO` is optional),
  `TRUNCATE`, `COPY` and the statement `TABLE`, reading strings,
  comments and quotes as the app's database does (MySQL's `/*! … */`,
  `-- ` and `#`; Postgres's dollar quotes and `E''`; SQLite's
  brackets). The results are kept per statement (4,096 of them). DDL
  (`CREATE`, `ALTER`, `DROP`) names no table there. A column named
  after a keyword (`EXTRACT(DAY FROM due)`) is taken for a table: a
  refusal names it. Strings that are SQL are read too (`PREPARE … FROM
  '…'`, `DO $$…$$`, `EXECUTE '…'`, Postgres's `*_to_xml` and `dblink`
  functions), and MySQL also with `ANSI_QUOTES` and
  `NO_BACKSLASH_ESCAPES`. It catches mistakes in the app's SQL, not
  SQL written to get past it. Migrations run without filters, so the
  guard too; seeders keep them (`orgs.In`) (D483).
- `orgs.As`, `In` and `Each` filter again, even from a context of
  `orgs.Unfiltered` (D488).
- **The static check** (D429): the tool's analyzer records each SQL
  sink whose SQL is constant, with the tables it names, its line's mark
  (`//anetos:unfiltered <reason>`, on the line or alone on the line
  above) and whether its context comes from `orgs.Unfiltered` in the
  function, and each `orgs.Unfiltered` call with its reason; it passes
  them to the app in the findings file (`sites`, internal). The app's
  `orgs.raw-sql` rule compares them with `o.OwnedTables()`: unmarked SQL
  on an owned table is a problem (D484).
- **Escape hatches are notes at every level** (`orgs.unfiltered`): each
  `orgs.Unfiltered` call and each marked line on an owned table, with
  its reason; a reason that isn't a constant is a warning (D485).
- **doctor's `orgs` check** (booted, security): grants or team
  memberships in a live org without a seat (problem), seats without
  either (warning), live orgs without an owner (problem), owned tables
  without `org_id` (problem), unique keys of owned tables without
  `org_id`, primary keys apart (warning, D448) (D486).
- `source.owner` skips models embedding `orgs.Owned`: the filters check
  access (D487).

**Examples and docs** (E8, D489–D494; Samiul's choices):

- `examples/teams` becomes `examples/rbac`, unchanged (rbac by hand;
  "team" now means a group in an org) (D489).
- `examples/orgs` is a web app: `anetos new` and `make:auth`, then
  package `orgs` by hand, with templ pages and plain forms: personal
  orgs made at registration, the user's orgs page (invitations,
  transfer offers, deleted orgs to restore), projects (made with
  `make:crud`, moved into the org) and their tasks, members, teams,
  invitations into the org, a team or a project, the link's page posting
  the token after `#`, transfer and deletion with the password in each
  step's request, a token limited to a project and its API routes, a
  demo seeder. `isolation_test.go` calls every route of an org's as
  another org's owner (404 at the org's URL, and at their own with its
  IDs), a member without the grant (403, or 404 for a project they can't
  see) and one with it, and fails for a route of the org's it doesn't
  list; `flows_test.go` runs invitations, transfers (canceled at each
  step) and deletions (restored, purged) end to end; both on SQLite,
  PostgreSQL and MySQL, in CI too (Samiul's choice: web pages; the JSON
  side is the docs reader's) (D490).
- The docs: the concept page (`concepts/organizations.md`), three guides
  in a group of their own (`add-organizations.md`,
  `org-invitations.md`, `org-transfer-and-deletion.md`), the reference
  (`reference/orgs.md`), the glossary's words (org, member and seat,
  owned/resource/child, team, personal org, current org) and the
  upgrade guide's section on adding orgs to an app (Samiul's choice:
  three guides) (D491).
- Exit check: two docs-only readers, one building a small org API from
  the guides on the three databases, one upgrading a v0.7 app that uses
  rbac by `upgrade/v0.8.md`; then an audit (Samiul's choice) (D492).
- A new org's first owner takes no proof: `orgs.CreatePersonal` in a
  request of another user (an administrator creating accounts, a
  logged-in user registering someone) no longer fails with
  `auth.ErrNotReauthenticated`, as no one else's owner role changes
  (reader 1) (D493).
- doctor's `orgs` check reports an owned table's `org_id` that takes
  NULL (problem: no one sees a row without an org) or lacks its foreign
  key to `orgs` (warning); the upgrade guide shows the three migrations
  that make an existing table org-owned (reader 2) (D494).

**The generators** (v0.9; GEN1, designed 2026-12-13, D495–D513;
Samiul's choices unless marked):

- v0.9's work packages are GEN1 (the web and api stacks, in two parts:
  GEN1a `make:orgs` and `make:auth`'s hooks, GEN1b org-owned
  `make:crud`), GEN2 (the Inertia stacks), GEN3 (the SPAs), AD3 (the
  admin), E9 and R9: the plan's G1–G3 and AD2 were already the GCS
  driver's and the admin dashboard's IDs (D495).
- `make:auth` writes `app/handlers/accounts.go`, whose `userCreated`
  runs in the transaction that creates a user (registration, social
  sign-up) and `deletingUser` in the one that deletes an account; both
  do nothing. `make:orgs` fills them (the personal org;
  `orgs.RemoveUser`) when the file is as `make:auth` wrote it, writes
  them where it is missing (a project from before v0.9) and prints where
  to call them, and otherwise prints what to put in the app's own
  (D496).
- `make:orgs` needs `make:auth`. It writes `orgs.go` (`setupOrgs`,
  called after `setupAuth`: the rbac and orgs migrations, `rbac.New`
  with the app's roles, `orgs.New`, the contacts and users functions,
  the routes), `app/access` (permissions and the `member` org role,
  which `make:crud --org` adds to), `routes/orgs.go`, the handlers, the
  English text (`locales/en/orgs.yaml`), the prune job in the schedule
  and the tests: one calling every route of `routes/orgs.go` as another
  org's owner, a member and an admin (failing for a route it doesn't
  call), and the flows (invitations, transfer, deletion) end to end.
  Personal orgs are on; `--no-personal` leaves them out. On an Inertia
  stack it refuses until GEN2; in an API project with an SPA it writes
  the endpoints and says the SPA's pages come with GEN3 (Claude's calls)
  (D497).
- The emails stay package `orgs`' (translated, D472, D477); the app
  replaces them with `SetInvitationMail` and `SetNoticeMail` (D498).
- The web stack's pages are `examples/orgs`' without its projects: the
  user's orgs (create, invitations, transfer offers, deleted orgs to
  restore), members (roles, remove, leave, invite), teams, the
  invitation link's page, the org's settings (rename, transfer, delete,
  each step with the password and code in its request), the org's first
  page at `/orgs/{org}/overview` (not the org's bare path: with the
  subdomain strategy it would be the app's `/`). Logging in leads to
  `/orgs/enter`, which goes to the last org (`orgs.Last`), else the
  personal org, else `/orgs`; the layout's nav becomes `@mainNav`: in an
  org, its name, its pages and a link to switch orgs (Claude's calls)
  (D499).
- The api stack's endpoints are the same under `/api/v1`: `/orgs`,
  `/orgs/{org}` and `/orgs/{org}/…`, the invitee's endpoints
  (`o.InvitationRoutes`), `openapi.json` rewritten; managing orgs, and
  joining one through an invitation, takes a token with every ability
  that isn't limited to a resource (`fullTokens`: TK1's tokens would
  otherwise see the org's members, and a narrow token join an org);
  requests without a token (the SPA's session, an invitation's token
  alone) go through; the steps take `password` and `code` in the body; `orgs`'
  errors answer 422 on a field; `ORGS_INVITE_URL` is set to the client's
  `/invitations#{token}` (Claude's calls) (D500).
- `make:crud <Model> … --org` (GEN1b) makes a resource kind with three
  roles of its own (`<kind>-manager`, `-editor`, `-viewer`, given only
  on that kind); its pages or endpoints give and take those roles to
  members and teams, invite by email to the one resource, and create
  API tokens limited to it (the password confirmed). `--parent=<Model>`
  makes a child at any depth (each row carries its resource's ID and
  its parent's); `--org=open` an open kind (every member sees it);
  `--org=shared` org-owned data that isn't a resource (D501).
- The cli tests generate a web and an api project, run `make:auth`,
  `make:orgs` (and in GEN1b `make:crud --org` with children), and run
  the generated tests on SQLite, and on PostgreSQL and MySQL when the
  stack tests' databases are set; `examples/bookmarks` (checked against
  the API templates) gets `make:auth`'s hooks file; `examples/orgs`
  stays the by-hand example (Claude's call) (D502).
- `make:orgs` and `make:admin` work in either order: after `make:admin`,
  whose `admin.go` calls `rbac.New`, `make:orgs` gives that call
  `app/access`'s permissions and roles, `setupOrgs` takes rbac's
  registry, and `setupOrgs` runs after `setupAdmin`; after `make:orgs`,
  `make:admin` sets up no roles (as with any app calling `rbac.New`) and
  calls `setupAdmin` after `setupOrgs` (Claude's call) (D503).
- GEN1b's details (designed 2026-12-13): a child's pages follow
  `--nesting=shallow|full|inline` on each `make:crud` run, shallow by
  default (the list and its form under the parent, `/projects/7/tasks`;
  the child's own pages at its path, `/tasks/12`); `full` puts every
  page under the whole chain (`/projects/7/tasks/12/edit`); `inline`
  lists and adds children on the parent's page, with an edit page each;
  no project-wide setting (Samiul's choices) (D504).
- A child kind gets its own permissions (`tasks.view`, `.create`,
  `.edit`, `.delete`), checked on its resource's chain and added to that
  resource's three roles (manager all, editor all, viewer view), for the
  app to tune; a child is still visible only with its resource (the
  filter), and its permissions narrow that further (Samiul's choice)
  (D505).
- `--org=shared` data is read by every member and changed with an org
  permission `<table>.manage`, which the `member` role holds by default
  (owners and admins hold every permission) (Samiul's choice) (D506).
- Creating a resource takes `<kind>.create`, which no app role holds by
  default: owners and admins create them, and an app gives members the
  permission in `app/access`; the creator becomes the resource's
  manager (Samiul's choice) (D507).
- Claude's calls: `--parent` needs an org-owned parent (resource,
  open resource or child), nesting without orgs being out of scope;
  children are deleted with their parent by their foreign key
  (`CascadeOnDelete`), and a deleted resource's grants and limited
  tokens by `orgs.RemoveResource`; the resource's routes file is called
  from `routes/orgs.go`'s `o.Group`; in the api stack, `inline` is
  `shallow` (no pages), and a resource's routes take tokens limited to
  it (not `fullTokens`); the Inertia stacks refuse `--org` and
  `--parent` until GEN2 (D508).
- In the web stack a resource's page keeps its card creating API tokens
  limited to it, though `make:crud` makes no JSON routes there: the
  token works in the org's API routes the app adds (the guide says so),
  as in `examples/orgs` (Samiul's choice, at GEN1b's build) (D509).
- Built (Claude's calls): each kind's permissions and roles are in
  `app/access/<table>.go`, whose `init` appends them to
  `access.Permissions` and `access.Roles`; a child's permissions are
  added to its resource's role literals there (an open resource's
  children's view permission to the `member` role too, as every member
  sees an open resource); an open kind declares no view permission; the
  helpers every kind shares are written with the first one
  (`org_routes_test.go`; a resource's `org_resources` handlers, view
  types, cards and text) (D510).
- Built (Claude's calls): `shallow` puts a child's list under its
  parent's own path whatever the parent's nesting
  (`/tasks/12/subtasks`); an `inline` child has no page, so it can't be
  a parent; a child of a `full` child is `full`; `full` pages find each
  id of the URL in the one before it (a URL mixing two chains is a 404);
  a parent's page shows its children through a component of the child's
  views (`@ProjectTasks(row)`, added above the page's marker line), which
  for `inline` loads them itself, so the parent's handler stays as it
  was; a child's test starts from its parent's world
  (`new<Parents>World`), which `make:crud` requires (D511).
- Built (Claude's calls): in the api stack the kinds are routed in
  `routes/orgs.go`'s `res` group, `o.Group(api.Group("", a.Require))`,
  added with the first kind; a resource's people, invitations and
  tokens take `fullTokens`, and creating a token takes the password (and
  code) in its body; abilities aren't checked on the routes, as rbac
  caps a token's permissions by its abilities (D512).
- After review112 (Claude's calls): reading an open resource or shared
  data through the API takes the token ability `<table>.view`
  (`Read<Models>`), as those reads check no permission; loading a
  child's URL checks each parent that is a child for its own view
  permission, so taking a child's view off a role hides its descendants
  too; a child's parent column is the one marked `// its parent` (a
  field naming another model's id is refused, as are `owned`, `scope`,
  `scope_kind` and a table whose catalog key exists) (D513).
- GEN2 (designed 2026-12-14) gives the react, vue and svelte stacks
  `make:orgs` and org-owned `make:crud`, in three parts by framework:
  GEN2a React (with the Go changes), GEN2b Vue, GEN2c Svelte, as V3 and
  the SPAs went (Samiul's choice) (D515).
- CI gets an `orgs` job per framework, side by side as the kits jobs:
  a project with `make:auth`, `make:orgs` and `make:crud --org` kinds
  (children shallow, full and inline, open and shared kinds),
  installed, type-checked and built, its Go tests run; the frontend
  job's time stays as it was (Samiul's choice) (D516).
- Claude's calls: the Go is GEN1's (handlers, routes, `app/access`,
  tests), from the same templates with Inertia's renders (pages
  declared with `page[P]` and their props) in place of templ's, as
  `make:auth` and `make:crud` do (D371); the generated tests assert the
  page and its props where the web stack's assert HTML (D517).
- Claude's calls: an Inertia page for each templ page, at the same
  URLs: the user's orgs, an org's overview, members, teams, a team,
  settings (transfer and deletion, each step with the password in its
  request), the invitation link's page (its token read from the URL's
  fragment by the page), and a kind's pages; a resource's page keeps its
  card creating tokens limited to it (as D509) (D518).
- Claude's calls: in an org, the shared props carry it (`org`: its
  slug, name and whether it is personal); `make:orgs` patches the Layout
  to show the org's nav (`MainNav`) as the web stack's `@mainNav` does,
  and `make:crud --org` adds a kind's link to it (D519).
- Claude's calls: a parent's page gets its children through props:
  `make:crud --parent` adds a field to the parent's page props and its
  loading to the parent's handler (at marker lines the parent's
  generated code has), and the child's component to the parent's page
  (D520).
- Claude's calls: the pages use the framework's existing `ui`
  components, so every CSS kit styles them; a component a page can't
  do without is added to all six kits, which the kits jobs build
  (D521).
- Claude's calls: the cli tests generate a react project with
  `make:auth`, `make:orgs` and `make:crud --org` kinds and run its Go
  tests without Node (the Go is the same for the three stacks); the
  frameworks' pages are type-checked and built in the `orgs` jobs, and
  checked in a browser before each part's commit (D522).
- Built (GEN2a, Claude's calls): `routes.ts` makes optional the
  parameters a route's URLs fill from the request
  (`web.RouteInfo.Filled`, from `ParamFromContext`), and
  `setRouteParams` gives `route()` their values, which the Layout sets
  from the shared `org` after `setRoutePrefix`, so the pages' links fill
  `{org}` as `web.URL` does. The paths are the router's when `go run .
  types` runs: an org's routes depend on `ORGS_STRATEGY` there, which
  the docs say to set to the deployed one (a known limit) (D523).
- Built (Claude's calls): the pages' props carry what they show in the
  page's language (role names, what an invitation gives, a pending
  step, dates) and the URLs of the links and buttons the user's roles
  allow, computed with the server's own checks (`editUrl`, `deleteUrl`,
  `newUrl`, the people cards' URLs; empty for those it would refuse);
  links into an org from outside it come from `orgs.URL`, and a
  redirect to another host (`ORGS_STRATEGY=subdomain`) goes through
  `inertia.Location` (`toOrg`) (D524).
- Built (Claude's calls): the shared props get `error` (the `error`
  flash the org handlers set), and the org routes' group has
  `web.CSRF(web.WithXSRFCookie())` and `inertia.Middleware`, so a first
  visitor's invitation link posts; `GET /invitations/open` (a reload of
  the invitation's page) goes back to `/invitations`; pages holding a
  token (the invitation's, a token just created) encrypt their history
  entry (`inertia.EncryptHistory`), which browsers allow over HTTPS or on
  `localhost` (the guide says so), and the generated tests check it (D525).
- Built (Claude's calls): a child's section is the parent's props field
  `<Models>Section` (`json:"<models>Section"`, never a field the parent
  has, such as a resource's `people`), added before the line
  `make:crud --parent adds the children's props here.` of the parent's
  `<table>_pages.go`, loaded before `make:crud --parent loads the
  children here.` in its `Show`, and shown before the page's marker; Go
  edits are gofmt'd keeping CRLF (D526).
- Built (Claude's calls): the generated tests' Inertia assertions read
  the page's props (`orgSees`: as JSON, keys sorted, without the
  `messages` prop, which holds every catalog string); the cli tests run a
  react org project's Go tests, and `TestOrgsFrontend` (`make
  test-orgs`, CI's `orgs` jobs) builds and type-checks its pages (D527).
- Built (GEN2b, Claude's calls; nothing left to Samiul, D515–D522
  covering it): the vue stack's org pages are the react stack's as Vue
  components, a component a file (a table row's `InlineProof` apart from
  `ProofFields`), with the pages' named props types (`MembersProps`);
  a parent's page uses a child's section by its prop's name
  (`<TasksSection :section="tasksSection" />`); `make:orgs` takes the
  layout's `NavLink` import out once `MainNav` has taken its only use (an
  unused import fails `vue-tsc`). `NavLink`'s link follows the page's
  props, which every visit replaces, so the org's links change with the
  org (checked in a browser, between two orgs, without a full load).
  Review115: the Bulma `Select` gave its attributes to its wrapper (now
  to the `<select>`, as `Checkbox` does), and the members page's role
  form reset its select to the old role after a change (both stacks now
  reset only the password and code) (D528).
- Built (GEN2c, Claude's calls, Samiul's go-ahead to decide): the svelte
  stack's org pages are the vue stack's as Svelte 5 components (runes,
  `{#snippet}` forms, `Title`), a component a file. Svelte's layout
  doesn't set the locale's prefix: `frontend/src/routes.ts`'s `route()`
  reads it from the page on every call, so `make:orgs` gives that
  `route()` the org's slug too (the stack's `paramsFile`), which makes a
  link's href follow the org as it follows the locale (checked in a
  browser, between two orgs, without a full load). A parent's `Show`
  page keeps its props whole (`p`), so a child's section is
  `<TasksSection section={p.tasksSection} />`. No stack refuses
  `make:orgs` or `make:crud --org` any more. Review116: a failed
  `make:orgs` left `routes.ts` edited (now restored with the other
  edited files) (D529).
- GEN3 (designed 2026-12-14) gives the API stack's single-page apps
  (`--frontend=react|vue|svelte`) the org pages `make:orgs` and
  `make:crud --org` write for the Inertia stacks, in three parts by
  framework: GEN3a React (with the API changes and what the SPAs
  share), GEN3b Vue, GEN3c Svelte (Samiul's choice) (D530).
- The API says what the user may do: where a page chooses what to show,
  the org API's responses carry a `can` object computed with the
  handlers' own checks (an org's: manage members, invite, manage teams,
  rename, transfer, delete; a kind's list: create; an item: update,
  delete; a resource's people: give, invite, tokens), as GEN2's page
  props carry the allowed URLs (D524). It adds fields to the api
  stack's JSON and `openapi.json`, and the server still refuses what it
  doesn't allow (Samiul's choice) (D531).
- The SPAs' org pages support `ORGS_STRATEGY=path` only: their URLs are
  `/orgs/:org/…` and their client calls `/api/v1/orgs/{org}/…`; with
  `subdomain`, `make:orgs` and `make:crud --org` say the SPA's pages
  need `path`, and the guide does too; subdomains for SPAs go to the
  backlog (Samiul's choice) (D532).
- A resource's page keeps the card creating tokens limited to it, as
  every stack's (D509), though the SPAs' account pages have no token
  pages (Samiul's choice) (D533).
- Claude's calls: the SPA's org pages are the Inertia stacks' pages on
  the generated client: the user's orgs, an org's overview, members,
  teams, a team, settings (each transfer or deletion step with the
  password in its request), the invitation link's page (`/invitations`,
  the token from the URL's fragment, looked up and accepted through
  `o.InvitationRoutes`), and a kind's pages; the current org comes from
  the URL (`:org`) and its name and `can` from `GET /api/v1/orgs/{org}`,
  kept by the org's layout route for its pages; `make:orgs` puts the
  org's nav in the SPA's layout, and after logging in the user lands on
  their orgs (D534).
- Claude's calls: the API keeps answering keys and times (a role's
  key, `joined_at`); the SPA shows them in the page's language from the
  app's catalogs (`messages.ts`, as its other text) and `Intl` (D535).
- Claude's calls: a parent's page loads each child's section itself
  (the child's list endpoint, or its first page for an inline child,
  with the form to add one), at a marker line of the parent's page that
  `make:crud --parent` adds to (D536).
- Claude's calls: CI's `orgs` jobs also build an API project's SPA of
  their framework with `make:auth`, `make:orgs` and the `make:crud
  --org` kinds (type-checked and built); the API project's generated Go
  tests assert the `can` fields; each part is checked in a browser
  before its commit (D537).
- GEN3a (built 2026-12-14): the React SPA's org pages. `make:orgs` in
  an API project with the React SPA writes `frontend/src/orgs.tsx`
  (`OrgLayout`, the route of an org's pages, which loads the org afresh
  on entering it and gives its pages `useOrg`; `loadOrg`, the orgs
  loaded, shared with `MainNav`; `useData`, `useAction`, `useNotify`
  and `useOrgText`, the pages' loading, buttons, notices and text),
  `pages/Orgs/Index` and `InvitationLink`, `pages/Org/Overview`,
  `Members`, `Teams`, `Team` and `Settings`, `components/MainNav` and
  the react stack's `ProofFields`, and the web stack's `orgs.yaml` (the
  pages' text, a superset of the API's); it adds their routes before
  `NotFound`'s (`orgs`, `invitations`, and `orgs/:org` with the org's
  pages as children), `<MainNav />` in place of the layout's home link
  and `GuestOnly`'s landing on `/orgs` (`spaOrgs` in the kit; Vue's
  came with GEN3b, Svelte's with GEN3c) (D538).
- A kind's SPA pages are at its endpoints' paths without `/api/v1`
  (`/orgs/acme/projects/7/tasks`, `/orgs/acme/tasks/12`), their routes
  children of `orgs/:org`, before its `members` route; the org's home is
  `/orgs/<slug>` (the index route), and its nav, the URL's org
  (`useMatch('/orgs/:org/*')`). The scaffold computes the pages' URL
  expressions from the kind's chain (`SPAListURL`, `SPAOwnPre`,
  `SPABackURL`, `SPAParentURL`, the client's `SPAListArgs`): a full
  child's from the URL's params, a shallow child's back link from its
  row's parent column (D539).
- D536 changed in building: the API has no inline children (an inline
  child is shallow there, D508), so every child's section on its
  parent's page is a link to its list (`<TasksSection to={…} />`),
  loading nothing; the URL comes from the parent's row, or the URL's
  params when the parent is a full child; a full child of a shallow
  child two levels or more below the resource, whose row doesn't name
  every id of the list's URL, gets the line printed to add by hand. The
  people card's token form takes the password, as the endpoint does
  (D540).
- The org API adds the change's recipient's name (`to_name`), as the
  settings pages show it. The invitation link's page keeps the token in
  the tab's `sessionStorage` while a visitor logs in or registers, and
  drops it once accepted or declined. `make:orgs` and `make:crud --org`
  in an API project wrote the frontend's types twice (`updateOpenAPI`
  writes them): fixed. CI's `orgs` jobs run `TestOrgsFrontend/^(spa-)?
  <framework>$` (`make test-orgs`), and `TestMakeCrudOrg/spa-react` and
  `TestMakeOrgsSPAHandEdited` check the edits without Node. D532
  changed in building: `make:orgs` says on every SPA run that the pages
  take `ORGS_STRATEGY=path` (the strategy deployed isn't in the files it
  reads), and the settings files' comment says it; `make:crud --org`
  says nothing. Review117's findings fixed: a full child of the resource
  got no link on its parent's page, the SPA edits' lines missed CRLF
  files, `can.approve` didn't require an owner, removing oneself left a
  blank page, the orgs loaded outlived a logout, a gone invitation's
  token stayed kept, `make:crud --org` wrote pages into an SPA without
  `make:orgs`' (now the endpoints only), and the types weren't written
  in a project without `openapi.json`'s command. The cli module's race
  tests took 887 s on two cores, near `make test`'s 15-minute timeout:
  now 25 minutes (D541).
- GEN3b (built 2026-12-15): the Vue SPA's org pages, GEN3a's as Vue
  components (`templates/orgs/spa-vue/`, `templates/crud/org/spa-vue/`;
  `vueOrgs` in the kit): `frontend/src/orgs.ts` (the orgs loaded in a
  reactive map, `useOrg` by `inject`, `useData` keyed by a function,
  `useAction`, `useOrgText`; notices through the SPA's `notice.ts`),
  `components/OrgLayout.vue` (the `orgs/:org` route's component: it
  loads the org afresh and renders each page with its path as `key`,
  so a page loads its data when it starts; it keeps the last org while
  a page goes, as leaving the org drops it), `MainNav.vue`, and the
  Vue stack's `ProofFields.vue` and `InlineProof.vue`. The routes are
  the children of `orgs/:org`, guarded by its `meta: { user: true }`;
  `Layout.vue` loses its `NavLink` import once `MainNav` takes the home
  link (`spaOrgs.navImport`); `auth.ts`'s `guardRoutes` and `loggedIn`
  send a user who logs in to `/orgs`. The kit's `guard` imports React's
  `RequireUser` only (Vue's routes say it in `meta`). A kind's `Show`
  page computes its back link in a function of the item, the TS
  expressions (`SPABackURL`…) being shared with React's.
  `TestMakeCrudOrg` checks both SPAs from one table, `orgsFrontends`
  has `spa-vue` (CI's `orgs, vue` job builds it). The browser check
  found removing oneself reading the org `forgetOrgs` had dropped
  (fixed in the page and in `OrgLayout`) (D542).
- GEN3c (built 2026-12-15): the Svelte SPA's org pages, as SvelteKit
  folders under `frontend/src/routes/(user)/orgs/` (the `(user)` group's
  layout checks the login) and `routes/invitations/`
  (`templates/orgs/spa-svelte/`, `templates/crud/org/spa-svelte/`;
  `svelteOrgs` in the kit). The org of the URL is the `[org]` folder's
  `+layout.ts` load: its data reaches every org page (`data.org`) and
  the header (`page.data.org`, read by `MainNav.svelte`), loads again
  for another slug, and an org the user isn't in is the 404 page; no
  module keeps orgs, so there is nothing to forget after leaving one or
  logging out. Each page loads its data in its `+page.ts` (after
  `parent()`, so after the login check and the org) and loads it again
  after a change with `refreshAll`, which reruns the org's load too; a
  form that must start empty after a change is in a `{#key}` block on
  the data (D543). A kind's list is in the folder of its list's path,
  its items' pages in that of its own path plus `[id]` (a shallow
  child's differ: `projects/[project]/tasks/`, `tasks/[id]/`); its form,
  shared by `new/` and `[id]/edit/`, is
  `lib/components/<Models>Form.svelte`, beside a child's section and
  `ResourceCards.svelte`. The kit's `kindFiles` and `showPage` take a
  `spaKind` (the plural and both paths), so a child's section finds its
  parent's item page, under the parent's chain when that is a full child
  (D544). The invitation's page links a visitor to logging in and
  registering after `returnAfterLogin('/invitations')`, which `make:orgs`
  adds to `auth.svelte.ts` with the landing on `/orgs`: the page a
  visitor returns to is that module's own (D545). The pages use
  `refreshAll`, as SvelteKit 3 deprecates `invalidateAll`, which
  `make:auth`'s pages and `i18n.svelte.ts` still call (D546).
  `TestMakeCrudOrg`'s SPA table has `spa-svelte` (no route table: the
  folders and the sections are checked), `TestAddSPAOrgsSvelte` the
  edits and what is printed when they can't be made; `orgsFrontends`
  has `spa-svelte` (CI's `orgs, svelte` job builds it). The browser
  check found nothing to fix; Playwright's `page.url` doesn't follow
  SvelteKit's history changes, so the walkthrough reads
  `location.href`.

**The admin** (AD3, designed 2026-12-15, D547–D551; Samiul's choices:
support actions, the resource's permissions with `orgs.EnterAny`, the
org on org-owned records' lists and create form, the user's orgs on
their page, owner changes behind the staff member's password, two
parts). D460 left the admin showing staff every org's records and
nothing of the orgs themselves.

- **What staff do** (D547): they see every org, its members and their
  roles, its teams and their members, its pending invitations, its
  pending transfer or deletion, and the deleted orgs within their
  grace. They act where support needs to: rename an org, change a
  member's role or remove them, add a member to a team or take them
  off, resend or revoke an invitation, cancel a pending transfer or
  deletion, restore a deleted org. They never start a transfer or a
  deletion, nor purge: those stay the owners' (and `RunDue`'s). AD3a is
  the orgs pages with these actions and the user page; AD3b the
  org-owned records (an Org filter on their lists, the org picked on
  their create form) and the generators' wiring.
- **`admin.Orgs(p)`** (D548) adds the orgs resource, built on `admin.Add` as
  `admin.Users` is: a list (name, slug, kind: personal or shared,
  status: in use, or deleted with the purge date; created; a personal
  org's user and the members are on its page), searched by
  name and slug, filtered by kind (personal or shared) and status; no
  create, edit form or delete (an org is made, renamed and deleted
  through package `orgs`, which keeps its rules, events and audit
  entries). An org's page has the sections Members, Teams, Invitations
  and Pending change, with the forms of the actions, and the actions
  Rename, Cancel the pending change and Restore. Its routes need
  `admin.orgs.view` (reading) or `admin.orgs.update` (acting), and
  `orgs.EnterAny`, as org-owned records do (D460); the handlers act in
  the org as the staff member (`orgs.Enter`, with the staff's grants:
  `EnterAny` gives them their global roles' permissions there), so
  `orgs` records them as the actor. Dangerous actions (removing a
  member, revoking, canceling, restoring) go through the admin's
  password confirmation when `ADMIN_CONFIRM` asks for it.
- **Staff paths in `orgs`** (D549): `Restore` and `CancelChange`,
  owners' today, accept staff holding `orgs.EnterAny` (and, D553,
  `orgs.Delete` or `orgs.Transfer`) too, recorded as
  staff (`orgs.StaffEntered` and the change's own entry) and emailed to
  the owners as an owner's would be. The last-owner rule holds for
  everyone. Making someone an owner or unmaking one stays behind
  `auth.Reauthenticated` in `orgs`: the admin's form asks the staff
  member's password (and two-factor code) in that request, as the
  app's pages ask an owner's, and the owners are emailed (D481).
- **Owner changes and the last owner** (D550): the member's row offers
  the org's roles; giving or taking `org-owner` needs the password
  fields, others don't; removing an owner too. `orgs.ErrLastOwner`,
  `ErrOwnersChanged` and `ErrPersonalOrg` show as messages on the page.
  A personal org's user stays its owner.
- **The user's page** (D551): with the orgs resource, a user's page
  lists their orgs (the org linked to its admin page, their role, when
  they joined, "personal"), for staff holding `admin.orgs.view` and
  `orgs.EnterAny`; their roles in an org are still changed on the org's
  page (D464's refusal stays on the user's).
- AD3a (built 2026-12-15): `admin.Orgs(p)` with these pages and
  actions, and the user page's Organizations section. The admin enters
  an org with `orgs.Enter(ctx, org)`, new: the request's user in the
  org with their grants, as `Orgs.Group` lets them in (a seat, or
  `EnterAny` recorded once per session) (D552), filtered even from an
  unfiltered context. `orgs.Restore` refuses staff an org with no
  owner left with `orgs.ErrNoOwner` (409), and the page names the
  command that restores it with an owner. After review120, staff
  restore and cancel only with `orgs.Delete` (or `orgs.Transfer`)
  given globally besides `EnterAny`, checked on the acting user's
  grants (`As`'s), and recorded as a staff entry (D553); staff entries
  are once per session, org and user. Members' roles change in one form
  below the members' table (member, a role to choose among those the
  staff member may give, password, code), which replaces the member's
  roles on the org; the table shows all of them. A form per row with
  the password fields didn't fit the table; removing an owner keeps its
  password fields on the row. The password is checked only for a change
  that needs it, so one the browser fills in doesn't get in the way.
  Role and team changes go through `ADMIN_CONFIRM` as role changes on
  a user's page do. The user page reads the joined dates in one query
  (`orgs.JoinedAt`). The orgs' list shows name, slug, kind, status and
  created.
- **AD3b: org-owned records** (designed 2026-12-15, D554–D558;
  Samiul's choices: the org picked in two steps, an edit run in its
  record's org, a Records section on the org's page, the org's name in
  the list). A list of an org-owned model gains an Org filter (`?org=`,
  the org's ID: a select of the orgs by name, the first 100, and any
  org's ID taken from a link) and its Org column shows the org's name,
  linked to its admin page when the orgs resource is there, loaded in
  one query per page (D554). Creating a record takes two steps: "New"
  asks for the org (a search among the live orgs by name and slug,
  listing them as links) unless `?org=` names one; the form then runs
  in that org (`orgs.In`), so its selects (a parent's, say) list only
  that org's records, and the record is created there (D555). An
  existing record's edit form and save run in its own org the same way,
  so it can't point at another org's records (D556). The records are
  the admin's, as D460 has them: the resource's permissions decide,
  not the staff member's roles in the org; `orgs.In` acts with no user,
  and the audit log still names the staff member (calls made without
  Samiul). An org's admin page has a Records section: for each
  org-owned resource the staff member may view, the org's count, its
  list filtered to the org and "New" with the org picked (D557).
  `make:admin` in an app with `make:orgs`, and `make:orgs` in one with
  `make:admin`, add `admin.Orgs(p)` to `setupAdmin` (D558).
- AD3b (built 2026-12-15): the Org filter (a filter whose choices load
  per request), the Org column second (the first links to the record),
  the picker page (`orgpick`), `inPickedOrg` and `inRecordOrg` around the
  create and edit routes, the Records section from every resource with
  records an org may own. Building it found `make:orgs` after
  `make:admin` broken for org-owned admin resources: `setupAdmin` ran
  before `setupOrgs`, so the admin added them before `o.Own` and took
  them for its own (their pages failed with no current org). `make:orgs`
  now moves `admin.go`'s roles, as `make:admin` wrote them, into
  `setupOrgs` (the `admin` role beside `app/access`'s) and calls
  `setupOrgs` first; with a changed `admin.go`, `setupOrgs` still sets
  up the roles and it prints the steps (taking the roles out of
  `setupAdmin`, calling `setupOrgs` first, adding `admin.Orgs`), as it
  does with a changed `main.go` (D559). After review121: the Org column
  doesn't sort (it would sort names by ID) and isn't linked in a list's
  first cell; "New" on a list filtered to an org creates in it; a
  resource whose `Query` has SQL by hand on an org-owned table is left
  out of the Records section.

**Docs and exit check** (E9, designed 2026-12-15, D560–D564; Samiul's
choices: shared guides with a section per stack, an `anetos-orgs`
skill, eight readers).

- **The guides** (D560): "Generate organizations" and "Generate an
  org's data" stay the two guides, with a short section per stack (the
  web stack, an API project, the react, vue and svelte stacks, the
  React, Vue and Svelte SPAs: what the command writes, where the pages
  live, how to change one), in place of today's long paragraphs. Each
  stack's own guide (the web stack's accounts guide, the API accounts
  guide, "Build pages in React", "in Vue", "in Svelte", the three SPA
  guides) gains a last step, "Add organizations", linking to them. The concept page and the
  upgrade guide `upgrade/v0.9.md` (what v0.9 changes for an app: the
  account hooks, the staff paths of `orgs`, the admin's org-owned
  records) come with them.
- **The coding agents** (D561): a new `anetos-orgs` skill in every new
  project (`make:orgs`, kinds with `--org`, `--org=open|shared` and
  `--parent`, the roles in `app/access`, the isolation rules: no SQL by
  hand on owned tables outside `orgs.Unfiltered`, the org from the
  request, tests across orgs), `agent:install` and `agent:update` with
  it; `AGENTS.md`'s commands list `make:orgs` and `make:crud --org`.
- **The translations** (D562): every catalog the org generators write,
  `orgs.yaml` (the web stack's, a superset of the others') and
  `org_resources.yaml`, in Bangla, Spanish and French in
  `anetos-dev/locales`; `locale:add` copies them where the app has the
  English file, with its keys, as `auth.yaml` (calls made without
  Samiul: the scope the roadmap gave).
- **The readers** (D563): eight docs-only readers, one per stack and SPA
  (web, API with a curl client, react, vue, svelte, React SPA, Vue SPA,
  Svelte SPA), each building an app with `make:auth`, `make:orgs`, an
  org kind and a child from the guides alone, on SQLite, PostgreSQL and
  MySQL, then a production binary, checked in a browser where it has
  pages; and an audit of v0.9's API, docs and CHANGELOG against v0.8.0.
- **Two parts** (D564; the call made without Samiul): E9a the guides,
  the skill, the translations and the upgrade guide; E9b the readers,
  the audit and their fixes, two readers at a time.
- E9a (built 2026-12-15): the By stack sections (the three Inertia
  stacks share one, their Go being the same), the "Add organizations"
  steps with the commands, `upgrade/v0.9.md` (no migration; the staff
  paths, the admin's org pages and records, setup order, the generated
  projects; `agent:update`), the `anetos-orgs` skill, `AGENTS.md`'s
  `make:orgs`, `--org` and `--parent` rows, and `orgs.yaml` and
  `org_resources.yaml` in bn, es and fr (`locale:add` copies them;
  `anetos.dev/locales`' test checks a web app, an API app with an SPA
  and an API app). Review122's fixes: a broken anchor, the templ
  command, the `--parent` row (refused with `--org`), the setup-order
  note (no release made such a project), es and fr wording (the token
  text, `{org}`'s gender in French, "Paramètres").
- E9b's readers (2026-12-15): all eight finished every step on SQLite,
  PostgreSQL, MySQL and a production binary; org isolation held for
  each (guessed URLs and IDs, other orgs' slugs, forged requests). The
  audit found no high finding. What they found, and what E9b does:
  - **Guests see only what they're given** (D565, Samiul's choice): a
    member with roles on some resources only (an invitation to one, or
    a team's roles) saw every record of an open kind, the org's shared
    data, its members, teams and an empty settings page. Now an open
    kind is declared as any resource, with a view permission that the
    `member` role holds (`DeclareResource`, not `DeclareOpenResource`,
    which stays in rbac for apps that want every member, guests
    included); shared data's list and record take `<table>.view`, which
    `member` holds; `access.ViewMembers` (`members.view`, held by
    `member`) guards the members and teams pages and endpoints; the
    settings page needs a form for the user (rename, transfer or
    delete). The nav, the overview and the API's `can.view_members`
    follow, and the nav links to shared data only for the org roles. On
    a resource's page, a guest who manages it is offered, and may give
    roles to, only those who hold one there (review123: the choices
    listed every member). A token's ability strings don't change (`<table>.view`):
    rbac caps the permission by them, so the explicit `TokenCan` checks
    went. "Leave the organization" moved from the members page to the
    overview, which a guest reaches.
  - **Deletes ask first** (D566, Samiul's choice): the web stack's
    deleting forms carry `data-confirm` (`askFirst`), which
    `public/static/confirm.js` (loaded by `mainNav` in an org) checks
    in the capture phase, before htmx; the Inertia stacks wrap the
    buttons and the member's removal form in `AskFirst`, which stops
    the click or submit in the capture phase when the user says no (no
    change to the kits' components, so `make:orgs` still works in a
    project made by an older release); the SPAs ask in the handler.
    The org's own deletion, which takes its slug typed again and the
    password, doesn't ask again.
  - **The resource token card stays** (D567, Samiul's choice): it takes
    the password (and code) in its form, as the API's endpoint does, in
    place of `a.RequireConfirmed`, whose return to the page lost the
    submit; the comment above the card says the token needs the org's
    API routes. The pointer is in the code, not the page: the card is
    for the app's users, not its developers.
  - **Bugs fixed** (D568, Claude's calls): the SPAs' `Form` dropped a
    message for no field (a 403, a 404, a 429), as the submit button's
    empty name counted as a field (since v0.7: the upgrade guide gives
    the line); approving or confirming a change refused because the
    owners changed recently showed nothing (the error was the slug's,
    a field those forms lack: `stepFormError` puts it on the password);
    a guest's row on the members page showed "Owner" in its select (it
    starts on the member's own role, "Guest" for a guest); an inline
    child's section left out long text, the only place it shows
    (`RowFields`: the first five fields, text included); the SPAs'
    child lists were blank for a parent the user can't see (now the
    not-found page); the transfer and deletion texts stated a day and
    30 days whatever `ORGS_TRANSFER_WAIT` and `ORGS_DELETE_GRACE` say;
    the verification link went to `/dashboard` (now `HomeURL`, the
    org after `make:orgs`); `make:admin` after `make:orgs` left no
    admin role (it now adds it to `orgs.go`'s `rbac.New`, as
    `make:orgs` after `make:admin` does).
  - **Left** (D569, Claude's calls): two forms of a page share field
    ids and Inertia's page-wide errors (the settings page's transfer
    and deletion, a resource's role and invitation forms), as `Field`
    takes its id from its name in every kit: a kit change for v0.10,
    with an upgrade note; a resource invitation doesn't name the
    resource; N+1 warnings inside package `orgs` and the deletion's
    "carried work is gone" warnings; the scheduler's warning about the
    memory cache in development; the header wrapping with several org
    links; an API project's database sessions need `session.Migrations`
    (the deployment guide says so in E9c; a doctor check later); the
    SPAs' new and edit pages open for users who may not save (the save
    now says why).
- E9c (built 2026-12-15, D570, review124): the CHANGELOG (the AD3
  entries, an AD3b raw-SQL **BREAKING** entry, no Fixed entries for
  features that never shipped) and `upgrade/v0.9.md` (postmark's
  v0.9.0, the admin's Org column, raw SQL, the hooks' test, the Vue
  `Select`); "Since v0.9" in the orgs, cli and openapi references and
  the stack guides' "Add organizations" steps; `admin.Orgs`'s errors
  and `orgs.Enter`'s in godoc; `help make:admin` naming `admin.Orgs`;
  glossary rows (account hooks, open resource and shared data, nesting,
  staff); the readers' findings: the editor's templ command, `anetos
  new`'s other flags and port, the home URL with orgs, the API's org
  endpoints and bodies (an invitation accepted by `id`), each stack's
  test files and landing, the 409s the handlers turn into form errors,
  an owner added during a change, `posts_test.go` after the routes
  move, the OpenAPI path of an API project, `locale:add`'s flags, the
  SPA's ports with `ORGS_INVITE_URL`, the Svelte SPA's `full` folders,
  a limited token's 403s, an API project's database sessions, and the
  production binary's emails. Review124's fixes: the org's `roles` (the
  roles a member can be given), cancelling takes no proof, the 409s
  also on the password field, the SPA's notes open to every client
  until step 5, removing an owner takes the password too, an API
  project's `orgs_test.go`, `MAIL_SMTP_URL`, `--vite`'s refusals. The
  optional commented `SESSION_DRIVER` in an API project's
  `production.env.example` is left for the doctor check.

---

## 16. Plugin system

The goal: a third-party package can plug routes, migrations, config,
commands, jobs, scheduled tasks and listeners into an app **with one
command**. *(Implemented in B11: package `ext`, `anetos add` and `anetos
remove`, `plugins/postmark`; D129–D135.)*

### 16.1 Interface

A plugin is a value with a name and any of the capability interfaces of
what it adds. Each capability method receives the one service it adds
to, so a plugin can't reach what it doesn't declare, and `plugin:list`
can say what each plugin adds (D129):

```go
// package ext
type Plugin interface{ Name() string } // "stripe": namespaces everything below

type Compat        interface{ Requires() string }                 // ">= v0.2.0, < v0.4.0"
type HasConfig     interface{ Config() any }                      // *struct with env tags, STRIPE_…
type HasMigrations interface{ Migrations() *migrate.Set }         // set named "stripe"
type HasRoutes     interface{ Routes(r *web.Router) error }       // under /stripe, names "stripe.…"
type HasCommands   interface{ Commands() []cmd.Command }          // "stripe:…"
type HasJobs       interface{ Jobs(q *queue.Queue) error }
type HasSchedule   interface{ Schedule(s *schedule.Scheduler) error }
type HasListeners  interface{ Listeners(bus *events.Bus) error }
type HasBoot       interface{ Boot(ctx context.Context, app *anetos.App) error }
```

A plugin package exports a constructor, `Plugin() ext.Plugin`. Views
need no capability: templ components are Go code the plugin's handlers
render; static files are served by a route (`/assets/{file...}` and
`http.ServeFileFS` over an embedded `fs.FS`). The framework's own features stay `New`
functions and providers (`anetos.Provider`), the mechanism `HasBoot`
uses; the restricted `Registrar` of D23 isn't needed, since a plugin
never gets the app before boot.

### 16.2 Loading

The app wires its plugins in explicitly, at the end of `setup`, after
the services they add to (D130):

```go
// illustrative
if err := ext.Load(app, plugins(), ext.Mount("stripe", "/billing/stripe")); err != nil {
	return nil, err
}
```

For each plugin, in order, `Load` checks the name and `Requires()`
against `anetos.Version()` (D132), fills its settings (D133), then adds
its migrations to the app's runner, its commands, its jobs, its routes,
its scheduled tasks, its listeners, and its `Boot` as a provider that
runs after the app's. A capability whose service isn't set up is an
error naming the call (`call queue.New before ext.Load`). `Load` adds
the commands `plugin:list` (each plugin, its constraint, its prefix,
what it adds) and `plugin:env` (their settings as `.env` lines with
their defaults).

### 16.3 Installation

Go compiles everything in; there's no runtime package discovery. So
installation is **code generation** (D134):

```bash
anetos add github.com/acme/anetos-stripe[@version]
```

1. Print the module, the version and the trust notice; `go get` it,
   saying so when that upgrades Anetos itself.
2. Rewrite `plugins.go` (generated, `DO NOT EDIT`): one import and one
   `pkg.Plugin()` per plugin, in the order they were added.
3. `go build` the app, so a module that isn't a plugin, or doesn't
   support this version of Anetos at compile time, is refused.
4. Run the built app's `plugin:env` (2 minutes at most), which runs `setup` (so `ext.Load`) without
   booting the app: a plugin `Load` refuses is refused. Its output, the
   settings, is appended to `.env.example`, keys it already has
   excepted. On any refusal `go.mod`, `go.sum` and `plugins.go` are
   put back.
5. Print next steps (`plugin:list`, `migrate`). Migrations never run
   automatically.

`anetos remove <module>` takes the plugin out of `plugins.go`, runs `go
mod tidy` and builds; it leaves the settings and the tables, saying so
(dropping them is a migration of the app's: `migrate:rollback` works by
batch, across sets).

### 16.4 Namespacing & safety

- Names are lower-case letters, digits and `-`, up to 40 characters,
  other than the framework's (`app`, `cache`, `queue`, `migrate`,
  `plugins`, …). `Load` enforces the namespaces (D131): routes mount
  under `/<name>` (or `ext.Mount`'s prefix) with names prefixed
  `<name>.`; commands are named `<name>:…`; the migration set is named
  after the plugin, so its migrations are tracked apart from the app's;
  settings start with `<NAME>_` and stay out of longer plugin names'
  prefixes (`STRIPE_CONNECT_` is `stripe-connect`'s). Jobs and scheduled
  tasks are named `<name>:…` by convention. The namespaces prevent
  accidents, not abuse: a plugin's router is the app's, so it could add
  global middleware, as it could do anything the app can.
- Version compatibility is checked when the app is set up, through
  `Requires()`, with an error naming both versions.
- Missing or invalid settings don't fail `Load`: the plugin isn't wired
  in, and the app refuses to boot with the error, so `plugin:env` still
  lists them (D133).
  `make:auth` also writes the account settings page (AC1, D227, D228):
  `/settings` (`AUTH_SETTINGS_URL`) with the name, the password
  (`Auth.ChangePassword`, which logs out the user's other sessions), the
  language and time zone (`i18n.TimeZones`), a new email address (kept in
  `pending_email` until the link sent to it is followed; the old address
  is told, with a link that undoes the change and secures the account;
  on by default) and deleting the account (off by default),
  switched by `Accounts.AllowEmailChange` and `AllowAccountDeletion` in
  `routes/auth.go`. The admin links the user's name to it.
- **Trust model:** plugins are compiled Go code with the app's
  privileges, with no sandbox. The docs say so, and `anetos add` says so
  with the module and version it installs.

### 16.5 First-party plugins

First-party plugins live under `plugins/`, one module each, and import
only the framework's public packages (D135). `plugins/postmark` is the
first: the Postmark mail transport (`postmark.Driver()`, B9) and a
plugin with settings (`POSTMARK_WEBHOOK_USER`/`PASSWORD`), a migration
(`postmark_suppressions`), a route (`POST /postmark/webhook`, basic
auth checked in constant time), a job (`postmark:webhook`) and two
commands (`postmark:suppressions`, `postmark:unsuppress`), plus
`postmark.Suppressed(ctx, email)` for apps that check before sending.

---

## 17. CLI

### 17.1 Developer tool `anetos`

Installed per project as a Go tool (`go get -tool
anetos.dev/anetos/cli/cmd/anetos`, run with `go tool anetos`), so
a project pins its version in `go.mod`; `go install` works too (D62), and
is how `anetos new` is run before a project exists. F9 shipped `gen`
(`generate` since v0.5, D313), F10 `key:generate`, F11 `new`, `dev` and `make:handler|model|migration|middleware`
(D69–D72); `anetos version` prints the tool's version. The other rows are
planned.

| Command | Purpose |
|---|---|
| `anetos new <dir> [--module=…] [--db=…] [--css=…] [--stack=…]` | Create a project (F11); `--css=anetos\|none`, the starter theme or none (M10, D240); `--stack=web` (default) or `api`, a JSON-only app (AP1, D259–D262); v0.5 adds the design kits (`--css=pico\|bootstrap\|bulma\|tailwind`), v0.6 the front-end stacks |
| `anetos dev` | Watch (polling) → `templ generate` → `anetos generate` → Tailwind (tailwind kit, D303) → build → restart on a free port → browser reload; stable address through a proxy that shows build errors (F11) |
| `anetos make:<thing>` | handler, model (`--migration`), migration, middleware (F11); auth (B14, §15); crud (M10, D241: a model, its table and the pages to list, show, create, edit and delete its rows); agent (A3: an `ai.Agent` with a typed tool in `app/agents`, D179); job, event, listener, mail, policy, task, command, test, plugin (later) |
| `anetos generate` | Run code generators: typed model columns (F9), relation handles (v0.1.1). `--check` for CI. `gen` before v0.5 (D313) |
| `anetos css:build [--check]` | Compile a Tailwind project's `views/ui/tailwind.css` into `public/static/app.css` (K3, D301–D303); `--check` for CI |
| `anetos css:use [<framework>] [--force]` | Switch (or update) the project's CSS framework, refusing to overwrite changed files without `--force` (K4, D304–D306) |
| `anetos key:generate [--show] [--force]` | Set `APP_KEY` in `.env` when it's missing or empty (F10 printed it; D313); `--force` replaces a set key, moving it to `APP_PREVIOUS_KEYS`; `--show` prints one |
| `anetos locale:add <locale>…` | Copy the framework's translations into `locales/` (`lang:add` before v0.5, D313) |
| `anetos add <module>[@version]` / `anetos remove <module>` | Install or uninstall a plugin: `go get`, `plugins.go`, `go mod tidy`, a build check, `.env.example` (B11, §16.3, D151) |
| `anetos build [-o] [--target] [--version] [--cgo]` | Production build (M5, D229): `templ generate`, `anetos generate` (for this system) and Tailwind (tailwind kit, D303), then `go build -trimpath -ldflags="-s -w"` with `CGO_ENABLED=0` (`--cgo` for 1) for `--target` (os/arch), to `bin/<module name>`; an `-ldflags` after `--` is merged; `--version` sets the version `<app> version` prints (`-X`), else Go's VCS stamp |
| `anetos doctor [--strict] [--vuln]` | Check the project (`.env`'s permissions, files of secrets in git; `govulncheck` with `--vuln`), then build the app and run its `doctor` (M7, D245) |
| `anetos security:check [flags]` | Check the code (rules over the typed source, secrets in the files), the dependencies (govulncheck, built in) and, with `--url`, the running site, then build the app and run its `security:check` with those findings; `--live-only` checks the site alone (SC1a–SC1c, D328–D330) |
| `anetos check [--short] [--json]` | Generate, build, vet, test, doctor, security (AX1c-1), stopping at the first failure: what a developer or a coding agent runs before calling a change done (AX1a, D324) |
| `anetos docs [<page>] [--search <words>]` | The documentation's pages as Markdown, at the project's Anetos version, offline (AX1a, D323) |
| `anetos agent:install [--agent=…]` / `agent:update` | Write or refresh the files coding agents read: `AGENTS.md`, `CLAUDE.md`/`GEMINI.md` importing it, the `anetos-*` skills (AX1a, D322) |
| `anetos stub:publish` | Copy generator templates into the project for customization |

Generators produce plain Go that the developer owns. The pages they
write call the app's `views/ui` components (D292): `anetos new` writes
a design kit, by default the starter theme's components and its
`public/static/app.css` (plain CSS, no build step, light and dark, D240),
so a new app looks finished; `--css=none` writes components of plain
HTML and no styles (D293), `--css=pico`, `bootstrap` or `bulma` a
CSS framework's (D298), and `--css=tailwind` Tailwind's, which `anetos
dev`, `anetos build` and `anetos css:build` compile (D301–D303). `anetos new
--replace=<checkout>` (framework development) replaces every module of
the checkout, drivers and plugins included, so `go get` and `anetos add`
take them from it (D151).

**Coding agents** (AX1a, D322–D324). `anetos new` (unless `--no-agent`)
and `agent:install` write what coding agents read: `AGENTS.md`, the
open instruction file most agents read, generated from the project
(stack, database, CSS framework) between markers so the developer's own
text survives `agent:update`; `CLAUDE.md` and `GEMINI.md`, one line
importing it, for the two agents that read their own file; and skills
(the Agent Skills format: `SKILL.md` with a name and a description,
loaded only for a task that needs it) for the common tasks, in
`.agents/skills` and `.claude/skills`, the two folders the five
supported agents read (`agent:install --agent=…` keeps only the folders
the listed agents read). The docs ship in the tool (`anetos docs`, from
the core module's package `docs`), so an agent reads the pages of the
version it builds against, offline; `anetos check` is the one command
that says whether a change works (in a fresh clone without `.env`, its
doctor step checks the project's files only). `doctor` warns when the
files differ from the tool's.

**The app describes itself** (AX1b-1, D325, D326), so an agent asks it
instead of reading all of it: `about` (versions, services, components,
the settings read with their values, secrets hidden), `db:schema` (the
database's catalog, on each dialect), `--json` on `route:list` (every
route's handler, types and middleware by name), `migrate:status`,
`schedule:list`, `plugin:list` and `help`, and the tool's
`model:list` (the models from the code, as `generate` reads them).
docs.anetos.dev has `llms.txt`, `llms-full.txt` and each page as
Markdown, per version.

**The MCP server** (AX1b-2, D327): `go tool anetos mcp` gives the same
as tools, over stdio, read and check only: the docs, `model_list`, the
app's commands with `--json` (built with `go build`, run in the
project), `check`, `doctor` and `security_check` (AX1c-1, D331).
`check` ends with the security check's basic rules, and the
`anetos-security` skill says how to fix what it finds. `agent:install` adds its entry to each
agent's MCP file, beside the developer's servers.

### 17.2 App binary commands

Implemented in F11 (package `cmd`, `App.Execute`; D69): `run [--only=…]`
(the default), `serve`, `route:list`, `migrate*`, `db:seed`, `help`,
plus **custom commands**. Features add theirs: `cache:clear` (B1),
`queue:work`, `queue:failed`, `queue:retry`, `queue:forget`, `queue:flush`,
`queue:clear` (B5), `pubsub:publish` (B7), `schedule:list`,
`schedule:run`, `schedule:test`, `schedule:work` (B8, D313),
`plugin:list`, `plugin:env` (B11, `ext.Load`), `search:reindex` (S1), `rbac:roles`, `rbac:user`, `rbac:assign`, `rbac:unassign` (R1). `version` (every app) and `health:check` (`web.NewServer`) came with M5 (D231), `doctor` (every app, with the checks features add through `App.AddCheck`) with M7 (D245), `about` and `db:schema` with AX1b-1 (D325), `security:check` (every app, with the rules features add through `App.AddSecurityRule`) with SC1a (D328). Later: the shortcuts `work`, `listen`, `schedule`,
and `down` / `up` (maintenance).

```go
// illustrative
app.Command("reports:send", "Email the weekly report", func(ctx context.Context, args *cmd.Args) error { … })
```

Packages that add components add their commands where they are wired:
`web.NewServer` adds `serve` and `route:list`, `migrate.New` the
migration commands.

Names (D313): `<group>:<action>` with a singular group (the colon form of
Symfony Console tools and of Rails' `db:*` tasks), reusing an existing
tool's name when it has the command (`route:list`, `queue:work`,
`schedule:run`, `key:generate`). A renamed command keeps its former names
(`cmd.Command.Former`) until the next minor: they run it, aren't listed,
and print a warning naming the new one. `schedule:run` runs the tasks
due in the current minute once (`Scheduler.RunDue`, for cron or a
Kubernetes CronJob), `schedule:test <task>` one task now; `queue:work`
and `schedule:work` are `run --only=worker` and `--only=scheduler`. A name may be
shortened, much as Symfony Console's abbreviations: each
part between colons is a prefix of the command's, with as many parts
(`mi` is `migrate`, which Symfony Console finds ambiguous with `migrate:*`), and
of several matches the one with the most parts written whole wins
(`m:admin` is `make:admin`); in the app binary and the `anetos` tool
alike (`internal/cmdname`, D314); an ambiguous one lists the
candidates and exits 2.

---

## 18. Testing

The `anetostest` package (F12) makes testing a whole app easy:

```go
// illustrative
func TestCreatePost(t *testing.T) {
    app := anetostest.New(t, setup)   // the app's own setup; migrated, isolated DB
    author := anetostest.Create(app, factories.Authors)

    app.Get("/posts/new")
    app.PostForm("/posts", url.Values{"title": {"Hello"}, "author_id": {fmt.Sprint(author.ID)}}).
        AssertRedirectRoute("posts.index").
        AssertSessionHas("status", "Post created.")

    anetostest.AssertDatabaseHas[models.Post](app, models.PostCols.Title.Eq("Hello"))
}
```

- **Boot.** `anetostest.New(t, setup, opts...)` runs the function `main`
  uses to wire the app, boots it, runs the migrations `migrate.New`
  registered, and closes it at the end of the test (D74). Settings:
  options > `APP_ENV=testing` and a random `APP_KEY` > the environment >
  `.env.testing` > test defaults; `.env` is never read, so tests can't
  reach the development database, but its `DB_DRIVER` is: a test
  stops when `.env` names a database server and the test settings name
  no `DB_DRIVER` (D286). Logs go to `t.Log`.
- **Database isolation** (D75): SQLite in memory (the default) gives each
  test its own database; with a server or a SQLite file, each test runs in
  a transaction rolled back at the end, and each request in a savepoint
  so a failed statement doesn't poison PostgreSQL's transaction. Whether
  the database is in memory is asked of SQLite after connecting, and an
  unset or empty `DB_NAME` never falls back to `database/app.db`.
  The test's transaction is marked as a test's (through an internal
  hook of package db): work at its level counts as committed, so `AfterCommit` callbacks run when a `db.Tx`
  directly inside it (a request's) commits, or at once outside one (D108).
  Known differences from production (connections of their own, such as
  queue workers', statements after a PostgreSQL error, timeouts, MySQL
  DDL) are documented, with `WithoutTransaction()` as the way out.
- **Client** (D76): requests go straight to the router (no network) and act
  like a browser: its own cookie jar (Path and expiry honored; Secure
  and Domain ignored, so `SESSION_SECURE` and `__Host-` cookies work over
  the in-process HTTP), the session's CSRF token added through
  `session.Manager.Edit`, the last HTML page as `Referer` (so validation
  redirects back). Chained assertions report with `t.Errorf`: status,
  redirects (by path or route name), headers, text (as is or
  HTML-escaped), JSON and JSON paths, validation errors (422 problem or
  flashed), session values. `Follow()` loads a redirect.
  `anetostest.ActingAs(app, u)` logs a user in by writing the session a
  password login would (`auth.Auth.LoginSession`), so tests that switch
  users needn't post the login form (D235).
- **Data** (D77, D78): factories (`db/factory`) and generic database
  assertions (`AssertDatabaseHas[T]`, `…Missing`, `…Count`,
  `AssertSoftDeleted`) using the typed columns.
- **Recording and fakes** (B12, D137–D139): `anetostest.New` records,
  through `Observe` hooks on the queue, the event bus, the mailer and
  pub/sub, every job dispatched, event emitted, email sent or queued and
  message published. `FakeQueue()`, `FakeEvents(types…)` and
  `FakePubSub()` switch the real services to record only (`Fake`):
  jobs aren't stored or run, events don't reach listeners, messages
  don't reach the broker. Typed assertions decode what was recorded
  (`AssertDispatched[ChargeOrder](app, match)`, `AssertEmitted[E]`,
  `AssertMailSent[M]` / `AssertMailQueued[M]`, `AssertPublished[T]`);
  `app.Disk(name)` checks files. `FakeSocial()` runs a stand-in OpenID
  Connect provider on a local TLS server for social login, and
  `app.SocialLogin(redirect, account)` logs in through the real flow
  (D149). The AI client uses its fake provider: `FakeAI(replies…)`
  scripts the model's answers, `app.AI()` and `AssertPrompted` check what
  it was sent (D165).
- **Clock** (B12, D136, D140): the app has a clock (`anetos.Now(ctx)`,
  `app.Now()`, `App.SetClock`), the system's in production;
  `app.Freeze(t)`, `app.Travel(d)` and `app.Unfreeze()` control it in
  tests. The framework reads the time an app observes from it
  (timestamps, lifetimes, expiries, `after:now`, emails' Date, the test
  client's cookies); servers' clocks, timeouts and loops stay real.
- Each test app gets its own
  `CACHE_PREFIX`, `SESSION_PREFIX`, `QUEUE_PREFIX` and `PUBSUB_PREFIX`,
  cleaned up by shutdown hooks (which run before the app's connections
  close, also when a test runs the app), and `MAIL_DRIVER=memory`, so
  emails are kept (the mailer's `MemoryTransport`) rather than sent, and
  `STORAGE_DRIVER=memory`; `app.PostMultipart` uploads files; test
  defaults include `APP_URL=http://example.test` (the test client's site) and
  `MAIL_FROM_ADDRESS=test@example.com` (D123).
- Everything works with `go test` and `-race`; `t.Parallel()` works with
  in-memory SQLite and server databases (not a SQLite file, whose write
  lock each test's transaction holds). One app per test or subtest.

---

## 19. Observability

- Structured logging with `log/slog`. Request ID, route name, user ID and
  job/message IDs are attached automatically.
- OpenTelemetry tracing and metrics as an optional module: HTTP spans, DB
  spans, job and listener spans with context propagation through queue
  payloads.
- Health endpoints (`/health/live`, `/health/ready`) fed by the supervisor
  and service checks.
- `pprof` available in dev, or behind an explicit flag and auth in
  production.
- A debug dashboard (requests, queries, jobs and mail of a running app) is in the backlog.

---

## 20. Security defaults

Secure by default, opt-out only when you mean it. Reviewed in M7
(v0.3): the review's checklist, with the risks accepted, is
`docs/security/checklist.md`; apps have the guide "Secure your app".

- CSRF protection on state-changing HTML routes (origin checks plus a
  masked session token, D65); `SameSite=Lax`, `Secure` (outside development)
  and `HttpOnly` cookies; encrypted session cookies with key rotation (D64).
  `_method` overrides only form posts that aren't cross-site (D247).
- argon2id password hashing; constant-time comparisons; verification
  and reset links carry tokens encrypted with `APP_KEY` (expiring,
  bound to their purpose; a reset token dies with the password).
  Two-factor codes are checked under a lock per user, and password
  confirmations are capped per day (D248).
- Security headers on by default (`nosniff`, `X-Frame-Options`,
  `Referrer-Policy`, `Cross-Origin-Opener-Policy`; HSTS in production).
  No Content-Security-Policy for app pages: a policy must fit the app's
  scripts, and the dev server injects an inline reload script; the admin sets a strict one,
  and the guide shows one that fits generated apps (D250). `auth.Require`
  makes logged-in responses `no-store` (D247).
- The client's address only from `X-Forwarded-For` sent by
  `HTTP_TRUSTED_PROXIES` (D247).
- Every query parameterized; the raw SQL API has no string-interpolation
  helpers; `Contains`/`StartsWith` escape `LIKE` wildcards; search caps
  its terms.
- A remote database is reached over TLS with its certificate verified,
  unless `DB_TLS` says otherwise (D246).
- templ escapes output by default.
- Login and password-reset throttling built in.
- Boot-time checks refuse `APP_DEBUG=true` in production and a malformed
  `APP_KEY`; features that need the key refuse to start without it (D67).
  The `doctor` command (every app) and `anetos doctor` report the
  settings that boot can't refuse but are unsafe (D245).
- `security:check` (every app, SC1a, D328) checks the settings and the
  routes against named rules (`route.csrf`, `route.login`,
  `setting.session-secure`…), each finding with its place, its fix and
  its OWASP Top 10:2025 category, as text, JSON, SARIF or Markdown. It
  keeps the doctor's findings about security (`Finding.Rule`,
  `Check.Security`) and runs the `SecurityRule`s features and apps add
  (`web.RouteRule` for routes, which record the file and line that
  registered them). A route open on purpose says so in the code
  (`.Public(reason)`); any other finding kept goes in
  `security-ignore.yaml` with a reason. The `anetos` tool adds the code
  and the dependencies (SC1b, D329): a go/analysis analyzer follows
  request data within each function to SQL, unescaped HTML, redirects,
  commands, files and URLs, and finds `InsecureSkipVerify`, `math/rand`
  for secrets, models bound from requests and records loaded by ID
  without an access check; a search finds secrets in the files;
  govulncheck runs built in. With `--url`, about 20 logged-out `GET`s
  check the running site (headers, cookies, TLS, HTTPS, exposed files,
  stack traces; advanced: CORS, `TRACE`, versions, expiry), only on
  `APP_URL`'s host or localhost unless allowed (SC1c, D330). The report
  says a clean result isn't a secure app. With organizations (v0.8), the
  tool also passes the app the SQL written by hand it found and the
  `orgs.Unfiltered` calls, which the `orgs.raw-sql` and
  `orgs.unfiltered` rules judge with the owned tables (D484, D485).
- govulncheck in CI on the minimum and latest Go releases, each at its
  latest patch (go.mod's `go 1.26.0` would report the standard
  library's advisories fixed since, which a user who updates Go doesn't
  have); actions pinned by commit; Dependabot; `SECURITY.md` with private reporting and a
  disclosure process; `anetos add` asks before running a plugin's code
  (D249).

---

## 21. Build & deployment

Implemented in M5 (D229–D231, D233).

- `anetos build` → one static binary (`CGO_ENABLED=0`, `-trimpath`,
  `-s -w`) with migrations, compiled templ views, `public/` and
  `locales/` embedded. The version comes from Go's VCS stamp (a tag, or
  a pseudo-version; the commit, its time, `modified`) or from
  `--version`, which sets `anetos.buildVersion` with `-X` for builds
  without the repository (containers) (D229).
- `anetos new` writes a multi-stage **Dockerfile** (`golang:<go
  version>` → `gcr.io/distroless/static-debian12:nonroot`, user 65532,
  `/data` for files and SQLite, `HEALTHCHECK` with `health:check`,
  `--build-arg VERSION`), `.dockerignore`, a hardened **systemd** unit
  (`deploy/<name>.service`: `DynamicUser`, `StateDirectory`, `migrate`
  as `ExecStartPre`, `TimeoutStopSec` above `APP_SHUTDOWN_TIMEOUT`) and
  `deploy/production.env.example` (D230).
- Every app has `version` (no settings needed: `anetos new`'s `main`
  prints `anetos.VersionText()` before `setup`); `web.NewServer` adds
  `health:check` for health checks inside images without a shell or curl
  (D231). `migrate.New` keeps readiness false while migrations are
  pending (`DB_MIGRATE_READINESS`); `DB_MIGRATE_ON_START` migrates when `run`
  or `serve` starts, which a SQLite project's image sets (D255).
- Configuration comes entirely from the environment (12-factor); `.env` is
  for dev.
- The guide "Deploy": the build, the production settings, migrations on
  each deploy (written to work with the version still running), systemd,
  Docker, HTTPS with Caddy and
  `HTTP_TRUSTED_PROXIES`, splitting process types, graceful shutdown against the
  platform's grace period, a Compose example.
- The guide "Deploy to a cloud platform" (DOC1, D357–D360): Google Cloud
  Run (a service, a worker pool, a migration job, Cloud SQL's socket),
  Azure Container Apps (two apps, a manual job, Key Vault), Amazon ECS on
  Fargate (two services, a one-off migration task, RDS's CA bundle in the
  image), DigitalOcean App Platform (a service and a worker that migrate
  at start), plain Kubernetes manifests (Deployments, a migration Job,
  the Gateway API, kustomize), Fly.io and Render. For them, three
  settings:
  - `APP_PROCESS_TYPES` (D357): the process types `run` starts without
    `--only`, so a platform sets a process's role in its environment
    and keeps the image's command; `--only` wins.
  - `HTTP_CLIENT_IP_HEADER` (D358): a header a platform's proxy sets to
    the client's IP, read instead of `X-Forwarded-For` (`web.ClientIPHeader`),
    from `HTTP_TRUSTED_PROXIES`' peers, or from every peer when none are
    listed, which `doctor` notes.
  - `DB_TLS_CA` as PEM text (D359): text starting with `-----BEGIN` is
    the certificates themselves (`\n` as two characters, a line break),
    for a CA a platform gives in a variable; the PostgreSQL driver sets
    pgx's pool, the MySQL driver registers it.
  - DigitalOcean's web and worker instances migrate at start
    (`DB_MIGRATE_ON_START`), the lock serializing them (D360).
- Features whose components come later declare their process types when set up
  (`Supervisor.Declare`), so a deployment can name `scheduler` before
  the app has tasks (D233).

---

## 22. Performance strategy

Reviewed in M6 (v0.3; D251–D253). Numbers, method and code:
`docs/benchmarks/` (code in `bench/`), the concept page "Performance".

- **Reference:** Anetos's overhead over the same work written by hand
  with `net/http` and `database/sql`, for (a) hello world, (b) a typed
  JSON handler with binding and validation, (c) a single-row DB read,
  (d) a list of 20 rows; and the cost of each part of the page an app
  made with `anetos new` and `make:auth` serves (server middleware with
  the access log, the request's locale, the session cookie, CSRF, the
  logged-in user, the list, the rendering), which has no hand-written
  equivalent. Other routers and frameworks (chi, Gin, Echo) doing the
  same hello and JSON work are measured beside them (D253).
- **Rules:** no per-request reflection; bind plans and route data
  precomputed at boot; pooled render buffers (`Ctx` isn't pooled, D24); per-request state in
  one context value (the router's request state holds the request ID,
  the client IP and the locale, D252) rather than a context per
  middleware; nothing encoded or derived twice per request (sessions
  track their changes; the keys of recent encrypted messages are
  cached, D252).
- **Budgets (blocking):** `bench/budget_test.go` fails when a request or
  query allocates more than its budget: the allocations beyond the
  hand-written equivalent (router, server, JSON, `db.Find`), exactly,
  and in all for the page's parts (with headroom, as the standard
  library's own allocations differ between Go releases; growth within
  it is left to the pull-request comparison). It runs in `make check` and
  on both CI Go versions (D251).
- **Regression gate (blocking, pull requests):** the benchmarks of the
  base branch and the pull request are built and run in turns on one
  runner (`scripts/bench-compare.sh`, `bench/cmd/benchcmp`); more
  allocations, or a median over 20% slower with every sample slower,
  fail the check (its own workflow, `bench.yml`, which runs again
  when a label changes); the label `benchmark-ok` accepts one (D251).
- **Honesty:** published benchmarks include their method, hardware and
  code, compare the same work, and say what they leave out (the
  network, Fiber, a hand-written page).

---

## 23. Compatibility & versioning

- **Go version:** support the Go releases the Go team supports (the latest
  two). The core module's `go` directive is the **older** of those two, so
  anyone on a supported Go can build it; CI tests the minimum and the latest
  (D18), each in three parts side by side (D291). The directive is raised
  only with a CHANGELOG note.
- **SemVer**, with the pre-1.0 rules in the [roadmap](../planning/roadmap.md#versioning-rules).
- **The API** is the exported identifiers of the library modules (the
  core, `admin`, the drivers, the plugins), listed in `api/<module>.txt`
  by `internal/cmd/apisnap`; `make api-check` (CI) fails when a file is
  out of date, so every API change shows in review (D308). New API
  follows the [API guidelines](../contributing/api-guidelines.md).
- **Deprecation (from v0.5):** a renamed or removed identifier stays one
  minor release as `// Deprecated:` (with `//go:fix inline` when it can
  be written with the new one, so `go fix ./...` rewrites callers),
  listed in the CHANGELOG and the upgrade guide, and is removed in the
  next minor. A change no shim can express is described in the upgrade
  guide. From v1.0, removal waits for the next major (D309). After
  removal, a former setting, command name, process type or validation
  rule is refused with the name to use, until v1.0 (D339, D340).
- **On the way to v1.0 (from v0.9.0):** the releases are v0.9.x
  patches, one after each work package of the v1.0 plan; each only adds
  and deprecates, and v1.0.0 removes every name deprecated since, with
  one upgrade guide; a change no shim can express waits for v1.0.0
  (D571). Docs notes say "Since v0.9.N".
- **v1.0's promise:** every published module, at one version; within
  v1.x no exported identifier breaks, and the contract beyond Go (the
  settings, the CLI and the app binary's commands, the generated
  project's layout, the framework's tables) holds as CN1 writes it down
  (D572).
- **Multi-module tags:** core `vX.Y.Z`; modules `drivers/redis/vX.Y.Z` and so
  on. Every published module (the core, `cli`, `admin`, `drivers/*`,
  `plugins/*`) is released with one version, and requires the others at
  that version; `anetos new` installs the core and the driver at its own
  version. Inside the repository, `replace` directives (and
  `cli/go.work`, since `go install` refuses a module with a `replace`)
  build them against the checkout; `make release` sets the versions and
  CI rehearses a release on every push (D319,
  [releasing](../contributing/releasing.md)).
- **Docs per version:** docs.anetos.dev has one site per minor version
  from v0.5, each built from its newest patch tag: the latest release at
  the root, `main` at `/main/` ("unreleased"), older releases at
  `/v0.N/`, and `/v0.N/` of the latest redirecting to the root. Before
  the first release, `main` is the root. A version menu goes to the same
  page in another version; every version but the latest has a banner
  naming it; only the latest is indexed by search engines; each has its
  own search. The build (`anetos-dev/docs`) finds the versions from the
  tags, so a release needs no change there; a docs fix for a released
  version ships with a patch release cut from its last tag
  ([releasing](../contributing/releasing.md#a-patch-release), D320).
- **Internal packages** keep the public API surface small. Anything not
  intended for users goes under `internal/`.

---

## 24. Decision log

Short record of design decisions. Significant or contested decisions get a
full ADR in [`adr/`](adr/). Status: **Accepted**, **Proposed** (default
unless new information arrives), **Open**, **Superseded**.

| ID | Decision | Status | Notes |
|---|---|---|---|
| D1 | A working codename until the final name, chosen before v0.3 | Superseded | By D185 |
| D2 | Everything is `net/http`-compatible; handlers are `http.Handler` | Accepted | Principle 1 |
| D3 | Router on `http.ServeMux` + thin layer (groups, names, URL gen) | Accepted | Implemented in F5; overhead ≈5 allocs vs raw ServeMux. Swap to a radix tree only if benchmarks ever demand it |
| D4 | templ for views, behind a `view.Renderer` interface | Accepted | Buffalo/Plush lesson |
| D5 | Own data layer on `database/sql` with generics + code generation | Accepted | Core implemented in F7. Fallback: Bun adapter behind the same API |
| D6 | Multi-module monorepo; heavy drivers in separate modules | Accepted | Keeps dependency trees small |
| D7 | Supervised runtime; one binary with roles | Accepted | Core differentiator |
| D8 | Plugins compiled in; installed by code generation (`anetos add`) | Accepted | No runtime discovery in Go |
| D9 | Vite + Inertia starter kits in v0.4, not v0.3 | Accepted (moved to v0.6 by D243) | v0.3 = public MVP |
| D10 | Default dev DB: SQLite in pure Go (no CGO) | Accepted | Protects cross-compile and single-binary builds; implementation D38 |
| D11 | Logging via `log/slog`; no custom logger | Accepted | |
| D12 | Reflection only at startup/registration, never per request | Accepted | Principle 4. Clarified in F6: type inspection and tag parsing happen once; per request, precomputed plans read and set fields by index (bind and validation plans) |
| D13 | No lazy loading of relations; explicit `With`/`Load` | Accepted | Prevents hidden N+1 |
| D14 | No package name shadows the standard library (`web`, `supervisor`, `mailer`, `ext`, …) | Accepted | No import aliasing needed |
| D15 | Typed handlers via generic `web.H(...)` adapter | Accepted | Go methods can't take type parameters |
| D16 | License: Apache-2.0; `LICENSE` + `NOTICE` at repo root; SPDX header in every Go file | Accepted | Patent grant and contribution terms suit a framework seeking company adoption and outside contributors (roadmap Q2) |
| D17 | At-least-once delivery for queue and pub/sub; idempotency documented | Accepted | |
| D18 | Minimum Go = older of the two Go-supported releases; CI tests minimum + latest | Accepted | `go 1.26` since 2026-09-30 (Go 1.26 and 1.27 supported); raise when Go 1.28 ships |
| D19 | Kernel lives in the root package `anetos` (no `app/` package) | Accepted | `anetos.New`, `anetos.Provide` read naturally; avoids an extra import |
| D20 | A config key set to the empty string counts as unset (default applies, `required` fails) | Accepted | Blank entries copied from `.env.example` shouldn't break int/duration parsing |
| D21 | Shutdown stages: ingress → scheduler → listeners → workers → background, then hooks | Accepted | Producers stop before consumers so accepted work gets done |
| D22 | `APP_ENV` defaults to `production`; `APP_DEBUG=true` is rejected in production | Accepted | Fail safe when config is missing (§20) |
| D23 | Providers get `*App` in Register and Boot; the restricted `Registrar` view (§16.1) is decided at B11 | Superseded by D129 | Keep v0.1 simple; revisit when the plugin API goes public |
| D24 | `web.Ctx` implements `context.Context` and is not pooled | Accepted | Resolves O1; a retained Ctx is stale, never a data race |
| D25 | `web` imports `anetos`, never the reverse | Accepted | HTTP stays optional; worker-only binaries don't link it |
| D26 | Trailing-slash patterns are exact; a group's `"/"` is the group root | Accepted | What users of other routers expect; subtrees use `{rest...}` |
| D27 | Redirect helpers default to 303 See Other | Accepted | Correct after form POSTs |
| D28 | Errors: problem JSON or HTML by negotiation; 5xx details only in debug; abort the connection if the response already started | Accepted | Safe defaults; no truncated "successful" responses |
| D29 | Binding precedence: body < query/header/path; body can never set URL/header fields; files never from JSON; embedded pointer structs with source tags rejected | Accepted | Prevents parameter tampering through the body |
| D30 | HTTP shutdown grace capped at half of `APP_SHUTDOWN_TIMEOUT`, then requests are canceled | Accepted | A stuck request can't starve workers and hooks of shutdown time |
| D31 | Validation tags use `\|`-separated rules with `:` parameters: `required\|max:200\|in:a,b` | Accepted | A widely known rule syntax; commas stay free for parameters. go-playground-style tags (`required,email`) fail at startup as malformed, never silently |
| D32 | Only `required*` and `accepted` run on empty fields; numbers and booleans are never empty | Accepted | Optional fields need no `omitempty`/`nullable` marker; pointers say "not sent" (§9) |
| D33 | Custom rules live in a package-level registry filled from `init` (`validate.Register`) | Accepted | Exception to principle 2, like `database/sql` drivers: tags can only reference rules by name. Write-once at init; duplicates and built-in names panic |
| D34 | `web.H` order: bind → tag rules → `Validate(ctx)` (only if tags pass) → handler | Accepted | The method can rely on well-formed input; one 422 shape for both via `*validate.Errors` |
| D35 | HTML error bags/old input deferred to F10, `unique`/`exists` to F7 | Accepted | They need sessions and the DB layer; the F6 API (`*validate.Errors`, `FieldErrorer`) is what they build on |
| D36 | Validation resolves fields like `encoding/json` (flattening, shadowing, nil embedded pointers count as empty) | Accepted | Rules apply to the fields a client can actually send; a nil embedded pointer can't skip `required` |
| D37 | A plain error from `Validate(ctx)` is a 500, not a 422 | Accepted | Supersedes the F5 behaviour. Messages for clients go through `validate.Fail`/`*validate.Errors`; internal failures stay internal (§20) |
| D38 | SQLite driver: modernc.org/sqlite | Accepted | Resolves O6. Pure Go (C translated to Go), the most widely used and longest-maintained option; ncruces/go-sqlite3 (WebAssembly on wazero) was the alternative. Swappable behind `db.Driver` |
| D39 | The database handle travels in the context; `db.Connect` adds it app-wide via `App.AddContextValue` | Accepted | `db.Query[T](ctx)` works anywhere a context does, and transactions join through the same context. Explicit alternative for other DBs: `db.WithDB` |
| D40 | Dialects live in core `db`; driver modules only pair a dialect with a `database/sql` driver; `db/dbtest` conformance suite per driver | Accepted | SQL generation is tested without databases; heavy drivers stay out of the core module (D6) |
| D41 | Query builders are immutable (each method returns a new `Q`) | Accepted | Shared base queries can't leak conditions into each other; the copy cost is small next to a round trip |
| D42 | Typed columns (`db.Col[T]`) are the condition API; F9 generates them | Accepted | Compiler-checked conditions from day one; generated by `anetos gen` since F9 |
| D43 | Times are written and read in UTC with µs precision; time arguments converted to UTC; driver sessions in UTC; SQLite text in `CURRENT_TIMESTAMP` format | Accepted | Values round-trip exactly and compare alike on every database, including against column defaults and `timestamp` without time zone |
| D44 | NULL into a non-pointer field is an error | Accepted | Silent zero values hide data problems; the error names the fix (pointer or `sql.Null[T]`) |
| D45 | Raw SQL uses `?` on every database (rebound per dialect, `??` escape) or `:name` with `db.Named` | Accepted | One way to write parameters; quoted text (including PostgreSQL `E''` strings), comments (nested on PostgreSQL, `#` on MySQL) are skipped; a whole query without `?` passes through unchanged, fragments must use `?` |
| D46 | Timestamps and soft deletes only via embedded `db.Timestamps`/`db.Model`/`db.SoftDeletes` | Accepted | Explicit (principle 2); a plain `created_at` column isn't silently managed |
| D47 | SQL fragment constructor is `db.SQL`; `db.Raw[T]` is the raw query function | Accepted | Go has no overloading; the query function is the more common call |
| D48 | Multi-module repo without `go.work`; driver modules use `replace ../..`; make targets loop over modules | Accepted | `replace` in non-main modules is ignored by consumers, so published modules are unaffected |
| D49 | Mass `Update`/`Delete` accept only `Where` (refuse `Join`, `OrderBy`, `Limit`, `Offset`, `GroupBy`, `Having`, `Distinct`, locks) | Accepted | Those forms differ or don't exist across dialects (MySQL also rejects `LIMIT` and same-table subqueries in them); `db.Exec` covers the rest |
| D50 | MySQL connections use `clientFoundRows=true` | Accepted | Rows *matched*, as on PostgreSQL and SQLite, so `Update` can report `ErrNotFound` and mass updates count alike everywhere |
| D51 | Migrations live in `migrate.Set`s owned by the app or a plugin, with explicit timestamped IDs; no global registry | Accepted | Supersedes the `migrate.Register` sketch. Principle 2; plugins ship their own set, which the status shows as its source |
| D52 | Migration runs are serialized with a PostgreSQL advisory lock / MySQL `GET_LOCK` named per database (SQLite: in-process only); the lock needs a second connection, so a pool of 1 is refused | Accepted | Instances starting together during a deploy can't apply a migration twice |
| D53 | `migrate:fresh` only runs in development and testing; rollback, reset and seed need `--force` in production | Accepted | Destroying data takes a deliberate step |
| D54 | Timestamps from the schema builder default to the current time; decimals scan into strings (TEXT on SQLite) | Accepted | Rows inserted by SQL get timestamps; decimals stay exact on every database |
| D55 | SQLite migrations run with foreign keys off on a dedicated connection, checked by `PRAGMA foreign_key_check` before commit | Accepted | The table-rebuild recipe SQLite needs can't cascade-delete child rows |
| D56 | Raw SQL without arguments is sent exactly as written | Accepted | Operators like jsonb `?` in migrations and SQL files need no escaping; `??` only matters with arguments |
| D57 | The schema builder refuses non-portable requests up front (NOT NULL column added without default, `DEFAULT NULL` on NOT NULL, schema-qualified names) and shortens identifiers over 63 bytes with a hash | Accepted | A migration that passes on SQLite in development must not fail on PostgreSQL in production |
| D58 | `anetos gen` reads packages with the Go type checker (`golang.org/x/tools/go/packages`, in the `cli` module) and applies the runtime's column rules, shared through `internal/naming` and checked against `db.Columns` by a fixture test | Accepted | Generation never runs user code, works while unrelated code doesn't compile, and keeps the core module free of dependencies |
| D59 | A model is a struct embedding `db.Model`/`db.Timestamps`/`db.SoftDeletes` (at any depth), with a `TableName` method, or marked `//anetos:model`; `//anetos:skip` opts out; models must be in files without build constraints | Accepted | Covers the usual models with no annotation, and plain structs explicitly; DTOs next to models aren't picked up; the output doesn't depend on the platform that runs the generator |
| D60 | Output is one `models_gen.go` per package declaring `<Model>Cols`, an anonymous struct of `db.Column[FieldType]`; the column type is the field's type, pointers included | Accepted | Godoc and go-to-definition show every column; `Set(nil)` and `Pluck` work for nullable columns (compare with `new(v)`). Only files carrying the generator's header are replaced or removed |
| D61 | JSON fields get `db.JSONCol` (values encoded as JSON, `Pluck` decodes); `Column.Of(table)` qualifies a column; `db.Columns[T]` lists a model's columns | Accepted | Generated columns must work for every kind of field, including in joins |
| D62 | The developer tool is a Go tool dependency (`go get -tool`, `go tool anetos`); generated files are exempt from the SPDX header | Accepted | Each project pins the generator version it builds with; generated code belongs to the app, not to the framework's license |
| D63 | `view.Component` is `Render(ctx, io.Writer) error`, matching `templ.Component`; `web` renders any component, buffered | Accepted | templ works with no dependency in the core; html/template and others plug in; failed renders never send half a page |
| D64 | Sessions are encrypted cookies in v0.1 (AES-256-GCM, per-message HKDF keys from `APP_KEY`, a session-specific context with the cookie name as associated data), with idle and absolute expiry inside the payload, `__Host-` names when Secure, and lazy cookie creation | Accepted | No server state to run, nothing readable or forgeable by clients, no nonce-reuse limit per key; absolute expiry bounds replay since cookies can't be revoked; server-side stores come with v0.2 drivers |
| D65 | CSRF = `http.CrossOriginProtection` plus a masked session token; failures are 403 (not a nonstandard 419) | Accepted | Browser-provided origin checks stop cross-site posts; the token covers browsers without those headers; standard status codes |
| D66 | Static assets are served by a `view.Assets` the app declares, with content-hash URLs; htmx is bundled as `htmx.FS` | Accepted | Explicit (no context lookup), cacheable forever, no build step for the default stack |
| D67 | `APP_KEY` is required only by features that use it, which fail at startup with a generated suggestion; a set key must be 32 bytes of base64; `APP_PREVIOUS_KEYS` rotates keys; keys are `anetos.Secret` values that print, log and encode as `[redacted]` | Accepted | Apps without sessions don't need a key; a missing or malformed key is found at boot, not at the first request |
| D68 | Validation failures of browser form posts on routes with sessions redirect back with flashed errors and input; form posts key errors by `form` name | Accepted | The form experience developers expect: the form comes back with its errors and input; resolves O7 |
| D69 | Binary commands are registered on the `App` (`app.Command`, `app.AddCommand`) and dispatched by `app.Execute`: `run` is the default; commands run between Boot and Close unless they manage the app; exit 0/1/2; the packages that wire components register their commands | Accepted | One binary for serving, migrating and maintenance tasks; commands get the booted app's context; no global registry |
| D70 | `anetos new` writes a fixed, working project (templ views, sessions, CSRF, migrations, assets, a test, `.env` with a key), pins templ, and runs the go commands to finish it; `--replace` points at a checkout | Accepted | A new project runs and passes its test immediately; the end-to-end test of the tool builds one against this repository |
| D71 | `anetos dev` polls for changes (no fsnotify), regenerates, rebuilds, restarts the app on a free port and serves it through a proxy on the stable address, with SSE live reload and error pages | Accepted | No extra dependency, same behaviour on every OS and editor; the browser never sees a refused connection during restarts |
| D72 | `make:*` generators write new files from embedded templates and never overwrite; customizing templates (`stub:publish`) comes later | Accepted | Generated code is plain Go the developer owns |
| D73 | `db.Connect` opens the pool at once but pings when the app boots (right away if already booted) | Accepted | Commands that don't boot (`help`) work without a database; everything that boots still fails fast |
| D74 | `anetostest.New(t, setup)` builds the app with the app's own setup function (no test-only wiring) and finds what it needs (session manager, migration runner, database) in the container, which `session.New` and `migrate.New` now provide to; tests read `.env.testing`, never `.env` | Accepted | Tests exercise production wiring; a test can't migrate or wipe the development database by accident |
| D75 | Test isolation: a fresh in-memory SQLite database per test by default; otherwise migrations plus a per-test transaction rolled back at the end, with a savepoint per request | Accepted | Fast and parallel on SQLite; one migrated database on a server with no cleanup code; savepoints keep a failed statement from aborting the rest of a PostgreSQL test |
| D76 | The test client calls the router in-process and behaves like a browser (cookie jar, automatic CSRF token, `Referer`), rather than disabling CSRF in tests | Accepted | Tests go through the same middleware as users; forms tests need no token scraping |
| D77 | Factories are values (`factory.New(func(n int) T)`), with states as `With(func(*T))` returning a new factory, in `db/factory` so seeders can use them; related rows are made explicitly | Accepted | Typed, no reflection or registry; shared base factories can't be mutated by a test; relations stay explicit until relation handles (v0.1.x) |
| D78 | Response assertions are chainable methods reporting with `t.Errorf`; database assertions and `Create` are generic functions (`AssertDatabaseHas[T](app, conds...)`) | Accepted | Go has no generic methods; `Errorf` shows every failed check of a request at once |
| D79 | Fakes (clock, mail, queue, events, storage) ship with their features, not in F12 (done in B12: D136–D140) | Accepted | Nothing to fake in v0.1; each fake is designed with the API it replaces |
| D80 | Pagination links come from `web.PageURL(ctx, n)` (the current URL with `page=n`, other query parameters kept), and a trailing `url.Values` argument gives named-route URLs a query string; no pagination component | Accepted | Found building the blog from the docs alone; keeps filters across pages; markup stays the app's |
| D81 | `migrate --seed` needs `--force` in production like `db:seed`; plain `migrate` never does | Accepted | Seeding production by accident was possible; migrating on deploy must stay one command |
| D82 | Every exported identifier of public packages, struct fields and interface methods included, has a doc comment, checked by `make api-docs` in CI | Accepted | The v0.1 exit criterion, kept true by a tool rather than review |
| D83 | Relations are fields with a `rel` tag (`belongs_to`, `has_one` as `*R`; `has_many`, `many_to_many` as `[]R`), with `user_id` keys and `post_tag` pivots (the singular names in alphabetical order) and `fk`/`references`/`local`/`pivot`/`related_fk` options; keys are resolved on first use | Accepted | Declared where the data is, typed by the field; lazy resolution allows cycles (Post ↔ Comment); `<model>_id` keys, which most ORMs share |
| D84 | Eager loading runs one query per relation (and nesting level) and chunk of 1,000 parent keys, `WHERE key IN (…)` (many-to-many: related rows joined with the pivot), so each parent's rows come from one ordered query; primary-key order unless ordered; a loaded empty slice is `[]`, a missing pointer `nil`; parents sharing a key share one `*R`; relation keys are checked before the main query; `All` refuses `With`; a relation given twice is an error | Accepted | Predictable query count whatever the row count; stays under every database's parameter limit; stable output across databases |
| D85 | Relation handles are typed values, `db.Rel[T, R]`, generated in `TRels` by `anetos gen` (or `db.RelOf[T, R]("Field")`, checked at first use, so package-level variables are safe; `Err()` checks early); `With` takes `db.Relation[T]`, and nesting, conditions and order are methods on the handle | Accepted | The compiler rejects a relation of another model; no dotted strings (`"comments.author"`); no work at package initialization (a `TableName` reading configuration would run too early) |
| D86 | `WhereHas`/`WhereDoesntHave` are `EXISTS` subqueries (many-to-many through `IN (SELECT … FROM pivot)`), honoring the related model's soft deletes; a self-referencing relation aliases the inner table | Accepted | No duplicate rows and no `Distinct`; conditions use the related model's own column names |
| D87 | Pivot writes are `Attach` (idempotent, also under concurrency, through the dialect's conflict clause on the pivot's unique key), `Detach` (by ids; none is a no-op), `DetachAll` and `Sync`, each in a transaction; no pivot columns or timestamps yet. N+1 detection is deferred to v0.2 (B13) | Accepted | Covers the common many-to-many needs; an empty id list from a request can't wipe links by accident; request-scoped query tracking belongs with the v0.2 observability work |
| D88 | The cache store contract is bytes with a ttl (0 = forever) plus atomic `Add`, `Replace` (added in B2 for sessions), `Increment` (ttl only on creation; canonical decimal text; errors on non-integers and overflow) and owner-checked `DeleteIf`/`ExpireIf`; the typed API encodes values as JSON and finds the cache in the context, like `db`; keys carry `CACHE_PREFIX` (default `APP_NAME:cache:`), are UTF-8 without NUL and at most 250 bytes with it | Accepted | Small enough for any backend (memory, SQL, Redis, Memcached later) and all that locks and rate limits need; JSON is debuggable and survives restarts of mixed versions; fixed windows are what Redis `INCR`+`EXPIRE` gives; the prefix keeps `cache:clear` away from sessions and queues in a shared Redis |
| D89 | `Remember` computes once per key per process for concurrent misses (no cross-instance stampede lock), stores nothing when the function fails, and falls back to computing (with a warning) when the store fails or a stored value no longer decodes | Accepted | A cache outage or a deploy that changes a cached type must not take pages down; a distributed lock per miss would cost more than most recomputations |
| D90 | The database store uses its own connections on PostgreSQL and MySQL (a value cached or a lock taken inside a transaction stays after a rollback; `db.WithoutTx` makes that possible; it costs a second pool connection per transaction) but joins the context's transaction on SQLite, whose single writer would otherwise deadlock; keys compare exactly (MySQL `VARBINARY`: its text collations ignore case, accents or trailing spaces); expiry is Unix milliseconds on the database server's clock; `Add` is `INSERT … ON CONFLICT DO NOTHING` (MySQL `INSERT IGNORE`) plus deleting an expired row, `Increment` a `SELECT … FOR UPDATE` transaction; deadlocks and serialization failures are retried; expired rows are swept every few minutes after writes | Accepted | Locks must be visible to other instances at once and survive a rollback; on SQLite there is only one instance and one writer; one clock for every instance keeps leases exclusive; single statements and row locks stay correct under contention where compare-and-swap loops failed on MySQL |
| D91 | Locks are leases: a key holding a random owner token with a ttl, taken with `Add`, released and extended only by the owner; `Acquire` polls with exponential backoff (25ms to 1s) until the context ends; `WithLock`/`TryWithLock` release with a non-canceled context; no fencing tokens | Accepted | Works on every store with the same contract; a crashed holder can't keep a lock forever; fencing needs cooperation from the protected resource, which the scheduler and typical jobs don't have |
| D92 | Redis lives in `drivers/redis` (go-redis v9): `redis.Connect` makes one client per app from `REDIS_URL`, provides it, pings it at boot and closes it at shutdown, for the cache now and sessions, queues and pub/sub later; `anetostest` gives each test app its own `CACHE_PREFIX` and flushes it at the end | Accepted | A heavy dependency stays out of the core module; one connection pool per app; tests sharing a database or Redis cache can't see each other's items, even in parallel |
| D93 | Server-side sessions reuse the cache store contract: `SESSION_DRIVER` picks `cookie` (default), `database` or a passed driver; the cookie holds the encrypted session ID, the store holds the payload (encrypted, with its timestamps, without the ID) under a hash of the ID and `SESSION_PREFIX`; existing sessions are saved with `Replace` so a concurrent logout can't be undone; new IDs are written before the old entry is deleted; stored input is capped (64 KB, sessions 1 MB); a store read failure is a 503, a write failure is logged; no locking between concurrent requests | Accepted | One store implementation per backend for cache and sessions; revocable logins without a 4 KB limit; a leaked store or backup holds no usable session and no readable data; a failed write never loses the current session; forms can't fill the store; serving an empty session during an outage would log users out and overwrite their sessions; per-session locks cost more than rare lost writes |
| D94 | Rate limits (`web/ratelimit`) are fixed windows aligned to the clock, one atomic `cache.Increment` per limit per request, counted shortest window first and stopping at the first limit exceeded; keys hash the middleware name (or `Allow`), the key's kind and the client IP (IPv6 per /64) or `By` key; over a limit is 429 through the error handler with `Retry-After` and `X-RateLimit-*` headers; a cache failure fails the request; `Allow`/`Clear` serve login-style throttling | Accepted | Works on every cache store and across instances with a shared one; one round trip per limit; a /64 is what one IPv6 client controls; a limiter that silently switches off during an outage would make brute-force protection unreliable |
| D95 | `anetos new` projects call `cache.New` and migrate the cache and sessions tables, so switching `CACHE_DRIVER` or `SESSION_DRIVER` to `database` is a setting, not a code change (renaming the tables with `CACHE_TABLE`/`SESSION_TABLE` also means passing the names to `Migrations`) | Accepted | Switching is a setting, not a code change; the tables are small and unused until selected |
| D96 | Auth works with the app's own user type through `Authenticatable` (two methods) and `auth.Users[U]` (functions to find users and store tokens), generic over U; the session holds the ID and a password fingerprint; the user loads lazily; the core module depends on `golang.org/x/crypto` for argon2id and bcrypt | Accepted | No base model or table schema imposed; typed `auth.User[*models.User]`; a password change ends other sessions, built in; x/crypto is maintained by the Go team, and password hashing must be in the core for scaffolded apps |
| D97 | Password-reset and email-verification tokens are encrypted with `APP_KEY` (ID, expiry; resets add the password fingerprint) instead of stored | Accepted | Nothing to store, clean up or index; reset tokens become single-use by construction; rotating APP_KEY invalidates them, as expected |
| D98 | "Remember me" stores a random token with the user (a column) and puts it, encrypted with the ID and password fingerprint, in a second cookie; logout rotates it | Accepted | A random token per user, revocable per user without a sessions table; the fingerprint ends remembered logins on password change |
| D99 | API tokens are `<id>\|<secret>` with a SHA-256 hash of a 240-bit secret in `api_tokens`, abilities as JSON, optional expiry, last use written at most once a minute; session-authenticated requests pass every ability | Accepted | A random secret stored hashed, as personal access tokens usually are; a fast hash suffices for random secrets; lookups by primary key; bounded writes |
| D100 | Authorization is typed policies (`func(ctx, U, T) bool`) checked by generic functions returning errors with 401/403; no string gates or registry | Accepted | The compiler checks user and subject types; handlers return the error as is; nothing to register |
| D101 | Social login verifies ID tokens by issuer, audience, expiry and nonce but not by signature, because they are received from the token endpoint over TLS (OIDC Core 3.1.3.7); all endpoints must be https; state and PKCE protect the flow | Accepted | No JOSE/JWKS dependency or key-rotation handling in the core; the spec allows it for the code flow; PKCE and nonce stop code injection and replay |
| D102 | Social login doesn't create or link users itself: an app `Resolver` does, with `social_accounts` helpers; the guide and example link by provider account, and by email only when both the provider and the app verified it | Accepted | Account models differ per app; linking by unverified email allows pre-registration takeovers |
| D103 | `APP_URL` (the public base URL) joins the app config; social login needs it for redirect URIs, and mail links will | Accepted | Deriving URLs from the request's Host is unreliable behind proxies and spoofable |
| D104 | Jobs are structs with `Handle(ctx) error`, registered with `queue.Register[J]` and stored as a JSON envelope (`id` a UUIDv7, `job` the registered name, `data` the fields); the name defaults to the Go type; dispatching an unregistered type is an error and a worker fails an unknown one; dependencies come from the context, not from `Handle`'s parameters | Accepted | Typed and explicit like typed handlers; one registry lookup per job, no per-job reflection beyond decoding; JSON is debuggable, survives mixed versions and resolves O3 (no codec plug-ins); the context already carries the app's services |
| D105 | Stores lease reserved jobs: reserving moves the job's available time to the lease's end (the longest registered timeout plus 30s), adds an attempt and sets a fresh token, and `Delete`, `Release` and `Fail` act only with that token; a job reserved past its tries (its worker died during the last one) fails without running; times follow the store server's clock; the database store reserves with `FOR UPDATE SKIP LOCKED` (PostgreSQL, MySQL 8.0, MariaDB 10.6+; SQLite updates atomically), Redis with a sorted set per queue and Lua scripts; failed jobs are kept by each store | Accepted | At-least-once with one index and no sweeper: a crashed worker's job comes back by itself; the token stops a worker whose lease ran out from deleting or failing the job under the next one; no lease extension keeps the store contract small, at the cost of slower redelivery when one job type has a long timeout |
| D106 | The database store writes dispatches in the context's transaction (also with `queue.AfterCommit()`, when the transaction is on its database); other stores push at once, and `queue.AfterCommit()` defers the dispatch to `db.AfterCommit` (errors logged; returned when it runs at once, without a transaction); the sync driver runs the job once, in `Dispatch`, with the caller's context, ignoring delays and returning its error | Accepted | The database driver is a transactional outbox for free; Redis can't join a SQL transaction, so the app chooses; sync is for development and tests, where seeing the error matters more than retries |
| D107 | Retries default to 3 tries with exponential backoff (10s doubling to 10m, ±20% jitter), per type `Tries`/`Timeout`/`Backoff`; `queue.Permanent` fails at once; a job out of tries is kept as failed and its optional `Failed` method runs; workers run in `StageWorkers`, stop reserving at shutdown, give running jobs half of `APP_SHUTDOWN_TIMEOUT` (`ShutdownGrace`, capped by `Supervisor.ShutdownDeadline` minus 2s), then cancel them and put those that stop back without counting the attempt (unless they return a permanent error); failed jobs keep a sanitized error (valid UTF-8, no NUL, at most 64 KB); `queue:retry all` retries the jobs failed when it started | Accepted | The usual knobs with safer defaults; jitter avoids retry storms; producers (HTTP) stop before workers so their last jobs still run; a deploy doesn't use up a job's tries; a failure every store can record never leaves a job looping |
| D108 | `db.WithTestTx` marks a test's transaction: `AfterCommit` callbacks registered in it run at once, and those of a `db.Tx` directly inside it run when that commits; `anetostest` uses it, and gives each app its own `QUEUE_PREFIX`, purging its Redis keys at the end | Accepted | Tests behave like production for after-commit work, so `queue.AfterCommit()` jobs run in tests; `db.WithTx` keeps never running them, since its owner commits outside db's view |
| D109 | Events are values of any type, matched by their exact dynamic type; listeners are `func(ctx, E) error` added with `events.On`/`OnAsync`/`OnQueued[E]`; `On` listeners run in order in `Emit` and the first error stops them; emitting a type without listeners is fine, and interface types can't be listened to (an error); listener names default to the function's name | Accepted | Typed like handlers and jobs, with one map lookup per Emit; no event interface to implement; exact types keep matching predictable (no interface or embedding dispatch); events are announcements, so no listener is no error |
| D110 | Async listeners each have a bounded pool (`Concurrency`, default 1) and buffer (`Buffer`, default 1000; `Emit` waits for room until its context ends), started lazily; they get events after the transaction commits, with a fresh context of the app's values; errors and panics are logged; the bus is closed in a shutdown hook (added last in setup) that refuses new events except those async listeners emit, gives them the remaining budget, then drops what is buffered and cancels them | Accepted | A pool per listener isolates a slow listener (O4); backpressure instead of unbounded memory or silent drops; after-commit avoids acting on rolled-back changes; a shutdown hook (not a supervised component) also drains in tests and commands, which never call Run |
| D111 | Queued listeners are function jobs: `queue.RegisterFunc[T](q, name, fn)` / `DispatchFunc`, named `event:<listener>`, dispatched with `queue.AfterCommit()`; anonymous and generic functions must be named; function jobs can't take interface payloads | Accepted | Each listener gets its own tries, timeouts and failed jobs; one generic job type per event couldn't; function jobs are also useful on their own (closures over dependencies); stable names keep queued events working across deploys |
| D112 | The broker contract is `Publish`, `Prepare` and `Subscribe(ctx, spec, handle) error`, where the broker owns pulling, flow control (at most `Concurrency` in flight) and settling, and `handle` returns an `Outcome` (ack, or redeliver after `RetryAfter`); messages carry `Attempt` (0 when the broker doesn't count) | Accepted | Fits pull loops (Redis) and push-style clients that manage leases themselves (Google's `Receive`); the framework keeps decoding, timeouts, retries and dead-lettering in one place; brokers that can't delay or count say so (conformance feature flags) instead of the contract pretending |
| D113 | Subscriptions default to `<topic>.<APP_NAME>` and are prepared when the app boots (a provider), or when `Listen` runs after boot; Redis groups start at the stream's end; Google subscriptions must exist unless `PUBSUB_GCP_CREATE` (without it Prepare makes no API call, so least-privilege accounts work); Google IDs escape unsupported characters as `%XX` and are validated; topics have no prefix by default (`PUBSUB_PREFIX` exists for isolation, and tests) | Accepted | Each service gets every message and scales by running more processes; messages published between deploy and the first listener aren't lost; production infra (IAM, retention, dead-letter policies) belongs to infra tools, not app boot |
| D114 | Retries and dead letters are the framework's: a failed message is redelivered after `Backoff` (10s doubling to 10m, jitter) until `MaxAttempts` (default unlimited), then published to `DeadLetter` with `anetos.*` attributes and acked, or dropped and logged without one (the dead-letter publish is retried for 10s before the message is nacked); `Permanent` errors (any error with `Permanent() bool`, so `queue.Permanent` too) and undecodable bodies skip the retries; `MaxAttempts` without delivery counts is logged once; `PubSub.Run` restarts failed listeners like the supervisor; messages stopped at shutdown are redelivered whatever MaxAttempts says | Accepted | Uniform across brokers; unlimited by default never drops data silently; Google's own retry policy and dead-letter policy apply where the framework can't (no delays; attempts only with a policy), documented |
| D115 | Redis Streams: a failed message stays pending, its retry time in a per-group sorted set and its idle time set (`XCLAIM … IDLE … JUSTID`) so it can be claimed then (or after the ack timeout, to be put back to sleep if not due); claims use `XAUTOCLAIM … JUSTID`, and only due messages are claimed again without JUSTID, which counts the delivery; abandoned ones after the ack timeout (listener timeout + 30s); `Attempt` is the group's delivery count; streams are capped at about `PUBSUB_REDIS_MAXLEN`; consumers without pending messages are removed when they stop | Accepted | Backoffs of any length with exact delivery counts (waiting isn't a delivery); due retries are found in the sorted set directly, so many waiting messages don't delay them; each claim decision is one Lua script (remove a due retry time and claim; deliver a message without one only if this consumer owns it), so consumers sharing a group never both deliver a retry; retry times follow the server's clock; at-least-once survives crashed consumers; trimming bounds memory, at the documented cost of messages a slow group hasn't read |
| D116 | Cron expressions are parsed by the framework (five fields, minute resolution, names, macros; day of month and day of week OR-ed when both are restricted, as in cron); a schedule's time zone is its own (`In`) or `SCHEDULE_TIMEZONE` (default the app's zone, D188); times are matched on the wall clock, so a time a clock change skips doesn't run that day and one it repeats runs twice (a day whose midnight is skipped starts after the change); `*` fields (`*/n` too) count as unrestricted; the search looks 401 years ahead (the Gregorian cycle), so an expression that never matches is an error when added | Accepted | No dependency for ~150 lines; cron syntax is what developers know, the helpers cover the common cases readably; wall-clock matching is predictable and documented, while cron's special DST rules surprise; UTC by default avoids DST entirely |
| D117 | The scheduler is one supervised component (role `scheduler`, `StageScheduler`, restarted on failure), added when the app boots if it has tasks; tasks are named `func(ctx) error` with the app's values; it sleeps until the earliest next run and starts due runs in goroutines; missed runs (no scheduler running) are skipped and a late wake-up runs each task once; failures and panics are logged, never retried (`schedule.Dispatch` dispatches a queue job instead); `schedule:run` runs a task now | Accepted | No crontab or per-minute process; one binary scales with `--only=scheduler`; catching up after downtime would run bursts of stale work; retries belong to the queue, which already has them; names make logs, locks and commands stable |
| D118 | `OnOneServer` takes a cache lock per run, `schedule:<task>:<UTC minute>`, for an hour, never released; `WithoutOverlapping` takes `schedule:<task>:running` for the run, a 3-minute lease extended every minute while it goes, released when it ends; both need `cache.New` (checked at boot, and by `Add` after it) and the memory store logs a warning for `OnOneServer`; skipped overlapping runs are logged as warnings | Accepted | Instances agree on a run by its scheduled minute, even with clock skew under an hour; keeping the run's lock stops a slow instance from running it again; a heartbeat lease is held exactly as long as the run lives (a fixed ttl either blocks the task for hours after a crash or lets a slow run overlap); locks are cache leases (D91), so any shared store works |
| D119 | At shutdown the scheduler stops starting runs and gives running ones half of `APP_SHUTDOWN_TIMEOUT` (capped by `Supervisor.ShutdownDeadline` minus 2s; `WithShutdownGrace` without an app), then cancels their contexts and waits | Accepted | Same rule as the HTTP server and queue workers (D107); the stages share one deadline, so time a slow task uses is time listeners and workers don't get: long work belongs in a job (`schedule.Dispatch`) |
| D120 | A mailable is any type with `Build(ctx) (*mailer.Message, error)`; the HTML body is a `view.Component` (templ) rendered with the send's context, the text body a string (templ would escape it), generated from the HTML by an internal converter when empty; rendering validates (addresses parse exactly as dot-atoms, a recipient, no CR/LF in subject, names, headers or metadata, no overriding of the message's own headers, length limits so header lines fold within 998 characters) and yields `mailer.Outgoing`, the JSON form transports get and validate again | Accepted | Typed and explicit like jobs (no reflection, no magic view lookup); templ keeps emails compiled and type-checked; validation at render stops header injection for every transport; a text part matters for deliverability, and a small converter avoids adding golang.org/x/net to the core |
| D121 | Transports are `Send(ctx, *Outgoing) error`; core: log (default), SMTP on net/smtp (URL config, an `anetos.Secret`; one connection per email; STARTTLS required unless the host is local — localhost, 127.0.0.1, ::1, as net/smtp sees it — or `tls=none`, which refuses a password; AUTH PLAIN or LOGIN only over TLS or to a local host; non-ASCII addresses only with SMTPUTF8; replies ≥ 500 permanent, except 552 to a recipient) and memory; API drivers are driver modules (`plugins/postmark`, standard library only; 422/401/403/413 permanent, except code 405, an account that can't send for now) until the plugin system (B11) | Accepted | The log default never emails anyone by mistake; one connection per email is simple and enough for queued sending (pooling can come later without API change); TLS by default for remote servers protects credentials; permanent errors use the shared `Permanent() bool` convention (D114), so queued mail fails at once instead of retrying a rejected address |
| D122 | `mailer.Queue` renders when queued, in the caller's context, and dispatches the function job `mail:send` (registered by `mailer.New` when the app has a queue, or at boot when `queue.New` came later) with the `Outgoing` as payload; the `Message-ID` stays across retries, and the `Date` is set when the job sends | Accepted | No registry of mailable types to keep in sync with workers; the email is what the request saw (not data changed later); errors in the mailable surface in the request; the costs (attachments in the payload, failed jobs keeping the email) are documented, with `Send` from a job of your own for large files; a Date in the past after a delay would look like spam |
| D123 | Links in emails use `mailer.URL(ctx, path)` on `APP_URL` (an error without it); `anetostest` forces `MAIL_DRIVER=memory` and defaults `APP_URL=http://example.test` (the test client's site) and `MAIL_FROM_ADDRESS=test@example.com` | Accepted | Emails leave the app, so links must be absolute and must not come from the request's Host (D103); tests never send real email, and mail tests work without extra settings; richer mail assertions come with the fakes (B12) |
| D124 | Storage splits a small `Backend` contract (`Put` replacing whole files, `Open`, `Stat`, `Delete` without error for missing files, `List` by prefix in byte order, `Copy`; optional `URLSigner`) from the `*Disk` apps use, which checks paths (relative, slash-separated, no `.`/`..`/empty segments, backslashes, control characters or bidirectional overrides, ≤ 1024 bytes and 255 per name: rejected, never cleaned), sets content types (never an active type by sniffing) and builds URLs; `ErrNotFound` and `ErrInvalidPath` report 404 to the web package; `storagetest` is the conformance suite | Accepted | Backends stay easy to write (GCS, Azure as plugins) and behave alike, tested by one suite; rejecting bad paths makes traversal impossible by construction rather than by a cleaning rule; byte-order listing is S3's and costs local disks a per-directory sort |
| D125 | The default disk is configured with `STORAGE_*`; `STORAGE_DISKS` names more, each read with `STORAGE_<NAME>_*` through a remapped config source, inheriting `STORAGE_DRIVER`, and the settings its driver lists (S3 region, endpoint, keys, path style) as a group, only if it sets none of them, but never locations (root, URL, public, bucket, prefix); `anetostest` forces `STORAGE_DRIVER=memory` | Accepted | Env-only configuration, like the other services, without a config file; shared credentials aren't repeated, and locations can't collide by inheritance; tests never write files to the project |
| D126 | The local backend opens every file through an `os.Root` on `STORAGE_ROOT` (no path or symlink escapes; an escaping link is a missing file), writes to a hidden temporary file that it syncs, renames over the target and then syncs the directory, skips symlinks and temporary files when listing, derives content types from extensions (keeping none), uses inode, mtime and size as the ETag, and leaves empty directories | Accepted | `os.Root` (Go 1.24+) closes symlink and TOCTOU escapes the path check alone can't; rename gives readers the old or new file, never part, and a failed upload leaves nothing; removing empty directories would race with concurrent writes |
| D127 | Visibility is per disk (`STORAGE_PUBLIC` with `STORAGE_URL`), not per file; temporary URLs come from the backend (`URLSigner`: S3 presigning, ≤ 7 days) or are `STORAGE_URL`/path?token= with the disk name, path and expiry encrypted with `APP_KEY`, which `Disk.Handler` checks; the handler serves GET/HEAD with one range (several get the whole file), ETags and conditional requests, `nosniff`, `private, no-store` for signed responses, and active types (`IsActive`: HTML, XML and SVG, JavaScript in all its types, CSS) as `application/octet-stream` attachments under `Content-Security-Policy: sandbox`; the S3 driver stores active types with `Content-Disposition: attachment` | Accepted | S3 buckets block per-object ACLs by default, so per-file visibility would mislead; signed local URLs give local disks temporary URLs without a public directory; encryption (not just a MAC) reuses the key-rotation machinery; serving user uploads from the app's origin needs the active-content guard, and an attachment served as a script type would still run through `<script src>`; multi-range requests multiply reads (each an S3 request) |
| D128 | `drivers/s3` uses minio-go (Apache-2.0), not aws-sdk-go-v2: S3-compatible stores first, one module, presigning built in; `Open` reads the object with one GET (a read after `Seek` fetches a range with `If-Match`, failing if the object changed); readers of known size are sent from where they are (a section of a `ReaderAt`) in one request or parts, others buffered up to 8 MB (one request if shorter, 8 MB parts if not), and empty bodies as `http.NoBody`; a broken-off `List` drains minio-go's channel; a not-found `Stat` checks once that the bucket exists; tests run the suite against gofakes3 in process and, with `ANETOS_TEST_S3_URL`, a real S3-compatible server | Accepted | minio-go's defaults suit R2, MinIO and B2 as well as AWS; one GET makes a concurrent replace invisible to a reader (minio-go's lazy object issued a second, conditional request); minio-go allocates a ~530 MB part buffer for an unknown size unless told a part size; the fake doesn't verify signatures, so a real server (verified with versitygw) covers SigV4 |
| D129 | The plugin API is `ext.Plugin` (`Name()` only) plus capability interfaces, each given the one service it adds to (`Routes(*web.Router)`, `Jobs(*queue.Queue)`, …), instead of the `Register(*Registrar)`/`Boot` pair of the draft; no `HasViews`/`HasAssets` | Accepted | A plugin reaches only what it declares, and `plugins:list` can say what it adds; templ views are Go code and assets are a route, so `fs.FS` capabilities would add nothing; supersedes D23's open question |
| D130 | Plugins are wired by an explicit `ext.Load(app, plugins(), opts...)` at the end of `setup`, after the services; a capability whose service is missing is an error naming the `New` to call; `Load` after boot is an error | Accepted | Explicit over magic: the order of setup is visible in `main.go`, and the services a plugin uses exist when it's loaded |
| D131 | `Load` enforces the namespaces: name `^[a-z][a-z0-9-]{0,39}$`, unique; routes in `Router.Group(prefix).As(name+".")` with prefix `/<name>` or `ext.Mount`'s; commands `<name>:`; the migration set named `<name>` (`migrate.Runner.Add`); settings `<NAME>_` (`config.Keys`), not inside a longer plugin name's prefix; the framework's names (`app`, `queue`, `migrate`, `plugins`, …) are reserved. Jobs and tasks by convention | Accepted | Two plugins can't collide with each other or the app where collisions are silent (routes, commands, tables' migrations, env); accidents, not abuse, since plugins are trusted code |
| D132 | `anetos.Version()` is the core module's version in the app's build info (`v0.2.0-dev`, the source's next release, for a replaced module or a pseudo-version); `Requires()` is checked by `ext.Satisfies` (comparisons `>= > <= < =` of `vX.Y.Z`, joined by commas; a prerelease counts as its release) in `Load` | Accepted | Compatibility errors appear when the app is set up, naming both versions; a minimal grammar is enough for "this minor series" and keeps x/mod out of the core |
| D133 | A plugin's settings are its own struct (`Config() any`), filled by `config.Bind` in `Load`; a bind error doesn't fail `Load` but registers a provider that fails boot, so commands that don't boot (`plugins:env`, `plugins:list`, `ManagesApp`) still run; no config stub is generated in the app | Accepted | Resolves O5: settings stay typed in one place, and `anetos add` can ask the app for them (`plugins:env`) before they are set |
| D134 | `anetos add` writes a generated `plugins.go` (read back in its list's order; import names avoid `main`'s declarations), checks with `go build` and the built app's `plugins:env` (so `ext.Load` refusals count), restores `go.mod`/`go.sum`/`plugins.go` on any refusal, reports an Anetos upgrade `go get` made, and appends missing keys to `.env.example` (`plugins:env` quotes values for `.env`); `anetos remove` reverses the first three, leaving settings and tables | Accepted | Installation is code generation (Go has no runtime discovery); a failed add leaves the project as it was |
| D135 | First-party plugins live in `plugins/<name>`, one module each, importing only public packages; the Postmark transport moved from `drivers/postmark` (unreleased) to `plugins/postmark`, which adds the webhook, suppression list, job and commands | Accepted | The roadmap's proof that the public API suffices: one module installs with one command and adds routes, a migration, config, commands and a job |
| D136 | The app has a clock: `App.Now()`, `App.SetClock(fn)` (nil: the system's), and `anetos.Now(ctx)`, which reads the clock of the app in ctx (every app context carries it) or `time.Now`; framework code that produces or checks times an app observes reads it (`New` wires the components' `now` to `app.Now`; code with a context calls `anetos.Now`), while durations, timeouts, loops and database or Redis server time stay real | Accepted | No global clock to swap, so parallel tests each freeze their own app; context-carried like the app's other services; servers' clocks can't be faked, so they are documented as out of reach |
| D137 | Test fakes are switches on the real services plus recording, not substitute implementations: the queue, event bus, mailer and pub/sub get `Observe(fn)` (also usable for instrumentation) and the first three's dispatch paths a `Fake()` that records only; anetostest observes every app and fakes on request (`FakeQueue`, `FakeEvents(types…)`, `FakePubSub`) | Accepted | Tests use the app's own setup unchanged; a recorded job is exactly what was dispatched (after commit, encoded), so checks see what a worker would get; one small hook per service instead of a fake per driver |
| D138 | Assertions are generic functions over the recorded values with a match func (`AssertDispatched[J](app, match)`, `Jobs[J]`, `AssertEmitted[E]`, `AssertMailSent[M]`, `AssertMailQueued[M]`, `AssertPublished[T](app, topic, match)`), decoding jobs and messages from their JSON; failures list what was recorded | Accepted | Typed (design principle 3) without reflection-based matchers; Go methods can't have type parameters, so they are functions taking the app |
| D139 | Mail and storage get no fake switch: tests already force `MAIL_DRIVER=memory` and `STORAGE_DRIVER=memory`; the mailer's records say sent (`Send`, once the transport took it) or queued (`Queue`, once dispatched), and `app.Disk(name)` asserts on files | Accepted | Nothing leaves the process in tests already; what was missing was typed checks |
| D140 | `anetostest`'s clock: `Freeze(t)` (zero: now) truncates to microseconds, what databases store, so times read back compare equal; `Travel(d)` moves a frozen or a running clock; the test client's cookie jar reads the app's clock | Accepted | A frozen time equals the stored timestamps; cookies and server-side lifetimes expire together |
| D141 | Units of work are a kernel concept: `anetos.Unit{Kind, Name}`, `App.AroundUnits(fn)`, `App.HasAroundUnits()` (so callers skip building a unit's name when nobody listens) and `App.StartUnit(ctx, u)`, called by the server (a global middleware), queue jobs (workers and the sync driver), async listeners, pub/sub listeners and scheduled tasks; queued listeners are jobs | Accepted | One hook covers every way an app does work, so request-scoped features (N+1 detection, later tracing) aren't web-only and packages don't import each other |
| D142 | Repeated-query detection counts queries by their SQL text (placeholders, so one shape whatever the arguments) per unit and DB, reports at the unit's end each query run at least `DB_REPEATED_QUERIES` times (default 5 in development and testing, off elsewhere; 0 off, else ≥ 2) as a warning and to `DB.OnRepeatedQuery` functions | Accepted | The query builder writes a shape the same way every time; a threshold of 5 keeps a handful of deliberate repeats (two `Find`s) quiet; counting is a map lookup, and nothing at all when off |
| D143 | The report names the caller: when a count reaches the threshold, the stack is read once and the first frame whose module (from the binary's build information) is neither the framework's (the core and `drivers/…` modules) nor the standard library's (no module) is kept as `dir/file.go:line`; package main, examples and `plugins/` count as app code; without build information, a name list decides | Accepted | Says where the loop is without paying for a stack per query |
| D144 | The framework's database stores (cache, queue, sessions) and validation rules' queries use `db.Untracked(ctx)`, which apps can use too; an operation the db package splits into chunks (`With` over more than 1,000 keys, large `CreateMany`, pivot writes) counts each statement once; a nested unit counts its own queries, afresh even inside `Untracked` or a chunked operation; code outside a unit can call `DB.Track`; `anetostest` records reports (`RepeatedQueries`, `AssertNoRepeatedQueries`) | Accepted | A cache read per key, a rule per slice element or a job per item is by design or not the app's to batch, and the framework's own batching isn't an N+1; tests turn the warning into a check |
| D145 | `make:auth` writes complete, owned files (model, handlers, pages, emails, routes, migration, `setupAuth`, tests) into an `anetos new` project; it refuses when a file exists or a name they declare is taken in its package (parsed), removes what it wrote if a write fails, and checks the project builds; the one edit of an existing file is a `setupAuth` call inserted after the `routes.Register(srv.Router(), sessions)` statement of `func setup` (found with go/ast), else printed | Accepted | The generated code is the app's to own, as with Rails' authentication generator and Laravel's starter kits, without silently rewriting the developer's code; a fresh project works with one command |
| D146 | The generated code is tested by the CLI's own test: a new project gets `make:auth`, builds, migrates and passes the generated `auth_test.go`; `examples/auth` stays the library-level example the Authentication guide follows | Accepted | Templates can't drift into code that doesn't compile or work; the guide's code stays region-checked |
| D147 | Generated accounts send the verification and reset links with `mailer.Queue` (rendered now, sent by a worker; synchronous in tests), as absolute URLs on `APP_URL` (`mailer.URL`), to the address alone; registration creates the user and queues the email in one transaction (`queue.AfterCommit`); reset links are limited per address and resent verification links per account, besides per IP; `examples/auth` sends with `mailer.Send` and logs a failed verification email | Accepted | A slow or failing mail server doesn't slow or fail registration and reset requests (the queue retries); links work from any mail client |
| D148 | `anetos.Logger(ctx)` returns the app's logger from the context (an app context value, like the clock), else `slog.Default()`; the app never calls `slog.SetDefault` | Accepted | Jobs, listeners and tasks log with the app's level, format and attributes; a process-global default would follow the last app created (tests create many) and would reroute the standard `log` package (`log.Fatal` at INFO) |
| D149 | Social login is tested through the real flow against a stand-in: `anetostest.FakeSocial()` runs an OpenID Connect provider on a local TLS server and provides a stub (`internal/socialstub`, so apps can't) before `setup`; with `APP_ENV=testing` only (elsewhere `New` fails), `social.New` points every provider at it (names, titles and scopes kept), `social.Configured` keeps them all, and `app.SocialSignIn(redirect, account)` plays the provider's page. Providers with a `Profile` function (GitHub) sign in as OpenID Connect ones there | Accepted | Apps test their resolver and routes without hooks of their own (`examples/auth` used package variables for a fake), and state, PKCE and ID token checks still run; ID tokens aren't signature-checked (D101), so a stub reachable in production would let its issuer sign in as anyone |
| D150 | `make:auth` includes sign-in with Google and GitHub (`handlers.SocialUser`, linking by provider account, and by email only when verified on both sides), each provider on once its `SOCIAL_<NAME>_*` settings are set (appended, empty, to `.env` and `.env.example`); `social.WithHomeURL("/dashboard")` sends every sign-in where password logins go. Supersedes B14's choice to leave social login out | Accepted (the home page: superseded by D237) | Google login was a v0.2 promise; unused, it costs a table and two hidden routes (404); the v0.2 walkthrough found adapting the guide to a `make:auth` app the main blocker |
| D151 | `anetos new --replace` replaces every module of the checkout (core, tool, `drivers/*`, `plugins/*`); `anetos add` runs `go mod tidy` after writing `plugins.go` | Accepted | First-party drivers and plugins install in framework-development projects as they will for users; the plugin becomes a direct requirement |
| D152 | v0.2's exit criteria are shown by `examples/saas`, an `anetos new` + `make:auth` app, and its `roles_test.go`, which builds the binary and runs it as `http`, `workers`, `listeners` and `scheduler` processes (SQLite shared through files, Redis for pub/sub when `ANETOS_TEST_REDIS_URL` is set), then as one; it waits for the scheduler's next minute and is skipped by `-short` | Accepted | Role splitting is checked end to end on every CI run, not only described; a minute of test time is the price of a real scheduler tick |
| D153 | Database features are capability-checked at boot: each dialect's capabilities (`FullText`, `BM25`, `Vector`) are probed on the server where they depend on it (extensions, versions); features declare what they need, and the app refuses to start when the configured database can't provide it, with the setting, the database and the alternatives in the message; `anetos new`, `migrate` and tests apply the same rule | Accepted | A configuration that can't work fails at deploy, not on a user's first search; no silent fallback to a weaker feature |
| D154 | Full-text search belongs to the data layer: opt-in per table (`t.SearchIndex` in a migration), `q.Search(text)` ranked and paginated on PostgreSQL (`tsvector` + GIN), SQLite (FTS5 with sync triggers) and MySQL/MariaDB (`FULLTEXT`), with their differences documented | Accepted | Most apps need a search box, and their database can serve it; declared rather than automatic, because each index costs space and writes, and needs a language and fields chosen |
| D155 | `DB_SEARCH_RANKING=default\|bm25`: default is each database's best built-in ranking; `bm25` is a boot-time requirement, met by SQLite's FTS5 and by PostgreSQL with pg_textsearch (PostgreSQL licence), refused on MySQL; ParadeDB's `pg_search` isn't the documented choice (AGPL-3.0) | Accepted | BM25 ranks better than `ts_rank`, which ignores how common a word is; a permissive licence matters to apps shipped commercially |
| D156 | AI is integration, not a framework: the core `ai` package holds the provider contract, messages, streaming, the agent loop and the fake; providers are driver modules wrapping the official SDKs (Anthropic, OpenAI and OpenAI-compatible, Gemini first), with access to the native client; no wrapping of LangChainGo, Genkit or Eino | Accepted | Our value is the app around the model (typed output, tools as the user, queues, storage, tests); a thin contract survives providers' fast changes, and the escape hatch covers what it doesn't |
| D157 | Structured output and tools are typed: JSON schemas built once per Go struct (json names, `description` tags, the `validate` rules JSON Schema can express), model output and tool input checked with `validate` tags (output retried once with the errors; not when cut off or refused), tools run with the caller's context so auth and policies apply, a step limit on the tool loop, every model request logged and every tool call run as a unit of work | Accepted | Typed handlers' design applied to models; the model chooses which tools to call, so tools get no more power than the user has |
| D158 | AI is tested without the network: `anetostest.FakeAI` scripts replies, typed outputs and tool calls and records prompts; provider drivers pass a conformance suite against recorded responses, and live only when their key is set | Accepted | Model output varies and costs money; app tests must be deterministic and free |
| D159 | Vectors and hybrid search: `ai.Embed`, vector columns (`t.Vector`), `q.Similar(model, v)` on pgvector, MariaDB 11.7+ and SQLite (a Go function the driver registers, scanning every chunk, as the pure-Go driver can't load `sqlite-vec`), refused on MySQL Community (`DISTANCE()` is HeatWave-only); `q.Hybrid(text, model, v)` merges keyword and vector rankings by reciprocal rank fusion (k = 60) | Accepted (S2) | Retrieval for agents works best with both kinds of match; rank fusion needs no score normalization; capability checks (D153) keep unsupported setups from starting |
| D160 | `DB_SEARCH_LANGUAGE` defaults to `simple` (no stemming, every language), and every search word matches as a prefix on every database; a language (`english`…) is opt-in. Indexes record the language and ranking they were built for, and a mismatch with the settings stops the app at boot until `search:reindex` | Accepted | `simple` is never wrong, only less generous, and behaves alike on MySQL (which can't stem); prefix matching recovers most of stemming's recall and gives search-as-you-type; a language baked into an index can't silently disagree with the queries |
| D161 | Embeddings (S2) live in a companion table per searchable model (`post_embeddings`): one row per chunk (record id, position, the chunk's text, the vector, the embedding model's name, a content hash), filled by queue jobs after commits; searches use only the current model's chunks, so switching models (same size) is `ai:embed` re-embedding in place, not a second table; a new size is a new migration | Accepted (S2) | Retrieval works on passages, not whole records; vectors (~6 KB) would bloat the model's table; models change and their sizes differ, and a vector index needs one size; unchanged content is never embedded again |
| D162 | The migration is a search index's only declaration: no model tags; each database's objects have fixed names (`search_vector`, `search_text`, `<table>_search` and its triggers), so queries need only the table and the settings; the `search_indexes` table records columns, language and ranking for the boot check and `search:reindex`; MySQL search words its index skips (short and over-long words, stop words: InnoDB's default list, or the configured stop-word table) stay as optional prefixes, required only when no indexed word remains; `cmd.Command.ChangesSchema` marks the commands that may run with out-of-date indexes | Accepted | One source of truth that can't disagree with the schema; no per-query metadata lookup; a required word MySQL doesn't index would make every search fail, and dropping it would lose prefix matches ("ca" finding "cat") |
| D163 | AI calls are functions over the context's client: `ai.Generate` (text), `ai.GenerateObject[T]` (returns `T, *Result, error`) and `ai.Stream` (`iter.Seq2[Event, error]`, ending with `EventDone` and the `Result`); options apply in order (the client's defaults from `AI_*`, an `Agent`'s, the call's); `Agent` is reusable settings and an `Option`; every call returns a `Result` (steps, total usage, the whole conversation as JSON-ready messages); `ai.New` and the `AI_*` settings are in A1, the provider drivers in A2 | Accepted | One way to call, like `db.Query[T](ctx)` and `mailer.Send(ctx, …)`; usage is always at hand without a second API; a typed result can't hide the usage behind generics; an agent passed to `GenerateObject` gives typed answers with tools for free; the settings and the fake had to exist for A1's tests |
| D164 | A tool's error is told to the model only if it has a 4xx status, and only as a web client would see it (status text, the message and fields of the `HTTPError` that has the status via `ClientMessage`/`ClientFields`, field messages of a validation error), so it can correct its input or tell the user; any other error stops the call and is returned; invalid input is an `*ai.InputError` (422); unknown tool names are told to the model; tools run one at a time | Accepted | The same line the web layer draws between the client's mistakes and the server's failures; internal causes (SQL, hosts) never reach a model that could repeat them; sequential calls keep a request's transaction usable |
| D165 | `anetostest` forces `AI_PROVIDER=fake` (over the environment; `Env` can choose another, and `FakeAI` swaps the fake back in), which answers only scripted replies (a request with none fails) and records requests; model requests are logged with provider, model, step, stop, tokens and duration, never content | Accepted | A test can't call a paid model by accident, and an unscripted request is a bug in the test, not a default answer; prompts and answers are users' data, while tokens and times are what operators need |
| D166 | `ai.Reasoning{Provider, Text, Data}` is a message part: reasoning state a provider returns and needs back (Anthropic thinking and redacted thinking blocks with their signatures, Gemini thought signatures), placed before the part it belongs to, excluded from `Message.Text`, marshaled with the conversation, and left out by other providers; Gemini's driver puts its documented placeholder signature on a step's first function call that has none and didn't come from Gemini; a cut-off answer's tool calls get error results instead of running | Accepted | Thinking models fail or degrade without their reasoning after tool calls (Gemini 3 refuses function calls without their signature); an opaque, provider-tagged part keeps the message model closed and conversations mostly portable between providers (Claude with extended thinking can't continue another model's tool call) |
| D167 | Drivers adapt schemas with `Schema.Map(SchemaOptions{Keywords, Formats, AllRequired, NullableAnyOf})`: the constraint keywords and string formats a provider takes stay, the others become words in the description ("at most 20 characters"), properties keep field order (a provider may reorder: Anthropic puts required ones first); OpenAI's strict mode only when the schema has no maps or `any` values; Anthropic refuses those for structured output before sending; tool inputs get full JSON Schema except on Gemini | Accepted | Providers reject unknown keywords in structured output, and each takes a different set; the model still sees every rule, and validation enforces them; field order guides the model's writing |
| D168 | Drivers are tested by `ai/aitest` on cassettes: recorded HTTP exchanges per test (method, path without keys, canonical JSON body; status, content type, body), replayed through the SDK's HTTP client, with the requests compared; `ANETOS_AI_RECORD`, `ANETOS_AI_LIVE` and `ANETOS_AI_UPDATE_REQUESTS` switch modes; drivers require `AI_MODEL` and their key at boot; the OpenAI driver uses Chat Completions for both modes | Accepted | Tests are fast, free and deterministic, yet exercise the real SDKs' parsing, and a change to what a driver sends shows up as a diff; recording again tracks API changes; Chat Completions is the one API compatible servers share |
| D169 | Role-based access control is a core subpackage, `auth/rbac`, over package `auth`'s signed-in user (`auth.CurrentID`, any user type): permissions are typed constants declared in code; roles are declared in code (and may be super) or stored in the database by administrators, made only of declared permissions and never super; code roles take precedence over stored ones of the same name | Accepted | Permissions are what code checks, so code owns them and a misspelled constant doesn't compile; roles the app is built around need no syncing to a table; administrators still get custom roles without inventing permissions the code never checks; no new dependency |
| D170 | A grant (a role or a single permission of a user) has a scope: global (`""`) or `kind:id` from `rbac.ScopeOf`; a global grant applies in every scope; scopes are opaque keys with no hierarchy; one `rbac_grants` table (user ID, scope, kind, name, unique) holds every grant, and a scope's members are the users with grants in it | Accepted | Team roles are what multi-user apps need first; opaque keys fit teams, projects and organizations alike without schema changes; a global administrator is the common case; no membership table to keep in sync |
| D171 | A user's grants, in every scope, are read in one query (a second for roles of the database) the first time a unit of work checks them, and cached in the unit's context (`App.AroundUnits`; a unit inside another, such as a tool call, shares it); a read is kept only once its transaction commits (`db.AfterCommit`) and if no change came since (a generation count); the package's writes drop the user's entry (role changes drop all) at once and again after commit; outside a unit, every check reads | Accepted | A page checking many permissions in many teams costs one query, never N+1; a unit is short, so staleness is bounded and changes made in it are seen; designed for users with grants in up to a few thousand scopes, staff use global roles |
| D172 | For a request signed in with an API token, a permission must also be one of the token's abilities (the permission's name, or `*`), and role checks are false unless the token has `*`; the package functions check the signed-in user, `rbac.Of` any user (no token involved) | Accepted | A token's abilities are a ceiling, as with `auth.TokenCan`: a read-only token can't delete whatever its user's roles; a role says nothing about what a token was given, so it mustn't pass for one |
| D173 | `rbac.AuthorizeRole(ctx, scope, role)` allows giving a role only to a user who has, in that scope, every permission it allows (super there, with a `*` token, for a super role), and `AuthorizeRolesOf` changing a user's roles in a scope only to one who could give them all; both compare permissions, not names; deciding who may manage members stays an app permission | Accepted | Without it, anyone who may manage members can escalate to any role, including a super one, or demote those above them; the rule needs no configuration and holds for roles administrators add later |
| D174 | Checking a permission that isn't declared is an error (500 from `Authorize`, logged by `Can`), not a refusal; storing an unknown role or permission is a 422; role and permission names are lowercase ASCII, and user IDs and scopes are binary columns on MySQL, so every database compares them alike, exactly; `CreateRole` removes leftover grants of a role that was removed from code | Accepted | A misspelled or forgotten permission is a bug that should surface in development, not a silent 403; MySQL's and MariaDB's collations would otherwise merge "team:ABC" with "team:abc" (and user "Alice" with "alice"), leaking grants across teams and users; a role must not come back to its old holders under a new definition |
| D175 | Stored conversations are two tables (`ai_conversations` with user, title, status and error; `ai_messages` with one JSON message per row and its position), belong to a user, and are found only for that user; a call stores its new messages in one transaction after it succeeds, locking the conversation and checking that its message count is unchanged, else `ErrConversationChanged` (409); `Add` + `Reply`/`StreamReply` split asking from answering | Accepted | Messages are append-only and read whole, so JSON rows keep every part type without a schema per part; scoping by user closes the common hole of IDs in URLs; storing out of order would corrupt the conversation, and a conflict is rare and visible; a question stored before its answer survives a failed answer |
| D176 | Usage tracking is opt-in per client (`TrackUsage`): a record per model response in `ai_usage`, priced from an app-provided `Prices` map by model name (no built-in price list); budgets per user and period (tokens or cost) are counted on the rate limiter with `ratelimit.AllowN` (new) and checked before each request; a request cut off partway (a stream's reader left, a timeout, a cancellation) is recorded and counted with an estimate (`Estimated`, about four bytes a token); records and counts outlive the client's cancellation but join the call's transaction; a call is for `ForUser`'s user or the signed-in user | Accepted | Prices and model names change too often to ship; per-response records survive calls that fail midway and attribute agents' steps; the cache-backed counter is cheap and works across instances, while the table is for reporting; checking per request stops a long agent loop, though one response can overshoot |
| D177 | Queued replies are a queue job (`ai.reply`) carrying the conversation, user, agent name and message count; agents are registered by name (`QueueAgents`); the job acts as the user through a new `auth.ActAs(ctx, userID, auth.WithAbilities(…))` (a request state that loads the user by ID, with the queuing request's token abilities, and refuses Login/Logout); it is idempotent by the message count, permanent on 4xx errors, and reports through the conversation's status and error, which only the conversation's latest job (`queued_after`) may change; its timeout is `AI_QUEUE_TIMEOUT` (15m) | Accepted | Agents hold functions and can't be serialized, but the binary has them; tools must see the same user as in a request; at-least-once delivery must not answer twice; pages need something to poll |
| D178 | Server-sent events are a web feature (`c.Events()`: headers, per-event flush, no write deadline, and the request's context without the Timeout middleware's deadline via `web.WithoutTimeout`, which keeps cancellation by the client and values); `ai.SSE` maps an answer's events to `text`, `tool`, `error` and a final `done`, HTML-escaped, with the htmx SSE extension bundled in `view/htmx`; a comment every 15 seconds keeps the stream alive through proxies; `WithoutTimeout` lifts the outermost Timeout, so route groups' timeouts go too | Accepted | A stream must outlast HTTP_REQUEST_TIMEOUT without turning timeouts off app-wide; htmx is the default front end, and escaping makes the data safe to swap in; browsers reconnect to ended streams, so the last event tells the page to close |
| D179 | `anetos make:agent` writes an `ai.Agent` with a typed tool to `app/agents`, and prints the `ai.New` setup if `main.go` lacks it; files (images, documents) as model inputs move to the backlog | Accepted | Agents are the unit apps reuse; a typed tool shows the schema-from-tags pattern; multimodal parts need every driver's support and storage handling, not needed for the MVP's assistant |
| D180 | Embeddings are an optional `ai.Embedder` contract next to `Provider`, from the client's embeddings provider: AI_PROVIDER's when it has one, else `AI_EMBEDDING_PROVIDER` (opened with `AI_EMBEDDING_MODEL` as its model). Requests go in batches of 96 texts with a purpose (document or query: Gemini's task types) and an optional size; their usage is recorded (agent `embed`) and counted against budgets, estimated where the provider doesn't count (Gemini). The fake embeds texts by their hashed words | Accepted | Anthropic, the default chat provider, has no embeddings, so the two must be separable; one usage record and budget per user covers both kinds of call; a deterministic fake keeps retrieval testable without a model |
| D181 | `ai.Embeddings[T]` (from `ai.EmbeddingsFor`, at setup) owns a model's chunks: `Sync` dispatches the job `ai.embed:<table>` per hundred records after the commit (inline without a queue), `SyncNow` re-embeds only chunks whose hash or model changed and replaces the record's chunks in one transaction, `ai:embed` syncs every record. The config's `Scope` runs on every search with its context, so the agent tool (`Tool`) sees only the user's records. The vector size is asked of the model, unless `FixedSize` (models that make one size and refuse the parameter): then it is only checked | Accepted | Embedding is slow and paid: it belongs after the commit and must skip unchanged text; authorization declared once can't be forgotten in a tool |
| D182 | Vector queries select the 200 nearest chunks (`ORDER BY distance LIMIT 200`, which HNSW indexes serve), group them by record (nearest chunk), and join the records' table; hybrid ranks both lists with `ROW_NUMBER()` and merges them with `UNION ALL` and a float sum of `1/(60 + rank)`; the primary key breaks ties last. The pool counts chunks, so a record with many near chunks takes more of it. The PostgreSQL driver sets `hnsw.ef_search` (200) and `hnsw.iterative_scan` (`strict_order`, pgvector 0.8+) per session, or pgvector's index stops at 40 rows before filters; the MySQL driver sets MariaDB's `mhnsw_ef_search` (1000; default 20), whose index otherwise falls short under selective filters. A vector of another size is an error, checked against `information_schema` on MariaDB (kept a minute) | Accepted | The record query keeps its conditions, scopes, counts and pages; the same SQL runs on all three databases (window functions: PostgreSQL, MariaDB 10.2+, SQLite 3.25+); a NULL distance must not silently drop results |
| D183 | On MariaDB, vectors travel as text (`VEC_FromText(?)`, written by the query builder) because prepared statements send byte parameters as strings in the connection's character set, which mangles binary vectors; vectors are scanned by source type (pgx returns pgvector's text as a string; MariaDB and SQLite return bytes), never by their first byte. The embeddings table has no foreign key there: a record's chunks are deleted by an `AFTER DELETE` trigger, because InnoDB's cascades skip MariaDB's vector index (which then loses rows) and a restricting key would block cascades from other tables; chunks a cascade leaves are pruned by `ai:embed` (`db.PruneChunks`), and until then the candidate query keeps only chunks of existing records (`EXISTS`), so they can't crowd live ones out. Chunk replacements lock the record and retry deadlocks. Error 1020 ("Record has changed since last read", `innodb_snapshot_isolation`, on since 11.6) is a transient error, retried by the cache, the queue and pivot writes | Accepted | Found against MariaDB 11.8: both failures were silent wrong answers, not errors |
| D184 | Chunks are split by characters (default 2000, about 500 tokens): whole paragraphs (split on blank lines) while they fit, then a long paragraph's sentences (after `.!?` and a space, or a full-width `。！？`), then words; no overlap; linear in the text. A search returns each record with its nearest chunk (`Passage`), and a record found only by its words with the start of its text | Accepted | Character counts need no tokenizer per model; paragraph boundaries keep passages readable for the model and citable for the user |
| D185 | The framework is named **Anetos** (Greek άνετος, "at ease, comfortable"; said AH-neh-tos). GitHub org `anetos-dev`, site anetos.dev, module `anetos.dev/anetos`, a vanity import path served by anetos.dev (§5); the command is `anetos`, the test package `anetostest`, environment variables `ANETOS_*`, and the framework's own SQL names, cookies and comment directives use `anetos` (`anetos_rank`, `__Host-anetos_session`, `//anetos:`). No short form: "anet" is taken (ArenaNet, Arista's ticker, a 3D-printer brand, a Go package). In writing it's *Anetos* or `anetos`, never "AnetOS" or "aNETos", which read as ".NET" or "a net OS". The encryption key derivation and the signing contexts carry the name too, so v0.2's encrypted values, sessions and signed links don't carry over; v0.2 was only tagged privately | Accepted | Roadmap Q1, M1. Chosen from about 70 screened names: the meaning fits the developer-comfort pitch and is an everyday Greek word; no ANETOS trademark was found in the US or Australia and nothing in software uses the name; the bare `anetos` GitHub org (dormant) and anetos.com (parked) are taken. A go- prefix (`goanetos`) reads as "goa-netos", next to the Goa framework, so the org is `anetos-dev` and the vanity path keeps "go" out of the name. Before any trademark filing: EUIPO/WIPO search, and the Greek meaning may count as descriptive in the EU |
| D186 | The database session's time zone is checked when the app boots (`DB.Check`): PostgreSQL's `TimeZone`, MySQL's `time_zone` (the system zone when `SYSTEM`) must be UTC, or the app stops and says where a zone can come from; `DB_ALLOW_LOCAL_TIMEZONE=true` turns the check off | Accepted | D43 converts every value the app writes, but `CURRENT_TIMESTAMP`, `NOW()` and MySQL `TIMESTAMP` columns follow the session; a zone set in `DB_URL` would mix local and UTC times unnoticed |
| D187 | `anetos.Date` is a calendar date (year, month, day) without time or zone: written as `YYYY-MM-DD` text, read from text or from a time (the day in the time's own zone), JSON and form text `2026-10-03`; the date rules compare it, `now` being today in the app's zone. It is in the root package | Accepted | A date kept in a `time.Time` changes day when converted to UTC (midnight in Dhaka is 18:00 the day before); root because `validate`, `db`, `web` and `i18n` need it and `db` imports `validate` |
| D188 | `APP_TIMEZONE` (IANA name, default UTC) is the app's zone and `time.Local`: set by the root package's `init` from the environment, and by the first app's `New` from its configuration (not in test binaries); `anetos.Now` returns times in it, `SCHEDULE_TIMEZONE` defaults to it, `i18n` shows times in it by default; `time/tzdata` is embedded in the core | Accepted | Laptops and servers then format times alike; setting `time.Local` once, before goroutines start, avoids data races, and a process has one local zone; the zone database lets user zones load in minimal containers (about 450 KB) |
| D189 | Translations are YAML catalogs in the app's `locales/` (a file per locale or a folder of files), embedded in the binary: nested keys joined with dots, `{name}` placeholders, plural maps keyed by CLDR category (`other` required). Lookup: the locale, its parents, `APP_FALLBACK_LOCALE`, the core's English catalog; a missing key shows the key. The core catalog is embedded in `i18n`, and an app overrides a core key by defining it | Accepted | A language is a file a developer can write and read (the user's experience with Buffalo); YAML over JSON for that; keys rather than generated functions keep the files the only thing to edit, with `lang:check` catching mistakes |
| D190 | The request's locale, matched against `APP_LOCALES` (exact or parent, else High confidence); resolved lazily once per request by a global middleware of the HTTP server. `APP_LOCALE_STRATEGY=none`: `locale` cookie, session, the signed-in user's preference, `Accept-Language`, `APP_LOCALE` (a choice made on the device beats the account's default); `?locale=` on a page request sets the cookie; `Vary: Accept-Language, Cookie`. `prefix`/`subdomain`: the URL decides, else `APP_LOCALE`; a page request without one is redirected to the locale the cookie or the browser prefers; the default locale has no prefix or subdomain (a GET for `/en/…` or `en.` remembers it and redirects); visiting a locale's URL sets the cookie. Route URLs keep the current locale; `c.SetLocale` stores a choice in the cookie and the session | Accepted | The developer picks prefix or subdomain URLs; cookie and session remember a visitor's choice by default; lazy resolution costs nothing on routes that never translate |
| D191 | Users have a display locale, a communication locale (mail, notifications; default the display one) and a time zone, through optional methods on the user model; `auth` feeds the display locale to the request, `i18n.ForUser` switches ctx to the communication locale and zone; queue jobs carry the dispatching context's locale and zone | Accepted | A user may read the site in Bengali and want email in English; jobs run far from the request that caused them and must still speak its language |
| D192 | The framework's own messages (validation, labels, error pages, auth, rate limits, CSRF) are catalog keys; a `ValidationMessages` value naming a catalog key is translated; `make:auth` writes its strings to the app's `locales/en/auth.yaml` | Accepted | One mechanism for every message; owned files for generated pages, as with the rest of `make:auth` |
| D193 | Numbers, currencies and plural rules come from `golang.org/x/text`; dates are formatted from CLDR-style patterns and names in the catalog's `format` section (English in the core), relative times are catalog keys | Accepted | x/text has plural rules and number formats but no localized dates; keeping date data in the catalogs needs no date library and lets a language fix its own |
| D194 | The core ships English only; other languages are folders in the open-source `anetos-dev/locales` repository, copied into the app by `anetos add lang <locale>`; `lang:check` reports missing keys, placeholder mismatches, missing plural forms and undefined keys used in the source | Accepted | Translations evolve apart from releases and an app owns what it ships; a check makes partial catalogs safe |
| D195 | `go.yaml.in/yaml/v3` and `golang.org/x/text` join the core module's dependencies | Accepted | `i18n` is used by validation and every page, so it can't be a driver module; both are maintained (by the YAML organization, which took over go-yaml, and the Go team) |
| D196 | Numbers use CLDR's default numbering system for the language (x/text), dates and the framework's numbers in messages (a plural's `{count}`, size rules' arguments) the same digits; a catalog's `format.numbering` picks another (`latn`) | Accepted | One digit system per page: CLDR's default for Bangla is Bangla digits, while many sites prefer Latin ones, so the default follows the standard and the app can choose |
| D197 | `anetos lang:add <locale>` (alias `add lang`) copies `framework.yaml`, and `auth.yaml` when the app has `make:auth`'s English, from the module `anetos.dev/locales` fetched with `go mod download` (or `-from` a checkout) into `locales/<locale>/`, without keys the app's other catalogs for the locale define, keeping files the app has unless `-force`; the locales module's CI checks every folder against the core's and `make:auth`'s English | Accepted | The module proxy gives versions, checksums and caching for free; a separate module lets translations change between releases; copies are the app's (D194), so nothing changes behind its back |
| D198 | `i18n.LanguageName` reads the locale's own catalog (`format.language`) rather than `x/text/language/display`; `i18n.Dir` derives the direction from the locale's script | Accepted | `display` adds about 2.4 MB to every binary for names the catalogs can carry; the script is in x/text's tables already |
| D199 | `drivers/gcs` uses the official `cloud.google.com/go/storage` client: credentials from `STORAGE_GCS_CREDENTIALS_FILE` or `STORAGE_GCS_CREDENTIALS` (service account keys only, checked) or Application Default Credentials (every kind); uploads through the client's writer with a chunk sized to the file (one request up to 8 MB, a buffer rounded to 256 KiB; 8 MB chunks above), abandoned on a reader error or a canceled context by closing its stream with the error before `Close` (so nothing is stored); writes, deletes and copies retried on transient errors (whole-object replaces are idempotent in effect); `Open` pins the object's generation and fails a ranged read after `Seek` if that generation is gone, and reads objects stored gzip-compressed decompressed, unseekable, with a size of -1 (`FileInfo.Size` may be -1 from `Open`; `Serve` then sends no Content-Length); ETags are the generation, mod times to the second; the first "not found" checks the bucket (a 403 counts as checked); `Copy` is a server-side rewrite (any size); signed URLs are V4, signed locally by a key (the settings' or ADC's) or by the IAM API's signBlob with the request's context, as `STORAGE_GCS_SIGNER`, the credentials' or the instance's account, found once; tests run the suite against fake-gcs-server in process and over HTTP as an emulator, and, with `ANETOS_TEST_GCS_BUCKET`, a real bucket | Accepted | Cloud Run and GKE apps authenticate with no settings and sign URLs without a key file, which S3 interoperability keys can't; the generation is GCS's version of S3's If-Match; a dashboard reads buckets other tools write, where gzip-encoded objects are common, so they read as their content; the client's own signing ignored the context and retried without limit |
| D200 | The documentation site, docs.anetos.dev, is built with Hugo and the Hextra theme by its own repository (`anetos-dev/docs`) from the framework's `docs/site`, which stays plain Markdown that reads well on GitHub: a small Go program (`sync`) turns it into Hugo content (READMEs into section pages, the leading heading into the title, each page's repository path into front matter), and render hooks resolve the pages' relative links and images to the site's pages or to the file on GitHub at the built ref; the theme and its scripts (FlexSearch, Mermaid) are vendored at fixed versions; it's hosted on Cloudflare Pages, rebuilt on pushes to the docs repository and, through a deploy hook, when `docs/site` changes on the framework's main branch. The home page, anetos.dev, is a separate Hugo site (`anetos-dev/website`) with the logo and icons | Accepted | Roadmap Q4, M2. The pages change in the same pull request as the code they describe and keep working on GitHub and in `go doc`'s neighbourhood; Hugo is one binary with no Node toolchain, and Hextra gives search, dark mode and a docs layout without theming work (Starlight looked as good but needs Node); vendored scripts make builds reproducible and independent of a CDN. Versioned docs (a build per release tag) come at the v0.3 release (done at v0.5: D320) |
| D201 | The `go-import` meta tags for anetos.dev's import paths are static pages, one per repository (`/go/anetos/`, `/go/locales/`), and Cloudflare Pages' `_redirects` rewrites (status 200) `/<repo>` and `/<repo>/*` to them; each names the repository's root path, so nested modules (`anetos.dev/anetos/drivers/gcs`) resolve through it, and sends browsers on to pkg.go.dev | Accepted | D185. A static site needs no server for `?go-get=1`; a rewrite keeps the address, which the go command requires; a new repository is a page and two lines |
| D202 | The audit log (package `audit`, opt-in per model) writes each entry in the transaction of the change it describes, from a watcher the `db` package calls after the write; writes to watched tables always run in a transaction (a savepoint inside one) | Accepted | Roadmap AU1. Governance needs "every committed change has its entry, and no entry describes a change that didn't happen"; a queued or after-commit log can lose entries or record rolled-back work. The cost (a transaction, a read and an insert per write) falls only on tracked models |
| D203 | `db` exposes watched writes (`DB.Watch(table, w, bulkValues)`, `Watcher.Written(ctx, *Write)`) rather than knowing about auditing: a write's operation, table, key, the row's values before and after as needed, or a bulk write's condition, assignments, keys and capped values; an error from a watcher rolls the write back | Accepted | The data layer stays free of policy (who, what to redact, where to store), and the same hook can later drive cache invalidation or search sync. `db.Update` writes every column and keeps no snapshot, so the values before come from a `FOR UPDATE` read in the transaction: the database's state, not what the app loaded earlier |
| D204 | Bulk writes on watched tables select the matching rows' keys (and values) `FOR UPDATE`, then write in chunks of 1,000 keys with the original condition and the keys, failing if a chunk changes fewer rows than it selected; `CreateMany` on MySQL inserts watched rows one by one | Accepted | What the log says was written is exactly what was written, on every database (a plain `UPDATE … WHERE` could touch rows inserted after the read); MySQL can't report a multi-row insert's keys |
| D205 | Bulk writes go to their own entries: `audit_bulk` (one per write: actor, action, condition, assignments, count, the rows' values up to `AUDIT_BULK_MAX_VALUES`, default 10,000, and whether all were kept) and `audit_bulk_items` (bulk ID, subject type and key, for every row) | Accepted | Asked for by the user: a 1,000-row delete reads as one event, and "who deleted row X?" stays answerable through an indexed table that works the same on every database (JSON indexes differ: PostgreSQL's GIN, MySQL's multi-valued, none on SQLite). Values are what make a huge write's entry huge; keys stay cheap |
| D206 | An entry's actor is, in order, the one set with `audit.WithActor`, the signed-in or acting user (`auth.CurrentID`), the actor carried from the work that dispatched a job or async listener, or `system`; an error loading the user fails the write. The client IP is kept only if `AUDIT_IP` is `masked` (IPv4 /24, IPv6 /48) or `full`; default `none`. Columns named like `password`, `secret`, `token` are redacted unless revealed | Accepted | Attribution must be right or the write must not happen. An IP address is personal data under the GDPR, so keeping it is the app's decision; secrets in a log are a leak waiting to happen |
| D207 | The kernel gets carriers (`anetos.Carrier`, `App.AddCarrier`): named values captured from the context of work that hands off (a queue dispatch, an async event) and restored in the context of the work it starts; the queue's envelope and the event bus carry them | Accepted | A job deleting a user's posts should be attributed to the user who asked for it, without making that user "signed in" in the job (`auth.ActAs` stays explicit). One mechanism for any package, instead of the queue knowing about each (it knows about locales today). Commands are named by `cmd.Running` |
| D208 | `migrate` adds `UniqueLive` (a unique index `WHERE deleted_at IS NULL`, PostgreSQL and SQLite; refused on MySQL and MariaDB, which have no partial indexes) and `db` the validation rule `unique_live` | Accepted | Soft-deleted rows otherwise keep their unique values (a deleted user's email) from new rows. The MySQL workarounds (generated columns) change the table's shape and need each column's type, so they're left to the app, with the reason in the error |
| D209 | `db.PruneTrashed[T](app, after)` registers models whose rows soft-deleted longer than `after` ago are permanently deleted by `db:prune-trashed` or `db.PruneAllTrashed` (for a scheduled task), 1,000 rows per transaction | Accepted | Retention rules ("delete for good after 90 days") are part of governance; batches keep transactions and bulk audit entries bounded; registration in code keeps the rule next to the model, explicit |
| D210 | The admin interface (AD1, AD2) is a first-party plugin module, `anetos.dev/anetos/plugins/admin`, installed with `anetos add` (superseded: see D211): an engine (resources with tables, filters, forms from struct tags and validation, actions, widgets; templ and htmx, its own stylesheet) plus `make:admin`, which writes the glue the app owns (mount path or host, dashboard, a resource file per model). Users and roles (rbac), the activity views, two-factor sign-in and password confirmation for dangerous actions come with it; teams and content review are in the backlog | Accepted | Apps that don't want an admin don't download or compile it; a library gets fixes, while fully generated pages go stale; the resources the app owns keep customization in plain Go. Admin actions are logged (D202), which is why the audit log comes first |
| D211 | The admin is the module `anetos.dev/anetos/admin`, a library the app wires with code `anetos make:admin` writes (it adds the module, writes `admin.go` and calls it from setup), not an `ext` plugin installed with `anetos add` | Accepted | Supersedes D210's installation. The admin needs the app's types (the user type of `auth.Auth[U]`, the models), which a plugin can't name; generated glue in the app can, and stays the app's to change. A separate module keeps its versions apart, though nothing the app doesn't import is compiled in either way |
| D212 | The admin's pages are `html/template` templates embedded in the module, with htmx and a stylesheet of its own | Accepted | No templ or Node toolchain for an app that adds an admin, and no generated code in the module; the pages are generic (tables, forms), where Go templates suffice. Columns and fields may return a `view.Component`, so apps can still use templ |
| D213 | Admin resources are `admin.Resource[T, F]`: columns, search, filters, sort, pagination and scope for model `T`; forms from a form struct `F` (fields rendered by Go type and `admin:"…"` tags, validated by its `validate` tags) with `Edit(T) F` and `Apply(ctx, F, *T)`; soft deletes with a trash; actions and bulk actions. Permissions `admin.access` and `admin.<resource>.view/create/update/delete` are declared by `admin.New` into the rbac registry (`rbac.Registry.Declare`) | Accepted | A form struct separate from the model is explicit about what an admin may change (no mass assignment), is checked by the compiler, and reuses validation as it is; generated by `make:admin:resource`, it is the app's code. Declaring the permissions keeps the app's own list free of them while roles in the database can grant them |
| D214 | The router gets host routes: `Router.Host(host)` returns a router whose routes match only that host (Go's `ServeMux` host patterns); their URLs (`Router.URL`) are absolute, with `APP_URL`'s scheme | Accepted | An admin at `admin.example.com` (`ADMIN_HOST`); the standard library already matches hosts, so this is a prefix on the pattern |
| D215 | `auth.Users` gets an optional `Disabled(u) bool`. Package `auth` refuses disabled users everywhere it loads one: sessions (signed out), remember-me cookies, API tokens, `Attempt` (`ErrDisabled`, 403, after the password checks out) and `Login`; `ActAs` treats them as guests | Accepted | One place to enforce it, instead of every route; checking after the password keeps the error from telling strangers which accounts exist |
| D216 | "Sign out everywhere" is a per-user session key stored with the user (`Users.SessionKey`, `SetSessionKey`, a `session_key` column): sessions and remember-me cookies keep a fingerprint of the password hash and the key, so replacing the key (`Auth.SignOutEverywhere`) ends them all; without the hooks, the fingerprint is the password hash's as before | Accepted | Free on every request (the user is loaded anyway) and works with every session store. Rejected: a table of sessions (a query per request, and sessions in cookies or caches can't be listed), and a sign-out time in the cache (lost when the cache evicts it, and per process with the memory store) |
| D217 | Acting as a user is `Auth.Impersonate(ctx, u)` and `StopImpersonating`: the session keeps the impersonator's ID and fingerprint, checked on every request while it lasts (a disabled or signed-out impersonator ends it); no nesting, not through API tokens, and `Logout` ends both. The admin shows a banner (`admin.Banner`), needs `admin.users.impersonate`, records the start and the stop (signing out ends it too, unlogged), and doesn't offer it with `ADMIN_HOST`; the audit log attributes changes made meanwhile to the impersonator, with `acting_as` the user; `Logout` while impersonating doesn't touch the user's remember token | Accepted | Support can see what a user sees without their password, and every step stays attributable to a person |
| D218 | Managing another user (edit, disable, sign out, act as, delete, roles) needs every permission they have in every scope, and a super role wherever they have one: `rbac.AuthorizeOver(ctx, userID)`. No one disables, acts as, deletes or changes the roles of themselves in the admin | Accepted | Without it, anyone allowed to edit users could take over an administrator's account (change the address, then reset the password) or act as them |
| D219 | The admin's roles pages manage the roles stored in the database (`rbac.CreateRole`, `UpdateRole`, `DeleteRole`), with only the permissions the admin has globally; roles declared in code are shown, not edited. Permissions `admin.roles.view/create/update/delete/assign` | Accepted | As `AuthorizeRole` for assignments: no one makes a role with more than they have |
| D220 | `admin.Users(p, r, admin.Accounts[U]{…})` adds the users resource: the app's `Resource[T, F]` plus account management from `Accounts` (the `auth.Auth[U]`, the disabled and verified columns, the app's mail hooks). `make:auth` adds `disabled_at` and `session_key` to the users table and the `Users` hooks, and exports `SendVerification` and `SendPasswordReset`; `make:admin` writes `app/admin/users.go` from the model, using what it has | Accepted | The app's users are its own model, so their columns and form stay app code; the account features need the auth types, which the library has |
| D221 | The admin's first page is a dashboard of widgets (`admin.Widget{Title, Permission, Load}`), whose content is figures, a bar chart as inline SVG, a table, any `view.Component`, and a link; built-in widgets for sign-ups, queue health, AI usage and recent activity; a widget that fails says so in its place | Accepted | Apps put on it what matters to them, in Go; charts as SVG need no script under the admin's CSP; one failing query mustn't take the page down |
| D222 | `admin.Activity(p)`: the audit log's entries and bulk writes, filtered, with a page per entry; a tracked model's records show their history on their pages; `admin.activity.view` | Accepted | Who did what is the audit log's; the admin is where people look for it |
| D223 | `admin.Jobs(p, q)` (queue sizes, failed jobs: retry, forget, all) and `admin.Schedule(p, s)` (tasks, next and last run, run now in the background); the scheduler keeps each task's last run in the cache (`Scheduler.LastRun`), shared by processes with a shared cache store | Accepted | The commands (`queue:failed`, `schedule:list`) exist; operators want them where they work. The last run lives in the cache, not a table: it is a convenience, and the logs have the history |
| D224 | Two-factor sign-in in package `auth`: TOTP (RFC 6238, as authenticator apps expect) and recovery codes; the state is one value the app stores (`Users.TwoFactor`/`SetTwoFactor`), encrypted with `APP_KEY` for the user; a password sign-in of a user who has it waits in the session for the code (`ErrTwoFactorRequired`, `AttemptTwoFactor`), as do other sign-ins through `SignIn`; codes are used once and throttled per user (a minute, and 50 wrong a day); turning it on ends the sessions and remember-me cookies signed in without it | Accepted | One column, no table: the app's user model holds it, as the remember token; encrypting it for the user keeps a database dump (or a copied value) from signing in; a waiting sign-in, not a signed-in user, so no page is reachable before the code |
| D225 | Password confirmation: `ConfirmPassword`, `PasswordConfirmed`, `RequireConfirmed` (`AUTH_CONFIRM_URL`, `AUTH_CONFIRM_TTL` 15m), kept in the session and forgotten at sign-in, sign-out and impersonation; the admin confirms on its own page before dangerous actions (`ADMIN_CONFIRM`, default on), and the user does the action again | Accepted | A stolen session (or an unattended screen) can't do the worst things; asking before rather than replaying the post keeps the flow simple and safe |
| D226 | `ADMIN_TWO_FACTOR=required` (users without two-factor sign-in are told to turn it on, at `AUTH_TWO_FACTOR_URL`) and `ADMIN_ALLOW_IPS` (addresses or networks; others get 404, the client address as `web.RealIP` finds it); package `qr` (byte mode, versions 1–40, SVG) in the core for the setup's QR code | Accepted | Settings rather than code: operators turn them on per deployment. A QR encoder is small, has no dependencies, and an app needs one for two-factor setup; a third-party module would have to reach every app made with `make:auth` |
| D227 | `make:auth` writes an account settings page (`/settings`, `AUTH_SETTINGS_URL`): name, password, language and time zone, email address (on by default: the password again, the new address pending until its link is followed, the old one told), deleting the account (off by default); the switches are fields of `handlers.Accounts` set in `routes/auth.go` | Accepted | Every app needs one, and it is app code (its fields are the app's), so it is generated like the other account pages. Asking for the password keeps a stolen session from taking the account's sign-in and reset channel; the new address pending until its link is followed keeps a typo from locking the user out and proves the address; its reset links and other sessions end (`SignOutOthers`); the old address is told, with a link (`Auth.EmailRevertToken`, `AUTH_REVERT_TTL`, 7 days) that undoes the change even once it is made and secures the account (password cleared, two-factor sign-in off, tokens and social links removed, everyone signed out, a reset link to the old address), since someone else had the password; deletion is a product decision, so it starts off. The switches decide which routes exist, so they live in code, not settings |
| D228 | `Auth.ChangePassword` in package `auth` (the current password, throttled per user with `ConfirmPassword`; a user without a password sets one within `AUTH_CONFIRM_TTL` of signing in) and `Auth.SignOutOthers` (the user's other sessions, remember-me cookies and reset links end; the request's session gets a new ID and keeps its remember-me cookie); reset tokens bound to the session key too; `web.Ctx.ForgetLocale`; `i18n.TimeZones`, generated from the IANA database's `zone.tab` (one zone per region of each country) | Accepted | The parts that must be right stay in the framework, as for resets; the zones list needs no runtime zone database (the built-in one lacks the table of zones) |
| D229 | `anetos build` wraps `go build`: generation first (templ, `anetos gen`), `-trimpath -ldflags="-s -w"`, `CGO_ENABLED=0` unless `--cgo`, output `bin/<module name>`; `--target=os/arch` sets GOOS and GOARCH for `go build` only; the version is Go's VCS stamp, or `--version` (letters, digits, `. + - _ ~ /`) through `-X anetos.dev/anetos.buildVersion` | Accepted | A plain `go build` works, but forgets generation and the flags a production binary wants. A flag, not GOOS: with GOOS set, `go tool` builds the tool (and templ) for the target, which can't run here. Go already records the commit and tag, so only builds without the repository (a container's context has no `.git`) need `--version` |
| D230 | `anetos new` writes a `Dockerfile` (Go image to distroless static, non-root, `/data`, a health check), a systemd unit and `deploy/production.env.example`, as files the developer owns; no deploy command or platform files | Accepted | These are the two ways most apps run; platforms (Fly.io, Render…) build from the Dockerfile, so the guide shows their config instead of generating files for each. Distroless static has CA certificates, time zones are built into the binary (D188), and nothing else is needed without cgo |
| D231 | Every app has a `version` command (`anetos.VersionText`), and `web.NewServer` a `health:check` command that asks the running server for `/health/ready` on `HTTP_ADDR` | Accepted | Knowing what runs is the first question in an incident; a distroless image has no shell or curl for `HEALTHCHECK`, and the binary already knows its address |
| D232 | OpenAPI (M4) moves after the public release (2026-10-06), at the maintainer's suggestion, accepted by the user | Superseded by D243 | Apps can be built, deployed and secured without it; the tutorial, reference app and security pass matter more for the release, and OpenAPI is better designed once the API stability pass (M8) has settled handler signatures |
| D233 | `Supervisor.Declare(roles...)`: a role is known before a component has it; `schedule.New` declares `scheduler`, `pubsub.New` `listeners` | Accepted | Their components come later (the scheduler with its first task), so `run --only=workers,scheduler` failed in an app without tasks, and a deployment written without `scheduler` would silently never run the tasks added later. Typos still fail: only what the app sets up is known |
| D234 | The reference app (M3) is an issue tracker, `examples/tracker`, in the repository (compiled, linted and tested on every database by CI, like the other examples); the tutorial (M2) builds a smaller one, `examples/tutorial`, a reader's project exactly: `anetos new tracker`, `make:auth`, then the tutorial's changes. Each part of the tutorial adds code (new files, lines below earlier ones, or in place of generated lines it names) and never changes an earlier part's, so every block in it is a region of the final example, checked by `docs-check`; cli's `TestTutorialProject` checks that the files the tutorial doesn't change are the generators' output and that the lines it adds code after still exist. `examples/tutorial` has no SPDX headers, like the readers' projects | Accepted | A tutorial that stops compiling loses readers at once; snapshots per part would double the code to keep. Building the reference app found framework gaps (D235, D236, the generators' fixes) before users did |
| D235 | `anetostest.ActingAs[U](app, u)` and `auth.Auth.LoginSession(s, u)`: a test signs a user in without the login form | Accepted | Tests of multi-user apps switch users constantly; posting the form (and hashing passwords) for each is slow and noisy. Writing the same session values as `Login` keeps the auth middleware's checks (session key, disabled accounts) in play |
| D236 | `lang:check` treats a literal key followed by `+` (`i18n.T(ctx, "issues.status."+s)`) as a prefix that some catalog key must start with | Accepted | Keys made from a value (statuses, roles, priorities) are common; reporting the prefix as a missing key made `lang:check` fail on correct apps, and ignoring them would hide a missing group |
| D237 | The page signing in leads to (without a page asked for) is `AUTH_HOME_URL`; `auth.New` takes options, among them `auth.DefaultHomeURL(path)`, the setting's default in code (applied only when `AUTH_HOME_URL` is unset or empty; validated like it). `make:auth`'s `setupAuth` passes `/dashboard`, and its handlers redirect to `Intended(c, a.Config().HomeURL)` after login, the two-factor code and password confirmation, and to `HomeURL` after registration; social sign-in already used `HomeURL`, so `setupAuth` drops `social.WithHomeURL("/dashboard")` (D150) | Accepted | Generated code hard-coded `/dashboard`, so `AUTH_HOME_URL` only moved `Guest`'s redirect, and changing the page meant editing four handlers. A default in code keeps a fresh app's behaviour with no setting to write, and deployments can still choose |
| D238 | `session.Manager.Use(mw...)` adds middleware that run inside the manager's `Middleware` wherever it runs, after the session is loaded, for routes registered before and after (the chain is built per route on first use and rebuilt when the list changes, so no allocation per request); `make:auth`'s `setupAuth` calls `sessions.Use(a.Middleware)` | Accepted | The layout's account links need the signed-in user on every page, and `routes/web.go`'s groups are made before `setupAuth` exists. Making `auth.New` do it silently would be magic; adding `a.Middleware` to every group by hand is forgotten. Both middleware are idempotent, so groups that also list them are fine |
| D239 | `web.RouteIs(ctx, names...)` reports whether the request's route has one of the names, a trailing `.*` matching a prefix; `anetos new`'s layout marks the current nav link with it (`aria-current="page"`) | Accepted | Nav links need the current page without each handler passing it; route names are already the app's vocabulary for URLs |
| D240 | `anetos new` writes a starter theme as the app's `public/static/app.css`: about 270 lines of plain CSS (color variables, light and dark by the system or `data-theme`, base element styles, a small set of classes: layout, page header, cards, fields, buttons, tables, badges, flash, pagination, details); the layout, `make:auth`'s and `make:crud`'s pages use those classes. `--css=none` writes an almost empty stylesheet and keeps the markup. Stylesheets of CSS frameworks (Bootstrap, Bulma, Pico, Tailwind) come with v0.5's design kits (D243, D244) | Accepted | An unstyled first page made the framework look unable to produce a usable app. A file the app owns (rather than one served by the framework) can be changed freely and never changes under the app; no build step or CDN keeps `anetos new` working offline and the binary self-contained. Tailwind needs a build tool; Bootstrap or Pico would add an outside dependency and their opinions to every app, so they are options for later, not the default |
| D241 | `anetos make:crud <Model> <name:type[:optional\|:unique]>...` writes a model, its migration, a handler type with the seven actions (list with pages, show, new, create, edit, update, delete), a form struct with validate tags, templ views in the theme's markup, `routes.<Models>(r)`, the pages' English catalog and a test, then runs `anetos gen`, `templ generate` and `go build`; it adds the routes call to `Register`'s `pages` group and a `navLink` to the layout (found by their shape, else printed). Types: string, text, email, int, float, bool, date; strings, texts, emails and dates are required unless optional; unique only where blank values can't collide (required strings and emails, dates); a plural equal to the name, the framework's tables and the field `model` are refused | Accepted | The first hour of a framework is a model with pages; writing seven handlers, three views and a test by hand to see that is slow, and the scaffold teaches the conventions. Like `make:auth` (D145), the output is owned code and nothing is overwritten. Types the browser and binder handle without app code only: `datetime-local` has no zone, so times wait for a design |
| D242 | The docs site groups each section's pages: every page of getting-started, guides, concepts and reference has `group:` and `weight:` in its front matter; anetos-dev/docs's sync puts a grouped page in a folder of its section named after the group, with an index, keeping its URL (front matter `url`) and mapping its content path for the link render hook (`data/moved.json`); groups are ordered by their pages' weights. The files stay flat in `docs/site`; `make docs-check` (`internal/cmd/docnav`) checks the front matter | Accepted | Sections sorted by title were hard to navigate. Groups in the files' front matter keep the repository's links and GitHub's view unchanged and every URL stable; the order of reading is the writer's decision, made where the page is written |
| D243 | The release plan changes (2026-10-07, with the user): v0.3 (search, AI, admin, deploy, starter experience, plus security and performance) is tagged for us and early testers; v0.4 is the API stack (`--stack=api`, API accounts, JSON CRUD, and OpenAPI, back from the backlog); v0.5 the design kits and the **public release** (with the API stability pass, release plumbing, versioned docs and launch moved from v0.3); v0.6 the front-end stacks (Vite, Inertia, Vue, React, Svelte). Supersedes D232 | Accepted | An API-only stack is a must for a public Go framework, and OpenAPI is what makes it credible; both, and the generators' markup (D244), change generated code, which apps own and never receive updates of, so they must settle before people generate real apps. The API stack goes before the kits because it is the must-have and defines how `anetos new` composes stacks; the front-end stacks build on its pieces. The risk is a later release: v0.4 and v0.5 have fixed scopes (no OpenAPI client generation), and anything new goes after the release |
| D244 | Planned for v0.5: the generators' pages call components of a `views/ui` package that `anetos new` writes into the app (button, field, card, table, badge, alert, nav, pagination…), rather than writing class names; a design kit is a stylesheet plus its `views/ui`; `anetos css:use <kit>` swaps both, refusing to replace a changed `views/ui` without `--force` | Accepted (K1, D292–D297) | Copying every generator's templates per kit would multiply the work and the tests by six; components keep a kit to one file of CSS and a dozen small components, and let a switch restyle the generated pages. Markup the developer writes with their own classes can't be restyled by a tool, and the docs say so |
| D245 | A `doctor` command in every app checks its settings: features add checks as they are set up (`app.AddCheck(anetos.Check{Name, Booted, Run})`, returning `anetos.Finding`s of severity `Note`, `Warning` or `Problem`); checks that need no service run first without booting, then the app boots for the `Booted` ones (pending migrations), a failed boot being a problem; deployment checks apply to production and staging (`Environment.Deployed`); exit 1 on a problem, or a warning with `--strict`. `anetos doctor` adds the project's checks (`.env` permissions, files of secrets tracked by git, `govulncheck` with `--vuln`) and runs the built app's `doctor` | Accepted | Boot already refuses settings that can't work; what remains are settings that work but are unsafe, which only the feature that reads them knows. Checks registered by the features keep the knowledge in one place and cover plugins; a command of the binary checks the settings where they are (the server), while the tool checks what only the project has (git, files). Notes and warnings don't fail by default, since a single-instance app legitimately uses the memory cache |
| D246 | `DB_TLS` (`verify`, `skip-verify`, `none`) and `DB_TLS_CA` secure connections built from `DB_HOST`: empty means `none` for this machine (localhost, loopback, a socket) and `verify` for any other host. With `DB_URL`, the URL's options decide, and doctor reads them through `db.Driver.InspectURL` | Accepted | The drivers' defaults (PostgreSQL's `prefer`, MySQL's none) send passwords and data in plain text, or accept any certificate, to a remote server; managed databases all offer TLS. Breaking for servers without it, which say so at the first connection; `DB_URL` stays the escape hatch with the driver's full syntax |
| D247 | HTTP hardening from the review: the client's address comes only from `X-Forwarded-For` of trusted proxies (`X-Real-IP` isn't read); `MethodOverride` only for urlencoded and multipart posts that aren't `Sec-Fetch-Site: cross-site`; `auth.Require` sets `Cache-Control: no-store`; the dev server answers only localhost, IP literals, `APP_URL`'s host and `--host` names (403 otherwise) and warns when listening beyond loopback | Accepted | `X-Real-IP` is set by some proxies and passed through by others, so trusting it let clients choose their address; one header, with the proxy appending, is unambiguous. A method override is for HTML forms, which is all that needs it. Signed-in pages must not be stored by shared caches. DNS rebinding lets any web page read a server on localhost by name |
| D248 | Account hardening from the review: `AttemptTwoFactor` checks and records a code under `cache.WithLock` per user; `ConfirmPassword` and `ChangePassword` allow 50 wrong passwords per account a day; `CreateToken` refuses while impersonating; `make:auth` puts token creation behind `RequireConfirmed`, and its reset updates the password only if unchanged since the link (one transaction), revokes tokens and, for a never-verified address, verifies it and removes two-factor and social links. No limit per account across addresses for logins | Accepted | A TOTP code used twice at once is a replayed code; a stolen session must not be enough to guess the password or mint a token that outlives it. A per-account login limit would let anyone lock an account's owner out, so logins stay limited per login and address and per address |
| D249 | Supply chain and disclosure: `SECURITY.md` (GitHub private vulnerability reporting; acknowledgement within 3 working days; fixes in the latest minor release until v1; advisories with credit); CI actions pinned by commit with Dependabot (actions, and every module in one grouped pull request, weekly), `persist-credentials: false`; govulncheck on the minimum and latest Go releases, each at its latest patch; `anetos add` says it runs the plugin's code to read its settings and asks first in a terminal (`--yes`; a stdin that isn't a terminal, the null device included, doesn't ask) | Accepted | A plugin is code with the app's privileges, but running it on the developer's machine during `add` was a surprise. Tags of actions can be moved by whoever controls them; commits can't. One supported line keeps fixes possible for a small team before v1 |
| D250 | No Content-Security-Policy by default for app pages; the guide gives a policy that fits generated apps (`script-src 'self'`, inline styles allowed for htmx's indicators and the admin's banner), set in production only | Accepted | A default policy would break the apps' own inline scripts and the dev server's reload script, and a policy that allows them protects little; the admin, whose pages the framework controls, has a strict one. A nonce-based helper may come with the design kits (v0.5), which control the generated markup |
| D251 | The performance gate has two parts. Allocation budgets (`bench/budget_test.go`, `make bench-check`, every CI run on both Go versions): the allocations a request or query makes beyond the same work written by hand with `net/http`/`database/sql` (router, server middleware, JSON handler, `db.Find`), exact, and the page's parts in all, with headroom for the standard library's differences between Go releases. Time on pull requests: the base and head benchmarks built and run in turns, five rounds, on the same runner; a regression is more allocations, or a median more than 20% slower with every sample slower than every base sample; the check fails (`bench.yml`, which runs again when a label is added or removed), and the label `benchmark-ok` lets an accepted one through | Accepted | Times on shared CI runners vary by 10–20% between identical builds, so absolute time targets can't be enforced there and the planned "warning, then blocking" time gate would be noise. Allocations are deterministic and the main lever the framework controls; comparing two builds in turns on one machine cancels most of the runner's variance, and the non-overlap rule keeps chance failures rare (1 in 252 per benchmark with five samples each, and the threshold makes them rarer still) |
| D252 | M6 optimizations: `RequestIDs`, `RealIP` and the locale middleware keep their results in the router's request state when they run in a router (one context value per request, not one each); request IDs come from `math/rand/v2` and are encoded straight into lowercase (the same 16 base32 characters; they are identifiers, not secrets; the gain is mostly the context value and two allocations, crypto/rand being cheap on current systems); a session tracks changes through its methods rather than encoding its payload twice per request to compare; `encryption` caches the AEADs of the last 1024 to 2048 messages it sealed or opened (two generations, by key ID and salt; only after a successful open); a router serving a request a handler made from its own (a sub-request) gives it a state of its own, inheriting the outer one's values; the row scanner reuses its time and JSON scanners and stops boxing times | Accepted | Measured before and after on one machine (`docs/benchmarks/v0.3.md`): a signed-in page 13–15% faster with 20–23% fewer allocations, the session's part 29% faster (one cookie: the cache's best case), the server's middleware 16% faster on hello, and `Query.Get` no more allocations than a hand-written scan. Each change is local, keeps behaviour (a session that a method changed is saved; a value Put again unchanged isn't) and has tests |
| D253 | The published comparison measures other frameworks bare (no middleware) doing the same hello and JSON work as `BenchmarkHelloRouter` and `BenchmarkJSONRouter`: chi (handlers decoding by hand), Gin and Echo (their binding with go-playground/validator); Fiber isn't measured, since it runs on fasthttp and can't serve the same in-process requests. They are dependencies of the `bench` module only, never of an app | Accepted | People choosing a framework ask how it compares; measuring the same work in-process, in one module anyone can run, is fairer than numbers from elsewhere, and the hand-written `net/http` versions remain the reference. The differences are a microsecond or less, which the docs say plainly |
| D254 | On MySQL and MariaDB, the tables the schema builder creates (`Schema.Create`, the migrations table, the search index table) are utf8mb4: when `@@character_set_database` isn't utf8mb4, `CREATE TABLE` ends with `DEFAULT CHARSET=utf8mb4` (the character set's default collation); when it is, nothing is added and the table takes the database's collation. The migrations' doctor check warns about base tables with text columns in a character set other than utf8mb4 or ascii (taken as chosen, for UUIDs and codes), giving the `ALTER TABLE … CONVERT TO CHARACTER SET utf8mb4` that fixes them. Tables made with `s.Exec` or SQL files are the app's SQL (the cache's table, made so, has no text columns). The upgrade guide covers converting old tables, string foreign keys included | Accepted | MariaDB before 11.6 defaults to latin1 unless a distribution's settings say otherwise (Debian's and Ubuntu's do), and latin1 tables refuse most non-Latin text with error 1366; the conformance suite failed on queue jobs and search on such a server. Adding the clause only when needed keeps a collation the developer chose for a utf8mb4 database. Refusing to boot was rejected: the database's default doesn't matter once the tables are right, and existing tables need a conversion the developer should schedule (it rewrites them), which the doctor points to |
| D255 | `migrate.New` adds a component (role `http`) that keeps the app's readiness false while the database has migrations the app hasn't run, checking every 5 seconds and logging which, then stops (`DB_MIGRATE_READINESS=false` leaves it out); and, with `DB_MIGRATE_ON_START=true`, a provider that runs the pending migrations when the app boots for `run`, `serve` (or no command), before its components. A SQLite project's `Dockerfile` sets `DB_MIGRATE_ON_START=true` | Accepted | The docs-only walkthrough of the v0.3 exit check deployed a container whose migrate step ran in a throwaway container: the server answered pages, refused every form (no sessions table) and reported itself healthy. Readiness is what platforms and `docker ps` watch, so it should say a server can't work yet. One SQLite instance in a container has no step before the server (a release command has no volume), so it migrates at start, as Rails' Docker entrypoint does; several instances on a server database keep migrating in a release step (named locks would serialize them anyway). Refusing to start with pending migrations was rejected: rolling deploys start new code before or after the migration step, and a crash loop hides the reason; for deploys that migrate only after the new version is ready, the gate can be turned off |
| D256 | `Router.ErrorPages(func(*Ctx, ErrorPage) view.Component)` makes the HTML error page an app's component; `web.ErrorPage` carries the status, the translated title, the message for the visitor (never a 5xx's internals), field errors and the request ID. JSON problem details, the redirect of failed form posts, logging and, in debug mode, the framework's page for a 5xx are unchanged; a page that fails to render falls back to the built-in one. `anetos new` writes `views/errors.templ` in the layout and sets it in `routes/web.go` | Accepted | Error pages without the app's header and links were the most visible part of a new app that didn't look finished (v0.3 exit check). Replacing the whole error handler (`WithErrorHandler`) was possible but meant re-implementing negotiation, redirects and logging; the page is the only part apps want to style |
| D257 | `make:auth` writes `database/factories/users.go`: `factories.Users` makes verified users whose password is `factories.UserPassword` (hashed once per process); `make:crud`'s test says in a comment how to sign one in for pages in the `members` group | Accepted | The guides used `factories.Users` with `anetostest.ActingAs`, but nothing wrote it; moving pages to `members`, as the getting-started pages suggest, broke the generated test with no way to fix it short of writing a factory (v0.3 exit check) |
| D258 | `ai.EmbeddingsFor` records `db.VectorSearch` as a requirement of the app's database when it comes from `db.Connect`, so the app refuses to boot without vector search, naming the table and what the database lacks | Accepted | S2 promised capability checks as S1's; only the migration creating the embeddings table refused, so an app pointed at MySQL with existing tables started and failed on its first search. Apps without `db.Connect` (tests with a database in the context) aren't checked |
| D259 | `anetos new --stack=web\|api` (web the default) builds a project from layers of templates: `base` for every project and one per stack; a stack is a list of layers, no two of which write the same file (checked by a test for every stack); base files that differ between stacks do so through template data (`.Web`, `.API`). `--css` belongs to the web stack and is refused with `api`. Design kits (v0.5) and front-end stacks (v0.6) are more layers | Accepted | A copy of every template per stack would drift; one template per file with conditionals for the few that differ (`main.go`, settings, README) keeps each generated file in one place and reviewable. Overriding a base file from a stack's layer was rejected: which version wins would depend on the order of layers, and a fix to the base could silently miss a stack |
| D260 | The API project: no views, templ, htmx, `public/`, theme, sessions or CSRF; every other battery of the web stack. `routes/api.go` puts `web.JSONErrors` on every request and groups the routes under `/api/v1` (`As("api.")`), versioned by path; `GET /api/v1` answers `handlers.Welcome`'s own struct (name, a translated message); CORS by the existing `HTTP_CORS_*` settings, listed empty in the settings files; `main_test.go` tests the welcome and a 404's problem details | Accepted | Path versioning is what most clients and API gateways expect and needs nothing from the router; a header-based version can't be seen in logs or a browser. A route at the root shows the shape the generators follow (an output struct, D243's "JSON shapes chosen on purpose"). Origins are the developer's to list: a default `*` would let any site read the API (D247's doctor warns about it) |
| D261 | `web.JSONErrors` is a middleware: under it, `DefaultErrorHandler` answers problem details whatever `Accept` says, never the HTML page (`ErrorPages` included) nor a redirect back; it marks the request's router state, so errors raised by middleware outside it (Timeout; a middleware's panic, which `Recover` answers as problem details when marked) and the 404 or 405 of an unmatched URL are JSON too when it is global (a sub-request inherits the mark). Under it, `WantsJSON` is true. It acts from its place in the chain on (before auth's `Require`); on a group, an unmatched URL under the group's prefix isn't the group's | Accepted | `curl`, `fetch` without headers and many HTTP libraries send `Accept: */*` or nothing, which got the HTML page; an API must not depend on clients asking. `WantsJSON` follows because the code that asks it (auth's `Require` and `RequireConfirmed`, the redirect back of forms) means "is this an API client?": a guest's `GET` to an API under a session must get a 401, not the login page. A router option would cover a whole router only, while a web app's API group needs JSON next to HTML pages; a setting in `.env` was rejected because the format is the code's contract, not the deployment's |
| D262 | A project is an API project when it has `routes/api.go` and no `routes/web.go` (`scaffold.IsAPI`). In one, `make:handler` writes a typed handler (`web.H`, a response struct) routed in `api`; `make:auth` and `make:crud` refuse, saying their API versions come later in v0.4 (AP2, AP3); `make:admin` refuses; generators that write pages check for it before anything else (`scaffold.RefuseAPI`) | Accepted | The project's files already say what it is, as `make:crud` finds `Register`'s group by its shape (D241); a marker file would be one more thing to keep in step and to explain. The routes files, not `views/`, decide: an API project may get templ views for its emails (AP2) and stays one, and a web app that adds `routes/api.go` keeps `routes/web.go` and stays a web project. Typed handlers from the start give AP4 the responses' types, and generated code never changes after |
| D263 | `make:auth` in an API project (AP2): accounts signed in by API tokens, no sessions; JSON endpoints under `/api/v1` for registration, login (with two-factor), logout, `/me`, verification, reset, password change, tokens and two-factor sign-in; typed handlers answering output structs (`UserResponse`, `SignInResponse`, `TokenResponse`, `TwoFactorResponse`…), 204 for actions, 201 for created accounts and tokens; the same `User` model as the web stack's, without `remember_token` and `pending_email`; `auth.yaml` reuses the web pages' keys, so `anetos.dev/locales` translates it | Accepted | A token is what mobile apps and front ends on other domains can keep; cookies across sites need CSRF protection and SameSite exceptions that v0.6's same-domain single-page apps get instead. Output structs keep what clients see deliberate (D243), and the shared keys keep translations in one place |
| D264 | Package `auth` signs in without a session: `AttemptCredentials(ctx, login, password)` is `Attempt`'s check (throttling per login, account and address; dummy hashing; rehash) returning the user, `ErrDisabled`, or, for a user with two-factor sign-in, a `*TwoFactorChallenge` error (which is `ErrTwoFactorRequired`) whose `Token` encrypts the user, a fingerprint of the password hash (after a rehash, the new one) and session key and an expiry (10 minutes) with APP_KEY, in a context of its own (a reset or verification token can't pass for one); `AttemptTwoFactorChallenge(ctx, challenge, code)` opens it and checks the code as `AttemptTwoFactor` does (the same lock, minute and day limits, single-use codes), failing with `ErrNoPendingSignIn` for a bad, expired or outdated challenge. The route needs `TokenMiddleware` (or `Middleware`) for the client's address | Accepted | The session's pending sign-in can't exist for a client without cookies; a signed challenge carries the same facts without storage. It can be replayed within its 10 minutes, but only with a new code (each TOTP step and recovery code works once), so it gives nothing the password and second factor don't; a stored single-use challenge would need a table for little gain |
| D265 | In API accounts, the account's routes (password, tokens, two-factor) need a token with every ability (`*`): narrower tokens get 403. What the pages put behind `RequireConfirmed` (creating a token, starting or turning off two-factor sign-in, new recovery codes) takes the current password in the request (confirming a started setup takes its code, and revokes the other tokens), checked by `Auth.CheckPassword(ctx, u, password)`: `ConfirmPassword`'s budget (`AUTH_THROTTLE` a minute, 50 wrong a day) without a session. A new password (`PUT /password`, through `ChangePassword`) revokes the user's other tokens (`Auth.RevokeOtherTokens`), keeping the request's; a reset revokes them all; logout revokes the request's | Accepted | A token can't hold a confirmation as a session does, and a per-token confirmation would be a stolen token's to use; asking for the password where it matters keeps D248's rule (a stolen credential alone can't mint lasting access or change sign-in). Revoking the other tokens is the API's "sign out other devices" |
| D266 | Emailed links of API accounts lead to the client app: `AUTH_CLIENT_URL` (absolute http or https, no query; unset: `ClientLink` fails, naming it) joined with a path and query by `Auth.ClientLink`; the client app shows a form and posts the token to the API. The emails' bodies are an `html/template` file of the app (`app/mailers/auth.html`, embedded, rendered with `view.Template` from text the mailable translates), so API projects have no templ | Accepted | The API has no pages to verify an address or choose a password; linking to the API itself would show JSON to people. One setting for the client's address is what API starters commonly use. templ would bring its tool and generated files back into a stack that has no views (D260) |
| D267 | `Auth.Require` answers a guest's 401 with `WWW-Authenticate: Bearer` whenever the route went through `TokenMiddleware`, with or without a session (it did only without one) | Accepted | RFC 9110 requires the header on a 401 and RFC 6750 names the scheme; a route under `web.JSONErrors` with sessions (the tracker's API) sent none (review47) |
| D268 | API accounts leave out sign-in with Google and GitHub, changing the email address, deleting the account and the language and time zone preferences | Accepted | The social flow redirects a browser and ends in a session (v0.6's same-domain single-page apps get it); the others are settings pages' features with flows of their own (D227, D228). Keeping AP2 to the roadmap's list keeps it reviewable; the generated code is the app's to extend |
| D269 | A typed handler's result that isn't a `Responder` is written with its route's status: `Route.Status(code)` (2xx only; panics otherwise) sets it, 200 by default; `web.Empty` answers 204 without a body (or the route's status, still without a body), as do 204 and 205 for any result. API code returns typed results (structs, slices, `web.Empty`, `db.Page[T]`) and puts 201 on the creating routes; `Responder`s stay for pages and run-time choices. AP2's generated accounts use it. Responders, plain handlers and `HandleStd` routes write their own status and ignore it | Accepted | The OpenAPI spec (AP4) needs each operation's success status and body type without running it; a `Responder` hides both. The status on the route, beside the method and path, is where the Go frameworks that generate specs (Huma, Fuego) put it, and it leaves the handler's signature the body's type. Generic responder types (`Created[T]`) were rejected: the names clash with today's `web.Created` and `web.NoContent` functions, and a handler would still choose among several only at run time |
| D270 | `make:crud` in an API project writes JSON endpoints: list, create (201 with `Location`), show, replace (PUT) and delete (204) under `/api/v1`, added to `Register`'s `api` group (found by its shape, as the web stack's `pages`); the model and migration are the web stack's; no locale file (the messages are the validation catalog's) and no PATCH | Accepted | The same command and field syntax as the pages keep one way to start a resource; PATCH needs inputs where absent differs from empty, a design choice per resource that generated code shouldn't make for the developer |
| D271 | Each resource is answered as `<Model>Response`, a struct of its own (ID, fields, timestamps) built by an unexported function, never the model; optional dates are pointers (`null`) | Accepted | New columns, secrets and relations never reach clients by accident, and the response can diverge from the table (renamed or computed fields) without touching the model (D243's "JSON shapes chosen on purpose") |
| D272 | Lists are `db.Page[<Model>Response]` through `db.MapPage(page, fn)`: `?page=`, `?per_page=` (≤ 100, 20 by default), `?sort=` from a list of the columns (`-` for descending, `-id` by default, with the ID after any other column), and exact filters on string, email, int, bool and date fields (an empty value doesn't filter; fields named `page`, `per_page` or `sort` are refused) | Accepted | `db.Page` already has a JSON shape (`data`, `current_page`…); a whitelist of sorts named in the `validate` tag and a map of columns keep `?sort=` from reaching SQL as text; exact filters cover the common "where status is" and leave ranges and search (S1) to the developer, who knows which columns are indexed. Floats aren't compared for equality; texts need search |
| D273 | `db.MapPage[T, U](p Page[T], fn func(T) U) Page[U]` turns a page of rows into a page of responses, keeping the counts | Accepted | Every API list maps models to output structs; a loop with the five counts copied by hand in each generated handler would be noise |
| D274 | `web.H` records its handler's `In` and `Out` types in a registry keyed by the closure's address (`unsafe`: a func value's pointer), and `Router.Handle` looks them up, so `Router.Routes` reports `RouteInfo.Input`, `Output` and `Status`. Each call of `H` adds an entry for the program's life, keeping its handler (and the handler's receiver) alive: `H` is called when registering routes, as documented. A decorator that wraps `web.H(…)` in a new `HandlerFunc` before registering it loses the types; AP4 should warn about API routes without them | Accepted | AP4's spec needs every operation's types, and `HandlerFunc` is a plain func type that can't carry them. `reflect.Value.Pointer` returns the code's address, which instantiations of `H` with the same GC shape share (all pointer `Out` types, say), so it can't tell their types apart; the closure's address is unique per call (a test checks it). Changing the routing methods to take a typed handler interface would break every app's `r.Get("/", web.H(…))`; a probe call of the handler at registration would run plain handlers' code |
| D275 | Package `web/openapi` describes the typed routes (D274) at or below `Config.Prefix` as an OpenAPI 3.1.0 document, built from `Router.Routes()` when asked (the command, `Check`, the first request for the served copy). Operation IDs are route names (else the handler's name, `Products.Index` or a function's `welcome`, which `web.H` records as `RouteInfo.Handler`, else method and path); tags are the handler's receiver type. Names never depend on package `main`'s path, which is `main` with `go run` and the module's under `go test`. Plain handlers, any-method routes and interface results are warned about; two routes OpenAPI can't tell apart (wildcards named differently, one path on two hosts) are an error | Accepted | The types are in the routes already; a code-first document can't drift from the code, unlike annotations in comments (swag), which nothing checks. Building on demand keeps the per-request path untouched (design principle: no per-request reflection). Route names are unique and stable, so clients' generated method names don't change with handler renames |
| D276 | Schemas follow `encoding/json` (names, `omitempty`, embedding, `,string`; the field resolution moved from package `ai` to `internal/jsonfield`, shared): named structs are components; results' fields without `omitempty` are required and pointers nullable; inputs' `required` and constraints come from their `validate` rules where JSON Schema has a keyword (bounds, `in`, formats, `distinct`), the others stay unseen, with validate's semantics: an optional value with rules may also be blank (`anyOf` a blank string or empty list), `required` refuses 0 and `false` in non-pointer fields; a `time.Duration` parameter is text. Results' slices and maps aren't nullable: a handler answers empty ones (a nil one is written `null`), the contract the guide states; fields promoted through an embedded pointer aren't required. A type both body and result gets two components, the body's suffixed `Input`; generic instances append their type arguments' names; names two packages share are qualified by package; leftovers are numbered, a type's own name first | Accepted | What clients get is what `encoding/json` writes, so the schema has to mirror it exactly, as `ai.SchemaFor` already did. A body and a result differ (path fields aren't in bodies; required means different things), so one schema for both would be wrong for one. Types with their own `MarshalJSON` are any value with a warning rather than an error: an app shouldn't fail to describe itself because of one field |
| D277 | An operation's parameters are its input's `path`, `query` and `header` fields, its body the other fields as JSON (multipart, with the fields a form binds, when there are files; none for GET and HEAD, as `web.H` reads none); forms, which `web.H` also accepts, aren't listed. The name `Problem` is the problem details'. Its success response has the route's status (D269), no content for `web.Empty` and 204/205; a `web.Responder` result is an unknown `2XX` with a warning. Errors are problem details (`Problem`): 400 when the input has values to bind, 422 when it has rules or a `Validate` method, each documented middleware's statuses, and `default`, the shared ones in `components/responses` | Accepted | APIs are JSON; listing forms would double every body for clients that don't use them. A `default` problem response covers what types can't show (404 from `db.ErrNotFound`, 409, 500) without claiming statuses an operation may never answer |
| D278 | Middleware describe themselves: `web.Documented(h, web.MiddlewareDoc{Security, Scopes, Responses})` wraps the handler a middleware returns, and the router records the docs of each route while composing its chain (`RouteInfo.Middleware`; a middleware returning its `next` unchanged isn't counted twice). `auth.Require` documents scheme `bearer` and 401, `TokenMiddleware` 401, `rbac.Require` 401 and 403, `ratelimit.Middleware` 429. `bearer` is built in; other schemes come from `Config.SecuritySchemes`; scopes (a token's abilities) are OpenAPI 3.1's role names. `RouteInfo` is no longer comparable with `==` | Accepted | Middleware are opaque functions; the route can't know that `a.Require` needs a token unless the middleware says so. Annotating routes (`.Secured("bearer")`) would repeat what the middleware already enforces and drift from it. The chain is composed once at registration, so recording costs nothing per request; the wrapper adds one pointer per handler and no allocation per request |
| D279 | The document is a committed file (`Config.File`, `openapi.json`), byte-stable (sorted paths and components, fixed key order, two-space indent, no HTML escaping): `openapi.Register` adds the `openapi` command (`--check`, `--out`; `ManagesApp`, so no boot and no database) and serves the document at `Config.Path`, built on the first request. `openapi.Check` in a test is the CI check. An API project gets `routes.OpenAPI`, the `Register` call, the file and `TestOpenAPI`; `anetos new --stack=api`, `make:auth` and `make:crud` run `go run . openapi` (a failure is reported, not fatal) | Accepted | A committed document shows API changes in code review, and clients can be built against a version. A test is how every project's CI already runs, with no CI file to generate; the command keeps working without a database, as `help` does. Serving it lets tools fetch it from a running app; the description is no secret beside the routes it lists, and a developer who disagrees deletes `Path` |
| D280 | Not in v0.4: a page rendering the document and client code generation | Accepted | A docs page without a CDN means vendoring Swagger UI or Redoc (megabytes of JavaScript) into the core or a module of its own; any OpenAPI viewer or editor reads the file today. Client generation is out of v0.4's scope (D243); generators exist for every language |
| D281 | The API path of getting started ends in "Tutorial: build an API", one page building `examples/bookmarks` (a new small project, chosen with the user over splitting the tracker's API out), made by the generators and the tutorial's changes; `TestAPITutorialProject` compares the example with `anetos new --stack=api`, `make:auth` and `make:crud`'s output: the files the tutorial edits with its edits undone (each edit must still be in the example), the files it rewrites by the lines it keeps | Accepted | An API has no pages to build, so its tutorial is a page, not seven; the example being the generators' output plus the tutorial's steps keeps the tutorial true when a template changes, as for `examples/tutorial` (TestTutorialProject). A small bookmarks API shows what every API needs (ownership, tokens, abilities, an action, tests, the description) without a domain to explain |
| D282 | `examples/bookmarks` has the SPDX header on every Go file, which the comparison strips, rather than `examples/tutorial`'s exemption from the header check | Accepted | Keeps the license-header rule (and `CLAUDE.md`'s statement of it) as it is: one exemption, for the web tutorial. The headers are one line the tutorial never shows; a reader's project wouldn't have them, which the comparison allows for |
| D283 | `auth.RequireAbilities(abilities...)` is middleware: through for a request that may do every ability (`TokenCan`), 403 for a token without one, 401 with `WWW-Authenticate: Bearer` for a guest (it goes after `Require`, which sends pages' guests to the login page), the error of a user who can't be loaded; it documents the abilities as the bearer scheme's scopes and the 401/403 (D278). `make:auth`'s API account group uses `RequireAbilities("*")`, replacing the generated `fullAccess` | Accepted | Abilities are mostly per route; on the route they show in the routes file and in the API's description, where a `TokenCan` call inside a handler is invisible. A core middleware replaces code every API project carried; `TokenCan` stays for checks that depend on the request's data |
| D284 | The OpenAPI docs are a guide (the steps, a summary of what goes in the document) and a reference page (`reference/openapi.md`: the API, `Config`, the command, operations, schemas, validation rules, middleware, warnings) | Accepted | The documentation guide's split (how-to vs reference): the rules tables grew past what a guide should carry, and readers look them up rather than read them |
| D285 | A JSON body's members are matched to their fields (`jsonfield`, exact name then case-insensitively, as `encoding/json` does) and decoded one by one when the whole body fails to decode for a value's type: each wrong type, and each value a field's type refuses (`anetos.Date`'s `UnmarshalJSON`), is that field's `binding.<kind>` message under the key the client sent; the body is read whole (`MaxBytesError` still 413) | Accepted | The walkthrough's client sent a bad date and got "not valid JSON", with nothing pointing at the field, and `encoding/json` stops at the first type error. The second decode runs only on a failing request, so valid requests pay nothing; the client's key, not the Go name, is what its form knows |
| D286 | `anetostest` reads `.env`'s `DB_DRIVER` (only it) to stop a test that would run on SQLite by accident: with no `DB_DRIVER` in the test settings and a server in `.env`, it fails, naming `.env.testing` and both fixes | Accepted | Switching a project to PostgreSQL by the guide's steps but forgetting `.env.testing` made every test pass on an in-memory SQLite database, which hides the server's behaviour. Reading one key keeps D74's rule that tests never reach the development database |
| D287 | `openapi.Check` fails when a route under `Config.Prefix` isn't one it can describe (not a typed handler, or every method), naming the route; `Spec` keeps it a warning; outside the prefix (or with no prefix) routes are left out silently in `Check` | Accepted | A route under the API's prefix that the document leaves out is a lie by omission that the committed file would hide; the test is where it is caught. With no prefix, an app's pages are legitimately left out |
| D288 | `HTTP_CORS_EXPOSE` defaults to `X-Request-ID,Location,Retry-After,X-RateLimit-Limit,X-RateLimit-Remaining` | Accepted | A browser client of an API project couldn't read a creation's `Location` or the rate limits' headers without a setting it had no reason to know of; these headers carry nothing secret |
| D289 | `make:auth`'s API responses that carry a token (register, login, the two-factor challenge and its answer) are `Cache-Control: no-store`; the routes behind `auth.Require`, making a token among them, already were (M7) | Accepted | A token in a cached response outlives its revocation; `auth.Require`'s `no-store` doesn't cover the public routes that hand tokens out |
| D290 | In inputs, an optional non-pointer `anetos.Date` is `anyOf` a `date` string and an empty string, and a `url` rule adds a `pattern` of its schemes (`http` and `https` unless it names others) | Accepted | The binding takes `""` as no date and the `url` rule refuses other schemes, while `format: date` and `format: uri` alone would let generated clients and validators disagree with the server |
| D291 | CI's tests run in three parts per Go release, side by side (`test-part`): the core module with the repository-wide checks (gofmt, SPDX, doc snippets, API doc comments, generated code) and the allocation budgets; the `cli` module; every other module, with the examples on PostgreSQL and MySQL. Two jobs keep the names the main branch's ruleset requires (`test (minimum Go (go.mod))`, `test (latest Go)`) and pass when every part does. `make` takes the part's modules as `MODULES` | Accepted | The single job per Go release ran every module in turn and had grown to 21 minutes of its 40 (the cli module's whole-project tests alone take 5), and v0.5's design kits add a generated project per kit. Parts cut the wall time to the slowest one; the jobs required by name stay, so the ruleset needs no change. A failing part fails both required checks, which only costs a reader one click to see which part |
| D292 | Only `views/ui` writes classes: the layout and every page `anetos new`, `make:crud` and `make:auth` write call its components and plain HTML elements (a test fails on `class=` elsewhere in `views/`, emails aside). The set is about 35 small components (shell, page structure, forms, buttons, data) with typed looks and tones and `templ.Attributes` for the rest; forms carry the CSRF token and method override, fields their messages and `aria-invalid`. The package is the app's: it may change a component's markup and add its own components, keeping the signatures the generated pages call | Accepted | D244's goal: a kit (and K4's switch) must restyle every generated page, which it can only do if the pages carry no kit's markup. A dozen components (D244's estimate) left too much in the pages (page headers, notes, inline forms, empty states); 35 small ones cover what the generators write. Typed looks and tones keep a kit's mapping to its classes in one place. Classes written in the pages, even "neutral" ones, would tie every page to one CSS vocabulary |
| D293 | A kit is `templates/kits/common` (types and helpers shared by all) plus `templates/kits/<kit>` (the components' markup, the stylesheet); `anetos new --css` picks it. `--css=none` is a kit whose components write plain HTML without classes, with an almost empty `app.css` (it used to keep the starter theme's class names, D240). The starter theme's `.flash` is neutral, `success`, `warning`, `error` and `info` adding their colors | Accepted | Kits must share the components' signatures, which one file of types guarantees; each kit then only decides markup. A "no styles" choice that still writes another vocabulary's classes was a half-measure: with views/ui, a developer bringing their own CSS gets clean markup and adds their classes in one package. A neutral base flash lets a tone mean something |
| D294 | In a project without `views/ui` (made before v0.5), `make:crud` and `make:auth` write a kit's `views/ui` before their pages, the starter theme's when `public/static/app.css` has its `.card` rules, else `none`'s, and say so; they don't touch the stylesheet or the layout. A refused generator removes it with its other files | Accepted | The new pages need the components, and refusing would make every older app add them by hand first. Guessing from the stylesheet picks the kit whose classes that app.css already styles; the layout is the app's and changing it isn't needed for the new pages to work. The upgrade guide shows the layout's optional move |
| D295 | `web.MustURL(ctx, name, args...)` returns the route's path or panics (the router answers a handler's panic as a 500) | Accepted | Components take URLs as arguments, and a Go call can't take `web.URL`'s two results among other arguments. A route that doesn't exist is a mistake in the code, as a template's error is; `web.URL` stays for attributes, whose error templ returns |
| D296 | The layout keeps its `navLink` helper, now calling `ui.NavLink`; `make:crud` adds its link at the end of the header's nav and `make:auth` its `AccountMenu` after the nav, found as the `}` closing `@ui.Nav(…) {` or, in older layouts, the `</nav>` inside `<header>`, with the file's line endings | Accepted | Generators edit layouts written before and after v0.5 by their shape (D241); keeping `navLink` keeps both shapes' link lines alike |
| D297 | The examples use `views/ui`: `examples/tutorial` (its generated files and the reader's pages, so the tutorial teaches the components) and `examples/tracker`, which adds its own components (status, priority and label chips, tabs, lists, link-looking buttons…) to its `views/ui` with their CSS after the theme's | Accepted | The reference app should show the recommended way, including how an app extends the package (user's choice, 2026-10-09). Migrating it found two bugs (a tab's `aria-current` never matched its CSS; a rule broke the dashboard's token table), fixed |
| D298 | `--css=pico`, `bootstrap` and `bulma` are kits like `anetos`'s: their `views/ui` in the framework's markup, and the framework's files as released (minified CSS, Bootstrap's bundle) vendored into the CLI and copied into `public/static/` with their MIT license; the CLI pins one release of each (`scaffold.KitVersions`), which `scripts/update-kits.sh` fetches from npm and a test checks against the files' headers. Each kit adds an `app.css` for what its framework has no style of (Pico's badges, colored messages and danger button) and only the JavaScript it needs: Bootstrap's bundle and a `theme.js` setting `data-bs-theme` from the system, Bulma's `nav.js` for the menu button; Pico needs none, its header wrapping on a small screen | Accepted | A CDN would make a new app depend on a third party at runtime, break offline development and need SRI hashes; vendoring keeps D240's "no build step, works offline", and the binary embeds the files. Pinning a release makes a project reproducible and its look reviewable; an update is a deliberate change with screenshots. Bootstrap and Bulma style plain HTML differently from Pico (Bulma resets it, so `Main` wraps the page in its `content`), so each kit decides how the pages' plain elements look |
| D299 | `ui.NavItem` is a header entry that isn't a `NavLink` (a button, a form): `make:auth`'s `AccountMenu` wraps its logout and register buttons in it. The `anetos` and `none` kits write its children alone; Pico wraps it in an `<li>`, Bootstrap in a `nav-item`, Bulma in a `navbar-item`. The menu button of Bootstrap's and Bulma's headers is named by `nav.menu` in the app's locale files, "Menu" when it has none | Accepted | Frameworks' menus are lists of items, and a bare button in a `<ul>` or a navbar is invalid or unstyled; one more component keeps `AccountMenu` the same for every kit. Older apps' locale files lack `nav.menu`, hence the fallback (K4 adds it) |
| D300 | `view.Assets` gzips a file once, the first time it is requested, when its type is text (`text/*`, JavaScript, JSON, SVG, XML, wasm), it is 1 KiB or more and gzip saves a tenth, and serves that copy, with its own `ETag`, its length and `Vary: Accept-Encoding`, to a request that accepts gzip (`q=0` refuses it); a 304 or an error isn't marked gzipped | Accepted | A framework's stylesheet is 80–680 KB, a tenth of that gzipped, and an app deployed as its single binary, without a proxy, would otherwise send it whole. Compressing once costs up to 60 ms for Bulma's stylesheet instead of CPU per request; doing it on the first request rather than in `NewAssets` keeps that off every start (commands, tests). Brotli would need a dependency for a few percent more |
| D301 | The tailwind kit runs Tailwind CSS's standalone CLI, pinned (`tailwind.Version`) with the SHA-256 of each platform's binary written in the CLI's source (from the release's `sha256sums.txt`), downloaded on first need from GitHub's releases into `os.UserCacheDir()/anetos/tailwindcss/v<version>/`, through a temporary file renamed only after the digest matches (and checked again before each run, the cache possibly shared); a download stops when nothing arrives for 30 s; Linux picks the `-musl` build when `/bin/sh`'s interpreter is musl's (not when musl is merely installed beside glibc). `ANETOS_TAILWIND` names a binary to use instead (its `--help` must name tailwindcss; another version is warned about). Platforms without a release (Windows on Arm, FreeBSD) get an error naming the variable | Accepted | Tailwind v4's standalone CLI needs no Node.js, which keeps D240's "no toolchain but Go". Pinning the digests in our source means a compromised release or mirror can't run code on a developer's machine through `anetos dev`; the binary is 80–112 MB, so it is downloaded once per version, not vendored. The override covers offline machines and unlisted platforms |
| D302 | A Tailwind project's compiled `public/static/app.css` is committed, and the kit carries it prebuilt: the stylesheet Tailwind 4.3.3 compiles from the kit's own components, which the pages of `anetos new`, `make:crud` and `make:auth` add no classes to (D292), so a new project's pages are styled before Tailwind ever runs. A test (with `ANETOS_TEST_TAILWIND=1`, in CI's latest Go `cli` part) compiles the kit and compares; another compiles a project with the generators' pages and finds the same file | Accepted | Committing the output, as with `_templ.go`, keeps `go build`, `go test`, the Dockerfile's cached builds and the other kits' paths working without the binary; generating it in `anetos new` would make creating a project download 112 MB. The classless pages make the prebuilt file exact rather than approximate |
| D303 | `anetos dev` compiles the stylesheet (minified, to stdout, written only when it changed) before each `go build`, watches `views/ui/tailwind.css` and ignores the generated `app.css` (no rebuild loop); without the binary it says why and builds with the `app.css` there is for the rest of the session, without retrying the download at each rebuild. `anetos build` compiles it too and fails without the binary; `anetos css:build [--check]` compiles alone or checks freshness. A Tailwind project's Dockerfile mounts a BuildKit cache on `/root/.cache/anetos` | Accepted | Running Tailwind in the build step, rather than `tailwindcss --watch` beside the app, keeps one pipeline (templ, gen, CSS, build) whose errors show in the browser; Tailwind compiles in about 0.2 s. A dev server that refuses to start offline would block work whose pages are already styled, while a production build must not ship a stale stylesheet silently. Minified output in both keeps the committed file stable between dev and build |
| D304 | A project records its design kit in `views/ui/kit.json`: the kit, its framework's version, the CLI's version, and the SHA-256 of each file the kit wrote (paths with slashes, keys sorted). `anetos new` writes it with the kit, the generators with the `views/ui` they write for an older project (its files only: the stylesheet stays the app's), `css:use` after a switch. `GuessKit` reads it first | Accepted | Telling a file the developer changed from one the kit wrote needs what the kit wrote: comparing with what the current CLI would render flags every file after an upgrade, which would make `--force` routine and the protection useless. The record lives beside the components it describes; Go and templ ignore a JSON file there |
| D305 | `anetos css:use <kit>` refuses, writing nothing, when a recorded file changed since (a deleted one loses nothing and doesn't count), when a file the new kit writes exists without being the old kit's, or when the project has no record; it lists them. `--force` overwrites, without backups: the docs say to commit first. A Tailwind project's `app.css` isn't compared (it is compiled from files that are), and Tailwind to Tailwind keeps it. Digests ignore line endings (git on Windows checks files out with CRLF); a symbolic link counts as changed; a record naming a file outside `views/ui` and `public/static` (or not JSON) is unusable, as a missing one is. Files are written through temporary files renamed into place, the record last, and the switch ends with `go build ./...`. Files of `views/ui` that aren't the kit's are kept and listed; the layout, pages and locale files are never rewritten (only `nav.menu` added when missing) | Accepted | A switch must not silently lose a component the developer edited or their colors in `app.css`; git already keeps the old version, which backups would only duplicate as clutter (user's choice, 2026-10-09). The app's own components may carry the old kit's classes, which no tool can translate: saying so is the honest outcome |
| D306 | `css:use` with the project's current kit updates the kit's files to the running CLI's version, under the same rule; moving to or from Tailwind, it prints the Dockerfile's cache-mount line to add or remove instead of editing the Dockerfile | Accepted | Updating a kit (a newer Pico, fixed components) is the same operation as switching, and needs the same protection. The Dockerfile is the developer's file and the line only affects caching, so a hint is enough (user's choice, 2026-10-09) |
| D307 | Screenshots in the docs are WebP files in the repository (`docs/site/images/<topic>/`), made by a script that builds the pages from the current source, rather than taken by hand or rendered at docs build time; `docnav` fails on a missing image, an image without alt text, or an image no page shows | Accepted | Images in the repository are versioned with the code they show and reviewed in the change; a script makes refreshing them after a kit change one command, without making the docs build depend on Go, a browser and a database. WebP keeps two dozen full-page shots small (user's choice, 2026-10-09); the check keeps the folder from collecting stale images |
| D308 | The exported API of each library module is written to `api/<module>.txt` (one line per identifier: functions and methods with their parameter and result types; types with their exported fields, embedded types and interface methods; constants with their type and value, iota counted; variables with their type, written or plain from the value, else the tool fails), by `internal/cmd/apisnap` reading the source with `go/ast` and printing with `types.ExprString` (no type checking, no new dependency, the same output whatever the layout); `make api-check` runs in CI and fails on a difference, `make api-update` writes the files | Accepted | M8a. Before the public release, every API change must be visible and deliberate: a diff of a text file shows it in review and gives the upgrade guide its list. Go's own `api/` files are the model. Without type checking, two things go unseen: a type's package is the name a file imports it as (an alias change shows, a swap of two packages with the same name doesn't), and the members of an unexported embedded type aren't listed (its embedding is; none has exported members today). Review (review58) checked the files against a `go/types` listing of every module |
| D309 | From v0.5, the first public release, a renamed or removed identifier is kept one minor release as `// Deprecated:`, with `//go:fix inline` where the old name can be written with the new one (a wrapper function or a type alias), and removed in the next minor; renames found by the API stability pass (M8b) are shimmed this way until v0.6. `docs/contributing/api-guidelines.md` is the standard new API and the pass are held to | Accepted | User's choice (2026-10-10). Pre-1.0 rules allow breaking changes, but public users need a release to move; Go 1.26 (the minimum) runs `//go:fix inline` in `go fix`, which makes a rename a one-command migration. One minor keeps the deprecated names from piling up before v1.0. Supersedes the "from v1.0" deprecation rule of §23 |
| D310 | Names are the ones developers already know: Go's for Go-shaped things, and for framework concepts the word web frameworks share; a new word only for a new concept, with a glossary entry. Services the app builds from its settings are `pkg.New(app, …)` (they were `ForApp`, a word no library uses, never decided, copied from F10's `session.ForApp`); a client of an external server is `Connect` (`db.Connect`, `redis.Connect`); the constructors from explicit parts that were `New` take the type's name or `NewWith<Part>` (`events.NewBus`, `cache.NewWithStore`); `openapi.ForApp` is `openapi.Register` (it builds nothing). A second `New` (or `db.Connect`) for one app is an error, except `encryption.New`, which returns the same encrypter, and `redis.Connect`, which returns the same client (the cache, queue, session and pub/sub drivers all call it). `ForApp` stays deprecated with `//go:fix inline` until v0.6 (D309) | Accepted | User's direction (2026-10-10): "nobody will like to use a new keyword for something they are used to". A vocabulary review of the four repositories (`docs/planning/dx-vocabulary-findings.md`) found `ForApp` the most visible invented word (≈975 uses, nine in every new `main.go`, never explained); the other deviations it found are fixed in M8b-2 to M8b-6. Errors on a second call replace four different behaviors (an error, a second connection then a misleading failure, a silent second service, a new one each time) |
| D311 | Settings: every key starts with its area's prefix; the key that picks a backend is `<AREA>_DRIVER` (`DB_DRIVER`, `CACHE_DRIVER`; `AI_PROVIDER` stays); a driver's keys are `<AREA>_<DRIVER>_*`, and a plugin's own start with its name (ext's rule: postmark's mail driver reads `MAIL_POSTMARK_*`, its webhook `POSTMARK_WEBHOOK_*`); how long something stays valid is `_TTL` (`SESSION_TTL`, `AUTH_REMEMBER_TTL`, as `AUTH_RESET_TTL`); the database's are `DB_NAME`, `DB_USER`, `DB_MIGRATE_*`, `DB_SEARCH_*`; `LOCALE_URL` is `APP_LOCALE_STRATEGY`. Keys an ecosystem names stay (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GEMINI_API_KEY`, `REDIS_URL`, `STORAGE_EMULATOR_HOST`, `DB_CONN_MAX_LIFETIME` after `database/sql`), and the platforms' `PORT` is read when `HTTP_ADDR` isn't, their `postgres://` `DATABASE_URL` when nothing else says where the database is (no `DB_URL`, `DB_HOST`, `DB_NAME`; `DB_DRIVER` unset or postgres), logged when used and ignored by tests. A renamed key is read under its former name until v0.6 through a `was` tag, which the app's configuration source reports (a warning at startup, a doctor finding); the same source records the keys read and the former names, so doctor points at a `.env` key that is another framework's name (`QUEUE_CONNECTION`: use `QUEUE_DRIVER`), a former name left beside its new one, or a typo of a setting; a key it can't place is the app's own, or a driver's not selected, and it says nothing | Accepted | User's choices (2026-10-10): "all DB related variables should be prefixed with DB… similar rule for other env variables", `DB_USER` over `DB_USERNAME`, `DB_NAME`, `_TTL` everywhere, migrations and search under `DB_`, the platform fallbacks. Names such as `DB_CONNECTION`, `CACHE_STORE`, `QUEUE_CONNECTION` and `MAIL_MAILER` (another framework's) name entries of config files, a layer Anetos doesn't have, and disagree among themselves; a wrong guess used to be ignored silently (`CACHE_DRIVER=redis` left a per-instance memory cache) |
| D312 | Logging in has one vocabulary: "log in" and "log out" (verbs), "login" and "logout" (nouns and identifiers), in the API, the generated pages, the messages and the docs ("single sign-on" and "sign up" stay); `Auth.Login` asks for the two-factor code (it was `SignIn`'s job, and `Login` skipped it); `SignOutOthers`, `SignOutEverywhere`, `ErrNoPendingSignIn` are `LogoutOthers`, `LogoutEverywhere`, `ErrNoPendingLogin`; `ErrNoUser` is `ErrUserNotFound`; feature checks are `Supports…` (`SupportsTwoFactor`, `SupportsRemember`, `SupportsLogoutEverywhere`), as `Can` is a permission check (RBAC's `Can`); `auth.ActAs` is `auth.WithUser` (as `context.WithValue`: it returns a context) and its option `UserOption`; `social.ErrNoAccount` (a struct) is `NoAccountError`, Go's name for an error type; `anetostest.App.SocialSignIn` is `SocialLogin`; the admin's "Act as user" is "Impersonate", and "two-factor sign-in" is two-factor authentication. The old names stay deprecated until v0.6 (D309); `auth.User` and `auth.Current` both stay | Accepted | User's choice (2026-10-10): "Log in" for the code, one word in the UI. The framework said "sign in" in some places and "log in" in others (its routes, `/login`, said log in), and had two methods for one act whose difference (the code) was a trap: a callback that used `Login` skipped two-factor authentication. Django's auth views and admin, Laravel's starter kits and Devise's pages say log in; Filament and Nova say impersonate |
| D313 | Commands and the project's conventions use the words developers type elsewhere: CRUD route names follow the handlers (`index`, `new`, `create`, `show`, `edit`, `update`, `delete`; were `store` and `destroy`); command groups are singular (`route:list`, `plugin:list`, `plugin:env`, `locale:check`; the anetos tool's `locale:add`, `make:admin-resource`, `generate` for `gen`, a short form of it since D314), the old names kept as `cmd.Command.Former` (or the tool's own table) until v0.6, running with a warning; `schedule:run` runs the tasks due this minute once (`Scheduler.RunDue`) and `schedule:test <task>` one task, `queue:work` and `schedule:work` are the `run --only` roles; `key:generate` writes `APP_KEY` into `.env` when it is missing or empty, refuses a set key unless `--force` (which moves it to `APP_PREVIOUS_KEYS`), and `--show` prints one; help texts write `--flag`; `public/` is the web root, served at `/` by the new `web.Router.Static` after the routes (no directories, Go files or hidden files but `.well-known/`), `public/static/` staying at `/assets/` with hashed URLs, and new projects get a `robots.txt`; `make:auth`'s group behind `a.Require` is `loggedIn` in both stacks (was `members` and `me`); the `--css` choices are CSS frameworks in help, output and docs (the default is the starter theme), recorded in `views/ui/css.json` (`kit.json` still read and replaced by `css:use`), with guides named after the frameworks | Accepted | User's choices (2026-10-10): route = handler name (Q3 of the vocabulary review), `loggedIn`, `public/` at `/` with `r.Static`, `key:generate` refusing a set key without `--force`, hidden former names with a warning. The plural groups (`routes:list`, `plugins:*`) were the odd ones out among the app's singular groups and the colon-form `route:list` of existing tools, and `lang:*` worked on `locales/`; `schedule:run` meant a one-task run where cron users expect the due tasks; a `public/robots.txt` silently 404'd |
| D314 | Command names may be shortened in the app binary and the `anetos` tool: each part between colons may be cut to a prefix while the name fits one command (with as many parts), or of several the only one with the most parts written whole (`m:admin` is `make:admin` beside `make:admin-resource`); an exact name or a former name wins; an ambiguous one lists the candidates and exits 2 | Accepted | User's choice (2026-10-10), over Rails-style fixed aliases: Symfony Console's abbreviations are widely known, and there is no list to maintain; two differences make short names more useful: a name matches only commands with as many parts (Symfony Console finds `mi` ambiguous with every `migrate:*`), and a part written whole breaks a tie (`m:admin`). `g` doesn't take Rails' meaning (its `g` is our `make:*`). Short names are for typing: a later command can make one ambiguous or change what it runs, so the docs ask scripts to write whole names, which always win |
| D315 | The rest of the API takes the words and shapes developers know (the vocabulary review's medium and low items, the API review's rules): constructor options start with `With` (`WithDefaultHomeURL`, `WithTrustedOrigins`…), per-call options don't, and a package's `Option` is its constructor's (`events.Option`, with `ListenOption` for a listener's, as `pubsub`; `audit.TrackOption`); drivers' options hold no SDK types (`gcppubsub.WithClientOptions`, `s3.WithTransport`); a request's values are `Noun(ctx)` (`web.CurrentRoute`, `web.ClientIP(ctx)`, which a router seeds with the peer's address; `session.WithSession` sets one); `storage.From(ctx)` is the default disk and `storage.DiskFrom(ctx, name)` another; what the app runs (a request, a job, a listener, a task, a tool call) is an *operation* (`anetos.Operation`, `AroundOperations`), OpenTelemetry's word; what `run --only` selects is a *process type* (`web`, `worker`, `scheduler`, `listener`, Heroku's), with `http`, `workers`, `listeners` read with a warning until v0.6; `db.AllowRepeatedQueries`, `TxWithOptions`, `Prunable`, `Page.HasNext`, `UniqueWithoutTrashed` and `unique_without_trashed`, `Chunk.EmbeddingModel`; `pubsub.Tries`, `Ctx.EventStream`, `web.Render`, `Session.GetString`, `ai.NewTool`, `cache.Delete`, `schedule.Config.TimeZone`; `web.WrapHandler(h)` (Echo's) for a plain handler, which the router serves without a `Ctx`, in place of `HandleStd`; a user model's `PreferredMailLocale()` (`MailLocalePreference`) and a backend's `TemporaryURL` (`TemporaryURLBackend`, as `fs.StatFS` names a file system's extra), the old interfaces still used until v0.6; the admin's `Label`, `PluralLabel`, `RecordTitle` and `TextColumn(column, label)`, the usual admin-panel names; `views/ui` buttons take a `Variant` and optional `Size`s. Renamed identifiers stay deprecated until v0.6 (D309) | Accepted | User's choices (2026-10-10): `storage.From` stays the default disk, `web.WrapHandler` (chi's `Mount` is a prefix's sub-router, not one route), `Variant` with sizes after it, process types now. "Unit of work" means change tracking in every ORM, "role" meant both a process kind and an RBAC role in one binary, `Untracked` reads as EF Core's no-tracking query, `Func` and `Events` were nouns no SDK uses for a tool and a stream; `CommunicationLocale` would have clashed with a `MailLocale` field, so the method takes the `Preferred…` form of its siblings. `social.WithHomeURL` is kept: it gives social logins a page of their own |
| D316 | The API's shapes that could only change before the first public release: `ai.Request.Options` is a list each provider takes its own values from (`ProviderOptions(v...)` adds), `ai.Embed`/`EmbedQuery` take the call options (`Dimensions`, `Using`, `ForUser`, `Timeout`), `db.DB.Watch` takes `WatchOption`s, `db.Dialect` is sealed, `web.Router.As` derives a router, `HTTPError.Wrap` copies, `web.CSRFOption` hides `http.CrossOriginProtection`, `ext.HasListeners.Listeners` (the old `Listen` called with a warning until v0.6), exported constants and helpers no app used are removed (`db.WithTestTx` becomes an internal hook for anetostest), and a backend's temporary URLs must serve active content as attachments (storagetest checks); `admin.Action.Permission` stays a string (it holds a resource's kind, "update", or a permission) and `anetostest.App.Disk` stays variadic (more than one name fails the test) | Accepted | Each would break callers or third-party drivers once v0.5 is public: one provider's options lost on switching `AI_PROVIDER`, embeddings that ignored the call's client and timeout, a watcher signature with no room for a second setting, third-party dialects writing the wrong SQL, `As` renaming its own router's routes, `ErrCSRF.Wrap` racing on a shared value. Removing unused exports keeps the first public godoc to what apps use |
| D317 | What a newcomer reads at v0.5: the docs take v0.5, the first public release, as their baseline (no "Since" notes, columns or badges for v0.1–v0.5; later additions are marked "Since v0.N"; the v0.3 and v0.4 upgrade guides kept under "Before the first public release"; former names that are still read stay documented); one glossary, a user page (`concepts/glossary.md`, first in Concepts) giving each word Anetos uses and other frameworks' words for it, which the documentation guide's §11 now points to; navigation labels a developer would search for, and Concepts in the top menu; the `anetos` package doc shows the generated `main.go`'s shape as a compiling example and maps the packages; "background component" in prose where a page could mean a UI component | Accepted | v0.1–v0.4 were never announced, so their history is noise to the first public readers, except where an old name still works; a contributor glossary nobody outside the repository sees had drifted from the words the docs use; "Features", "One binary" and "Formats in catalogs" named the docs' structure, not what a reader looks for; pkg.go.dev's front page showed a provider and `app.Go` that no app writes. Samiul's answers in `docs/planning/m8b6-newcomer.md` |
| D318 | The community files: the organization's defaults (code of conduct, a short contributing guide pointing to each repository, support, security, issue forms, the profile) live in a public `anetos-dev/.github` repository, which GitHub applies to every repository without its own; anetos has its own CONTRIBUTING.md, GOVERNANCE.md and issue forms. The code of conduct is Contributor Covenant 3.0, reports to conduct@anetos.dev (read by the lead maintainer alone while he is the only maintainer, with GitHub's reporting for a report about him); contributions come in under Apache-2.0 §5, with no CLA and no sign-off; questions go to GitHub Discussions; contributors may use AI assistants and answer for every line | Accepted | One copy of the shared files instead of four that drift; the framework's own rules (make check, the Definition of Done, the API guidelines) differ from a translation's or a site's. §5 already licenses contributions, so a CLA or DCO would only add friction for a single-maintainer project. Discussions keeps issues for bugs and agreed proposals. Samiul's answers in `docs/planning/m8c-community.md` |
| D319 | Publishing the modules: every published module is released with one version and requires the others' at that version (the release commit sets them with `make release`); the drivers, `admin` and the plugins keep `replace` directives to the checkout, which consumers ignore; `cli`, which `go install` refuses with a `replace`, builds against the checkout through a committed `cli/go.work` whose `replace` (a workspace's, which `go install` ignores) reads the core from the checkout, so a release commit builds before its tags are published, and requires a published core; v0.1.0–v0.4.0 are retracted in every published module; `anetos new` and `anetos add` (for first-party plugins) take the tool's own version instead of `latest`; CI rehearses a release on every push (`git archive` of HEAD, the release rewrite with a made-up version above the last pre-release, a module proxy on disk, `go install`, `anetos new` for both stacks, `make:auth`, and in the web project `make:admin` and the postmark plugin, then build, vet and test); `v0.5.0-rc.1` is tagged at the end of M1b and is what the volunteer test installs | Accepted | The v0.1–v0.4 sub-module tags require a version that doesn't exist, so nothing but the core could be installed. One version for all keeps "Anetos v0.5" one set of modules and lets a tool make projects of its own release. `replace` stays where it costs nothing (consumers ignore it, as OpenTelemetry's Go modules do), and a workspace only where `go install` needs it. A tag is permanent, so what users will download is tested before any exists; the release candidate then proves the real proxy, checksum database and vanity pages. Samiul's answers in `docs/planning/m1b-release.md` |
| D320 | Versioned docs (Samiul's answers in `docs/planning/m2v-versioned-docs.md`): docs.anetos.dev builds one Hugo site per minor version from v0.5, each from the newest patch tag of that minor (pre-releases left out), found from the framework's tags by `anetos-dev/docs`'s `versions` command; the latest release is the root, `main` is `/main/`, older releases `/v0.N/`, and the latest's `/v0.N/` redirects to the root; before the first release `main` is the root, with a banner pointing at the release candidate. Each version gets a generated Hugo configuration merged over `hugo.yaml` (base URL, the ref its code links point at, the navbar with a version menu, a banner on every version but the latest, `noindex` on `main` and older releases, no edit links on older releases); the version menu and banner go to the same page in the other version. Every minor version stays online. The framework's docs workflow also runs on core tags, pushed on their own (GitHub creates no event for a push of more than three tags) | Accepted | M2v. A reader on v0.5 must not read v0.6's pages unawares, and outside links (README, website, release notes, search results) should land on what `@latest` installs, as the Django, Docusaurus and Laravel docs do. Tags rather than release branches: nothing to keep in step; a docs fix for a released version ships with a patch release cut from its last tag on a local branch (`releasing.md`, "A patch release"), and `make release` makes that cheap. Hugo has no versioning of its own and replaces a menu rather than merging it, so `versions` writes hugo.yaml's menu (read with `hugo config`) plus the versions. Not done: per-patch docs (a patch changes no API), docs for v0.1–v0.4 (retracted, never announced) |
| D321 | Anetos is described on its own terms: a new Go framework, easy to adopt, easy to extend, highly manageable, built the Go way; no text (docs, READMEs, godoc, the website, design and planning docs, the CHANGELOG) presents another framework as its model, its audience or its yardstick. A comparison names several frameworks in alphabetical order ("Coming from another framework?" notes, the glossary's "Elsewhere" column) or none; behavior is described as a fact ("rules are separated by `\|`"); a single tool is named only for a fact (where a name comes from, a precedent, a clash to avoid) and in benchmarks | Accepted | User's choice (2026-10-11): Anetos isn't aimed at Laravel developers, a Laravel port or a competitor to it; Laravel was only the reference for how easy adoption should feel. His answers: neutral notes naming several frameworks, facts without names, every text rewritten including released CHANGELOG sections (M8d) |
| D322 | Coding agents get their files in every new project (`anetos new`, `--no-agent` to skip; `agent:install` for an existing one; committed): `AGENTS.md`, generated from the project, its text between markers that `agent:update` rewrites, the developer's text outside them kept; `CLAUDE.md` and `GEMINI.md` with `@AGENTS.md`; nine skills (`anetos-crud`, `-auth`, `-migration`, `-job`, `-page` or `-api`, `-test`, `-deploy`, `-upgrade`, `-plugin`) in `.agents/skills` (Codex, Copilot, Cursor, Gemini CLI) and `.claude/skills` (Claude Code), the `anetos-*` names Anetos's, others the developer's; `doctor` warns when they differ from the tool's | Accepted | User's choices (2026-10-24, `docs/planning/v05-security-and-agents.md`): all five agents, the command `agent:install` ("coding agent" in the docs and glossary, apart from `make:agent`'s `ai.Agent`), the files committed. AGENTS.md is the open standard (Agentic AI Foundation) most agents read; Claude Code and Gemini CLI read their own file, which can import it. Skills keep the always-loaded instructions short. Two folders, since no single one is read by all five; Copilot and Cursor read both, so they may list a skill twice: `agent:install --agent=…` writes exactly the listed agents' files, removing Anetos's skills from a folder none of them reads. The project's name comes from its deploy unit or module, not its folder, and line endings are compared aside, so clones, worktrees and CRLF checkouts aren't stale (review71) |
| D323 | The documentation ships in the tool: package `anetos.dev/anetos/docs` embeds `docs/site`'s Markdown (about 1 MB, no images), and `anetos docs` lists, prints and searches it (BM25-style ranking over whole words, plurals folded, the title weighing most, the query's words in a row more than apart) | Accepted | The tool a project runs is built from the version its `go.mod` pins, so an agent reads the pages of the code it writes, offline, without fetching a site or reading the framework's source; a page's relative links name pages the command prints. A package in the core module keeps the pages and the code in one release; apps don't import it |
| D324 | `anetos check` runs generate (templ, typed columns, Tailwind, downloading its binary on first use; offline, a note), `go build`, `go vet`, `go test` and `anetos doctor`, stopping at the first failure; `--json` gives each step's result and output (its last 16 KB) | Accepted | One command for "does it work", for an agent's loop and a developer's; generating first, as `anetos dev` does, so a forgotten `templ generate` isn't a failure; doctor last, so its findings are seen with a working build; without a `.env` (a fresh clone, an agent's sandbox), doctor checks the project's files only and says how to write one, since the app refuses to start without `APP_KEY` |
| D325 | The app describes itself as JSON for coding agents: `about` (every app; the settings read, with values: a secret, by its name (`KEY`, `SECRET`, `PASSWORD`, `PASS`, `TOKEN`, `CREDENTIAL`, `PRIVATE`, `DSN`, `WEBHOOK`), is `(set)`, and the other values pass through the masking of connection strings db's `Config` uses (`internal/secret`: a password, secret parameters, a URL's user, a URL that doesn't parse masked whole); a default is marked, known from `config.DefaultReporter`, which the sources that wrap others pass on; a value from a former name says so), `db:schema` (`migrate.Runner.Inspect`, from the catalog: `pragma_table_list`, `pg_catalog`, `information_schema`; an index's expressions and partial condition, generated and identity columns), `--json` on `route:list`, `migrate:status`, `schedule:list`, `plugin:list` and `help`; the tool's `model:list` from the code (modelgen). `RouteInfo.Middleware` has every middleware, named from the function that makes it (`runtime.FuncForPC`, closures and type arguments trimmed) unless its `MiddlewareDoc` names it; the framework's name theirs, with a `Detail` (rbac's permissions, a rate limit's name, `Timeout`'s and `BodyLimit`'s values) | Accepted | User's choices (2026-10-24, `v05-security-and-agents.md` §9): schema only, no row data. An agent learns an app from one command's output instead of its files. Names from the functions need no change to anyone's middleware, and are what the code says; SC1a's route checks read them. `about` lists the settings the app actually read, with the effective value, since a default is what runs |
| D326 | docs.anetos.dev gives coding agents and other models `/llms.txt` (each page, its first sentence, a link to its Markdown), `/llms-full.txt` (every page) and each page as Markdown (`index.md`, its links made absolute, linked from the HTML as `rel="alternate"`), per version, from Hugo output formats (the theme's `llms` and `markdown`, our `llmsfull`) and layouts that resolve links as the HTML does | Accepted | Agents that browse read Markdown best, and the llms.txt convention is where they look; one version's pages, as `anetos docs` gives offline. No third-party module: the theme has the formats, and our link rules (sourcePath, moved pages, GitHub at the ref) must apply |
| D327 | `go tool anetos mcp`: an MCP server (stdio, the official Go SDK `github.com/modelcontextprotocol/go-sdk` in the `cli` module only) with read-and-check tools (`docs_list`, `docs_read`, `docs_search`, `model_list`, `app_about`, `route_list`, `db_schema`, `migrate_status`, `command_list`, `check`, `doctor`); no generators and no row data; one `check` at a time. The project is `--dir`'s or the working directory's (`go tool` must start in the project anyway, so no MCP roots). `agent:install` (and `anetos new`) add an `anetos` entry to `.mcp.json` (Claude Code, Copilot CLI), `.vscode/mcp.json` (VS Code, `servers`, `type: stdio`, `cwd: ${workspaceFolder}`), `.cursor/mcp.json` (`go -C ${workspaceFolder} tool anetos mcp`), `.gemini/settings.json` (a 15-minute timeout) and `.codex/config.toml` (`[mcp_servers.anetos]`, longer startup and tool timeouts), when the file has none, keeping everything else; `--agent` removes the tool's entry (`go … tool anetos mcp`) from the others'; `InstalledAgents` tells codex, copilot, cursor and gemini apart by these entries | Accepted | User's choices (2026-10-24, `v05-security-and-agents.md` §9): read and check only, the official SDK, the files written by default. Every tool is also a shell command (AGENTS.md teaches those), so the server is a convenience, not a dependency. `go tool` runs the project's version, as `anetos docs` does. The SDK follows the protocol's revisions and stays out of the core module. An existing `anetos` entry is never rewritten (the developer may have added an env or a directory; it may be theirs), and a TOML file is edited by lines without a parser in the module: any other form of the server's definition leaves the file as it is, never a second definition. Review73 |
| D328 | `security:check` (every app, from the core; the tool's builds the app and runs it): the doctor's checks run, and their findings with a `Rule` (or every finding of a `Check` with `Security`, as `check.<name>`) are kept; then the `SecurityRule`s (ID, `SecurityBasic` or `SecurityAdvanced` level, summary, OWASP category, docs, `Run(ctx, app)`) the features and the app added (`App.AddSecurityRule`; `web.NewServer` adds `route.csrf`, `route.login`, `route.debug`, `route.rate-limit` and, advanced, `route.api-auth`; the core the advanced `setting.log-level`). Routes record the file and line that registered them (`runtime.Callers`: the first frame in the main module, so a module's routes, the admin's `Mount`, point at the app's call; else the first outside web) and `.Public(reason)`; `web.RouteRule` runs a check per route, global middleware first, by middleware name (D325). `security-ignore.yaml` at the root: rule, place (or every place), a required reason, an optional expiry (the end of the day in the app's zone), no other keys; the first matching entry that hasn't expired ignores a finding (an expired one whose finding is reported is a warning, one that ignores nothing a note). Text, JSON, SARIF 2.1.0 (paths from the repository's root, a route at its line, a setting at its line in `.env.example`, an ignore entry at its own; `security-severity`; fingerprints) or Markdown; exit 1 on a problem, `--strict` on a warning | Accepted | User's choices (2026-10-25, `v05-security-and-agents.md` §12): the doctor's security findings included, doctor unchanged; the ignore file at the root; file and line from the runtime's call stack; rules from apps and plugins now. One command answers "is this app set up safely?" in CI, with findings on the lines of a pull request; a rule ID and an OWASP category make findings searchable and comparable with other scanners. The rules read what the booted app knows (settings, the routes and their middleware), so they are exact where a code scanner guesses; HSTS and security headers are on by default, so no rule checks them. A reason in the code (`Public`) beats a list of exceptions elsewhere, as the place a reviewer looks; the ignore file is for the rest, with reasons and expiry so exceptions don't outlive their cause. Unknown keys in the ignore file are refused because a typo (`wher:`) would ignore a whole rule for good; it is read with `go.yaml.in/yaml/v3`, which the core module already requires (i18n's catalogs). Source rules and govulncheck come in the tool (SC1b). Review74 |
| D329 | The tool's `security:check` checks the code and the dependencies (`cli/internal/secscan`), then passes its findings (with its rules' summaries, OWASP categories and docs) to the app's `security:check --findings=FILE`, so one report, one ignore file and one exit status. The code rules are one go/analysis analyzer (run with `go/analysis/checker` on the project's packages, without tests, type-checked) that follows request data intraprocedurally: from `web.Ctx`'s `Param`, `Query`, `Header`, `http.Request`'s client-set fields and methods, and the input of a typed handler (given to `web.H` in the package, or an exported `func(c *web.Ctx, in T) (Out, error)`), through assignments, `+`, conversions and the standard library's string, url, fmt, encoding and io functions (`filepath.Base`, the escapers and `strconv`'s formatting stop it), to the sinks: Anetos's raw SQL APIs and `database/sql` (`source.sql`), `templ.Raw`, `c.HTML`, html/template's types (`source.xss`), redirects not checked with `url.Parse` or `strings.HasPrefix` (`source.redirect`), `exec.Command` (`source.exec`), advanced `os` file functions and `http.ServeFile` (`source.path`) and outgoing requests (`source.ssrf`). Without data flow: `InsecureSkipVerify` (`source.tls`), `math/rand` given to a secret's name (`source.rand`), advanced `web.H` instantiated with a model (`source.mass-assign`), `db.Find`/an unscoped query's `Find` with an ID from the request in a function with no `rbac`, `auth` or policy-named call (`source.owner`), and SQL built from non-constant strings (`source.sql`, warning). Findings in `_templ.go` are placed at the `.templ` line (the code's text, after the line templ last recorded). `source.secret` searches the project's text files (not `.env` and other files of settings, tests, generated code, dependencies) for keys by their form (problem) and random-looking values (entropy ≥ 3.5 bits, letters and digits, no placeholder words) given to secret names (warning), masked. `dependency.vuln` runs `golang.org/x/vuln/scan` (`-format json`, 5 minutes at most): a vulnerable function called is a problem at the main module's frame nearest the vulnerable symbol; a package imported without the call a note at its `go.mod` line (the standard library's: `go`/`toolchain`); a required module only, nothing; a network failure or the time limit, a note; another failure, a warning. `doctor --vuln` uses the same built-in govulncheck. A value checked in the same function against constants (a `switch` with a resetting `default`, `slices.Contains`, a map's `ok`, `!=` chains) stops being the client's; a URL starting with a constant own path or fixed host, or checked for `//` or parsed and its `Host`/`Scheme`/`IsAbs` read, isn't a redirect finding; `*http.Request`s count as the client's only as handlers' parameters and `c.Request()`; `source.owner` counts `rbac`, `auth.Authorize…`/`Allows…`, check-named functions (camel-case words, so `Cancel` isn't `Can`) and comparisons of owner fields as access checks, not getting the current user. A finding's `where` is its function with the package's path in the module (`app/handlers.Posts.Search`) | Accepted | User's choices (2026-10-25, `v05-security-and-agents.md` §14): own analyzers, govulncheck built in, secrets by known formats and entropy, `.templ` checked through the generated code. A framework-aware analyzer knows which values are the client's and which calls are dangerous in Anetos, so basic findings are nearly certain; generic scanners (gosec) know neither and are noisier. Intraprocedural flow keeps it fast and predictable, at the cost of helpers' parameters, which the advanced `built` SQL warning covers. Passing findings to the app keeps the ignore file, the formats and SARIF in one place. `x/tools` was already a `cli` dependency; `x/vuln` is new there (not in the core), and its telemetry counters stay off (the tool doesn't open them). Review75 |
| D330 | `security:check --url=URL` (the tool) checks the running site from outside (`cli/internal/secscan/live.go`): at most 24 requests (`GET`, a TLS 1.0–1.1-only handshake, advanced one `TRACE`), no payloads, a User-Agent naming the tool, 10 seconds each and a minute in all; logged-out pages only, a URL with credentials refused; same-host redirects followed (three at most, `http` to `https` included) and the scan goes on from the page reached; a redirect to another host stops it with the address to scan. A finding's `where` is stable (a header, a cookie, a path, `404 page`), for SARIF fingerprints and the ignore file. Basic: `live.headers` (HSTS on https, `nosniff`, framing protection: warnings; `Referrer-Policy`, a CSP on HTML: notes), `live.cookie`, `live.tls` (a certificate that doesn't verify, or only TLS < 1.2, stops the scan; a handshake offering only TLS 1.0–1.1 that succeeds), `live.https` (plain http, or `http://` not redirecting to https; localhost exempt; a custom port skips the redirect check), `live.exposed` (`/.env`, `/.env.production`, `/.git/config`, `/.git/HEAD`, `/debug/pprof/`, `/debug/vars`, recognized by content), `live.debug` (a Go stack trace in a 404 or a malformed path's page); advanced: `live.cors` (a foreign `Origin` echoed; with credentials a problem), `live.trace`, `live.version`, `live.cert-expiry` (30 days). The host must be `APP_URL`'s (environment, else `.env` read with `config.ParseDotenv`), localhost (`*.localhost`, loopback) or `--allow-host`'s, else a usage error, checked before the build. In a project a site that doesn't answer is a `live.unchecked` warning, the rest of the report kept. In a project the findings join the tool's others; `--live-only` or no project: the tool writes the report itself with the shared report code (`internal/securitycheck`: the ignore file, the four formats, the exit status), so the core's `security:check` and the tool's live-only mode report alike | Accepted | User's choices (2026-10-25, `v05-security-and-agents.md` §16): `--url` on the tool, one report; only `APP_URL`'s host unless allowed, so the tool isn't a scanner of other people's sites; basic and advanced checks; logged-out pages only, so no credential is handled. Content checks keep a site that answers every path (a single-page app) from looking exposed. The report code moved from the core's `security.go` to `internal/securitycheck` (no API change) so the live-only mode, which has no app to run, writes the same reports. Review76 |
| D331 | AX1c-1: `go tool anetos check` gets a sixth step, `security`: `security:check --no-vuln` at the basic level in the project (a problem fails it, its warnings are listed as doctor's are); without a `.env` (and `APP_KEY`), only the code's rules (`secscan.Scan`), reported with the project's ignore file as the app would (the shared report code), its limits saying what wasn't checked. The MCP server gets `security_check` (`level`, `url`, `vuln` off by default; the JSON report, the code's alone without a `.env`; an error result on a problem; read-only), and its `check` tool has the step. rbac's checks are its `Can…`, `Authorize…`, `Has…` and `Require…` (its package path is `anetos.dev/anetos/auth/rbac`, which SC1b's rule had wrong). The agent files get a tenth skill, `anetos-security` (both stacks): running the check, reading a finding, the usual fix per rule, `Public(reason)` and the ignore file only with a reason, never to silence a problem, and the "Secure your app" checklist; `AGENTS.md` names the step, the tool and the command. AX1c-2 (fixes from building Samiul's apps with coding agents) comes after his apps, before M9 | Accepted | User's choices (2026-10-25, `v05-security-and-agents.md` §18): split, a step that fails on problems, a tool of its own, run-read-fix. govulncheck stays out of `check` (network, minutes) and off in the tool unless asked; an agent that calls `check` before calling a change done then can't leave SQL built from request data behind. Review77 |
| D332 | M9b: test coverage is measured across the published modules (`make cover`): each module's tests run with `-coverpkg` over its own packages and those of the Anetos modules it uses, so the drivers' conformance tests count the core's `db`, `db/migrate`, cache, queue and pub/sub code they exercise; `internal/cmd/covermerge` merges the profiles (a block is covered when any test covered it), makes the paths relative to the repository, leaves out the repository's tooling (`internal/cmd`, `cli/internal/cmd`, the release tool's `cli/internal/release`) and the core module's doc examples, and fails when the profiles disagree on a file's blocks or are empty. CI's `coverage` job runs it on pushes to main, with the databases, and uploads to Codecov with GitHub's OIDC token (no secret), failing when the upload fails; Codecov's status is informational and it doesn't comment; the README shows CI, pkg.go.dev and coverage badges | Accepted | awesome-go asks for a Codecov or Coveralls report of 80% or more. Measured per module, the core alone is about 60%: its database code is tested by the drivers, against real servers. Merged, the published code is 87.4% covered (2026-10-25). Codecov was Samiul's choice; with OIDC the repository holds no token. Main only, so pull requests don't wait on a long job that gates nothing; Samiul's answers, 2026-10-25 |
| D333 | Frontends come two ways, both in v0.6 (Samiul, 2026-10-25): the app as an API with a separate frontend, and a frontend tied to the Go app on the Inertia protocol. v0.6 builds the pieces both share and the API mode's framework-agnostic ones, and fully scaffolds the Inertia stacks (`anetos new --stack=vue\|react\|svelte` with `make:auth` and `make:crud` pages); API mode gets one complete example frontend (React) and a guide, and its per-framework scaffolds move to v0.7. The roadmap's earlier V3 text, Inertia stacks "on the API stack's pieces", is superseded: Inertia pages use the web stack's sessions | Accepted | Developers use these frameworks both ways, and each needs Anetos's help in different places. Pages in three frameworks are the expensive part, twice over if both ways are scaffolded (about 8–10 weeks): scaffolding one way and making the other real with server pieces and an example keeps v0.6 at about 5–7 weeks without leaving either way out. Inertia is the established protocol with official clients for all three; one of our own would be reinventing it |
| D334 | A separate SPA in the browser logs in with an HttpOnly session cookie and CSRF by cookie and header when its origin is listed as first-party, with CORS credentials for those origins only; mobile apps, third parties and other domains keep API tokens (v0.4) | Accepted | A token an SPA keeps in JavaScript is readable by any XSS; a cookie it can't read isn't. A cookie only works when the SPA and the API are the same site (Safari and Firefox block cross-site cookies), so tokens stay for the rest |
| D335 | A separate frontend may live in the project (`frontend/`), proxied by its dev server in development and optionally embedded and served by the binary, with a fallback to `index.html` for client-side routes; or in its own repository or on a CDN, with the same pieces | Accepted | Serving it from the binary gives one origin (cookies and CORS stay simple) and one deployable file (principle 8); teams with their own frontend pipeline keep it |
| D336 | TypeScript types are generated in Go (`anetos generate`), from the same schemas as the OpenAPI document: the typed handlers' inputs and results, and Inertia page props; a small typed fetch client; `--check` for CI | Accepted | One generator for both ways, no Node on Anetos's side, and the types come from the code as the OpenAPI document does (principle 3). An npm generator would cover API responses only, not Inertia props |
| D337 | The frontend stacks require Node (20 or later) and use npm, which `anetos new` runs; `anetos dev` and `anetos build` respect an existing frontend's lockfile (pnpm, yarn, bun); the web and API stacks stay Node-free | Accepted | Vite, Vue's and Svelte's compilers and Inertia's clients are npm packages; one package manager keeps the generated projects and CI to one install path. Projects that don't use these stacks keep the one-command, Node-free start |
| D338 | DR1 removes what v0.5 deprecated: 81 identifiers of the core, `admin`, the drivers and postmark, gemini's `Options.Config` and storagetest's `Features.SignedURLs`; and the tool's support for projects made before v0.5 (writing `views/ui` into a web project without one, `views/ui/kit.json`, the generated files' header before v0.5, `ForApp` calls in a project's code). The upgrade path: `go fix ./...` on v0.5 (it inlines only while the shims exist), then the guide's list of what it can't rewrite; no rewrite tool of our own. The mechanisms for future renames stay: the `was` tag, `cmd.Command.Former`, doctor's settings check | Accepted | Samiul's choices (2026-10-25). D309 keeps a deprecated name one minor; v0.1–v0.4 were never public and are retracted, so no user has a project without `views/ui`; the compiler names every leftover name, which makes a rewrite tool code to keep for one upgrade |
| D339 | A setting's former name that is no longer read (`was:"OLD,removed"`) stops the app when it is set and the new name isn't (`*config.RenamedError`, naming the new key); with both set, the new one is used and doctor says to remove the former. The 13 settings renamed in v0.5 get this in v0.6, kept until v1.0 | Accepted | Samiul's choice (2026-10-25). Silently ignored, `DB_CONNECTION=postgres` would boot the app on an empty SQLite file, and `MIGRATE_ON_RUN` would stop migrating; an error naming the new key costs one rename |
| D340 | The names before v0.5 of the app's commands (`routes:list`, `plugins:list`, `plugins:env`, `lang:check`) and the tool's (`lang:add`, `add lang`, `make:admin:resource`), `schedule:run <task>`, the process types `http`, `workers` and `listeners`, the validation rule `unique_live`, and the interface methods a type of the app implements (a plugin's `Listen`, a backend's `SignedURL`) are refused with an error naming the new one, kept until v1.0; a user's `CommunicationLocale`, which has no caller to refuse, logs an error once | Accepted | Samiul's choice (2026-10-25). A deploy file or cron line naming an old command fails loudly with the fix, rather than as an unknown name; a method no longer called would otherwise change behavior silently |
| D341 | `view/vite` in the core: `vite.New(app, files)` reads the build's manifest (`public/build/manifest.json`, named so because `//go:embed` leaves out Vite's default dot folder) at startup and joins the app's contexts; `vite.Tags(entries...)` writes, from the build, the entries' stylesheets and those of their imports, their module scripts and `modulepreload` links for their imports, as Vite's backend integration guide describes; `vite.Handler()` serves the build under `/build/`, hashed files cached for a year; `vite.URL` for a built file | Accepted | The tags are computed from data read once, so nothing per request but writing them (principle 4); no dependency in the core; the handler reaches the Vite through the request's context, so `routes.Register` keeps its signature. Vite's own guide is the algorithm, so behavior follows Vite's releases |
| D342 | The frontend lives in `frontend/` (package.json, vite.config, src/, node_modules) and builds into `public/build/`, embedded by the web root's existing `//go:embed` (the build names no file with a leading `_` or `.`, which it would leave out); `frontend/go.mod` keeps the go command out of `node_modules`; in an API project, `frontend/` is the separate app's (D335), which the tool leaves to SP2 | Accepted | Samiul's choice (2026-10-26): the name D335 uses for a separate SPA; Node's files stay out of the Go root; some npm packages ship Go files, which `go build ./...` and `go vet ./...` would otherwise compile |
| D343 | In development the pages load Vite's modules through `anetos dev`'s proxy: Vite on a free port, `/build/` forwarded to it (the hot reload's WebSocket too), `VITE_DEV_URL=/build/` for the app | Accepted | Samiul's choice (2026-10-26): one origin, so no CORS, no Vite address in the page, cookies as in production; Vite on 127.0.0.1 by flag, since `localhost` may be `::1`; without `anetos dev`, `VITE_DEV_URL` set to Vite's own address works with `server.origin` set in `vite.config` |
| D344 | `VITE_DEV_URL` and a missing manifest stop the app where it's deployed (production, staging); elsewhere a missing manifest renders an HTML comment, and doctor warns in development | Accepted | A deployed page must not load scripts from a development server or none at all, and failing at startup says so at once; tests and CI shouldn't need Node to run the Go tests |
| D345 | `anetos new --vite[=ts\|js]` and `anetos vite:install [--js]` write the frontend and wire the app with one function (`scaffold.AddVite`), leaving a file it can't patch safely to the developer with what to add; npm installs the packages (Node.js 20.19 or 22.12 or later, Vite 8's minimum); `anetos build` builds the frontend first (`--no-frontend` for the Dockerfile's Node stage), and `anetos check` has a `frontend` step; CI's latest Go cli part runs the end-to-end test with Node (the frontend job since D380) (`ANETOS_TEST_NODE=1`) | Accepted | Samiul's choices (2026-10-26): both ways in, and the language a flag (TypeScript by default, which TS1's generated types will need); one function keeps `new` and `install` identical. Node only where a frontend is, as D337 decided |
| D346 | Inertia's pages are typed: `inertia.NewPage[P](component)`, declared once at package level, reads the props struct's fields into a plan; special props are `inertia.Prop[T]` fields; `inertia.Render` with `inertia.Props` is the untyped escape hatch. The package is `web/inertia`, in the core | Accepted | Samiul's choice (2026-10-26): a struct per page lets TS1 generate the frontend's types from Go (D336), and the plan keeps type inspection at startup (principle 4). Panicking in `NewPage` is for a mistake in the program, as a duplicate route name is |
| D347 | V2 covers the roadmap's protocol pieces and v3's core additions: always and once props, prepend and deep merge with `matchOn`, rescued deferred props, flash data, history encryption and clearing, fragment redirects; server-side rendering, infinite scroll and Precognition are left for later | Accepted | Samiul's choice (2026-10-26): what Inertia's clients rely on for ordinary pages, without the pieces that need a Node server (SSR) or new server features (Precognition's validation-only requests, pagination cursors) |
| D348 | `web.WithXSRFCookie()` gives scripts the session's masked CSRF token in an `XSRF-TOKEN` cookie (the session cookie's attributes, not HttpOnly, set when the request's doesn't verify), and `web.CSRF` accepts `X-XSRF-TOKEN` | Accepted | Samiul's choice (2026-10-26): Inertia's client, Axios and Angular use these names without setup; SP1's SPA login reuses them. The token is the one forms already carry, masked per response |
| D349 | An error page component that is also a `web.Responder` responds itself with the error's status; `inertia.ErrorPages(component)` renders the frontend's error component through Inertia | Accepted | Samiul's choice (2026-10-26): Inertia's client shows a non-Inertia response in a dialog; an error page in the page is what visitors should see. The router's other error behavior (JSON clients, the redirect back, debug pages) stays |
| D350 | The asset version is the Vite build's manifest hash by default; a GET visit with another one gets 409 after the session is reflashed; what a request leaves for the next page (flash data, the error bag, history flags) is kept in the session's flash and read by the middleware before the handler | Accepted | The build changes exactly when the assets do; reflashing keeps messages across the reload the 409 causes; reading before the handler separates the previous request's data from this one's |
| D351 | Tests of Inertia apps run in Go: `anetostest`'s `AsInertia`, `AssertInertia`, `AssertInertiaProp`, `InertiaPage`; `examples/inertia` (React) runs its Go tests without Node and was checked with the real client; frontend modules' `go.mod` files are left out of the repository's module loops | Accepted | The protocol is tested where the handlers are; the real client is the check that the protocol is right: done by hand for V2, and V3's generated stacks are to be built in CI |
| D352 | TypeScript types are generated at run time by the app's `types` command (`web/typescript`), from the JSON Schemas of the OpenAPI document, moved to `internal/jsonschema`; they go to `frontend/src/types/api.ts` and `pages.ts` (`Config.Dir`), committed, with `--check` and `typescript.Check` for tests | Accepted | Samiul's choices (2026-10-26): the types come from the same schemas as the document, so a Go type has one shape in both (D336); a command beside `openapi`'s needs no database; two files keep the API's types apart from the pages' |
| D353 | The Inertia pages are listed in setup (`inertia.WithPages`); in development and tests, once the app lists pages, rendering a typed page it doesn't list is an error | Accepted | Samiul's choice (2026-10-26): explicit (principle 2), and one generator for the API and the pages; reading the code for `NewPage` calls would need a second Go-to-TypeScript mapping. The check makes a forgotten page fail at once, not leave it untyped |
| D354 | The client is a function per route under `Config.Prefix`, grouped by the route name's dots (`api.posts.show({ id })`), taking one object, resolving to the result and rejecting with `ApiError` (the problem details); it sends cookies (`same-origin`), the `XSRF-TOKEN` cookie as `X-XSRF-TOKEN`, or a bearer token | Accepted | Samiul's choice (2026-10-26): call sites read as the route names do, and errors carry what the server said; SP1's cookie login and v0.4's tokens both work without setup |
| D355 | `go tool anetos generate` runs `go run . types` (with `--check` too) and `anetos dev` runs the built app's `types` after each build, when the app's `main` package calls `typescript.Register`; a failure in dev is logged, not fatal | Accepted | Samiul's choice (2026-10-26): the frontend's types follow the Go code as it is edited; detecting the call is how `make:crud` finds `openapi.Register`; a stale type shouldn't stop the app |
| D356 | `pages.ts` writes props as `type` aliases (not interfaces: `usePage<T>` needs an index signature), a `Prop[T]` field as optional, and augments `@inertiajs/core`'s `InertiaConfig.sharedPageProps`; `inertia`'s props plan uses `internal/jsonfield`, the rules the types use | Accepted | Checked against Inertia's React types under `tsc --strict`; a deferred or optional prop is absent on the first visit, which the type must allow; one set of JSON rules for what is sent and what is typed |
| D357 | `APP_PROCESS_TYPES` lists the process types `run` starts when it has no `--only` (which wins); empty runs every component | Accepted | Samiul's choice (2026-10-26). Platforms set a process's role more easily in its environment than in its command: gcloud splits `--args` on commas (`--only=worker,scheduler` needs its escape syntax), DigitalOcean's run command replaces the image's entrypoint and isn't documented to run without a shell (the image has none), and every platform's config otherwise repeats the binary's path. The flag stays for servers and for overriding |
| D358 | `HTTP_CLIENT_IP_HEADER` names a header a platform's proxy sets to the client's IP (`do-connecting-ip`, `Fly-Client-IP`); `web.ClientIPHeader` reads it instead of `X-Forwarded-For`, on connections from `HTTP_TRUSTED_PROXIES`, or from every connection when that's empty (a `doctor` note says the app must then be reachable only through the proxy). A header sent twice or not an address leaves the peer's. `X-Forwarded-For` as the header is refused | Accepted | Samiul's choice (2026-10-26). DigitalOcean App Platform's `X-Forwarded-For` holds its ingress's address, the client's being in `do-connecting-ip` (its docs), and Fly.io's ends with the app's own address: with forwarding headers only, every visitor had one IP there, so per-IP rate limits, the audit log and `ADMIN_ALLOW_IPS` saw the platform. Reading from every peer when none are listed fits platforms whose proxy's address isn't documented and that are the only way in |
| D359 | `DB_TLS_CA` takes the CAs' PEM text as well as a file's path: text starting with `-----BEGIN` (after spaces) is the certificates, `\n` written as two characters being a line break; `db.Config.TLSCAPEM` and `TLSCAInline` serve the drivers, and `String` prints "(PEM text)" | Accepted | Samiul's choice (2026-10-26). DigitalOcean's managed PostgreSQL is signed by the cluster's own CA, which App Platform gives as text (`${db.CA_CERT}`), and the image has no shell to write it to a file: without this, the connection could only be unverified (`sslmode=require`) or the image tied to one cluster. Checked against a PostgreSQL with TLS: the text and its escaped form connect, another CA's text is refused |
| D360 | On DigitalOcean App Platform, the guide migrates at start (`DB_MIGRATE_ON_START=true` for the web and the worker) instead of in a pre-deploy job | Accepted | A pre-deploy job needs a run command, which replaces the image's entrypoint and may run through a shell the image doesn't have (undocumented); the migrations' lock (an advisory lock on PostgreSQL) makes instances starting together wait for one run, and an instance isn't ready before it has migrated, so a failed migration fails the deploy with the old version serving. D255's "several instances keep a release step" stands where a platform has one |
| D361 | `HTTP_SPA_ORIGINS` lists the first-party SPAs' origins; a request is theirs when its `Origin`, or without one its `Referer`'s origin, is listed, or the browser marks it same-origin (`Sec-Fetch-Site`) on a listed host, unless it carries an API token (`web.FirstPartyOrigins`, `web.IsFirstParty`); those origins get CORS with credentials and `X-XSRF-TOKEN`, and pass `web.CSRF`'s cross-origin check | Accepted | Samiul's choices (2026-10-27): listed origins, in web's settings beside `HTTP_CORS_*`, since one list decides CORS and which requests are first-party. Browsers set `Origin`, so a page elsewhere can't claim it; a program that does gets the SPA's session and CSRF checks, not a token's access. `Referer` covers same-origin GETs, which carry no `Origin`, and `Sec-Fetch-Site` those under a no-referrer policy. A request with a token stays a token's (review85: an SPA, a server rendering pages or an app that kept tokens from a listed origin would otherwise have been switched to sessions and CSRF). Credentials stay off for other CORS origins, as D334 asked |
| D362 | `web.FirstParty(mws...)` runs middleware for first-party requests only: an API group takes the session middleware and `web.CSRF(web.WithXSRFCookie())` that way, before `TokenMiddleware`, which already takes a session's user | Accepted | Token clients keep what v0.4 gave them (no cookies, no CSRF), and nothing in `auth` changes: the session machinery of the pages serves the SPA |
| D363 | The SPA uses the token clients' endpoints, answered with its session: registration logs in, `POST /login` is `Auth.Attempt` (a two-factor login waits in the session), `POST /login/two-factor` takes the code alone (`challenge` no longer required), `POST /logout` ends the session; the answer is the user, never a token | Accepted | Samiul's choice (2026-10-27): one set of endpoints for the docs and the TypeScript client. The two-factor step reuses the pages' session-held pending login rather than a challenge the SPA would keep in JavaScript |
| D364 | `make:auth` in an API project always writes the SPA's wiring (`session.New`, cookie sessions by default), inert while `HTTP_SPA_ORIGINS` is empty | Accepted | Samiul's choice (2026-10-27): no flag to remember; cookie sessions need no table, and an empty setting changes nothing for token clients |
| D365 | An API project's SPA is embedded in the binary and served at `/` by `vite.SPA`, the router's `Fallback`: a file of the build, `index.html` for `/` and for a browser's other paths (`Accept: text/html`), the app's 404 for the rest and for `vite.Except`'s prefixes (`/api/`) | Accepted | Samiul's choice (2026-10-27): one binary and one origin, so no CORS, no `SESSION_DOMAIN` and one deploy. Answering by `Accept` keeps a client's mistyped JSON request a JSON 404 rather than an HTML page; `Except` keeps the API's paths the API's, from a browser too (a 404 there is the API's, not the SPA's page) |
| D366 | `Router.Fallback(h)`: one handler, the whole router's, for the requests no route or `Static` file takes, before the 404 (405 still wins); global middleware only | Accepted | A catch-all route (`/{path...}`) clashes with the router's own `/` catch-all and would take other methods' 405s; the fallback sits where the 404 did. Route and group middleware belong to routes; one fallback keeps "which handler answers" a single answer |
| D367 | Without `public/spa/index.html`, `vite.SPA` fails where the app is deployed and answers a page saying to build the frontend elsewhere; deployed, `doctor` warns unless `HTTP_SPA_ORIGINS` lists `APP_URL`'s origin | Accepted | Tests and `go run .` must work without Node (D345), but a production binary without its SPA is a broken release. The SPA the app serves is at `APP_URL`; unlisted, its login would answer a token (D361) |
| D368 | In development, the SPA is Vite's address (`localhost:5173`, `strictPort`), which forwards `/api` to the app; `anetos dev` runs Vite as `vite.config` says and proxies nothing to it | Accepted | Samiul's choice (2026-10-27): Vite's own server gives the SPA hot reload with no proxy of ours in between, and the page and the API are one origin as in production. A fixed port lets `HTTP_SPA_ORIGINS` and `AUTH_CLIENT_URL` name it |
| D369 | `vite:install` in an API project (and `anetos new --stack=api --vite`) writes a plain TypeScript or JavaScript SPA (a login page with `make:auth`'s routes), its serving and its settings; the tool treats an API project's `frontend/` as the SPA only when the main package calls `vite.SPA` | Accepted | Samiul's choice (2026-10-27): a working, framework-free start; React, Vue and Svelte scaffolds are v0.7's (D333). A `frontend/` without `vite.SPA` may be an app of its own (V1's rule), which the tool still leaves alone |
| D370 | `anetos new --stack=react\|vue\|svelte`: the web stack's Go side with Inertia in place of templ pages (a root view, `inertia.New`, `inertia.Middleware` and the XSRF cookie on the page groups, the frontend's error page), `frontend/` with the framework's pages and components; TypeScript only, the starter theme only, no SSR; delivered as V3a (React), V3b (Vue), V3c (Svelte) | Accepted | Samiul's choices (2026-10-27): one language (the pages are typed from TS1's `pages.ts`), one look (every kit would multiply the pages by three per framework), three reviewed commits. SSR would need a Node server beside the binary |
| D371 | Pages are declared beside their handlers with `page[P](component)`, which adds them to `handlers.Pages` for `inertia.WithPages`; the generated handlers are the web stack's, with renders as pages | Accepted | Generators add pages without touching `main.go`; one handler template for both stacks keeps the logic (validation, redirects, flashes, rate limits) in one place |
| D372 | `handlers.Shared`: the app's name, the session's `status` flash (`notice`; review88: a page prop of a shared prop's name replaces it, and the error page has `status`, as the settings page had `locale`, now `localePreference`), the user (`currentUser`, which `make:auth` patches), the locale and direction, and the page text as a once prop | Accepted | The layout needs them on every page; the handlers' flashes stay the session's, so the web and Inertia stacks share them |
| D373 | The pages' strings are the app's catalog entries, with the web stack's keys; `i18n.Messages(ctx, prefix)` sends a locale's (all of the app's for "") to the frontend, whose `t()` fills placeholders and plurals | Accepted | Samiul's choice (2026-10-27): one translation workflow for both stacks (`locales/*.yaml`, `locale:check`), no frontend i18n library to pick; the same keys let `make:auth` and `make:crud` write one catalog for both stacks. A `ui.` namespace was dropped for that: the server's keys (errors, emails) ride along, a few kilobytes once per visit |
| D374 | `typescript.Config.Routes` writes `routes.ts`: `route(name, params, query)` over the named routes, typed | Accepted | Samiul's choice (2026-10-27): a renamed route or a missing parameter fails the type check, where a path in a component would fail in production |
| D375 | `make:auth` and `make:crud` write Inertia pages in a project whose `frontend/package.json` has an Inertia adapter (`@inertiajs/react`, `-vue3`, `-svelte`) and whose `app/handlers/pages.go` declares `page` | Accepted | The project's own files say what it is, as `IsAPI` reads the routes; no record file to keep. The second file (review87) keeps a web project with Inertia added by hand, which has none of the stack's files, on the web stack's generators |
| D376 | CI builds a generated project of each Inertia stack (with `make:auth` and `make:crud`): npm install, type check, `vite build`, Go tests; browser tests are run by hand before each commit | Accepted | Samiul's choice (2026-10-27): templates of three frameworks break silently without a build; a browser in CI costs minutes on every run |
| D377 | The vue stack's frontend has TypeScript 6 (`~6.0.3`) and `vue-tsc`, whose `npm run build` type-checks the `.vue` files, templates included | Accepted | Samiul's choice (2026-10-28): `vue-tsc` 3.3 needs TypeScript's JavaScript API, which TypeScript 7 (the react stack's) doesn't have (it fails to start); checking only the `.ts` files would leave the pages' routes and props unchecked, which D374 promises |
| D378 | A Vue page declares its own props with their named type from `pages.ts` (`defineProps<TasksIndexProps>()`) and reads the shared props with `usePage()` | Accepted | Vue's compiler can't resolve `PageProps<C>`'s indexed type into runtime props (the build fails); Inertia's Vue adapter turns off attribute fallthrough for pages, so the props a page doesn't declare don't land on its root element |
| D379 | The svelte stack: Svelte 5 with TypeScript 6 and `svelte-check` (as D377); a page's title by a `Title` component (`<svelte:head>`), and `route()` from `src/routes.ts`, which sets the prefix from the page's `routePrefix` at each call; the links that stay mounted across visits (the layout's, `NavLink`, `LinkButton`, `Pagination`) are keyed by their href | Accepted | Svelte updates the parts of the markup whose state changed, not the whole page: a link's `route()` has to read the reactive prop to follow a change of locale (React's and Vue's pages render again with the page). Inertia's Svelte client has no `Head`, and its `Link` keeps the href an `<a>` was made with for the visit (review89: after a change of locale, the header's links went to the old locale's pages) |
| D380 | The cli tests that build frontends with Node (`--vite`, an API project's SPA, the three Inertia stacks) run in a CI job of their own, `test (latest Go, frontend)`, without the race detector (`make test-frontend`); the required checks wait for it | Accepted | Samiul's choice (2026-10-28): with two stacks the latest-Go cli part took 14 of its 15 minutes; a third would pass it. The race detector adds nothing to npm installs and builds |
| D381 | `inertia.Middleware` answers a GET visit of Inertia's client (not a prefetch) whose handler starts a 2xx response that isn't Inertia's (no `X-Inertia` header) and is HTML (its `Content-Type`, or what net/http would sniff when it has none) with 409 and `X-Inertia-Location` (the URL as the browser asked for it, `r.RequestURI`, so a locale's prefix stays; the old asset version's reload too), dropping the body and keeping the session's flashed data, as for an old asset version; other methods, statuses, content types and prefetches are left as they are, and so are routes outside the middleware's group (the admin's) | Accepted | Trying the move of a web project to the react stack (V4): the copied layout's `Link`s to templ pages not moved yet, the account menu's included, opened the client's error dialog with the HTML. Samiul's choice (2026-10-28) over a guide asking to rewrite those links: a page by page move needs no link edits. The handler runs twice for such a link, once for nothing (what it takes from the session other than flashed data is gone for the second run); errors keep their status, so a templ error page during the move should be `inertia.ErrorPages`' |
| D382 | CI's frontend job also runs `TestNewProjectInertiaServerDatabases` (a react project with `make:auth` and `make:crud`, its tests on PostgreSQL and MySQL, in the databases of `ANETOS_TEST_STACK_POSTGRES_URL` and `ANETOS_TEST_STACK_MYSQL_URL`, the job's own servers, emptied first with `migrate:fresh`; variables of their own, so the drivers' test databases are never emptied), and `make test-frontend` builds and type-checks `examples/inertia`'s and `examples/spa`'s frontends (`npm ci`, `npm run build`) and runs those examples' tests with the build in place | Accepted | V4's audit (2026-10-28): the exit criteria's "on SQLite, PostgreSQL and MySQL" and "share TypeScript types … served from one binary" had no evidence in CI for the Inertia stacks and the examples' frontends. Samiul's choice: both. One stack stands for three, whose Go code is the same; the frontend job has Node already |
| D383 | `db`: `Column.ContainsFold` and `StartsWithFold`, `LOWER(col) LIKE LOWER(?) ESCAPE '!'` with the text taken literally; `Contains` and `StartsWith` keep following the database | Accepted | A docs-only reader's search box (the guides' `Contains`, which the reference called "for search boxes") matched in any case on SQLite and MySQL and not on PostgreSQL. Samiul's choice (2026-10-28) over changing `Contains`, which would silently change existing PostgreSQL apps' results. `LOWER` on both sides is portable (no `ILIKE`); SQLite lowers ASCII letters only, and an index on the column isn't used, both documented |
| D384 | `anetos check`'s generate step and `anetos build` (when it builds the frontend) run the app's types command (`go run . types`) when the app calls `typescript.Register`, as `anetos dev` does after each build; without a `.env` or `APP_KEY`, a note | Accepted | A docs-only reader renamed a Go field and `check` passed: the frontend type-checked against the old `api.ts`, and a build could ship an SPA compiled against types the API no longer matched. The docs said `check` and `build` keep them in step; now they do |
| D385 | v0.7 finishes the frontend work (Samiul, 2026-12-08): SPA scaffolds for API projects (`--frontend=react\|vue\|svelte`, D333's second half), CSS kits for the frontend stacks, and v0.6's readers' leftovers (a fixed Vite port, a warning for a page prop taking a shared prop's name, a locale switcher written by the stacks); organizations (#31) come after it, discussed first | Accepted | v0.6 left API projects with one example SPA and refused every kit but the starter theme in the frontend stacks "until v0.7". Samiul's own project hasn't chosen a stack, so organizations must work in all of them, which is easier once every stack is complete |
| D386 | The SPAs reuse their framework's Inertia components (`components/ui`) and call the API through the generated client (TS1) with no query library; React's SPA routes with React Router, Vue's with Vue Router, Svelte's on SvelteKit in SPA mode (`ssr = false`, adapter-static with a fallback page, its build set for `//go:embed` and `vite.SPA`) | Accepted | Samiul's choice for Svelte (2026-12-08): SvelteKit is Svelte's official routing; the routers without it are small community packages, one marked not production-ready. Sharing the components keeps a page alike both ways and lets one kit style both; a query library is the app's choice, not the scaffold's |
| D387 | The frontend stacks and their SPAs get all six kits of the web stack (`anetos`, `none`, `pico`, `bootstrap`, `bulma`, `tailwind`), their CSS from npm through Vite, pinned in `package.json` (Tailwind through `@tailwindcss/vite`); the web stack keeps its vendored files (D298) and Tailwind's standalone CLI (D301) | Accepted | Samiul's choices (2026-12-08). Parity with the web stack is what v0.6's refusal promised. These stacks already need Node and npm (D337), so the packages come the way their developers expect and Dependabot updates them; the vendoring kept the web stack Node-free, which doesn't apply here |
| D388 | `anetos dev` keeps running Vite on a free port behind its `/build/` proxy (D343); the stack guides' sentence saying the pages load from Vite's port is corrected, and the Vite guide says how to run Vite yourself | Accepted | Samiul's choice (2026-12-08, L1): v0.6's readers asked for a fixed port, but what they ran into isn't recorded, and under `anetos dev` the browser never sees Vite's port (the page, its modules and the hot reload go through the app's address). A fixed port would collide between two projects and change nothing anyone sees; the misleading sentence was the likely cause |
| D389 | In development and tests, `inertia.New` logs a warning for each listed page's plain prop named as a field of a `WithShared` struct; shared props given as `inertia.Props` are checked when a page renders; each page and prop is warned of once. A page's `inertia.Prop` field isn't warned of: it is the way to override a shared prop on purpose (unset, it keeps the shared value). Nothing fails | Accepted | Samiul's choice (2026-12-08, L1): a reader's page prop hid the shared `user` with no sign. The listed pages' and shared props' types are known at startup, so the warning comes before the page is opened; failing would contradict the documented rule that a page's prop wins |
| D390 | Every page stack writes a language switcher in its layout's footer: the web stack's `views/ui` has `LanguageSwitcher(label)` in each kit's markup and `LocaleLinks(ctx)` in `ui.go`, the react, svelte and vue stacks a `languages` shared prop and its links in the layout; the links are the current page in each other supported locale (`APP_LOCALES`, by default every locale with a catalog; `web.LocaleURL`, named by `i18n.LanguageName`), plain `<a>` links in the Inertia layouts (a whole page load: with the subdomain strategy the URL is another origin's, which Inertia's client can't visit), and nothing shows while the app has one locale. The label is the app catalog's `nav.languages` | Accepted | Samiul's choice (2026-12-08, L1: all four stacks). The footer fits every kit without a header menu of each framework's; hiding it with one locale keeps a new app's look unchanged. Listing the other languages only keeps the frontends' markup free of a filter; the Inertia layouts' classes are the starter theme's until K5 |
| D391 | `--frontend=react\|vue\|svelte` on `anetos new --stack=api` and on `vite:install` in an existing API project writes a framework SPA; `--vite` keeps the plain one; both refuse web and Inertia projects and each other | Accepted | Samiul's choice (2026-12-08): the roadmap's and D333's name, and a project that started as an API can add its SPA later; one flag per kind of frontend keeps `--vite` meaning bundling in a web project |
| D392 | The React SPA: React Router, `routes.tsx` as the table generators add to, an `AuthProvider` from `/me` with `RequireUser`/`GuestOnly`, a form helper for 422 errors, the React stack's components with React Router's `Link`, the starter theme, the generated client | Accepted | What `examples/spa` showed works, made generator-friendly: one route table and one layout for `make:auth` and `make:crud` to patch, and the components shared with the Inertia stack so K5's kits style both |
| D393 | The SPA's text comes from the app's catalogs, written into the frontend by `types` (`typescript.Config.Messages`: `messages/<locale>.json` and `messages.ts`); its locale is the footer's choice (`localStorage`), the browser's, or the default, sent as `Accept-Language` | Accepted | Samiul's choice (2026-12-08): one source of text for every stack, no request for it, an SPA on a CDN works too; the locale cookie is HttpOnly (the SPA can't share it), and an API project sets no cookie or session locale, so `Accept-Language` decides the API's |
| D394 | `make:auth` in a framework SPA writes login (with the two-factor step), registration, forgot and reset password, email verification and an account page (password, two-factor setup and recovery codes); no tokens page | Accepted | Samiul's choice (2026-12-08): every endpoint a browser user needs; tokens are for other clients (mobile apps, scripts) |
| D395 | `make:crud` in a framework SPA writes list (pages, sorting), show, form (create and edit) and delete pages on the generated client, with their routes, nav link and catalog keys | Accepted | The Inertia stacks' set (D375), on the JSON endpoints `make:crud` already writes for an API project |
| D396 | A framework SPA is tested by CI's frontend job building a generated project with `make:auth` and `make:crud` (type check, Vite build, the binary, the Go tests); projects get no JavaScript test runner | Accepted | Samiul's choice (2026-12-08), as the Inertia stacks: the API's behavior is tested in Go; a runner would add packages and time to every project |
| D397 | SP3 builds React; Vue (SP4a) and Svelte on SvelteKit (SP4b) follow the same design with their routers | Accepted | One framework's design settled and reviewed before it's repeated, as V3a–c did |
| D398 | The Vue SPA: Vue Router 5 with one route table (`router.ts`, `createWebHistory`; pages imported, not loaded lazily), `App.vue` as the root, `Layout.vue` as the parent route, the language as module state in `i18n.ts` (`useT`, `useI18n`, `useFormat`; no vue-i18n), a `Form` component with a scoped slot (`errors`, `processing`), the Vue stack's `components/ui/` with `RouterLink` in `LinkButton` and `Pagination` and without `PostButton`; checked by `vue-tsc` on TypeScript 6 | Accepted | Samiul's choices (2026-12-08): one file the generators can edit reliably, as React's `routes.tsx`, and the catalogs' `t()` with no extra package; module state fits an SPA (one app per page, no server rendering) and needs no provider; the components shared with the Vue stack so K5's kits style both |
| D399 | Vue's account pages are guarded by route `meta` (`user: true` sends a visitor to the login, `guest: true` sends a user to the account) in a `beforeEach` guard (`guardRoutes(router)`, added to `main.ts` by `make:auth`) that waits for the first `GET /api/v1/me`; logging in moves on to the page the guard came from (history state, never the URL) or `/account`; logging out goes home before forgetting the user; `AuthGate` (wrapped around `App.vue`'s view by `make:auth`) shows a failing API with a retry | Accepted | Vue Router's own way (React used wrapper components, its own way); the guard runs before a page shows, so a page never renders without its user; a redirect target from history state can't be set by a link, so no open redirect |
| D400 | A page's message for the next page (logged out, deleted) is a notice in `notice.ts`, shown by the Layout and cleared by the next navigation, in place of React's history state | Accepted | Vue Router's history state isn't reactive, and a failed logout stays on its page (no navigation to carry state); the message isn't shown again on reload |
| D401 | The scaffold keeps each SPA framework's differences in one table (`spaKits`: files, extensions, the generators' route, link and import lines, the markers they find), as `inertiaStacks` does for the stacks (D378); the catalogs (`spa.yaml`, `spa-auth.yaml`, a model's) have the same keys in every framework | Accepted | Svelte (SP4b) adds a row instead of conditions in each generator; the same keys let `anetos-dev/locales` translate the SPAs' text once |
| D402 | The Svelte SPA is SvelteKit 3 in SPA mode: `ssr = false` in `src/routes/+layout.ts`, adapter-static writing `../public/spa` with `index.html` as its fallback page (no page is prerendered, so none takes its name), `appDir: 'app'` and base-36 file hashes (`go:embed` leaves out names starting with `_`, which SvelteKit's `_app` and base-64 hashes can be), its hashed `app/immutable/` cached for a year by `view/vite`'s file serving as `assets/` is (Samiul's choice after review96: a built-in rule, no option), configured in `vite.config.ts` (SvelteKit 3 has no `svelte.config.js`); the app's modules in `src/lib`, imported as `#lib/...` (a subpath import in `package.json`: SvelteKit 3 dropped the `$lib` alias), the types in `src/lib/types` (`typescript.Config.Dir`); the Svelte stack's components with plain `<a>` links; `svelte-check` on TypeScript 6; Node.js 22.17 or later (SvelteKit's) | Accepted | D386's choice, made to fit `vite.SPA` and `//go:embed` unchanged; `src/lib` is where SvelteKit expects shared code, and `#lib` imports it without paths that depend on a page's depth |
| D403 | The Svelte SPA's pages are SvelteKit's folders: `make:auth` and `make:crud` write `+page.svelte` files (with `+page.ts` loads) under `src/routes` and edit only the layout; a page loads its data in `load` on the generated client (an API's 404 or 400 is `error(404)`, other failures `error(status, text)`), which `+error.svelte` shows, NotFound's page too; changing the language runs the loads again (`invalidateAll`) | Accepted | Samiul's choice (2026-12-09): SvelteKit's own way, without a route table to patch; loads finish before a page shows, and SvelteKit drops a superseded navigation's results |
| D404 | The Svelte SPA's accounts are route groups: `src/routes/(user)/+layout.ts` redirects a visitor to the login, `(guest)/+layout.ts` a logged-in user to the account, after asking the API once who is logged in (again after a failure); a page's load that calls the API awaits `parent()` first, so it runs after the check (`make:crud`'s do); the page a visitor was going to is kept in the app's memory (never the URL) until the login, or until they go on to a page outside `(guest)/`; a failing API is an error page; Back or Forward to an entry whose load redirected puts the page's own address in the address bar (a shallow `goto` in the layout's `afterNavigate`: SvelteKit keeps the entry's) | Accepted | Samiul's choice (2026-12-09): a page's place says who may see it, and a new page in a group is guarded without code; a redirect from a link's `load` keeps the visit's push, so Back works; review96 found the parallel loads and the address left by Back |
| D405 | The Svelte SPA's notice is module state: `show(text, to)` keeps it through the navigation it starts, the next one clears it (`afterNavigate`) | Accepted | As Vue's (D400); SvelteKit's history state isn't the place for a message that shouldn't come back on reload |
| D406 | `spaKits` gains Svelte with no route table: its generators add files and the header's lines; the scaffold's SPA is known by the comment at the top of `src/routes/+layout.ts`, as React's and Vue's route tables | Accepted | The table (D401) holds what differs; a kit without a table skips the route patches |
| D407 | The react, vue and svelte stacks and the SPAs take `--css` with the web stack's six kits; the CSS is the kit's npm package, pinned at `scaffold.KitVersions` and imported by the frontend's `theme.css` (the kit's own stylesheet), Tailwind through `@tailwindcss/vite`; `--css` on an API project needs `--frontend` | Accepted | v0.7's plan (decision 5); one import place keeps the entry the same in every kit, so switching never edits it |
| D408 | A framework's components are one template set whose markup the kit chooses when it is written: the kits' classes by role in one Go table read by the three frameworks' templates, `[[if]]` where a kit's structure differs, and the variant and tone functions from one shared TypeScript template | Accepted | Samiul's choice (2026-12-09) over a full set per kit and framework (15 sets): about a third of the template lines, and a fix to a component reaches every kit; the app still gets plain code of one kit |
| D409 | The layouts' markup (header, links, main, footer, language links) moves into components (`Header`, `Nav`, `HeaderLink`, `NavEnd`, `NavItem`, `Main`, `Footer`, `Languages`, `LanguageLink`, `ErrorText`), as the web stack's shell, so no layout, generated page or failure screen has a class of its own | Accepted | A kit restyles what it writes; markup left in a layout would keep the starter theme's look under another kit |
| D410 | No kit scripts in the frontends: Bootstrap's and Bulma's headers open their links on a small screen with the framework's state, closing on a click of a link or button in them; Bootstrap's header sets `data-bs-theme` from `prefers-color-scheme` and follows its changes | Accepted | Samiul's choice (2026-12-09): Bootstrap's bundle manipulates the DOM the framework owns, and its collapse is the only part the kits use |
| D411 | `frontend/css.json` records a frontend's kit (name, version, CLI version, each kit file's SHA-256); `css:use` switches a frontend stack or SPA project with the web stack's rules (refusing changed files without `--force`), editing only the kit's lines of `package.json`'s `devDependencies` (the recorded kit's out; a package in `dependencies` left, not added twice) and the Tailwind plugin's of `vite.config.ts` (in another format than anetos's, said, not changed), then installing the packages; Svelte's `Title` isn't a kit file | Accepted | Samiul's choice (2026-12-09): the same command and safety for every stack; `package.json` and `vite.config.ts` are the app's, so only their kit lines change, and a line that moved is reported |
| D412 | CI checks the kits with a job per framework: its Inertia stack and its SPA, with `make:auth` and `make:crud`, built (type-check and Vite) in each of the six kits, switching with `css:use --force`, which installs each kit's packages; the required `test` checks wait for the three jobs | Accepted | Samiul's choice (2026-12-09): the exit criterion's evidence (each frontend builds with each kit) in three parallel jobs, the frontend job having been near its 15 minutes |
| D413 | The SPAs get a guide per framework ("Build a single-page app in React/Vue/Svelte"), shaped as the stacks' guides; "Build a single-page app" keeps what every SPA shares and the plain Vite SPA | Accepted | Samiul's choice (2026-12-09): a reader of one framework reads one page, as with the stacks; the shared page stops growing by a section per framework |
| D414 | v0.7's exit check is four docs-only readers (a React SPA with Bootstrap, a Vue SPA in two languages with Tailwind CSS, a Svelte SPA with Pico, a v0.6.0 react-stack project upgraded and switched with `css:use`), each on SQLite, PostgreSQL and MySQL with a production binary, and an audit of the API, upgrade guide, CHANGELOG and references | Accepted | Samiul's choice (2026-12-09): one reader per new scaffold, each with another CSS framework, and the upgrade path the K5 review found weakest |
| D415 | CI runs a React SPA project's generated Go tests, with `make:auth` and `make:crud`, on PostgreSQL and MySQL (`TestNewAPIProjectSPAServerDatabases`, in the frontend job) | Accepted | Samiul's choice (2026-12-09): the exit criterion's databases backed by CI, not only by a reader's run (as D382 for the stacks); the SPA's framework doesn't change the Go side, so one is enough |
| D416 | `anetos-dev/locales` translates the SPAs' catalogs (`spa.yaml`, `spa-auth.yaml`) into every locale it has; `locale:add` copies each when the app has its English file, and the module's test checks each folder against the scaffold's English | Accepted | Samiul's choice (2026-12-09) over the SPA-only keys: an app that adds a language gets its whole SPA translated, as `make:auth`'s pages are (D197) |
| D417 | The upgrade guide `upgrade/v0.7.md` covers what an existing project meets: layouts made before K5, `css:use` and `make:auth` on them, generic type names in hyphenated modules, and what's new to opt into | Accepted | Every minor release with a change an existing project notices has its upgrade guide, as the roadmap's versioning rules ask |
| D418 | `make:crud` and `make:auth` give each form field a `label` tag that is a catalog key (`<table>.labels.<field>`, `auth.labels.<field>`), with a `labels:` block of lowercase words in the catalog they write (English: the field's words, initialisms in capitals, "image URL"; the settings' `locale` is "language"); the locales module translates `auth.labels`. An API project's models have no catalog without an SPA, so their inputs get no `label` tag there; fields no form shows (tokens, device names) get none. `validate` resolves a label named by another field's rule (`after:starts_on`) the same way as the field's own | Accepted | Samiul's choice (2026-12-09, R7a) over `validation.attributes`: that block is keyed by the field's key alone, so `title` would have one word in every model; the tag names the model's own entry, and a translator finds it beside the model's other text. The words are lowercase because messages use them mid-sentence ("The title field is required.") |
| D419 | Organizations are the tenant, one level, never nested; resources belong to one org and children follow their resource; access comes from roles granted to users and to the org's teams (groups of its users) on the org or a resource, and is their union; teams are grantees, not levels. Out: nested orgs or folders, deny rules, conditional grants, teams across orgs, resource-owned tokens (later), billing, SSO and SCIM, joining by email domain, a database per tenant | Accepted | Samiul's model (2026-12-09), after Google Cloud's IAM; the backlog's "teams" item and #31 become one feature with two parts (the tenant and groups inside it); teams owned by a user or across orgs would put control of an org's data outside it (transfer, other admins, audits) |
| D420 | A check on a resource walks its chain (`rbac.AuthorizeOn`, `CanOn`, `RequireOn`): the resource gives its scopes (`org:3`, `project:7`), a grant in any allows; grants stay keyed `kind:id`, with no parent table or lookups; `CanIn`/`AuthorizeIn` unchanged | Accepted; its names replaced by D440 | Grants on an org and on a resource must both work, and generated handlers must check the resource's chain from the start, or grants on resources added later do nothing; a partial reversal of D170's "no scope hierarchy", kept to chains the caller gives |
| D421 | Groups are generic rbac: groups, their members and group grants (a table shaped as `rbac_grants`); a user's grants are their own and their groups', read once per operation; an org's teams are groups with the org as tenant | Accepted | Samiul's choice (2026-12-11): an app without orgs can have groups too; existing grant rows are untouched |
| D422 | A role lists the scope kinds it may be granted in; none means anywhere (as before); stored roles get the field by a migration | Accepted | Samiul: "a single list rbac might not work for many things"; one catalog with places keeps one set of checks and leaves existing apps as they are |
| D423 | Grants and groups record their tenant (`tenant`, "" without orgs) | Accepted | Members, the transfer's reset and the purge each need everything in an org in one query, without searching the app's tables for its resources |
| D424 | Global grants stop at an org's edge: inside an org's scopes only its own grants count; site staff enter an org only with a declared permission (`orgs.EnterAny`), each entry audited, and then have their global roles' permissions there | Accepted | Samiul's choice (2026-12-11): otherwise every global administrator sees every customer's data; changes D170's "a global grant applies in every scope" for scopes inside an org |
| D425 | `org_members` (`joined_at`, `invited_by`) is a member's seat: anyone with any access in the org (an org role, a team, a resource) has one, created on the first access and removed with the last; only `orgs` writes members and grants, in one transaction; `doctor` reports disagreements | Accepted | Samiul's choices (2026-12-09): seats, joined dates and an audit row need a table; an exception to D170's "no membership table", for an org's lifecycle (invited, joined, left) |
| D426 | Isolation is automatic and fails closed: a generic model-filter hook in `db` (filters from the context on every query, write and load), with two layers from `orgs`: between orgs (`org_id`) and within an org (a resource visible with a grant on it, own or a team's, or an org-wide role; a child follows its resource); no current org or user is an error; an invisible row is "not found"; inserts take `org_id` from the current org; `Upsert` and unique keys include `org_id`; pivots stay in one org; search and vector chunks are filtered; generated migrations use composite foreign keys `(org_id, x_id)` | Accepted | Samiul's choice (2026-12-09): "better to solve it correctly than to take shortcut"; one missed filter would show one customer's data to another, and helpers or static checks can't prove none is missed; soft deletes already filter this way |
| D427 | `orgs.Owned` adds `org_id`; a resource names its kind (`ScopeKind`); a child tags the column naming its resource (`orgs:"resource"`); children at any depth carry the resource's ID directly | Accepted | The filter stays one condition and one subquery, never a walk up a chain, as `org_id` is carried on every owned row |
| D428 | Inside an org a resource is visible only with a grant on it (own, a team's, or an org-wide role); a resource kind can be marked open: every member sees it, grants still needed to change it | Accepted | Samiul's choice (2026-12-11): strict by default, with an opt-in for resources the whole org should see |
| D429 | Raw SQL (`Raw`, `Exec`, `Join`) on an org-owned table fails `security:check` unless the line gives a reason (`//anetos:unfiltered <reason>`) | Accepted | Samiul's choice (2026-12-11): raw SQL is the one path the filters can't cover; CI catches unmarked uses |
| D430 | Jobs carry the org and the user (an `anetos.Carrier`), the user's grants read again when the job runs; scheduled tasks and commands name the orgs they act on (`orgs.Each`, no visibility limit inside each); every escape hatch is listed by `security:check` | Accepted | Work outside a request has no URL to take the org from; failing closed there makes each exception explicit and reviewable |
| D431 | The current org is in the URL: `ORGS_STRATEGY=path` (default, `/orgs/{slug}/…`, prefix configurable, after the locale prefix) or `subdomain`; the locale's and the org's subdomain strategies together are refused at boot; the session only remembers the last org | Accepted | Samiul's choices (2026-12-09, 2026-12-11): as Google Cloud, configurable by the developer; links and bookmarks work, two tabs can be in two orgs, and the filters never depend on hidden state |
| D432 | An org's slug is permanent and unique across the site (lowercase letters, digits, hyphens, 3–40, a letter first, reserved words refused), held while the org exists (grace period included) and released when it is purged; the display name is editable; only orgs have slugs | Accepted | Samiul's choice (2026-12-11), as a Google Cloud project ID: URLs never break while the org exists |
| D433 | `orgs` declares `org-owner` and `org-admin` (granted only on an org); at least one owner always; owners and admins manage teams; a team can't hold the owner role | Accepted | Samiul's choice (2026-12-09) for teams; ownership stays with named people |
| D434 | Invitations have one target (an org role, a team, a role on a resource); acceptance only at the org's edge (members are added directly); a 32-byte token stored as its SHA-256, single-use, 7 days, rate-limited lookups, `no-referrer`; the app's page (an SPA's route) accepts through the API after log-in; signing up with the invited email verifies it; social log-in needs the provider's verified email to match (a setting allows any user); D173's check at invite and acceptance; creating orgs and inviting need a verified email | Accepted | Samiul accepted Claude's proposals (2026-12-11): acceptance at the edge stops anyone putting anyone into their org; inside it, asking again is friction |
| D435 | Ownership transfer resets the org's access (grants, teams, members, invitations, resource tokens; the data stays): the owner starts it (typing the slug), one other owner approves when there is one, the recipient accepts (verified email; two-factor if the app requires it), the owner confirms again, and after a 24-hour waiting period (settings) a queued job resets; each step re-asks the password, is audited and emailed; the offer expires in 7 days; `BeforeTransfer` can refuse | Accepted | Samiul's choices (2026-12-09): the new owner starts clean; approvals on both sides and a waiting period guard against mistakes and hijacked accounts |
| D436 | Deletion: started like a transfer; a soft delete for a grace period (30 days, a setting), restorable by owners, the org "not found" meanwhile; then a scheduled purge of its rows in every owned table, grants, teams and members, with a hook for the app's cleanup; the audit log stays; the last owner of an org with other members can't delete their account | Accepted | Samiul accepted Claude's proposal (2026-12-11); the owned tables are known from the models' declarations |
| D437 | A personal org per user by default (a setting turns it off): a generated slug (`u-` and random characters), a name from the catalog, not transferable, deleted with the user; no limit on creating orgs by default (a setting and a `BeforeCreate` hook) | Accepted | Samiul's choices (2026-12-09, 2026-12-11): apps can charge for more orgs; a generated slug never shows a username |
| D438 | Orgs have no tokens; a user's API token can be limited to one resource, never above the user's permissions there; tokens owned by a resource (service accounts) later | Accepted | Samiul's choice (2026-12-11): the small step first; resource-owned tokens become another grantee later |
| D439 | Two releases: v0.8 the foundations (rbac, the data-layer filters, `orgs` with invitations, transfer and deletion, resource tokens, checks, `examples/orgs`), v0.9 the generators (`make:orgs` and org-owned `make:crud` in every stack, the admin); `examples/teams` becomes `examples/rbac` | Accepted | Samiul's choice (2026-12-11): the hard parts are used before generated pages copy them into apps; v0.8's API may still change in v0.9, with an upgrade guide |
| D440 | A chain is an ordinary `rbac.Scope` (`rbac.ChainOf(org, project)` is "org:3/project:7"; `Parts`, `Last`; `Kind` and `ID` are the last part's), so every function taking a scope works on chains, and D420's `AuthorizeOn`/`CanOn`/`RequireOn` aren't added; a check passes by a grant in any part (in a tenant's chain, in that tenant); `ScopeOf` escapes "/" and "%" in IDs, and "global" isn't a scope kind | Accepted | One way to check, everywhere: `RequireIn`, `AuthorizeRole`, `Assign` and the rest need no twin; a model gives its chain as a `Scope()` method, written by hand in v0.8 and by the generator in v0.9, without reflection |
| D441 | The registry declares tenant kinds (`DeclareTenant(kind, enter)`) and resource kinds (`DeclareResource(kind, tenant, view)`, `DeclareOpenResource`); a scope naming a resource's kind needs its tenant's scope first, or a grant is refused (`ErrInvalidScope`, 422) and a check fails with an error (500); grants are stored by place (the tenant and the chain's last scope; unique per user, tenant, scope, kind and name, so an ID repeated in two tenants is two grants), and a grant stored with another tenant doesn't count in a chain; grants given before a kind is declared a tenant have none, and count again once the app sets it (the upgrade guide) | Accepted | A check on a bare `project:7` would skip the org's grants, and a grant there would escape `RemoveTenant`; refusing both catches the mistake where it's made |
| D442 | Groups are rbac's (`CreateGroup(tenant, name)`, `AddToGroup`, `RemoveFromGroup`, `AssignGroup`, `GrantGroup`, `SyncGroup`, `UnassignGroup`, `RevokeGroup`, `RenameGroup`, `DeleteGroup`, `GroupsOf`, `GroupMembers`, `GivenToGroup`, `GroupAssignments`): users only, no groups in groups; a name unique in its tenant (case ignored); grants only in its tenant's scopes; a user's grants are their own and their groups' (one more indexed read per operation, two when they are in groups); a change to a group's grants, or its deletion, clears the operation's cache for every user, a change of its members for those users; `AuthorizeGroup` lets change a group's members or roles only someone who could give all it has; a group's name is unique by a lowercased key, so "Café" and "Cafe" are two names on every database | Accepted | Samiul's choice (2026-12-11): no nesting, one level of loading and no cycles; D421's generic groups, so an app without orgs can have them |
| D443 | A resource kind names its view permission; `Grants.Visible(tenant, kind)` answers all (an open kind, or the permission on the tenant, an org-wide role or a global one for staff) or the IDs of the resources whose chain allows it, from the grants already loaded | Accepted | Samiul's choice (2026-12-11) over any grant on the chain: a billing role at org level doesn't reveal projects; the data layer's filter (DF1) uses it |
| D444 | A role's `In` lists the scope kinds it may be given in (`global` for the global scope; none: anywhere); `Assign`, `Sync`, `AssignGroup` and `AuthorizeRole` refuse it elsewhere (`ErrRoleNotAllowed`, 422); stored roles keep it in `rbac_roles.scope_kinds` (NULL: anywhere) | Accepted | D422; an org's role given on a project by mistake would grant org-wide powers there |
| D445 | rbac's second migration adds `rbac_grants.tenant` ("" for existing rows, which keep working), `rbac_roles.scope_kinds` and the groups' three tables; `RemoveTenant` and `RemoveUserIn` act on everything given in a tenant; `UsersWith` counts groups' members and, in a tenant, checks each user as `CanIn` does | Accepted | D423; existing apps upgrade by running their migrations |
| D446 | Row filters are an internal hook, `internal/rowfilter`: a resolver installed on a `*db.DB` gives a model's filter (by type, or by table alone for the validation rules), resolved once and cached with the resolver (replacing it drops the cache); a filter gives conditions (`Cond`: a column's values, or a subquery with arguments), checks and fills rows on insert and update, and names the columns it owns; any error refuses the statement (fail closed); `rowfilter.Unfiltered(ctx)` turns filters off, and apps will get it only as `orgs.Unfiltered(ctx, reason)` (OR1), which logs the reason and `security:check` lists (SC1) | Accepted (Samiul's choices: internal hook, escape hatch with a logged reason) | `db` can't import `orgs`; a public hook is a commitment no app has asked for yet; a missing org must never mean every row |
| D447 | Every statement on a filtered model goes through its filter: reads (queries, `Find`, counts, `Exists`, aggregates, `Pluck`, `Select`, pagination, search, `Similar` and `Hybrid`, whose candidate chunks and keyword matches are chosen among visible rows), bulk updates, deletes and restores (which can't assign the filter's columns, whatever their case), writes by row (the filter's conditions join the primary key, so a hidden row is `ErrNotFound`; the filter checks the row first), inserts (the filter checks and fills each row, converting only numbers that fit and between string and bytes), eager loads and `WhereHas` (the related model's filter, applied in the context the query runs in), and pivot writes (the row and every related row to link must be visible, soft-deleted ones included; `Detach`, `DetachAll` and `Sync` only touch links to visible related rows); `Raw`, `Exec` and a `Join`'s own SQL are not (SC1 reports them) | Accepted | Every path that reaches rows must be filtered, or one forgotten path leaks another org's data; SQL written by hand can't be parsed reliably, so it is flagged instead |
| D448 | `Upsert` on a filtered model needs the filter's columns among the conflict columns and refuses to update them; with update columns, it counts the rows that would conflict (on the conflict columns, or on a primary key the row sets) with and without the filter, 100 rows at a time, and refuses (`ErrNotFound`) if any is hidden; every unique key of a filtered table must include the filter's columns (the generated migrations do) | Accepted | `ON CONFLICT` and `ON DUPLICATE KEY UPDATE` update the conflicting row without a WHERE, and MySQL's fires on any unique key, the primary key included; the count keeps a hidden row from being overwritten. A hidden row another transaction inserts between the count and the upsert isn't seen: a race within one tenant, not across tenants |
| D449 | The `unique` and `exists` rules apply the filter of the table they name (the resolver gets the table, no type); `exists` applies all its conditions, `unique` skips those marked `Visibility` (the ones narrowing a tenant's rows to those the user sees) | Accepted | A rule names a table, not a model; a value must be unique among all the tenant's rows (its unique keys include the tenant), but a reference must point at a row the user may see |
| D450 | Vector chunks follow their records: `Chunks` and `NearestChunks` return only visible records' chunks; `ReplaceChunks` on a record hidden from the context is `ErrNotFound` (it used to treat a missing record as deleted and clear its chunks); `PruneChunks` and `PruneAllTrashed` (`db:prune-trashed`) act on every tenant's rows, unfiltered | Accepted | Chunks hold the records' text; pruning is upkeep that runs with no org (a scheduled task) and removes what is gone or expired everywhere, which a filtered view can't tell |
| D451 | With no resolver installed, a statement costs a context lookup and an atomic load, and no allocation; the allocation budgets stay as they were, on Go 1.26 and 1.27 | Accepted | Apps without organizations pay nothing for them |
| D452 | OR1 is built in two parts: OR1a (orgs, members, org roles, the current org, the filters, work outside requests, migrations) and OR1b (teams, personal orgs, events, audit, commands, the framework's own code with filters on) | Accepted (Samiul's choice) | OR1 was v0.8's largest work package; each part stays reviewable |
| D453 | `org-owner` is a super role given only on an org, `org-admin` a super role but for the owner-only permissions (`Role.Except`, new in rbac; only for super roles declared in code); `orgs` declares its permissions and roles on the app's registry (`Registry.DeclareRoles`, new) | Accepted (Samiul's choice: owners and admins hold every permission in their org, the app's included) | As an org owner on GitHub or a project owner on Google Cloud; an app's permissions declared after `orgs.New` are included, as the roles name what they lack, not what they hold |
| D454 | Grants and groups in an org's scopes are written only by `orgs` (`Assign`, `Unassign`, `Sync`, `RemoveMember`, `RemoveResource`, `RemoveUser`), in one transaction with the member's seat, the org's row locked first and owners and access read with locking reads; rbac refuses such a write made directly, and `CreateRole`/`DeleteRole` of a role given in an org; the seat comes with the first grant or group and goes with the last; the last owner can't lose the role, leave or be removed (`ErrLastOwner`) | Accepted | O1's rule that only `orgs` writes members and grants (D425), made a guarantee rather than a convention; `doctor` (SC1) still checks old data |
| D455 | The org-owned models are listed at setup (`o.Own`), which checks their declarations; a model embedding `orgs.Owned` but not listed fails every query | Accepted | A mistake in a declaration shows when the app starts, not on the first query; the validation rules know a table only by name, and need the list to find its filter |
| D456 | A resource's filter is `IN (…)` of the IDs rbac's grants give (converted to the primary key's type), or none with an org-wide view; a child's is its resource's IDs on the tagged column (the kind from its name, or `resource=kind`); inserts get `org_id` and are refused for another org, or under a hidden resource or another org's (checked in the resource's table when listed); a bulk update can't set a child's resource column (`rowfilter.Fixed`); no current org fails every owned model, no user every resource and child; a struct on an owned table without `orgs.Owned` fails | Accepted; replaces O1's subquery on the grants for long lists | The IDs are already loaded with the grants; a subquery on rbac's tables would repeat its rules (roles in code, groups, super roles) in SQL. A user with thousands of separate grants on one kind is better served by an org-wide role or a team |
| D457 | `o.Group(r)` routes the org's pages: `/{ORGS_PATH_PREFIX}/{org}` (default `orgs`) or, with `ORGS_STRATEGY=subdomain`, the hosts under `APP_URL`'s; a request from someone without a seat is 404 (staff with `orgs.EnterAny` enter, logged); route URLs of the org's router fill `{org}` from the current org (`web.Router.ParamFromContext`, new, which returns a router so other routes are never filled); `orgs.URL` links into an org from outside; the session remembers the last org | Accepted | One set of routes and handlers for both strategies; a 404 doesn't confirm an org exists; links in an org's pages stay as short as anywhere else |
| D458 | Outside requests: `orgs.As` (an org and a user), `orgs.Each` (each org, no user, no visibility limit), `orgs.Unfiltered(ctx, reason)` (logged with the caller); jobs and async listeners carry the org and the user, who must still have a seat (or hold `orgs.EnterAny`) when they run, and whose grants are read again (an API token's abilities aren't carried) | Accepted | Seeders, tests, commands and scheduled tasks say which org they act in; the escape hatch leaves a trace (D446) |
| D459 | `orgs.OwnedColumns(t)` and `orgs.References(t, column, table)` write `org_id` with its foreign key, index and a unique `(org_id, id)`, and composite foreign keys `(org_id, column)` | Accepted | The database refuses links across orgs, under the filters (D429); written by hand in v0.8, by the generators in v0.9 |
| D460 | Until AD2, the admin shows staff holding `orgs.EnterAny` every org's rows of an org-owned model, with an org column, unfiltered and logged; others are refused (OR1b) | Accepted (Samiul's choice) | Staff need the admin before it learns orgs; the permission that lets them into an org gates it |
| D461 | Personal orgs are created by the app at sign-up (`orgs.CreatePersonal`) and by `orgs:personal` for users from before (the app gives its users with `o.SetUsers`), with generated slugs (`u-`, reserved); their user always stays their owner; deleting one with its user waits for OR3's purge, and `orgs.RemoveUser` refuses a user who has one until then (OR3: deleted with its user, D481) | Accepted (Samiul's choices: created by the app at sign-up; deletion in OR3) | One explicit place, tested like the rest of registration; one purge for every deletion rather than two versions of it |
| D462 | Teams are the org's rbac groups, managed through `orgs` by holders of `orgs.ManageTeams` on the org; only members join directly; a team can't be an owner; seats follow team membership | Accepted (Samiul's choice: the permission only, no team maintainers) | One place decides who manages teams; owners stay people; team maintainers can come later |
| D463 | `orgs` emits an event for every change when the app has an event bus, and writes an audit entry (`orgs.<what>`) in the change's transaction when it has an audit log | Accepted (Samiul's choice: audit entries written by `orgs`) | Staff entries were to be audited (O1); apps get the rest without wiring it themselves |
| D464 | The framework's own code with filters on: `ai:embed` unfiltered (upkeep), `search:reindex` untouched, `orgs.In` for seeders and commands, the admin's owned resources for staff only (D460), its user deletion through `orgs.RemoveUser`, roles in an org's scope refused in its user pages until AD2; `orgs:*` commands | Accepted | Upkeep acts on every org; everything else works in an org or fails closed with a message |
| D465 | A user's API token can be limited to one resource of an org (not the org), stored as its chain in `api_tokens.limited_to` (auth's second migration): `auth.LimitTo` is the option of `CreateToken`, which `orgs.LimitTo` returns after checking the resource is the org's and the user has a seat and sees it | Accepted (Samiul's choice: a resource only) | D438's small step; a deploy script's token reaches one project; an org-wide token can come later as another limit |
| D466 | A limited token's user is refused (`auth.ErrTokenScope`, 403) by `auth.Current`, `CurrentID` and `User` outside its org's routes, which `orgs.Group` enters; `a.Require` and `auth.RequireAbilities` let it through; another org's routes answer 404, staff's entry never applies; rbac limits its grants to the resource's chain (`Grants.LimitTo`), `Visible` lists only it; the filters show the resource and its children and none of the org's own data, refuse new resources, rows of the org's own and children without the resource; `orgs.As` keeps the limit, `orgs.Create` refuses it; a token it creates is limited to the same resource, with none of abilities it lacks and expiring no later; `orgs.LimitTo` locks the user's seat, to be called with `CreateToken` in one transaction | Accepted (Samiul's choice: none of the org's own data) | Fails closed: code that asks for the user, rbac and the filters each refuse what's outside the resource. What it doesn't cover: `Require` runs before the org's middleware, so it can't know the org, and a handler behind it that serves the same data to every logged-in user without asking who they are answers a limited token anywhere; within the org, the limit applies to permission checks and org-owned models, not to code that only asks who the user is |
| D467 | Limited tokens are deleted with their user's seat in the org and with the resource (`auth.RevokeTokensIn`, from `RemoveMember`, the seat's other ways out, `RemoveUser` and `RemoveResource`; OR3's transfer and deletion too); a member who loses the resource but keeps a seat keeps the token, which allows nothing meanwhile | Accepted (Samiul's choice: deleted on leaving) | Rejoining starts clean; checks at use already stop a token whose access is gone |
| D468 | Work a limited token's request starts stays limited: the org's carrier keeps the limit for jobs and async listeners (and never lets it in as staff once its user has left), queued AI replies keep it with the abilities (`auth.WithLimitTo`); checks by `rbac.Of` in a job aren't limited, as abilities aren't (D458) | Accepted | An export job started by a project's token must not read the rest of the org |
| D469 | An invitation gives one target (roles on the org or a resource, or a team) to one address, in `org_invitations`: a 32-byte token in the link, stored as its SHA-256, single-use, expiring after `ORGS_INVITE_TTL` (7 days); one pending invitation per org and address (a second replaces the first); addresses compared in lowercase; a member who accepts gets the target, as `orgs` can't tell a member by address | Accepted (D434) | The token is stored only in the email (and a queued email's job), never in the table or the logs; replacing keeps one live link per person, and can't revoke what the inviter couldn't; ASCII-only case folding, as `İ` and the Kelvin sign fold into ASCII letters |
| D470 | Inviting takes the new `orgs.invite` permission (`InviteMembers`) where the target is (the org, for a team), being able to give the target (`Grants.AuthorizeRole`, `Grants.AuthorizeGroup`, new in rbac) and a verified address; the checks run again at acceptance on the inviter's grants then (still in the org, or staff) | Accepted (Samiul's choice: a permission of its own) | Bringing people in is its own power, which an app can give a project's lead on their project; an inviter who has left or lost the right can't still let someone in |
| D471 | Accepting needs a logged-in user whose verified address is the invited one (`ORGS_INVITE_ANY_EMAIL` lifts it for the link), in one transaction with the org locked and the invitation read again locked; the seat is invited by the inviter; declining needs only the link; the app gives addresses with `o.SetContacts` (with it, `Create` needs a verified address); `InvitationsFor` lists a user's by verified address, accepted or declined by ID; `InvitedEmail` for a registration through the link | Accepted (Samiul's choice: the list by address) | A forwarded link can't be used by someone with another verified address; but where `InvitedEmail` verifies a registration, the link works for whoever registers the invited address first: keep it private. A wrong invitation ID is "not found", so IDs reveal nothing. Auth stores no addresses; the app's users table does |
| D472 | `orgs` sends the invitation's email (`InvitationMail`, the framework's catalog in the inviter's language), queued when the app has a queue, linking to `ORGS_INVITE_URL`; `SetInvitationMail` replaces it (nil sends none); the email goes once the invitation is stored, and a failure returns the invitation with the error | Accepted (Samiul's choice: orgs sends it, replaceable) | v0.8 works without the app writing a mailable; v0.9's generators can write their own |
| D473 | `o.InvitationRoutes`: `POST /invitations/lookup`, `accept`, `decline` with the token in the body, 10 a minute and 100 an hour per client IP, `no-referrer` and `no-store`, marked public for `security:check`; `GET /invitations` for the logged-in user; managing an org's invitations stays Go functions until v0.9 | Accepted (Samiul's choice: the invitee's side only) | The security-sensitive endpoints are the same in every app; the management pages are each app's |
| D474 | Invitations emit events and audit entries (`orgs.invitation_created`, `_resent`, `_accepted`, `_declined`, `_revoked`, never the token); `orgs:invitations:prune` deletes expired ones; deleted with their resource (`RemoveResource`) or team; refused to a token limited to a resource; OR3 ends an org's pending invitations | Accepted | The org's record shows who invited whom, and nothing outlives what it points at |
| D475 | The steps of an org's transfer and deletion (all but canceling and restoring) need the user to have proven who they are in the step's own request: `auth.Reauthenticate(ctx, password, code)` (the stored current user, not a caller's copy) checks the password and the two-factor or recovery code (with the login's budgets, a code used once) and marks the request (`auth.Reauthenticated`); orgs refuses otherwise (`auth.ErrNotReauthenticated`), and through `orgs.As`; a user without a password: a login within `AUTH_CONFIRM_TTL`, with the code | Accepted (Samiul's choice: in the same request) | A stolen session, or a confirmation minutes old, can't hand an org over or delete it |
| D476 | A transfer is an `org_changes` row (one pending change per org): started by an owner typing the slug, to a user with a verified address named by ID; approved by another owner when there is one (`ORGS_CHANGE_APPROVAL`); accepted by the recipient, logged in (`TransfersFor`); confirmed by its starter; carried out after `ORGS_TRANSFER_WAIT` (24h); lapsing after `ORGS_CHANGE_TTL` (7 days) unless confirmed; canceled by its starter, its recipient or any owner without proof; `BeforeTransfer` at the start and the end; personal orgs not transferred | Accepted (D435) | No token to steal: the recipient is a logged-in user; approvals and the wait guard against mistakes and hijacked accounts |
| D477 | Carrying a transfer out (`RunDue`) checks again that its starter owns the org, its recipient's address is verified and `BeforeTransfer` agrees (else it ends as invalid); then removes every grant, team, seat, invitation and limited token of the org and makes the recipient its only owner, the seat invited by the starter | Accepted (D435) | The new owner starts clean; the data stays |
| D478 | A deletion waits for approval as a transfer does; a deleted org has `deleted_at` and `purge_at` and is "not found" to `Find`, `FindByID`, `Of`, `Each`, `Personal`, the org's routes and carried work; its invitations, pending change and limited tokens end, its members are emailed; its owners list (`DeletedOrgs`) and restore it (`Restore`, no proof needed) until `ORGS_DELETE_GRACE` (30 days), its grants kept meanwhile; an owner doesn't delete a personal org | Accepted (D436) | A mistake can be undone for a month; restoring only gives back what was |
| D479 | The purge (`RunDue`, after the grace): `BeforePurge` (an error retries at the next run), then the org's rows in every table listed with `Own` by raw `DELETE … WHERE org_id` (children, the rest, resources; a table still referenced retried after the others, each try in a savepoint, until a round makes no progress), its grants, teams, seats, invitations, change and limited tokens, and the org row, freeing its slug; the audit log stays; `orgs:run-due` hourly in the app's schedule when it has one (a provider, whatever the setup's order; on one server, without overlap, when the app has a cache), each org its own transaction | Accepted (D436) | The owned tables are known from `Own`; one failing org doesn't stop the others |
| D480 | `orgs` emails each step (`orgs.Notice`: transfer started, offered, approved, accepted, confirmed, canceled, completed; deletion started, canceled; org deleted, restored), from the framework's catalog in the actor's language, to the owners and admins, a transfer's recipient where they take part, every member of a deleted org (not those deleted with their only member); the owners and the user when an owner is added or removed (D482); `SetNoticeMail` replaces them; sent after the transaction commits (`db.AfterCommit`); a failure is logged and the step stands | Accepted (Samiul's choice: orgs, replaceable) | Everyone concerned hears of each step, as D435 asks, without the app writing thirteen mailables |
| D481 | `RemoveUser` locks the user's orgs by ID, deletes their personal org (purged at the next run) and the orgs where they are the only member (restorable for the grace, by staff with `orgs:restore --owner=…`), ends the changes they take part in, and still refuses the last owner of an org with others (`ErrLastOwner`) | Accepted (Samiul's choice: sole orgs deleted with the user) | Deleting an account doesn't leave orgs no one can reach, nor take away others' org |
| D482 | Changing another user's owner role (adding: `Assign`, `Sync`, an invitation; taking it away: `Unassign`, `Sync`, `RemoveMember`) needs the acting user's `auth.Reauthenticate` in the request (refused through `orgs.As`; leaving needs none; code without an acting user unchanged) and emails every owner and the user (`owner_added`, `owner_removed`; not when the user is the only owner); an owner who joined an org that had one (`org_members.owner_since`) can neither start nor approve a change for `ORGS_CHANGE_TTL`, and an approval needs its starter settled too; taking another's owner role away (`orgs.owner_removed_at`) stops transfers and deletions from starting for as long (until the removed owner's `owner_since` plus the TTL if that is sooner) (`orgs.ErrOwnersChanged`, 409); off with `ORGS_CHANGE_APPROVAL=false` | Accepted (Samiul's choice: proof, cooldown, emails) | Review: an owner could demote the others, or add an accomplice owner, and then transfer or delete without a real approval; now the others are told and have `ORGS_CHANGE_TTL` to act |
| D483 | SQL written by hand (`db.Raw`, `db.Exec`, a query's `Join`, `WhereRaw`/`db.SQL` conditions, `OrderRaw`, `db.Select`'s terms, `SetRaw`) that names an org-owned table is refused before it runs, outside `orgs.Unfiltered` (`orgs.ErrRawSQL`, 500): `orgs` installs a `rowfilter.Guard` with its resolver, and `internal/sqlscan` finds the table references of `FROM`, `USING` and `UPDATE` clauses and the tables after `JOIN`, `INTO`, `INSERT`, `REPLACE`, `TRUNCATE`, `COPY` and `TABLE`, read as the app's database reads SQL (the static check reads it as all three); migrations run without filters or the guard, seeders with them | Accepted | Samiul's choice (2026-12-12): the static check only reads constant SQL in the app's code; the refusal catches SQL built at run time and in dependencies, and fails in tests. A column named after a keyword (`FROM due`) is taken for a table, and the error names it |
| D484 | The tool records the constant SQL of each SQL sink (the tables it names), its line's `//anetos:unfiltered <reason>` mark (on the line, or alone on the line above), whether its context is `orgs.Unfiltered`'s in the function (passed straight, or a variable set only from it), and each `orgs.Unfiltered` call, and passes them to the app (`securitycheck.Site`, internal); the app's `orgs.raw-sql` rule reports unmarked SQL on an owned table as a problem; migrations' SQL isn't recorded | Accepted | Only the app knows which tables are owned (`o.Own`); the tool knows the code. D429's mark stays; a context from `orgs.Unfiltered` gives its own reason |
| D485 | `orgs.unfiltered` lists each `orgs.Unfiltered` call and each marked line of SQL on an owned table, with the reason, as notes at every level; a reason that isn't a constant is a warning | Accepted | Samiul's choice (2026-12-12): every escape hatch shows in every report (the exit criterion) without failing it |
| D486 | doctor's `orgs` check (booted; its findings in security:check as `check.orgs`): grants or teams in a live org without a seat (problem), seats without grants or teams (warning), live orgs without an owner (problem), owned tables without `org_id` (problem), unique keys of owned tables without `org_id`, primary keys apart (warning) | Accepted | Samiul's choice (2026-12-12): seats, grants and schema; a deleted org's rows wait for the purge and aren't checked |
| D487 | `source.owner` doesn't report a `Find` of a model embedding `orgs.Owned` | Accepted | The org filters let only those who may see a record load it |
| D488 | `orgs.As`, `In` and `Each` turn the filters back on in a context of `orgs.Unfiltered` (`rowfilter.Filtered`) | Accepted | Review: acting as a user or an org inside unfiltered upkeep saw every org's rows |
| D489 | `examples/teams` becomes `examples/rbac`, its code and behavior unchanged | Accepted (D439) | "Team" now names a group of an org's members; the rbac example keeps its own word for its scope |
| D490 | `examples/orgs` is a web app (`anetos new`, `make:auth`, then `orgs` by hand with templ pages), with a test of every route of an org's that fails for a route it doesn't list, and the flows end to end, on the three databases and in CI | Accepted (Samiul's choice: web pages) | The exit criterion needs every entry point proven; pages show the whole flow (the link's page, the password per step) that v0.9 will generate; the JSON side gets a docs reader |
| D491 | The orgs docs are a concept page, three guides (add organizations; invitations; transfer and deletion), a reference page and the glossary's words | Accepted (Samiul's choice) | One guide per task a reader comes with; the setup guide stays readable |
| D492 | v0.8's exit check: a docs-only reader builds an org API from the guides on SQLite, PostgreSQL and MySQL, another upgrades a v0.7 rbac app by the upgrade guide, then an audit | Accepted (Samiul's choice) | The two ways people meet v0.8: a new app, and an existing one |
| D493 | A new org's first owner (`Create`, `CreatePersonal`) is made without D482's proof, whoever acts | Accepted | Reader 1: a personal org created in a logged-in user's request (an administrator, a test registering a second user) failed; D482 guards changes to an existing org's owners, and a new org has none |
| D494 | doctor reports an owned table's nullable `org_id` (problem) and a missing foreign key to `orgs` (warning) | Accepted | Reader 2: an existing table made org-owned in steps, stopped halfway, left rows no one could see without a word from doctor |
| D495 | v0.9's work packages are GEN1 (GEN1a `make:orgs` and `make:auth`'s hooks; GEN1b org-owned `make:crud`), GEN2, GEN3, AD3, E9, R9 | Accepted (Samiul's choice) | The plan's G1–G3 and AD2 were already the GCS driver's (2026-10-03) and the admin dashboard's (2026-10-06): commit messages and CHANGELOG entries would be ambiguous |
| D496 | `make:auth` writes `app/handlers/accounts.go` with `userCreated` (in the transaction creating a user: registration, social sign-up) and `deletingUser` (in the account deletion's), doing nothing; `make:orgs` fills them when the file is as `make:auth` wrote it, writes them where it is missing (before v0.9) with the calls to add printed, and otherwise prints what to put in the app's own | Accepted (Samiul's choice: hooks in make:auth) | One small file the generators own, instead of editing the registration and deletion handlers the app may have changed; projects from before v0.9 get the lines to add |
| D497 | `make:orgs` needs `make:auth` and writes `orgs.go` (`setupOrgs` after `setupAuth`), `app/access` (the `member` org role), `routes/orgs.go`, the handlers, `locales/en/orgs.yaml`, the prune job and the tests (every route of `routes/orgs.go`, failing for one not called; the flows end to end); personal orgs on, `--no-personal` off; refuses Inertia stacks until GEN2; an API project's SPA gets its pages in GEN3 | Accepted | What `examples/orgs` built by hand, without its projects (GEN1b's); the route test is the exit criterion's proof, generated |
| D498 | `make:orgs` writes no emails: package `orgs`' invitation and notices stay, replaceable with `SetInvitationMail` and `SetNoticeMail` | Accepted (Samiul's choice) | They are translated (bn, es, fr) already; 14 templates more in every app would need the same |
| D499 | The web stack's org pages are `examples/orgs`' without projects, the org's first page at `/orgs/{org}/overview`; logging in leads to `/orgs/enter` (the last org, else the personal one, else `/orgs`); the layout's nav is `@mainNav` (in an org: its name, pages and a link to switch orgs) | Accepted | The example's pages were checked by two readers and a review; landing in an org saves a click on every login |
| D500 | The api stack's endpoints are the pages' under `/api/v1` (`/orgs`, `/orgs/{org}`, `/orgs/{org}/…`, the invitee's `o.InvitationRoutes`), for tokens with every ability not limited to a resource, steps taking `password` and `code` in the body, `orgs`' errors as 422 on a field, `openapi.json` rewritten, `ORGS_INVITE_URL` set to the client's `/invitations#{token}` | Accepted | The same flows as the web stack's; a client needs one shape of error; the link must open the client, not the API (E8's reader) |
| D501 | `make:crud --org` makes a resource kind with three roles of its own (`<kind>-manager`, `-editor`, `-viewer`); its pages give its roles to members and teams, invite to it and create tokens limited to it; `--parent=<Model>` a child at any depth; `--org=open`, `--org=shared` | Accepted (Samiul's choices: three roles per kind, people, invitations and tokens, any depth, both other kinds) | Roles per kind stand alone and read plainly ("Project editor"); the kinds `orgs` supports (resource, open, child, owned data) all generated |
| D502 | The cli tests generate web and api projects through `make:auth`, `make:orgs` (and GEN1b's `make:crud --org`) and run their tests on SQLite, and on PostgreSQL and MySQL when set; `examples/bookmarks` gets the hooks file; `examples/orgs` stays by hand | Accepted | The generated tests prove the generated app; a checked-in copy of the output would duplicate the templates |
| D503 | `make:orgs` after `make:admin` adds `app/access`'s permissions and roles to `admin.go`'s `rbac.New` and calls `setupOrgs` after `setupAdmin`; `make:admin` after `make:orgs` calls `setupAdmin` after `setupOrgs` | Accepted | rbac.New may run once per app; both generators keep the `*auth.Auth`; either order gives a project that builds and passes its tests |
| D504 | A child's pages follow `make:crud --nesting=shallow\|full\|inline`, shallow by default (list and form under the parent, its own pages at its path); `full` under the whole chain; `inline` on the parent's page with an edit page each; flag only, no project setting | Accepted (Samiul's choices: configurable by the developer, shallow by default, flag only) | Apps differ in how deep their URLs may go; shallow keeps them short at any depth, and the filter needs no parent in the path to keep rows in their resource |
| D505 | A child kind has its own permissions (`<table>.view`, `.create`, `.edit`, `.delete`), checked on its resource's chain, given by default to its resource's roles (manager and editor all, viewer view) | Accepted (Samiul's choice: permissions per child kind) | The app can tune who changes tasks apart from who edits the project; visibility stays the resource's (the filter), narrowed by `.view` |
| D506 | `--org=shared` rows are read by every member and changed with an org permission `<table>.manage`, held by the `member` role by default | Accepted (Samiul's choice) | Shared data (tags, settings) is usually every member's to change, and an app restricting it edits one line of `app/access` |
| D507 | Creating a resource takes `<kind>.create`, held by no app role by default (owners and admins hold every permission); its creator becomes its manager | Accepted (Samiul's choice: owners and admins only) | Fail closed: an app opens creation to members in `app/access` |
| D508 | `--parent` needs an org-owned parent; children deleted by their foreign key's cascade, a resource's grants and limited tokens by `orgs.RemoveResource`; the routes called from `routes/orgs.go`'s `o.Group`; api: `inline` is `shallow`, resource routes accept tokens limited to them; Inertia stacks refuse until GEN2 | Accepted | The database removes what the filter would hide anyway; one place lists an org's routes |
| D509 | In the web stack a resource's page keeps the card creating API tokens limited to it; the token works in the org's API routes the app adds | Accepted (Samiul's choice: card anyway) | As `examples/orgs`; generating JSON routes in a web project would double the code, and leaving the card out would hide the feature |
| D510 | Each kind's permissions and roles in `app/access/<table>.go`, appended in its `init`; a child's permissions added to its resource's role literals (an open resource's children's view to `member`); an open kind declares no view permission; the shared helpers written with the first kind | Accepted | One file per kind reads plainly and survives the app's edits to `access.go`; the role literals show every permission a role holds |
| D511 | `shallow` lists a child under its parent's own path; an `inline` child can't be a parent; a child of a `full` child is `full`; `full` pages check each id in the one before it; a parent's page shows its children through a component of the child's views; a child's test starts from `new<Parents>World` | Accepted | One parent id in a shallow URL at any depth; the parent's handler and test needn't change |
| D512 | api: the kinds in `routes/orgs.go`'s `res` group, which takes limited tokens; people, invitations and tokens take `fullTokens`; a token's creation takes the password in its body; no ability check on the routes (rbac caps permissions by abilities) | Accepted | A limited token reaches its resource's data and nothing that manages access |
| D513 | API reads of open and shared kinds take the token ability `<table>.view`; a child's URL checks each parent child's own view permission; the parent column is the one marked `// its parent`; fields naming a model's id, `owned`, `scope`, `scope_kind`, and tables whose catalog key exists are refused | Accepted (review112) | Reads that check no permission escaped rbac's cap on abilities; a guessed parent column could bind rows to the wrong resource |
| D514 | The queue and cache conformance suites check a window (a delay, lease or ttl) with `internal/windowtest`: a check that something lasts for its window counts only when it ran before the window could have ended; when the window had already passed by then (the machine stalled), the step runs again on fresh state with a window twice as long, four tries in all (300 ms to 2.4 s), then the test fails. Each window is also checked halfway through, so a store that ends one early fails; `Late` allows 5 ms for the stores' millisecond clocks | Accepted (review113) | MySQL's Lease test failed in CI's coverage job (2026-12-13): on a busy runner more than 300 ms passed between reserving a job and checking it was still leased. Longer windows would slow every run and only move the threshold; checking the elapsed time keeps the suites quick and still fails a store that ends a window early. Samiul's choices: elapsed time, both suites |
| D515 | GEN2 in three parts by framework: GEN2a React (with the Go changes), GEN2b Vue, GEN2c Svelte | Accepted | V3 and the SPAs went so: React proves the Go side, the others are mostly pages. Samiul's choice |
| D516 | CI: an `orgs` job per framework (a project with `make:auth`, `make:orgs` and `make:crud --org` kinds, type-checked, built and tested) | Accepted | Keeps the frontend job at its 14 of 40 minutes; frameworks fail apart. Samiul's choice |
| D517 | The Inertia stacks' org Go is GEN1's, from the same templates with Inertia's renders; the tests assert pages and props | Accepted | One set of handlers to keep right (D371); the security-critical code is tested once, on every database |
| D518 | An Inertia page per templ page, at the same URLs; the invitation page reads its token from the fragment; a resource's page keeps its token card | Accepted | The stacks behave alike, so the guides and tests carry over |
| D519 | The current org in the shared props; `make:orgs` patches the Layout with the org's nav, `make:crud --org` adds a kind's link | Accepted | The web stack's `@mainNav`, the Inertia way |
| D520 | A parent's page gets its children through props added at marker lines of the parent's handler and page | Accepted | Inertia's components can't query, as templ's inline component did (D511) |
| D521 | Org pages use the existing `ui` components; a needed new one goes to all six kits | Accepted | Every CSS kit keeps styling every page (K5) |
| D522 | The cli tests run a react org project's Go tests without Node; the `orgs` jobs build each framework's pages; a browser check before each part's commit | Accepted | The Go is the same for the three stacks; the pages are what differs |
| D523 | `routes.ts` makes request-filled parameters optional (`RouteInfo.Filled`); `setRouteParams`, set by the Layout from the shared `org`, fills them in `route()` | Accepted | The pages' links fill `{org}` as `web.URL` does; the paths follow `ORGS_STRATEGY` when `types` runs (documented) |
| D524 | Inertia org props carry display text and the URLs the user's roles allow, computed with the server's checks; cross-host org links and redirects through `orgs.URL` and `inertia.Location` | Accepted (review114) | A page offers what the server would accept; nothing permission-related is decided in the browser |
| D525 | Shared `error` prop; org routes with the XSRF cookie and `inertia.Middleware`; `GET /invitations/open` redirects; token pages encrypt their history | Accepted (review114) | Found in the browser check and the review: a first visitor's invitation failed CSRF, a reload answered 405, tokens sat in history |
| D526 | A child's section is the parent's props field `<Models>Section`, added at marker lines of the parent's props, `Show` and page | Accepted (review114) | `People` as a child's plural clashed with a resource's people cards |
| D527 | Inertia assertions read the props without the `messages` prop; `TestOrgsFrontend` builds each stack's org pages | Accepted (review114) | The catalog in `messages` made text assertions trivially true |
| D528 | The vue stack's org pages: the react stack's as Vue components, a component a file, sections used by prop name, the layout's unused `NavLink` import taken out | Accepted (review115) | The pages behave alike in both stacks; Vue's conventions where they differ |
| D529 | The svelte stack's org pages as Svelte components; `routes.ts`'s `route()` gets the org's slug, as it gets the locale's prefix; no stack refused | Accepted (review116) | Svelte's `route()` already reads the page on every call; editing the layout would add a second place |
| D530 | GEN3 in three parts by framework: React (with the API changes), Vue, Svelte | Accepted | Samiul's choice, as GEN2 |
| D531 | The org API's responses carry `can`, computed with the handlers' checks, for the SPAs' pages | Accepted | Samiul's choice: users see only what they may do; the server still decides |
| D532 | The SPAs' org pages with `ORGS_STRATEGY=path` only; `subdomain` documented and warned about | Accepted | Samiul's choice: subdomains need the SPA on the org's host, and the dev server can't serve them; backlog |
| D533 | The SPA's resource page keeps the limited-token card | Accepted | Samiul's choice, as D509 |
| D534 | The SPA's org pages: the Inertia stacks' on the client, the org from the URL, its `can` from the org's endpoint, the nav in the layout | Accepted | Same pages and behavior in every stack |
| D535 | The API answers keys and times; the SPA shows them from the catalogs and `Intl` | Accepted | The API stays language-neutral for its other clients |
| D536 | A parent's SPA page loads its children's sections itself, at a marker line | Accepted | An SPA page has no server props to carry them |
| D537 | CI's `orgs` jobs build each framework's SPA too; the API tests assert `can` | Accepted | Evidence for every SPA, as for the stacks |
| D538 | GEN3a: the React SPA's org pages, with `orgs.tsx` shared by them and the nav | Accepted | The Inertia stacks' pages on the generated client (D534) |
| D539 | A kind's SPA pages at its endpoints' paths, under the org's route; the org's home its index route | Accepted | One set of paths for the API and its client |
| D540 | Every child's SPA section is a link to its list (D536 changed: the API has no inline children) | Accepted | Nothing for the parent's page to load |
| D541 | The API gives a change's recipient's name; the invitation token survives logging in; types written once | Accepted | Found in building and in the browser |
| D542 | GEN3b: the Vue SPA's org pages, `OrgLayout.vue` remounting each page by its path | Accepted | GEN3a's pages in Vue's terms; a page loads its data once |
| D543 | GEN3c: the Svelte SPA's org pages as SvelteKit folders; the org from the `[org]` folder's layout load (pages' data, `page.data` in the header), each page's data from its `+page.ts`, `refreshAll` after a change | Accepted | SvelteKit's own way to load and share a route's data: no store to keep in step, nothing to forget after leaving an org or logging out, and an unknown org is the 404 page through `failed` |
| D544 | A kind's Svelte pages in the folders of its list's and own paths; its form, a child's section and `ResourceCards` in `lib/components`; the kit's `kindFiles` and `showPage` take a `spaKind` | Accepted | A shallow child's list and items live in different folders, so the form shared by `new/` and `[id]/edit/` can't sit beside both; a child's section must find its parent's item page from the paths |
| D545 | `make:orgs` adds `returnAfterLogin(to)` to the Svelte SPA's `auth.svelte.ts`, with the landing on `/orgs`; the invitation's page calls it before its links to logging in and registering | Accepted | The React and Vue SPAs pass the page to return to in the router's state; SvelteKit's return path is `auth.svelte.ts`' own variable, which only that module can set |
| D546 | The Svelte SPA's org pages call `refreshAll`, not `invalidateAll` | Accepted | SvelteKit 3 deprecates `invalidateAll` (it also resets `page.state`); `make:auth`'s pages and `i18n.svelte.ts` still call it, to change later |
| D547 | AD3: staff see every org and act where support needs to (rename, members' roles and removal, team membership, invitations' resend and revoke, cancel a pending change, restore); never start a transfer or deletion, nor purge; two parts: AD3a the orgs pages and the user page, AD3b org-owned records' org filter and org picker and the wiring | Accepted (Samiul's choices) | Support's everyday cases without taking the owners' decisions; each part reviewable on its own |
| D548 | `admin.Orgs(p)`: an orgs resource on `admin.Add`, as `admin.Users`: list, search and filters; no create, edit form or delete; an org's page with Members, Teams, Invitations and Pending change sections; `admin.orgs.view`/`.update` and `orgs.EnterAny`; the handlers act in the org as the staff member | Accepted (Samiul's choice: the resource's permissions with `EnterAny`) | The admin's permissions as for every resource, and the permission that lets staff into an org; package `orgs` keeps its rules, events and audit entries because every change goes through it |
| D549 | `orgs.Restore` and `orgs.CancelChange` accept staff holding `orgs.EnterAny`, recorded as staff and emailed to the owners | Accepted | Restoring and canceling only undo; support needs them when the owners can't act |
| D550 | Staff give or take the owner role with their password (and two-factor code) in that request, as owners do (`auth.Reauthenticated` in `orgs`); the owners are emailed; the last-owner rule and a personal org's owner hold | Accepted (Samiul's choice) | "The only owner left: make someone else owner" is support's case; the proof and the email are the ones owners get (D481) |
| D551 | A user's admin page lists their orgs (role, joined, personal) linked to the orgs pages, for staff with `admin.orgs.view` and `orgs.EnterAny` | Accepted (Samiul's choice) | Support starts from the user more often than from the org |
| D552 | `orgs.Enter(ctx, org)`: the request's user in the org with their grants, a member with a seat or staff holding `EnterAny` (recorded as `Group` records them), `ErrNotMember` otherwise; `orgs.ErrNoOwner` when staff restore an org with no owner left | Accepted | The admin acts in an org outside the org's routes; `orgs.In` has no user, so `orgs` couldn't record the staff member as the actor nor check their roles; the org with no owner left needs the command line's `--owner` |
| D553 | Staff restore an org and cancel its pending change with `orgs.EnterAny` and `orgs.Delete` (a transfer: `orgs.Transfer`) given globally, on the acting user's grants, recorded as a staff entry; staff entries once per session, org and user | Accepted (review120) | `EnterAny` lets staff in; acting takes the permission an owner holds, so a read-only support role can't cancel or restore through the app's routes, and an `As` context acts with its user's grants |
| D554 | An org-owned model's admin list: an Org filter (`?org=`, a select of the first 100 orgs by name, any org's ID from a link) and the Org column as the org's name, linked to its admin page, loaded once per page | Accepted (Samiul's choice: the name, linked) | Staff look for an org's records, and read names, not IDs; a select of every org doesn't scale, a link from the org's page does |
| D555 | Creating an org-owned record in the admin takes two steps: the org first (a search among live orgs, or `?org=`), then the form, run in that org (`orgs.In`) and created there | Accepted (Samiul's choice) | The form's selects of related records need the org to list the right ones; picking it on the same form couldn't narrow them |
| D556 | An org-owned record's edit form and save run in its org (`orgs.In`) | Accepted (Samiul's choice) | Across orgs, a select offered other orgs' records: a record could point at another org's parent |
| D557 | An org's admin page has a Records section: each org-owned resource the staff member may view, with the org's count, its filtered list and "New" with the org picked | Accepted (Samiul's choice) | Support starts from the org; the list's filter and the two-step create meet it there |
| D558 | `make:admin` and `make:orgs`, in either order, add `admin.Orgs(p)` to `setupAdmin` | Accepted (D547's wiring) | The generated admin has the orgs pages as soon as both are there, as with the roles (D499) |
| D559 | `make:orgs` after `make:admin` sets up the roles in `setupOrgs`, the `admin` role beside the app's, and calls `setupOrgs` before `setupAdmin`: it moves `admin.go`'s roles as `make:admin` wrote them; with `admin.go` or `main.go` changed, it prints the steps left | Accepted (call made in AD3b) | The admin finds an org-owned model when the resource is added, which needs `o.Own` first; one place sets up the roles in either order |
| D560 | E9's guides: "Generate organizations" and "Generate an org's data" with a section per stack and SPA; an Organizations section in each stack's guide linking there; the concept page and `upgrade/v0.9.md` | Accepted (Samiul's choice) | The generated code differs by stack in where it lives, not in what it does: one guide with sections repeats nothing |
| D561 | An `anetos-orgs` skill in new projects and `agent:install`/`agent:update`; `AGENTS.md` lists `make:orgs` and `make:crud --org` | Accepted (Samiul's choice) | Organizations have rules a coding agent must follow (no hand-written SQL on owned tables, tests across orgs) that no other skill covers |
| D562 | `orgs.yaml` and `org_resources.yaml` in bn, es and fr in `anetos-dev/locales`, copied by `locale:add` where the app has the English file | Accepted | As `auth.yaml` and the SPAs' catalogs (D417): the generated pages in the app's languages |
| D563 | Eight docs-only readers, one per stack and SPA, on three databases and a production binary; an audit against v0.8.0 | Accepted (Samiul's choice) | v0.9's exit criterion is a reader per stack; the SPAs' org pages are each their own code |
| D564 | E9 in two parts: E9a docs, skill, translations, upgrade guide; E9b readers, audit, fixes | Accepted | The readers read the finished docs; each part is reviewed and committed on its own |
| D565 | A guest (roles on some of an org's resources only) sees those and nothing else: an open kind's view permission is the `member` role's, shared data takes `<table>.view`, the members and teams take `access.ViewMembers`, the settings page a form for the user | Accepted (Samiul's choice) | The invitations guide promised "that project only", and an open kind showed a guest its records but not their children: an org role, not a membership, is what lets someone see the org's own data |
| D566 | The generated org pages ask before deleting a record or a team and removing a member, a team's member or an invitation: `data-confirm` and `confirm.js` in the web stack, an `AskFirst` wrapper in the Inertia stacks, `window.confirm` in the SPAs' handlers (taking a resource's role and leaving the org don't ask) | Accepted (Samiul's choice) | One click deleted a resource with all its children; wrapping in the capture phase leaves the kits' components alone, so older projects can run `make:orgs` |
| D567 | The resource token card takes the password (and code) in its form, not `a.RequireConfirmed` | Accepted (Samiul's choice: keep the card) | The confirmation page sent the user back to the page, not the form: the first submit was lost; the API's endpoint already takes the password in its body |
| D568 | E9b's fixes to the generated code: the SPAs' form errors, the steps' errors on the password, the guest's role select, an inline child's long text, the SPAs' child lists' not found, the texts without durations, the verification link to `HomeURL`, the admin role from `make:admin` after `make:orgs` | Accepted | Each found by a reader, with a reproduction |
| D569 | Left for later: shared field ids across a page's forms (a kit change), the resource invitation's text, `orgs`' N+1 warnings, the dev warnings, the header's wrapping, database sessions in API projects, the SPAs' new and edit pages for users who may not save | Accepted | Each costs more than its harm now: the data stays safe, and the docs say what to do |
| D570 | E9c: the docs the readers and the audit found wrong or missing, apart from E9b's code | Accepted | Docs changes reviewed on their own, after the code they describe |
| D571 | Until v1.0.0, every release is a v0.9.x patch that only adds and deprecates (`// Deprecated:`, `//go:fix inline` where it applies); none removes or breaks, and v1.0.0 removes every deprecated name at once with one upgrade guide. A change no shim can express waits for v1.0.0. A patch follows each work package of the v1.0 plan once its CI is green. Supersedes D309's "one minor release" for v0.9.x | Accepted | Samiul's choice (2026-12-16, `docs/planning/v1-plan.md`): users who take patches (`go get -u=patch`) are never broken on the way, `go fix` moves them as names change, and v1.0.0 is the one step that needs an upgrade guide. postmark's `< v0.10.0` already accepts every v0.9.x |
| D572 | v1.0.0's promise covers every published module (core, `cli`, `admin`, `drivers/*`, `plugins/*`) at one version (D319); what isn't ready moves to `internal` or is held back in the stability pass (ST1). It also covers the contract beyond Go that CN1 writes down: settings, the CLI's and app binary's commands and flags, the generated layout and what generators may edit, the framework's tables (migrations additive within v1), the generated client's and OpenAPI document's shapes | Accepted | Samiul's choice (2026-12-16): one version keeps releasing and `anetos new` simple; settings and commands are an API in practice that `api/*.txt` doesn't list |
| D573 | v1.0 waits for evidence: Samiul's dashboard app (orgs, projects, teams) built and run on v0.9.x (DG1), then release candidates (`v1.0.0-rc.N`) for a few weeks; no early adopters sought for now | Accepted | Samiul's choice (2026-12-16): no production user was known at v0.9.0, and v0.6–v0.9 shipped in eight days; freezing APIs no app has used would freeze guesses |
| D574 | v1.0's scope beyond the stability pass (ST1): macOS, Windows and the Docker image in CI (QA1), a fresh security review of everything since M7 (SR1), the contract beyond Go (CN1), a triage of every "left for later" item (TR1), policies and a stability page (PL1) | Accepted | Samiul's choices (2026-12-16): none of those platforms had run; invitations, transfer and deletion, SPA cookie login, limited tokens and staff entry came after M7 |
| D575 | Integrations before the freeze, each a second backend behind an interface v1.0 freezes or one expected on day one: Amazon SES and Resend (ML1), Amazon SQS (QU1), Google Cloud Tasks (QU2, push delivery), NATS JetStream (PS1), Microsoft Entra ID (EN1), a search-engine interface with one engine (SE1), OpenTelemetry designed and built (OT1); tested and documented without new modules: S3-compatible storage, Valkey, the OpenAI-compatible providers (CP1). The order: R9c, TR1, QA1, CP1, ML1, QU1, QU2, PS1, EN1, SE1, OT1, ST1, CN1, SR1, PL1, RC1, R10. Every other candidate (`v1-plan.md` §5) can come in any v1.x | Accepted | Samiul's choices (2026-12-16): a module added later breaks no one, but an interface frozen before a second backend tried it may be wrong for good; driver APIs carry settings, never SDK types (M8b-5a), so an SDK's breaking change never becomes ours |

---

## 25. Open questions

| # | Question | Section | Decide by |
|---|---|---|---|
| O1 | ~~Does `web.Ctx` implementing `context.Context` cause confusion?~~ Resolved: yes it implements it, not pooled (D24) | §8.3 | Done |
| O2 | ~~Model code generation: triggered by `anetos dev` automatically or only explicitly?~~ Resolved: both. `anetos generate` (or `go generate`) explicitly, `anetos dev` on every rebuild (F11), `anetos generate --check` in CI | §10.1 | Done |
| O3 | ~~Job serialization: JSON only, or pluggable codecs (msgpack, protobuf)?~~ Resolved: JSON only (D104) | §13.4 | Done |
| O4 | ~~Should async events share one global pool or have a pool per listener?~~ Resolved: a pool per listener (D110) | §13.6 | Done |
| O5 | ~~Plugin config: generated Go struct in the app vs loaded from the plugin's own struct only?~~ Resolved: the plugin's own struct (D133) | §16.2 | Done |
| O6 | ~~Which pure-Go SQLite implementation?~~ Resolved: modernc.org/sqlite (D38) | §10.3 | Done |
| O7 | ~~Error keys use the json name even for form posts; should HTML forms key errors by the `form` name when it differs?~~ Resolved: yes, for form posts (D68) | §9 | Done |
| O8 | ~~The default `DB_SEARCH_LANGUAGE`: `english`, or `simple`?~~ Resolved: `simple`, with prefix matching (D160) | §10.5 | Done |
| O9 | ~~Embeddings: a column on the model's table, or a table per model?~~ Resolved: a table per model, one row per chunk (D161) | §10.5, §14.4 | Done |

---

## Document history

| Date | Change |
|---|---|
| 2026-09-29 | Initial draft |
| 2026-09-30 | D16 accepted: Apache-2.0 |
| 2026-09-30 | F2–F4 implemented: §4, §5, §7, §13.3, §13.8, §23 updated; D18–D23 added |
| 2026-09-30 | D18 accepted: minimum Go 1.26 |
| 2026-09-30 | F5 implemented: §5, §8 rewritten; D3 accepted; D24–D30 added; O1 resolved |
| 2026-09-30 | F6 implemented: §9 rewritten; principle 4 and D12 clarified; D31–D37 added; O7 opened |
| 2026-09-30 | F7 implemented: §5 and §10 rewritten; D5, D10 updated; D38–D50 added; O6 resolved |
| 2026-09-30 | F8 implemented: §11 rewritten; D51–D57 added; factories moved to F12 |
| 2026-09-30 | F9 implemented: §5, §10.1, §17.1 updated; D42 updated; D58–D62 added; O2 resolved; relation handles moved to v0.1.x |
| 2026-09-30 | F10 implemented: §5, §8.6, §9, §12.1, §17.1, §20 updated; D63–D68 added; O7 resolved |
| 2026-09-30 | F11 implemented: §4, §5, §6, §17 updated; D69–D73 added |
| 2026-09-30 | F12 implemented: §5, §11, §18 rewritten; D74–D79 added |
| 2026-09-30 | v0.1 release checks: §7, §11, §12.1, §17.1, §18 corrected against the code; D80–D82 added |
| 2026-09-30 | v0.1.1 relations: §10, §17.1 updated; D83–D87 added |
| 2026-09-30 | B1 cache implemented: §5, §13.7, §14 updated, §14.1 added; D88–D92 added |
| 2026-09-30 | B2 sessions and rate limiting implemented: §8.6, §12.1, §14 updated; D93–D95 added |
| 2026-09-30 | B3 authentication and authorization implemented: §5, §14, §15 updated; D96–D100 added; scaffolding moved to B14 |
| 2026-10-01 | B4 social login implemented: §5, §7 (APP_URL), §15 updated; D101–D103 added |
| 2026-10-01 | B5 queue implemented: §4, §5, §13.4, §14, §18 updated; D104–D108 added; O3 resolved |
| 2026-10-01 | B6 events implemented: §5, §13.4, §13.6 updated; D109–D111 added; O4 resolved |
| 2026-10-01 | B7 pub/sub listeners implemented: §4, §5, §13.5, §14, §18 updated; D112–D115 added |
| 2026-10-01 | B8 scheduler implemented: §4, §5, §13.3, §13.7, §17.2 updated; D116–D119 added |
| 2026-10-01 | B9 mail implemented: §4, §5, §14, §18 updated, §14.2 added; D120–D123 added |
| 2026-10-01 | B10 storage implemented: §4, §5, §14, §18 updated, §14.3 added; D124–D128 added; anetostest's APP_URL default is its own site |
| 2026-10-01 | B11 plugin system implemented: §5, §6, §7, §16 rewritten, §17 updated; D129–D135 added; D23 superseded; O5 resolved; `drivers/postmark` moved to `plugins/postmark` |
| 2026-10-01 | B12 test fakes implemented: §5, §18 updated; D136–D140 added |
| 2026-10-02 | B13 N+1 detection implemented: §4 (units of work), §10.3 updated; D141–D144 added |
| 2026-10-02 | B14 auth scaffolding implemented: §15, §17.1 updated; D145–D147 added |
| 2026-10-02 | v0.2 exit criteria checked: §5 (logging), §15, §17.1, §18 updated; D148–D152 added |
| 2026-10-02 | Search and AI planned for v0.3: §10.5 (search, database capabilities), §14 and §14.4 (AI) added; D153–D159, O8–O9 added |
| 2026-10-02 | S1 full-text search implemented: §10.5 rewritten; D153–D155 accepted, D160–D162 added; O8, O9 resolved |
| 2026-10-02 | A1 AI core implemented: §4, §5, §14 updated, §14.4 rewritten, §18 updated; D156–D158 accepted (drivers and conformance planned, A2), D163–D165 added |
| 2026-10-02 | A2 AI providers implemented: §5, §14, §14.4 updated; D156, D158 accepted in full; D166–D168 added |
| 2026-10-02 | R1 roles and permissions implemented: §5, §15, §17.2 updated; D169–D174 added |
| 2026-10-02 | A3 AI in the app implemented: §5, §6, §8.6, §12.1, §14.4, §15, §17.1 updated; D175–D179 added; files as model inputs to the backlog |
| 2026-10-02 | S2 vectors and hybrid search implemented: §5, §10.5, §14.4 updated; D159, D161 accepted (D161: models switch in place); D180–D184 added |
| 2026-10-03 | M1: the framework is named Anetos (`anetos.dev/anetos`); §5 updated (module path); D1 superseded; D185 added |
| 2026-10-03 | I1 internationalization designed: §10.6 and §14.5 added, §9 updated; D186–D195 added |
| 2026-10-03 | I1a times and dates implemented: §10.6, §13.7 (D116: the scheduler's default zone) |
| 2026-10-03 | I1b translations implemented: §9, §14.5 updated (the order per `LOCALE_URL` strategy, the device's choice before the user's preference, `?locale=` on pages, `/en/` canonical URLs, locale matching, the core catalog after English, `HTTPError.Key`, binding messages); D190 updated |
| 2026-10-03 | G1 Google Cloud Storage driver implemented: §3, §5 (layout), §14 (drivers table), §14.3 updated; D199 added |
| 2026-10-03 | I1c formatting and languages implemented: §14.5 updated (numbers, currencies, dates, relative times, `Dir`, `LanguageName`, `web.Alternates`, `lang:add` and `anetos.dev/locales`); D196–D198 added |
| 2026-10-06 | M2 docs site and anetos.dev built (Hugo, Hextra, Cloudflare Pages); §5 (module path) updated; D200, D201 added |
| 2026-10-06 | AU1 audit log and soft deletes designed: §10.7 added; D202–D209 added; the admin interface planned (D210) |
| 2026-10-06 | AD1 admin interface designed: §12.3 added; D211–D214 added (D211 supersedes D210's installation through `anetos add`) |
| 2026-10-06 | AD1a implemented: D213's form function is `Apply`; `admin.PermissionsOf` for roles in code; `make:admin` sets up roles (`rbac.ForApp`) unless the app does |
| 2026-10-06 | AD1b designed and implemented: §12.3 users and roles; D215–D220 added |
| 2026-10-06 | AD2 designed: §12.3 dashboard, activity, jobs and tasks (AD2a, D221–D223) and security (AD2b, D224–D226) |
| 2026-10-06 | AD2a implemented (`queue.CountFailed`, `queue.FindFailed`); AD2b implemented: §12.3 security; D224–D226 added (`ADMIN_CONFIRM`, package `qr`) |
| 2026-10-06 | AC1 (account settings) designed and implemented: §15 scaffolding; D227, D228 added |
| 2026-10-06 | M5 (build and deploy) designed and implemented: §17, §21; D229–D233 added; OpenAPI (M4) moved after the release (D232) |
| 2026-10-06 | M2 tutorial and M3 reference app: §18 (ActingAs); D234–D236 added |
| 2026-10-06 | M10 starter experience: §15 scaffolding, §17.1 updated; D237–D241 added (D237 replaces D150's `social.WithHomeURL`); M2 docs navigation: D242 |
| 2026-10-07 | Release plan changed: §12.2, §17.1 updated; D243 (supersedes D232; D9's kits move to v0.6), D244 (proposed) added |
| 2026-10-07 | M7 security: §20 rewritten (its CSP-helpers claim was wrong), §17.1, §17.2 updated; D245–D250 added |
| 2026-10-07 | M6 performance: §22 rewritten (budgets, the gate, the comparison); D251–D253 added |
| 2026-10-07 | §20, D249: CI's govulncheck runs each Go release at its latest patch (the minimum one ran go 1.26.0 and failed on fixed advisories) |
| 2026-10-07 | §11: MySQL and MariaDB tables are utf8mb4 (D254 added) |
| 2026-10-07 | v0.3 exit check: §8.5 (app error pages), §21 (readiness and migrations); D255–D258 added |
| 2026-10-07 | D249: Dependabot groups the Go updates of every module, examples included, in one pull request |
| 2026-10-08 | v0.4 AP1 (API project): §6, §8.5, §12.2, §17.1 updated; D259–D262 added |
| 2026-10-08 | v0.4 AP2 (API accounts): §12.2, §15 updated; D263–D268 added |
| 2026-10-08 | v0.4 AP3 (JSON CRUD): §8.2, §12.2 updated; D269 (typed results' status), D270–D274 added |
| 2026-10-08 | v0.4 AP4 (OpenAPI): §12.2 updated; D275–D280 added |
| 2026-10-08 | v0.4 AP5 (API docs and example): §12.2 updated; D281–D284 added |
| 2026-10-08 | v0.4 exit: §8.4, §12.2, §18 updated; D285–D290 added |
| 2026-10-09 | v0.5 started: CI's tests in parts (§23, D291) |
| 2026-10-09 | K1 (UI components): §12.2 updated; D244 accepted; D292–D297 added |
| 2026-10-09 | K2 (Pico, Bootstrap, Bulma kits): §12.1, §12.2, §17.1 updated; D298–D300 added |
| 2026-10-09 | K3 (Tailwind kit): §12.2, §17.1 updated; D301–D303 added |
| 2026-10-09 | K4 (switching kits): §12.2, §17.1 updated; D304–D306 added |
| 2026-10-10 | K5 (kit docs): §12.2 updated; D307 added |
| 2026-10-10 | M8a (API rules and files): §23 updated; D308, D309 added |
| 2026-10-10 | M8b-1 (constructing services): `ForApp` → `New` throughout; D310 added |
| 2026-10-10 | M8b-2 (settings): §7 updated; D311 added |
| 2026-10-10 | M8b-3 (logging in): §15 updated; D312 added |
| 2026-10-10 | M8b-4 (commands and the project): §12.2, §17 updated; D313 added |
| 2026-10-10 | M8b-4b (short command names): §17 updated; D314 added |
| 2026-10-10 | M8b-5 (the rest of the API), first part: names across §3, §4, §10, §13; D315 added |
| 2026-10-11 | M8b-5b (shapes and the API review's bugs): §10 (watched writes), §14 (ai), §16 (`HasListeners`), §18 (the test's transaction) details; D316 added |
| 2026-10-11 | M8b-6 (what a newcomer reads): D317 added |
| 2026-10-11 | M8c (community files): D318 added |
| 2026-10-11 | M1b (release plumbing): §23 (multi-module tags) updated; D319 added |
| 2026-10-11 | M2v (versioned docs): §23 (docs per version) added; D320 added |
| 2026-10-11 | M8d (neutral wording): §1 says what Anetos is; no framework as the model or the audience, in the text or the decision log's reasons; D321 added |
| 2026-10-24 | AX1a (coding agents' files, docs in the tool, check): §17.1 updated; D322–D324 added |
| 2026-10-24 | AX1b-1 (the app describes itself; llms.txt): §17.1 updated; D325, D326 added |
| 2026-10-24 | AX1b-2 (the MCP server): §17.1 updated; D327 added |
| 2026-10-25 | SC1a (the security check: settings and routes): §17.1, §17.2 and §20 updated; D328 added |
| 2026-10-25 | SC1b (the security check: code and dependencies): §17.1 and §20 updated; D329 added |
| 2026-10-25 | SC1c (the security check: the running site): §17.1 and §20 updated; D330 added |
| 2026-10-25 | AX1c-1 (the security check for coding agents): §17.1 updated; D331 added |
| 2026-10-25 | M9b (test coverage across the published modules): D332 added |
| 2026-10-26 | v0.6 planned with Samiul (`docs/planning/v06-plan.md`): §12.2's SPA-style part rewritten as frontends two ways; D333–D337 added. DR1 (removing v0.5's deprecations): §7, §23 updated; D338–D340 added |
| 2026-10-26 | V1 (Vite): §12.2 updated; D341–D345 added |
| 2026-10-26 | V2 (Inertia adapter): §12.2 updated; D346–D351 added |
| 2026-10-26 | TS1 (TypeScript types): §12.2 updated; D352–D356 added |
| 2026-10-26 | DOC1 (cloud platforms): §21 updated; D357–D360 added |
| 2026-10-27 | SP1 (login for SPAs): §12.2 updated; D361–D364 added |
| 2026-10-27 | SP2 (single-page apps in the project): §12.2 updated; D365–D369 added |
| 2026-10-27 | V3 (Inertia stacks) designed: §12.2 updated; D370–D376 added |
| 2026-10-27 | V3a (React) built: §12.2 updated (the components, `make:admin`, `css:use`, the agent files) |
| 2026-10-28 | V3b (Vue) built: §12.2 updated; D377–D378 added |
| 2026-10-28 | V3c (Svelte) built, and CI's frontend job: §12.2 updated; D379–D380 added |
| 2026-10-28 | V4a (the stacks' guides, the moves from templ, the concept page): §12.2 updated; D381 added |
| 2026-10-28 | V4b (four docs-only readers and the audit): D382–D384 added |
| 2026-12-08 | v0.7 planned (`v07-plan.md`): D385–D387 added |
| 2026-12-08 | L1 (the v0.6 readers' leftovers): §12.2 updated; D388–D390 added |
| 2026-12-08 | SP3 (SPA scaffolds) designed: §12.2 updated; D391–D397 added |
| 2026-12-08 | SP3 done: the React SPA as designed |
| 2026-12-08 | SP4a (the Vue SPA) designed: §12.2's SPA block; D398–D401 added |
| 2026-12-08 | SP4a done: the Vue SPA as designed |
| 2026-12-09 | SP4b (the Svelte SPA) designed: §12.2's SPA block; D402–D406 added |
| 2026-12-09 | SP4b done: the Svelte SPA as designed; §12.2 and D402 name the `#lib` imports (SvelteKit 3 has no `$lib`); after review96, D402 the caching of `app/immutable/`, D404 the loads after the check and the address after Back |
| 2026-12-09 | v0.7's K5 (kits for the frontends) designed: §12.2's block; D407–D412 added |
| 2026-12-09 | K5 done: the frontends' kits as designed; after review97, §12.2, D409, D411 and D412 name the components as built, Svelte's `Title` outside the kit, the `devDependencies` rule, the menu's closing and the required kits jobs |
| 2026-12-09 | v0.7's E7 (docs and exit check) designed: §12.2's block; D413–D417 added |
| 2026-12-09 | E7 done: the guides, translations, CI test, readers and audit as designed; D417 names `make:auth` on an older frontend |
| 2026-12-09 | R7a done: the generated inputs' labels as catalog keys (D418); after review99, the other fields' labels in rules' messages, the settings' `locale` and `time_zone` |
| 2026-12-09 | v0.7.0 released (R7b) |
| 2026-12-11 | O1 designed with Samiul: §15.1 organizations, teams and isolation added; D419–D439 added (D420, D424 and D425 change D170) |
| 2026-12-11 | RB1 (rbac for organizations) designed and built: §15.1's rbac part rewritten; D440–D445 added (D440 replaces D420's `AuthorizeOn` names with chains as scopes) |
| 2026-12-12 | DF1 (the data layer's filter mechanism) designed and built: §15.1's filter paragraph and D446–D451 added; after review101, `Similar`'s candidates, `WhereHas` in the running query's context, pivot links to hidden rows, `Upsert` on any filter and on primary keys, and pruning unfiltered |
| 2026-12-12 | OR1a (package `orgs`'s core) designed: D452–D460, OR1 split in two (Samiul's choices: the split, owners' and admins' powers, the admin until AD2) |
| 2026-12-12 | OR1b (the rest of package `orgs`) designed and built: D461–D464 (Samiul's choices: personal orgs created by the app, deleted in OR3; teams managed with a permission; audit entries by `orgs`) |
| 2026-12-12 | TK1 (API tokens limited to a resource) designed and built: D465–D468 (Samiul's choices: a resource only, none of the org's own data, deleted when the member leaves) |
| 2026-12-12 | OR2 (invitations) designed and built: D469–D474 (Samiul's choices: orgs sends the email, replaceable; the invitee's endpoints; an `orgs.invite` permission; the list by verified address) |
| 2026-12-12 | OR3 (transfer and deletion) designed and built: D475–D482 (Samiul's choices: proof in the step's own request, orgs sends the emails, sole orgs deleted with their user; after the review, proof, cooldown and emails for changes of owners) |
| 2026-12-12 | SC1 (checks for organizations) designed and built: D483–D488 (Samiul's choices: refuse SQL on owned tables at run time too, doctor checks seats, grants and schema, escape hatches as notes) |
| 2026-12-13 | E8 (v0.8's example, docs and exit check) designed and built: §15.1's examples and docs, D489–D494 (Samiul's choices: a web example, three guides, two readers and an audit) |
| 2026-12-13 | v0.9's generators designed (GEN1): §15.1's generators, D495–D502 (Samiul's choices: hooks in `make:auth`, three roles per resource kind, people, invitations and tokens on a resource's pages, orgs' own emails, children at any depth, open and shared kinds, GEN1 in two parts, the IDs GEN1–GEN3 and AD3) |
| 2026-12-13 | GEN1a (`make:orgs`, `make:auth`'s hooks) built (D503 added); GEN1b designed: D504–D508 (Samiul's choices: configurable child nesting, shallow by default, flag only; permissions per child kind; shared data by an org permission; resources created by owners and admins only) |
| 2026-12-13 | GEN1b (`make:crud --org`, `--parent`, `--nesting`) built: D509 (Samiul's choice: the web stack keeps the token card), D510–D512; review112's findings fixed, D513 |
| 2026-12-14 | The queue and cache conformance suites' window checks made stall-tolerant after a flaky MySQL Lease failure in CI's coverage job: D514; review113's findings fixed (a lock test's late release, mid-window checks, clock slack, `FailedAt` after a stall) |
| 2026-12-14 | GEN2 (the Inertia stacks' organizations) designed: D515, D516 (Samiul's choices: by framework, an `orgs` CI job per framework), D517–D522 |
| 2026-12-14 | GEN2a (the react stack's `make:orgs` and `make:crud --org`) built: D523–D527; review114's findings fixed; the slug field's `pattern` fixed in the web stack and `examples/orgs` |
| 2026-12-14 | GEN2b (the vue stack's organizations) built: D528 |
| 2026-12-14 | GEN2c (the svelte stack's organizations) built: D529 |
| 2026-12-14 | GEN3 (the SPAs' organizations) designed: D530–D537 |
| 2026-12-14 | GEN3a (the React SPA's organizations) built: D538–D541 |
| 2026-12-15 | GEN3b (the Vue SPA's organizations) built: D542 |
| 2026-12-15 | GEN3c (the Svelte SPA's organizations) built: D543–D546 |
| 2026-12-15 | AD3 (organizations in the admin) designed: D547–D551 |
| 2026-12-15 | AD3a (the admin's orgs pages) built: D552, D553 (after review120) |
| 2026-12-15 | AD3b (org-owned records in the admin, the wiring) designed: D554–D558 |
| 2026-12-15 | AD3b built: D559 |
| 2026-12-15 | E9 (docs and exit check) designed: D560–D564 |
| 2026-12-15 | E9a (the guides, the anetos-orgs skill, the translations, the upgrade guide) built |
| 2026-12-15 | E9b (the readers, the audit, the generated code's fixes): D565–D570 |
| 2026-12-15 | E9c (the readers' and the audit's docs) built: D570 (after review124) |
| 2026-12-16 | v0.9.0 released (R9); the road to v1.0 agreed (`v1-plan.md`): D571–D575 (R9c) |
