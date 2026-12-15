// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/internal/rowfilter"
	"anetos.dev/anetos/internal/tenantgate"
)

// StartDeletion deletes the org: an owner of it, typing its slug
// ([ErrSlugMismatch]), in a request where they proved who they are
// (auth.Reauthenticate). When the org has other owners and
// ORGS_CHANGE_APPROVAL is on, it waits for one of them ([ApproveChange]);
// then (or at once) the org is deleted: "not found" to everyone, its
// invitations, pending transfer and limited API tokens gone, its members
// emailed. Its owners may restore it ([Restore]) for ORGS_DELETE_GRACE;
// then [RunDue] purges it: its rows in every org-owned table, its grants,
// teams and members, and the org, whose slug is free again
// ([Orgs.BeforePurge] for the app's files and outside services). The
// audit log stays. A personal org is deleted with its user ([RemoveUser]).
// The returned change is nil when the org was deleted at once.
func StartDeletion(ctx context.Context, org *Org, slug string) (*Change, error) {
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	user, err := stepper(ctx)
	if err != nil {
		return nil, err
	}
	if slug != org.Slug {
		return nil, ErrSlugMismatch
	}
	if org.IsPersonal() {
		return nil, fmt.Errorf("%w: it is deleted with its user", ErrPersonalOrg)
	}
	var c *Change
	var deleted *Org
	err = db.Tx(ctx, func(ctx context.Context) error {
		cur, err := lockLive(ctx, org)
		if err != nil {
			return err
		}
		owner, owners, err := isOwner(ctx, cur, user)
		if err != nil {
			return err
		}
		if !owner {
			return auth.ErrForbidden
		}
		if err := o.ownersSettled(ctx, cur, user, owners); err != nil {
			return err
		}
		if err := o.noPending(ctx, cur); err != nil {
			return err
		}
		if o.cfg.ChangeApproval && len(owners) > 1 {
			c = &Change{OrgID: org.ID, Kind: ChangeDeletion, State: AwaitingApproval, StartedBy: user,
				ExpiresAt: anetos.Now(ctx).Add(o.cfg.ChangeTTL).UTC().Truncate(time.Second)}
			if err := db.Create(ctx, c); err != nil {
				return err
			}
			return o.notify(ctx, cur, "deletion_started", changeProps(c), DeletionStarted{Org: *cur, Change: *c})
		}
		deleted, _, err = o.softDelete(ctx, cur, user, "", o.cfg.DeleteGrace)
		return err
	})
	if err != nil {
		return nil, err
	}
	if c != nil {
		o.noticeStep(ctx, org, c, "deletion_started")
		return c, nil
	}
	o.noticeDeleted(ctx, deleted, user)
	return nil, nil
}

// softDelete deletes the org for grace: "not found" until restored or
// purged. It returns the org as deleted, and the change it ended, if any
// (a pending transfer: its people are told).
func (o *Orgs) softDelete(ctx context.Context, org *Org, by, approvedBy string, grace time.Duration) (*Org, *Change, error) {
	now := anetos.Now(ctx).UTC().Truncate(time.Second)
	purge := now.Add(grace)
	if _, err := db.Query[Org](ctx).Where(colID.Eq(org.ID)).
		Update(colDeletedAt.Set(&now), colDeletedBy.Set(by), colPurgeAt.Set(&purge)); err != nil {
		return nil, nil, err
	}
	if _, err := db.Query[Invitation](ctx).Where(colOrgID.Eq(org.ID)).Delete(); err != nil {
		return nil, nil, err
	}
	var ended *Change
	if c, err := db.Query[Change](ctx).Where(colOrgID.Eq(org.ID)).ForUpdate().First(); err == nil {
		if err := o.endChange(ctx, org, &c, "deleted", by); err != nil {
			return nil, nil, err
		}
		ended = &c
	} else if !errors.Is(err, db.ErrNotFound) {
		return nil, nil, err
	}
	if err := revokeTokens(ctx, org.Scope()); err != nil {
		return nil, nil, err
	}
	d := *org
	d.DeletedAt, d.DeletedBy, d.PurgeAt = &now, by, &purge
	props := map[string]any{"by": by, "purge_at": purge}
	if approvedBy != "" {
		props["approved_by"] = approvedBy
	}
	if err := o.notify(ctx, &d, "deleted", props, OrgDeleted{Org: d, By: by, ApprovedBy: approvedBy}); err != nil {
		return nil, nil, err
	}
	return &d, ended, nil
}

// DeletedOrgs returns the deleted orgs the user owns, which they may
// restore until they are purged ([Restore]).
func DeletedOrgs(ctx context.Context, userID string) ([]Org, error) {
	ids, err := db.Pluck(db.Query[memberRow](ctx).Where(colUserID.Eq(userID)), colOrgID)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	rows, err := db.Query[Org](ctx).Where(colID.In(ids...), colDeletedAt.NotNull()).OrderBy(colName.Asc(), colID.Asc()).Get()
	if err != nil {
		return nil, err
	}
	g, err := rbac.Of(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out []Org
	for _, org := range rows {
		if g.HasRoleIn(org.Scope(), OwnerRole) {
			out = append(out, org)
		}
	}
	return out, nil
}

// findDeleted returns the deleted org with the ID.
func findDeleted(ctx context.Context, id int64) (*Org, error) {
	org, err := db.Query[Org](ctx).Where(colID.Eq(id), colDeletedAt.NotNull()).First()
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// Restore brings a deleted org back before it is purged: one of its
// owners ([DeletedOrgs]), or staff holding [EnterAny] and [Delete] given
// globally (the admin; recorded as a staff entry), within
// ORGS_DELETE_GRACE (db.ErrNotFound for anyone else, once the grace has
// ended, or for a personal org; staff get [ErrNoOwner] for an org with no
// owner left, which orgs:restore --owner restores). Its members, grants
// and teams are as they were; its invitations, pending transfer and
// limited API tokens don't come back. Its owners are emailed.
func Restore(ctx context.Context, org *Org) error {
	o, err := from(ctx)
	if err != nil {
		return err
	}
	if limited(ctx) {
		return auth.ErrTokenScope
	}
	user := actor(ctx)
	if user == "" {
		return auth.ErrUnauthenticated
	}
	return o.restore(ctx, org, user, func(ctx context.Context, cur *Org) error {
		owner, owners, err := isOwner(ctx, cur, user)
		if err != nil || owner {
			return err
		}
		if ok, err := staffMay(ctx, Delete); err != nil {
			return err
		} else if !ok {
			return db.ErrNotFound
		}
		if len(owners) == 0 {
			return ErrNoOwner
		}
		return o.staffEntered(ctx, cur, user)
	})
}

// restore restores the deleted org if allowed, run in the same
// transaction on the org as restored, says so.
func (o *Orgs) restore(ctx context.Context, org *Org, by string, allowed func(context.Context, *Org) error) error {
	var cur *Org
	err := db.Tx(ctx, func(ctx context.Context) error {
		if err := lockAny(ctx, org); err != nil {
			return err
		}
		var err error
		if cur, err = findDeleted(ctx, org.ID); err != nil {
			return err
		}
		// Past its grace it is being purged (BeforePurge may have run);
		// a personal org went with its user.
		if cur.PurgeAt == nil || !anetos.Now(ctx).Before(*cur.PurgeAt) || cur.IsPersonal() {
			return db.ErrNotFound
		}
		// Restored first, so allowed works on a live org (giving an owner,
		// say); its refusal rolls the restore back.
		if _, err := db.Query[Org](ctx).Where(colID.Eq(cur.ID)).
			Update(colDeletedAt.Set(nil), colDeletedBy.Set(""), colPurgeAt.Set(nil)); err != nil {
			return err
		}
		cur.DeletedAt, cur.DeletedBy, cur.PurgeAt = nil, "", nil
		if err := allowed(ctx, cur); err != nil {
			return err
		}
		return o.notify(ctx, cur, "restored", map[string]any{"by": by}, OrgRestored{Org: *cur, By: by})
	})
	if err != nil {
		return err
	}
	org.DeletedAt, org.DeletedBy, org.PurgeAt = nil, "", nil
	o.noticeOrg(ctx, cur, NoticeOrgRestored, by)
	return nil
}

// BeforePurge sets a hook run before a deleted org's data is purged
// ([RunDue]): delete its files, cancel its subscriptions. An error leaves
// the org deleted, to be tried again at the next run. The org is still
// deleted while it runs: functions that need a live org ([RemoveMember],
// [RemoveResource]…) return db.ErrNotFound; the purge removes members
// and resources itself.
func (o *Orgs) BeforePurge(fn func(ctx context.Context, org *Org) error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.beforePurge = fn
}

// purge deletes a deleted org whose grace has ended: its rows in every
// org-owned table (children first, then the rest, resources last), its
// grants, teams, members and changes, and the org.
func (o *Orgs) purge(ctx context.Context, org *Org) (bool, error) {
	due := func(ctx context.Context) (*Org, error) {
		cur, err := findDeleted(ctx, org.ID)
		if errors.Is(err, db.ErrNotFound) {
			return nil, nil // purged meanwhile (Restore refuses once due)
		}
		if err != nil || cur.PurgeAt == nil || anetos.Now(ctx).Before(*cur.PurgeAt) {
			return nil, err
		}
		return cur, nil
	}
	if cur, err := due(ctx); err != nil || cur == nil {
		return false, err
	}
	o.mu.RLock()
	hook := o.beforePurge
	o.mu.RUnlock()
	if hook != nil {
		if err := hook(ctx, org); err != nil {
			return false, fmt.Errorf("orgs: purging %s: Orgs.BeforePurge: %w", org.Slug, err)
		}
	}
	purged := false
	err := db.Tx(ctx, func(ctx context.Context) error {
		if err := lockAny(ctx, org); err != nil {
			return err
		}
		cur, err := due(ctx)
		if err != nil || cur == nil {
			return err
		}
		purged = true
		if err := o.deleteOwnedRows(ctx, cur); err != nil {
			return err
		}
		if err := o.resetAccess(ctx, cur); err != nil {
			return err
		}
		if _, err := db.Query[Change](ctx).Where(colOrgID.Eq(cur.ID)).Delete(); err != nil {
			return err
		}
		if err := o.notify(ctx, cur, "purged", nil, OrgPurged{Org: *cur}); err != nil {
			return err
		}
		_, err = db.Query[Org](ctx).Where(colID.Eq(cur.ID)).Delete()
		return err
	})
	return purged && err == nil, err
}

// deleteOwnedRows deletes the org's rows in every table listed with Own:
// children first, resources last.
func (o *Orgs) deleteOwnedRows(ctx context.Context, org *Org) error {
	o.mu.RLock()
	var children, plain, resources []string
	seen := map[string]bool{}
	for _, m := range o.models {
		if seen[tableKey(m.table)] {
			continue
		}
		seen[tableKey(m.table)] = true
		switch {
		case m.child != "":
			children = append(children, m.table)
		case m.kind != "":
			resources = append(resources, m.table)
		default:
			plain = append(plain, m.table)
		}
	}
	o.mu.RUnlock()
	d, err := db.From(ctx)
	if err != nil {
		return err
	}
	ctx = rowfilter.Unfiltered(ctx)
	// Children first, resources last; a table whose rows others still
	// point at (a foreign key between owned tables) is tried again after
	// them, each try in a savepoint, until a round deletes nothing new.
	var left []string
	for _, group := range [][]string{children, plain, resources} {
		slices.Sort(group)
		left = append(left, group...)
	}
	for len(left) > 0 {
		var again []string
		var last error
		for _, table := range left {
			q := "DELETE FROM " + quoteTable(d.Dialect(), table) + " WHERE " + d.Dialect().QuoteIdent("org_id") + " = ?"
			err := db.Tx(ctx, func(ctx context.Context) error {
				_, err := db.Exec(ctx, q, org.ID)
				return err
			})
			if err != nil {
				err = fmt.Errorf("orgs: purging %s's rows in %s: %w", org.Slug, table, err)
				if !foreignKeyRefused(err) {
					return err // a deadlock, say: the transaction may be gone
				}
				again, last = append(again, table), err
			}
		}
		if len(again) == len(left) {
			return last // no progress: a reference the purge can't undo (to the app's other tables, say)
		}
		left = again
	}
	return nil
}

// quoteTable quotes a table's name, and its schema's.
func quoteTable(d db.Dialect, table string) string {
	parts := strings.Split(table, ".")
	for i, p := range parts {
		parts[i] = d.QuoteIdent(p)
	}
	return strings.Join(parts, ".")
}

// foreignKeyRefused reports whether err is a database refusing a
// statement for a foreign key: Postgres's 23503, MySQL's 1451 and 1452,
// SQLite's "FOREIGN KEY constraint failed".
func foreignKeyRefused(err error) bool {
	var coded interface{ SQLState() string }
	if errors.As(err, &coded) {
		return coded.SQLState() == "23503"
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "foreign key constraint") || strings.Contains(msg, "error 1451") || strings.Contains(msg, "error 1452")
}

// removeTenant takes every grant and team of the org away.
func removeTenant(ctx context.Context, org *Org) error {
	return rbac.RemoveTenant(tenantgate.Open(ctx), org.Scope())
}
