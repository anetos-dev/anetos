// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/internal/rowfilter"
	"anetos.dev/anetos/internal/tokenscope"
	"anetos.dev/anetos/session"
	"anetos.dev/anetos/web"
)

// state is the current org of a context.
type state struct {
	org   *Org
	user  string // the user the org's resources are shown to; "" for the request's
	limit string // carried work's: the resource the request's API token was limited to
	each  bool   // Each: no user, no limit on what's visible
}

type stateKey struct{}

func stateOf(ctx context.Context) *state {
	st, _ := ctx.Value(stateKey{}).(*state)
	return st
}

// Current returns the current org: the request's ([Orgs.Group]), or the
// one [As] or [Each] set. false if there is none.
func Current(ctx context.Context) (*Org, bool) {
	if st := stateOf(ctx); st != nil && st.org != nil {
		return st.org, true
	}
	return nil, false
}

// As returns ctx in org, acting for the user with userID: package db
// shows that user's rows of the org, as in a request of theirs. For
// seeders, tests, commands and code outside requests. With a nil org it
// acts for the user outside any org, as for [Create]. The user's grants
// decide what they see; [As] checks nothing else. In a request logged in
// with an API token limited to a resource ([LimitTo]), or in work it
// started, the limit stays. From a context of [Unfiltered], the filters
// apply again.
func As(ctx context.Context, org *Org, userID string) context.Context {
	st := &state{org: org, user: userID}
	if cur := stateOf(ctx); cur != nil {
		st.limit = cur.limit
	}
	if tok, ok := auth.CurrentToken(ctx); ok && tok.LimitedTo != "" {
		st.limit = tok.LimitedTo
	}
	return context.WithValue(rowfilter.Filtered(ctx), stateKey{}, st) // filtered, even from an Unfiltered context
}

// Each calls fn with ctx in each org in turn, by ID (deleted ones left
// out), for scheduled tasks
// and commands that act on every org: in fn, package db shows the org's
// rows, every one of them (there is no user to limit what's visible),
// filtered even when ctx comes from [Unfiltered]. It stops at fn's
// first error.
func Each(ctx context.Context, fn func(ctx context.Context, org *Org) error) error {
	var after int64
	for {
		batch, err := db.Query[Org](ctx).Where(colID.Gt(after), colDeletedAt.IsNull()).OrderBy(colID.Asc()).Limit(100).Get()
		if err != nil {
			return err
		}
		for i := range batch {
			org := batch[i]
			if err := fn(context.WithValue(rowfilter.Filtered(ctx), stateKey{}, &state{org: &org, each: true}), &org); err != nil {
				return err
			}
			after = org.ID
		}
		if len(batch) < 100 {
			return nil
		}
	}
}

// In returns ctx in org with no user: package db shows every row of the
// org, as [Each] does. For seeders, factories, tests and commands that
// act on one org's data as a whole. Like [Each] and [Unfiltered], it
// lifts the limit of a limited API token ([LimitTo]): call it only where
// the app means to. From a context of [Unfiltered], the filters apply
// again.
func In(ctx context.Context, org *Org) context.Context {
	return context.WithValue(rowfilter.Filtered(ctx), stateKey{}, &state{org: org, each: true})
}

// Unfiltered returns ctx in which package db filters no org-owned model:
// every org's rows, as for upkeep across orgs. SQL written by hand may
// name org-owned tables in it ([ErrRawSQL] otherwise). It logs reason
// and the caller's place; security:check lists each call (rule
// orgs.unfiltered), so write reason as a constant string; it is
// required.
//
//	ctx = orgs.Unfiltered(ctx, "nightly billing run")
func Unfiltered(ctx context.Context, reason string) context.Context {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		panic("orgs: Unfiltered needs a reason")
	}
	log := slog.Default()
	if o, err := from(ctx); err == nil {
		log = o.log
	}
	at := "?"
	if _, file, line, ok := runtime.Caller(1); ok {
		at = file + ":" + strconv.Itoa(line)
	}
	log.InfoContext(ctx, "orgs: unfiltered", "reason", reason, "at", at)
	return rowfilter.Unfiltered(ctx)
}

// userOf returns the user to show an org's resources to in ctx, and
// their grants: As's, or the request's.
func userOf(ctx context.Context, st *state) (string, *rbac.Grants, error) {
	if st.user != "" {
		g, err := rbac.Of(ctx, st.user)
		if err == nil && st.limit != "" {
			g = g.LimitTo(rbac.Scope(st.limit))
		}
		return st.user, g, err
	}
	id, err := auth.CurrentID(ctx)
	if errors.Is(err, auth.ErrUnauthenticated) {
		return "", nil, appBug{fmt.Errorf("%w in org %s", ErrNoUser, st.org.Slug)}
	}
	if err != nil {
		return "", nil, err
	}
	g, err := rbac.Current(ctx) // with an API token's abilities as a ceiling
	return id, g, err
}

// limited reports whether ctx is limited to a resource: the request's
// API token is, or the work's.
func limited(ctx context.Context) bool {
	if st := stateOf(ctx); st != nil && st.limit != "" {
		return true
	}
	tok, ok := auth.CurrentToken(ctx)
	return ok && tok.LimitedTo != ""
}

// limitOf returns the resource that ctx is limited to: the one the
// request's API token is limited to (auth.LimitTo), or carried work's.
func limitOf(ctx context.Context, st *state) (string, bool) {
	switch {
	case st.each:
		return "", false
	case st.user != "":
		return st.limit, st.limit != ""
	}
	if tok, ok := auth.CurrentToken(ctx); ok && tok.LimitedTo != "" {
		return tok.LimitedTo, true
	}
	return "", false
}

// capture and restore carry the current org and its user into jobs and
// async listeners.
func capture(ctx context.Context) string {
	st := stateOf(ctx)
	if st == nil || st.org == nil {
		return ""
	}
	v := url.Values{"org": {strconv.FormatInt(st.org.ID, 10)}}
	switch {
	case st.each:
		v.Set("each", "1")
	case st.user != "":
		v.Set("user", st.user)
	default:
		if id, err := auth.CurrentID(ctx); err == nil {
			v.Set("user", id)
		}
	}
	if limit, ok := limitOf(ctx, st); ok {
		v.Set("limit", limit) // the work stays within the token's resource
	}
	return v.Encode()
}

func restore(ctx context.Context, value string) context.Context {
	v, err := url.ParseQuery(value)
	if err != nil {
		return ctx
	}
	id, err := strconv.ParseInt(v.Get("org"), 10, 64)
	if err != nil {
		return ctx
	}
	org, err := db.Query[Org](rowfilter.Unfiltered(ctx)).Where(colDeletedAt.IsNull()).Find(id)
	if err != nil {
		// The org is gone: the work runs without one, so its statements
		// on owned models fail (ErrNoOrg) rather than reach another's.
		anetos.Logger(ctx).WarnContext(ctx, "orgs: the org of carried work is gone", "org", id, "error", err)
		return ctx
	}
	if v.Get("each") == "1" {
		return context.WithValue(ctx, stateKey{}, &state{org: &org, each: true})
	}
	user, limit := v.Get("user"), v.Get("limit")
	ok, err := hasSeat(ctx, org.ID, user)
	if err == nil && !ok && user != "" && limit == "" { // a limited token's work never enters as staff
		var g *rbac.Grants
		if g, err = rbac.Of(ctx, user); err == nil {
			ok = g.Can(EnterAny)
		}
	}
	if err != nil || !ok {
		// The user left the org since: the work runs without one.
		anetos.Logger(ctx).WarnContext(ctx, "orgs: the user of carried work is no longer in its org", "org", org.Slug, "user", user, "error", err)
		return ctx
	}
	if limit != "" {
		ctx = tokenscope.Enter(ctx, string(org.Scope())) // where a limited token's user may be asked for
	}
	return context.WithValue(ctx, stateKey{}, &state{org: &org, user: user, limit: limit})
}

// Group returns the router of the org's pages, under r: /orgs/{org}
// (ORGS_PATH_PREFIX) with the path strategy, r itself for the orgs'
// hosts with the subdomain strategy. Its middleware makes the org named
// by the URL the current one, for members with a seat in it and staff
// holding [EnterAny] (logged); others get 404, so an org's existence
// isn't confirmed. A request with an API token limited to a resource
// ([LimitTo]) gets in only to that resource's org, never as staff. Put it
// after the auth middleware and auth's Require.
// Route URLs in the org's pages fill {org} from the current org
// (web.Router.ParamFromContext); [URL] links into an org from outside.
//
//	in := o.Group(loggedIn)
//	in.Get("/projects", h.Projects).Name("projects.index") // /orgs/acme/projects
//
// With the subdomain strategy, the org's routes are r's with the
// middleware, on every host: a route of the app's own site can't have the
// same method and path as one of an org's.
func (o *Orgs) Group(r *web.Router) *web.Router {
	if o.cfg.Strategy == StrategySubdomain {
		return r.With(o.middleware)
	}
	return r.Group("/"+o.cfg.PathPrefix+"/{org}", o.middleware).ParamFromContext("org", func(ctx context.Context) (string, bool) {
		org, ok := Current(ctx)
		if !ok {
			return "", false
		}
		return org.Slug, true
	})
}

// middleware finds the request's org and lets in its members.
func (o *Orgs) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		slug := r.PathValue("org")
		if o.cfg.Strategy == StrategySubdomain {
			slug = o.subdomain(r.Host)
		}
		notFound := web.Error(http.StatusNotFound, http.StatusText(http.StatusNotFound))
		if !slugRe.MatchString(slug) {
			web.WriteError(w, r, notFound)
			return
		}
		// A token limited to a resource is checked once the org is known
		// (404 for another org's); the user is asked for in its org.
		tok, _ := auth.CurrentToken(ctx)
		limited := tok != nil && tok.LimitedTo != ""
		probe := ctx
		if limited {
			probe = tokenscope.Enter(ctx, tokenscope.Tenant(tok.LimitedTo))
		}
		user, err := auth.CurrentID(probe)
		if err != nil {
			web.WriteError(w, r, err)
			return
		}
		org, err := db.Query[Org](ctx).Where(colSlug.Eq(slug), colDeletedAt.IsNull()).First()
		if errors.Is(err, db.ErrNotFound) || err == nil && org.Slug != slug {
			web.WriteError(w, r, notFound)
			return
		}
		if err != nil {
			web.WriteError(w, r, err)
			return
		}
		if limited && tokenscope.Tenant(tok.LimitedTo) != string(org.Scope()) {
			web.WriteError(w, r, notFound)
			return
		}
		ctx = tokenscope.Enter(ctx, string(org.Scope()))
		seated, err := hasSeat(ctx, org.ID, user)
		if err != nil {
			web.WriteError(w, r, err)
			return
		}
		if !seated {
			if !rbac.Can(ctx, EnterAny) {
				web.WriteError(w, r, notFound)
				return
			}
			if err := o.staffEntered(ctx, &org, user); err != nil {
				web.WriteError(w, r, err)
				return
			}
		}
		ctx = context.WithValue(ctx, stateKey{}, &state{org: &org})
		if s := session.From(ctx); s != nil && s.GetString(lastKey) != org.Slug {
			s.Put(lastKey, org.Slug)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// staffEntered records that staff entered the org: logged, and an
// "orgs.staff_entered" entry with its StaffEntered event, once per
// session, org and user (on every request without a session).
func (o *Orgs) staffEntered(ctx context.Context, org *Org, user string) error {
	s := session.From(ctx)
	var seen []string
	if s != nil {
		seen = strings.Fields(s.GetString(staffKey + user))
		if slices.Contains(seen, org.Slug) {
			return nil
		}
	}
	o.log.InfoContext(ctx, "orgs: staff entered an org", "org", org.Slug, "user", user)
	if err := o.notify(ctx, org, "staff_entered", map[string]any{"user": user}, StaffEntered{Org: *org, UserID: user}); err != nil {
		return err
	}
	if s != nil {
		// The orgs entered in this session (slugs have no spaces), the
		// latest staffSeen.
		seen = append(seen, org.Slug)
		s.Put(staffKey+user, strings.Join(seen[max(0, len(seen)-staffSeen):], " "))
	}
	return nil
}

// staffSeen is how many orgs entered a session remembers, not to record
// them again.
const staffSeen = 50

// Enter makes org the current org of ctx, as [Orgs.Group] does for a
// request, for the request's logged-in user: a member with a seat in it,
// or staff holding [EnterAny], whose entry is recorded as Group records
// it (the admin's org pages). It returns [ErrNotMember] for anyone else,
// auth.ErrUnauthenticated with no logged-in user, db.ErrNotFound for a
// deleted org, and auth.ErrTokenScope for an API token limited to a
// resource. Unlike [In], the work then has the user,
// and their grants, in the org.
func Enter(ctx context.Context, org *Org) (context.Context, error) {
	o, err := from(ctx)
	if err != nil {
		return ctx, err
	}
	if limited(ctx) {
		return ctx, auth.ErrTokenScope
	}
	user, err := auth.CurrentID(ctx)
	if err != nil {
		return ctx, err
	}
	cur, err := db.Query[Org](rowfilter.Unfiltered(ctx)).Where(colID.Eq(org.ID), colDeletedAt.IsNull()).First()
	if err != nil {
		return ctx, err
	}
	seated, err := hasSeat(ctx, cur.ID, user)
	if err != nil {
		return ctx, err
	}
	if !seated {
		if !rbac.Can(ctx, EnterAny) {
			return ctx, ErrNotMember
		}
		if err := o.staffEntered(ctx, &cur, user); err != nil {
			return ctx, err
		}
	}
	return context.WithValue(rowfilter.Filtered(ctx), stateKey{}, &state{org: &cur}), nil // filtered, even from an Unfiltered context
}

// lastKey is the session key of the last org the user was in; staffKey
// (followed by the user's ID) the orgs staff entered.
const (
	lastKey  = "orgs.last"
	staffKey = "orgs.staff:"
)

// Last returns the slug of the last org the session's user was in, ""
// if none: where to land after logging in. The org may be gone, or the
// user no longer in it: [Find] it, and check.
func Last(ctx context.Context) string {
	if s := session.From(ctx); s != nil {
		return s.GetString(lastKey)
	}
	return ""
}

// subdomain returns the org's slug from host under APP_URL's, "" if host
// isn't an org's.
func (o *Orgs) subdomain(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(host)
	base := strings.ToLower(o.base.Hostname())
	slug, ok := strings.CutSuffix(host, "."+base)
	if !ok || strings.Contains(slug, ".") {
		return ""
	}
	return slug
}

// URL returns the URL of the named route in org: a route of the org's
// pages ([Orgs.Group]), with its other arguments as web.URL takes them.
// With the path strategy it is a path (/orgs/acme/projects); with the
// subdomain strategy, absolute (https://acme.example.com/projects). For
// links into an org from outside it, such as a list of the user's orgs.
// Like web.URL, it needs the context of a request served by the app's
// router.
func URL(ctx context.Context, org *Org, name string, args ...any) (string, error) {
	o, err := from(ctx)
	if err != nil {
		return "", err
	}
	in := context.WithValue(ctx, stateKey{}, &state{org: org})
	path, err := web.URL(in, name, args...)
	if err != nil || o.cfg.Strategy != StrategySubdomain {
		return path, err
	}
	host := org.Slug + "." + o.base.Host
	return o.base.Scheme + "://" + host + path, nil
}
