// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"anetos.dev/anetos/cli/internal/frontend"
	"anetos.dev/anetos/cli/internal/modelgen"
	"anetos.dev/anetos/cli/internal/scaffold"
)

const makeAuthUsage = `Usage: anetos make:auth

Adds accounts to the project: registration, login with "remember me"
and throttling, login with Google and GitHub, logout, email
verification, password reset and API tokens. It writes the User model,
the handlers, the pages and emails, the routes, the users table's
migration, setupAuth (auth.go) and its tests, adds the SOCIAL_*
settings to .env and .env.example, calls setupAuth from setup in
main.go, and adds the account links (AccountMenu) to the layout's
header. Logging in leads to /dashboard: AUTH_HOME_URL, or HomeURL in
app/handlers/accounts.go, sets another page; accounts.go's hooks run
when a user is created and before an account is deleted (make:orgs
fills them in). The code is yours to change; hashing, tokens, sessions and
throttling stay in package auth, the login flow in package social.

In an API project (anetos new --stack=api), it writes JSON endpoints
under /api/v1 instead: registration and login answering with an API
token (with two-factor codes for users who turn them on), logout, /me,
email verification and password reset by emails linking to the client
app (AUTH_CLIENT_URL, added to the settings files), password change,
token management and two-factor authentication; the User model, the users
table's migration, setupAuth (auth.go), the emails (app/mailers) and
their tests. With a React, Vue or Svelte SPA (anetos new --frontend),
also the SPA's account pages, their routes and the header's
AccountMenu; their text is in locales/en/spa-auth.yaml.

In a project of an Inertia stack (anetos new --stack=react, vue or
svelte), the pages are the framework's components
(frontend/src/pages/Auth), and AccountMenu goes in the frontend's
layout.
`

// makeAuth runs anetos make:auth.
func makeAuth(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("anetos make:auth", flag.ContinueOnError)
	pos, code := parse(fs, args, stderr, makeAuthUsage)
	if code >= 0 {
		return code
	}
	if len(pos) != 0 {
		fs.Usage()
		return 2
	}
	wd, err := os.Getwd()
	if err == nil {
		wd, err = scaffold.FindRoot(wd)
	}
	if err != nil {
		fmt.Fprintln(stderr, "anetos make:auth:", err)
		return 1
	}
	root := wd
	res, err := scaffold.MakeAuth(root, time.Now())
	for _, p := range res.Created {
		fmt.Fprintln(stdout, "created", p)
	}
	if err != nil {
		fmt.Fprintln(stderr, "anetos make:auth:", err)
		return 1
	}
	settings := "SOCIAL_* settings"
	if res.API {
		settings = "AUTH_CLIENT_URL"
	}
	for _, f := range res.Env {
		fmt.Fprintf(stdout, "updated %s: %s\n", f, settings)
	}
	if res.Wired {
		fmt.Fprintln(stdout, "updated main.go: setup calls setupAuth")
	}
	framework := scaffold.InertiaFramework(root)
	inertiaStack := framework != ""
	switch {
	case res.Menu && inertiaStack:
		fmt.Fprintf(stdout, "updated %s: the header shows AccountMenu\n", scaffold.InertiaLayout(framework))
	case res.Menu:
		fmt.Fprintln(stdout, "updated views/layout.templ: the header shows AccountMenu")
	}
	if res.Shared {
		fmt.Fprintln(stdout, "updated app/handlers/pages.go: every page gets the logged-in user")
	}
	// The modules the new imports need, the User model's typed columns,
	// the pages' Go code, and a check that it all builds.
	finish := func(err error) int {
		steps := "go mod tidy && go tool anetos generate && go tool templ generate && go build ./..."
		if res.API {
			steps = "go mod tidy && go tool anetos generate && go build ./..."
		} else if frontend.UsesTypes(root) {
			steps += " && go run . types" // the new pages' props and routes
		}
		printSPAManual(stdout, res.SPAManual) // the SPA's files are written too
		fmt.Fprintf(stderr, "anetos make:auth: %v\nThe files are written; once fixed, finish with:\n\t%s\n", err, steps)
		return 1
	}
	if err := runGo(ctx, root, stderr, "mod", "tidy"); err != nil {
		return finish(err)
	}
	changes, err := modelgen.Generate(root, "./app/models")
	if err == nil {
		err = modelgen.Apply(changes)
	}
	if err != nil {
		return finish(fmt.Errorf("generating columns: %w", err))
	}
	for _, c := range changes {
		fmt.Fprintln(stdout, "wrote", rel(root, c.Path))
	}
	if !res.API {
		var templOut bytes.Buffer // templ reports progress on stderr: shown only if it fails
		if err := runGoOut(ctx, root, &templOut, &templOut, "tool", "templ", "generate"); err != nil {
			fmt.Fprint(stderr, templOut.String())
			return finish(err)
		}
	}
	if err := runGo(ctx, root, stderr, "build", "./..."); err != nil {
		return finish(fmt.Errorf("the project doesn't build: %w", err))
	}
	if !res.API {
		updateTypes(ctx, root, stdout, stderr) // an Inertia stack's pages
	}
	if res.API {
		updateOpenAPI(ctx, root, stdout, stderr)
		if !res.Wired {
			fmt.Fprint(stdout, `
main.go doesn't have the routes.Register call of a new project: call
setupAuth yourself in setup, after the routes:

	if _, err := setupAuth(app, srv.Router()); err != nil {
		return nil, err
	}
`)
		}
		fmt.Fprint(stdout, `
Next:
  go run . migrate     create the users and api_tokens tables
  go test ./...        the account tests (auth_test.go)
  go tool anetos dev   then POST /api/v1/register; emails go to the log (MAIL_DRIVER=log)
The emails link to the client app: AUTH_CLIENT_URL in .env.
`)
		switch {
		case res.SPA != "":
			routes := "their routes (" + scaffold.SPARoutes(res.SPA) + ")"
			if !scaffold.SPATable(res.SPA) {
				routes = "their guards ((user)/+layout.ts, (guest)/+layout.ts)"
			}
			fmt.Fprintf(stdout, `
The SPA has its account pages (%s: login, registration,
password reset, email verification, the account, two-factor
authentication), %s
and the header's AccountMenu; their text is in locales/en/spa-auth.yaml.
`, scaffold.SPAPages(res.SPA, "Auth", ""), routes)
			printSPAManual(stdout, res.SPAManual)
		case frontend.SPA(root):
			fmt.Fprint(stdout, `
The SPA in frontend/ was written before the accounts: its page doesn't log
in. Write the login, and the /verify-email and /reset-password pages the
emails link to, with the client (frontend/src/types/api.ts): see the guide
"Build a single-page app", and examples/spa.
`)
		}
		return 0
	}
	if !res.Wired {
		fmt.Fprint(stdout, `
main.go doesn't have the routes.Register call of a new project: call
setupAuth yourself in setup, after the routes:

	if _, err := setupAuth(app, srv.Router(), sessions); err != nil {
		return nil, err
	}
`)
	}
	switch {
	case inertiaStack && !res.Shared:
		fmt.Fprint(stdout, `
app/handlers/pages.go's currentUser isn't a new project's: make it return
the logged-in user, for every page, with authUser (app/handlers/auth.go):

	return authUser(c)
`)
		fallthrough
	case inertiaStack && !res.Menu:
		if !res.Menu {
			fmt.Fprintf(stdout, `
%s has no place for the account's links, as a new
project's: add them where you want them, with its import:

	%s
	<AccountMenu />
`, scaffold.InertiaLayout(framework), scaffold.InertiaAccountImport(framework))
		}
	case !res.Menu:
		fmt.Fprint(stdout, `
views/layout.templ has no header with a nav, as a new project's: add the
links to log in, register and log out (views/auth.templ) where you want
them:

	@AccountMenu()
`)
	}
	fmt.Fprint(stdout, `
Next:
  go run . migrate     create the users, api_tokens and social_accounts tables
  go test ./...        the account tests (auth_test.go)
  go tool anetos dev   then open /register; emails go to the log (MAIL_DRIVER=log)
Log in with Google or GitHub: set its SOCIAL_* settings in .env.
`)
	return 0
}
