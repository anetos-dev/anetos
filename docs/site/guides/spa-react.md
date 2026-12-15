---
title: Build a single-page app in React
since: v0.7.0
group: "Frontends"
weight: 179
---

# Build a single-page app in React

`anetos new --stack=api --frontend=react` gives an API project a
single-page app (SPA) in React and TypeScript, with
[React Router](https://reactrouter.com): the browser renders every page,
which calls the API with a client generated from the handlers' Go
types. The app's binary embeds the built SPA and serves it at `/`, so
the API and its pages are one origin and one thing to deploy. The SPA
logs in with the session cookie, and `make:auth` and `make:crud` write
its pages.

This guide adds an archive to a notes app: an endpoint in Go that
archives a note, a page that lists the archived ones, a button that
calls the endpoint, and a test.

## Before you start

- Go 1.26 and Node.js 22.22 or later (React Router 8), with npm.
- A notes app with accounts:

```sh
anetos new notes --stack=api --frontend=react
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

The notes are the app's, not each user's: `make:crud`'s endpoints let
every client read and change all of them, and step 5 puts them behind
the login, for every logged-in user. To keep a user's notes to
themselves, give the model a user and check it in the handlers, or give
the app organizations (step 10).

## Steps

### 1. Know where things are

| File | Holds |
|---|---|
| `app/handlers/`, `routes/` | The API: `make:crud`'s `notes.go` in each, `make:auth`'s `auth.go` |
| `frontend/src/main.tsx` | The entry: the router, inside the language (`I18nProvider`) and the login (`AuthProvider`) |
| `frontend/src/routes.tsx` | The pages by path, inside the `Layout`: `make:auth` and `make:crud` add theirs before `NotFound`'s, the last |
| `frontend/src/Layout.tsx` | The header and its links (`NavLink`), a message a page passed on, the page, the footer's language links; `useTitle` sets the browser's title |
| `frontend/src/pages/` | The pages: `Home.tsx`, `NotFound.tsx`, `Notes/Index.tsx`, `Show.tsx`, `Form.tsx`, `Auth/…` |
| `frontend/src/components/ui.tsx`, `theme.css` | The components the pages are made of (`PageHeader`, `Card`, `Field`, `Input`, `Button`, `Table`, `Pagination`…) and their stylesheet, in the CSS framework of `--css` (step 7) |
| `frontend/src/form.tsx` | `Form`: sends its fields to the API and gives its children the API's errors by field |
| `frontend/src/api.ts` | `api`, the client, which sends the page's language; `errorText(err)`, `isStatus(err, 404)` |
| `frontend/src/auth.tsx` | `AuthProvider`, `useAuth()`, and `RequireUser` and `GuestOnly`, which guard routes |
| `frontend/src/i18n.tsx` | `useT()` for the app's catalogs, `useFormat()` for numbers and dates |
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
`frontend/src/pages/Notes/Archive.tsx`:

```tsx
// illustrative: frontend/src/pages/Notes/Archive.tsx
import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { api, errorText } from '../../api'
import { Empty, Flash, PageHeader, Table } from '../../components/ui'
import { useI18n, useT } from '../../i18n'
import { useTitle } from '../../Layout'
import type { PageNoteResponse } from '../../types/api'

// Notes/Archive lists the archived notes, the last changed first.
export default function Archive() {
  const t = useT()
  const { locale } = useI18n()
  const [page, setPage] = useState<PageNoteResponse>()
  const [failure, setFailure] = useState('')
  useTitle(t('notes.archive.title'))
  // Again when the language changes: the API's text follows it.
  useEffect(() => {
    api.notes.index({ archived: true, sort: '-updated_at' }).then(setPage, (err: unknown) => setFailure(errorText(err)))
  }, [locale])
  return (
    <>
      <PageHeader title={t('notes.archive.title')} />
      {failure && <Flash tone="error">{failure}</Flash>}
      {page && page.total === 0 && <Empty text={t('notes.archive.none')} />}
      {page && page.total > 0 && (
        <Table>
          <tbody>
            {page.data.map((note) => (
              <tr key={note.id}>
                <td>
                  <Link to={`/notes/${note.id}`}>{note.title}</Link>
                </td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </>
  )
}
```

Route it in `frontend/src/routes.tsx`, before `NotFound`'s, and link it
from the header in `Layout.tsx`:

```tsx
// illustrative: frontend/src/routes.tsx
import NotesArchive from './pages/Notes/Archive'
// …
      { path: 'archive', element: <NotesArchive /> },
      { path: '*', element: <NotFound /> },
```

```tsx
// illustrative: frontend/src/Layout.tsx
<NavLink to="/archive" label={t('notes.archive.title')} />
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
which `useT()` reads (`anetos dev` keeps them current). React escapes
what it prints, so a title holding `<script>` shows as text
([Protect your app in the browser](browser-security.md#5-show-what-users-typed-as-text-xss)).

### 4. Call the endpoint

In `frontend/src/pages/Notes/Show.tsx`, a button archives the note, then
goes to the archive with a message the layout shows:

```tsx
// illustrative: frontend/src/pages/Notes/Show.tsx, beside remove()
async function archive() {
  try {
    await api.notes.archive({ id })
    navigate('/archive', { state: { notice: t('notes.archive.done') } })
  } catch (err) {
    setFailure(errorText(err))
  }
}
// … in the PageHeader's Cluster
{!item.archived && (
  <Button type="button" variant="secondary" onClick={archive}>
    {t('notes.archive.action')}
  </Button>
)}
```

A failed call throws an `ApiError` with the API's problem details:
`errorText` gives its message, `isStatus(err, 404)` tests its status. A
form sends its fields with `Form` and shows a 422's errors by field, as
`make:crud`'s `Notes/Form.tsx` does.

### 5. Let only logged-in users in

`make:crud`'s endpoints are open to every client. Move them behind the
login: remove `Notes(api)` from `routes/api.go`, and in `routes/auth.go`:

```go
// illustrative: routes/auth.go, after loggedIn := …
Notes(loggedIn) // the notes, for logged-in users only
```

Then `go run . openapi`: the document says these routes need a login
now. The `loggedIn` group takes the SPA's session cookie, and other
clients' API tokens. Then guard the pages, in `routes.tsx`: `RequireUser` sends a
visitor to the login page, and back after logging in:

```tsx
// illustrative: frontend/src/routes.tsx
{ path: 'notes', element: <RequireUser><NotesIndex /></RequireUser> },
{ path: 'archive', element: <RequireUser><NotesArchive /></RequireUser> },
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
SPA's build, whose `tsc` type-checks every page against the client.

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

[Generate organizations](organizations-generated.md#react-spa) and
[Generate an org's data](org-data-generated.md#react-and-vue-spas) say
what they write in the React SPA.

## Complete example

`anetos new --stack=api --frontend=react` with `make:auth` and
`make:crud` is the complete example: its pages and tests are the
patterns above. [`examples/spa`](../../../examples/spa) is a React SPA
written by hand on [`examples/bookmarks`](../../../examples/bookmarks)'
API.

## How it works

- **Routing.** React Router's `createBrowserRouter` takes `routes.tsx`;
  the app answers a browser's request for any page's path with
  `index.html` (`vite.SPA`), and the router shows the page.
- **Data.** A page fetches what it shows with the client, in an
  effect. The client sends the session cookie, and the `XSRF-TOKEN`
  cookie back in the `X-XSRF-TOKEN` header, so the API's CSRF check
  passes ([Log in from your SPA](spa-login.md)).
- **The login.** `AuthProvider` asks the API who is logged in (`GET
  /api/v1/me`) when the SPA starts; `RequireUser` waits for its answer.
- **Text.** The catalogs are the app's, as the Go code's; `useT()`
  formats a key's message with `{placeholders}` and plural forms, as
  `i18n.T` does.

What `make:auth` and `make:crud` change in `main.tsx`, `routes.tsx` and
`Layout.tsx` they find by the shape `anetos new` wrote; where your
changes moved it, they say what to add by hand.

## Testing it

See step 8. The Go tests check the API; the type check catches a page
that calls an endpoint or reads a field that isn't there. Test the
pages in a browser with the tools of your choice (Playwright, Vitest
with Testing Library), against `anetos dev` or the built binary.

## Common problems

| Problem | Cause | Fix |
|---|---|---|
| The type check says `api.notes.archive` doesn't exist | `frontend/src/types` is older than the Go code | `go run . types` (`anetos dev` does after each build) |
| `TestOpenAPI` fails after adding an endpoint | `openapi.json` is older than the routes | `go run . openapi` |
| The pages answer 401 after step 5 | Logged out, or the page's origin isn't in `HTTP_SPA_ORIGINS` | Log in; open Vite's address, http://localhost:5173, which `.env` lists |
| A key shows instead of its text (`notes.archive.title`) | It isn't in `locales/en/`, or the catalogs weren't written again | Add it; `go run . types` |
| "the single-page app (frontend/) needs Node.js 22.22 or later" | An older Node.js | Update Node.js |

## Next steps

- [Build a single-page app](spa.md): what every SPA shares, the plain
  Vite SPA, and an SPA elsewhere.
- [Log in from your SPA with a session cookie](spa-login.md).
- [Generate TypeScript types for the frontend](typescript.md): the
  client and its options.
- [Build pages in React](react.md): React pages that the Go app renders
  with Inertia, instead of an SPA.
- [Frontends](../concepts/frontends.md): the ways Anetos serves a
  frontend, and how to choose.
