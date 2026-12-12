// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"net/http"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/web"

	"anetos.dev/anetos/examples/orgs/app/models"
	"anetos.dev/anetos/examples/orgs/views"
)

// Invitations serves an invitation's link, and the invitations to the
// user's verified address on their orgs page.
type Invitations struct {
	Auth *auth.Auth[*models.User]
}

// region: link

// LinkPage is the page an invitation's email links to (ORGS_INVITE_URL,
// /invitations#<token>): its script posts the token, which browsers don't
// send in the URL after #, so it stays out of access logs and referrers.
func (Invitations) LinkPage(c *web.Ctx) error {
	return c.Render(http.StatusOK, views.InvitationLinkPage())
}

// TokenInput is an invitation's token, from its link.
type TokenInput struct {
	Token string `json:"token" validate:"required|max:100"`
}

// Open shows the invitation: the org, who invited, and what it gives,
// with the buttons to accept (logged in) and decline.
func (Invitations) Open(c *web.Ctx, in TokenInput) (web.Responder, error) {
	inv, err := orgs.LookupInvitation(c, in.Token)
	if errors.Is(err, orgs.ErrInvitationInvalid) {
		return web.Render(views.InvitationGone()), nil
	}
	if err != nil {
		return nil, err
	}
	_, err = auth.CurrentID(c)
	loggedIn := err == nil
	return web.Render(views.InvitationPage(*inv, in.Token, loggedIn)), nil
}

// AcceptLink accepts the invitation of the link: the logged-in user's
// verified address must be the invited one.
func (Invitations) AcceptLink(c *web.Ctx, in TokenInput) (web.Responder, error) {
	org, err := orgs.AcceptInvitation(c, in.Token)
	return joined(c, org, err)
}

// endregion

// DeclineLink declines the invitation of the link: the link is enough.
func (Invitations) DeclineLink(c *web.Ctx, in TokenInput) (web.Responder, error) {
	if err := orgs.DeclineInvitation(c, in.Token); err != nil && !errors.Is(err, orgs.ErrInvitationInvalid) {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.invitation_declined"))
	return web.RedirectRoute("home"), nil
}

// InvitationID is an invitation to the user's address, by its ID.
type InvitationID struct {
	ID int64 `path:"id"`
}

// Accept accepts an invitation to the user's verified address, from
// their orgs page.
func (Invitations) Accept(c *web.Ctx, in InvitationID) (web.Responder, error) {
	org, err := orgs.AcceptInvitationByID(c, in.ID)
	return joined(c, org, err)
}

// Decline declines an invitation to the user's verified address.
func (Invitations) Decline(c *web.Ctx, in InvitationID) (web.Responder, error) {
	if err := orgs.DeclineInvitationByID(c, in.ID); err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.invitation_declined"))
	return web.RedirectRoute("orgs.index"), nil
}

// joined goes to the org the user joined, or back to their orgs with
// why they couldn't.
func joined(c *web.Ctx, org *orgs.Org, err error) (web.Responder, error) {
	var key string
	switch {
	case errors.Is(err, orgs.ErrInvitationInvalid):
		key = "orgs.errors.invitation_invalid"
	case errors.Is(err, orgs.ErrWrongEmail):
		key = "orgs.errors.wrong_email"
	case errors.Is(err, orgs.ErrEmailNotVerified):
		key = "orgs.errors.verify_email"
	case err != nil:
		return nil, err
	}
	if key != "" {
		c.Session().Flash("error", i18n.T(c, key))
		return web.RedirectRoute("orgs.index"), nil
	}
	url, err := orgs.URL(c, org, "projects.index")
	if err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.joined", "org", org.Name))
	return web.Redirect(url), nil
}
