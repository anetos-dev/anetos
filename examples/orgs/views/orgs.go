// SPDX-License-Identifier: Apache-2.0

// Package views holds the pages: templ components made of views/ui's,
// and the helpers of the org pages (this file).
package views

import (
	"context"
	"strconv"
	"strings"

	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/orgs"

	"anetos.dev/anetos/examples/orgs/app/access"
	"anetos.dev/anetos/examples/orgs/app/models"
	"anetos.dev/anetos/examples/orgs/views/ui"
)

// OrgsHome is what the orgs page shows.
type OrgsHome struct {
	Orgs        []orgs.Org     // the user's orgs
	Invitations []orgs.Invited // invitations to their verified address
	Offers      []orgs.Offer   // transfers offered to them
	Deleted     []orgs.Org     // deleted orgs they own, to restore
}

// ProjectPeople is who has a role on a project, and whom the form may
// give one.
type ProjectPeople struct {
	Grants  []Grant
	Choices []PersonChoice
}

// Grant is a member's or a team's role on a project; Who is "user:<id>"
// or "team:<id>".
type Grant struct {
	Who, Name, Role string
	Team            bool
}

// PersonChoice is a member or a team a project's role can go to.
type PersonChoice struct {
	Who, Name string
	Team      bool
}

// MembersData is what the members page shows.
type MembersData struct {
	Members     []MemberRow
	Users       map[string]models.User
	Invitations []orgs.Invitation // to those who may invite
	Teams       []orgs.Team       // the invitation form's teams
}

// MemberRow is a member, with their role on the org.
type MemberRow struct {
	Member  orgs.Member
	OrgRole string
}

// OrgSettingsData is what the org's settings page shows.
type OrgSettingsData struct {
	Change *orgs.Change           // the pending transfer or deletion, to owners
	Users  map[string]models.User // its starter and recipient
	Me     string                 // the user's ID
}

// can reports whether the user may do p in scope: what the pages show.
func can(ctx context.Context, scope rbac.Scope, p rbac.Permission) bool {
	return rbac.CanIn(ctx, scope, p)
}

// org is the request's org; the org pages are only routed in one.
func org(ctx context.Context) *orgs.Org {
	o, _ := orgs.Current(ctx)
	if o == nil {
		return &orgs.Org{}
	}
	return o
}

// roleName is a role's name in the page's language.
func roleName(ctx context.Context, role string) string {
	return i18n.T(ctx, "roles."+role)
}

// roleOptions are the choices of a role select.
func roleOptions(ctx context.Context, roles []string) []ui.Option {
	opts := make([]ui.Option, 0, len(roles))
	for _, r := range roles {
		opts = append(opts, ui.Option{Value: r, Label: roleName(ctx, r)})
	}
	return opts
}

// projectRoles are a project's roles, for its forms.
func projectRoles(ctx context.Context) []ui.Option { return roleOptions(ctx, access.ProjectRoles) }

// orgRoles are the org's roles, for the members page.
func orgRoles(ctx context.Context) []ui.Option { return roleOptions(ctx, access.OrgRoles) }

// inviteTargets are what an invitation into the org may give: a role on
// it, or a team.
func inviteTargets(ctx context.Context, teams []orgs.Team) []ui.Option {
	opts := []ui.Option{}
	for _, r := range access.OrgRoles {
		opts = append(opts, ui.Option{Value: "role:" + r, Label: roleName(ctx, r)})
	}
	for _, t := range teams {
		opts = append(opts, ui.Option{Value: "team:" + strconv.FormatInt(t.ID, 10), Label: i18n.T(ctx, "orgs.members.team", "team", t.Name)})
	}
	return opts
}

// choiceOptions are the members and teams a project's role can go to.
func choiceOptions(ctx context.Context, choices []PersonChoice) []ui.Option {
	opts := make([]ui.Option, 0, len(choices))
	for _, c := range choices {
		label := c.Name
		if c.Team {
			label = i18n.T(ctx, "orgs.members.team", "team", c.Name)
		}
		opts = append(opts, ui.Option{Value: c.Who, Label: label})
	}
	return opts
}

// memberOptions are the org's members not on the team.
func memberOptions(members []orgs.Member, onTeam []string, users map[string]models.User) []ui.Option {
	opts := []ui.Option{}
	for _, m := range members {
		in := false
		for _, id := range onTeam {
			in = in || id == m.UserID
		}
		if !in {
			opts = append(opts, ui.Option{Value: m.UserID, Label: users[m.UserID].Name})
		}
	}
	return opts
}

// invitationTarget describes what an invitation gives.
func invitationTarget(ctx context.Context, inv orgs.Invitation, teams []orgs.Team) string {
	if inv.TeamID != nil {
		for _, t := range teams {
			if t.ID == *inv.TeamID {
				return i18n.T(ctx, "orgs.members.team", "team", t.Name)
			}
		}
		return i18n.T(ctx, "orgs.members.a_team")
	}
	names := make([]string, 0, len(inv.Roles))
	for _, r := range inv.Roles {
		names = append(names, roleName(ctx, r))
	}
	if inv.Scope != "" && rbac.Scope(inv.Scope).Kind() == "project" {
		return i18n.T(ctx, "orgs.members.on_project", "roles", strings.Join(names, ", "))
	}
	return strings.Join(names, ", ")
}

// invitedTarget describes what an invitation to the user gives.
func invitedTarget(ctx context.Context, inv orgs.Invited) string {
	if inv.Team != "" {
		return i18n.T(ctx, "orgs.members.team", "team", inv.Team)
	}
	return invitationTarget(ctx, inv.Invitation, nil)
}

// changeStep is what a pending change waits for, in words.
func changeStep(ctx context.Context, c *orgs.Change) string {
	return i18n.T(ctx, "orgs.change."+c.Kind+"."+c.State)
}

// userName is a user's name, or their ID if they are gone.
func userName(users map[string]models.User, id string) string {
	if u, ok := users[id]; ok {
		return u.Name
	}
	return id
}
