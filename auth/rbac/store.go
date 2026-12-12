// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"anetos.dev/anetos/db"
	"anetos.dev/anetos/db/migrate"
)

// grant is a row of rbac_grants: a role or a permission of a user, in a
// scope.
type grant struct {
	db.Model
	UserID string `db:"user_id"`
	Tenant string `db:"tenant"` // "" outside tenants
	Scope  string `db:"scope"`  // a chain's last part; "" for Global
	Kind   string `db:"kind"`   // kindRole or kindPermission
	Name   string `db:"name"`
}

func (grant) TableName() string { return "rbac_grants" }

const (
	kindRole       = "role"
	kindPermission = "permission"
)

// roleRow is a row of rbac_roles: a role stored in the database.
type roleRow struct {
	db.Model
	Name        string       `db:"name"`
	Title       string       `db:"title"`
	Permissions []Permission `db:"permissions,json"`
	In          []string     `db:"scope_kinds,json"` // NULL: anywhere
}

func (roleRow) TableName() string { return "rbac_roles" }

func (r roleRow) role() Role {
	return Role{Name: r.Name, Title: r.Title, Permissions: slices.Clone(r.Permissions), In: slices.Clone(r.In), Custom: true}
}

var (
	colUserID = db.Col[string]("user_id")
	colTenant = db.Col[string]("tenant")
	colScope  = db.Col[string]("scope")
	colKind   = db.Col[string]("kind")
	colName   = db.Col[string]("name")
)

// Migrations returns the migrations creating rbac's tables (rbac_grants,
// rbac_roles, and since v0.8 the groups' rbac_groups, rbac_group_members
// and rbac_group_grants), for migrate.New.
func Migrations() *migrate.Set {
	s := migrate.NewSet("rbac")
	s.AddFunc("2026_10_02_000300_create_rbac_tables",
		func(s *migrate.Schema) error {
			// Key columns are short enough for MySQL's index length limit.
			if err := s.Create("rbac_grants", func(t *migrate.Table) {
				t.ID()
				t.String("user_id", 100)
				t.String("scope", 100)
				t.String("kind", 10)
				t.String("name", 100)
				t.Timestamps()
				t.Unique("user_id", "scope", "kind", "name")
				t.Index("scope", "kind", "name")
			}); err != nil {
				return err
			}
			if s.Dialect() == "mysql" {
				// User IDs and scopes compare byte for byte, as elsewhere:
				// MySQL's and MariaDB's text collations ignore case, accents
				// and trailing spaces, so "team:ABC" would be "team:abc".
				// (Names are lowercase ASCII.)
				if err := s.Exec("ALTER TABLE rbac_grants MODIFY user_id VARBINARY(400) NOT NULL, MODIFY scope VARBINARY(400) NOT NULL"); err != nil {
					return err
				}
			}
			return s.Create("rbac_roles", func(t *migrate.Table) {
				t.ID()
				t.String("name", 100).Unique()
				t.String("title", 255)
				t.JSON("permissions")
				t.Timestamps()
			})
		},
		func(s *migrate.Schema) error {
			return errors.Join(s.Drop("rbac_roles"), s.Drop("rbac_grants"))
		})
	s.AddFunc("2026_12_11_000100_create_rbac_groups_tables", upGroups, downGroups)
	return s
}

// upGroups adds the tenants and the places of roles (v0.8, RB1), and the
// groups' tables.
func upGroups(s *migrate.Schema) error {
	if err := s.Alter("rbac_grants", func(t *migrate.Table) {
		t.String("tenant", 100).Default("")
		t.Index("tenant")
	}); err != nil {
		return err
	}
	if s.Dialect() == "mysql" {
		// Binary before it joins the key, as the first migration's columns.
		if err := s.Exec("ALTER TABLE rbac_grants MODIFY tenant VARBINARY(400) NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	// One grant per tenant: the same scope's ID may repeat in two tenants.
	if err := s.Alter("rbac_grants", func(t *migrate.Table) {
		t.DropUnique("user_id", "scope", "kind", "name")
		t.Unique("user_id", "tenant", "scope", "kind", "name")
	}); err != nil {
		return err
	}
	if err := s.Alter("rbac_roles", func(t *migrate.Table) {
		t.JSON("scope_kinds").Nullable()
	}); err != nil {
		return err
	}
	if err := s.Create("rbac_groups", func(t *migrate.Table) {
		t.ID()
		t.String("tenant", 100)
		t.String("name", 100)
		t.String("name_key", 100) // the name in lowercase: unique in the tenant
		t.Timestamps()
		t.Unique("tenant", "name_key")
	}); err != nil {
		return err
	}
	if err := s.Create("rbac_group_members", func(t *migrate.Table) {
		t.ID()
		t.ForeignID("group_id").References("rbac_groups").CascadeOnDelete()
		t.String("user_id", 100)
		t.Timestamps()
		t.Unique("group_id", "user_id")
		t.Index("user_id")
	}); err != nil {
		return err
	}
	if err := s.Create("rbac_group_grants", func(t *migrate.Table) {
		t.ID()
		t.ForeignID("group_id").References("rbac_groups").CascadeOnDelete()
		t.String("tenant", 100)
		t.String("scope", 100)
		t.String("kind", 10)
		t.String("name", 100)
		t.Timestamps()
		t.Unique("group_id", "tenant", "scope", "kind", "name")
		t.Index("scope", "kind", "name")
		t.Index("tenant")
	}); err != nil {
		return err
	}
	if s.Dialect() == "mysql" {
		// Compared byte for byte, as the first migration's columns.
		for _, stmt := range []string{
			"ALTER TABLE rbac_groups MODIFY tenant VARBINARY(400) NOT NULL, MODIFY name_key VARBINARY(400) NOT NULL",
			"ALTER TABLE rbac_group_members MODIFY user_id VARBINARY(400) NOT NULL",
			"ALTER TABLE rbac_group_grants MODIFY tenant VARBINARY(400) NOT NULL, MODIFY scope VARBINARY(400) NOT NULL",
		} {
			if err := s.Exec(stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

func downGroups(s *migrate.Schema) error {
	return errors.Join(
		s.Drop("rbac_group_grants"),
		s.Drop("rbac_group_members"),
		s.Drop("rbac_groups"),
		s.Alter("rbac_roles", func(t *migrate.Table) { t.DropColumn("scope_kinds") }),
		s.Alter("rbac_grants", func(t *migrate.Table) {
			t.DropUnique("user_id", "tenant", "scope", "kind", "name")
			t.Unique("user_id", "scope", "kind", "name")
			t.DropIndex("tenant")
			t.DropColumn("tenant")
		}),
	)
}

// Assign gives the user with userID (an AuthID, up to 100 bytes) roles
// in scope ([Global] for everywhere; a chain's last scope, [ChainOf]).
// Roles the user has stay. Each role must be declared or in the database
// ([ErrUnknownRole]) and allowed in scope ([ErrRoleNotAllowed]). A
// declared resource's scope needs its tenant's chain ([ErrInvalidScope]).
// Check that the logged-in user may give them first: [AuthorizeRole].
func Assign(ctx context.Context, userID string, scope Scope, roles ...string) error {
	if err := checkRoles(ctx, scope, roles); err != nil {
		return err
	}
	return add(ctx, userID, scope, kindRole, roles)
}

// Unassign takes roles of the user away in scope (only there: not a
// global role, for another scope; a chain's last scope).
func Unassign(ctx context.Context, userID string, scope Scope, roles ...string) error {
	return remove(ctx, userID, scope, kindRole, roles)
}

// Sync makes roles the user's only roles in scope: others in scope are
// taken away (none removes them all, such as when a user leaves a team).
// Permissions given with [Grant] stay.
func Sync(ctx context.Context, userID string, scope Scope, roles ...string) error {
	if err := checkRoles(ctx, scope, roles); err != nil {
		return err
	}
	pl, err := writePlace(ctx, scope)
	if err != nil {
		return err
	}
	err = db.Tx(ctx, func(ctx context.Context) error {
		q := db.Query[grant](ctx).Where(colUserID.Eq(userID), colTenant.Eq(string(pl.tenant)), colScope.Eq(string(pl.scope)), colKind.Eq(kindRole))
		if len(roles) > 0 {
			q = q.Where(colName.NotIn(roles...))
		}
		if _, err := q.Delete(); err != nil {
			return err
		}
		return add(ctx, userID, scope, kindRole, roles)
	})
	forget(ctx, userID) // add doesn't, when roles is empty
	return err
}

// Grant gives the user permissions in scope directly, without a role.
// Each must be declared ([ErrUnknownPermission]).
func Grant(ctx context.Context, userID string, scope Scope, perms ...Permission) error {
	reg, err := From(ctx)
	if err != nil {
		return err
	}
	names := make([]string, len(perms))
	for i, p := range perms {
		if !reg.known[p] {
			return fmt.Errorf("%w %q", ErrUnknownPermission, p)
		}
		names[i] = string(p)
	}
	return add(ctx, userID, scope, kindPermission, names)
}

// Revoke takes permissions given with [Grant] away from the user in
// scope. Permissions of the user's roles stay: take the role away, or
// give a role without them.
func Revoke(ctx context.Context, userID string, scope Scope, perms ...Permission) error {
	names := make([]string, len(perms))
	for i, p := range perms {
		names[i] = string(p)
	}
	return remove(ctx, userID, scope, kindPermission, names)
}

// RemoveUser takes every role and permission of the user away, in every
// scope, and takes them out of every group: call it when deleting a
// user.
func RemoveUser(ctx context.Context, userID string) error {
	if err := guardUser(ctx, userID); err != nil {
		return err
	}
	err := db.Tx(ctx, func(ctx context.Context) error {
		if _, err := db.Query[grant](ctx).Where(colUserID.Eq(userID)).Delete(); err != nil {
			return err
		}
		_, err := db.Query[memberRow](ctx).Where(colUserID.Eq(userID)).Delete()
		return err
	})
	forget(ctx, userID)
	return err
}

// RemoveUserIn takes every role and permission of the user away in the
// tenant (its own scope and those in it), and takes them out of the
// tenant's groups: call it when a member leaves an org.
func RemoveUserIn(ctx context.Context, userID string, tenant Scope) error {
	if err := checkTenant(ctx, tenant); err != nil {
		return err
	}
	if err := guardTenant(ctx, tenant); err != nil {
		return err
	}
	err := db.Tx(ctx, func(ctx context.Context) error {
		if _, err := db.Query[grant](ctx).Where(colUserID.Eq(userID), colTenant.Eq(string(tenant))).Delete(); err != nil {
			return err
		}
		// A locking read: the groups other transactions created since this
		// one's snapshot (MySQL) too.
		ids, err := db.Pluck(db.Query[groupRow](ctx).Where(colTenant.Eq(string(tenant))).ForUpdate(), colID)
		if err != nil || len(ids) == 0 {
			return err
		}
		_, err = db.Query[memberRow](ctx).Where(colUserID.Eq(userID), colGroupID.In(ids...)).Delete()
		return err
	})
	forget(ctx, userID)
	return err
}

// RemoveScope takes every role and permission in scope (a chain's last
// scope) away, from every user and group: call it when deleting a team
// or a project. It refuses [Global]. For a tenant, see [RemoveTenant].
func RemoveScope(ctx context.Context, scope Scope) error {
	if scope == Global {
		return fmt.Errorf("%w: RemoveScope refuses the global scope", ErrInvalidScope)
	}
	pl, err := writePlace(ctx, scope)
	if err != nil {
		return err
	}
	err = db.Tx(ctx, func(ctx context.Context) error {
		if _, err := db.Query[grant](ctx).Where(colTenant.Eq(string(pl.tenant)), colScope.Eq(string(pl.scope))).Delete(); err != nil {
			return err
		}
		_, err := db.Query[groupGrant](ctx).Where(colTenant.Eq(string(pl.tenant)), colScope.Eq(string(pl.scope))).Delete()
		return err
	})
	forget(ctx)
	return err
}

// RemoveTenant takes away every role and permission given in the tenant
// (its own scope and those in it), from every user and group, and
// deletes its groups: call it when an org is deleted, or reset.
func RemoveTenant(ctx context.Context, tenant Scope) error {
	if err := checkTenant(ctx, tenant); err != nil {
		return err
	}
	if err := guardTenant(ctx, tenant); err != nil {
		return err
	}
	err := db.Tx(ctx, func(ctx context.Context) error {
		if _, err := db.Query[grant](ctx).Where(colTenant.Eq(string(tenant))).Delete(); err != nil {
			return err
		}
		if _, err := db.Query[groupGrant](ctx).Where(colTenant.Eq(string(tenant))).Delete(); err != nil {
			return err
		}
		ids, err := db.Pluck(db.Query[groupRow](ctx).Where(colTenant.Eq(string(tenant))), colID)
		if err != nil || len(ids) == 0 {
			return err
		}
		if _, err := db.Query[memberRow](ctx).Where(colGroupID.In(ids...)).Delete(); err != nil {
			return err
		}
		_, err = db.Query[groupRow](ctx).Where(colID.In(ids...)).Delete()
		return err
	})
	forget(ctx)
	return err
}

// checkTenant returns [ErrInvalidScope] unless tenant is the scope of a
// tenant kind ([Registry.DeclareTenant]).
func checkTenant(ctx context.Context, tenant Scope) error {
	reg, err := From(ctx)
	if err != nil {
		return err
	}
	if k := reg.kinds[tenant.Kind()]; k == nil || k.tenant != "" || len(tenant.Parts()) != 1 || tenant.checkOne() != nil {
		return fmt.Errorf("%w %q: not a tenant's scope (DeclareTenant)", ErrInvalidScope, string(tenant))
	}
	return nil
}

// placeIn returns where a grant in scope is stored ([Registry.placeOf]),
// with the registry of ctx; the scope must be valid for storing.
func placeIn(ctx context.Context, scope Scope) (place, error) {
	reg, err := From(ctx)
	if err != nil {
		return place{}, err
	}
	if err := scope.check(); err != nil {
		return place{}, err
	}
	return reg.placeOf(scope)
}

// add stores grants, keeping those that exist.
func add(ctx context.Context, userID string, scope Scope, kind string, names []string) error {
	pl, err := writePlace(ctx, scope)
	if err != nil {
		return err
	}
	if userID == "" || len(userID) > 100 {
		return fmt.Errorf("rbac: invalid user ID %q (1 to 100 bytes)", userID)
	}
	if len(names) == 0 {
		return nil
	}
	rows := make([]grant, 0, len(names))
	for _, name := range dedupe(names) {
		rows = append(rows, grant{UserID: userID, Tenant: string(pl.tenant), Scope: string(pl.scope), Kind: kind, Name: name})
	}
	err = db.Upsert(ctx, rows, []string{"user_id", "tenant", "scope", "kind", "name"})
	forget(ctx, userID)
	return err
}

func remove(ctx context.Context, userID string, scope Scope, kind string, names []string) error {
	if len(names) == 0 {
		return nil
	}
	pl, err := writePlace(ctx, scope)
	if err != nil {
		return err
	}
	_, err = db.Query[grant](ctx).Where(colUserID.Eq(userID), colTenant.Eq(string(pl.tenant)), colScope.Eq(string(pl.scope)), colKind.Eq(kind), colName.In(names...)).Delete()
	forget(ctx, userID)
	return err
}

// checkRoles returns [ErrUnknownRole] unless every role is declared or in
// the database, and [ErrRoleNotAllowed] unless each may be given in scope.
func checkRoles(ctx context.Context, scope Scope, roles []string) error {
	reg, err := From(ctx)
	if err != nil {
		return err
	}
	var stored []string
	for _, name := range roles {
		if role := reg.byName[name]; role == nil {
			stored = append(stored, name)
		} else if !role.AllowedIn(scope) {
			return fmt.Errorf("%w: %q may be given in %s scopes", ErrRoleNotAllowed, name, strings.Join(role.In, ", "))
		}
	}
	if len(stored) == 0 {
		return nil
	}
	found, err := customRoles(ctx, nil, stored) // not the operation's: it may be older than a DeleteRole
	if err != nil {
		return err
	}
	for _, name := range stored {
		if found[name] == nil {
			return fmt.Errorf("%w %q", ErrUnknownRole, name)
		}
		if !found[name].AllowedIn(scope) {
			return fmt.Errorf("%w: %q may be given in %s scopes", ErrRoleNotAllowed, name, strings.Join(found[name].In, ", "))
		}
	}
	return nil
}

// Given is a role or a permission given to a user, or a group, in a
// scope.
type Given struct {
	// Scope is where it applies: Global for everywhere; a resource's chain
	// from its tenant ("org:3/project:7").
	Scope Scope `json:"scope"`
	// Role is the role's name, "" for a permission.
	Role string `json:"role,omitempty"`
	// Permission is the permission, "" for a role.
	Permission Permission `json:"permission,omitempty"`
}

// GivenTo returns the roles and permissions given to a user (Assign,
// Grant; not through groups: [GroupsOf], [GivenToGroup]), the global
// ones first, then by tenant, scope and name, as stored: roles no longer declared or
// stored, and permissions no longer declared, included.
func GivenTo(ctx context.Context, userID string) ([]Given, error) {
	rows, err := db.Query[grant](ctx).Where(colUserID.Eq(userID)).
		OrderBy(colTenant.Asc(), colScope.Asc(), colKind.Desc(), colName.Asc()).Get()
	if err != nil {
		return nil, err
	}
	out := make([]Given, 0, len(rows))
	for _, row := range rows {
		if row.UserID != userID {
			continue // a database comparing without case or accents
		}
		g := Given{Scope: place{Scope(row.Tenant), Scope(row.Scope)}.chain()}
		if row.Kind == kindRole {
			g.Role = row.Name
		} else {
			g.Permission = Permission(row.Name)
		}
		out = append(out, g)
	}
	return out, nil
}

// RoleCounts returns how many users have each role, in any scope, given
// to them directly (not through groups).
func RoleCounts(ctx context.Context) (map[string]int64, error) {
	type count struct {
		Name  string `db:"name"`
		Users int64  `db:"users"`
	}
	counts, err := db.Select[count](db.Query[grant](ctx).Where(colKind.Eq(kindRole)).GroupBy("name"),
		"name", "COUNT(DISTINCT user_id) AS users")
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(counts))
	for _, c := range counts {
		out[c.Name] = c.Users
	}
	return out, nil
}

// Holder is a user with a role, and where.
type Holder struct {
	// UserID is the user's AuthID.
	UserID string `json:"user_id"`
	// Scope is where they have it: Global for everywhere; a resource's
	// chain from its tenant.
	Scope Scope `json:"scope"`
}

// Holders returns who has a role, given to them directly, and where: at
// most limit of them, by user and scope.
func Holders(ctx context.Context, role string, limit int) ([]Holder, error) {
	rows, err := db.Query[grant](ctx).Where(colKind.Eq(kindRole), colName.Eq(role)).
		OrderBy(colUserID.Asc(), colScope.Asc()).Limit(limit).Get()
	if err != nil {
		return nil, err
	}
	out := make([]Holder, len(rows))
	for i, row := range rows {
		out[i] = Holder{UserID: row.UserID, Scope: place{Scope(row.Tenant), Scope(row.Scope)}.chain()}
	}
	return out, nil
}

// Assignment is a role of a user in a scope.
type Assignment struct {
	// UserID is the user's AuthID.
	UserID string `json:"user_id"`
	// Role is the role's name.
	Role string `json:"role"`
}

// Assignments returns the roles assigned in exactly scope (a chain's last
// scope) to users directly, by user then role: a team's members. Global
// roles aren't included for another scope, nor roles given to groups
// ([GroupAssignments]).
func Assignments(ctx context.Context, scope Scope) ([]Assignment, error) {
	pl, err := placeIn(ctx, scope)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query[grant](ctx).Where(colTenant.Eq(string(pl.tenant)), colScope.Eq(string(pl.scope)), colKind.Eq(kindRole)).
		OrderBy(colUserID.Asc(), colName.Asc()).Get()
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, len(rows))
	for i, row := range rows {
		out[i] = Assignment{UserID: row.UserID, Role: row.Name}
	}
	return out, nil
}

// UsersWith returns the IDs of the users allowed p in scope ([Grants.CanIn]:
// by a grant in scope, any of a chain's, or a global one), directly or
// through a group, sorted: whom to notify about a request to approve.
// API tokens play no part.
func UsersWith(ctx context.Context, scope Scope, p Permission) ([]string, error) {
	reg, err := From(ctx)
	if err != nil {
		return nil, err
	}
	if !reg.known[p] {
		return nil, undeclared(p)
	}
	tenant, err := reg.tenantOf(scope)
	if err != nil {
		return nil, err
	}
	var roles []string
	for _, role := range reg.roles {
		if role.Allows(p) {
			roles = append(roles, role.Name)
		}
	}
	custom, err := db.Query[roleRow](ctx).Get()
	if err != nil {
		return nil, err
	}
	for _, row := range custom {
		if reg.byName[row.Name] == nil && slices.Contains(row.Permissions, p) {
			roles = append(roles, row.Name)
		}
	}
	match := db.And(colKind.Eq(kindPermission), colName.Eq(string(p)))
	if len(roles) > 0 {
		match = db.Or(match, db.And(colKind.Eq(kindRole), colName.In(roles...)))
	}
	// The places whose grants count in scope: the global one, and each
	// part of the scope in its tenant.
	in := db.And(colTenant.Eq(""), colScope.Eq(""))
	for _, part := range scope.Parts() {
		in = db.Or(in, db.And(colTenant.Eq(string(tenant)), colScope.Eq(string(part))))
	}
	users, err := db.Pluck(db.Query[grant](ctx).Where(in, match).Distinct(), colUserID)
	if err != nil {
		return nil, err
	}
	groups, err := db.Pluck(db.Query[groupGrant](ctx).Where(in, match).Distinct(), colGroupID)
	if err != nil {
		return nil, err
	}
	if len(groups) > 0 {
		members, err := db.Pluck(db.Query[memberRow](ctx).Where(colGroupID.In(groups...)).Distinct(), colUserID)
		if err != nil {
			return nil, err
		}
		users = append(users, members...)
	}
	slices.Sort(users)
	users = slices.Compact(users)
	if tenant == Global {
		return users, nil
	}
	// In a tenant, a global grant counts only for users allowed in: check
	// each, as [Grants.CanIn] does.
	out := users[:0]
	for _, id := range users {
		g, err := Of(ctx, id)
		if err != nil {
			return nil, err
		}
		if g.CanIn(scope, p) {
			out = append(out, id)
		}
	}
	return out, nil
}

// Roles returns every role: those declared in code, in their order, then
// those of the database ([CreateRole]), by name.
func Roles(ctx context.Context) ([]Role, error) {
	reg, err := From(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query[roleRow](ctx).OrderBy(colName.Asc()).Get()
	if err != nil {
		return nil, err
	}
	out := reg.Roles()
	for _, row := range rows {
		if reg.byName[row.Name] == nil {
			out = append(out, row.role())
		}
	}
	return out, nil
}

// FindRole returns the role with the name, declared or in the database,
// or [ErrUnknownRole].
func FindRole(ctx context.Context, name string) (Role, error) {
	reg, err := From(ctx)
	if err != nil {
		return Role{}, err
	}
	if role, ok := reg.Role(name); ok {
		return role, nil
	}
	row, err := db.Query[roleRow](ctx).Where(colName.Eq(name)).First()
	if errors.Is(err, db.ErrNotFound) {
		return Role{}, fmt.Errorf("%w %q", ErrUnknownRole, name)
	}
	if err != nil {
		return Role{}, err
	}
	return row.role(), nil
}

// CreateRole stores a role in the database, made of declared permissions
// ([ErrUnknownPermission]). Its name must be free: [ErrRoleExists] if a
// role of the database has it, [ErrInvalidRole] if one declared in code
// does. It can't be super. Users who still have a role of the name that
// was removed from the code lose it: it allowed nothing until now, and
// mustn't start to.
func CreateRole(ctx context.Context, role Role) error {
	reg, err := checkCustom(ctx, role)
	if err != nil {
		return err
	}
	if reg.byName[role.Name] != nil {
		return fmt.Errorf("%w: %q is declared in code", ErrInvalidRole, role.Name)
	}
	exists, err := db.Query[roleRow](ctx).Where(colName.Eq(role.Name)).Exists()
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("%w: %q", ErrRoleExists, role.Name)
	}
	if err := guardRole(ctx, reg, role.Name); err != nil {
		return err
	}
	err = db.Tx(ctx, func(ctx context.Context) error {
		// Users may still have a role of this name that was removed from
		// the code: it allowed nothing, and mustn't start to now.
		if _, err := db.Query[grant](ctx).Where(colKind.Eq(kindRole), colName.Eq(role.Name)).Delete(); err != nil {
			return err
		}
		if _, err := db.Query[groupGrant](ctx).Where(colKind.Eq(kindRole), colName.Eq(role.Name)).Delete(); err != nil {
			return err
		}
		// Two creations at once: the unique index refuses the second.
		row := roleRow{Name: role.Name, Title: role.Title, Permissions: nonNil(role.Permissions), In: inOrNil(role.In)}
		return db.Create(ctx, &row)
	})
	forget(ctx)
	return err
}

// UpdateRole replaces the title and permissions of a role of the
// database, found by name: [ErrUnknownRole] if there is none,
// [ErrInvalidRole] for a role declared in code (change the code).
func UpdateRole(ctx context.Context, role Role) error {
	reg, err := checkCustom(ctx, role)
	if err != nil {
		return err
	}
	if reg.byName[role.Name] != nil {
		return fmt.Errorf("%w: %q is declared in code: change it there", ErrInvalidRole, role.Name)
	}
	n, err := db.Query[roleRow](ctx).Where(colName.Eq(role.Name)).
		Update(db.Col[string]("title").Set(role.Title), db.JSONCol[[]Permission]("permissions").Set(nonNil(role.Permissions)),
			db.JSONCol[[]string]("scope_kinds").Set(inOrNil(role.In)))
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w %q", ErrUnknownRole, role.Name)
	}
	forget(ctx)
	return nil
}

// DeleteRole deletes a role of the database and takes it away from every
// user and group: [ErrUnknownRole] if there is none, [ErrInvalidRole] for a role
// declared in code.
func DeleteRole(ctx context.Context, name string) error {
	reg, err := From(ctx)
	if err != nil {
		return err
	}
	if reg.byName[name] != nil {
		return fmt.Errorf("%w: %q is declared in code: remove it there", ErrInvalidRole, name)
	}
	if err := guardRole(ctx, reg, name); err != nil {
		return err
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		n, err := db.Query[roleRow](ctx).Where(colName.Eq(name)).Delete()
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w %q", ErrUnknownRole, name)
		}
		if _, err := db.Query[grant](ctx).Where(colKind.Eq(kindRole), colName.Eq(name)).Delete(); err != nil {
			return err
		}
		if _, err := db.Query[groupGrant](ctx).Where(colKind.Eq(kindRole), colName.Eq(name)).Delete(); err != nil {
			return err
		}
		forget(ctx)
		return nil
	})
}

// checkCustom checks a role for the database.
func checkCustom(ctx context.Context, role Role) (*Registry, error) {
	reg, err := From(ctx)
	if err != nil {
		return nil, err
	}
	if role.Super || len(role.Except) > 0 {
		return nil, fmt.Errorf("%w: only roles declared in code can be super", ErrInvalidRole)
	}
	if err := reg.checkRole(role); err != nil {
		return nil, err
	}
	return reg, nil
}

// dedupe returns names without repeats, in their order.
func dedupe(names []string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// inOrNil returns a role's In for storing: nil (NULL) for anywhere.
func inOrNil(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return slices.Clone(in)
}

func nonNil(ps []Permission) []Permission {
	if ps == nil {
		return []Permission{}
	}
	return slices.Clone(ps)
}
