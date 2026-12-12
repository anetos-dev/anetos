// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/db/migrate"
	"anetos.dev/anetos/encryption"
	"anetos.dev/anetos/internal/tokenscope"
)

func init() {
	extra = append(extra, test{"AuthTokens", testAuthTokens})
}

type stAuthUser struct{ id string }

func (u stAuthUser) AuthID() string     { return u.id }
func (stAuthUser) AuthPassword() string { return "" }

// testAuthTokens issues and checks API tokens in the table
// auth.Migrations creates.
func testAuthTokens(t *testing.T, ctx context.Context) {
	r, err := migrate.NewRunner(d(ctx), []*migrate.Set{auth.Migrations()}, migrate.WithTable("st_auth_migrations"))
	check(t, err)
	_, err = r.Up(ctx)
	check(t, err)
	t.Cleanup(func() {
		ctx := context.WithoutCancel(ctx)
		_, _ = db.Exec(ctx, "DROP TABLE IF EXISTS api_tokens")
		_, _ = db.Exec(ctx, "DROP TABLE IF EXISTS st_auth_migrations")
	})
	k, _ := encryption.ParseKey(encryption.GenerateKey())
	enc, _ := encryption.NewEncrypter(k)
	cfg, err := auth.LoadConfig(nil)
	check(t, err)
	a, err := auth.NewWithConfig(cfg, auth.Users[stAuthUser]{
		ByID: func(_ context.Context, id string) (stAuthUser, error) {
			if id == "gone" {
				return stAuthUser{}, auth.ErrUserNotFound
			}
			return stAuthUser{id}, nil
		},
		ByLogin: func(context.Context, string) (stAuthUser, error) { return stAuthUser{}, auth.ErrUserNotFound },
	}, enc)
	check(t, err)

	ada := stAuthUser{"ada"}
	plain, tok, err := a.CreateToken(ctx, ada, "cli", []string{"posts:read"}, 0)
	check(t, err)
	expired, _, err := a.CreateToken(ctx, ada, "old", []string{"*"}, time.Millisecond)
	check(t, err)
	orphan, _, err := a.CreateToken(ctx, stAuthUser{"gone"}, "orphan", nil, 0)
	check(t, err)
	time.Sleep(5 * time.Millisecond)

	var seen string
	var can, canWrite bool
	h := a.TokenMiddleware(a.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.User[stAuthUser](r.Context())
		seen = u.id
		can, canWrite = auth.TokenCan(r.Context(), "posts:read"), auth.TokenCan(r.Context(), "posts:write")
	})))
	call := func(header string) int {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api", nil)
		req.Header.Set("Accept", "application/json")
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	if code := call("Bearer " + plain); code != http.StatusOK || seen != "ada" || !can || canWrite {
		t.Errorf("valid token: %d user %q can %v/%v", code, seen, can, canWrite)
	}
	got, err := db.Find[auth.Token](ctx, tok.ID)
	check(t, err)
	if got.LastUsedAt == nil || got.Hash == plain || len(got.Abilities) != 1 {
		t.Errorf("stored token: %+v", got)
	}
	for name, header := range map[string]string{
		"wrong secret": "Bearer " + plain + "x",
		"expired":      "Bearer " + expired,
		"no user":      "Bearer " + orphan,
		"not a token":  "Bearer abc",
		"basic":        "Basic YTpi",
		"none":         "",
	} {
		if code := call(header); code != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, code)
		}
	}

	list, err := a.Tokens(ctx, ada)
	check(t, err)
	if len(list) != 2 || list[0].Name != "old" {
		t.Errorf("tokens: %+v", list)
	}
	check(t, a.RevokeToken(ctx, stAuthUser{"bob"}, tok.ID)) // not bob's
	if code := call("Bearer " + plain); code != http.StatusOK {
		t.Errorf("revoked by another user: %d", code)
	}
	check(t, a.RevokeToken(ctx, ada, tok.ID))
	if code := call("Bearer " + plain); code != http.StatusUnauthorized {
		t.Errorf("revoked token: %d", code)
	}
	check(t, a.RevokeAllTokens(ctx, ada))
	if list, _ := a.Tokens(ctx, ada); len(list) != 0 {
		t.Errorf("tokens after RevokeAllTokens: %d", len(list))
	}

	testLimitedTokens(t, ctx, a, r)
}

// testLimitedTokens checks tokens limited to a resource (auth.LimitTo)
// outside its org: let through by Require, refused their user; creating
// tokens; RevokeTokensIn; the migration back and forth.
func testLimitedTokens(t *testing.T, ctx context.Context, a *auth.Auth[stAuthUser], r *migrate.Runner) {
	ada := stAuthUser{"ada"}
	limited, ltok, err := a.CreateToken(ctx, ada, "ci", []string{"*"}, 0, auth.LimitTo("ada", "org:3/project:7"))
	check(t, err)
	if got, err := db.Find[auth.Token](ctx, ltok.ID); err != nil || got.LimitedTo != "org:3/project:7" {
		t.Errorf("stored limited token: %+v %v", got, err)
	}
	var seen string
	var idErr, createErr, sameErr error
	var checked, ran bool
	h := a.TokenMiddleware(a.Require(auth.RequireAbilities("x")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ran = true
		u, _ := auth.User[stAuthUser](r.Context())
		seen = u.id
		_, idErr = auth.CurrentID(r.Context())
		checked = auth.Check(r.Context())
		_, _, createErr = a.CreateToken(r.Context(), ada, "more", []string{"*"}, 0)
		_, _, sameErr = a.CreateToken(r.Context(), ada, "same", []string{"*"}, 0, auth.LimitTo("ada", "org:3/project:8"))
		if idErr != nil {
			http.Error(w, idErr.Error(), http.StatusForbidden)
		}
	}))))
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api", nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+limited)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if !ran || w.Code != http.StatusForbidden || seen != "" || checked || !errors.Is(idErr, auth.ErrTokenScope) {
		t.Errorf("a limited token outside its org: ran %v, %d, user %q, Check %v, %v", ran, w.Code, seen, checked, idErr)
	}
	if !errors.Is(createErr, auth.ErrTokenScope) || !errors.Is(sameErr, auth.ErrTokenScope) {
		t.Errorf("tokens created by a limited token: %v, %v", createErr, sameErr)
	}

	// A limited token's new tokens: no ability it lacks, no later expiry;
	// the option is its user's.
	narrow, _, err := a.CreateToken(ctx, ada, "narrow", []string{"x"}, time.Hour, auth.LimitTo("ada", "org:3/project:7"))
	check(t, err)
	var made []error
	mk := a.TokenMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := auth.LimitTo("ada", "org:3/project:7")
		for _, c := range []struct {
			abilities []string
			ttl       time.Duration
		}{{[]string{"*"}, time.Minute}, {[]string{"x"}, 0}, {[]string{"x"}, 2 * time.Hour}, {[]string{"x"}, 30 * time.Minute}} {
			_, _, err := a.CreateToken(r.Context(), ada, "m", c.abilities, c.ttl, limit)
			made = append(made, err)
		}
	}))
	req = httptest.NewRequestWithContext(ctx, http.MethodGet, "/api", nil)
	req.Header.Set("Authorization", "Bearer "+narrow)
	mk.ServeHTTP(httptest.NewRecorder(), req)
	if len(made) != 4 || !auth.IsDenied(made[0]) || !auth.IsDenied(made[1]) || !auth.IsDenied(made[2]) || made[3] != nil {
		t.Errorf("tokens made by a narrow limited token: %v", made)
	}
	if _, _, err := a.CreateToken(ctx, stAuthUser{"bob"}, "x", nil, 0, auth.LimitTo("ada", "org:3/project:7")); err == nil {
		t.Error("CreateToken with another user's LimitTo")
	}

	// Work done for such a request: limited the same way.
	for _, opts := range [][]auth.UserOption{
		{auth.WithLimitTo("org:3/project:7"), auth.WithAbilities([]string{"x"})},
		{auth.WithAbilities([]string{"x"}), auth.WithLimitTo("org:3/project:7")},
	} {
		acting := a.WithUser(ctx, "ada", opts...)
		_, outside := auth.CurrentID(acting)
		id, inside := auth.CurrentID(tokenscope.Enter(acting, "org:3"))
		tok, _ := auth.CurrentToken(acting)
		if !errors.Is(outside, auth.ErrTokenScope) || inside != nil || id != "ada" || tok.LimitedTo != "org:3/project:7" || !slices.Equal(tok.Abilities, []string{"x"}) {
			t.Errorf("WithLimitTo: %v, %q %v, %+v", outside, id, inside, tok)
		}
	}

	// RevokeTokensIn: exactly the scope and the chains under it.
	scopes := map[string]string{"a": "org:3/project:7", "b": "org:3/project:7/env:1", "c": "org:30/project:1",
		"d": "org:3/project:70", "e": "org:3", "f": "Org:3/project:7", "g": "org:3/project:7"}
	ids := map[string]int64{}
	for name, scope := range scopes {
		user := ada
		if name == "g" {
			user = stAuthUser{"bob"}
		}
		_, tok, err := a.CreateToken(ctx, user, name, nil, 0, auth.LimitTo(user.id, scope))
		check(t, err)
		ids[name] = tok.ID
	}
	left := func() string {
		t.Helper()
		var out []string
		for name, id := range ids {
			if _, err := db.Find[auth.Token](ctx, id); err == nil {
				out = append(out, name)
			}
		}
		slices.Sort(out)
		return strings.Join(out, "")
	}
	check(t, auth.RevokeTokensIn(ctx, "org:3/project:7", "ada"))
	if got := left(); got != "cdefg" {
		t.Errorf("after revoking ada's in org:3/project:7: %s left, want cdefg", got)
	}
	check(t, auth.RevokeTokensIn(ctx, "org:3"))
	if got := left(); got != "cf" {
		t.Errorf("after revoking org:3's: %s left, want cf", got)
	}
	if err := auth.RevokeTokensIn(ctx, ""); err == nil {
		t.Error("RevokeTokensIn without a scope")
	}

	// The migration down and up again; none to revoke without the table.
	_, err = r.Reset(ctx)
	check(t, err)
	check(t, auth.RevokeTokensIn(ctx, "org:3"))
	_, err = r.Up(ctx)
	check(t, err)
	if _, _, err := a.CreateToken(ctx, ada, "again", nil, 0, auth.LimitTo("ada", "org:1/project:1")); err != nil {
		t.Errorf("after the migration again: %v", err)
	}
}
