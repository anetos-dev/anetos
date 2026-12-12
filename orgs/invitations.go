// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/mail"
	"slices"
	"strings"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/internal/tenantgate"
)

// Invitation is an invitation into an org, pending until it is accepted,
// declined, revoked or expires ([Invite]). Its token is stored here only
// as a hash; the email's link carries it, and so does a queued email's
// job until it is sent (and a failed job's record).
type Invitation struct {
	// ID is the invitation's primary key.
	ID int64 `db:"id,pk" json:"id"`
	// OrgID is the ID of the org it invites into.
	OrgID int64 `db:"org_id" json:"org_id"`
	// Email is the address invited, as given.
	Email string `db:"email" json:"email"`
	// EmailKey is the address in lowercase, compared at acceptance.
	EmailKey string `db:"email_key" json:"-"`
	// Scope is where Roles are given: the org's scope or a resource's
	// chain in it; "" for a team.
	Scope string `db:"scope" json:"scope,omitempty"`
	// Roles are the roles the invitation gives in Scope; none for a team.
	Roles []string `db:"roles,json" json:"roles,omitempty"`
	// TeamID is the team the invitation adds to; nil for roles.
	TeamID *int64 `db:"team_id" json:"team_id,omitempty"`
	// InvitedBy is the inviter's AuthID.
	InvitedBy string `db:"invited_by" json:"invited_by"`
	// Hash is the SHA-256 of the token, in hex.
	Hash string `db:"token_hash" json:"-"`
	// ExpiresAt is when the invitation stops working (ORGS_INVITE_TTL).
	ExpiresAt time.Time `db:"expires_at" json:"expires_at"`
	db.Timestamps
}

// TableName returns the invitations' table.
func (Invitation) TableName() string { return "org_invitations" }

// Target returns what the invitation gives.
func (inv *Invitation) Target() Target {
	if inv.TeamID != nil {
		return Target{TeamID: *inv.TeamID}
	}
	return Target{Scope: rbac.Scope(inv.Scope), Roles: slices.Clone(inv.Roles)}
}

// Target is what an invitation gives: roles in a scope (the org's, or a
// resource's chain in it), or a seat in a team. One of the two.
//
//	orgs.Target{Scope: org.Scope(), Roles: []string{orgs.AdminRole}}
//	orgs.Target{Scope: rbac.ChainOf(org.Scope(), project.Scope()), Roles: []string{"editor"}}
//	orgs.Target{TeamID: team.ID}
type Target struct {
	// Scope is where Roles are given.
	Scope rbac.Scope
	// Roles are the roles given in Scope.
	Roles []string
	// TeamID is the team joined.
	TeamID int64
}

// Contact is how the app reaches a user: their name and email address,
// and whether the address is verified ([Orgs.SetContacts]).
type Contact struct {
	// Name is the user's name for people; "" if none.
	Name string
	// Email is the user's email address; "" if none.
	Email string
	// Verified reports whether the user proved they own Email.
	Verified bool
}

// Contacts returns a user's contact; for a user that doesn't exist, the
// zero Contact or an error wrapping db.ErrNotFound or
// auth.ErrUserNotFound.
type Contacts func(ctx context.Context, userID string) (Contact, error)

// SetContacts gives the package the users' email addresses, which auth
// doesn't know: invitations need it ([Invite]), and once it is set,
// creating an org ([Create]) and inviting need a verified address.
//
//	o.SetContacts(func(ctx context.Context, id string) (orgs.Contact, error) {
//		u, err := db.Find[models.User](ctx, id)
//		if err != nil {
//			return orgs.Contact{}, err
//		}
//		return orgs.Contact{Name: u.Name, Email: u.Email, Verified: u.EmailVerifiedAt != nil}, nil
//	})
func (o *Orgs) SetContacts(fn Contacts) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.contacts = fn
}

// contact returns the user's contact, and whether the app gives contacts.
func (o *Orgs) contact(ctx context.Context, userID string) (Contact, bool, error) {
	o.mu.RLock()
	fn := o.contacts
	o.mu.RUnlock()
	if fn == nil {
		return Contact{}, false, nil
	}
	c, err := fn(ctx, userID)
	if errors.Is(err, db.ErrNotFound) || errors.Is(err, auth.ErrUserNotFound) {
		return Contact{}, true, nil
	}
	return c, true, err
}

// errNoContacts is returned by the invitation functions without
// SetContacts: the app's bug.
var errNoContacts = appBug{errors.New("orgs: invitations need the users' email addresses: call Orgs.SetContacts at setup")}

// emailKey returns an address as invitations compare it: ASCII letters
// in lowercase, every other character as it is. Unicode case folding
// would match other addresses (strings.ToLower makes "İ" an ASCII "i",
// and the Kelvin sign a "k").
func emailKey(email string) string {
	b := []byte(strings.TrimSpace(email))
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// checkEmail returns the address trimmed, or ErrInvalidEmail.
func checkEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || len(email) > 254 || !strings.Contains(email, "@") {
		return "", fmt.Errorf("%w: %q", ErrInvalidEmail, email)
	}
	return email, nil
}

func newInviteToken() (plain, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	plain = base64.RawURLEncoding.EncodeToString(b)
	return plain, hashInviteToken(plain)
}

func hashInviteToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

var (
	colEmailKey  = db.Col[string]("email_key")
	colTokenHash = db.Col[string]("token_hash")
	colExpiresAt = db.Col[time.Time]("expires_at")
	colScope     = db.Col[string]("scope")
)

// actorGrants returns the acting user ([As]'s, or the request's) and
// their grants, with a limited token's limits.
func actorGrants(ctx context.Context) (string, *rbac.Grants, error) {
	if st := stateOf(ctx); st != nil && st.user != "" {
		g, err := rbac.Of(ctx, st.user)
		if err == nil && st.limit != "" {
			g = g.LimitTo(rbac.Scope(st.limit))
		}
		return st.user, g, err
	}
	id, err := auth.CurrentID(ctx)
	if err != nil {
		return "", nil, err
	}
	g, err := rbac.Current(ctx)
	return id, g, err
}

// checkTarget returns the target's error, if any: one of roles and a
// team, in the org.
func checkTarget(ctx context.Context, org *Org, t Target) error {
	switch {
	case t.TeamID != 0 && (len(t.Roles) > 0 || t.Scope != ""):
		return fmt.Errorf("%w: an invitation gives roles or a team, not both", rbac.ErrInvalidScope)
	case t.TeamID != 0:
		_, err := FindTeam(ctx, org, t.TeamID)
		return err
	case len(t.Roles) == 0:
		return fmt.Errorf("%w: an invitation gives roles or a team", rbac.ErrInvalidScope)
	}
	if err := inOrg(org, t.Scope); err != nil {
		return err
	}
	return resourceIn(ctx, org, t.Scope)
}

// invitePlace returns where InviteMembers is needed for a target: its
// scope, the org's for a team.
func invitePlace(org *Org, t Target) rbac.Scope {
	if t.TeamID != 0 {
		return org.Scope()
	}
	return t.Scope
}

// mayInvite returns nil if g may invite into the org with the target:
// they hold InviteMembers where it applies (the org, for a team), and
// could give it themselves.
func mayInvite(ctx context.Context, g *rbac.Grants, org *Org, t Target) error {
	if !g.CanIn(invitePlace(org, t), InviteMembers) {
		return auth.ErrForbidden
	}
	if t.TeamID != 0 {
		return g.AuthorizeGroup(ctx, t.TeamID)
	}
	for _, r := range t.Roles {
		if err := g.AuthorizeRole(ctx, t.Scope, r); err != nil {
			return err
		}
	}
	return nil
}

// Invite invites email into the org with target, and sends the
// invitation's email ([InvitationMail]): the acting user (the request's,
// or [As]'s) must hold [InviteMembers] where the target is (the org, for
// a team), be allowed to give it (rbac.Grants.AuthorizeRole,
// AuthorizeGroup), and have a verified email address ([ErrEmailNotVerified];
// it needs [Orgs.SetContacts]). An earlier pending invitation of the
// address into the org is replaced. The email goes once the invitation is
// stored: if it fails, Invite returns the invitation with the error, and
// [ResendInvitation] tries again; called in a transaction, it goes once
// that commits. Not with an API token limited to a resource
// (auth.ErrTokenScope). Inviting an owner takes the acting user's proof
// in the request (auth.Reauthenticate), as [Assign] does.
//
// An invitation is for someone not yet in the org: add members to teams
// and resources directly ([Assign], [AddToTeam]). Package orgs can't tell
// a member by their address; a member who accepts gets what it gives.
//
//	inv, err := orgs.Invite(c, org, "ada@example.com", orgs.Target{Scope: org.Scope(), Roles: []string{"member"}})
func Invite(ctx context.Context, org *Org, email string, target Target) (*Invitation, error) {
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	inv, plain, err := o.invite(ctx, org, email, target)
	if err != nil {
		return nil, err
	}
	return inv, o.sendInvitation(ctx, org, inv, plain)
}

func (o *Orgs) invite(ctx context.Context, org *Org, email string, target Target) (*Invitation, string, error) {
	if limited(ctx) {
		return nil, "", auth.ErrTokenScope
	}
	email, err := checkEmail(email)
	if err != nil {
		return nil, "", err
	}
	if err := checkTarget(ctx, org, target); err != nil {
		return nil, "", err
	}
	inviter, g, err := actorGrants(ctx)
	if err != nil {
		return nil, "", err
	}
	if err := o.verified(ctx, inviter); err != nil {
		return nil, "", err
	}
	if err := mayInvite(ctx, g, org, target); err != nil {
		return nil, "", err
	}
	if target.Scope == org.Scope() && slices.Contains(target.Roles, OwnerRole) && !proven(ctx) {
		// Making an owner takes proof, as Assign does (D482).
		return nil, "", fmt.Errorf("%w: inviting an owner", auth.ErrNotReauthenticated)
	}
	plain, hash := newInviteToken()
	inv := &Invitation{OrgID: org.ID, Email: email, EmailKey: emailKey(email), InvitedBy: inviter, Hash: hash,
		ExpiresAt: anetos.Now(ctx).Add(o.cfg.InviteTTL).UTC().Truncate(time.Second), Roles: []string{}}
	if target.TeamID != 0 {
		id := target.TeamID
		inv.TeamID = &id
	} else {
		inv.Scope, inv.Roles = string(target.Scope), slices.Compact(slices.Sorted(slices.Values(target.Roles)))
	}
	err = db.Tx(ctx, func(ctx context.Context) error {
		if _, err := lockLive(ctx, org); err != nil {
			return err
		}
		old, err := db.Query[Invitation](ctx).Where(colOrgID.Eq(org.ID), colEmailKey.Eq(inv.EmailKey)).ForUpdate().Get()
		if err != nil {
			return err
		}
		var n int64
		for _, p := range old {
			if p.EmailKey != inv.EmailKey {
				continue // a database comparing without case or accents
			}
			// Replacing is revoking: the inviter needs the right over it.
			if !g.CanIn(invitePlace(org, p.Target()), InviteMembers) {
				return fmt.Errorf("%w: %s has a pending invitation you can't replace", auth.ErrForbidden, inv.Email)
			}
			if _, err := db.Query[Invitation](ctx).Where(colID.Eq(p.ID)).Delete(); err != nil {
				return err
			}
			n++
		}
		if err := db.Create(ctx, inv); err != nil {
			return err
		}
		return o.notify(ctx, org, "invitation_created", invitationProps(inv, map[string]any{"replaced": n > 0}),
			InvitationCreated{Org: *org, Invitation: *inv})
	})
	if err != nil {
		return nil, "", err
	}
	return inv, plain, nil
}

// verified returns ErrEmailNotVerified unless the user's email address
// is verified; errNoContacts without SetContacts.
func (o *Orgs) verified(ctx context.Context, userID string) error {
	c, ok, err := o.contact(ctx, userID)
	switch {
	case err != nil:
		return err
	case !ok:
		return errNoContacts
	case !c.Verified || c.Email == "":
		return ErrEmailNotVerified
	}
	return nil
}

// invitationProps are an invitation's audit properties, never its token.
func invitationProps(inv *Invitation, more map[string]any) map[string]any {
	p := map[string]any{"invitation": inv.ID, "email": inv.Email}
	if inv.TeamID != nil {
		p["team"] = *inv.TeamID
	} else {
		p["scope"], p["roles"] = inv.Scope, inv.Roles
	}
	maps.Copy(p, more)
	return p
}

// findInvitation returns the org's pending invitation id.
func findInvitation(ctx context.Context, org *Org, id int64) (*Invitation, error) {
	inv, err := db.Query[Invitation](ctx).Where(colID.Eq(id), colOrgID.Eq(org.ID)).First()
	if errors.Is(err, db.ErrNotFound) || err == nil && !anetos.Now(ctx).Before(inv.ExpiresAt) {
		return nil, ErrInvitationInvalid
	}
	return &inv, err
}

// ResendInvitation gives the org's pending invitation a new token and
// expiry, and sends its email again: the acting user must be allowed to
// invite with its target, as for [Invite]. The old link stops working;
// the inviter stays the first one. An expired invitation can't be resent:
// [Invite] again.
func ResendInvitation(ctx context.Context, org *Org, id int64) (*Invitation, error) {
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	if limited(ctx) {
		return nil, auth.ErrTokenScope
	}
	inv, err := findInvitation(ctx, org, id)
	if err != nil {
		return nil, err
	}
	actor, g, err := actorGrants(ctx)
	if err != nil {
		return nil, err
	}
	if err := o.verified(ctx, actor); err != nil {
		return nil, err
	}
	if err := mayInvite(ctx, g, org, inv.Target()); err != nil {
		return nil, err
	}
	plain, hash := newInviteToken()
	exp := anetos.Now(ctx).Add(o.cfg.InviteTTL).UTC().Truncate(time.Second)
	n, err := db.Query[Invitation](ctx).Where(colID.Eq(inv.ID), colTokenHash.Eq(inv.Hash)).
		Update(colTokenHash.Set(hash), colExpiresAt.Set(exp))
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrInvitationInvalid // accepted, declined or resent meanwhile
	}
	inv.Hash, inv.ExpiresAt = hash, exp
	if err := o.notify(ctx, org, "invitation_resent", invitationProps(inv, map[string]any{"by": actor}),
		InvitationResent{Org: *org, Invitation: *inv, By: actor}); err != nil {
		return nil, err
	}
	return inv, o.sendInvitation(ctx, org, inv, plain)
}

// RevokeInvitation deletes the org's pending invitation: the acting user
// must hold [InviteMembers] where its target is.
func RevokeInvitation(ctx context.Context, org *Org, id int64) error {
	o, err := from(ctx)
	if err != nil {
		return err
	}
	if limited(ctx) {
		return auth.ErrTokenScope
	}
	inv, err := findInvitation(ctx, org, id)
	if err != nil {
		return err
	}
	_, g, err := actorGrants(ctx)
	if err != nil {
		return err
	}
	if !g.CanIn(invitePlace(org, inv.Target()), InviteMembers) {
		return auth.ErrForbidden
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		n, err := db.Query[Invitation](ctx).Where(colID.Eq(inv.ID)).Delete()
		if err != nil || n == 0 {
			return err
		}
		return o.notify(ctx, org, "invitation_revoked", invitationProps(inv, nil), InvitationRevoked{Org: *org, Invitation: *inv})
	})
}

// Invitations returns the org's pending invitations, newest first. Check
// that the acting user may see them first.
func Invitations(ctx context.Context, org *Org) ([]Invitation, error) {
	return db.Query[Invitation](ctx).Where(colOrgID.Eq(org.ID), colExpiresAt.Gt(anetos.Now(ctx).UTC())).
		OrderBy(colID.Desc()).Get()
}

// Invited is a pending invitation with its org, as the invited person
// sees it.
type Invited struct {
	// Invitation is the invitation.
	Invitation Invitation
	// Org is the org it invites into.
	Org Org
	// Team is the name of the team it adds to; "" for roles.
	Team string
	// Inviter is the inviter's contact (their name, if the app gives it).
	Inviter Contact
}

// invited returns an invitation with its org, team and inviter.
func (o *Orgs) invited(ctx context.Context, inv Invitation) (*Invited, error) {
	org, err := db.Query[Org](ctx).Find(inv.OrgID)
	if err != nil {
		return nil, err
	}
	out := &Invited{Invitation: inv, Org: org}
	if inv.TeamID != nil {
		t, err := FindTeam(ctx, &org, *inv.TeamID)
		if err != nil {
			return nil, err
		}
		out.Team = t.Name
	}
	if c, _, err := o.contact(ctx, inv.InvitedBy); err == nil {
		out.Inviter = Contact{Name: c.Name} // only the name: the inviter's address is theirs
	}
	return out, nil
}

// LookupInvitation returns the pending invitation of a token, with its
// org: what the page an invitation's link opens shows. [ErrInvitationInvalid]
// for a token that is wrong, used or expired. Rate-limit the requests
// that call it ([Orgs.InvitationRoutes] does).
func LookupInvitation(ctx context.Context, token string) (*Invited, error) {
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	inv, err := byToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return o.invited(ctx, *inv)
}

// InvitedEmail returns the address a token's pending invitation is for:
// a user who signs up with that address through the invitation's link has
// shown they can read the invitation's email, so the app's registration
// may mark the address verified. The link then works for whoever holds
// it, if the invited address has no account yet: they can register with
// that address and accept. Keep the link private, as the email does.
func InvitedEmail(ctx context.Context, token string) (string, error) {
	inv, err := byToken(ctx, token)
	if err != nil {
		return "", err
	}
	return inv.Email, nil
}

// byToken returns a token's pending invitation.
func byToken(ctx context.Context, token string) (*Invitation, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 100 {
		return nil, ErrInvitationInvalid
	}
	inv, err := db.Query[Invitation](ctx).Where(colTokenHash.Eq(hashInviteToken(token))).First()
	if errors.Is(err, db.ErrNotFound) || err == nil && !anetos.Now(ctx).Before(inv.ExpiresAt) {
		return nil, ErrInvitationInvalid
	}
	return &inv, err
}

// InvitationsFor returns the pending invitations for the user's verified
// email address, newest first, with their orgs: what the app shows them
// beside their orgs, so a lost or expired email isn't needed. None for a
// user without a verified address. It needs [Orgs.SetContacts].
func InvitationsFor(ctx context.Context, userID string) ([]Invited, error) {
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	c, ok, err := o.contact(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errNoContacts
	}
	if !c.Verified || c.Email == "" {
		return nil, nil
	}
	rows, err := db.Query[Invitation](ctx).Where(colEmailKey.Eq(emailKey(c.Email)), colExpiresAt.Gt(anetos.Now(ctx).UTC())).
		OrderBy(colID.Desc()).Get()
	if err != nil {
		return nil, err
	}
	out := make([]Invited, 0, len(rows))
	for _, inv := range rows {
		if inv.EmailKey != emailKey(c.Email) {
			continue // a database comparing without case or accents
		}
		in, err := o.invited(ctx, inv)
		if err != nil {
			return nil, err
		}
		out = append(out, *in)
	}
	return out, nil
}

// AcceptInvitation accepts a token's invitation for the acting user (the
// request's, or [As]'s), and returns its org: they get a seat in it and
// what it gives. Their verified email address must be the invited one
// ([ErrWrongEmail], unless ORGS_INVITE_ANY_EMAIL), and the inviter must
// still be allowed to give it, as at [Invite] ([ErrInvitationInvalid]
// otherwise). The invitation is then used up.
func AcceptInvitation(ctx context.Context, token string) (*Org, error) {
	inv, err := byToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return accept(ctx, inv, true)
}

// AcceptInvitationByID accepts an invitation listed by [InvitationsFor],
// as [AcceptInvitation] does; its address must be the user's verified
// one, whatever ORGS_INVITE_ANY_EMAIL. Any other invitation ID is
// [ErrInvitationInvalid], whether it exists or not.
func AcceptInvitationByID(ctx context.Context, id int64) (*Org, error) {
	if err := ownsByID(ctx, id); err != nil {
		return nil, err
	}
	inv, err := byID(ctx, id)
	if err != nil {
		return nil, err
	}
	return accept(ctx, inv, false)
}

// ownsByID returns nil if the acting user's verified address is the one
// invitation id is for; auth.ErrUnauthenticated for no user, and
// ErrInvitationInvalid for every other case, so an ID tells a stranger
// nothing.
func ownsByID(ctx context.Context, id int64) error {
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
	c, ok, err := o.contact(ctx, user)
	switch {
	case err != nil:
		return err
	case !ok:
		return errNoContacts
	}
	inv, err := byID(ctx, id)
	if err != nil {
		return err
	}
	if !c.Verified || c.Email == "" || emailKey(c.Email) != inv.EmailKey {
		return ErrInvitationInvalid
	}
	return nil
}

// byID returns a pending invitation by its ID.
func byID(ctx context.Context, id int64) (*Invitation, error) {
	inv, err := db.Query[Invitation](ctx).Where(colID.Eq(id)).First()
	if errors.Is(err, db.ErrNotFound) || err == nil && !anetos.Now(ctx).Before(inv.ExpiresAt) {
		return nil, ErrInvitationInvalid
	}
	return &inv, err
}

func accept(ctx context.Context, found *Invitation, byLink bool) (*Org, error) {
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
	if !byLink || !o.cfg.InviteAnyEmail {
		c, ok, err := o.contact(ctx, user)
		switch {
		case err != nil:
			return nil, err
		case !ok:
			return nil, errNoContacts
		case !c.Verified || c.Email == "":
			return nil, ErrEmailNotVerified
		case emailKey(c.Email) != found.EmailKey:
			return nil, ErrWrongEmail
		}
	}
	org, err := db.Query[Org](ctx).Find(found.OrgID)
	if err != nil {
		return nil, err
	}
	err = db.Tx(ctx, func(ctx context.Context) error {
		if err := lock(ctx, &org); err != nil {
			return err
		}
		// Again, locked: used once, whoever accepts at the same time.
		inv, err := db.Query[Invitation](ctx).Where(colID.Eq(found.ID), colTokenHash.Eq(found.Hash)).ForUpdate().First()
		if errors.Is(err, db.ErrNotFound) || err == nil && !anetos.Now(ctx).Before(inv.ExpiresAt) {
			return ErrInvitationInvalid
		}
		if err != nil {
			return err
		}
		target := inv.Target()
		if err := checkTarget(ctx, &org, target); err != nil {
			return fmt.Errorf("%w: %w", ErrInvitationInvalid, err)
		}
		// The inviter, now: still in the org (or staff) and allowed.
		g, err := rbac.Of(ctx, inv.InvitedBy)
		if err != nil {
			return err
		}
		in, err := seatIn(db.Query[memberRow](ctx).ForUpdate(), org.ID, inv.InvitedBy)
		if err != nil {
			return err
		}
		if !in && !g.Can(EnterAny) || mayInvite(ctx, g, &org, target) != nil {
			return fmt.Errorf("%w: its inviter can no longer give it", ErrInvitationInvalid)
		}
		if _, err := db.Query[Invitation](ctx).Where(colID.Eq(inv.ID)).Delete(); err != nil {
			return err
		}
		if target.TeamID != 0 {
			if err := joinTeam(ctx, &org, target.TeamID, user, inv.InvitedBy); err != nil {
				return err
			}
		} else if err := assign(ctx, &org, user, target.Scope, target.Roles, inv.InvitedBy); err != nil {
			return err
		}
		return o.notify(ctx, &org, "invitation_accepted", invitationProps(&inv, map[string]any{"user": user}),
			InvitationAccepted{Org: org, Invitation: inv, UserID: user})
	})
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// joinTeam gives the user a seat in the org and puts them in its team.
func joinTeam(ctx context.Context, org *Org, teamID int64, userID, by string) error {
	t, err := FindTeam(ctx, org, teamID)
	if err != nil {
		return err
	}
	if err := seat(ctx, org, userID, by); err != nil {
		return err
	}
	have, err := tenantgate.GroupMembers(ctx, teamID)
	if err != nil || slices.Contains(have, userID) {
		return err
	}
	if err := rbac.AddToGroup(tenantgate.Open(ctx), teamID, userID); err != nil {
		return err
	}
	return notifyCtx(ctx, org, "team_members_changed", map[string]any{"team": t.ID, "added": []string{userID}},
		TeamMembersChanged{Org: *org, Team: *t, Added: []string{userID}})
}

// DeclineInvitation deletes a token's invitation: whoever has its link
// may decline it, logged in or not.
func DeclineInvitation(ctx context.Context, token string) error {
	inv, err := byToken(ctx, token)
	if err != nil {
		return err
	}
	return decline(ctx, inv)
}

// DeclineInvitationByID declines an invitation listed by
// [InvitationsFor]: the acting user's verified email address must be the
// invited one.
func DeclineInvitationByID(ctx context.Context, id int64) error {
	if err := ownsByID(ctx, id); err != nil {
		return err
	}
	inv, err := byID(ctx, id)
	if err != nil {
		return err
	}
	return decline(ctx, inv)
}

func decline(ctx context.Context, inv *Invitation) error {
	o, err := from(ctx)
	if err != nil {
		return err
	}
	org, err := db.Query[Org](ctx).Find(inv.OrgID)
	if err != nil {
		return err
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		n, err := db.Query[Invitation](ctx).Where(colID.Eq(inv.ID), colTokenHash.Eq(inv.Hash)).Delete()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrInvitationInvalid
		}
		return o.notify(ctx, &org, "invitation_declined", invitationProps(inv, nil), InvitationDeclined{Org: org, Invitation: *inv})
	})
}

// PruneInvitations deletes the invitations that have expired, and
// returns how many: run it daily (the orgs:invitations:prune command,
// in the app's schedule).
func PruneInvitations(ctx context.Context) (int64, error) {
	return db.Query[Invitation](ctx).Where(colExpiresAt.Lte(anetos.Now(ctx).UTC())).Delete()
}

// removeInvitationsTo deletes the org's invitations giving roles in
// scope (a resource being removed).
func removeInvitationsTo(ctx context.Context, org *Org, scope rbac.Scope) error {
	_, err := db.Query[Invitation](ctx).Where(colOrgID.Eq(org.ID), colScope.Eq(string(scope))).Delete()
	return err
}
