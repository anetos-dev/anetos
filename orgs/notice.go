// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"html/template"
	"slices"
	"strings"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/internal/tenantgate"
	"anetos.dev/anetos/mailer"
	"anetos.dev/anetos/view"
)

// The kinds of [Notice]: the steps of a transfer or a deletion, and
// changes of the org's owners, emailed to whom each says.
const (
	// NoticeTransferStarted: an owner started a transfer (owners, admins).
	NoticeTransferStarted = "transfer_started"
	// NoticeTransferOffer: the recipient is asked to accept.
	NoticeTransferOffer = "transfer_offer"
	// NoticeTransferApproved: another owner approved it (owners, admins).
	NoticeTransferApproved = "transfer_approved"
	// NoticeTransferAccepted: the recipient accepted (owners, admins, the
	// recipient).
	NoticeTransferAccepted = "transfer_accepted"
	// NoticeTransferConfirmed: the owner confirmed; it happens at DueAt
	// (owners, admins, the recipient).
	NoticeTransferConfirmed = "transfer_confirmed"
	// NoticeTransferCanceled: it was canceled, lapsed, or no longer held
	// (owners, admins, the recipient).
	NoticeTransferCanceled = "transfer_canceled"
	// NoticeTransferCompleted: it happened (the former owners and admins,
	// the recipient).
	NoticeTransferCompleted = "transfer_completed"
	// NoticeDeletionStarted: an owner started deleting the org, which
	// waits for another owner's approval (owners, admins).
	NoticeDeletionStarted = "deletion_started"
	// NoticeDeletionCanceled: the deletion waiting for approval was
	// canceled or lapsed (owners, admins).
	NoticeDeletionCanceled = "deletion_canceled"
	// NoticeOrgDeleted: the org was deleted (every member).
	NoticeOrgDeleted = "org_deleted"
	// NoticeOrgRestored: the org was restored (owners, admins).
	NoticeOrgRestored = "org_restored"
	// NoticeOwnerAdded: a user became an owner (the owners, the user).
	NoticeOwnerAdded = "owner_added"
	// NoticeOwnerRemoved: a user is no longer an owner (the owners, the
	// user).
	NoticeOwnerRemoved = "owner_removed"
)

// Notice is the email of a step of an org's transfer or deletion, or of
// a change of its owners, to one person: a mailable whose text comes from the framework's catalog
// (orgs.notice.<kind>.subject and .body), in the language of the
// context it is sent from. Replace it with [Orgs.SetNoticeMail].
type Notice struct {
	// Kind is what happened: NoticeTransferStarted, NoticeOrgDeleted…
	Kind string
	// Org is the org.
	Org Org
	// Change is the transfer or deletion; nil for a deletion that
	// happened at once and for a restore.
	Change *Change
	// To is the person emailed.
	To Contact
	// By is the name of who did it ("" when no one did: a lapse).
	By string
	// Recipient is the name of a transfer's recipient, or of the owner
	// added or removed.
	Recipient string
	// Date is the date the notice is about: when an offer lapses, when a
	// transfer happens, when a deleted org is purged (zero when at once:
	// a deleted user's personal org).
	Date time.Time
	// URL is the app's address (APP_URL).
	URL string
}

// Build implements mailer.Mailable.
func (n Notice) Build(ctx context.Context) (*mailer.Message, error) {
	someone := i18n.T(ctx, "orgs.notice.someone")
	name := func(s string) string {
		if s == "" {
			return someone
		}
		return s
	}
	args := []any{"org", n.Org.Name, "by", name(n.By), "to", name(n.Recipient), "date", i18n.Date(ctx, n.Date)}
	key := "orgs.notice." + n.Kind
	bodyKey := key + ".body"
	if n.Kind == NoticeOrgDeleted && n.Date.IsZero() {
		bodyKey = key + ".body_now" // no grace: nothing to restore
	}
	body := noticeLines{Body: i18n.T(ctx, bodyKey, args...), URL: n.URL, Action: i18n.T(ctx, "orgs.notice.open")}
	text := body.Body + "\n"
	if n.URL != "" {
		text += "\n" + body.Action + ": " + n.URL + "\n"
	}
	return &mailer.Message{
		To:      []mailer.Address{{Address: n.To.Email, Name: n.To.Name}},
		Subject: i18n.T(ctx, key+".subject", args...),
		HTML:    view.Template(noticeHTML, "mail", body),
		Text:    text,
		Tag:     "orgs-" + strings.ReplaceAll(n.Kind, "_", "-"),
	}, nil
}

type noticeLines struct {
	Body, Action, URL string
}

var noticeHTML = template.Must(template.New("mail").Parse(`<!doctype html>
<html><body style="font-family: sans-serif; line-height: 1.5; color: #222;">
<p>{{.Body}}</p>
{{if .URL}}<p><a href="{{.URL}}">{{.Action}}</a></p>{{end}}
</body></html>`))

// SetNoticeMail replaces the emails of transfers and deletions
// ([Notice]): fn returns the mailable to send instead, or nil to send
// none.
func (o *Orgs) SetNoticeMail(fn func(ctx context.Context, n Notice) (mailer.Mailable, error)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.noticeMail = fn
}

// ownersAndAdmins returns the org's owners and admins.
func ownersAndAdmins(ctx context.Context, org *Org) []string {
	var out []string
	for _, role := range []string{OwnerRole, AdminRole} {
		users, err := tenantgate.RoleHolders(context.WithoutCancel(ctx), string(org.Scope()), role)
		if err == nil {
			out = append(out, users...)
		}
	}
	return out
}

// noticeStep emails a change's step: to the owners and admins, and its
// recipient for the steps they take part in; the recipient is asked to
// accept once the transfer waits for them.
func (o *Orgs) noticeStep(ctx context.Context, org *Org, c *Change, kind string) {
	to := ownersAndAdmins(ctx, org)
	// The recipient hears of a cancellation only if they were offered it.
	offered := c.State != AwaitingApproval
	if c.To != "" && (kind == NoticeTransferAccepted || kind == NoticeTransferConfirmed || kind == NoticeTransferCanceled && offered) {
		to = append(to, c.To)
	}
	o.notice(ctx, org, c, kind, to)
	if c.Kind == ChangeTransfer && c.State == AwaitingAcceptance && (kind == NoticeTransferStarted || kind == NoticeTransferApproved) {
		o.notice(ctx, org, c, NoticeTransferOffer, []string{c.To})
	}
}

// memberIDs returns the users with a seat in the org.
func memberIDs(ctx context.Context, org *Org) ([]string, error) {
	return db.Pluck(db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID)), colUserID)
}

// noticeDeleted emails every member of a deleted org.
func (o *Orgs) noticeDeleted(ctx context.Context, org *Org, by string) {
	members, err := memberIDs(ctx, org)
	if err != nil {
		anetos.Logger(ctx).WarnContext(ctx, "orgs: listing a deleted org's members to email them", "org", org.Slug, "error", err)
	}
	o.send(ctx, deletedNotice(org), by, "", members)
}

// deletedNotice is the notice of the org's deletion: its Date is when
// its data goes, zero when that is at once (nothing to restore).
func deletedNotice(org *Org) Notice {
	n := Notice{Kind: NoticeOrgDeleted, Org: *org}
	if org.PurgeAt != nil && (org.DeletedAt == nil || org.PurgeAt.After(*org.DeletedAt)) {
		n.Date = *org.PurgeAt
	}
	return n
}

// noticeOrg emails a notice about the org, not a change, to its owners
// and admins.
func (o *Orgs) noticeOrg(ctx context.Context, org *Org, kind, by string) {
	o.send(ctx, Notice{Kind: kind, Org: *org}, by, "", ownersAndAdmins(ctx, org))
}

// notice emails a change's notice to users.
func (o *Orgs) notice(ctx context.Context, org *Org, c *Change, kind string, users []string) {
	n := Notice{Kind: kind, Org: *org, Change: c}
	switch {
	case c.DueAt != nil && (kind == NoticeTransferConfirmed || kind == NoticeTransferCompleted):
		n.Date = *c.DueAt
	default:
		n.Date = c.ExpiresAt
	}
	by := c.StartedBy
	switch kind {
	case NoticeTransferApproved:
		by = c.ApprovedBy
	case NoticeTransferAccepted:
		by = c.To
	case NoticeTransferCanceled, NoticeDeletionCanceled:
		by = ""
	}
	o.send(ctx, n, by, c.To, users)
}

// send emails n to each of users (once each, those with an address),
// from by: queued when the app has a queue, and in a transaction (the
// caller's), once it commits. A failure is logged: the step it tells of
// has happened.
// about is the user named as Notice.Recipient, if any; names are looked
// up then, outside the transaction.
func (o *Orgs) send(ctx context.Context, n Notice, by, about string, users []string) {
	db.AfterCommit(ctx, func(ctx context.Context) { o.sendNow(ctx, n, by, about, users) })
}

func (o *Orgs) sendNow(ctx context.Context, n Notice, by, about string, users []string) {
	if by != "" {
		if c, _, err := o.contact(ctx, by); err == nil {
			n.By = c.Name
		}
	}
	if about != "" {
		if c, _, err := o.contact(ctx, about); err == nil {
			n.Recipient = c.Name
		}
	}
	if u, err := mailer.URL(ctx, "/"); err == nil {
		n.URL = u
	}
	o.mu.RLock()
	fn := o.noticeMail
	o.mu.RUnlock()
	log := o.log
	slices.Sort(users)
	for _, u := range slices.Compact(users) {
		c, ok, err := o.contact(ctx, u)
		if err != nil || !ok || c.Email == "" {
			continue
		}
		n.To = Contact{Name: c.Name, Email: c.Email}
		var m mailer.Mailable = n
		if fn != nil {
			if m, err = fn(ctx, n); err != nil {
				log.WarnContext(ctx, "orgs: building a notice", "kind", n.Kind, "org", n.Org.Slug, "error", err)
				continue
			}
			if m == nil {
				continue
			}
		}
		if err := o.mail(ctx, m); err != nil {
			log.WarnContext(ctx, "orgs: sending a notice", "kind", n.Kind, "org", n.Org.Slug, "user", u, "error", err)
		}
	}
}
