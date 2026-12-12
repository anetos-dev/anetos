// SPDX-License-Identifier: Apache-2.0

// Package tenantgate lets package orgs keep the grants of its tenants to
// itself: package auth/rbac refuses a write in a guarded tenant's scopes
// unless the context comes from [Open]. It is internal: an app writes an
// org's grants through package orgs, which keeps members' seats with them
// (design D454).
package tenantgate

import "context"

// Guard makes rbac refuse writes in the scopes of tenants of kind on reg
// (a *rbac.Registry) unless the context comes from [Open]; by names the
// package to use instead, for the error. It is set by package auth/rbac.
var Guard func(reg any, kind, by string) error

type openKey struct{}

// Open returns ctx in which rbac writes in guarded tenants.
func Open(ctx context.Context) context.Context { return context.WithValue(ctx, openKey{}, true) }

// IsOpen reports whether ctx comes from [Open].
func IsOpen(ctx context.Context) bool {
	ok, _ := ctx.Value(openKey{}).(bool)
	return ok
}

// RoleHolders returns the users given role on exactly the tenant's scope
// (an org's owners), with a locking read: what other transactions
// committed, the rows locked until the transaction ends. Set by package
// auth/rbac.
var RoleHolders func(ctx context.Context, tenant, role string) ([]string, error)

// HasAccess reports whether the user has a grant in the tenant, or is in
// one of its groups, with a locking read. Set by package auth/rbac.
var HasAccess func(ctx context.Context, tenant, userID string) (bool, error)

// ScopeUsers returns the users given roles or permissions in exactly
// scope, a chain from the tenant. Set by package auth/rbac.
var ScopeUsers func(ctx context.Context, scope string) ([]string, error)

// GroupMembers returns the members of the group, with a locking read.
// Set by package auth/rbac.
var GroupMembers func(ctx context.Context, groupID int64) ([]string, error)
