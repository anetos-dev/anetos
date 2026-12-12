// SPDX-License-Identifier: Apache-2.0

// Package tokenscope tells package auth which tenant (an org) a request
// is in, so that an API token limited to a resource there may be used:
// anywhere else, auth treats the token's request as forbidden. Package
// orgs enters a request's org once it has checked the user's seat.
package tokenscope

import (
	"context"
	"strings"
)

type key struct{}

// Enter returns ctx in tenant ("org:3").
func Enter(ctx context.Context, tenant string) context.Context {
	return context.WithValue(ctx, key{}, tenant)
}

// Tenant returns the tenant of a resource's chain ("org:3" of
// "org:3/project:7"); "" for a scope that isn't a chain.
func Tenant(scope string) string {
	tenant, _, ok := strings.Cut(scope, "/")
	if !ok {
		return ""
	}
	return tenant
}

// Allows reports whether a token limited to scope may be used in ctx:
// ctx is in the tenant of scope's chain.
func Allows(ctx context.Context, scope string) bool {
	in, _ := ctx.Value(key{}).(string)
	t := Tenant(scope)
	return t != "" && in == t
}
