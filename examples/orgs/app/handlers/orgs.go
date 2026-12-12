// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/http"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/web"

	"anetos.dev/anetos/examples/orgs/app/models"
	"anetos.dev/anetos/examples/orgs/views"
)

// Orgs serves the pages outside any org: the user's orgs, a new org,
// their transfer offers, and the orgs they may restore.
type Orgs struct {
	Auth *auth.Auth[*models.User]
}

// Index lists the user's orgs, with the invitations to their verified
// address, the transfers offered to them and the deleted orgs they own.
func (Orgs) Index(c *web.Ctx) error {
	id, err := auth.CurrentID(c)
	if err != nil {
		return err
	}
	var home views.OrgsHome
	if home.Orgs, err = orgs.Of(c, id); err != nil {
		return err
	}
	if home.Invitations, err = orgs.InvitationsFor(c, id); err != nil {
		return err
	}
	if home.Offers, err = orgs.TransfersFor(c, id); err != nil {
		return err
	}
	if home.Deleted, err = orgs.DeletedOrgs(c, id); err != nil {
		return err
	}
	return c.Render(http.StatusOK, views.OrgsPage(home))
}

// NewOrg is the form of a new org: its slug, in its URLs for good, and
// its name, which can change.
type NewOrg struct {
	Slug string `json:"slug" label:"orgs.labels.slug" validate:"required|max:40"`
	Name string `json:"name" label:"orgs.labels.name" validate:"required|max:100"`
}

// region: create

// Create creates an org, the user its owner, and goes to its projects.
// An app that limits or charges for orgs checks that first.
func (Orgs) Create(c *web.Ctx, in NewOrg) (web.Responder, error) {
	org, err := orgs.Create(c, in.Slug, in.Name)
	if err != nil {
		return nil, formError(c, err) // the slug taken, the address not verified…
	}
	url, err := orgs.URL(c, org, "projects.index") // a link into an org from outside it
	if err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.created", "org", org.Name))
	return web.Redirect(url), nil
}

// endregion

// ChangeID is a transfer offered to the user, by its ID.
type ChangeID struct {
	ID int64 `path:"id"`
}

// offer returns the transfer with the ID offered to the user, or
// db.ErrNotFound.
func offer(c *web.Ctx, id int64) (*orgs.Offer, error) {
	uid, err := auth.CurrentID(c)
	if err != nil {
		return nil, err
	}
	offers, err := orgs.TransfersFor(c, uid)
	if err != nil {
		return nil, err
	}
	for i := range offers {
		if offers[i].Change.ID == id {
			return &offers[i], nil
		}
	}
	return nil, db.ErrNotFound
}

// region: accept

// AcceptInput accepts a transfer: its ID and the user's password.
type AcceptInput struct {
	ID int64 `path:"id"`
	Proof
}

// AcceptTransfer accepts a transfer offered to the user: the owner who
// started it then confirms it, and it happens after the waiting period.
func (h Orgs) AcceptTransfer(c *web.Ctx, in AcceptInput) (web.Responder, error) {
	o, err := offer(c, in.ID)
	if err != nil {
		return nil, err
	}
	if err := prove(c, h.Auth, in.Proof); err != nil {
		return nil, err
	}
	if _, err := orgs.AcceptTransfer(c, &o.Org); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.transfer_accepted", "org", o.Org.Name))
	return web.RedirectRoute("orgs.index"), nil
}

// endregion

// CancelOffer declines a transfer offered to the user.
func (Orgs) CancelOffer(c *web.Ctx, in ChangeID) (web.Responder, error) {
	o, err := offer(c, in.ID)
	if err != nil {
		return nil, err
	}
	if err := orgs.CancelChange(c, &o.Org); err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.change_canceled"))
	return web.RedirectRoute("orgs.index"), nil
}

// OrgID is an org by its ID.
type OrgID struct {
	ID int64 `path:"id"`
}

// region: restore

// Restore brings back a deleted org the user owns, within the grace
// period.
func (Orgs) Restore(c *web.Ctx, in OrgID) (web.Responder, error) {
	uid, err := auth.CurrentID(c)
	if err != nil {
		return nil, err
	}
	deleted, err := orgs.DeletedOrgs(c, uid)
	if err != nil {
		return nil, err
	}
	for i := range deleted {
		if deleted[i].ID == in.ID {
			if err := orgs.Restore(c, &deleted[i]); err != nil {
				return nil, err
			}
			c.Session().Flash("status", i18n.T(c, "orgs.status.restored", "org", deleted[i].Name))
			return web.RedirectRoute("orgs.index"), nil
		}
	}
	return nil, db.ErrNotFound
}

// endregion
