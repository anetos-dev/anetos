// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"fmt"
	"slices"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
)

// LimitTo returns the option of auth.Auth.CreateToken that limits an API
// token of the user to one resource of the org, given as its chain
// (rbac.ChainOf(org.Scope(), project.Scope())), once it has checked
// that the resource is the org's and that the user has a seat in the org
// and sees the resource. Such a token is used only in the org's routes
// (others get 404, as for a non-member) and sees only the resource and
// its children there, with at most the user's own permissions on it; it
// sees none of the org's other data, and can't create a token for
// anything else (auth.ErrTokenScope). It is deleted when the user leaves
// the org and when the resource is removed ([RemoveResource]). Call
// LimitTo and CreateToken in one transaction: LimitTo locks the user's
// seat, so a removal waits for the token, and deletes it.
//
//	err := db.Tx(c, func(ctx context.Context) error {
//		limit, err := orgs.LimitTo(ctx, org, u.AuthID(), project.Scope())
//		if err != nil {
//			return err
//		}
//		plain, _, err = a.CreateToken(ctx, u, "CI", []string{"projects.view", "deploy"}, 90*24*time.Hour, limit)
//		return err
//	})
//
// The token's abilities limit it further: without the permission that
// shows the resource (its view permission), it sees nothing. Check that
// the acting user may first: it is their own token, say, or they hold a
// permission on the resource.
func LimitTo(ctx context.Context, org *Org, userID string, resource rbac.Scope) (auth.TokenOption, error) {
	if err := inOrg(org, resource); err != nil {
		return nil, err
	}
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	kind := resource.Kind()
	if tenant, ok := o.reg.ResourceTenant(kind); !ok || tenant != Kind || len(resource.Parts()) != 2 {
		return nil, fmt.Errorf("%w: a token is limited to a resource of an org, rbac.ChainOf(org.Scope(), resource.Scope()), not %s", rbac.ErrInvalidScope, resource.String())
	}
	if _, err := lockLive(ctx, org); err != nil { // not deleted; kept as the seat is
		return nil, err
	}
	if err := resourceIn(ctx, org, resource); err != nil {
		return nil, err
	}
	seated, err := seatIn(db.Query[memberRow](ctx).ForUpdate(), org.ID, userID) // kept until the caller's transaction ends
	if err != nil {
		return nil, err
	}
	if !seated {
		return nil, ErrNotMember
	}
	g, err := rbac.Of(ctx, userID)
	if err != nil {
		return nil, err
	}
	all, ids, err := g.Visible(org.Scope(), kind)
	if err != nil {
		return nil, err
	}
	if !all && !slices.Contains(ids, resource.ID()) {
		return nil, fmt.Errorf("orgs: the user can't see %s: %w", resource.Last().String(), auth.ErrForbidden)
	}
	return auth.LimitTo(userID, string(resource)), nil
}

// revokeTokens deletes the users' API tokens limited to scope (an org's,
// or a resource's chain in it), or every user's without users.
func revokeTokens(ctx context.Context, scope rbac.Scope, users ...string) error {
	return auth.RevokeTokensIn(ctx, string(scope), users...)
}
