// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"net/http"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/validate"
	"anetos.dev/anetos/web"

	"anetos.dev/anetos/examples/orgs/app/models"
	"anetos.dev/anetos/examples/orgs/views"
)

// Settings serves an org's settings: its name, and its transfer and
// deletion. Each step of those but canceling takes the password (and
// the two-factor code) in its own request: a stolen session, or a
// password confirmed minutes before, can't hand the org over or delete
// it.
type Settings struct {
	Auth *auth.Auth[*models.User]
}

// Show shows the org's settings and, to its owners, its pending transfer
// or deletion.
func (Settings) Show(c *web.Ctx) error {
	org, err := current(c)
	if err != nil {
		return err
	}
	data := views.OrgSettingsData{}
	if rbac.CanIn(c, org.Scope(), orgs.Transfer) || rbac.CanIn(c, org.Scope(), orgs.Delete) {
		data.Change, err = orgs.PendingChange(c, org)
		if errors.Is(err, orgs.ErrNoChange) {
			data.Change, err = nil, nil
		}
		if err != nil {
			return err
		}
		if data.Change != nil {
			ids := []string{data.Change.StartedBy}
			if data.Change.To != "" {
				ids = append(ids, data.Change.To)
			}
			if data.Users, err = usersByID(c, ids); err != nil {
				return err
			}
		}
	}
	if data.Me, err = auth.CurrentID(c); err != nil {
		return err
	}
	return c.Render(http.StatusOK, views.OrgSettingsPage(data))
}

// RenameInput is the org's new name; its slug never changes.
type RenameInput struct {
	Name string `json:"name" label:"orgs.labels.name" validate:"required|max:100"`
}

// Rename renames the org.
func (Settings) Rename(c *web.Ctx, in RenameInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeIn(c, org.Scope(), orgs.Manage); err != nil {
		return nil, err
	}
	if err := orgs.Rename(c, org, in.Name); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.renamed"))
	return web.RedirectRoute("orgs.settings"), nil
}

// TransferInput starts a transfer: the recipient's email address, the
// org's slug typed again, and the password.
type TransferInput struct {
	Email string `json:"email" label:"orgs.labels.recipient" validate:"required|email|max:255"`
	Slug  string `json:"slug" label:"orgs.labels.slug" validate:"required|max:40"`
	Proof
}

// region: transfer

// StartTransfer starts handing the org over to another user. Another
// owner approves it if the org has one, the recipient accepts it, its
// starter confirms it, and it happens after ORGS_TRANSFER_WAIT: the
// recipient is then its only owner, and its members, teams and
// invitations are gone. Its data stays.
func (h Settings) StartTransfer(c *web.Ctx, in TransferInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeIn(c, org.Scope(), orgs.Transfer); err != nil {
		return nil, err
	}
	// The password first: without it, the form mustn't tell whether an
	// address has an account.
	if err := prove(c, h.Auth, in.Proof); err != nil {
		return nil, err
	}
	to, err := models.Users.ByLogin(c, in.Email)
	if errors.Is(err, db.ErrNotFound) {
		return nil, validate.Fail("email", i18n.T(c, "orgs.errors.no_account"))
	}
	if err != nil {
		return nil, err
	}
	if _, err := orgs.StartTransfer(c, org, to.AuthID(), in.Slug); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.transfer_started"))
	return web.RedirectRoute("orgs.settings"), nil
}

// endregion

// region: next-steps

// ProofInput is a step's password and code.
type ProofInput struct {
	Proof
}

// ConfirmTransfer confirms an accepted transfer: its starter, again. It
// happens after ORGS_TRANSFER_WAIT.
func (h Settings) ConfirmTransfer(c *web.Ctx, in ProofInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := prove(c, h.Auth, in.Proof); err != nil {
		return nil, err
	}
	if _, err := orgs.ConfirmTransfer(c, org); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.transfer_confirmed"))
	return web.RedirectRoute("orgs.settings"), nil
}

// Approve approves a transfer or a deletion another owner started.
func (h Settings) Approve(c *web.Ctx, in ProofInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := prove(c, h.Auth, in.Proof); err != nil {
		return nil, err
	}
	change, err := orgs.ApproveChange(c, org)
	if err != nil {
		return nil, formError(c, err)
	}
	if change.Kind == orgs.ChangeDeletion { // approved: deleted now
		c.Session().Flash("status", i18n.T(c, "orgs.status.deleted", "org", org.Name))
		return web.RedirectRoute("orgs.index"), nil
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.approved"))
	return web.RedirectRoute("orgs.settings"), nil
}

// endregion

// Cancel cancels the org's pending transfer or deletion: no password, as
// canceling only undoes.
func (Settings) Cancel(c *web.Ctx) error {
	org, err := current(c)
	if err != nil {
		return err
	}
	if err := orgs.CancelChange(c, org); err != nil {
		return err
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.change_canceled"))
	return c.Redirect(http.StatusSeeOther, web.MustURL(c, "orgs.settings"))
}

// DeleteInput deletes the org: its slug typed again, and the password.
type DeleteInput struct {
	Slug string `json:"slug" label:"orgs.labels.slug" validate:"required|max:40"`
	Proof
}

// region: delete

// StartDeletion deletes the org, at once or once another owner approves:
// it is then "not found" to everyone, its owners may restore it from
// their orgs page for ORGS_DELETE_GRACE, and orgs:run-due purges it
// after.
func (h Settings) StartDeletion(c *web.Ctx, in DeleteInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeIn(c, org.Scope(), orgs.Delete); err != nil {
		return nil, err
	}
	if err := prove(c, h.Auth, in.Proof); err != nil {
		return nil, err
	}
	change, err := orgs.StartDeletion(c, org, in.Slug)
	if err != nil {
		return nil, formError(c, err)
	}
	if change != nil { // waits for another owner
		c.Session().Flash("status", i18n.T(c, "orgs.status.deletion_started"))
		return web.RedirectRoute("orgs.settings"), nil
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.deleted", "org", org.Name))
	return web.RedirectRoute("orgs.index"), nil
}

// endregion
