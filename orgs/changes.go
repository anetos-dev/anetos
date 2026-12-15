// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/internal/tenantgate"
)

// The kinds of [Change].
const (
	// ChangeTransfer is an ownership transfer ([StartTransfer]).
	ChangeTransfer = "transfer"
	// ChangeDeletion is a deletion waiting for another owner's approval
	// ([StartDeletion]).
	ChangeDeletion = "deletion"
)

// The states of a [Change], in order.
const (
	// AwaitingApproval: another owner approves ([ApproveChange]).
	AwaitingApproval = "awaiting_approval"
	// AwaitingAcceptance: the recipient accepts the transfer
	// ([AcceptTransfer]).
	AwaitingAcceptance = "awaiting_acceptance"
	// AwaitingConfirmation: the owner who started the transfer confirms
	// it ([ConfirmTransfer]).
	AwaitingConfirmation = "awaiting_confirmation"
	// Waiting: the transfer happens at DueAt ([RunDue]), unless canceled.
	Waiting = "waiting"
)

// Change is an org's pending transfer or deletion: an org has one at
// most. Every step is the acting user's, proven again in the step's own
// request (auth.Reauthenticate), audited and emailed ([Notice]).
type Change struct {
	// ID is the change's primary key.
	ID int64 `db:"id,pk" json:"id"`
	// OrgID is the org's ID.
	OrgID int64 `db:"org_id" json:"org_id"`
	// Kind is [ChangeTransfer] or [ChangeDeletion].
	Kind string `db:"kind" json:"kind"`
	// State is the step it waits for: [AwaitingApproval],
	// [AwaitingAcceptance], [AwaitingConfirmation] or [Waiting].
	State string `db:"state" json:"state"`
	// StartedBy is the owner who started it.
	StartedBy string `db:"started_by" json:"started_by"`
	// To is a transfer's recipient; "" for a deletion.
	To string `db:"to_user" json:"to,omitempty"`
	// ApprovedBy is the owner who approved it, "" if none did (or none
	// needed to).
	ApprovedBy string `db:"approved_by" json:"approved_by,omitempty"`
	// DueAt is when a confirmed transfer happens (ORGS_TRANSFER_WAIT).
	DueAt *time.Time `db:"due_at" json:"due_at,omitempty"`
	// ExpiresAt is when it lapses if not carried through
	// (ORGS_CHANGE_TTL); a confirmed transfer doesn't.
	ExpiresAt time.Time `db:"expires_at" json:"expires_at"`
	db.Timestamps
}

// TableName returns the changes' table.
func (Change) TableName() string { return "org_changes" }

var (
	colKind  = db.Col[string]("kind")
	colState = db.Col[string]("state")
	colTo    = db.Col[string]("to_user")
	colDueAt = db.Col[*time.Time]("due_at")
)

// stepper returns the acting user for a step of a change: the request's
// user, who proved who they are in this request (auth.Reauthenticate),
// not with an API token limited to a resource.
func stepper(ctx context.Context) (string, error) {
	if limited(ctx) {
		return "", auth.ErrTokenScope
	}
	if st := stateOf(ctx); st != nil && st.user != "" {
		return "", auth.ErrNotReauthenticated // orgs.As: no one proved anything
	}
	id, err := auth.CurrentID(ctx)
	if err != nil {
		return "", err
	}
	if !auth.Reauthenticated(ctx) {
		return "", auth.ErrNotReauthenticated
	}
	return id, nil
}

// proven reports whether the request's user proved who they are in it
// (auth.Reauthenticated), and acts as themselves: never through [As].
func proven(ctx context.Context) bool {
	if st := stateOf(ctx); st != nil && st.user != "" {
		return false
	}
	return auth.Reauthenticated(ctx)
}

// isOwner reports whether the user is an owner of the org, with a
// locking read.
func isOwner(ctx context.Context, org *Org, userID string) (bool, []string, error) {
	owners, err := tenantgate.RoleHolders(ctx, string(org.Scope()), OwnerRole)
	if err != nil {
		return false, nil, err
	}
	return slices.Contains(owners, userID), owners, nil
}

// pendingChange returns the org's change, locked; ErrNoChange if none,
// or if it has expired.
func pendingChange(ctx context.Context, org *Org) (*Change, error) {
	c, err := db.Query[Change](ctx).Where(colOrgID.Eq(org.ID)).ForUpdate().First()
	if errors.Is(err, db.ErrNotFound) || err == nil && c.State != Waiting && !anetos.Now(ctx).Before(c.ExpiresAt) {
		return nil, ErrNoChange
	}
	return &c, err
}

// PendingChange returns the org's pending transfer or deletion,
// [ErrNoChange] if it has none. Check that the user may see it first.
func PendingChange(ctx context.Context, org *Org) (*Change, error) {
	c, err := db.Query[Change](ctx).Where(colOrgID.Eq(org.ID)).First()
	if errors.Is(err, db.ErrNotFound) || err == nil && c.State != Waiting && !anetos.Now(ctx).Before(c.ExpiresAt) {
		return nil, ErrNoChange
	}
	return &c, err
}

// TransfersFor returns the transfers offered to the user that wait for
// their acceptance, with their orgs, newest first.
func TransfersFor(ctx context.Context, userID string) ([]Offer, error) {
	rows, err := db.Query[Change](ctx).Where(colKind.Eq(ChangeTransfer), colTo.Eq(userID), colState.Eq(AwaitingAcceptance),
		db.Col[time.Time]("expires_at").Gt(anetos.Now(ctx).UTC())).OrderBy(colID.Desc()).Get()
	if err != nil {
		return nil, err
	}
	var out []Offer
	for _, c := range rows {
		if c.To != userID {
			continue // a database comparing without case
		}
		org, err := FindByID(ctx, c.OrgID)
		if errors.Is(err, db.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, Offer{Change: c, Org: *org})
	}
	return out, nil
}

// Offer is a transfer offered to a user, with its org.
type Offer struct {
	// Change is the transfer.
	Change Change
	// Org is the org offered.
	Org Org
}

// BeforeTransfer sets a hook run when a transfer starts and again before
// it happens: an error refuses it (an app that bills orgs may refuse a
// recipient without a payment method, say). from is the owner who
// started it, to the recipient.
func (o *Orgs) BeforeTransfer(fn func(ctx context.Context, org *Org, from, to string) error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.beforeTransfer = fn
}

func (o *Orgs) checkTransfer(ctx context.Context, org *Org, from, to string) error {
	o.mu.RLock()
	fn := o.beforeTransfer
	o.mu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn(ctx, org, from, to)
}

// StartTransfer starts the transfer of the org to the user with toUserID:
// an owner of the org starts it, typing the org's slug ([ErrSlugMismatch]),
// in a request where they proved who they are (auth.Reauthenticate). Then,
// when the org has other owners and ORGS_CHANGE_APPROVAL is on, one of
// them approves ([ApproveChange]); the recipient, who needs a verified
// email address, accepts ([AcceptTransfer]); the owner confirms
// ([ConfirmTransfer]); and after ORGS_TRANSFER_WAIT, [RunDue] carries it
// out: every grant, team, member, invitation and limited API token of the
// org goes, and the recipient is its only owner. The org's data stays.
// Until then, [CancelChange]; unless confirmed, it lapses after
// ORGS_CHANGE_TTL. A personal org isn't transferred ([ErrPersonalOrg]);
// [Orgs.BeforeTransfer] may refuse.
func StartTransfer(ctx context.Context, org *Org, toUserID, slug string) (*Change, error) {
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
		return nil, fmt.Errorf("%w: a personal org isn't transferred", ErrPersonalOrg)
	}
	if toUserID == "" || toUserID == user || len(toUserID) > 100 {
		return nil, fmt.Errorf("%w: transfer the org to another user", ErrNoChange)
	}
	var c *Change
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
		// Only then the recipient and the hook: no one else learns
		// whose address is verified, or runs the app's hook.
		if err := o.verified(ctx, toUserID); err != nil {
			if errors.Is(err, ErrEmailNotVerified) {
				return fmt.Errorf("%w: the recipient needs a verified email address", ErrEmailNotVerified)
			}
			return err
		}
		if err := o.ownersSettled(ctx, cur, user, owners); err != nil {
			return err
		}
		if err := o.checkTransfer(ctx, cur, user, toUserID); err != nil {
			return err
		}
		if err := o.noPending(ctx, cur); err != nil {
			return err
		}
		c = &Change{OrgID: org.ID, Kind: ChangeTransfer, State: AwaitingAcceptance, StartedBy: user, To: toUserID,
			ExpiresAt: anetos.Now(ctx).Add(o.cfg.ChangeTTL).UTC().Truncate(time.Second)}
		if o.cfg.ChangeApproval && len(owners) > 1 {
			c.State = AwaitingApproval
		}
		if err := db.Create(ctx, c); err != nil {
			return err
		}
		return o.notify(ctx, cur, "transfer_started", changeProps(c), TransferStarted{Org: *cur, Change: *c})
	})
	if err != nil {
		return nil, err
	}
	o.noticeStep(ctx, org, c, "transfer_started")
	return c, nil
}

// lockLive locks the org's row and returns it as stored; db.ErrNotFound
// for a deleted org.
func lockLive(ctx context.Context, org *Org) (*Org, error) {
	cur, err := db.Query[Org](ctx).Where(colID.Eq(org.ID)).ForUpdate().First()
	if err != nil {
		return nil, err
	}
	if cur.DeletedAt != nil {
		return nil, db.ErrNotFound
	}
	return &cur, nil
}

// ownersSettled returns ErrOwnersChanged, when changes need approval,
// within ORGS_CHANGE_TTL of an owner's role being taken away by someone
// else, or for a starter who is an owner of less than that among others:
// neither can bypass the approval (D482).
func (o *Orgs) ownersSettled(ctx context.Context, org *Org, starter string, owners []string) error {
	if !o.cfg.ChangeApproval {
		return nil // no approval to bypass
	}
	if len(owners) > 1 {
		if err := o.settledOwner(ctx, org, starter); err != nil {
			return err
		}
	}
	if org.OwnerRemovedAt == nil {
		return nil
	}
	if until := org.OwnerRemovedAt.Add(o.cfg.ChangeTTL); anetos.Now(ctx).Before(until) {
		return fmt.Errorf("%w: an owner was removed on %s; a transfer or a deletion can start from %s",
			ErrOwnersChanged, org.OwnerRemovedAt.UTC().Format(time.RFC3339), until.UTC().Format(time.RFC3339))
	}
	return nil
}

// settledOwner returns ErrOwnersChanged for an owner of less than
// ORGS_CHANGE_TTL, who can't start or approve a change (D482).
func (o *Orgs) settledOwner(ctx context.Context, org *Org, user string) error {
	rows, err := db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID), colUserID.Eq(user)).Get()
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.UserID != user || r.OwnerSince == nil {
			continue
		}
		if until := r.OwnerSince.Add(o.cfg.ChangeTTL); anetos.Now(ctx).Before(until) {
			return fmt.Errorf("%w: an owner since %s can start or approve a transfer or a deletion from %s",
				ErrOwnersChanged, r.OwnerSince.UTC().Format(time.RFC3339), until.UTC().Format(time.RFC3339))
		}
	}
	return nil
}

// noPending returns ErrChangePending if the org has a change pending; an
// expired one is ended (audited).
func (o *Orgs) noPending(ctx context.Context, org *Org) error {
	c, err := db.Query[Change](ctx).Where(colOrgID.Eq(org.ID)).ForUpdate().First()
	if errors.Is(err, db.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if c.State != Waiting && !anetos.Now(ctx).Before(c.ExpiresAt) {
		if err := o.endChange(ctx, org, &c, "expired", ""); err != nil {
			return err
		}
		o.noticeStep(ctx, org, &c, c.Kind+"_canceled") // sent once the caller's transaction commits
		return nil
	}
	return ErrChangePending
}

func changeProps(c *Change) map[string]any {
	p := map[string]any{"change": c.ID, "kind": c.Kind, "state": c.State, "started_by": c.StartedBy}
	if c.To != "" {
		p["to"] = c.To
	}
	if c.ApprovedBy != "" {
		p["approved_by"] = c.ApprovedBy
	}
	return p
}

// ApproveChange approves the org's transfer or deletion waiting for
// another owner: an owner other than the one who started it, in a request
// where they proved who they are. A transfer then waits for its
// recipient; a deletion happens ([StartDeletion]).
func ApproveChange(ctx context.Context, org *Org) (*Change, error) {
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	user, err := stepper(ctx)
	if err != nil {
		return nil, err
	}
	var c *Change
	var deleted *Org
	err = db.Tx(ctx, func(ctx context.Context) error {
		cur, err := lockLive(ctx, org)
		if err != nil {
			return err
		}
		// Owners only, before anything about the change shows.
		owner, owners, err := isOwner(ctx, cur, user)
		if err != nil {
			return err
		}
		if !owner {
			return auth.ErrForbidden
		}
		if c, err = pendingChange(ctx, cur); err != nil {
			return err
		}
		if c.State != AwaitingApproval {
			return ErrNoChange
		}
		if user == c.StartedBy {
			return auth.ErrForbidden
		}
		if !slices.Contains(owners, c.StartedBy) {
			return fmt.Errorf("%w: its owner no longer owns the org", ErrNoChange)
		}
		// Both settled: a starter who left the owners and came back
		// is new again (D482).
		if err := o.settledOwner(ctx, cur, user); err != nil {
			return err
		}
		if err := o.settledOwner(ctx, cur, c.StartedBy); err != nil {
			return err
		}
		c.ApprovedBy = user
		if c.Kind == ChangeDeletion {
			if _, err := db.Query[Change](ctx).Where(colID.Eq(c.ID)).Delete(); err != nil {
				return err
			}
			deleted, _, err = o.softDelete(ctx, cur, c.StartedBy, user, o.cfg.DeleteGrace)
			return err
		}
		c.State = AwaitingAcceptance
		if _, err := db.Query[Change](ctx).Where(colID.Eq(c.ID)).
			Update(colState.Set(c.State), db.Col[string]("approved_by").Set(user)); err != nil {
			return err
		}
		return o.notify(ctx, cur, "transfer_approved", changeProps(c), TransferApproved{Org: *cur, Change: *c})
	})
	if err != nil {
		return nil, err
	}
	if deleted != nil {
		o.noticeDeleted(ctx, deleted, c.StartedBy)
		return c, nil
	}
	o.noticeStep(ctx, org, c, "transfer_approved")
	return c, nil
}

// AcceptTransfer accepts the transfer of the org offered to the acting
// user, in a request where they proved who they are; they need a verified
// email address. The owner who started it then confirms it.
func AcceptTransfer(ctx context.Context, org *Org) (*Change, error) {
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	user, err := stepper(ctx)
	if err != nil {
		return nil, err
	}
	if err := o.verified(ctx, user); err != nil {
		return nil, err
	}
	return o.step(ctx, org, AwaitingAcceptance, func(c *Change) error {
		if c.Kind != ChangeTransfer || c.To != user {
			return ErrNoChange // not offered to them: as if there were none
		}
		return nil
	}, func(c *Change) {
		c.State = AwaitingConfirmation
	}, "transfer_accepted", func(org Org, c Change) any { return TransferAccepted{Org: org, Change: c} })
}

// ConfirmTransfer confirms the org's accepted transfer: the owner who
// started it, still an owner, in a request where they proved who they
// are. It then happens after ORGS_TRANSFER_WAIT ([RunDue]), unless
// canceled meanwhile.
func ConfirmTransfer(ctx context.Context, org *Org) (*Change, error) {
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	user, err := stepper(ctx)
	if err != nil {
		return nil, err
	}
	return o.step(ctx, org, AwaitingConfirmation, func(c *Change) error {
		if c.Kind != ChangeTransfer || c.StartedBy != user {
			return auth.ErrForbidden
		}
		return nil
	}, func(c *Change) {
		due := anetos.Now(ctx).Add(o.cfg.TransferWait).UTC().Truncate(time.Second)
		c.State, c.DueAt = Waiting, &due
	}, "transfer_confirmed", func(org Org, c Change) any { return TransferConfirmed{Org: org, Change: c} })
}

// step moves the org's change from state on, as change does, in a
// transaction with the org locked, once may allows the acting user
// (checked before the state, which it doesn't reveal); the starter must
// still be an owner.
func (o *Orgs) step(ctx context.Context, org *Org, state string, may func(c *Change) error, change func(c *Change), action string, event func(Org, Change) any) (*Change, error) {
	var c *Change
	var cur *Org
	err := db.Tx(ctx, func(ctx context.Context) error {
		var err error
		if cur, err = lockLive(ctx, org); err != nil {
			return err
		}
		if c, err = pendingChange(ctx, cur); err != nil {
			return err
		}
		if err := may(c); err != nil {
			return err
		}
		if c.State != state {
			return ErrNoChange
		}
		change(c)
		if owner, _, err := isOwner(ctx, cur, c.StartedBy); err != nil {
			return err
		} else if !owner {
			return fmt.Errorf("%w: its owner no longer owns the org", ErrNoChange)
		}
		if _, err := db.Query[Change](ctx).Where(colID.Eq(c.ID)).Update(colState.Set(c.State), colDueAt.Set(c.DueAt)); err != nil {
			return err
		}
		return o.notify(ctx, cur, action, changeProps(c), event(*cur, *c))
	})
	if err != nil {
		return nil, err
	}
	o.noticeStep(ctx, cur, c, action)
	return c, nil
}

// CancelChange cancels the org's pending transfer or deletion: whoever
// started it, a transfer's recipient, any owner, or staff holding
// [EnterAny] and the change's permission ([Transfer] or [Delete]) given
// globally (the admin; recorded as a staff entry), until it happens. It needs no proof of who they
// are: canceling only undoes. The owners are emailed.
func CancelChange(ctx context.Context, org *Org) error {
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
	var c *Change
	var cur *Org
	err = db.Tx(ctx, func(ctx context.Context) error {
		if cur, err = lockLive(ctx, org); err != nil {
			return err
		}
		if c, err = pendingChange(ctx, cur); err != nil {
			return err
		}
		owner, _, err := isOwner(ctx, cur, user)
		if err != nil {
			return err
		}
		if !owner && user != c.StartedBy && user != c.To {
			p := Delete
			if c.Kind == ChangeTransfer {
				p = Transfer
			}
			if ok, err := staffMay(ctx, p); err != nil {
				return err
			} else if !ok {
				return ErrNoChange
			}
			if err := o.staffEntered(ctx, cur, user); err != nil {
				return err
			}
		}
		return o.endChange(ctx, cur, c, "canceled", user)
	})
	if err != nil {
		return err
	}
	o.noticeStep(ctx, cur, c, c.Kind+"_canceled")
	return nil
}

// staffMay reports whether the acting user ([As]'s, or the request's) is
// site staff allowed p in every org: [EnterAny] and p given globally.
func staffMay(ctx context.Context, p rbac.Permission) (bool, error) {
	_, g, err := actorGrants(ctx)
	if err != nil {
		return false, err
	}
	return g.Can(EnterAny) && g.Can(p), nil
}

// endChange deletes a change that won't happen, as reason says
// (canceled, expired, invalid).
func (o *Orgs) endChange(ctx context.Context, org *Org, c *Change, reason, by string) error {
	if _, err := db.Query[Change](ctx).Where(colID.Eq(c.ID)).Delete(); err != nil {
		return err
	}
	p := changeProps(c)
	p["reason"], p["by"] = reason, by
	return o.notify(ctx, org, c.Kind+"_canceled", p, ChangeCanceled{Org: *org, Change: *c, Reason: reason, By: by})
}

// completeTransfer carries out a due transfer: every grant, team,
// member, invitation and limited token of the org goes, and the
// recipient is its only owner. A transfer that no longer holds (its owner
// lost the org, the recipient their address, the hook refuses) is
// canceled.
func (o *Orgs) completeTransfer(ctx context.Context, c Change) (done, ended bool, err error) {
	org, err := FindByID(ctx, c.OrgID)
	if errors.Is(err, db.ErrNotFound) {
		return false, false, nil // deleted meanwhile: its change went with it
	}
	if err != nil {
		return false, false, err
	}
	var before []string // the owners and admins, to tell
	err = db.Tx(ctx, func(ctx context.Context) error {
		cur, err := lockLive(ctx, org)
		if err != nil {
			return err
		}
		ch, err := pendingChange(ctx, cur)
		if errors.Is(err, ErrNoChange) {
			return nil // canceled, or carried out, meanwhile
		}
		if err != nil || ch.ID != c.ID || ch.State != Waiting || ch.DueAt == nil || anetos.Now(ctx).Before(*ch.DueAt) {
			return err // not due, or not this one any more
		}
		owner, owners, err := isOwner(ctx, cur, ch.StartedBy)
		if err != nil {
			return err
		}
		invalid := !owner
		if !invalid {
			// Only a recipient without a verified address ends it; other
			// errors (the contacts' database down) are tried again.
			if verr := o.verified(ctx, ch.To); errors.Is(verr, ErrEmailNotVerified) {
				invalid = true
			} else if verr != nil {
				return verr
			} else if herr := o.checkTransfer(ctx, cur, ch.StartedBy, ch.To); herr != nil {
				invalid = true
			}
		}
		if invalid {
			ended = true
			return o.endChange(ctx, cur, ch, "invalid", "")
		}
		admins, err := tenantgate.RoleHolders(ctx, string(cur.Scope()), AdminRole)
		if err != nil {
			return err
		}
		before = append(slices.Clone(owners), admins...)
		if err := o.resetAccess(ctx, cur); err != nil {
			return err
		}
		if _, err := db.Query[Change](ctx).Where(colID.Eq(ch.ID)).Delete(); err != nil {
			return err
		}
		if err := assign(ctx, cur, ch.To, cur.Scope(), []string{OwnerRole}, ch.StartedBy); err != nil {
			return err
		}
		done = true
		return o.notify(ctx, cur, "transfer_completed", changeProps(ch), TransferCompleted{Org: *cur, Change: *ch})
	})
	switch {
	case err != nil:
		return false, false, err
	case done:
		o.notice(ctx, org, &c, NoticeTransferCompleted, append(before, c.To))
	case ended:
		o.noticeStep(ctx, org, &c, NoticeTransferCanceled)
	}
	return done, ended, nil
}

// resetAccess takes every grant, team, seat, invitation and limited API
// token of the org away.
func (o *Orgs) resetAccess(ctx context.Context, org *Org) error {
	if err := removeTenant(ctx, org); err != nil {
		return err
	}
	if _, err := db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID)).Delete(); err != nil {
		return err
	}
	if _, err := db.Query[Invitation](ctx).Where(colOrgID.Eq(org.ID)).Delete(); err != nil {
		return err
	}
	return revokeTokens(ctx, org.Scope())
}
