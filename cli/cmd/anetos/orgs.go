// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"anetos.dev/anetos/cli/internal/scaffold"
)

const makeOrgsUsage = `Usage: anetos make:orgs [--no-personal]

Adds organizations to the project, after make:auth: people work in
orgs, each seeing only its own data (package orgs). It writes setupOrgs
(orgs.go) with the app's roles (app/access), and the pages of the
user's orgs (/orgs: create, invitations, transfer offers, deleted orgs
to restore) and of an org's (/orgs/<slug>/: its overview, members and
their roles, teams, invitations by email, its name, transfer and
deletion, each step of those taking the password in its own request),
the invitation link's page, their routes (routes/orgs.go), their
English text (locales/en/orgs.yaml) and their tests (orgs_test.go,
orgs_flows_test.go). It calls setupOrgs from setup in main.go, prunes
expired invitations in the schedule, makes the layout's nav the org's
(@mainNav) and adds the ORGS_* settings to the settings files. It fills
in make:auth's hooks (app/handlers/accounts.go): registering creates the
user's personal org, deleting an account takes them out of their orgs,
and logging in leads to their last org. The code is yours to change; the
rules (who may do what, isolation, the emails) stay in package orgs.

Every user has a personal org; --no-personal leaves them out
(ORGS_PERSONAL=false). An app with users already gives them theirs with
go run . orgs:personal.

In an API project (anetos new --stack=api), it writes JSON endpoints
under /api/v1 instead (/orgs, /orgs/<slug>/…, and package orgs'
/invitations endpoints for the invitee), updates openapi.json, and sets
ORGS_INVITE_URL to the client app's page for an invitation's link.

In a project of the react, vue or svelte stack, the handlers render the
stack's own pages (frontend/src/pages/Orgs and Org) instead of templ's,
the layout shows MainNav, and every page gets the current org.
`

// makeOrgs runs anetos make:orgs.
func makeOrgs(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("anetos make:orgs", flag.ContinueOnError)
	noPersonal := fs.Bool("no-personal", false, "no personal orgs (ORGS_PERSONAL=false)")
	pos, code := parse(fs, args, stderr, makeOrgsUsage)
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
		fmt.Fprintln(stderr, "anetos make:orgs:", err)
		return 1
	}
	root := wd
	res, err := scaffold.MakeOrgs(root, scaffold.OrgsOptions{NoPersonal: *noPersonal}, time.Now())
	for _, p := range res.Created {
		fmt.Fprintln(stdout, "created", p)
	}
	if err != nil {
		fmt.Fprintln(stderr, "anetos make:orgs:", err)
		return 1
	}
	if res.Hooked {
		fmt.Fprintln(stdout, "updated app/handlers/accounts.go: the account hooks know orgs")
	}
	if res.AdminRoles {
		fmt.Fprintln(stdout, "updated admin.go: its roles moved to setupOrgs (orgs.go), with the org roles (app/access); setupAdmin adds the orgs pages")
	}
	switch {
	case res.Wired && res.AdminRoles:
		fmt.Fprintln(stdout, "updated main.go: setup calls setupOrgs before setupAdmin")
	case res.Wired:
		fmt.Fprintln(stdout, "updated main.go: setup calls setupOrgs")
	}
	if res.Scheduled {
		fmt.Fprintln(stdout, "updated main.go: schedules prunes expired invitations")
	}
	layout, mainNav := "views/layout.templ", "@mainNav"
	switch {
	case res.Framework != "":
		layout, mainNav = scaffold.InertiaLayout(res.Framework), "MainNav"
	case res.SPAPages:
		layout, mainNav = scaffold.SPALayout(res.SPA), "MainNav"
	}
	if res.Shared {
		fmt.Fprintln(stdout, "updated app/handlers/pages.go: every page gets the request's org and error message")
	}
	if res.Nav {
		fmt.Fprintf(stdout, "updated %s: the nav is the org's (%s)\n", layout, mainNav)
		if f := scaffold.InertiaRouteParamsFile(res.Framework); f != "" && f != layout {
			fmt.Fprintf(stdout, "updated %s: route() fills {org} with the org's slug\n", f)
		}
	}
	if res.Flash {
		fmt.Fprintf(stdout, "updated %s: it shows error messages\n", layout)
	}
	for _, f := range res.SPAUpdated {
		what := "the org pages' routes"
		if f != scaffold.SPARoutes(res.SPA) {
			what = "a user who logs in lands on their orgs"
			if !scaffold.SPATable(res.SPA) {
				what += "; returnAfterLogin, for the invitation's page"
			}
		}
		fmt.Fprintf(stdout, "updated %s: %s\n", f, what)
	}
	for _, f := range res.Env {
		fmt.Fprintf(stdout, "updated %s: ORGS_* settings\n", f)
	}
	finish := func(err error) int {
		steps := "go tool templ generate && go build ./..."
		if res.API {
			steps = "go build ./... && go run . openapi"
		}
		if res.Framework != "" {
			steps += " && go run . types"
		}
		printOrgsManual(stdout, res.Manual)
		fmt.Fprintf(stderr, "anetos make:orgs: %v\nThe files are written; once fixed, finish with:\n\t%s\n", err, steps)
		return 1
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
	if res.API {
		updateOpenAPI(ctx, root, stdout, stderr) // and an SPA's API client
	} else {
		updateTypes(ctx, root, stdout, stderr) // an Inertia stack's pages
	}
	printOrgsManual(stdout, res.Manual)
	switch {
	case res.SPAPages:
		fmt.Fprint(stdout, `
The SPA's org pages are in frontend/src (`+scaffold.SPAOrgsPages(res.SPA)+`),
at /orgs/<slug>/…: they take ORGS_STRATEGY=path only, the default.
`)
	case res.SPA != "":
		fmt.Fprint(stdout, `
The SPA in frontend/ has no organization pages yet: build them on the
endpoints (frontend/src/types/api.ts), and its /invitations page, where
an invitation's email links with the token after #.
`)
	}
	next := `
Next:
  go run . migrate     create the rbac and orgs tables
  go test ./...        the organizations' tests (orgs_test.go)
  go tool anetos dev   then register, and open /orgs
Users from before get their personal orgs with go run . orgs:personal.
The org's own data: the guide "Generate organizations", step 5.
`
	if res.API && !res.SPAPages {
		next = strings.Replace(next, "then register, and open /orgs", "then register, and GET /api/v1/orgs", 1)
	}
	if *noPersonal {
		next = strings.Replace(next, "Users from before get their personal orgs with go run . orgs:personal.\n", "", 1)
	}
	fmt.Fprint(stdout, next)
	return 0
}

// printOrgsManual says what make:orgs couldn't change itself, where the
// app's own edits moved what it looks for.
func printOrgsManual(w io.Writer, manual []string) {
	if len(manual) == 0 {
		return
	}
	fmt.Fprintln(w, "\nChange by hand, where your edits (or a project from before v0.9) moved things:")
	for _, m := range manual {
		fmt.Fprintln(w, "  - "+strings.ReplaceAll(m, "\n", "\n    "))
	}
}
