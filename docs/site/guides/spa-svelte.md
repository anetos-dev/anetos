---
title: Build a single-page app in Svelte
since: v0.7.0
group: "Frontends"
weight: 180
---

# Build a single-page app in Svelte

`anetos new --stack=api --frontend=svelte` gives an API project a
single-page app (SPA) in Svelte 5 and TypeScript, with
[SvelteKit](https://svelte.dev/docs/kit) in SPA mode: the browser
renders every page (none is rendered on a server), which calls the API
with a client generated from the handlers' Go types. The app's binary
embeds the built SPA and serves it at `/`, so the API and its pages are
one origin and one thing to deploy. The SPA logs in with the session
cookie, and `make:auth` and `make:crud` write its pages.

This guide adds an archive to a notes app: an endpoint in Go that
archives a note, a page that lists the archived ones, a button that
calls the endpoint, and a test.

## Before you start

- Go 1.26 and Node.js 22.17 or later (SvelteKit 3), with npm.
- A notes app with accounts:

```sh
anetos new notes --stack=api --frontend=svelte
cd notes
go tool anetos make:auth
go tool anetos make:crud Note title:string body:text archived:bool
go run . migrate
go tool anetos dev   # the SPA at http://localhost:5173
```

`anetos dev` runs the app (`127.0.0.1:8080`) and Vite, whose address,
**http://localhost:5173**, is the one to open: it serves the SPA with
hot reload and forwards `/api` to the app. It also rebuilds the app when
Go code changes, and writes the client again (`go run . types`). See
[Build a single-page app](spa.md#2-run-it) for the addresses.

## Steps

### 1. Know where things are

SvelteKit has no route table: a page is a folder of `src/routes`, whose
`+page.svelte` shows it and `+page.ts` loads its data. The modules in
`src/lib` are imported as `#lib/...` (`package.json`'s `imports`).

| File | Holds |
|---|---|
| `app/handlers/`, `routes/` | The API: `make:crud`'s `notes.go` in each, `make:auth`'s `auth.go` |
| `frontend/vite.config.ts` | SvelteKit's settings (`sveltekit({...})`): the build into `public/spa`, `index.html` for every path, Vite's forwarding of `/api` |
| `frontend/src/routes/+layout.ts`, `+layout.svelte` | SPA mode and the language's messages, which every page waits for; the header and its links (`NavLink`), a page's notice, the page, the footer's language links |
| `frontend/src/routes/notes/` | `make:crud`'s pages: the list (`+page.svelte`, `+page.ts`), `new/`, `[id]/` and `[id]/edit/`, and `Form.svelte` |
| `frontend/src/routes/(user)/`, `(guest)/` | `make:auth`'s pages: a logged-in user's (`account/`) and a visitor's (`login/`, `register/`, `forgot-password/`); the group isn't in the URL |
| `frontend/src/routes/+error.svelte` | The page of a path no folder takes, or of the API's failure |
| `frontend/src/lib/components/ui/`, `theme.css` | The components the pages are made of, a file each, all exported by `index.ts` (`PageHeader`, `Card`, `Field`, `Input`, `Button`, `Table`, `Pagination`, `Title`…), and their stylesheet, in the CSS framework of `--css` (step 7) |
| `frontend/src/lib/components/Form.svelte`, `form.ts` | `Form`: sends its fields to the API and gives its snippet the API's errors by field (`{#snippet children({ errors, processing })}`) |
| `frontend/src/lib/api.ts`, `load.ts` | `api`, the client, which sends the page's language; `errorText(err)`, `isStatus(err, 404)`; `failed(err)`, which ends a `load` with the API's error |
| `frontend/src/lib/auth.svelte.ts` | `useAuth()`, and `requireUser` and `guestOnly`, which the groups' `+layout.ts` call |
| `frontend/src/lib/i18n.svelte.ts`, `notice.svelte.ts` | `useT()` for the app's catalogs, `useFormat()` for numbers and dates; `useNotice()`: a message for this page or the next |
| `frontend/src/lib/types/` | Written by `go run . types`: `api.ts` (the client and the handlers' types), `messages/` (the catalogs) |
| `locales/en/` | The text: `spa.yaml` (the layout, home and error pages), `spa-auth.yaml` (the account pages), `notes.yaml`, and `auth.yaml`, the API's messages and emails |

### 2. Add an endpoint in Go

Add `app/handlers/archive.go`:

```go
// illustrative: app/handlers/archive.go
package handlers

import (
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/web"

	"notes/app/models"
)

// Archive marks a note archived, and answers it.
func (Notes) Archive(c *web.Ctx, in NoteID) (NoteResponse, error) {
	row, err := db.Find[models.Note](c, in.ID)
	if err != nil {
		return NoteResponse{}, err
	}
	row.Archived = true
	if err := db.Update(c, &row); err != nil {
		return NoteResponse{}, err
	}
	return noteResponse(row), nil
}
```

`NoteID` (the `{id}` of the path), `NoteResponse` (what the API answers
of a note) and `noteResponse` are `make:crud`'s. Route it in
`routes/notes.go`, with a name:

```go
// illustrative: routes/notes.go
r.Post("/notes/{id}/archive", web.H(h.Archive)).Name("notes.archive")
```

The client gets a function named after the route: `go run . types`
(which `anetos dev` runs after each build) writes
`api.notes.archive({ id })` into `frontend/src/lib/types/api.ts`, typed by
`NoteID` and `NoteResponse`. Run `go run . openapi` too, which updates
`openapi.json`: the generated test checks it.

### 3. Write a page

The list endpoint filters and sorts already (`make:crud`'s `NoteList`:
`?archived=true&sort=-updated_at`, exact values only). For what it
lacks (a range, a search), add a field to `NoteList` and a `Where` for
it in `Index` ([Queries](queries.md)), or an endpoint as in step 2. The page `/archive` is the folder
`frontend/src/routes/archive/`: its `+page.ts` loads the notes,

```ts
// illustrative: frontend/src/routes/archive/+page.ts
import { api } from '#lib/api.js'
import { failed } from '#lib/load.js'
import type { PageLoad } from './$types'

// The archived notes, the last changed first.
export const load: PageLoad = async ({ parent }) => {
  await parent() // the layouts' loads first: in (user)/, the login check
  try {
    return { page: await api.notes.index({ archived: true, sort: '-updated_at' }) }
  } catch (err) {
    failed(err)
  }
}
```

and its `+page.svelte` shows them:

```svelte
<!-- illustrative: frontend/src/routes/archive/+page.svelte -->
<script lang="ts">
  // Archive lists the archived notes, from +page.ts.
  import { Empty, PageHeader, Table, Title } from '#lib/components/ui/index.js'
  import { useT } from '#lib/i18n.svelte.js'
  import type { PageProps } from './$types'

  let { data }: PageProps = $props()
  const t = useT()
</script>

<Title text={t('notes.archive.title')} />
<PageHeader title={t('notes.archive.title')} />
{#if data.page.total === 0}
  <Empty text={t('notes.archive.none')} />
{:else}
  <Table>
    <tbody>
      {#each data.page.data as note (note.id)}
        <tr>
          <td><a href="/notes/{note.id}">{note.title}</a></td>
        </tr>
      {/each}
    </tbody>
  </Table>
{/if}
```

Link it from the header, in `frontend/src/routes/+layout.svelte`:

```svelte
<!-- illustrative: frontend/src/routes/+layout.svelte -->
<NavLink to="/archive" label={t('notes.archive.title')} />
```

- **The path** is `/archive`, not `/notes/archive`: `NavLink` marks a
  link as the current page on the paths under it too, so under
  `/notes/` the Notes link would be marked as well.
- **The data** comes with the page: SvelteKit runs `load` before
  showing it, and again when the language changes, so the API's text
  follows. `failed(err)` shows `+error.svelte` with the API's error (a
  missing note's 404 as the missing page). Plain `<a>` links are
  SvelteKit's: it routes them without reloading the app.
- **The types** come from Go: `data.page` is `db.Page[NoteResponse]`,
  and `api.notes.index` takes `NoteList`'s fields. A field renamed in
  Go fails the build's type check.
- **The text** comes from `locales/`. Add the keys to
  `locales/en/notes.yaml`, under `notes:`:

```yaml
  archive:
    title: "Archive"
    none: "No archived notes."
    action: "Archive"
    done: "Note archived."
```

`go run . types` writes the catalogs into `frontend/src/lib/types/messages`,
which `useT()` reads (`anetos dev` keeps them current). Svelte escapes
what `{ }` prints, so a title holding `<script>` shows as text; don't
write user data with `{@html}`
([Protect your app in the browser](browser-security.md#5-show-what-users-typed-as-text-xss)).

### 4. Call the endpoint

In `frontend/src/routes/notes/[id]/+page.svelte`, a button archives the
note, then goes to the archive with a message the layout shows:

```svelte
<!-- illustrative: frontend/src/routes/notes/[id]/+page.svelte -->
<script lang="ts">
  // … beside remove()
  async function archive() {
    try {
      await api.notes.archive({ id: data.item.id })
      await notice.show(t('notes.archive.done'), '/archive')
    } catch (err) {
      failure = errorText(err)
    }
  }
</script>

<!-- … in the PageHeader's Cluster -->
{#if !data.item.archived}
  <Button type="button" variant="secondary" onclick={archive}>{t('notes.archive.action')}</Button>
{/if}
```

`notice` is `useNotice()`: `show` sets the message, on the page it goes
to. A failed call throws an `ApiError` with the API's problem details:
`errorText` gives its message, `isStatus(err, 404)` tests its status. A
form sends its fields with `Form` and shows a 422's errors by field, as
`make:crud`'s `notes/Form.svelte` does.

### 5. Let only logged-in users in

`make:crud`'s endpoints are open to every client. Move them behind the
login: remove `Notes(api)` from `routes/api.go`, and in `routes/auth.go`:

```go
// illustrative: routes/auth.go, after loggedIn := …
Notes(loggedIn) // the notes, for logged-in users only
```

Then `go run . openapi`: the document says these routes need a login
now. The `loggedIn` group takes the SPA's session cookie, and other
clients' API tokens. Then guard the pages: a folder says who may see its
pages. Move `notes/` and `archive/` into `frontend/src/routes/(user)/`,
whose `+layout.ts` sends a visitor to the login page, and back after
logging in (`(guest)/` is a visitor's: a logged-in user goes to the
account). The group isn't in the URL: `(user)/archive` is still
`/archive`. A page's `load` that awaits `parent()` first, as these do,
runs after the check.

The guard is for the visitor; the route's group is what keeps the data
out. `useAuth()` gives the logged-in user to a page. For notes that are
each their user's, see [Build an API](../getting-started/build-an-api.md).

### 6. Add a language

```sh
go tool anetos locale:add bn
```

copies the framework's and the SPA's translations (`spa.yaml`,
`spa-auth.yaml`, and the API's `auth.yaml`) into `locales/bn/`; translate
your own (`app.yaml`, `notes.yaml`) with the same keys, and `go run . locale:check`
lists what's left. The footer then links to the other languages. The
page's language is the one chosen there (kept in the browser), else the
browser's, else `APP_LOCALE`; the client sends it as `Accept-Language`,
so the API's messages and the emails it sends are in it too. A
validation message names a field by its catalog word
(`notes.labels.title`, "title" in English): translate the `labels:`
block too (`labels: {title: "শিরোনাম"}` under `notes:` in
`locales/bn/notes.yaml`). See [Translate your
app](translations.md).

### 7. Pick the look

`anetos new` writes the starter theme; `--css` picks Pico, Bootstrap,
Bulma, Tailwind CSS or none instead, and `go tool anetos css:use
bootstrap` switches an existing SPA. The pages use the components, with
no classes of their own, so every page takes the new look. See [Style
your app](styling.md#9-style-a-react-vue-or-svelte-frontend).

### 8. Test it

The tests are Go, and need neither Node nor a build. `make:auth`'s
`auth_test.go` has `authRegister`, which registers a user and sends her
token with the requests that follow. Add `archive_test.go`:

```go
// illustrative: archive_test.go
package main

import (
	"fmt"
	"net/http"
	"testing"

	"anetos.dev/anetos/anetostest"

	"notes/app/handlers"
)

func TestArchive(t *testing.T) {
	app, _ := authRegister(t) // ada, logged in with her token
	var note handlers.NoteResponse
	app.PostJSON("/api/v1/notes", map[string]any{"title": "Old", "body": "Text"}).AssertCreated().JSON(&note)
	path := fmt.Sprintf("/api/v1/notes/%d/archive", note.ID)
	app.PostJSON(path, nil).AssertOK().AssertJSONPath("archived", true)
	app.GetJSON("/api/v1/notes?archived=true").AssertOK().AssertJSONPath("total", 1)

	guest := anetostest.New(t, setup)
	guest.PostJSON(path, nil).AssertStatus(http.StatusUnauthorized)
}
```

With the notes behind the login (step 5), `make:crud`'s `TestNotes`
answers 401: log in first, as its comment says (`app, _ :=
authRegister(t)` in place of `app := anetostest.New(t, setup)`, and drop
the `anetostest` import it no longer uses). `TestOpenAPI` checks that
`openapi.json` is current. `go tool anetos check` runs the tests and the
SPA's build, whose `svelte-check` type-checks every page against the client.

### 9. Build it

```sh
go tool anetos build   # bin/notes
```

It type-checks and builds the SPA into `public/spa`, then the binary,
which embeds it and serves it at `/` (`vite.SPA` in `main.go`). In
production, `HTTP_SPA_ORIGINS` and `AUTH_CLIENT_URL` name `APP_URL`'s
origin (`deploy/production.env.example`). See [Build a single-page
app](spa.md#5-build-for-production) and [Deploy](deployment.md).

### 10. Add organizations

`make:orgs` (since v0.9) gives the app organizations: the user's orgs, an org's
members, teams and settings, invitations, transfer and deletion: the
API's endpoints and the SPA's pages, as SvelteKit folders under
`frontend/src/routes/(user)/orgs`. `make:crud … --org` adds data an org
owns, with roles on each row, and `--parent` its children:

```bash
go tool anetos make:orgs
go tool anetos make:crud Project name:string --org
go tool anetos make:crud Task title:string --parent=Project
go run . migrate
```

[Generate organizations](organizations-generated.md#svelte-spa) and
[Generate an org's data](org-data-generated.md#svelte-spa) say what they
write in the Svelte SPA.

## Complete example

`anetos new --stack=api --frontend=svelte` with `make:auth` and
`make:crud` is the complete example: its pages and tests are the
patterns above.

## How it works

- **SPA mode.** `src/routes/+layout.ts` turns server rendering and
  prerendering off, and `adapter-static` builds the pages into
  `public/spa` with `index.html` as the page of every path; the app
  answers a browser's request for any page's path with it
  (`vite.SPA`), and SvelteKit's router shows the page. Its files are
  under `app/` (`appDir`), whose hashed `app/immutable/` the app caches
  for a year.
- **Data.** A page's `+page.ts` fetches what it shows with the client;
  SvelteKit runs it again when what it reads of the URL (`url`,
  `params`) or the language changes. The client sends the session
  cookie, and the `XSRF-TOKEN` cookie back in the `X-XSRF-TOKEN`
  header, so the API's CSRF check passes ([Log in from your
  SPA](spa-login.md)).
- **The login.** The first check asks the API who is logged in (`GET
  /api/v1/me`); the groups' `+layout.ts` then guard their pages.
- **Text.** The catalogs are the app's, as the Go code's; `useT()`
  formats a key's message with `{placeholders}` and plural forms, as
  `i18n.T` does. `typescript.Config.Dir` in `main.go` writes the types
  into `src/lib/types`.

What `make:auth` and `make:crud` change in `+layout.svelte` (the
header's links) they find by the shape `anetos new` wrote; where your
changes moved it, they say what to add by hand.

## Testing it

See step 8. The Go tests check the API; the type check catches a page
that calls an endpoint or reads a field that isn't there. Test the
pages in a browser with the tools of your choice (Playwright, Vitest
with Testing Library), against `anetos dev` or the built binary.

## Common problems

| Problem | Cause | Fix |
|---|---|---|
| The type check says `api.notes.archive` doesn't exist | `frontend/src/lib/types` is older than the Go code | `go run . types` (`anetos dev` does after each build) |
| `TestOpenAPI` fails after adding an endpoint | `openapi.json` is older than the routes | `go run . openapi` |
| The pages answer 401 after step 5 | Logged out, or the page's origin isn't in `HTTP_SPA_ORIGINS` | Log in; open Vite's address, http://localhost:5173, which `.env` lists |
| A page under `(user)/` calls the API before the login check, and shows its 401 | Its `load` doesn't await `parent()` first | `await parent()` at the start of the `load` |
| `Cannot find module '$lib/…'` | SvelteKit 3 has no `$lib` | Import `#lib/…` |

## Next steps

- [Build a single-page app](spa.md): what every SPA shares, the plain
  Vite SPA, and an SPA elsewhere.
- [Log in from your SPA with a session cookie](spa-login.md).
- [Generate TypeScript types for the frontend](typescript.md): the
  client and its options.
- [Build pages in Svelte](svelte.md): Svelte pages that the Go app
  renders with Inertia, instead of an SPA.
- [Frontends](../concepts/frontends.md): the ways Anetos serves a
  frontend, and how to choose.
