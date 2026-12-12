// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"anetos.dev/anetos/db"
	"anetos.dev/anetos/internal/tenantgate"
)

func init() {
	tenantgate.Guard = func(reg any, kind, by string) error {
		r, ok := reg.(*Registry)
		if !ok || r == nil {
			return fmt.Errorf("rbac: %T isn't a *rbac.Registry", reg)
		}
		if k := r.kinds[kind]; k == nil || k.tenant != "" {
			return fmt.Errorf("rbac: %q isn't a tenant kind: call DeclareTenant first", kind)
		}
		r.guards[kind] = by
		return nil
	}
}

// guard returns an error for a write in the scopes of tenant ("" for
// none) whose grants another package writes, unless ctx is that
// package's (internal/tenantgate).
func (r *Registry) guard(ctx context.Context, tenant Scope) error {
	if tenant == "" || len(r.guards) == 0 {
		return nil
	}
	by, ok := r.guards[tenant.Kind()]
	if !ok || tenantgate.IsOpen(ctx) {
		return nil
	}
	return appBug{fmt.Errorf("%w: write the grants and groups of %s through package %s", ErrManagedTenant, tenant.String(), by)}
}

// guardTenant is [Registry.guard] with the registry of ctx.
func guardTenant(ctx context.Context, tenant Scope) error {
	reg, err := From(ctx)
	if err != nil {
		return err
	}
	return reg.guard(ctx, tenant)
}

// writePlace returns where a grant in scope is stored ([placeIn]), for a
// write: refused in a guarded tenant.
func writePlace(ctx context.Context, scope Scope) (place, error) {
	pl, err := placeIn(ctx, scope)
	if err != nil {
		return place{}, err
	}
	reg, err := From(ctx)
	if err != nil {
		return place{}, err
	}
	return pl, reg.guard(ctx, pl.tenant)
}

// guardUser returns an error if the user has grants or groups in a
// guarded tenant, for [RemoveUser].
func guardUser(ctx context.Context, userID string) error {
	reg, err := From(ctx)
	if err != nil {
		return err
	}
	if len(reg.guards) == 0 || tenantgate.IsOpen(ctx) {
		return nil
	}
	tenants, err := db.Pluck(db.Query[grant](ctx).Where(colUserID.Eq(userID), colTenant.Ne("")).Distinct(), colTenant)
	if err != nil {
		return err
	}
	ids, err := groupIDsOf(ctx, userID)
	if err != nil {
		return err
	}
	if len(ids) > 0 {
		more, err := db.Pluck(db.Query[groupRow](ctx).Where(colID.In(ids...), colTenant.Ne("")), colTenant)
		if err != nil {
			return err
		}
		tenants = append(tenants, more...)
	}
	for _, t := range tenants {
		kind, _, _ := strings.Cut(t, ":")
		if err := reg.guard(ctx, ScopeOf(kind, "x")); err != nil {
			return appBug{fmt.Errorf("%w: user %s has grants or groups in %s; remove them through package %s", ErrManagedTenant, userID, t, reg.guards[kind])}
		}
	}
	return nil
}

// guardRole returns an error if the role is given in a guarded tenant,
// for [CreateRole] and [DeleteRole], which take it away from everyone:
// the package that writes the tenant's grants keeps its members' seats
// with them, so the role must be taken away through it first.
func guardRole(ctx context.Context, reg *Registry, name string) error {
	if len(reg.guards) == 0 || tenantgate.IsOpen(ctx) {
		return nil
	}
	tenants, err := db.Pluck(db.Query[grant](ctx).Where(colKind.Eq(kindRole), colName.Eq(name), colTenant.Ne("")).Distinct(), colTenant)
	if err != nil {
		return err
	}
	more, err := db.Pluck(db.Query[groupGrant](ctx).Where(colKind.Eq(kindRole), colName.Eq(name), colTenant.Ne("")).Distinct(), colTenant)
	if err != nil {
		return err
	}
	for _, t := range append(tenants, more...) {
		kind, _, _ := strings.Cut(t, ":")
		if by, ok := reg.guards[kind]; ok {
			return appBug{fmt.Errorf("%w: role %q is given in %s: take it away through package %s first", ErrManagedTenant, name, t, by)}
		}
	}
	return nil
}

func init() {
	tenantgate.RoleHolders = func(ctx context.Context, tenant, role string) ([]string, error) {
		rows, err := db.Query[grant](ctx).Where(colTenant.Eq(tenant), colScope.Eq(tenant), colKind.Eq(kindRole), colName.Eq(role)).ForUpdate().Get()
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.Tenant == tenant && r.Scope == tenant && r.Name == role {
				out = append(out, r.UserID)
			}
		}
		return out, nil
	}
	tenantgate.ScopeUsers = func(ctx context.Context, scope string) ([]string, error) {
		pl, err := placeIn(ctx, Scope(scope))
		if err != nil {
			return nil, err
		}
		users, err := db.Pluck(db.Query[grant](ctx).Where(colTenant.Eq(string(pl.tenant)), colScope.Eq(string(pl.scope))).ForUpdate(), colUserID)
		slices.Sort(users)
		return slices.Compact(users), err
	}
	tenantgate.GroupMembers = func(ctx context.Context, groupID int64) ([]string, error) {
		users, err := db.Pluck(db.Query[memberRow](ctx).Where(colGroupID.Eq(groupID)).ForUpdate(), colUserID)
		slices.Sort(users)
		return slices.Compact(users), err
	}
	tenantgate.HasAccess = func(ctx context.Context, tenant, userID string) (bool, error) {
		rows, err := db.Query[grant](ctx).Where(colTenant.Eq(tenant), colUserID.Eq(userID)).ForUpdate().Get()
		if err != nil {
			return false, err
		}
		for _, r := range rows {
			if r.UserID == userID && r.Tenant == tenant {
				return true, nil
			}
		}
		ids, err := db.Pluck(db.Query[groupRow](ctx).Where(colTenant.Eq(tenant)).ForUpdate(), colID)
		if err != nil || len(ids) == 0 {
			return false, err
		}
		members, err := db.Query[memberRow](ctx).Where(colGroupID.In(ids...), colUserID.Eq(userID)).ForUpdate().Get()
		if err != nil {
			return false, err
		}
		for _, m := range members {
			if m.UserID == userID {
				return true, nil
			}
		}
		return false, nil
	}
}
