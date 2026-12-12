// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"errors"
	"strconv"

	"anetos.dev/anetos"
	"anetos.dev/anetos/audit"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/events"
)

// The events orgs emits, when the app has an event bus (events.New): its
// On listeners run in the change's transaction (StaffEntered has none),
// its queued and async ones after it commits; an On listener's error
// undoes the change. Each is also written to the audit log when the app
// has one (audit.New), as "orgs.<what>" with the org as subject.

// OrgCreated is emitted when an org is created (audit: orgs.created).
type OrgCreated struct {
	// Org is the org, as it is after the change.
	Org Org
	// Personal is true for a user's personal org.
	Personal bool
}

// OrgRenamed is emitted when an org's name changes (orgs.renamed).
type OrgRenamed struct {
	// Org is the org, as it is after the change.
	Org Org
	// From is the name before.
	From string
}

// MemberAdded is emitted when a user gets a seat in an org
// (orgs.member_added).
type MemberAdded struct {
	// Org is the org, as it is after the change.
	Org Org
	// UserID is the user's AuthID.
	UserID string
	// By is who gave them access, "" if unknown.
	By string
}

// MemberRemoved is emitted when a user loses their seat in an org
// (orgs.member_removed).
type MemberRemoved struct {
	// Org is the org, as it is after the change.
	Org Org
	// UserID is the user's AuthID.
	UserID string
}

// RolesChanged is emitted when a user's or a team's roles change in an
// org (orgs.roles_changed): in Scope, the org's or a resource's chain.
type RolesChanged struct {
	// Org is the org, as it is after the change.
	Org Org
	// UserID is the user whose roles changed; "" for a team.
	UserID string
	// TeamID is the team whose roles changed; 0 for a user.
	TeamID int64
	// Scope is where: the org's scope or a resource's chain.
	Scope rbac.Scope
	// Added are the roles given.
	Added []string
	// Removed are the roles taken away.
	Removed []string
}

// TeamCreated is emitted when a team is created (orgs.team_created).
type TeamCreated struct {
	// Org is the org, as it is after the change.
	Org Org
	// Team is the team.
	Team Team
}

// TeamRenamed is emitted when a team's name changes (orgs.team_renamed).
type TeamRenamed struct {
	// Org is the org, as it is after the change.
	Org Org
	// Team is the team.
	Team Team
	// From is the name before.
	From string
}

// TeamDeleted is emitted when a team is deleted (orgs.team_deleted).
type TeamDeleted struct {
	// Org is the org, as it is after the change.
	Org Org
	// Team is the team.
	Team Team
}

// TeamMembersChanged is emitted when users join or leave a team
// (orgs.team_members_changed).
type TeamMembersChanged struct {
	// Org is the org, as it is after the change.
	Org Org
	// Team is the team.
	Team Team
	// Added are the users who joined.
	Added []string
	// Removed are the users who left.
	Removed []string
}

// StaffEntered is emitted when site staff holding [EnterAny] enter an
// org they have no seat in (orgs.staff_entered).
type StaffEntered struct {
	// Org is the org, as it is after the change.
	Org Org
	// UserID is the user's AuthID.
	UserID string
}

// InvitationCreated is emitted when someone is invited into an org, an
// earlier invitation of their address replaced (orgs.invitation_created).
type InvitationCreated struct {
	// Org is the org.
	Org Org
	// Invitation is the invitation (its token isn't in it).
	Invitation Invitation
}

// InvitationAccepted is emitted when an invitation is accepted
// (orgs.invitation_accepted), with the seat and grants it gave.
type InvitationAccepted struct {
	// Org is the org.
	Org Org
	// Invitation is the invitation, now used up.
	Invitation Invitation
	// UserID is the user who accepted it.
	UserID string
}

// InvitationResent is emitted when an invitation gets a new token and
// its email again (orgs.invitation_resent).
type InvitationResent struct {
	// Org is the org.
	Org Org
	// Invitation is the invitation, with its new expiry.
	Invitation Invitation
	// By is who resent it.
	By string
}

// InvitationDeclined is emitted when an invitation is declined
// (orgs.invitation_declined).
type InvitationDeclined struct {
	// Org is the org.
	Org Org
	// Invitation is the invitation, now deleted.
	Invitation Invitation
}

// InvitationRevoked is emitted when an invitation is revoked
// (orgs.invitation_revoked).
type InvitationRevoked struct {
	// Org is the org.
	Org Org
	// Invitation is the invitation, now deleted.
	Invitation Invitation
}

// TransferStarted is emitted when an owner starts a transfer
// (orgs.transfer_started).
type TransferStarted struct {
	// Org is the org.
	Org Org
	// Change is the transfer.
	Change Change
}

// TransferApproved is emitted when another owner approves a transfer
// (orgs.transfer_approved).
type TransferApproved struct {
	// Org is the org.
	Org Org
	// Change is the transfer.
	Change Change
}

// TransferAccepted is emitted when the recipient accepts a transfer
// (orgs.transfer_accepted).
type TransferAccepted struct {
	// Org is the org.
	Org Org
	// Change is the transfer.
	Change Change
}

// TransferConfirmed is emitted when the owner confirms a transfer, which
// happens at Change.DueAt (orgs.transfer_confirmed).
type TransferConfirmed struct {
	// Org is the org.
	Org Org
	// Change is the transfer.
	Change Change
}

// TransferCompleted is emitted when a transfer happens: the recipient is
// the org's only owner (orgs.transfer_completed).
type TransferCompleted struct {
	// Org is the org.
	Org Org
	// Change is the transfer, now done.
	Change Change
}

// DeletionStarted is emitted when an owner starts deleting an org, which
// waits for another owner's approval (orgs.deletion_started).
type DeletionStarted struct {
	// Org is the org.
	Org Org
	// Change is the deletion waiting for approval.
	Change Change
}

// ChangeCanceled is emitted when a transfer or a deletion waiting for
// approval won't happen (orgs.transfer_canceled, orgs.deletion_canceled).
type ChangeCanceled struct {
	// Org is the org.
	Org Org
	// Change is the transfer or deletion.
	Change Change
	// Reason is why: "canceled", "expired", or "invalid" (its owner lost
	// the org, its recipient their address, or BeforeTransfer refused).
	Reason string
	// By is who canceled it, "" if no one did.
	By string
}

// OrgDeleted is emitted when an org is deleted, restorable until
// Org.PurgeAt (orgs.deleted).
type OrgDeleted struct {
	// Org is the org, as deleted.
	Org Org
	// By is the owner who deleted it ("" for one deleted with its user).
	By string
	// ApprovedBy is the owner who approved it, "" if none did.
	ApprovedBy string
}

// OrgRestored is emitted when a deleted org is restored (orgs.restored).
type OrgRestored struct {
	// Org is the org, as restored.
	Org Org
	// By is who restored it.
	By string
}

// OrgPurged is emitted when a deleted org's data is purged, just before
// the org itself goes (orgs.purged).
type OrgPurged struct {
	// Org is the org.
	Org Org
}

// notify writes what happened to the audit log, if the app has one, and
// emits e, if the app has an event bus.
func (o *Orgs) notify(ctx context.Context, org *Org, action string, props map[string]any, e any) error {
	if _, ok := anetos.Lookup[*audit.Trail](o.app); ok {
		if st := stateOf(ctx); st != nil && st.user != "" {
			if _, err := auth.CurrentID(ctx); err != nil {
				ctx = audit.WithActor(ctx, audit.User(st.user)) // orgs.As's user
			}
		}
		if props == nil {
			props = map[string]any{}
		}
		props["slug"] = org.Slug
		if err := audit.Record(ctx, "orgs."+action, audit.Subject{Type: "orgs", ID: strconv.FormatInt(org.ID, 10)}, props); err != nil {
			return err
		}
	}
	if err := events.Emit(ctx, e); err != nil && !errors.Is(err, events.ErrNoBus) {
		return err
	}
	return nil
}

// notifyCtx is notify with the package from ctx.
func notifyCtx(ctx context.Context, org *Org, action string, props map[string]any, e any) error {
	o, err := from(ctx)
	if err != nil {
		return err
	}
	return o.notify(ctx, org, action, props, e)
}
