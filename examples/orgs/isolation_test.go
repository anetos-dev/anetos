// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/anetostest"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/orgs"

	"anetos.dev/anetos/examples/orgs/app/models"
	"anetos.dev/anetos/examples/orgs/database/demo"
	"anetos.dev/anetos/examples/orgs/database/factories"
)

// world boots the app with the demo's orgs, people, projects and tasks,
// and a pending invitation into Acme.
func world(t *testing.T) (*anetostest.App, *demo.World, *orgs.Invitation) {
	t.Helper()
	app := anetostest.New(t, setup)
	w, err := demo.Seed(app.Context())
	if err != nil {
		t.Fatal(err)
	}
	inv, err := orgs.Invite(orgs.As(app.Context(), w.Acme, w.Ada.AuthID()), w.Acme, "new@example.com", orgs.Target{Scope: w.Acme.Scope(), Roles: []string{"member"}})
	if err != nil {
		t.Fatal(err)
	}
	return app, w, inv
}

// as logs u in, with their password confirmed (for the routes behind
// a.RequireConfirmed).
func as(t *testing.T, app *anetostest.App, u models.User) *anetostest.App {
	t.Helper()
	anetostest.ActingAs(app, &u)
	app.Get("/confirm-password")
	app.PostForm("/confirm-password", url.Values{"password": {factories.UserPassword}}).AssertStatus(http.StatusSeeOther)
	return app
}

// token creates an API token of u's, limited to project if it isn't nil.
func token(t *testing.T, app *anetostest.App, w *demo.World, u models.User, project *models.Project) string {
	t.Helper()
	a, err := anetos.Resolve[*auth.Auth[*models.User]](app.App)
	if err != nil {
		t.Fatal(err)
	}
	var plain string
	err = db.Tx(app.Context(), func(ctx context.Context) error {
		var opts []auth.TokenOption
		if project != nil { // in the token's transaction, as the docs say
			limit, err := orgs.LimitTo(orgs.As(ctx, w.Acme, u.AuthID()), w.Acme, u.AuthID(), project.Scope())
			if err != nil {
				return err
			}
			opts = append(opts, limit)
		}
		plain, _, err = a.CreateToken(ctx, &u, "test", []string{"*"}, time.Hour, opts...)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return plain
}

// ids are the values of an entry point's path: in Acme, or Acme's IDs
// in Globex's paths (crossing).
type ids struct {
	org                                     string
	project, task, team, invitation, userID int64
}

// entry is an entry point of the org's: its route, how to call it, who
// lacks the grant it needs (and gets deny, 403 or 404, from the given
// project), and who has it (and gets allow).
type entry struct {
	route   string
	method  string
	path    string // with {org}, {project}, {task}, {team}, {invitation}, {user}
	form    url.Values
	api     bool // with a token, not the session
	project func(*demo.World) models.Project
	denied  func(*demo.World) models.User // nil: every member may
	deny    int
	allowed func(*demo.World) models.User // nil: tested by its own test
	allow   int
}

func (e entry) url(v ids) string {
	r := strings.NewReplacer("{org}", v.org, "{project}", itoa(v.project), "{task}", itoa(v.task),
		"{team}", itoa(v.team), "{invitation}", itoa(v.invitation), "{user}", itoa(v.userID))
	return r.Replace(e.path)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func website(w *demo.World) models.Project { return w.Website }
func mobile(w *demo.World) models.Project  { return w.Mobile }
func ada(w *demo.World) models.User        { return w.Ada }
func bob(w *demo.World) models.User        { return w.Bob }
func dan(w *demo.World) models.User        { return w.Dan }
func eve(w *demo.World) models.User        { return w.Eve }
func fay(w *demo.World) models.User        { return w.Fay }

// entries are every entry point in an org: TestEveryEntryPoint fails for
// a route of the org's that isn't here.
var entries = []entry{
	{route: "projects.index", method: "GET", path: "/orgs/{org}/projects", allowed: bob, allow: 200},
	{route: "projects.new", method: "GET", path: "/orgs/{org}/projects/new", denied: eve, deny: 403, allowed: dan, allow: 200},
	{route: "projects.create", method: "POST", path: "/orgs/{org}/projects", form: url.Values{"name": {"New"}}, denied: eve, deny: 403, allowed: dan, allow: 303},
	{route: "projects.show", method: "GET", path: "/orgs/{org}/projects/{project}", project: website, denied: dan, deny: 404, allowed: bob, allow: 200},
	{route: "projects.edit", method: "GET", path: "/orgs/{org}/projects/{project}/edit", project: mobile, denied: eve, deny: 403, allowed: ada, allow: 200},
	{route: "projects.update", method: "PUT", path: "/orgs/{org}/projects/{project}", project: mobile, form: url.Values{"name": {"Renamed"}}, denied: eve, deny: 403, allowed: ada, allow: 303},
	{route: "projects.delete", method: "DELETE", path: "/orgs/{org}/projects/{project}", project: website, denied: dan, deny: 404, allowed: bob, allow: 303},
	{route: "tasks.create", method: "POST", path: "/orgs/{org}/projects/{project}/tasks", project: mobile, form: url.Values{"title": {"New"}}, denied: bob, deny: 403, allowed: eve, allow: 303},
	{route: "tasks.update", method: "PUT", path: "/orgs/{org}/projects/{project}/tasks/{task}", project: mobile, denied: bob, deny: 403, allowed: eve, allow: 303},
	{route: "tasks.delete", method: "DELETE", path: "/orgs/{org}/projects/{project}/tasks/{task}", project: mobile, denied: bob, deny: 403, allowed: eve, allow: 303},
	{route: "projects.people.give", method: "POST", path: "/orgs/{org}/projects/{project}/people", project: website, form: url.Values{"who": {"user:{dan}"}, "role": {"viewer"}}, denied: dan, deny: 404, allowed: bob, allow: 303},
	{route: "projects.people.remove", method: "POST", path: "/orgs/{org}/projects/{project}/people/remove", project: mobile, form: url.Values{"who": {"team:{design}"}}, denied: eve, deny: 403, allowed: ada, allow: 303},
	{route: "projects.invite", method: "POST", path: "/orgs/{org}/projects/{project}/invitations", project: mobile, form: url.Values{"email": {"guest@example.com"}, "role": {"viewer"}}, denied: eve, deny: 403, allowed: ada, allow: 303},
	{route: "projects.tokens.create", method: "POST", path: "/orgs/{org}/projects/{project}/tokens", project: mobile, form: url.Values{"name": {"ci"}}, denied: eve, deny: 403, allowed: ada, allow: 303},
	{route: "members.index", method: "GET", path: "/orgs/{org}/members", allowed: eve, allow: 200},
	{route: "members.update", method: "PUT", path: "/orgs/{org}/members/{user}", form: url.Values{"role": {"org-admin"}}, denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "members.remove", method: "DELETE", path: "/orgs/{org}/members/{user}", denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "orgs.leave", method: "POST", path: "/orgs/{org}/leave", allowed: dan, allow: 303},
	{route: "invitations.create", method: "POST", path: "/orgs/{org}/invitations", form: url.Values{"email": {"guest@example.com"}, "target": {"role:member"}}, denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "invitations.resend", method: "POST", path: "/orgs/{org}/invitations/{invitation}/resend", denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "invitations.revoke", method: "DELETE", path: "/orgs/{org}/invitations/{invitation}", denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "teams.index", method: "GET", path: "/orgs/{org}/teams", allowed: eve, allow: 200},
	{route: "teams.create", method: "POST", path: "/orgs/{org}/teams", form: url.Values{"name": {"Ops"}}, denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "teams.show", method: "GET", path: "/orgs/{org}/teams/{team}", allowed: dan, allow: 200},
	{route: "teams.update", method: "PUT", path: "/orgs/{org}/teams/{team}", form: url.Values{"name": {"Designers"}}, denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "teams.delete", method: "DELETE", path: "/orgs/{org}/teams/{team}", denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "teams.members.add", method: "POST", path: "/orgs/{org}/teams/{team}/members", form: url.Values{"user": {"{dan}"}}, denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "teams.members.remove", method: "DELETE", path: "/orgs/{org}/teams/{team}/members/{user}", denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "orgs.settings", method: "GET", path: "/orgs/{org}/settings", allowed: eve, allow: 200},
	{route: "orgs.rename", method: "PUT", path: "/orgs/{org}/settings", form: url.Values{"name": {"Acme Inc."}}, denied: dan, deny: 403, allowed: fay, allow: 303},
	{route: "orgs.transfer", method: "POST", path: "/orgs/{org}/transfer", form: url.Values{"email": {"carl@example.com"}, "slug": {"acme"}, "password": {"password"}}, denied: fay, deny: 403},
	{route: "orgs.transfer.confirm", method: "POST", path: "/orgs/{org}/transfer/confirm", form: url.Values{"password": {"password"}}, denied: fay, deny: 404},
	{route: "orgs.change.approve", method: "POST", path: "/orgs/{org}/change/approve", form: url.Values{"password": {"password"}}, denied: fay, deny: 403},
	{route: "orgs.change.cancel", method: "POST", path: "/orgs/{org}/change/cancel", denied: fay, deny: 404},
	{route: "orgs.delete", method: "POST", path: "/orgs/{org}/delete", form: url.Values{"slug": {"acme"}, "password": {"password"}}, denied: fay, deny: 403, allowed: ada, allow: 303},
	{route: "api.tasks.index", method: "GET", path: "/api/orgs/{org}/projects/{project}/tasks", api: true, project: website, denied: dan, deny: 404, allowed: bob, allow: 200},
	{route: "api.tasks.create", method: "POST", path: "/api/orgs/{org}/projects/{project}/tasks", api: true, project: mobile, form: url.Values{"title": {"New"}}, denied: bob, deny: 403, allowed: eve, allow: 200},
}

// fill puts the world's IDs in a form's values.
func fill(form url.Values, w *demo.World) url.Values {
	out := url.Values{}
	r := strings.NewReplacer("{dan}", w.Dan.AuthID(), "{design}", itoa(w.Design.ID))
	for k, vs := range form {
		for _, v := range vs {
			out.Add(k, r.Replace(v))
		}
	}
	return out
}

// call makes e's request to path, as u: with the session, or a token.
func (e entry) call(t *testing.T, app *anetostest.App, w *demo.World, u models.User, path string) *anetostest.Response {
	t.Helper()
	if e.api {
		app.WithHeader("Authorization", "Bearer "+token(t, app, w, u, nil))
		if e.method == "GET" {
			return app.GetJSON(path)
		}
		body := map[string]string{}
		for k := range e.form {
			body[k] = e.form.Get(k)
		}
		return app.PostJSON(path, body)
	}
	as(t, app, u)
	form := fill(e.form, w)
	switch e.method {
	case "GET":
		return app.Get(path)
	case "POST":
		return app.PostForm(path, form)
	case "PUT":
		return app.PutForm(path, form)
	case "DELETE":
		return app.DeleteForm(path, form)
	}
	t.Fatalf("method %s", e.method)
	return nil
}

// acmeIDs are e's values in Acme.
func acmeIDs(e entry, w *demo.World, inv *orgs.Invitation) ids {
	v := ids{org: "acme", team: w.Design.ID, invitation: inv.ID, userID: w.Dan.ID}
	p := w.Website
	if e.project != nil {
		p = e.project(w)
	}
	v.project = p.ID
	switch p.ID {
	case w.Website.ID:
		v.task = w.WebsiteTask.ID
	case w.Mobile.ID:
		v.task = w.MobileTask.ID
	}
	if e.route == "teams.members.remove" {
		v.userID = w.Eve.ID
	}
	return v
}

// region: entry-points

// TestEveryEntryPoint proves, for each of the org's routes, that no row
// crosses orgs and none reaches a user without a grant: Globex's owner
// gets a 404 at each of Acme's URLs, and at Globex's own with Acme's IDs;
// an Acme member without the grant gets a 403 or a 404 (for a project
// they can't see); and one with it gets through.
func TestEveryEntryPoint(t *testing.T) {
	covered := map[string]bool{}
	for _, e := range entries {
		covered[e.route] = true
		t.Run(e.route, func(t *testing.T) {
			app, w, inv := world(t)
			v := acmeIDs(e, w, inv)
			// Another org's owner, at Acme's URL.
			e.call(t, app, w, w.Carl, e.url(v)).AssertNotFound()
			// The same, at their own org's URL with Acme's IDs.
			cross := v
			cross.org = "globex"
			if hasID(e.path) {
				e.call(t, app, w, w.Carl, e.url(cross)).AssertNotFound()
			}
			if e.denied != nil {
				e.call(t, app, w, e.denied(w), e.url(v)).AssertStatus(e.deny)
			}
			if e.allowed != nil {
				r := e.call(t, app, w, e.allowed(w), e.url(v)).AssertStatus(e.allow)
				if !e.api && e.method != "GET" {
					r.AssertNoValidationErrors() // a failed form answers 303 too
				}
			}
		})
	}
	for _, name := range outside {
		covered[name] = true
	}
	app := anetostest.New(t, setup)
	for _, r := range app.Router().Routes() {
		if strings.HasSuffix(r.File, "routes/orgs.go") && !covered[r.Name] {
			t.Errorf("route %s %s (%s) of routes/orgs.go isn't tested", r.Method, r.Pattern, r.Name)
		}
	}
}

// outside are the routes of routes/orgs.go outside any org, each tested
// by TestOutsideRoutes (and the flows).
var outside = []string{"orgs.index", "orgs.create", "invitations.link", "invitations.open", "invitations.decline-link",
	"invitations.accept-link", "invitations.accept", "invitations.decline", "transfers.accept", "transfers.cancel", "orgs.restore"}

// TestOutsideRoutes checks the routes outside any org: each acts on the
// user's own orgs, invitations and offers only, by whatever ID is given.
func TestOutsideRoutes(t *testing.T) {
	app, w, inv := world(t)
	// The orgs page lists the user's own.
	as(t, app, w.Carl).Get("/orgs").AssertOK().AssertSee("Globex").AssertDontSee("Acme")
	app.PostForm("/orgs", url.Values{"slug": {"acme"}, "name": {"Mine"}}).AssertValidationErrors("slug")
	// Another address's invitation, by its ID or its link: as good as none.
	token := lastInvitation(t, app, "new@example.com")
	app.PostForm("/invitations/"+itoa(inv.ID)+"/accept", nil).AssertRedirect("/orgs").
		AssertSessionHas("error", "This invitation has expired, or was used or revoked.")
	app.PostForm("/invitations/"+itoa(inv.ID)+"/decline", nil).AssertStatus(http.StatusNotFound)
	app.PostForm("/invitations/accept", url.Values{"token": {token}}).AssertRedirect("/orgs").
		AssertSessionHas("error", "This invitation is for another email address: log in with that one.")
	// Its link's page opens for anyone with it, and declines with it.
	app.Get("/invitations").AssertOK().AssertHeader("Cache-Control", "no-store").AssertHeader("Referrer-Policy", "no-referrer")
	app.PostForm("/invitations/open", url.Values{"token": {token}}).AssertOK().AssertSee("Join Acme")
	app.PostForm("/invitations/open", url.Values{"token": {"not-a-token"}}).AssertOK().AssertSee("expired, or was used or revoked")
	app.PostForm("/invitations/decline", url.Values{"token": {token}}).AssertRedirect("/")
	// A transfer offered to someone else, a deleted org someone else owns.
	withCoOwner(t, app, w)
	as(t, app, w.Ada).PostForm("/orgs/acme/transfer", with(proof, "email", "carl@example.com", "slug", "acme")).AssertNoValidationErrors()
	as(t, app, w.Fay).PostForm("/orgs/acme/change/approve", proof).AssertNoValidationErrors()
	offers, err := orgs.TransfersFor(app.Context(), w.Carl.AuthID())
	if err != nil || len(offers) != 1 {
		t.Fatalf("offers: %v, %v", offers, err)
	}
	as(t, app, w.Dan).PostForm("/transfers/"+itoa(offers[0].Change.ID)+"/accept", proof).AssertNotFound()
	app.PostForm("/transfers/"+itoa(offers[0].Change.ID)+"/cancel", nil).AssertNotFound()
	as(t, app, w.Ada).PostForm("/orgs/acme/change/cancel", nil)
	app.PostForm("/orgs/acme/delete", with(proof, "slug", "acme")).AssertRedirect("/orgs/acme/settings") // waits for Fay
	as(t, app, w.Fay).PostForm("/orgs/acme/change/approve", proof).AssertRedirect("/orgs")
	as(t, app, w.Dan).PostForm("/deleted-orgs/"+itoa(w.Acme.ID)+"/restore", nil).AssertNotFound()
	as(t, app, w.Carl).PostForm("/deleted-orgs/"+itoa(w.Acme.ID)+"/restore", nil).AssertNotFound()
}

// TestIDsInFormsCrossingOrgs checks the IDs a form sends in its body:
// another org's member, team or invitation target is refused, in an org
// where the user may do the rest.
func TestIDsInFormsCrossingOrgs(t *testing.T) {
	app, w, _ := world(t)
	rockets := "/orgs/globex/projects/" + itoa(w.Rockets.ID)
	as(t, app, w.Carl)
	app.PostForm(rockets+"/people", url.Values{"who": {"user:" + w.Dan.AuthID()}, "role": {"viewer"}}).AssertValidationErrors("who")
	app.PostForm(rockets+"/people", url.Values{"who": {"team:" + itoa(w.Design.ID)}, "role": {"viewer"}}).AssertNotFound()
	app.PostForm(rockets+"/people/remove", url.Values{"who": {"team:" + itoa(w.Design.ID)}}).AssertNotFound()
	app.PostForm("/orgs/globex/invitations", url.Values{"email": {"x@example.com"}, "target": {"team:" + itoa(w.Design.ID)}}).AssertNotFound()
	team, err := orgs.CreateTeam(orgs.As(app.Context(), w.Globex, w.Carl.AuthID()), w.Globex, "Ops")
	if err != nil {
		t.Fatal(err)
	}
	app.PostForm("/orgs/globex/teams/"+itoa(team.ID)+"/members", url.Values{"user": {w.Dan.AuthID()}}).AssertValidationErrors("user")
	app.PutForm("/orgs/globex/members/"+w.Dan.AuthID(), url.Values{"role": {"member"}}).AssertNotFound()
	if ok, _ := orgs.IsMember(app.Context(), w.Globex, w.Dan.AuthID()); ok {
		t.Error("Dan got into Globex")
	}
}

// endregion

// hasID reports whether path has an ID of Acme's besides the org.
func hasID(path string) bool {
	return strings.Count(path, "{") > 1
}

// TestListsShowOnlyVisibleRows checks the lists: the projects page and
// the API show a user only the projects and tasks they may view.
func TestListsShowOnlyVisibleRows(t *testing.T) {
	app, w, _ := world(t)
	as(t, app, w.Ada).Get("/orgs/acme/projects").AssertSee("Website", "Mobile app", "Billing").AssertDontSee("Rockets")
	as(t, app, w.Bob).Get("/orgs/acme/projects").AssertSee("Website", "Mobile app").AssertDontSee("Billing", "Rockets")
	as(t, app, w.Eve).Get("/orgs/acme/projects").AssertSee("Mobile app").AssertDontSee("Website", "Billing")
	as(t, app, w.Dan).Get("/orgs/acme/projects").AssertSee("No projects yet.").AssertDontSee("Website", "Mobile app", "Billing")
	as(t, app, w.Carl).Get("/orgs/globex/projects").AssertSee("Rockets").AssertDontSee("Website", "Billing")
	// A task under another project's path is not found, even to the
	// org's owner.
	as(t, app, w.Ada).PutForm("/orgs/acme/projects/"+itoa(w.Mobile.ID)+"/tasks/"+itoa(w.WebsiteTask.ID), nil).AssertNotFound()
}

// TestTokenLimitedToAProject checks a token limited to a project: it sees
// that project's tasks, and nothing else, even where its user may.
func TestTokenLimitedToAProject(t *testing.T) {
	app, w, _ := world(t)
	tok := token(t, app, w, w.Bob, &w.Website)
	app.WithHeader("Authorization", "Bearer "+tok)
	var list struct {
		Tasks []struct {
			Title string `json:"title"`
		} `json:"tasks"`
	}
	app.GetJSON("/api/orgs/acme/projects/" + itoa(w.Website.ID) + "/tasks").AssertOK().JSON(&list)
	if len(list.Tasks) != 1 || list.Tasks[0].Title != "Plan website" {
		t.Errorf("tasks: %+v", list)
	}
	// Bob views the mobile app, but the token doesn't.
	app.GetJSON("/api/orgs/acme/projects/" + itoa(w.Mobile.ID) + "/tasks").AssertNotFound()
	// Nor another org: its routes, nor its own outside the org.
	app.GetJSON("/api/orgs/globex/projects/" + itoa(w.Rockets.ID) + "/tasks").AssertNotFound()
	app.GetJSON("/api/me").AssertForbidden()

	// The page that creates one: limited to the project, shown once.
	as(t, app, w.Bob)
	app.WithHeader("Authorization", "")
	app.PostForm("/orgs/acme/projects/"+itoa(w.Website.ID)+"/tokens", url.Values{"name": {"deploy"}}).AssertRedirect("/orgs/acme/projects/" + itoa(w.Website.ID))
	anetostest.AssertDatabaseHas[auth.Token](app, db.Col[string]("name").Eq("deploy"), db.Col[string]("limited_to").Eq(w.Website.Scope().String()))
}

// TestNoCurrentOrg checks that a query on an org-owned model with no
// current org fails, rather than return every org's rows.
func TestNoCurrentOrg(t *testing.T) {
	app, w, _ := world(t)
	if _, err := db.Query[models.Project](app.Context()).Get(); !errors.Is(err, orgs.ErrNoOrg) {
		t.Errorf("no org: %v", err)
	}
	// In an org, with no user (seeders, commands): every row of the org's.
	n, err := db.Query[models.Task](orgs.In(app.Context(), w.Acme)).Count()
	if err != nil || n != 3 {
		t.Errorf("tasks in acme: %d, %v", n, err)
	}
}
