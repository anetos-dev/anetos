// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/web"
)

// Can reports whether the request's logged-in user may do p globally:
// false for a guest. Use it to show or hide links and buttons. A failure
// to read the grants is logged and counts as no; [Authorize] returns it.
//
// For a request logged in with an API token, p must also be among the
// token's abilities (or the token must have "*").
func Can(ctx context.Context, p Permission) bool { return CanIn(ctx, Global, p) }

// CanIn reports whether the logged-in user may do p in scope, by a grant
// in scope (any of a chain's, [ChainOf]) or a global one ([Can]; in a
// tenant's scopes, only for users allowed in: [Registry.DeclareTenant]).
func CanIn(ctx context.Context, scope Scope, p Permission) bool {
	err := AuthorizeIn(ctx, scope, p)
	if err != nil && !auth.IsDenied(err) {
		logger(ctx).Error("rbac: checking a permission failed", "permission", string(p), "scope", scope.String(), "error", err)
	}
	return err == nil
}

// Authorize checks that the logged-in user may do p globally: nil if so,
// [auth.ErrUnauthenticated] (401) for a guest, [auth.ErrForbidden] (403)
// otherwise, so a handler can return the error as it is. Other errors
// (the database is down; p isn't declared, a bug) are returned too.
//
//	if err := rbac.Authorize(c, ManageUsers); err != nil {
//		return err
//	}
func Authorize(ctx context.Context, p Permission) error { return AuthorizeIn(ctx, Global, p) }

// AuthorizeIn checks that the logged-in user may do p in scope, by a grant
// in scope (any of a chain's, [ChainOf]) or a global one ([Authorize]).
// A declared resource's scope without its tenant's chain
// ([Registry.DeclareResource]) is an error, as an undeclared permission
// is: a bug in the app (500).
//
//	err := rbac.AuthorizeIn(c, rbac.ChainOf(org, rbac.ScopeOf("project", p.ID)), EditProjects)
func AuthorizeIn(ctx context.Context, scope Scope, p Permission) error {
	reg, err := From(ctx)
	if err != nil {
		return err
	}
	if !reg.known[p] {
		return undeclared(p)
	}
	g, err := Current(ctx)
	if err != nil {
		return err
	}
	ok, err := g.canIn(scope, p)
	if err != nil {
		return appBug{err}
	}
	if !ok {
		return auth.ErrForbidden
	}
	return nil
}

// HasRole reports whether the logged-in user has the role globally: false
// for a guest. For a request logged in with an API token, it is false
// unless the token has every ability ("*"); prefer permissions, which
// tokens narrow one by one.
func HasRole(ctx context.Context, role string) bool { return HasRoleIn(ctx, Global, role) }

// HasRoleIn reports whether the logged-in user has the role in scope (any
// of a chain's) or globally ([HasRole]).
func HasRoleIn(ctx context.Context, scope Scope, role string) bool {
	g, err := Current(ctx)
	if err != nil {
		if !auth.IsDenied(err) {
			logger(ctx).Error("rbac: checking a role failed", "role", role, "scope", scope.String(), "error", err)
		}
		return false
	}
	return g.HasRoleIn(scope, role)
}

// AuthorizeRole checks that the logged-in user may give the role to
// others in scope: they must be allowed, in scope, every permission the
// role allows (for a super role, be super there, with a token having
// every ability), so no one can give more than they have. nil if so;
// [auth.ErrUnauthenticated], [auth.ErrForbidden] or [ErrUnknownRole]
// otherwise.
//
// It compares permissions, not names: a role with no permissions, or the
// same as another's, is as easy to give. Gate actions with permissions,
// not with [HasRole]. Check also that the user may manage the scope's
// members, with a permission of the app's, and, before changing a user's
// roles, [AuthorizeRolesOf].
func AuthorizeRole(ctx context.Context, scope Scope, role string) error {
	g, err := Current(ctx)
	if err != nil {
		return err
	}
	return g.AuthorizeRole(ctx, scope, role)
}

// AuthorizeRole is [AuthorizeRole] for the grants' user: nil if they may
// give the role in scope, [auth.ErrForbidden] or [ErrUnknownRole]
// otherwise. For checks of a user other than the request's, such as one
// made again later on their behalf (an invitation's inviter, when it is
// accepted).
func (g *Grants) AuthorizeRole(ctx context.Context, scope Scope, role string) error {
	r, err := FindRole(ctx, role)
	if err != nil {
		return err
	}
	return g.mayGive(scope, r)
}

// AuthorizeRolesOf checks that the logged-in user may give every role
// the user with userID has in exactly scope ([AuthorizeRole]), so may
// change or take them away: a team's owners can't be demoted or removed
// by someone who couldn't make owners. nil if so (or the user has no
// role there); [auth.ErrUnauthenticated] or [auth.ErrForbidden]
// otherwise.
func AuthorizeRolesOf(ctx context.Context, scope Scope, userID string) error {
	g, err := Current(ctx)
	if err != nil {
		return err
	}
	pl, err := g.g.reg.placeOf(scope)
	if err != nil {
		return err
	}
	target, err := load(ctx, userID)
	if err != nil {
		return err
	}
	l := target.own[pl]
	if l == nil {
		return nil
	}
	for _, name := range l.roles {
		r, err := FindRole(ctx, name)
		if err != nil {
			return err
		}
		r.In = nil // a role given before its In changed can still be taken away
		if err := g.mayGive(scope, r); err != nil {
			return err
		}
	}
	return nil
}

// appBug is an error of the app's code, such as a check in a resource's
// scope without its tenant ([ErrInvalidScope]): 500, though storing such
// a grant is the client's 422.
type appBug struct{ err error }

func (e appBug) Error() string   { return e.err.Error() }
func (e appBug) Unwrap() error   { return e.err }
func (e appBug) HTTPStatus() int { return http.StatusInternalServerError }

// AuthorizeOver returns nil if the logged-in user holds, in every scope,
// every permission userID has there (and a super role wherever userID
// has one), and [auth.ErrForbidden] otherwise: for managing their account
// (editing it, disabling it, impersonating them, their roles), so no one
// takes over the account of someone with more power. It doesn't refuse
// the user themselves; check that apart where it matters.
func AuthorizeOver(ctx context.Context, userID string) error {
	g, err := Current(ctx)
	if err != nil {
		return err
	}
	target, err := load(ctx, userID)
	if err != nil {
		return err
	}
	for pl, l := range target.all {
		s := pl.chain()
		if l.super || l.nearly {
			r := Role{Super: true}
			for p := range l.except {
				r.Except = append(r.Except, p)
			}
			if err := g.mayGive(s, r); err != nil {
				return err
			}
			if l.super {
				continue
			}
		}
		for p := range l.perms {
			if !g.CanIn(s, p) {
				return auth.ErrForbidden
			}
		}
	}
	return nil
}

// mayGive returns nil if the grants allow giving r in scope.
func (g *Grants) mayGive(scope Scope, r Role) error {
	if !r.AllowedIn(scope) {
		return fmt.Errorf("%w: %q may be given in %s scopes", ErrRoleNotAllowed, r.Name, strings.Join(r.In, ", "))
	}
	ls, err := g.levels(scope)
	if err != nil {
		return err
	}
	if r.Super {
		for _, l := range ls {
			if l.covers(r) && (g.token == nil || g.token.Can("*")) {
				return nil
			}
		}
		return auth.ErrForbidden
	}
	for _, p := range r.Permissions {
		if g.g.reg.known[p] && !g.CanIn(scope, p) { // a stored role may hold a permission no longer declared
			return auth.ErrForbidden
		}
	}
	return nil
}

// Require is middleware letting through only logged-in users allowed
// every one of perms globally; others get the error of [Authorize] (401,
// 403). Put it after the auth middleware, and after auth's Require on
// pages, which sends guests to the login page. API descriptions (package
// web/openapi) list its 401 and 403.
//
//	admin := loggedIn.Group("/admin", rbac.Require(ManageUsers))
func Require(perms ...Permission) web.Middleware {
	return requireIn("rbac.Require", func(*http.Request) (Scope, error) { return Global, nil }, perms)
}

// RequireIn is [Require] in the scope that scope returns for the request,
// such as [PathScope]'s. An error from scope is written as the response.
//
//	team := r.Group("/teams/{team}", rbac.RequireIn(rbac.PathScope("team", "team"), ViewProjects))
func RequireIn(scope func(*http.Request) (Scope, error), perms ...Permission) web.Middleware {
	return requireIn("rbac.RequireIn", scope, perms)
}

// requireIn is Require and RequireIn, described as name with perms.
func requireIn(name string, scope func(*http.Request) (Scope, error), perms []Permission) web.Middleware {
	if len(perms) == 0 {
		panic("rbac: Require needs permissions")
	}
	perms = slices.Clone(perms)
	doc := requireDoc
	doc.Name = name
	names := make([]string, len(perms))
	for i, p := range perms {
		names[i] = string(p)
	}
	doc.Detail = strings.Join(names, ", ")
	return func(next http.Handler) http.Handler {
		return web.Documented(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s, err := scope(r)
			if err != nil {
				web.WriteError(w, r, err)
				return
			}
			for _, p := range perms {
				if err := AuthorizeIn(r.Context(), s, p); err != nil {
					web.WriteError(w, r, err)
					return
				}
			}
			next.ServeHTTP(w, r)
		}), doc)
	}
}

// requireDoc is what Require and RequireIn tell API descriptions
// (web.Documented).
var requireDoc = web.MiddlewareDoc{Responses: map[int]string{
	http.StatusUnauthorized: "The request isn't logged in.",
	http.StatusForbidden:    "The user may not do this.",
}}

// PathScope returns a function for [RequireIn] that makes the scope of
// kind from the route's path parameter: PathScope("team", "team") on
// /teams/{team}/projects gives "team:42" for /teams/42/projects. A
// request without the parameter gets 404.
func PathScope(kind, param string) func(*http.Request) (Scope, error) {
	ScopeOf(kind, "") // panics for an invalid kind, at setup
	return func(r *http.Request) (Scope, error) {
		id := r.PathValue(param)
		if id == "" {
			return Global, web.Error(http.StatusNotFound, "")
		}
		return ScopeOf(kind, id), nil
	}
}

// logger returns the registry's logger, or slog's default.
func logger(ctx context.Context) *slog.Logger {
	if reg, err := From(ctx); err == nil {
		return reg.log
	}
	return slog.Default()
}
