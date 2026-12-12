// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"fmt"
	"html/template"
	"strings"

	"anetos.dev/anetos"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/mailer"
	"anetos.dev/anetos/queue"
	"anetos.dev/anetos/view"
)

// InvitationMail is the email of an invitation ([Invite]): a mailable
// whose text comes from the framework's catalog (orgs.invitation.*), in
// the language of the context it is sent from, the inviter's. Replace it
// with [Orgs.SetInvitationMail].
type InvitationMail struct {
	// Invitation is the invitation.
	Invitation Invitation
	// Org is the org it invites into.
	Org Org
	// Inviter is the inviter's contact.
	Inviter Contact
	// URL is the link to accept it: ORGS_INVITE_URL with the token.
	URL string
}

// Build implements mailer.Mailable.
func (m InvitationMail) Build(ctx context.Context) (*mailer.Message, error) {
	lines := invitationLines{URL: m.URL, Action: i18n.T(ctx, "orgs.invitation.action")}
	if m.Inviter.Name != "" {
		lines.Lead = i18n.T(ctx, "orgs.invitation.invited_by", "inviter", m.Inviter.Name, "org", m.Org.Name)
	} else {
		lines.Lead = i18n.T(ctx, "orgs.invitation.invited", "org", m.Org.Name)
	}
	lines.Expires = i18n.T(ctx, "orgs.invitation.expires", "date", i18n.Date(ctx, m.Invitation.ExpiresAt))
	lines.Ignore = i18n.T(ctx, "orgs.invitation.ignore")
	text := strings.Join([]string{lines.Lead, lines.Action + ": " + m.URL, lines.Expires, lines.Ignore}, "\n\n") + "\n"
	return &mailer.Message{
		To:      []mailer.Address{{Address: m.Invitation.Email}},
		Subject: i18n.T(ctx, "orgs.invitation.subject", "org", m.Org.Name),
		HTML:    view.Template(invitationHTML, "mail", lines),
		Text:    text,
		Tag:     "orgs-invitation",
	}, nil
}

type invitationLines struct {
	Lead, Action, URL, Expires, Ignore string
}

var invitationHTML = template.Must(template.New("mail").Parse(`<!doctype html>
<html><body style="font-family: sans-serif; line-height: 1.5; color: #222;">
<p>{{.Lead}}</p>
<p><a href="{{.URL}}" style="display: inline-block; padding: 0.5em 1em; background: #2563eb; color: #fff; text-decoration: none; border-radius: 4px;">{{.Action}}</a></p>
<p style="color: #555;">{{.Expires}}</p>
<p style="color: #555;">{{.Ignore}}</p>
</body></html>`))

// SetInvitationMail replaces the invitations' email ([InvitationMail]):
// fn returns the mailable to send instead, or nil to send none (having
// sent the link m.URL holds some other way: m is the only place the link
// is, as the token isn't stored). It runs in the context of [Invite] or
// [ResendInvitation].
//
//	o.SetInvitationMail(func(ctx context.Context, m orgs.InvitationMail) (mailer.Mailable, error) {
//		return mails.Invitation{Org: m.Org.Name, Email: m.Invitation.Email, URL: m.URL}, nil
//	})
func (o *Orgs) SetInvitationMail(fn func(ctx context.Context, m InvitationMail) (mailer.Mailable, error)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.inviteMail = fn
}

// inviteURL returns the link of an invitation's token.
func (o *Orgs) inviteURL(ctx context.Context, token string) (string, error) {
	u := strings.Replace(o.cfg.InviteURL, "{token}", token, 1) // base64url: nothing to escape
	if strings.HasPrefix(u, "/") {
		return mailer.URL(ctx, u)
	}
	return u, nil
}

// sendInvitation sends an invitation's email: queued when the app has a
// queue. Called in the caller's transaction, it is sent once that
// commits, and a failure then is logged (the call has returned).
func (o *Orgs) sendInvitation(ctx context.Context, org *Org, inv *Invitation, token string) error {
	link, err := o.inviteURL(ctx, token)
	if err != nil {
		return fmt.Errorf("orgs: the invitation is stored, its email wasn't sent: %w", err)
	}
	m := InvitationMail{Invitation: *inv, Org: *org, URL: link}
	if c, _, err := o.contact(ctx, inv.InvitedBy); err == nil {
		m.Inviter = Contact{Name: c.Name}
	}
	o.mu.RLock()
	fn := o.inviteMail
	o.mu.RUnlock()
	var mailable mailer.Mailable = m
	if fn != nil {
		if mailable, err = fn(ctx, m); err != nil || mailable == nil {
			return err
		}
	}
	if db.InTx(ctx) {
		db.AfterCommit(ctx, func(ctx context.Context) {
			if err := o.mail(ctx, mailable); err != nil {
				o.log.WarnContext(ctx, "orgs: sending an invitation", "org", org.Slug, "invitation", inv.ID, "error", err)
			}
		})
		return nil
	}
	if err := o.mail(ctx, mailable); err != nil {
		return fmt.Errorf("orgs: the invitation is stored, its email wasn't sent: %w", err)
	}
	return nil
}

// mail sends m: queued when the app has a queue.
func (o *Orgs) mail(ctx context.Context, m mailer.Mailable) error {
	if _, ok := anetos.Lookup[*queue.Queue](o.app); ok {
		return mailer.Queue(ctx, m)
	}
	return mailer.Send(ctx, m)
}
