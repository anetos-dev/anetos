---
title: Build a single-page app in Vue
since: v0.7.0
group: "Frontends"
weight: 181
---

# Build a single-page app in Vue

`anetos new --stack=api --frontend=vue` gives an API project a
single-page app (SPA) in Vue, with single-file components in TypeScript
and [Vue Router](https://router.vuejs.org): the browser renders every
page, which calls the API with a client generated from the handlers' Go
types. The app's binary embeds the built SPA and serves it at `/`, so
the API and its pages are one origin and one thing to deploy. The SPA
logs in with the session cookie, and `make:auth` and `make:crud` write
its pages.

This guide adds an archive to a notes app: an endpoint in Go that
archives a note, a page that lists the archived ones, a button that
calls the endpoint, and a test.

## Before you start

- Go 1.26 and Node.js 20.19 or 22.12 or later, with npm.
- A notes app with accounts:

```sh
anetos new notes --stack=api --frontend=vue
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

| File | Holds |
|---|---|
| `app/handlers/`, `routes/` | The API: `make:crud`'s `notes.go` in each, `make:auth`'s `auth.go` |
| `frontend/src/main.ts` | The entry: starts loading the language, guards the routes (`guardRoutes`), mounts `App.vue` with the router |
| `frontend/src/App.vue` | The root: nothing until the language's messages load, then the page (inside `AuthGate`, which says when the API can't be reached) |
| `frontend/src/router.ts` | The pages by path, inside the `Layout`: `make:auth` and `make:crud` add theirs before `NotFound`'s catch-all, the last |
| `frontend/src/Layout.vue` | The header and its links (`NavLink`), a page's notice, the page, the footer's language links |
| `frontend/src/pages/` | The pages: `Home.vue`, `NotFound.vue`, `Notes/Index.vue`, `Show.vue`, `Form.vue`, `Auth/…` |
| `frontend/src/components/ui/`, `theme.css` | The components the pages are made of, a file each, all exported by `index.ts` (`PageHeader`, `Card`, `Field`, `Input`, `Button`, `Table`, `Pagination`…), and their stylesheet, in the CSS framework of `--css` (step 7) |
| `frontend/src/components/Form.vue`, `form.ts` | `Form`: sends its fields to the API and gives its slot the API's errors by field (`v-slot="{ errors, processing }"`) |
| `frontend/src/api.ts` | `api`, the client, which sends the page's language; `errorText(err)`, `isStatus(err, 404)` |
| `frontend/src/auth.ts` | `useAuth()`, and `guardRoutes`, which checks each route's `meta` |
| `frontend/src/i18n.ts` | `useT()` for the app's catalogs, `useI18n()` (the language), `useFormat()` for numbers and dates |
| `frontend/src/notice.ts`, `title.ts` | `useNotice()`: a message for this page or the next; `useTitle(() => …)`: the browser's title |
| `frontend/src/types/` | Written by `go run . types`: `api.ts` (the client and the handlers' types), `messages/` (the catalogs) |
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
`api.notes.archive({ id })` into `frontend/src/types/api.ts`, typed by
`NoteID` and `NoteResponse`. Run `go run . openapi` too, which updates
`openapi.json`: the generated test checks it.

### 3. Write a page

The list endpoint filters and sorts already (`make:crud`'s `NoteList`:
`?archived=true&sort=-updated_at`, exact values only). For what it
lacks (a range, a search), add a field to `NoteList` and a `Where` for
it in `Index` ([Queries](queries.md)), or an endpoint as in step 2. Add
`frontend/src/pages/Notes/Archive.vue`:

```vue
<!-- illustrative: frontend/src/pages/Notes/Archive.vue -->
<script setup lang="ts">
// Notes/Archive lists the archived notes, the last changed first.
import { ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api, errorText } from '../../api'
import { Empty, Flash, PageHeader, Table } from '../../components/ui'
import { useI18n, useT } from '../../i18n'
import { useTitle } from '../../title'
import type { PageNoteResponse } from '../../types/api'

const t = useT()
const { locale } = useI18n()
const page = ref<PageNoteResponse>()
const failure = ref('')
useTitle(() => t('notes.archive.title'))

// Again when the language changes: the API's text follows it.
watch(
  locale,
  async () => {
    try {
      page.value = await api.notes.index({ archived: true, sort: '-updated_at' })
    } catch (err) {
      failure.value = errorText(err)
    }
  },
  { immediate: true },
)
</script>

<template>
  <PageHeader :title="t('notes.archive.title')" />
  <Flash v-if="failure" tone="error">{{ failure }}</Flash>
  <Empty v-if="page && page.total === 0" :text="t('notes.archive.none')" />
  <Table v-else-if="page">
    <tbody>
      <tr v-for="note in page.data" :key="note.id">
        <td>
          <RouterLink :to="`/notes/${note.id}`">{{ note.title }}</RouterLink>
        </td>
      </tr>
    </tbody>
  </Table>
</template>
```

Route it in `frontend/src/router.ts`, before `NotFound`'s, and link it
from the header in `Layout.vue`:

```ts
// illustrative: frontend/src/router.ts
import NotesArchive from './pages/Notes/Archive.vue'
// …
      { path: 'archive', component: NotesArchive },
      { path: ':path(.*)*', component: NotFound },
```

```vue
<!-- illustrative: frontend/src/Layout.vue -->
<NavLink to="/archive" :label="t('notes.archive.title')" />
```

- **The path** is `/archive`, not `/notes/archive`: `NavLink` marks a
  link as the current page on the paths under it too, so under
  `/notes/` the Notes link would be marked as well.
- **The types** come from Go: `PageNoteResponse` is `db.Page[NoteResponse]`,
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

`go run . types` writes the catalogs into `frontend/src/types/messages`,
which `useT()` reads (`anetos dev` keeps them current). Vue escapes what
`{{ }}` prints, so a title holding `<script>` shows as text; don't
write user data with `v-html`
([Protect your app in the browser](browser-security.md#5-show-what-users-typed-as-text-xss)).

### 4. Call the endpoint

In `frontend/src/pages/Notes/Show.vue`, a button archives the note,
then goes to the archive with a message the layout shows:

```ts
// illustrative: frontend/src/pages/Notes/Show.vue, beside remove()
async function archive() {
  try {
    await api.notes.archive({ id: id.value })
    await show(t('notes.archive.done'), '/archive')
  } catch (err) {
    failure.value = errorText(err)
  }
}
```

```vue
<!-- illustrative: in the PageHeader's Cluster -->
<Button v-if="!item.archived" type="button" variant="secondary" @click="archive">{{ t('notes.archive.action') }}</Button>
```

`show` is `useNotice()`'s: the message, on the page it goes to. A
failed call throws an `ApiError` with the API's problem details:
`errorText` gives its message, `isStatus(err, 404)` tests its status. A
form sends its fields with `Form` and shows a 422's errors by field, as
`make:crud`'s `Notes/Form.vue` does.

### 5. Let only logged-in users in

`make:crud`'s endpoints are open to every client. Move them behind the
login: remove `Notes(api)` from `routes/api.go`, and in `routes/auth.go`:

```go
// illustrative: routes/auth.go, after loggedIn := …
Notes(loggedIn) // the notes, for logged-in users only
```

Then `go run . openapi`: the document says these routes need a login
now. The `loggedIn` group takes the SPA's session cookie, and other
clients' API tokens. Then guard the pages, in `router.ts`: a route's `meta`
says who may see it, and `guardRoutes` checks it before each page, once
the API has said who is logged in. `meta: { user: true }` sends a
visitor to the login page, and back after logging in (`meta: { guest:
true }` is a visitor's page, such as the login):

```ts
// illustrative: frontend/src/router.ts
{ path: 'notes', component: NotesIndex, meta: { user: true } },
{ path: 'archive', component: NotesArchive, meta: { user: true } },
```

(and `notes/new`, `notes/:id`, `notes/:id/edit` the same way). The
guard is for the visitor; the route's group is what keeps the data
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
SPA's build, whose `vue-tsc` type-checks every page against the client.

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
API's endpoints and the SPA's pages, in `frontend/src/pages/Orgs` and
`pages/Org`. `make:crud … --org` adds data an org owns, with roles on
each row, and `--parent` its children:

```bash
go tool anetos make:orgs
go tool anetos make:crud Project name:string --org
go tool anetos make:crud Task title:string --parent=Project
go run . migrate
```

[Generate organizations](organizations-generated.md#vue-spa) and
[Generate an org's data](org-data-generated.md#react-and-vue-spas) say
what they write in the Vue SPA.

## Complete example

`anetos new --stack=api --frontend=vue` with `make:auth` and
`make:crud` is the complete example: its pages and tests are the
patterns above.

## How it works

- **Routing.** Vue Router's `createWebHistory` takes `router.ts`; the
  app answers a browser's request for any page's path with
  `index.html` (`vite.SPA`), and the router shows the page.
- **Data.** A page fetches what it shows with the client, in a
  `watch` that runs again when what it depends on changes (the route's
  parameters, the language). The client sends the session cookie, and
  the `XSRF-TOKEN` cookie back in the `X-XSRF-TOKEN` header, so the
  API's CSRF check passes ([Log in from your SPA](spa-login.md)).
- **The login.** `guardRoutes` asks the API who is logged in (`GET
  /api/v1/me`) before the first page, then checks each route's `meta`.
  `AuthGate` shows the API's failure, with a button to try again,
  when it can't be reached.
- **Text.** The catalogs are the app's, as the Go code's; `useT()`
  formats a key's message with `{placeholders}` and plural forms, as
  `i18n.T` does. `App.vue` shows nothing until the language's messages
  have loaded.

What `make:auth` and `make:crud` change in `main.ts`, `App.vue`,
`router.ts` and `Layout.vue` they find by the shape `anetos new` wrote;
where your changes moved it, they say what to add by hand.

## Testing it

See step 8. The Go tests check the API; the type check catches a page
that calls an endpoint or reads a field that isn't there. Test the
pages in a browser with the tools of your choice (Playwright, Vitest
with Vue Test Utils), against `anetos dev` or the built binary.

## Common problems

| Problem | Cause | Fix |
|---|---|---|
| The type check says `api.notes.archive` doesn't exist | `frontend/src/types` is older than the Go code | `go run . types` (`anetos dev` does after each build) |
| `TestOpenAPI` fails after adding an endpoint | `openapi.json` is older than the routes | `go run . openapi` |
| The pages answer 401 after step 5 | Logged out, or the page's origin isn't in `HTTP_SPA_ORIGINS` | Log in; open Vite's address, http://localhost:5173, which `.env` lists |
| A key shows instead of its text (`notes.archive.title`) | It isn't in `locales/en/`, or the catalogs weren't written again | Add it; `go run . types` |
| A page shows the last language's data after switching | It fetched once, not again when `locale` changed | Watch `useI18n().locale` too, as `Archive.vue` does |

## Next steps

- [Build a single-page app](spa.md): what every SPA shares, the plain
  Vite SPA, and an SPA elsewhere.
- [Log in from your SPA with a session cookie](spa-login.md).
- [Generate TypeScript types for the frontend](typescript.md): the
  client and its options.
- [Build pages in Vue](vue.md): Vue pages that the Go app renders with
  Inertia, instead of an SPA.
- [Frontends](../concepts/frontends.md): the ways Anetos serves a
  frontend, and how to choose.
