// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/encryption"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/web"
)

// testOrgTokens checks API tokens limited to a resource (orgs.LimitTo):
// where they get in, what they see and change there, the tokens they
// create, carried work, and their deletion with the member or the
// resource.
func testOrgTokens(t *testing.T, ctx context.Context, app *anetos.App, o *orgs.Orgs, acme, globex *orgs.Org) {
	is := func(what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	k, _ := encryption.ParseKey(encryption.GenerateKey())
	enc, _ := encryption.NewEncrypter(k)
	cfg, err := auth.LoadConfig(nil)
	check(t, err)
	a, err := auth.NewWithConfig(cfg, auth.Users[stAuthUser]{
		ByID:    func(_ context.Context, id string) (stAuthUser, error) { return stAuthUser{id}, nil },
		ByLogin: func(context.Context, string) (stAuthUser, error) { return stAuthUser{}, auth.ErrUserNotFound },
	}, enc)
	check(t, err)

	// acme's projects: tia edits p1; uma is an admin, seeing both.
	all := orgs.In(ctx, acme)
	p1, err := db.Query[stOProject](all).Where(db.C("name").Eq("alpha")).First()
	check(t, err)
	p2, err := db.Query[stOProject](all).Where(db.C("name").Eq("beta")).First()
	check(t, err)
	p1Tasks, err := db.Query[stOTask](all).Where(db.C("project_id").Eq(p1.ID)).Count()
	check(t, err)
	p1Notes, err := db.Query[stONote](all).Where(db.C("project_id").Eq(p1.ID)).Count()
	check(t, err)
	onP1 := fmt.Sprintf("[1 %d 0 %d]", p1Tasks, p1Notes) // no tag, no note of the org's
	p3 := stOProject{Name: "gamma"}
	check(t, db.Create(all, &p3))
	scope := func(p stOProject) rbac.Scope { return rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", p.ID)) }
	check(t, orgs.Assign(ctx, acme, "tia", scope(p1), "editor"))
	check(t, orgs.Assign(ctx, acme, "uma", acme.Scope(), orgs.AdminRole))
	check(t, db.Create(all, &stONote{Body: "the org's"}))

	// LimitTo checks the resource and the user.
	_, err = orgs.LimitTo(ctx, acme, "tia", acme.Scope())
	is("LimitTo the org", err, rbac.ErrInvalidScope)
	_, err = orgs.LimitTo(ctx, acme, "tia", rbac.ChainOf(globex.Scope(), rbac.ScopeOf("project", p1.ID)))
	is("LimitTo another org's chain", err, rbac.ErrInvalidScope)
	_, err = orgs.LimitTo(ctx, acme, "tia", rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", 999999)))
	is("LimitTo a project not in the org", err, db.ErrNotFound)
	_, err = orgs.LimitTo(ctx, acme, "tia", scope(p2))
	is("LimitTo a project tia can't see", err, auth.ErrForbidden)
	_, err = orgs.LimitTo(ctx, acme, "nobody", scope(p1))
	is("LimitTo for a non-member", err, orgs.ErrNotMember)
	limitTo := func(user string, p stOProject) string {
		t.Helper()
		opt, err := orgs.LimitTo(ctx, acme, user, scope(p))
		check(t, err)
		plain, _, err := a.CreateToken(ctx, stAuthUser{user}, "ci", []string{"*"}, 0, opt)
		check(t, err)
		return plain
	}
	plainToken := func(user, scope string) string {
		t.Helper()
		plain, _, err := a.CreateToken(ctx, stAuthUser{user}, "raw", []string{"*"}, 0, auth.LimitTo(user, scope))
		check(t, err)
		return plain
	}
	tiaP1, umaP1, umaP3 := limitTo("tia", p1), limitTo("uma", p1), limitTo("uma", p3)
	umaAll, _, err := a.CreateToken(ctx, stAuthUser{"uma"}, "all", []string{"*"}, 0)
	check(t, err)

	// The routes: the org's, and one outside it.
	r := web.NewRouter()
	api := r.With(a.TokenMiddleware, a.Require)
	api.Get("/me", func(c *web.Ctx) error {
		id, err := auth.CurrentID(c)
		if err != nil {
			return err
		}
		return c.Text(http.StatusOK, id)
	})
	in := o.Group(api)
	var carried map[string]string
	in.Get("/seen", func(c *web.Ctx) error {
		counts := []int64{}
		for _, q := range []func() (int64, error){
			db.Query[stOProject](c).Count, db.Query[stOTask](c).Count, db.Query[stOTag](c).Count, db.Query[stONote](c).Count,
		} {
			n, err := q()
			if err != nil {
				return err
			}
			counts = append(counts, n)
		}
		carried = app.Carried(c)
		return c.Text(http.StatusOK, fmt.Sprint(counts))
	})
	in.Get("/as", func(c *web.Ctx) error {
		id, err := auth.CurrentID(c)
		if err != nil {
			return err
		}
		n, err := db.Query[stOProject](orgs.As(c, acme, id)).Count()
		if err != nil {
			return err
		}
		return c.Text(http.StatusOK, strconv.FormatInt(n, 10))
	})
	in.Post("/new-org", func(c *web.Ctx) error {
		if _, err := orgs.Create(c, "limited-made", "Limited"); err != nil {
			return err
		}
		return c.Text(http.StatusCreated, "ok")
	})
	in.Get("/can", func(c *web.Ctx) error {
		g, err := rbac.Current(c)
		if err != nil {
			return err
		}
		return c.Text(http.StatusOK, fmt.Sprint(g.CanIn(scope(p1), soEdit), g.CanIn(scope(p2), soView),
			g.CanIn(acme.Scope(), orgs.Manage), g.Can(orgs.EnterAny), len(g.Scopes("project"))))
	})
	in.Post("/write/{what}", func(c *web.Ctx) error {
		var err error
		switch c.Param("what") {
		case "tag":
			err = db.Create(c, &stOTag{Name: "x"})
		case "project":
			err = db.Create(c, &stOProject{Name: "new-" + strconv.FormatInt(p1.ID, 10)})
		case "rename":
			p := p1
			p.Name = "alpha"
			err = db.Update(c, &p)
		case "task1":
			err = db.Create(c, &stOTask{ProjectID: p1.ID, Title: "via token"})
		case "task2":
			err = db.Create(c, &stOTask{ProjectID: p2.ID, Title: "x"})
		case "note":
			err = db.Create(c, &stONote{Body: "no project"})
		}
		if err != nil {
			return err
		}
		return c.Text(http.StatusCreated, "ok")
	})
	in.Post("/tokens", func(c *web.Ctx) error {
		u, err := auth.Current[stAuthUser](c)
		if err != nil {
			return err
		}
		var opts []auth.TokenOption
		if p := c.Query("project"); p != "" {
			id, _ := strconv.ParseInt(p, 10, 64)
			opt, err := orgs.LimitTo(c, acme, u.id, rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", id)))
			if err != nil {
				return err
			}
			opts = append(opts, opt)
		}
		if _, _, err := a.CreateToken(c, u, "made", []string{"*"}, 0, opts...); err != nil {
			return err
		}
		return c.Text(http.StatusCreated, "ok")
	})
	call := func(method, path, token string) (int, string) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, method, path, nil)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}

	// What each token sees: projects, tasks, tags, notes.
	_, full := call(http.MethodGet, "/orgs/acme/seen", umaAll)
	for _, c := range []struct {
		who, token string
		code       int
		body       string
	}{
		{"tia's token on p1", tiaP1, 200, onP1},
		{"uma's token on p1", umaP1, 200, onP1}, // an admin's too
		{"uma's token on p3", umaP3, 200, "[1 0 0 0]"},
		{"tia's raw token on p2", plainToken("tia", string(scope(p2))), 200, "[0 0 0 0]"}, // never above her grants
		{"uma's raw token on a task", plainToken("uma", string(acme.Scope())+"/task:1"), 200, "[0 0 0 0]"},
		{"a token on the org", plainToken("uma", string(acme.Scope())), http.StatusForbidden, ""},
	} {
		code, body := call(http.MethodGet, "/orgs/acme/seen", c.token)
		if code != c.code || c.body != "" && body != c.body {
			t.Errorf("%s: %d %s, want %d %s (uma's own: %s)", c.who, code, body, c.code, c.body, full)
		}
	}
	if code, body := call(http.MethodGet, "/orgs/acme/can", umaP1); code != 200 || body != "true false false false 0" {
		// Scopes counts grants: uma's is the org's, outside p1.
		t.Errorf("uma's token on p1, checks: %d %s", code, body)
	}
	if code, body := call(http.MethodGet, "/orgs/acme/can", tiaP1); code != 200 || body != "true false false false 1" {
		t.Errorf("tia's token on p1, checks: %d %s", code, body)
	}

	// Elsewhere: another org's routes (404, as for a non-member), staff's
	// entry, and the app's own routes.
	for _, c := range []struct{ who, method, path, token string }{
		{"tia's token in globex", http.MethodGet, "/orgs/globex/seen", tiaP1},
		{"uma's token in globex", http.MethodGet, "/orgs/globex/seen", umaP1},
		{"staff's token on a globex project", http.MethodGet, "/orgs/globex/seen", plainToken("staff", string(globex.Scope())+"/project:1")},
	} {
		if code, body := call(c.method, c.path, c.token); code != http.StatusNotFound {
			t.Errorf("%s: %d %s, want 404", c.who, code, body)
		}
	}
	if code, _ := call(http.MethodGet, "/me", tiaP1); code != http.StatusForbidden {
		t.Errorf("tia's limited token outside the org: %d, want 403", code)
	}
	if code, body := call(http.MethodGet, "/me", umaAll); code != http.StatusOK || body != "uma" {
		t.Errorf("uma's token outside the org: %d %s", code, body)
	}

	// Changes: within the resource only.
	for what, want := range map[string]int{"tag": 403, "project": 403, "rename": 201, "task1": 201, "task2": 404, "note": 403} {
		if code, body := call(http.MethodPost, "/orgs/acme/write/"+what, tiaP1); code != want {
			t.Errorf("tia's token writing %s: %d %s, want %d", what, code, body, want)
		}
	}
	if code, _ := call(http.MethodPost, "/orgs/acme/write/rename", umaP3); code != http.StatusForbidden {
		t.Errorf("uma's token on p3 renaming p1: %d, want 403", code)
	}
	if code, body := call(http.MethodGet, "/orgs/acme/as", umaP1); code != 200 || body != "1" {
		t.Errorf("orgs.As in uma's token on p1: %d %s, want 1 project", code, body)
	}
	if code, _ := call(http.MethodPost, "/orgs/acme/new-org", umaP1); code != http.StatusForbidden {
		t.Errorf("a limited token creating an org: %d, want 403", code)
	}
	// Tokens made with a limited token: limited to the same resource.
	for q, want := range map[string]int{"": 403, "?project=" + strconv.FormatInt(p3.ID, 10): 403, "?project=" + strconv.FormatInt(p1.ID, 10): 201} {
		if code, body := call(http.MethodPost, "/orgs/acme/tokens"+q, umaP1); code != want {
			t.Errorf("uma's token on p1 making a token %q: %d %s, want %d", q, code, body, want)
		}
	}

	// Work carried from a limited token's request stays within it.
	if code, _ := call(http.MethodGet, "/orgs/acme/seen", umaP1); code != 200 || carried["orgs"] == "" {
		t.Fatalf("carried: %d %v", code, carried)
	}
	job := app.WithCarried(context.WithoutCancel(ctx), carried)
	if n, err := db.Query[stOProject](job).Count(); err != nil || n != 1 {
		t.Errorf("carried work of uma's token on p1 sees %d projects (%v), want 1", n, err)
	}
	if err := db.Create(job, &stOTag{Name: "job"}); !errors.Is(err, auth.ErrTokenScope) {
		t.Errorf("carried work of a limited token creating a tag: %v", err)
	}
	if _, err := auth.CurrentID(a.WithUser(job, "uma", auth.WithLimitTo(string(scope(p1))))); err != nil {
		t.Errorf("carried work in the token's org, its user: %v", err) // as a queued AI reply asks
	}

	// Deleted when the resource goes, and when the member leaves.
	tokens := func(user string) int {
		t.Helper()
		n, err := db.Query[auth.Token](ctx).Where(db.C("user_id").Eq(user), db.C("limited_to").Ne("")).Count()
		check(t, err)
		return int(n)
	}
	before := tokens("uma") // p1 (two: one made by the token), p3, raw ones
	check(t, orgs.RemoveResource(ctx, acme, scope(p3)))
	if n := tokens("uma"); n != before-1 {
		t.Errorf("uma's limited tokens after p3 was removed: %d, want %d", n, before-1)
	}
	if code, _ := call(http.MethodGet, "/orgs/acme/seen", umaP3); code != http.StatusUnauthorized {
		t.Errorf("uma's token on the removed p3: %d, want 401", code)
	}
	check(t, orgs.Sync(ctx, acme, "tia", scope(p1))) // her last grant: her seat goes
	if n := tokens("tia"); n != 0 {
		t.Errorf("tia's limited tokens after she left: %d", n)
	}
	check(t, orgs.RemoveMember(ctx, acme, "uma"))
	if n := tokens("uma"); n != 0 {
		t.Errorf("uma's limited tokens after she was removed: %d", n)
	}
	if code, _ := call(http.MethodGet, "/me", umaAll); code != http.StatusOK {
		t.Errorf("uma's unlimited token after she left acme: %d", code)
	}
	// Through a team: the seat goes with the last team.
	check(t, orgs.Assign(ctx, acme, "wen", scope(p1), "viewer"))
	team, err := orgs.CreateTeam(ctx, acme, "Token testers")
	check(t, err)
	check(t, orgs.AssignTeam(ctx, acme, team.ID, scope(p1), "viewer"))
	check(t, orgs.AddToTeam(ctx, acme, team.ID, "wen"))
	check(t, orgs.Unassign(ctx, acme, "wen", scope(p1), "viewer"))
	_ = limitTo("wen", p1)
	check(t, orgs.RemoveFromTeam(ctx, acme, team.ID, "wen"))
	if n := tokens("wen"); n != 0 {
		t.Errorf("wen's limited tokens after her last team: %d", n)
	}
	check(t, orgs.DeleteTeam(ctx, acme, team.ID))
	// Staff's limited token: its work doesn't enter as staff once they left.
	check(t, orgs.Assign(ctx, acme, "staff", scope(p1), "viewer"))
	staffP1 := limitTo("staff", p1)
	if code, _ := call(http.MethodGet, "/orgs/acme/seen", staffP1); code != 200 {
		t.Fatalf("staff's token on p1: %d", code)
	}
	staffJob := carried
	check(t, orgs.RemoveMember(ctx, acme, "staff"))
	if _, ok := orgs.Current(app.WithCarried(context.WithoutCancel(ctx), staffJob)); ok {
		t.Error("carried work of staff's limited token entered the org as staff")
	}
	check(t, orgs.Assign(ctx, acme, "vic", scope(p1), "viewer"))
	_ = limitTo("vic", p1)
	check(t, orgs.RemoveUser(ctx, "vic"))
	if n := tokens("vic"); n != 0 {
		t.Errorf("vic's limited tokens after RemoveUser: %d", n)
	}
}
