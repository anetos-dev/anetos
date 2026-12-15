---
title: Create a project
since: v0.3.0
group: "Your first app"
weight: 20
---

# Create a project

One command writes a working app: a home page in a styled layout,
sessions, CSRF protection, migrations, a queue, email, a test, and the
files to deploy it.

## Create it

```sh
anetos new blog
cd blog
```

`anetos new` writes the project, downloads its dependencies and
compiles its views. Its flags:

| Flag | Default | Meaning |
|---|---|---|
| `--db` | `sqlite` | `postgres` or `mysql` for a server database ([Choose a database](databases.md)) |
| `--stack` | `web` | `api` for an app that serves JSON only ([below](#an-api-instead)); `react`, `svelte` or `vue` for pages written as components ([below](#pages-in-react-vue-or-svelte)) |
| `--css` | `anetos` | The CSS framework: `anetos`, the starter theme; `none`, components without classes and an almost empty stylesheet, for your own CSS; `pico`, `bootstrap` or `bulma`, components in that framework's markup, with its files; `tailwind`, components with Tailwind CSS's classes, compiled by `anetos dev` ([Style your app](../guides/styling.md#7-or-start-with-a-css-framework)). With `--stack=react`, `vue` or `svelte`, or `--frontend`, the frontend's components, with the framework from npm ([step 9](../guides/styling.md#9-style-a-react-vue-or-svelte-frontend)) |
| `--module` | the folder's name | The Go module path, such as `github.com/you/blog` |
| `--frontend` | none | With `--stack=api`: `react`, `vue` or `svelte`, a single-page app the binary serves at `/` ([below](#an-api-instead)) |
| `--vite` | none | A frontend that Vite builds, in TypeScript (`--vite` or `--vite=ts`) or JavaScript (`--vite=js`): the web stack's layout loads it, an API project serves it at `/`. Not with `--frontend` or the react, vue and svelte stacks |
| `--skip-install` | off | Write the files only: no downloading the dependencies, generating code or installing the frontend's packages |
| `--no-agent` | off | No files for coding agents (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, the skills); [`agent:install`](../reference/cli.md#anetos-agentinstall-and-agentupdate) writes them later |

## Run it

```sh
go run . migrate     # create the tables the framework uses
go tool anetos dev   # http://localhost:8080
```

`migrate` creates the database (for SQLite, `database/app.db`) and the
tables of sessions, the cache and the queue. `anetos dev` builds and
runs the app, and rebuilds it when you save a file: the page in your
browser reloads by itself. Keep it running in a terminal of its own.
If another program has port 8080, change it in `.env`: `HTTP_ADDR=:8081`,
and `APP_URL=http://localhost:8081`, the address links in emails and
login callbacks use.

Open http://localhost:8080: a welcome page, in light or dark like your
system. Edit `views/home.templ` and save to see it change; its text is
in `locales/en/app.yaml`, ready for other languages.

## The app's commands

The app is one program with commands. `go run . help` lists them:

```sh
go run . help          # every command
go run . route:list    # the URLs and their handlers
go run .               # run: the web server, the queue's workers and the scheduler
```

In production, the built binary takes the same commands
(`./bin/blog migrate`).

## An API instead

`--stack=api` writes an app that serves JSON only, for a
mobile app or a front end built separately:

```sh
anetos new shop --stack=api
cd shop
go run . migrate
go tool anetos dev   # http://localhost:8080/api/v1
```

It has the same database, queue, mail, storage, scheduler, plugins and
deploy files, but no views, static files, sessions or CSRF protection.
Its routes are in `routes/api.go`, under `/api/v1`; `GET /api/v1`
answers:

```json
{"name":"shop","message":"Welcome to the Shop API."}
```

Every error is JSON problem details, whatever the client accepts (a
missing URL's 404 too). Browsers on other origins may call the API once
`HTTP_CORS_ORIGINS` in `.env` lists them, such as
`http://localhost:5173`. `make:handler` writes JSON handlers in such a
project, `make:auth` accounts that log in with API tokens
([Add accounts to an API](../guides/api-accounts.md)), and `make:crud`
JSON endpoints for a model ([Add pages for a model](crud.md#in-an-api-project)).

With `--frontend=react`, `--frontend=vue` or `--frontend=svelte`
(since v0.7), the project also has a React, Vue or Svelte single-page
app that the binary serves at `/`, for which `make:auth` and
`make:crud` write pages too; React's needs Node.js 22.22 or later,
Svelte's 22.17 or later. See [Build a single-page
app](../guides/spa.md).

`openapi.json` describes the API in OpenAPI 3.1, for clients and tools,
and the app serves it at `/api/v1/openapi.json`. `make:auth` and
`make:crud` update it; after changing a route or a handler yourself,
run `go run . openapi`: a test in `main_test.go` fails until you do
([Describe an API with OpenAPI](../guides/openapi.md)).

## Pages in React, Vue or Svelte

`--stack=react`, `--stack=vue` and `--stack=svelte` keep the web stack's
Go side (routes, handlers, sessions, validation) and write the pages as
React, Vue or Svelte components in TypeScript, which [Inertia](../guides/inertia.md#start-a-project-with-it)
renders in the browser with the props the handlers send. It needs
Node.js 20.19 or 22.12 or later, for the frontend's packages and build:

```sh
anetos new shop --stack=react   # or --stack=vue, --stack=svelte
cd shop
go run . migrate
go tool anetos dev   # http://localhost:8080
```

The components are in `frontend/src/pages`; `make:auth` and `make:crud`
write theirs there too. [Build pages in React](../guides/react.md),
[in Svelte](../guides/svelte.md) and [in Vue](../guides/vue.md) add a
page of your own; [Frontends](../concepts/frontends.md) compares the
stacks.

Next: [Project structure](project-structure.md).
