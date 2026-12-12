// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/validate"
	"anetos.dev/anetos/web"

	"anetos.dev/anetos/examples/orgs/app/access"
	"anetos.dev/anetos/examples/orgs/app/models"
	"anetos.dev/anetos/examples/orgs/views"
)

// Members serves an org's members page: their roles on the org, and the
// invitations into it.
type Members struct {
	Auth *auth.Auth[*models.User]
}

// Index lists the org's members with their roles on it, and to those who
// may invite, the pending invitations.
func (Members) Index(c *web.Ctx) error {
	org, err := current(c)
	if err != nil {
		return err
	}
	members, err := orgs.Members(c, org)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.UserID)
	}
	users, err := usersByID(c, ids)
	if err != nil {
		return err
	}
	page := views.MembersData{Users: users}
	for _, m := range members {
		page.Members = append(page.Members, views.MemberRow{Member: m, OrgRole: orgRole(m.Roles)})
	}
	if rbac.CanIn(c, org.Scope(), orgs.InviteMembers) {
		if page.Invitations, err = orgs.Invitations(c, org); err != nil {
			return err
		}
		if page.Teams, err = orgs.Teams(c, org); err != nil {
			return err
		}
	}
	return c.Render(http.StatusOK, views.MembersPage(page))
}

// orgRole is the highest of the app's org roles in roles ("" for none):
// orgs.Member's Roles are the member's roles on the org itself.
func orgRole(roles []string) string {
	for _, r := range access.OrgRoles {
		if slices.Contains(roles, r) {
			return r
		}
	}
	return ""
}

// RoleInput gives a member a role on the org. Making someone an owner, or
// taking the role away from one, takes the password too.
type RoleInput struct {
	User string `path:"user"`
	Role string `json:"role" validate:"required|in:org-owner,org-admin,member"`
	Proof
}

// region: set-role

// SetRole makes role the member's only role on the org. Only owners make
// or unmake owners (rbac.AuthorizeRole, rbac.AuthorizeRolesOf), with
// their password; the org keeps an owner (orgs.ErrLastOwner).
func (h Members) SetRole(c *web.Ctx, in RoleInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeIn(c, org.Scope(), orgs.ManageMembers); err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeRole(c, org.Scope(), in.Role); err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeRolesOf(c, org.Scope(), in.User); err != nil {
		return nil, err
	}
	if ok, err := orgs.IsMember(c, org, in.User); err != nil || !ok {
		return nil, notMember(err)
	}
	if in.Password != "" {
		if err := prove(c, h.Auth, in.Proof); err != nil {
			return nil, err
		}
	}
	if err := orgs.Sync(c, org, in.User, org.Scope(), in.Role); err != nil {
		return nil, formError(c, err) // the last owner; an owner changed without the password
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.role_saved"))
	return web.RedirectRoute("members.index"), nil
}

// endregion

// MemberInput names a member to remove; removing an owner takes the
// password.
type MemberInput struct {
	User string `path:"user"`
	Proof
}

// Remove takes a member out of the org: every role and team in it, and
// their API tokens limited to its projects.
func (h Members) Remove(c *web.Ctx, in MemberInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeIn(c, org.Scope(), orgs.ManageMembers); err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeRolesOf(c, org.Scope(), in.User); err != nil {
		return nil, err
	}
	if in.Password != "" {
		if err := prove(c, h.Auth, in.Proof); err != nil {
			return nil, err
		}
	}
	if err := orgs.RemoveMember(c, org, in.User); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.member_removed"))
	return web.RedirectRoute("members.index"), nil
}

// Leave takes the user out of the org; its last owner can't leave.
func (Members) Leave(c *web.Ctx) error {
	org, err := current(c)
	if err != nil {
		return err
	}
	me, err := auth.CurrentID(c)
	if err != nil {
		return err
	}
	if err := orgs.RemoveMember(c, org, me); err != nil {
		if errors.Is(err, orgs.ErrLastOwner) || errors.Is(err, orgs.ErrPersonalOrg) {
			c.Session().Flash("error", i18n.T(c, "orgs.errors.cant_leave"))
			return c.Redirect(http.StatusSeeOther, web.MustURL(c, "orgs.settings"))
		}
		return err
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.left", "org", org.Name))
	return c.Redirect(http.StatusSeeOther, web.MustURL(c, "orgs.index"))
}

// InviteMember invites someone into the org: Target is "role:<role>"
// (on the org) or "team:<id>". Inviting an owner takes the password.
type InviteMember struct {
	Email  string `json:"email" label:"orgs.labels.email" validate:"required|email|max:255"`
	Target string `json:"target" validate:"required|max:40"`
	Proof
}

// region: invite

// Invite invites someone into the org with a role on it, or into a team.
// orgs.Invite checks that the user may invite and give what it gives, and
// emails the link, queued.
func (h Members) Invite(c *web.Ctx, in InviteMember) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	var target orgs.Target // roles on the org, or a team: not both
	kind, value, _ := strings.Cut(in.Target, ":")
	switch kind {
	case "role":
		if !slices.Contains(access.OrgRoles, value) {
			return nil, validate.Fail("target", i18n.T(c, "orgs.errors.target"))
		}
		target.Scope, target.Roles = org.Scope(), []string{value}
	case "team":
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, validate.Fail("target", i18n.T(c, "orgs.errors.target"))
		}
		target.TeamID = id // another org's team: not found
	default:
		return nil, validate.Fail("target", i18n.T(c, "orgs.errors.target"))
	}
	if in.Password != "" {
		if err := prove(c, h.Auth, in.Proof); err != nil {
			return nil, err
		}
	}
	if _, err := orgs.Invite(c, org, in.Email, target); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.invited", "email", in.Email))
	return web.RedirectRoute("members.index"), nil
}

// endregion

// Resend sends an invitation again, with a new link.
func (Members) Resend(c *web.Ctx, in InvitationID) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if _, err := orgs.ResendInvitation(c, org, in.ID); err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.resent"))
	return web.RedirectRoute("members.index"), nil
}

// Revoke deletes a pending invitation: its link stops working.
func (Members) Revoke(c *web.Ctx, in InvitationID) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := orgs.RevokeInvitation(c, org, in.ID); err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.revoked"))
	return web.RedirectRoute("members.index"), nil
}

// notMember is a user who isn't the org's: not found.
func notMember(err error) error {
	if err != nil {
		return err
	}
	return orgs.ErrNotMember
}
