// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/internal/tenantgate"
)

// Team is a group of an org's members, given roles together on the org
// or its resources: its members have them. A team is an rbac group whose
// tenant is the org.
type Team struct {
	// ID is the team's (its rbac group's) ID.
	ID int64 `json:"id"`
	// OrgID is the ID of its org.
	OrgID int64 `json:"org_id"`
	// Name is its name, unique in the org whatever its case.
	Name string `json:"name"`
}

func teamOf(g rbac.Group) Team {
	id, _ := strconv.ParseInt(g.Tenant.ID(), 10, 64)
	return Team{ID: g.ID, OrgID: id, Name: g.Name}
}

// CreateTeam creates a team in the org with a name of 1 to 100
// characters, unique in the org whatever its case (rbac.ErrGroupExists).
// Check that the acting user may first: rbac.AuthorizeIn(ctx,
// org.Scope(), orgs.ManageTeams).
func CreateTeam(ctx context.Context, org *Org, name string) (*Team, error) {
	var t Team
	err := db.Tx(ctx, func(ctx context.Context) error {
		if err := lock(ctx, org); err != nil {
			return err
		}
		g, err := rbac.CreateGroup(tenantgate.Open(ctx), org.Scope(), name)
		if err != nil {
			return err
		}
		t = teamOf(g)
		return notifyCtx(ctx, org, "team_created", map[string]any{"team": t.ID, "name": t.Name}, TeamCreated{Org: *org, Team: t})
	})
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// FindTeam returns the org's team with the ID, or db.ErrNotFound (404)
// if the org has none: a team of another org isn't found.
func FindTeam(ctx context.Context, org *Org, id int64) (*Team, error) {
	g, err := rbac.FindGroup(ctx, id)
	if errors.Is(err, rbac.ErrUnknownGroup) || err == nil && g.Tenant != org.Scope() {
		return nil, fmt.Errorf("orgs: team %d of %s: %w", id, org.Slug, db.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	t := teamOf(g)
	return &t, nil
}

// Teams returns the org's teams, by name.
func Teams(ctx context.Context, org *Org) ([]Team, error) {
	gs, err := rbac.Groups(ctx, org.Scope())
	if err != nil {
		return nil, err
	}
	out := make([]Team, len(gs))
	for i, g := range gs {
		out[i] = teamOf(g)
	}
	return out, nil
}

// TeamsOf returns the user's teams in the org, by name.
func TeamsOf(ctx context.Context, org *Org, userID string) ([]Team, error) {
	gs, err := rbac.GroupsOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out []Team
	for _, g := range gs {
		if g.Tenant == org.Scope() {
			out = append(out, teamOf(g))
		}
	}
	return out, nil
}

// TeamMembers returns the user IDs of the team's members, sorted.
func TeamMembers(ctx context.Context, org *Org, teamID int64) ([]string, error) {
	if _, err := FindTeam(ctx, org, teamID); err != nil {
		return nil, err
	}
	return rbac.GroupMembers(ctx, teamID)
}

// RenameTeam renames the org's team (rbac.ErrGroupExists for a name
// taken in the org). Check that the acting user may first:
// rbac.AuthorizeIn(ctx, org.Scope(), orgs.ManageTeams).
func RenameTeam(ctx context.Context, org *Org, teamID int64, name string) error {
	t, err := FindTeam(ctx, org, teamID)
	if err != nil {
		return err
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		if err := rbac.RenameGroup(tenantgate.Open(ctx), teamID, name); err != nil {
			return err
		}
		renamed, err := FindTeam(ctx, org, teamID)
		if err != nil {
			return err
		}
		return notifyCtx(ctx, org, "team_renamed", map[string]any{"team": t.ID, "name": renamed.Name, "from": t.Name},
			TeamRenamed{Org: *org, Team: *renamed, From: t.Name})
	})
}

// DeleteTeam deletes the org's team and its grants; its members who had
// nothing else in the org lose their seat. Check that the acting user may
// first: rbac.AuthorizeIn(ctx, org.Scope(), orgs.ManageTeams) and
// rbac.AuthorizeGroup.
func DeleteTeam(ctx context.Context, org *Org, teamID int64) error {
	t, err := FindTeam(ctx, org, teamID)
	if err != nil {
		return err
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		if err := lock(ctx, org); err != nil {
			return err
		}
		members, err := tenantgate.GroupMembers(ctx, teamID) // a locking read: who joined since this transaction's snapshot too
		if err != nil {
			return err
		}
		if err := rbac.DeleteGroup(tenantgate.Open(ctx), teamID); err != nil {
			return err
		}
		for _, u := range members {
			if err := unseat(ctx, org, u); err != nil {
				return err
			}
		}
		return notifyCtx(ctx, org, "team_deleted", map[string]any{"team": t.ID, "name": t.Name}, TeamDeleted{Org: *org, Team: *t})
	})
}

// AddToTeam adds members of the org to its team ([ErrNotMember] for a
// user without a seat: someone outside the org is invited in). Check
// that the acting user may first: rbac.AuthorizeIn(ctx, org.Scope(),
// orgs.ManageTeams), and rbac.AuthorizeGroup, as the members get the
// team's roles.
func AddToTeam(ctx context.Context, org *Org, teamID int64, userIDs ...string) error {
	t, err := FindTeam(ctx, org, teamID)
	if err != nil || len(userIDs) == 0 {
		return err
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		if err := lock(ctx, org); err != nil {
			return err
		}
		have, err := tenantgate.GroupMembers(ctx, teamID)
		if err != nil {
			return err
		}
		var added []string
		for _, u := range userIDs {
			if ok, err := seatIn(db.Query[memberRow](ctx).ForUpdate(), org.ID, u); err != nil {
				return err
			} else if !ok {
				return fmt.Errorf("%w: %s", ErrNotMember, u)
			}
			if !slices.Contains(have, u) && !slices.Contains(added, u) {
				added = append(added, u)
			}
		}
		if err := rbac.AddToGroup(tenantgate.Open(ctx), teamID, userIDs...); err != nil {
			return err
		}
		if len(added) == 0 {
			return nil
		}
		return notifyCtx(ctx, org, "team_members_changed", map[string]any{"team": t.ID, "added": added},
			TeamMembersChanged{Org: *org, Team: *t, Added: added})
	})
}

// RemoveFromTeam takes users out of the org's team; those left with
// nothing in the org lose their seat. Check that the acting user may
// first, as for [AddToTeam].
func RemoveFromTeam(ctx context.Context, org *Org, teamID int64, userIDs ...string) error {
	t, err := FindTeam(ctx, org, teamID)
	if err != nil || len(userIDs) == 0 {
		return err
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		if err := lock(ctx, org); err != nil {
			return err
		}
		have, err := tenantgate.GroupMembers(ctx, teamID)
		if err != nil {
			return err
		}
		if err := rbac.RemoveFromGroup(tenantgate.Open(ctx), teamID, userIDs...); err != nil {
			return err
		}
		var removed []string
		for _, u := range userIDs {
			if slices.Contains(have, u) && !slices.Contains(removed, u) {
				removed = append(removed, u)
			}
			if err := unseat(ctx, org, u); err != nil {
				return err
			}
		}
		if len(removed) == 0 {
			return nil
		}
		return notifyCtx(ctx, org, "team_members_changed", map[string]any{"team": t.ID, "removed": removed},
			TeamMembersChanged{Org: *org, Team: *t, Removed: removed})
	})
}

// AssignTeam gives the org's team roles in scope, the org's or a
// resource's chain in it: its members have them. A team can't be an
// owner ([ErrTeamOwner]). Check that the acting user may first:
// rbac.AuthorizeIn(ctx, org.Scope(), orgs.ManageTeams) and
// rbac.AuthorizeRole.
func AssignTeam(ctx context.Context, org *Org, teamID int64, scope rbac.Scope, roles ...string) error {
	if slices.Contains(roles, OwnerRole) {
		return ErrTeamOwner
	}
	return changeTeam(ctx, org, teamID, scope, len(roles) > 0, func(ctx context.Context) error {
		return rbac.AssignGroup(ctx, teamID, scope, roles...)
	}, func(before []string) (added, removed []string) {
		return diff(before, roles, true), nil
	})
}

// diff returns the roles of change not in before (added), or in it.
func diff(before, change []string, added bool) []string {
	var out []string
	for _, r := range change {
		if slices.Contains(before, r) != added && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// UnassignTeam takes roles of the org's team away in scope. Check that
// the acting user may first: rbac.AuthorizeIn(ctx, org.Scope(),
// orgs.ManageTeams) and rbac.AuthorizeGroup.
func UnassignTeam(ctx context.Context, org *Org, teamID int64, scope rbac.Scope, roles ...string) error {
	return changeTeam(ctx, org, teamID, scope, false, func(ctx context.Context) error {
		return rbac.UnassignGroup(ctx, teamID, scope, roles...)
	}, func(before []string) (added, removed []string) {
		return nil, diff(before, roles, false)
	})
}

// SyncTeam makes roles the org's team's only roles in scope (none takes
// them all away). Check that the acting user may first:
// rbac.AuthorizeIn(ctx, org.Scope(), orgs.ManageTeams),
// rbac.AuthorizeGroup and rbac.AuthorizeRole for each role.
func SyncTeam(ctx context.Context, org *Org, teamID int64, scope rbac.Scope, roles ...string) error {
	if slices.Contains(roles, OwnerRole) {
		return ErrTeamOwner
	}
	return changeTeam(ctx, org, teamID, scope, len(roles) > 0, func(ctx context.Context) error {
		return rbac.SyncGroup(ctx, teamID, scope, roles...)
	}, func(before []string) (added, removed []string) {
		return diff(before, roles, true), diff(roles, before, true)
	})
}

// teamRoles returns the roles the team has in exactly scope.
func teamRoles(ctx context.Context, teamID int64, scope rbac.Scope) ([]string, error) {
	given, err := rbac.GivenToGroup(ctx, teamID)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, g := range given {
		if g.Scope == scope && g.Role != "" {
			out = append(out, g.Role)
		}
	}
	return out, nil
}

func changeTeam(ctx context.Context, org *Org, teamID int64, scope rbac.Scope, gives bool, write func(context.Context) error, change func(before []string) (added, removed []string)) error {
	if err := inOrg(org, scope); err != nil {
		return err
	}
	if gives {
		if err := resourceIn(ctx, org, scope); err != nil {
			return err
		}
	}
	if _, err := FindTeam(ctx, org, teamID); err != nil {
		return err
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		if err := lock(ctx, org); err != nil {
			return err
		}
		before, err := teamRoles(ctx, teamID, scope)
		if err != nil {
			return err
		}
		if err := write(tenantgate.Open(ctx)); err != nil {
			return err
		}
		added, removed := change(before)
		if len(added) == 0 && len(removed) == 0 {
			return nil
		}
		return notifyCtx(ctx, org, "roles_changed", map[string]any{"team": teamID, "scope": string(scope), "added": added, "removed": removed},
			RolesChanged{Org: *org, TeamID: teamID, Scope: scope, Added: added, Removed: removed})
	})
}
