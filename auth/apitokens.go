// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/db/migrate"
	"anetos.dev/anetos/session"
	"anetos.dev/anetos/web"
)

// Token is an API token of a user, in the api_tokens table. Clients send
// it as "Authorization: Bearer <id>|<secret>"; only a hash of the secret
// is stored.
type Token struct {
	db.Model
	// UserID is the owner's AuthID.
	UserID string `db:"user_id" json:"user_id"`
	// Name says what the token is for ("CLI on my laptop").
	Name string `db:"name" json:"name"`
	// Hash is the SHA-256 of the secret, in hex.
	Hash string `db:"token_hash" json:"-"`
	// Abilities are what the token may do; "*" is everything.
	Abilities []string `db:"abilities,json" json:"abilities"`
	// LastUsedAt is when the token was last used (to the minute).
	LastUsedAt *time.Time `db:"last_used_at" json:"last_used_at"`
	// ExpiresAt is when the token stops working; nil for never.
	ExpiresAt *time.Time `db:"expires_at" json:"expires_at"`
	// LimitedTo is the resource the token is limited to ([LimitTo]), as
	// its chain from its org ("org:3/project:7"); "" for none.
	LimitedTo string `db:"limited_to" json:"limited_to,omitempty"`
}

// TableName implements db.Tabler.
func (Token) TableName() string { return "api_tokens" }

// Can reports whether the token has the ability ("*" has them all).
func (t *Token) Can(ability string) bool {
	return slices.Contains(t.Abilities, "*") || slices.Contains(t.Abilities, ability)
}

// Migrations returns the migration creating the api_tokens table, for
// migrate.New.
func Migrations() *migrate.Set {
	s := migrate.NewSet("auth")
	s.AddFunc("2026_10_01_000200_create_api_tokens_table",
		func(s *migrate.Schema) error {
			return s.Create("api_tokens", func(t *migrate.Table) {
				t.ID()
				t.String("user_id", 255)
				t.String("name", 255)
				t.String("token_hash", 64).Unique()
				t.JSON("abilities")
				t.Timestamp("last_used_at").Nullable()
				t.Timestamp("expires_at").Nullable()
				t.Timestamps()
				t.Index("user_id")
			})
		},
		func(s *migrate.Schema) error { return s.Drop("api_tokens") })
	s.AddFunc("2026_12_12_000100_add_limited_to_to_api_tokens",
		func(s *migrate.Schema) error {
			return s.Alter("api_tokens", func(t *migrate.Table) {
				t.String("limited_to", 255).Default("")
				t.Index("limited_to")
			})
		},
		func(s *migrate.Schema) error {
			return s.Alter("api_tokens", func(t *migrate.Table) {
				t.DropIndex("limited_to")
				t.DropColumn("limited_to")
			})
		})
	return s
}

var (
	colID        = db.Col[int64]("id")
	colUserID    = db.Col[string]("user_id")
	colLastUsed  = db.Col[*time.Time]("last_used_at")
	colLimitedTo = db.Col[string]("limited_to")
)

var errTokenActing = &statusError{http.StatusForbidden, "auth: API tokens can't be created while impersonating another user"}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// TokenOption configures [Auth.CreateToken].
type TokenOption func(*tokenOptions)

type tokenOptions struct {
	user, limit string
}

// LimitTo limits the token of the user with userID to one resource,
// given as its chain from its org ("org:3/project:7", rbac.ChainOf): its
// requests are refused ([ErrTokenScope]) outside that org's routes, and
// package auth/rbac limits them to the resource there
// (rbac.Grants.LimitTo), never above the user's own grants on it.
// [Auth.CreateToken] refuses it for another user. Package orgs gives the
// option once it has checked the resource and the user (orgs.LimitTo);
// LimitTo itself checks nothing, and a token limited to something that
// isn't a resource's chain allows nothing.
func LimitTo(userID, resource string) TokenOption {
	return func(o *tokenOptions) { o.user, o.limit = userID, resource }
}

// errTokenWider refuses a limited token creating a token it couldn't be.
var errTokenWider = fmt.Errorf("%w: a token limited to a resource can't create one with abilities it lacks or a later expiry", ErrForbidden)

// CreateToken issues an API token for u with abilities ("*" for all),
// expiring after ttl (0: never). It returns the token to give the client,
// shown once (only its hash is stored), and the stored Token. Not while
// impersonating another user ([Auth.Impersonate]): a token would outlive the
// impersonation and its checks (403). A request logged in with a token
// limited to a resource creates only tokens limited to it
// ([ErrTokenScope]), with none of abilities it lacks and expiring no
// later (403).
//
//	plain, tok, err := a.CreateToken(c, u, "deploy script", []string{"deploy"}, 90*24*time.Hour)
func (a *Auth[U]) CreateToken(ctx context.Context, u U, name string, abilities []string, ttl time.Duration, opts ...TokenOption) (string, *Token, error) {
	if s := session.From(ctx); s != nil && s.GetString(keyImpersonator) != "" {
		return "", nil, errTokenActing
	}
	secret := randomToken()
	var o tokenOptions
	for _, opt := range opts {
		opt(&o)
	}
	if o.limit != "" && o.user != u.AuthID() {
		return "", nil, errors.New("auth: CreateToken: the LimitTo option is another user's")
	}
	t := &Token{UserID: u.AuthID(), Name: name, Hash: hashSecret(secret), Abilities: slices.Clone(abilities), LimitedTo: o.limit}
	if t.Abilities == nil {
		t.Abilities = []string{}
	}
	if ttl > 0 {
		exp := a.now().Add(ttl).UTC()
		t.ExpiresAt = &exp
	}
	if cur, ok := CurrentToken(ctx); ok && cur.LimitedTo != "" {
		if t.LimitedTo != cur.LimitedTo {
			return "", nil, ErrTokenScope
		}
		for _, ab := range t.Abilities {
			if !cur.Can(ab) {
				return "", nil, errTokenWider
			}
		}
		if cur.ExpiresAt != nil && (t.ExpiresAt == nil || t.ExpiresAt.After(*cur.ExpiresAt)) {
			return "", nil, errTokenWider
		}
	}
	if err := db.Create(ctx, t); err != nil {
		return "", nil, err
	}
	return strconv.FormatInt(t.ID, 10) + "|" + secret, t, nil
}

// Tokens returns u's API tokens, newest first.
func (a *Auth[U]) Tokens(ctx context.Context, u U) ([]Token, error) {
	return db.Query[Token](ctx).Where(colUserID.Eq(u.AuthID())).OrderBy(colID.Desc()).Get()
}

// RevokeToken deletes u's API token id. Revoking a token that isn't
// there, or isn't u's, does nothing.
func (a *Auth[U]) RevokeToken(ctx context.Context, u U, id int64) error {
	_, err := db.Query[Token](ctx).Where(colID.Eq(id), colUserID.Eq(u.AuthID())).Delete()
	return err
}

func parseID(s string) (int64, bool) {
	id, err := strconv.ParseInt(s, 10, 64)
	return id, err == nil && id > 0
}

// RevokeAllTokens deletes every API token of u: after a password reset,
// say, so that whoever had the account loses its API access too.
func (a *Auth[U]) RevokeAllTokens(ctx context.Context, u U) error {
	_, err := db.Query[Token](ctx).Where(colUserID.Eq(u.AuthID())).Delete()
	return err
}

// RevokeOtherTokens deletes every API token of u but keep (the
// request's, after a password change through the API, say: the API's
// "log out other devices"). A keep of 0 keeps none.
func (a *Auth[U]) RevokeOtherTokens(ctx context.Context, u U, keep int64) error {
	_, err := db.Query[Token](ctx).Where(colUserID.Eq(u.AuthID()), colID.Ne(keep)).Delete()
	return err
}

// RevokeTokensIn deletes the API tokens limited to resource or to a
// chain under it ([LimitTo]); to an org's resources, given its scope
// ("org:3"). With userIDs, only those users' tokens: package orgs calls
// it when a member leaves an org, and when a resource is deleted. An app
// without the api_tokens table has none to delete.
func RevokeTokensIn(ctx context.Context, resource string, userIDs ...string) error {
	if resource == "" {
		return errors.New("auth: RevokeTokensIn needs a scope")
	}
	if ok, err := hasTokensTable(ctx); err != nil || !ok {
		return err
	}
	q := db.Query[Token](ctx).Where(colLimitedTo.StartsWith(resource))
	if len(userIDs) > 0 {
		q = q.Where(colUserID.In(userIDs...))
	}
	rows, err := q.ForUpdate().Get()
	if err != nil {
		return err
	}
	var ids []int64
	for _, t := range rows {
		// Exactly: LIKE may ignore case, and "org:3" mustn't take "org:30/…".
		if (t.LimitedTo == resource || strings.HasPrefix(t.LimitedTo, resource+"/")) &&
			(len(userIDs) == 0 || slices.Contains(userIDs, t.UserID)) {
			ids = append(ids, t.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	_, err = db.Query[Token](ctx).Where(colID.In(ids...)).Delete()
	return err
}

// hasTokensTable reports whether the database has the api_tokens table
// (Migrations).
func hasTokensTable(ctx context.Context) (bool, error) {
	d, err := db.From(ctx)
	if err != nil {
		return false, err
	}
	var q string
	switch d.Dialect().Name() {
	case "postgres":
		q = "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = ?"
	case "mysql":
		q = "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?"
	default:
		q = "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?"
	}
	n, err := db.RawFirst[int64](ctx, q, Token{}.TableName())
	return n > 0, err
}

// lookup finds the Token of a plain "<id>|<secret>" token.
func lookup(ctx context.Context, plain string) (*Token, error) {
	idText, secret, ok := strings.Cut(plain, "|")
	id, valid := parseID(idText)
	if !ok || !valid || secret == "" {
		return nil, nil
	}
	t, err := db.Find[Token](ctx, id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(t.Hash), []byte(hashSecret(secret))) != 1 {
		return nil, nil
	}
	if t.ExpiresAt != nil && !anetos.Now(ctx).Before(*t.ExpiresAt) {
		return nil, nil
	}
	return &t, nil
}

// TokenMiddleware logs in the user of the request's API token, sent as
// "Authorization: Bearer <token>". A request without one (or with another
// Authorization scheme) goes through as a guest: put [Auth.Require] after
// it to refuse those. One with an invalid, expired or revoked token gets
// 401. Use it on API routes, in a group of their own: without the session
// middleware and web.CSRF, which would refuse API clients' posts. API
// descriptions (package web/openapi) list that 401.
func (a *Auth[U]) TokenMiddleware(next http.Handler) http.Handler {
	return web.Documented(a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st := stateFrom(r.Context())
		st.mu.Lock()
		st.bearer = true // Require's 401s name the scheme
		st.mu.Unlock()
		scheme, plain, found := strings.Cut(r.Header.Get("Authorization"), " ")
		if !found || !strings.EqualFold(scheme, "Bearer") {
			next.ServeHTTP(w, r) // no token (other schemes are someone else's)
			return
		}
		ctx := r.Context()
		t, err := lookup(ctx, strings.TrimSpace(plain))
		if err != nil {
			web.WriteError(w, r, err)
			return
		}
		if t == nil {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
			web.WriteError(w, r, ErrUnauthenticated)
			return
		}
		u, err := a.users.ByID(ctx, t.UserID)
		if notFound(err) || err == nil && a.disabled(u) {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
			web.WriteError(w, r, ErrUnauthenticated)
			return
		}
		if err != nil {
			web.WriteError(w, r, err)
			return
		}
		if now := a.now().UTC().Truncate(time.Microsecond); t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) >= time.Minute {
			// At most one write a minute per token.
			if _, err := db.Query[Token](ctx).Where(colID.Eq(t.ID)).
				Update(colLastUsed.Set(&now)); err != nil {
				a.log.Warn("auth: recording a token's use failed", "error", err)
			}
			t.LastUsedAt = &now
		}
		stateFrom(ctx).set(u, t)
		next.ServeHTTP(w, r)
	})), tokenDoc)
}

// tokenDoc is what TokenMiddleware tells API descriptions
// (web.Documented): a token sent may be refused.
var tokenDoc = web.MiddlewareDoc{Name: "auth.Auth.TokenMiddleware", Responses: map[int]string{
	http.StatusUnauthorized: "The API token is invalid, expired or revoked.",
}}

// CurrentToken returns the API token the request authenticated with, and
// whether it did.
func CurrentToken(ctx context.Context) (*Token, bool) {
	st := stateFrom(ctx)
	if st == nil {
		return nil, false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.token, st.token != nil
}

// TokenCan reports whether the request may do ability: a request logged
// in with an API token needs the ability on the token; one logged in
// with a session (the app's own pages and front end) may do anything its
// user may. A guest may do nothing, nor a token limited to a resource
// outside its org's routes ([LimitTo]).
func TokenCan(ctx context.Context, ability string) bool {
	if t, ok := CurrentToken(ctx); ok && !t.Can(ability) {
		return false
	}
	return Check(ctx)
}

// RequireAbilities is middleware letting through requests that may do
// every one of abilities ([TokenCan]): a token needs them (or "*"); a
// session's request may do anything its user may. A token without them
// gets 403, a guest 401 with "WWW-Authenticate: Bearer" (never the
// login page: put it after [Auth.Require], which sends a page's guests
// there):
//
//	loggedIn := api.Group("", a.Require)
//	loggedIn.With(auth.RequireAbilities("bookmarks:write")).Post("/bookmarks", web.H(h.Create))
//
// API descriptions (package web/openapi) list the abilities as the
// bearer token's scopes, and the 403. It panics without abilities.
func RequireAbilities(abilities ...string) web.Middleware {
	if len(abilities) == 0 {
		panic("auth: RequireAbilities needs abilities")
	}
	doc := web.MiddlewareDoc{Name: "auth.RequireAbilities", Detail: strings.Join(abilities, ", "), Security: "bearer", Scopes: slices.Clone(abilities), Responses: map[int]string{
		http.StatusUnauthorized: "The request isn't logged in: it has no valid API token.",
		http.StatusForbidden:    "The token lacks an ability the operation needs: " + strings.Join(abilities, ", ") + ".",
	}}
	return func(next http.Handler) http.Handler {
		return web.Documented(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := currentID(r.Context(), false); err != nil { // as Require: a limited token's scope is checked where its user is asked for
				// A guest: 401, naming the scheme, as Require answers an
				// API's; a failure to load the user is that error (500).
				if errors.Is(err, ErrUnauthenticated) {
					w.Header().Set("WWW-Authenticate", "Bearer")
				}
				web.WriteError(w, r, err)
				return
			}
			for _, ab := range abilities {
				if t, ok := CurrentToken(r.Context()); ok && !t.Can(ab) {
					web.WriteError(w, r, ErrForbidden)
					return
				}
			}
			next.ServeHTTP(w, r)
		}), doc)
	}
}
