// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/db"
)

// groupRow is a row of rbac_groups.
type groupRow struct {
	db.Model
	Tenant  string `db:"tenant"` // "" outside tenants
	Name    string `db:"name"`
	NameKey string `db:"name_key"` // the name in lowercase, unique in the tenant
}

func (groupRow) TableName() string { return "rbac_groups" }

// memberRow is a row of rbac_group_members.
type memberRow struct {
	db.Model
	GroupID int64  `db:"group_id"`
	UserID  string `db:"user_id"`
}

func (memberRow) TableName() string { return "rbac_group_members" }

// groupGrant is a row of rbac_group_grants: a role or a permission of a
// group, in a scope of its tenant.
type groupGrant struct {
	db.Model
	GroupID int64  `db:"group_id"`
	Tenant  string `db:"tenant"`
	Scope   string `db:"scope"`
	Kind    string `db:"kind"`
	Name    string `db:"name"`
}

func (groupGrant) TableName() string { return "rbac_group_grants" }

var (
	colID      = db.Col[int64]("id")
	colGroupID = db.Col[int64]("group_id")
	colNameKey = db.Col[string]("name_key")
)

// Group is a group of users that is given roles and permissions as a
// user is ([AssignGroup], [GrantGroup]): its members have them too, with
// their own. A group belongs to a tenant (an org's team) or to none
// ([Global]), and is given grants only in its tenant's scopes. Groups
// hold users, not other groups.
type Group struct {
	// ID identifies the group.
	ID int64 `json:"id"`
	// Tenant is the tenant the group belongs to, Global for none.
	Tenant Scope `json:"tenant"`
	// Name is the group's name, unique in its tenant.
	Name string `json:"name"`
}

func (r groupRow) group() Group { return Group{ID: r.ID, Tenant: Scope(r.Tenant), Name: r.Name} }

// CreateGroup creates a group in tenant ([Global], or a tenant's scope:
// [Registry.DeclareTenant]) with a name of 1 to 100 characters, unique in
// the tenant whatever its case ([ErrGroupExists]).
func CreateGroup(ctx context.Context, tenant Scope, name string) (Group, error) {
	if tenant != Global {
		if err := checkTenant(ctx, tenant); err != nil {
			return Group{}, fmt.Errorf("%w: %w", ErrInvalidGroup, err)
		}
		if err := guardTenant(ctx, tenant); err != nil {
			return Group{}, err
		}
	}
	name, err := groupName(name)
	if err != nil {
		return Group{}, err
	}
	if err := nameFree(ctx, tenant, name, 0); err != nil {
		return Group{}, err
	}
	row := groupRow{Tenant: string(tenant), Name: name, NameKey: strings.ToLower(name)}
	if err := db.Create(ctx, &row); err != nil {
		return Group{}, taken(ctx, tenant, name, 0, err)
	}
	return row.group(), nil
}

// taken returns [ErrGroupExists] if err came from the name being taken
// meanwhile (two at once: the unique index refused one), err otherwise.
func taken(ctx context.Context, tenant Scope, name string, except int64, err error) error {
	if errors.Is(nameFree(context.WithoutCancel(ctx), tenant, name, except), ErrGroupExists) {
		return fmt.Errorf("%w: %q", ErrGroupExists, name)
	}
	return err
}

// RenameGroup renames a group ([ErrGroupExists] for a name taken in its
// tenant).
func RenameGroup(ctx context.Context, id int64, name string) error {
	g, err := FindGroup(ctx, id)
	if err != nil {
		return err
	}
	if err := guardTenant(ctx, g.Tenant); err != nil {
		return err
	}
	if name, err = groupName(name); err != nil {
		return err
	}
	if err := nameFree(ctx, g.Tenant, name, id); err != nil {
		return err
	}
	if _, err = db.Query[groupRow](ctx).Where(colID.Eq(id)).Update(colName.Set(name), colNameKey.Set(strings.ToLower(name))); err != nil {
		return taken(ctx, g.Tenant, name, id, err)
	}
	return nil
}

func groupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 || len(name) > 400 {
		return "", fmt.Errorf("%w: a group's name has 1 to 100 characters", ErrInvalidGroup)
	}
	return name, nil
}

func nameFree(ctx context.Context, tenant Scope, name string, except int64) error {
	key := strings.ToLower(name)
	rows, err := db.Query[groupRow](ctx).Where(colTenant.Eq(string(tenant)), colNameKey.Eq(key), colID.Ne(except)).Get()
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.Tenant == string(tenant) && r.NameKey == key {
			return fmt.Errorf("%w: %q", ErrGroupExists, name)
		}
	}
	return nil
}

// DeleteGroup deletes a group, its members' membership and its grants.
func DeleteGroup(ctx context.Context, id int64) error {
	g, err := FindGroup(ctx, id)
	if err != nil {
		return err
	}
	if err := guardTenant(ctx, g.Tenant); err != nil {
		return err
	}
	err = db.Tx(ctx, func(ctx context.Context) error {
		if _, err := db.Query[groupGrant](ctx).Where(colGroupID.Eq(id)).Delete(); err != nil {
			return err
		}
		if _, err := db.Query[memberRow](ctx).Where(colGroupID.Eq(id)).Delete(); err != nil {
			return err
		}
		n, err := db.Query[groupRow](ctx).Where(colID.Eq(id)).Delete()
		if err == nil && n == 0 {
			err = fmt.Errorf("%w %d", ErrUnknownGroup, id)
		}
		return err
	})
	forget(ctx)
	return err
}

// FindGroup returns the group with the ID, or [ErrUnknownGroup].
func FindGroup(ctx context.Context, id int64) (Group, error) {
	row, err := db.Query[groupRow](ctx).Where(colID.Eq(id)).First()
	if errors.Is(err, db.ErrNotFound) {
		return Group{}, fmt.Errorf("%w %d", ErrUnknownGroup, id)
	}
	if err != nil {
		return Group{}, err
	}
	return row.group(), nil
}

// Groups returns the groups of the tenant (Global: those of none), by
// name.
func Groups(ctx context.Context, tenant Scope) ([]Group, error) {
	rows, err := db.Query[groupRow](ctx).Where(colTenant.Eq(string(tenant))).OrderBy(colName.Asc(), colID.Asc()).Get()
	if err != nil {
		return nil, err
	}
	out := make([]Group, 0, len(rows))
	for _, r := range rows {
		if r.Tenant == string(tenant) {
			out = append(out, r.group())
		}
	}
	return out, nil
}

// GroupsOf returns the groups the user is in, by tenant then name.
func GroupsOf(ctx context.Context, userID string) ([]Group, error) {
	ids, err := groupIDsOf(ctx, userID)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	rows, err := db.Query[groupRow](ctx).Where(colID.In(ids...)).OrderBy(colTenant.Asc(), colName.Asc(), colID.Asc()).Get()
	if err != nil {
		return nil, err
	}
	out := make([]Group, len(rows))
	for i, r := range rows {
		out[i] = r.group()
	}
	return out, nil
}

// groupIDsOf returns the IDs of the user's groups.
func groupIDsOf(ctx context.Context, userID string) ([]int64, error) {
	rows, err := db.Query[memberRow](ctx).Where(colUserID.Eq(userID)).Get()
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, r := range rows {
		if r.UserID == userID { // not a database comparing without case or accents
			ids = append(ids, r.GroupID)
		}
	}
	return ids, nil
}

// groupGrantsOf returns the grants of the user's groups.
func groupGrantsOf(ctx context.Context, userID string) ([]row, error) {
	ids, err := groupIDsOf(ctx, userID)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	rows, err := db.Query[groupGrant](ctx).Where(colGroupID.In(ids...)).OrderBy(colName.Asc()).Get()
	if err != nil {
		return nil, err
	}
	out := make([]row, len(rows))
	for i, r := range rows {
		out[i] = row{r.Tenant, r.Scope, r.Kind, r.Name}
	}
	return out, nil
}

// GroupMembers returns the IDs of the group's members, sorted.
func GroupMembers(ctx context.Context, id int64) ([]string, error) {
	ids, err := db.Pluck(db.Query[memberRow](ctx).Where(colGroupID.Eq(id)).OrderBy(colUserID.Asc()), colUserID)
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// AddToGroup adds users (AuthIDs, up to 100 bytes) to the group; those
// in it stay. Check that the logged-in user may first: [AuthorizeGroup].
// A group may hold users of any tenant: that they belong to the group's
// org is the app's to check.
func AddToGroup(ctx context.Context, id int64, userIDs ...string) error {
	g, err := FindGroup(ctx, id)
	if err != nil {
		return err
	}
	if err := guardTenant(ctx, g.Tenant); err != nil {
		return err
	}
	if len(userIDs) == 0 {
		return nil
	}
	rows := make([]memberRow, 0, len(userIDs))
	for _, u := range userIDs {
		if u == "" || len(u) > 100 {
			return fmt.Errorf("rbac: invalid user ID %q (1 to 100 bytes)", u)
		}
		rows = append(rows, memberRow{GroupID: id, UserID: u})
	}
	err = db.Upsert(ctx, rows, []string{"group_id", "user_id"})
	forget(ctx, userIDs...)
	return err
}

// RemoveFromGroup takes users out of the group ([ErrUnknownGroup] if
// there is none). Check that the logged-in user may first:
// [AuthorizeGroup].
func RemoveFromGroup(ctx context.Context, id int64, userIDs ...string) error {
	g, err := FindGroup(ctx, id)
	if err != nil {
		return err
	}
	if err := guardTenant(ctx, g.Tenant); err != nil {
		return err
	}
	if len(userIDs) == 0 {
		return nil
	}
	_, err = db.Query[memberRow](ctx).Where(colGroupID.Eq(id), colUserID.In(userIDs...)).Delete()
	forget(ctx, userIDs...)
	return err
}

// AssignGroup gives the group roles in scope, as [Assign] gives a user:
// its members have them. scope must be in the group's tenant (its own
// scope, or a chain from it; [Global] for a group of none):
// [ErrInvalidGroup] otherwise.
//
// Before changing a group's roles or permissions (here, [UnassignGroup],
// [SyncGroup], [GrantGroup], [RevokeGroup]), check that the logged-in
// user may give what it has ([AuthorizeGroup]: no one takes an owner's
// role away from a team without being able to give it) and what it will
// get ([AuthorizeRole]).
func AssignGroup(ctx context.Context, id int64, scope Scope, roles ...string) error {
	if err := checkRoles(ctx, scope, roles); err != nil {
		return err
	}
	return addGroup(ctx, id, scope, kindRole, roles)
}

// UnassignGroup takes roles of the group away in scope (see [AssignGroup]
// for checking who may).
func UnassignGroup(ctx context.Context, id int64, scope Scope, roles ...string) error {
	return removeGroup(ctx, id, scope, kindRole, roles)
}

// SyncGroup makes roles the group's only roles in scope, as [Sync] (see
// [AssignGroup] for checking who may).
func SyncGroup(ctx context.Context, id int64, scope Scope, roles ...string) error {
	if err := checkRoles(ctx, scope, roles); err != nil {
		return err
	}
	pl, err := groupPlace(ctx, id, scope)
	if err != nil {
		return err
	}
	err = db.Tx(ctx, func(ctx context.Context) error {
		q := db.Query[groupGrant](ctx).Where(colGroupID.Eq(id), colTenant.Eq(string(pl.tenant)), colScope.Eq(string(pl.scope)), colKind.Eq(kindRole))
		if len(roles) > 0 {
			q = q.Where(colName.NotIn(roles...))
		}
		if _, err := q.Delete(); err != nil {
			return err
		}
		return addGroup(ctx, id, scope, kindRole, roles)
	})
	forget(ctx)
	return err
}

// GrantGroup gives the group permissions in scope directly, as [Grant]
// (see [AssignGroup] for checking who may).
func GrantGroup(ctx context.Context, id int64, scope Scope, perms ...Permission) error {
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
	return addGroup(ctx, id, scope, kindPermission, names)
}

// RevokeGroup takes permissions given with [GrantGroup] away in scope
// (see [AssignGroup] for checking who may).
func RevokeGroup(ctx context.Context, id int64, scope Scope, perms ...Permission) error {
	names := make([]string, len(perms))
	for i, p := range perms {
		names[i] = string(p)
	}
	return removeGroup(ctx, id, scope, kindPermission, names)
}

// groupPlace returns where the group's grant in scope is stored, checking
// that scope is in the group's tenant.
func groupPlace(ctx context.Context, id int64, scope Scope) (place, error) {
	g, err := FindGroup(ctx, id)
	if err != nil {
		return place{}, err
	}
	pl, err := writePlace(ctx, scope)
	if err != nil {
		return place{}, err
	}
	if pl.tenant != g.Tenant {
		return place{}, fmt.Errorf("%w: group %d belongs to %s, not to the scope %s's tenant", ErrInvalidGroup, id, g.Tenant.String(), string(scope))
	}
	return pl, nil
}

func addGroup(ctx context.Context, id int64, scope Scope, kind string, names []string) error {
	pl, err := groupPlace(ctx, id, scope)
	if err != nil || len(names) == 0 {
		return err
	}
	rows := make([]groupGrant, 0, len(names))
	for _, name := range dedupe(names) {
		rows = append(rows, groupGrant{GroupID: id, Tenant: string(pl.tenant), Scope: string(pl.scope), Kind: kind, Name: name})
	}
	err = db.Upsert(ctx, rows, []string{"group_id", "tenant", "scope", "kind", "name"})
	forget(ctx)
	return err
}

func removeGroup(ctx context.Context, id int64, scope Scope, kind string, names []string) error {
	pl, err := groupPlace(ctx, id, scope)
	if err != nil || len(names) == 0 {
		return err
	}
	_, err = db.Query[groupGrant](ctx).Where(colGroupID.Eq(id), colTenant.Eq(string(pl.tenant)), colScope.Eq(string(pl.scope)), colKind.Eq(kind), colName.In(names...)).Delete()
	forget(ctx)
	return err
}

// GivenToGroup returns the roles and permissions given to the group, by
// scope and name, as [GivenTo] does for a user.
func GivenToGroup(ctx context.Context, id int64) ([]Given, error) {
	rows, err := db.Query[groupGrant](ctx).Where(colGroupID.Eq(id)).
		OrderBy(colTenant.Asc(), colScope.Asc(), colKind.Desc(), colName.Asc()).Get()
	if err != nil {
		return nil, err
	}
	out := make([]Given, len(rows))
	for i, r := range rows {
		out[i] = Given{Scope: place{Scope(r.Tenant), Scope(r.Scope)}.chain()}
		if r.Kind == kindRole {
			out[i].Role = r.Name
		} else {
			out[i].Permission = Permission(r.Name)
		}
	}
	return out, nil
}

// GroupAssignment is a role of a group in a scope.
type GroupAssignment struct {
	// GroupID is the group's ID.
	GroupID int64 `json:"group_id"`
	// Role is the role's name.
	Role string `json:"role"`
}

// GroupAssignments returns the roles assigned to groups in exactly scope
// (a chain's last scope), by group then role.
func GroupAssignments(ctx context.Context, scope Scope) ([]GroupAssignment, error) {
	pl, err := placeIn(ctx, scope)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query[groupGrant](ctx).Where(colTenant.Eq(string(pl.tenant)), colScope.Eq(string(pl.scope)), colKind.Eq(kindRole)).
		OrderBy(colGroupID.Asc(), colName.Asc()).Get()
	if err != nil {
		return nil, err
	}
	out := make([]GroupAssignment, len(rows))
	for i, r := range rows {
		out[i] = GroupAssignment{GroupID: r.GroupID, Role: r.Name}
	}
	return out, nil
}

// AuthorizeGroup checks that the logged-in user may change who is in the
// group: they must be able to give every role and permission the group
// has, where it has it ([AuthorizeRole]), since its members get them. nil
// if so; [auth.ErrUnauthenticated], [auth.ErrForbidden] or
// [ErrUnknownGroup] otherwise. As for [AuthorizeRole], check also that
// the user may manage the tenant's groups, with a permission of the
// app's.
func AuthorizeGroup(ctx context.Context, id int64) error {
	if _, err := FindGroup(ctx, id); err != nil {
		return err
	}
	g, err := Current(ctx)
	if err != nil {
		return err
	}
	return g.AuthorizeGroup(ctx, id)
}

// AuthorizeGroup is [AuthorizeGroup] for the grants' user: nil if they
// could give everything the group has, where it has it;
// [auth.ErrForbidden] or [ErrUnknownGroup] otherwise.
func (g *Grants) AuthorizeGroup(ctx context.Context, id int64) error {
	if _, err := FindGroup(ctx, id); err != nil {
		return err
	}
	given, err := GivenToGroup(ctx, id)
	if err != nil {
		return err
	}
	for _, gv := range given {
		if gv.Role != "" {
			r, err := FindRole(ctx, gv.Role)
			if errors.Is(err, ErrUnknownRole) {
				continue // allows nothing
			}
			if err != nil {
				return err
			}
			r.In = nil // where it was given isn't the question here
			if err := g.mayGive(gv.Scope, r); err != nil {
				return err
			}
			continue
		}
		if g.g.reg.known[gv.Permission] && !g.CanIn(gv.Scope, gv.Permission) {
			return auth.ErrForbidden
		}
	}
	return nil
}
