// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/internal/rowfilter"
	"anetos.dev/anetos/internal/tenantgate"
)

// actor returns the user acting in ctx: As's, or the request's; "" for
// none.
func actor(ctx context.Context) string {
	if st := stateOf(ctx); st != nil && st.user != "" {
		return st.user
	}
	id, _ := auth.CurrentID(ctx)
	return id
}

// Create creates an org with slug and name, its owner the acting user
// (the request's, or [As]'s): [ErrInvalidSlug], [ErrSlugTaken],
// [ErrInvalidName]. With [Orgs.SetContacts], the user needs a verified
// email address ([ErrEmailNotVerified]). Check what else the app requires
// first (a limit on orgs). An API token limited to a resource
// ([LimitTo]) creates none (auth.ErrTokenScope).
func Create(ctx context.Context, slug, name string) (*Org, error) {
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	if limited(ctx) {
		return nil, auth.ErrTokenScope
	}
	user := actor(ctx)
	if user == "" {
		return nil, auth.ErrUnauthenticated
	}
	if err := o.verified(ctx, user); err != nil && !errors.Is(err, errNoContacts) {
		return nil, err
	}
	if err := o.checkSlug(slug); err != nil {
		return nil, err
	}
	if name, err = checkName(name); err != nil {
		return nil, err
	}
	if taken, err := db.Query[Org](ctx).Where(colSlug.Eq(slug)).Exists(); err != nil {
		return nil, err
	} else if taken {
		return nil, fmt.Errorf("%w: %q", ErrSlugTaken, slug)
	}
	return create(ctx, &Org{Slug: slug, Name: name, CreatedBy: user}, user)
}

// create stores org with owner as its owner.
func create(ctx context.Context, org *Org, owner string) (*Org, error) {
	err := db.Tx(ctx, func(ctx context.Context) error {
		if err := db.Create(ctx, org); err != nil {
			return err
		}
		if err := notifyCtx(ctx, org, "created", map[string]any{"name": org.Name, "personal": org.IsPersonal()}, OrgCreated{Org: *org, Personal: org.IsPersonal()}); err != nil {
			return err
		}
		// The new org's first owner: nobody else's owner role changes, so
		// no proof is asked of an acting user creating it for them (a
		// personal org made at a sign-up by an administrator).
		return assignRoles(ctx, org, owner, org.Scope(), []string{OwnerRole}, owner, false)
	})
	if err != nil {
		// Two creations at once: the unique index refused the second (its
		// transaction is over, so this reads afresh).
		if taken, _ := db.Query[Org](context.WithoutCancel(ctx)).Where(colSlug.Eq(org.Slug)).Exists(); taken && !db.InTx(ctx) {
			return nil, fmt.Errorf("%w: %q", ErrSlugTaken, org.Slug)
		}
		return nil, err
	}
	return org, nil
}

func checkName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 || len(name) > 400 {
		return "", fmt.Errorf("%w: an org's name has 1 to 100 characters", ErrInvalidName)
	}
	return name, nil
}

// Find returns the org with the slug, or db.ErrNotFound (404), also for
// a deleted org ([DeletedOrgs] lists those an owner may restore).
func Find(ctx context.Context, slug string) (*Org, error) {
	org, err := db.Query[Org](ctx).Where(colSlug.Eq(slug), colDeletedAt.IsNull()).First()
	if err == nil && org.Slug != slug { // a database comparing without case
		err = db.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// FindByID returns the org with the ID, or db.ErrNotFound (404), also
// for a deleted org.
func FindByID(ctx context.Context, id int64) (*Org, error) {
	org, err := db.Query[Org](ctx).Where(colDeletedAt.IsNull()).Find(id)
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// Rename changes the org's name ([ErrInvalidName]); its slug stays.
// Check that the user may first: rbac.AuthorizeIn(ctx, org.Scope(),
// orgs.Manage).
func Rename(ctx context.Context, org *Org, name string) error {
	name, err := checkName(name)
	if err != nil {
		return err
	}
	old := org.Name
	if name == old {
		return nil
	}
	err = db.Tx(ctx, func(ctx context.Context) error {
		if _, err := db.Query[Org](ctx).Where(colID.Eq(org.ID)).Update(colName.Set(name)); err != nil {
			return err
		}
		renamed := *org
		renamed.Name = name
		return notifyCtx(ctx, &renamed, "renamed", map[string]any{"name": name, "from": old}, OrgRenamed{Org: renamed, From: old})
	})
	if err != nil {
		return err
	}
	org.Name = name
	return nil
}

// Of returns the orgs the user has a seat in, by name; not deleted ones.
func Of(ctx context.Context, userID string) ([]Org, error) {
	ids, err := db.Pluck(db.Query[memberRow](ctx).Where(colUserID.Eq(userID)), colOrgID)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	return db.Query[Org](ctx).Where(colID.In(ids...), colDeletedAt.IsNull()).OrderBy(colName.Asc(), colID.Asc()).Get()
}

// JoinedAt returns when the user got their seat in each org they have
// one in, by the org's ID; deleted orgs included.
func JoinedAt(ctx context.Context, userID string) (map[int64]time.Time, error) {
	rows, err := db.Query[memberRow](ctx).Where(colUserID.Eq(userID)).Get()
	if err != nil {
		return nil, err
	}
	out := make(map[int64]time.Time, len(rows))
	for _, r := range rows {
		out[r.OrgID] = r.JoinedAt
	}
	return out, nil
}

// Member is a member of an org.
type Member struct {
	// UserID is the user's AuthID.
	UserID string `json:"user_id"`
	// JoinedAt is when they got their seat.
	JoinedAt time.Time `json:"joined_at"`
	// InvitedBy is who gave them access first, "" if unknown.
	InvitedBy string `json:"invited_by,omitempty"`
	// Roles are their roles given on the org itself (OwnerRole,
	// AdminRole, the app's), not on its resources.
	Roles []string `json:"roles"`
}

// Members returns the org's members, by when they joined.
func Members(ctx context.Context, org *Org) ([]Member, error) {
	rows, err := db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID)).OrderBy(db.Col[time.Time]("joined_at").Asc(), colID.Asc()).Get()
	if err != nil {
		return nil, err
	}
	given, err := rbac.Assignments(ctx, org.Scope())
	if err != nil {
		return nil, err
	}
	out := make([]Member, len(rows))
	for i, r := range rows {
		out[i] = Member{UserID: r.UserID, JoinedAt: r.JoinedAt, InvitedBy: r.InvitedBy, Roles: []string{}}
		for _, a := range given {
			if a.UserID == r.UserID {
				out[i].Roles = append(out[i].Roles, a.Role)
			}
		}
	}
	return out, nil
}

// IsMember reports whether the user has a seat in the org.
func IsMember(ctx context.Context, org *Org, userID string) (bool, error) {
	return hasSeat(ctx, org.ID, userID)
}

func hasSeat(ctx context.Context, orgID int64, userID string) (bool, error) {
	return seatIn(db.Query[memberRow](ctx), orgID, userID)
}

// seatIn reports whether q (org_members, perhaps locking) has the seat.
func seatIn(q *db.Q[memberRow], orgID int64, userID string) (bool, error) {
	rows, err := q.Where(colOrgID.Eq(orgID), colUserID.Eq(userID)).Get()
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		if r.UserID == userID { // not a database comparing without case
			return true, nil
		}
	}
	return false, nil
}

// Assign gives the user roles in scope, the org's own ([Org.Scope]) or a
// resource's chain in it, as rbac.Assign does, and a seat in the org if
// they have none: the way to add a member directly (an invitation is
// the way to ask someone in). Check that the acting user may first:
// rbac.AuthorizeIn(ctx, org.Scope(), orgs.ManageMembers) and
// rbac.AuthorizeRole. Making someone else an owner takes the acting
// user's proof in the request (auth.Reauthenticate;
// auth.ErrNotReauthenticated otherwise) and emails the owners.
func Assign(ctx context.Context, org *Org, userID string, scope rbac.Scope, roles ...string) error {
	if err := inOrg(org, scope); err != nil {
		return err
	}
	if err := resourceIn(ctx, org, scope); err != nil {
		return err
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		return assign(ctx, org, userID, scope, roles, actor(ctx))
	})
}

func assign(ctx context.Context, org *Org, userID string, scope rbac.Scope, roles []string, by string) error {
	return assignRoles(ctx, org, userID, scope, roles, by, true)
}

// assignRoles is assign; proof is whether making the user an owner takes
// the acting user's proof ([ownerProof]).
func assignRoles(ctx context.Context, org *Org, userID string, scope rbac.Scope, roles []string, by string, proof bool) error {
	if err := lock(ctx, org); err != nil {
		return err
	}
	before, err := userRoles(ctx, userID, scope)
	if err != nil {
		return err
	}
	addsOwner := scope == org.Scope() && slices.Contains(roles, OwnerRole) && !slices.Contains(before, OwnerRole)
	if addsOwner && proof {
		if err := ownerProof(ctx, userID); err != nil {
			return err
		}
	}
	if err := rbac.Assign(tenantgate.Open(ctx), userID, scope, roles...); err != nil {
		return err
	}
	if err := seat(ctx, org, userID, by); err != nil {
		return err
	}
	var added []string
	for _, r := range roles {
		if !slices.Contains(before, r) && !slices.Contains(added, r) {
			added = append(added, r)
		}
	}
	if addsOwner {
		if err := ownerChanged(ctx, org, userID, by, true); err != nil {
			return err
		}
	}
	return rolesChanged(ctx, org, userID, scope, added, nil)
}

// ownerProof is checked before the user becomes an owner of an org, or
// ceases to be one: an acting user doing it to someone else must have
// proven who they are in the request (auth.Reauthenticate), and not
// through [As] (D482).
func ownerProof(ctx context.Context, userID string) error {
	if acting := actor(ctx); acting != "" && acting != userID && !proven(ctx) {
		return fmt.Errorf("%w: changing another user's owner role", auth.ErrNotReauthenticated)
	}
	return nil
}

// ownerChanged follows the user becoming an owner of the org, or ceasing
// to be one, in the change's transaction ([ownerProof] first): a new
// owner of an org that had one can't start or approve a change for
// ORGS_CHANGE_TTL; taking another's owner role away stops changes from
// starting for as long (until a recently added owner would have been
// settled); every owner and the user are emailed, naming who did it,
// unless the user is the org's only owner (a new org's creator) (D482).
func ownerChanged(ctx context.Context, org *Org, userID, by string, added bool) error {
	o, err := from(ctx)
	if err != nil {
		return err
	}
	acting := actor(ctx)
	now := anetos.Now(ctx).UTC().Truncate(time.Second)
	owners, err := tenantgate.RoleHolders(ctx, string(org.Scope()), OwnerRole)
	if err != nil {
		return err
	}
	others := slices.ContainsFunc(owners, func(u string) bool { return u != userID })
	member := db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID), colUserID.Eq(userID))
	kind := NoticeOwnerRemoved
	if added {
		kind = NoticeOwnerAdded
		var since *time.Time
		if others {
			since = &now
		}
		if _, err := member.Update(colOwnerSince.Set(since)); err != nil {
			return err
		}
	} else {
		if acting != "" && acting != userID {
			cut := now
			rows, err := db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID), colUserID.Eq(userID)).Get()
			if err != nil {
				return err
			}
			for _, r := range rows {
				if r.UserID == userID && r.OwnerSince != nil && now.Before(r.OwnerSince.Add(o.cfg.ChangeTTL)) {
					cut = r.OwnerSince.UTC() // undoing a recent add: no longer than they'd have waited
				}
			}
			cur, err := db.Query[Org](ctx).Where(colID.Eq(org.ID)).First()
			if err != nil {
				return err
			}
			if cur.OwnerRemovedAt == nil || cut.After(*cur.OwnerRemovedAt) {
				if _, err := db.Query[Org](ctx).Where(colID.Eq(org.ID)).Update(colOwnerRemoved.Set(&cut)); err != nil {
					return err
				}
			}
		}
		if _, err := db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID), colUserID.Eq(userID)).Update(colOwnerSince.Set(nil)); err != nil {
			return err
		}
	}
	if !others {
		return nil // the only owner: no one else to tell
	}
	if by == "" {
		by = acting
	}
	o.send(ctx, Notice{Kind: kind, Org: *org}, by, userID, append(owners, userID)) // once the transaction commits
	return nil
}

// userRoles returns the roles the user has in exactly scope.
func userRoles(ctx context.Context, userID string, scope rbac.Scope) ([]string, error) {
	given, err := rbac.GivenTo(ctx, userID)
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

// rolesChanged notifies a change of the user's roles, if any.
func rolesChanged(ctx context.Context, org *Org, userID string, scope rbac.Scope, added, removed []string) error {
	if len(added) == 0 && len(removed) == 0 {
		return nil
	}
	return notifyCtx(ctx, org, "roles_changed", map[string]any{"user": userID, "scope": string(scope), "added": added, "removed": removed},
		RolesChanged{Org: *org, UserID: userID, Scope: scope, Added: added, Removed: removed})
}

// Unassign takes roles of the user away in scope, as rbac.Unassign does;
// with their last grant and group in the org, their seat goes too. The
// org's last owner keeps the owner role ([ErrLastOwner]). Check that the
// acting user may first: rbac.AuthorizeRolesOf. Taking someone else's
// owner role away takes proof, as [Assign] says, and no transfer or
// deletion can start for ORGS_CHANGE_TTL after ([ErrOwnersChanged]).
func Unassign(ctx context.Context, org *Org, userID string, scope rbac.Scope, roles ...string) error {
	if err := inOrg(org, scope); err != nil {
		return err
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		if err := lock(ctx, org); err != nil {
			return err
		}
		if scope == org.Scope() && slices.Contains(roles, OwnerRole) {
			if err := keepOwner(ctx, org, userID); err != nil {
				return err
			}
		}
		before, err := userRoles(ctx, userID, scope)
		if err != nil {
			return err
		}
		if scope == org.Scope() && slices.Contains(roles, OwnerRole) && slices.Contains(before, OwnerRole) {
			if err := ownerProof(ctx, userID); err != nil {
				return err
			}
		}
		if err := rbac.Unassign(tenantgate.Open(ctx), userID, scope, roles...); err != nil {
			return err
		}
		var removed []string
		for _, r := range roles {
			if slices.Contains(before, r) && !slices.Contains(removed, r) {
				removed = append(removed, r)
			}
		}
		if scope == org.Scope() && slices.Contains(removed, OwnerRole) {
			if err := ownerChanged(ctx, org, userID, "", false); err != nil {
				return err
			}
		}
		if err := rolesChanged(ctx, org, userID, scope, nil, removed); err != nil {
			return err
		}
		return unseat(ctx, org, userID)
	})
}

// Sync makes roles the user's only roles in scope, as rbac.Sync does
// (none takes them all away), keeping their seat with their grants, and
// the org with an owner ([ErrLastOwner]). A change of someone else's
// owner role is as [Assign] and [Unassign] say.
func Sync(ctx context.Context, org *Org, userID string, scope rbac.Scope, roles ...string) error {
	if err := inOrg(org, scope); err != nil {
		return err
	}
	if err := resourceIn(ctx, org, scope); err != nil && len(roles) > 0 {
		return err
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		if err := lock(ctx, org); err != nil {
			return err
		}
		if scope == org.Scope() && !slices.Contains(roles, OwnerRole) {
			if err := keepOwner(ctx, org, userID); err != nil {
				return err
			}
		}
		before, err := userRoles(ctx, userID, scope)
		if err != nil {
			return err
		}
		if scope == org.Scope() && slices.Contains(roles, OwnerRole) != slices.Contains(before, OwnerRole) {
			if err := ownerProof(ctx, userID); err != nil {
				return err
			}
		}
		if err := rbac.Sync(tenantgate.Open(ctx), userID, scope, roles...); err != nil {
			return err
		}
		var added, removed []string
		for _, r := range roles {
			if !slices.Contains(before, r) && !slices.Contains(added, r) {
				added = append(added, r)
			}
		}
		for _, r := range before {
			if !slices.Contains(roles, r) {
				removed = append(removed, r)
			}
		}
		if err := rolesChanged(ctx, org, userID, scope, added, removed); err != nil {
			return err
		}
		if len(roles) > 0 {
			if err := seat(ctx, org, userID, actor(ctx)); err != nil {
				return err
			}
		}
		if scope == org.Scope() && (slices.Contains(added, OwnerRole) || slices.Contains(removed, OwnerRole)) {
			if err := ownerChanged(ctx, org, userID, "", slices.Contains(added, OwnerRole)); err != nil {
				return err
			}
		}
		if len(roles) > 0 {
			return nil
		}
		return unseat(ctx, org, userID)
	})
}

// RemoveMember takes the user out of the org: every grant and group in
// it, their seat ([ErrNotMember] without one; [ErrLastOwner] for the
// last owner) and their API tokens limited to its resources ([LimitTo]);
// a member losing their seat any other way loses those tokens too.
// Members leave the same way. Check that the acting user may first:
// rbac.AuthorizeIn(ctx, org.Scope(), orgs.ManageMembers) and
// rbac.AuthorizeRolesOf(ctx, org.Scope(), userID), so only owners remove
// owners; removing another owner is as [Unassign] says.
func RemoveMember(ctx context.Context, org *Org, userID string) error {
	return db.Tx(ctx, func(ctx context.Context) error {
		if err := lock(ctx, org); err != nil {
			return err
		}
		if ok, err := seatIn(db.Query[memberRow](ctx).ForUpdate(), org.ID, userID); err != nil {
			return err
		} else if !ok {
			return ErrNotMember
		}
		if err := keepOwner(ctx, org, userID); err != nil {
			return err
		}
		wasOwner, _, err := isOwner(ctx, org, userID)
		if err != nil {
			return err
		}
		if wasOwner {
			if err := ownerProof(ctx, userID); err != nil {
				return err
			}
		}
		teams, err := TeamsOf(ctx, org, userID)
		if err != nil {
			return err
		}
		if err := rbac.RemoveUserIn(tenantgate.Open(ctx), userID, org.Scope()); err != nil {
			return err
		}
		if wasOwner {
			if err := ownerChanged(ctx, org, userID, "", false); err != nil {
				return err
			}
		}
		if _, err := db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID), colUserID.Eq(userID)).Delete(); err != nil {
			return err
		}
		if err := revokeTokens(ctx, org.Scope(), userID); err != nil {
			return err
		}
		if err := leftTeams(ctx, org, teams, userID); err != nil {
			return err
		}
		return notifyCtx(ctx, org, "member_removed", map[string]any{"user": userID}, MemberRemoved{Org: *org, UserID: userID})
	})
}

// RemoveUser takes the user out of every org, then rbac.RemoveUser: call
// it when deleting a user. Their personal org is deleted with them (and
// purged at the next [RunDue]); an org where they are the only member is
// deleted too, restorable for ORGS_DELETE_GRACE (orgs:restore); the
// transfers they take part in end. It refuses ([ErrLastOwner]) while the
// user is the last owner of an org with other members, which must be
// transferred, given another owner or deleted first.
func RemoveUser(ctx context.Context, userID string) error {
	o, err := from(ctx)
	if err != nil {
		return err
	}
	var ended []endedChange
	var seen []int64 // the orgs a try found with locking reads
	for try := 0; ; try++ {
		ended = nil
		err = db.Tx(ctx, func(ctx context.Context) error {
			return o.removeUser(ctx, userID, &ended, &seen)
		})
		if !errors.Is(err, errOrgsGrew) || try == 4 {
			break
		}
	}
	if err != nil {
		return err
	}
	for _, e := range ended {
		o.noticeStep(ctx, &e.org, &e.change, e.change.Kind+"_canceled")
	}
	return nil
}

// errOrgsGrew is removeUser's: the user got into another org (a
// transfer to them carried out, say) between reading their orgs and
// locking them; RemoveUser tries again, locking those too (a read in the
// caller's transaction may keep seeing its first snapshot).
var errOrgsGrew = errors.New("orgs: the user's orgs changed meanwhile")

// userOrgIDs returns the IDs of the orgs the user is in, or owns as a
// personal org, or is offered or started a change in, sorted.
func userOrgIDs(ctx context.Context, userID string, locking bool) ([]int64, error) {
	members := db.Query[memberRow](ctx).Where(colUserID.Eq(userID))
	changes := db.Query[Change](ctx).Where(db.Or(colTo.Eq(userID), db.Col[string]("started_by").Eq(userID)))
	if locking {
		members, changes = members.ForUpdate(), changes.ForUpdate()
	}
	ids, err := db.Pluck(members, colOrgID)
	if err != nil {
		return nil, err
	}
	more, err := db.Pluck(changes, colOrgID)
	if err != nil {
		return nil, err
	}
	ids = append(ids, more...)
	if p, err := Personal(ctx, userID); err == nil {
		ids = append(ids, p.ID)
	} else if !errors.Is(err, db.ErrNotFound) {
		return nil, err
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func (o *Orgs) removeUser(ctx context.Context, userID string, ended *[]endedChange, seen *[]int64) error {
	{
		ids, err := userOrgIDs(ctx, userID, false)
		if err != nil {
			return err
		}
		ids = append(ids, *seen...)
		slices.Sort(ids)
		ids = slices.Compact(ids)
		var orgs []Org
		for _, id := range ids { // locked one by one, by ID, as every change locks its org first
			org, err := db.Query[Org](ctx).Where(colID.Eq(id)).ForUpdate().First()
			if errors.Is(err, db.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			orgs = append(orgs, org)
		}
		// Now they're locked, again with locking reads: an org the user
		// got into meanwhile means trying again.
		now, err := userOrgIDs(ctx, userID, true)
		if err != nil {
			return err
		}
		for _, id := range now {
			if !slices.Contains(ids, id) {
				*seen = append(*seen, now...)
				return errOrgsGrew
			}
		}
		var stay []Org // the orgs they're in that go on without them
		for i := range orgs {
			org := &orgs[i]
			members, err := db.Pluck(db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID)).ForUpdate(), colUserID)
			if err != nil {
				return err
			}
			member := slices.Contains(members, userID)
			personal := org.PersonalFor != nil && *org.PersonalFor == userID
			alone := member && !slices.ContainsFunc(members, func(m string) bool { return m != userID })
			switch {
			case org.DeletedAt != nil:
				// Deleted already: their grants and seat go, nothing else.
			case personal || alone:
				// Their personal org goes with them, purged at the next
				// run; an org they're alone in, after the grace. Its
				// other members (a personal org can have some) are told,
				// and those of a transfer it had.
				grace := o.cfg.DeleteGrace
				if personal {
					grace = 0
				}
				d, c, err := o.softDelete(ctx, org, "", "", grace)
				if err != nil {
					return err
				}
				if c != nil {
					*ended = append(*ended, endedChange{*org, *c})
				}
				if others := slices.DeleteFunc(slices.Clone(members), func(m string) bool { return m == userID }); len(others) > 0 {
					o.send(ctx, deletedNotice(d), "", "", others) // once the transaction commits
				}
			default:
				if member {
					if err := keepOwner(ctx, org, userID); err != nil {
						return fmt.Errorf("%w (%s)", err, org.Slug)
					}
				}
				c, err := db.Query[Change](ctx).Where(colOrgID.Eq(org.ID)).ForUpdate().First()
				if err == nil && (c.StartedBy == userID || c.To == userID || c.ApprovedBy == userID) {
					if err := o.endChange(ctx, org, &c, "invalid", ""); err != nil {
						return err
					}
					*ended = append(*ended, endedChange{*org, c})
				} else if err != nil && !errors.Is(err, db.ErrNotFound) {
					return err
				}
			}
			if member {
				stay = append(stay, *org)
			}
		}
		left := make([][]Team, len(stay))
		for i := range stay {
			if left[i], err = TeamsOf(ctx, &stay[i], userID); err != nil {
				return err
			}
		}
		if _, err := db.Query[memberRow](ctx).Where(colUserID.Eq(userID)).Delete(); err != nil {
			return err
		}
		for i := range stay {
			if err := revokeTokens(ctx, stay[i].Scope(), userID); err != nil {
				return err
			}
			if err := leftTeams(ctx, &stay[i], left[i], userID); err != nil {
				return err
			}
			if err := notifyCtx(ctx, &stay[i], "member_removed", map[string]any{"user": userID}, MemberRemoved{Org: stay[i], UserID: userID}); err != nil {
				return err
			}
		}
		return rbac.RemoveUser(tenantgate.Open(ctx), userID)
	}
}

// endedChange is a change that ended, to tell about.
type endedChange struct {
	org    Org
	change Change
}

// inOrg returns rbac.ErrInvalidScope unless scope is the org's or a
// chain from it.
func inOrg(org *Org, scope rbac.Scope) error {
	if parts := scope.Parts(); len(parts) == 0 || parts[0] != org.Scope() {
		return fmt.Errorf("%w: %s isn't in org %s (%s)", rbac.ErrInvalidScope, scope.String(), org.Slug, org.Scope().String())
	}
	return nil
}

// lock locks the org's row until the transaction ends, so changes to
// its owners and seats happen one at a time.
func lock(ctx context.Context, org *Org) error {
	_, err := lockLive(ctx, org)
	return err
}

// lockAny locks the org's row, deleted or not.
func lockAny(ctx context.Context, org *Org) error {
	_, err := db.Query[Org](ctx).Where(colID.Eq(org.ID)).ForUpdate().First()
	return err
}

// keepOwner returns ErrLastOwner if userID is the org's only owner. It
// reads the owners with a locking read: what other transactions
// committed, whatever this one read before (MySQL's snapshot), and kept
// until it ends.
func keepOwner(ctx context.Context, org *Org, userID string) error {
	cur, err := db.Query[Org](ctx).Where(colID.Eq(org.ID)).ForUpdate().First() // the lock, and the row as stored
	if err != nil {
		return err
	}
	if cur.PersonalFor != nil && *cur.PersonalFor == userID {
		return fmt.Errorf("%w: its user stays its owner", ErrPersonalOrg)
	}
	owners, err := tenantgate.RoleHolders(ctx, string(org.Scope()), OwnerRole)
	if err != nil {
		return err
	}
	owner, others := false, 0
	for _, u := range owners {
		if u == userID {
			owner = true
		} else {
			others++
		}
	}
	if owner && others == 0 {
		return fmt.Errorf("%w: make another member owner first", ErrLastOwner)
	}
	return nil
}

// seat gives the user a seat in the org if they have none.
func seat(ctx context.Context, org *Org, userID, by string) error {
	if err := lock(ctx, org); err != nil {
		return err
	}
	if ok, err := seatIn(db.Query[memberRow](ctx).ForUpdate(), org.ID, userID); err != nil || ok {
		return err
	}
	if by == userID {
		by = ""
	}
	if err := db.Create(ctx, &memberRow{OrgID: org.ID, UserID: userID, JoinedAt: anetos.Now(ctx), InvitedBy: by}); err != nil {
		return err
	}
	return notifyCtx(ctx, org, "member_added", map[string]any{"user": userID, "by": by}, MemberAdded{Org: *org, UserID: userID, By: by})
}

// unseat takes the user's seat away once they have no grant and no group
// in the org.
func unseat(ctx context.Context, org *Org, userID string) error {
	if err := lock(ctx, org); err != nil {
		return err
	}
	if has, err := tenantgate.HasAccess(ctx, string(org.Scope()), userID); err != nil || has {
		return err
	}
	n, err := db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID), colUserID.Eq(userID)).Delete()
	if err != nil || n == 0 {
		return err
	}
	if err := revokeTokens(ctx, org.Scope(), userID); err != nil {
		return err
	}
	return notifyCtx(ctx, org, "member_removed", map[string]any{"user": userID}, MemberRemoved{Org: *org, UserID: userID})
}

// resourceIn returns db.ErrNotFound if scope is a chain to a resource of
// a model listed with Own that isn't the org's.
func resourceIn(ctx context.Context, org *Org, scope rbac.Scope) error {
	parts := scope.Parts()
	if len(parts) < 2 {
		return nil
	}
	last := parts[len(parts)-1]
	o, err := from(ctx)
	if err != nil {
		return err
	}
	r := o.resourceModel(last.Kind())
	if r == nil {
		return nil
	}
	id, ok := convert(last.ID(), r.keyT)
	if !ok {
		return fmt.Errorf("orgs: %s: %w", last.String(), db.ErrNotFound)
	}
	there, err := rowfilter.RowExists(rowfilter.Unfiltered(ctx), r.table, []rowfilter.Cond{
		{Column: "org_id", Values: []any{org.ID}}, {Column: r.key, Values: []any{id}}})
	if err != nil {
		return err
	}
	if !there {
		return fmt.Errorf("orgs: %s isn't in org %s: %w", last.String(), org.Slug, db.ErrNotFound)
	}
	return nil
}

// RemoveResource takes every role and permission given in scope (a
// resource's chain in the org) away, from every user and team, as
// rbac.RemoveScope does, and the seats of those left with nothing in the
// org, the API tokens limited to it ([LimitTo]) and the invitations to
// it: call it when deleting a resource.
func RemoveResource(ctx context.Context, org *Org, scope rbac.Scope) error {
	if err := inOrg(org, scope); err != nil {
		return err
	}
	if scope == org.Scope() {
		return fmt.Errorf("%w: RemoveResource takes a resource's chain, not the org's scope", rbac.ErrInvalidScope)
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		if err := lock(ctx, org); err != nil {
			return err
		}
		users, err := tenantgate.ScopeUsers(ctx, string(scope))
		if err != nil {
			return err
		}
		roles := make([][]string, len(users))
		for i, u := range users {
			if roles[i], err = userRoles(ctx, u, scope); err != nil {
				return err
			}
		}
		teams, err := rbac.GroupAssignments(ctx, scope)
		if err != nil {
			return err
		}
		if err := rbac.RemoveScope(tenantgate.Open(ctx), scope); err != nil {
			return err
		}
		if err := revokeTokens(ctx, scope); err != nil {
			return err
		}
		if err := removeInvitationsTo(ctx, org, scope); err != nil {
			return err
		}
		for i, u := range users {
			if err := rolesChanged(ctx, org, u, scope, nil, roles[i]); err != nil {
				return err
			}
			if err := unseat(ctx, org, u); err != nil {
				return err
			}
		}
		byTeam := map[int64][]string{}
		var ids []int64
		for _, a := range teams {
			if byTeam[a.GroupID] == nil {
				ids = append(ids, a.GroupID)
			}
			byTeam[a.GroupID] = append(byTeam[a.GroupID], a.Role)
		}
		for _, id := range ids {
			if err := notifyCtx(ctx, org, "roles_changed", map[string]any{"team": id, "scope": string(scope), "removed": byTeam[id]},
				RolesChanged{Org: *org, TeamID: id, Scope: scope, Removed: byTeam[id]}); err != nil {
				return err
			}
		}
		return nil
	})
}

// leftTeams notifies that the user left teams.
func leftTeams(ctx context.Context, org *Org, teams []Team, userID string) error {
	for _, t := range teams {
		if err := notifyCtx(ctx, org, "team_members_changed", map[string]any{"team": t.ID, "removed": []string{userID}},
			TeamMembersChanged{Org: *org, Team: t, Removed: []string{userID}}); err != nil {
			return err
		}
	}
	return nil
}
