// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"net/http"

	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/validate"
	"anetos.dev/anetos/web"

	"anetos.dev/anetos/examples/orgs/views"
)

// Teams serves an org's teams: groups of its members, given roles on its
// projects together. Their owners and admins manage them
// (orgs.ManageTeams).
type Teams struct{}

// Index lists the org's teams.
func (Teams) Index(c *web.Ctx) error {
	org, err := current(c)
	if err != nil {
		return err
	}
	teams, err := orgs.Teams(c, org)
	if err != nil {
		return err
	}
	return c.Render(http.StatusOK, views.TeamsPage(teams))
}

// TeamInput is a team's name.
type TeamInput struct {
	ID   int64  `path:"id"` // when renaming
	Name string `json:"name" label:"teams.labels.name" validate:"required|max:100"`
}

// manageTeams checks that the user may manage the org's teams.
func manageTeams(c *web.Ctx) (*orgs.Org, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	return org, rbac.AuthorizeIn(c, org.Scope(), orgs.ManageTeams)
}

// region: team-check

// manageTeam checks that the user may manage the org's team id: it must
// be the org's (another org's is "not found", before rbac's check could
// say "forbidden" and tell that it exists), and the user must hold what
// it gives, as no one gives more than they have (rbac.AuthorizeGroup).
func manageTeam(c *web.Ctx, id int64) (*orgs.Org, error) {
	org, err := manageTeams(c)
	if err != nil {
		return nil, err
	}
	if _, err := orgs.FindTeam(c, org, id); err != nil {
		return nil, err
	}
	return org, rbac.AuthorizeGroup(c, id)
}

// endregion

// region: create-team

// Create creates a team in the org.
func (Teams) Create(c *web.Ctx, in TeamInput) (web.Responder, error) {
	org, err := manageTeams(c)
	if err != nil {
		return nil, err
	}
	team, err := orgs.CreateTeam(c, org, in.Name)
	if err != nil {
		return nil, formError(c, err)
	}
	return web.RedirectRoute("teams.show", team.ID), nil
}

// endregion

// TeamID is a team of the org: /teams/{id}.
type TeamID struct {
	ID int64 `path:"id"`
}

// Show shows a team and its members, with the org's other members to add.
func (Teams) Show(c *web.Ctx, in TeamID) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	team, err := orgs.FindTeam(c, org, in.ID) // another org's team: not found
	if err != nil {
		return nil, err
	}
	onTeam, err := orgs.TeamMembers(c, org, team.ID)
	if err != nil {
		return nil, err
	}
	members, err := orgs.Members(c, org)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.UserID)
	}
	users, err := usersByID(c, ids)
	if err != nil {
		return nil, err
	}
	return web.Render(views.TeamPage(*team, onTeam, members, users)), nil
}

// Rename renames a team.
func (Teams) Rename(c *web.Ctx, in TeamInput) (web.Responder, error) {
	org, err := manageTeams(c)
	if err != nil {
		return nil, err
	}
	if err := orgs.RenameTeam(c, org, in.ID, in.Name); err != nil {
		return nil, formError(c, err)
	}
	return web.RedirectRoute("teams.show", in.ID), nil
}

// Delete deletes a team: its members lose the roles it gave them.
func (Teams) Delete(c *web.Ctx, in TeamID) (web.Responder, error) {
	org, err := manageTeam(c, in.ID)
	if err != nil {
		return nil, err
	}
	if err := orgs.DeleteTeam(c, org, in.ID); err != nil {
		return nil, err
	}
	c.Session().Flash("status", i18n.T(c, "teams.deleted"))
	return web.RedirectRoute("teams.index"), nil
}

// TeamMemberInput adds a member of the org to a team.
type TeamMemberInput struct {
	ID   int64  `path:"id"`
	User string `json:"user" validate:"required|max:40"`
}

// region: add-to-team

// AddMember adds a member of the org to the team: they get the team's
// roles. Only the org's members join teams; others are invited.
func (Teams) AddMember(c *web.Ctx, in TeamMemberInput) (web.Responder, error) {
	org, err := manageTeam(c, in.ID)
	if err != nil {
		return nil, err
	}
	if err := orgs.AddToTeam(c, org, in.ID, in.User); err != nil {
		if errors.Is(err, orgs.ErrNotMember) {
			return nil, validate.Fail("user", i18n.T(c, "orgs.errors.not_member"))
		}
		return nil, err
	}
	return web.RedirectRoute("teams.show", in.ID), nil
}

// endregion

// TeamMemberPath is a member of a team: /teams/{id}/members/{user}.
type TeamMemberPath struct {
	ID   int64  `path:"id"`
	User string `path:"user"`
}

// RemoveMember takes a member out of the team.
func (Teams) RemoveMember(c *web.Ctx, in TeamMemberPath) (web.Responder, error) {
	org, err := manageTeam(c, in.ID)
	if err != nil {
		return nil, err
	}
	if err := orgs.RemoveFromTeam(c, org, in.ID, in.User); err != nil {
		return nil, err
	}
	return web.RedirectRoute("teams.show", in.ID), nil
}
