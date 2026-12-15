// SPDX-License-Identifier: Apache-2.0

package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/web"
)

// Orgs adds the app's organizations (package orgs) as the resource
// "orgs", for site staff: the list of every org (searched by name and
// slug, filtered by kind and status), and an org's page with its members
// and their roles, its teams, its pending invitations and its pending
// transfer or deletion, a deleted org's grace and its restoring. Staff
// act where support needs to: they rename an org, change a member's role
// or remove them, add members to a team or take them off, resend or
// revoke invitations, cancel a pending transfer or deletion, and restore a
// deleted org. They never start a transfer or a deletion: those are the
// owners'.
//
// Its pages need admin.orgs.view, its actions admin.orgs.update, and both
// [orgs.EnterAny]: staff act in the org with their own grants (EnterAny
// gives them their global roles' permissions there), so each action also
// takes the org's permission given globally (orgs.Manage to rename,
// orgs.ManageMembers, orgs.ManageTeams, orgs.InviteMembers, orgs.Delete
// to restore, orgs.Delete or orgs.Transfer to cancel). Package orgs
// records them as it records owners, and as a staff entry once per
// session, org and user.
// Making someone an owner, or unmaking or removing one, takes the staff
// member's password (and two-factor code) in that request, as an owner's in the
// app's pages; the org keeps an owner (orgs.ErrLastOwner), and a personal
// org its user.
//
// With [Users], a user's page lists their orgs, linked to these pages.
// It returns an error without orgs.New and, as [Add] does, after
// [Panel.Mount] or when a resource "orgs" was added already.
func Orgs(p *Panel) error {
	if _, ok := lookupOrgs(p.app); !ok {
		return errors.New("admin: Orgs needs the app's organizations: call orgs.New first")
	}
	oa := &orgAdmin{p: p}
	cols := []Column[orgs.Org]{
		TextColumn[orgs.Org]("name", "Name"),
		TextColumn[orgs.Org]("slug", "Slug"),
		{Label: "Kind", Value: orgKind},
		{Label: "Status", Value: orgStatus},
		{Label: "Created", Column: "created_at", Sortable: true},
	}
	r := Resource[orgs.Org, struct{}]{
		Name:        "orgs",
		Label:       "Organization",
		PluralLabel: "Organizations",
		Columns:     cols,
		Details:     cols,
		Search:      []string{"name", "slug"},
		Filters: []Filter[orgs.Org]{
			{Name: "kind", Label: "Kind", Choices: []Choice{{"shared", "Shared"}, {"personal", "Personal"}},
				Apply: func(q *db.Q[orgs.Org], v string) *db.Q[orgs.Org] {
					if v == "personal" {
						return q.Where(db.C("personal_for").NotNull())
					}
					return q.Where(db.C("personal_for").IsNull())
				}},
			{Name: "status", Label: "Status", Choices: []Choice{{"live", "In use"}, {"deleted", "Deleted"}},
				Apply: func(q *db.Q[orgs.Org], v string) *db.Q[orgs.Org] {
					if v == "deleted" {
						return q.Where(db.C("deleted_at").NotNull())
					}
					return q.Where(db.C("deleted_at").IsNull())
				}},
		},
		Sort:        "name",
		RecordTitle: func(o orgs.Org) string { return o.Name },
		NoCreate:    true,
		NoDelete:    true,
	}
	res, err := build(p, r)
	if err != nil {
		return err
	}
	res.in.staff = true
	oa.res = res
	res.hooks = hooks[orgs.Org]{sections: oa.sections, routes: oa.routes}
	p.orgsName = r.Name
	return p.add(res)
}

func orgKind(o orgs.Org) any {
	if o.IsPersonal() {
		return "Personal"
	}
	return "Shared"
}

func orgStatus(o orgs.Org) any {
	if o.DeletedAt == nil {
		return "In use"
	}
	if o.PurgeAt != nil {
		return "Deleted: purged on " + o.PurgeAt.UTC().Format("2006-01-02")
	}
	return "Deleted"
}

// orgAdmin is the orgs resource's pages and actions.
type orgAdmin struct {
	p   *Panel
	res *res[orgs.Org, struct{}]
}

// orgRoles are the roles given on an org (rbac.Role.In has orgs.Kind):
// its owner, its admin, then the app's, by name.
func orgRoles(ctx context.Context) ([]rbac.Role, error) {
	roles, err := rbac.Roles(ctx)
	if err != nil {
		return nil, err
	}
	var out []rbac.Role
	for _, r := range roles {
		if slices.Contains(r.In, orgs.Kind) {
			out = append(out, r)
		}
	}
	rank := func(r rbac.Role) int {
		switch r.Name {
		case orgs.OwnerRole:
			return 0
		case orgs.AdminRole:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b rbac.Role) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

// The org page's views.
type (
	orgInfoView struct {
		CSRF                          string
		CreatedBy, Personal           string
		CreatedByURL                  string
		Deleted                       bool
		DeletedOn, DeletedBy, PurgeOn string
		DeletedByURL                  string
		RestoreURL                    string
		RenameURL, Name               string
	}
	orgMemberView struct {
		User, Name, URL string
		Roles           string
		Owner           bool
		Joined          string
		RemoveURL       string
	}
	orgMembersView struct {
		CSRF    string
		Members []orgMemberView
		Roles   []Choice
		RoleURL string
	}
	orgTeamMemberView struct {
		Name, URL, RemoveURL string
	}
	orgTeamView struct {
		Name       string
		Members    []orgTeamMemberView
		Candidates []Choice
		AddURL     string
	}
	orgTeamsView struct {
		CSRF  string
		Teams []orgTeamView
	}
	orgInvitationView struct {
		Email, Gives, InvitedBy, Expires string
		ResendURL, RevokeURL             string
	}
	orgInvitationsView struct {
		CSRF        string
		Invitations []orgInvitationView
	}
	orgChangeView struct {
		CSRF                     string
		Kind, What               string
		Step, StartedBy, To, Due string
		Expires                  string
		CancelURL                string
	}
)

// userNames names users by ID, and links to their pages with the users
// resource.
type userNames struct {
	names map[string]string
	url   func(id string) string
}

func (u userNames) name(id string) string {
	if n := u.names[id]; n != "" {
		return n
	}
	return "User " + id
}

func (u userNames) link(id string) string {
	if u.url == nil || id == "" {
		return ""
	}
	return u.url(id)
}

func (oa *orgAdmin) users(ctx context.Context, ids []string) (userNames, error) {
	u := userNames{names: map[string]string{}}
	if oa.p.userLabels == nil {
		return u, nil
	}
	var err error
	if u.names, err = oa.p.userLabels(ctx, ids); err != nil {
		return u, err
	}
	if res, ok := oa.p.byName[oa.p.usersName]; ok && rbac.Can(ctx, res.info().perm("view")) {
		u.url = func(id string) string { return oa.p.base + "/" + oa.p.usersName + "/" + id }
	}
	return u, nil
}

func (oa *orgAdmin) sections(c *web.Ctx, row orgs.Org) ([]section, error) {
	base := oa.res.url("/" + oa.res.keyText(row))
	csrf := csrfToken(c)
	may := oa.res.can(c, "update")
	ids := []string{row.CreatedBy, row.DeletedBy}
	if row.PersonalFor != nil {
		ids = append(ids, *row.PersonalFor)
	}
	var (
		members []orgs.Member
		teams   []orgs.Team
		onTeam  = map[int64][]string{}
		invs    []orgs.Invitation
		change  *orgs.Change
		ctx     context.Context = c
	)
	if row.DeletedAt == nil {
		var err error
		// In the org as staff (recorded), so its pending invitations and
		// change may be read.
		if ctx, err = orgs.Enter(c, &row); err != nil {
			return nil, err
		}
		if members, err = orgs.Members(ctx, &row); err != nil {
			return nil, err
		}
		if teams, err = orgs.Teams(ctx, &row); err != nil {
			return nil, err
		}
		for _, t := range teams {
			if onTeam[t.ID], err = orgs.TeamMembers(ctx, &row, t.ID); err != nil {
				return nil, err
			}
		}
		if invs, err = orgs.Invitations(ctx, &row); err != nil {
			return nil, err
		}
		switch ch, err := orgs.PendingChange(ctx, &row); {
		case errors.Is(err, orgs.ErrNoChange):
		case err != nil:
			return nil, err
		default:
			change = ch
			ids = append(ids, ch.StartedBy, ch.To)
		}
		for _, m := range members {
			ids = append(ids, m.UserID)
		}
		for _, inv := range invs {
			ids = append(ids, inv.InvitedBy)
		}
	}
	u, err := oa.users(c, ids)
	if err != nil {
		return nil, err
	}

	info := orgInfoView{CSRF: csrf, CreatedBy: u.name(row.CreatedBy), CreatedByURL: u.link(row.CreatedBy), Name: row.Name}
	if row.PersonalFor != nil {
		info.Personal = u.name(*row.PersonalFor)
	}
	if row.DeletedAt != nil {
		info.Deleted, info.DeletedOn = true, timeText(c, *row.DeletedAt)
		info.DeletedBy, info.DeletedByURL = u.name(row.DeletedBy), u.link(row.DeletedBy)
		if row.DeletedBy == "" {
			info.DeletedBy = "Nobody (its last member's account was deleted)"
		}
		if row.PurgeAt != nil {
			info.PurgeOn = timeText(c, *row.PurgeAt)
			if may && !row.IsPersonal() && anetos.Now(c).Before(*row.PurgeAt) {
				info.RestoreURL = base + "/restore"
			}
		}
	} else if may {
		info.RenameURL = base + "/rename"
	}
	body, err := part("org", info)
	if err != nil {
		return nil, err
	}
	out := []section{{"Organization", body}}
	if row.DeletedAt != nil {
		return out, nil
	}

	roles, err := orgRoles(ctx)
	if err != nil {
		return nil, err
	}
	titles := map[string]string{}
	mv := orgMembersView{CSRF: csrf}
	for _, r := range roles {
		titles[r.Name] = r.DisplayName()
		// Only the roles the staff member may give (as on a user's page).
		if may && rbac.AuthorizeRole(ctx, row.Scope(), r.Name) == nil {
			mv.Roles = append(mv.Roles, Choice{r.Name, r.DisplayName()})
		}
	}
	if len(mv.Roles) > 0 && len(members) > 0 {
		mv.RoleURL = base + "/members/role"
	}
	for _, m := range members {
		v := orgMemberView{User: m.UserID, Name: u.name(m.UserID), URL: u.link(m.UserID), Joined: timeText(c, m.JoinedAt)}
		// Every role they have on the org, in the roles' order.
		var names []string
		for _, r := range roles {
			if slices.Contains(m.Roles, r.Name) {
				names = append(names, titles[r.Name])
			}
		}
		for _, r := range m.Roles {
			if _, ok := titles[r]; !ok {
				names = append(names, r)
			}
		}
		v.Roles = strings.Join(names, ", ")
		if v.Roles == "" {
			v.Roles = "None on the org (a resource's or a team's)"
		}
		v.Owner = slices.Contains(m.Roles, orgs.OwnerRole)
		if may && (row.PersonalFor == nil || *row.PersonalFor != m.UserID) {
			v.RemoveURL = base + "/members/" + url.PathEscape(m.UserID) + "/remove"
		}
		mv.Members = append(mv.Members, v)
	}
	if body, err = part("orgmembers", mv); err != nil {
		return nil, err
	}
	out = append(out, section{"Members", body})

	tv := orgTeamsView{CSRF: csrf}
	for _, t := range teams {
		team := orgTeamView{Name: t.Name}
		tbase := base + "/teams/" + strconv.FormatInt(t.ID, 10)
		for _, id := range onTeam[t.ID] {
			mv := orgTeamMemberView{Name: u.name(id), URL: u.link(id)}
			if may {
				mv.RemoveURL = tbase + "/members/" + url.PathEscape(id) + "/remove"
			}
			team.Members = append(team.Members, mv)
		}
		if may {
			for _, m := range members {
				if !slices.Contains(onTeam[t.ID], m.UserID) {
					team.Candidates = append(team.Candidates, Choice{m.UserID, u.name(m.UserID)})
				}
			}
			if len(team.Candidates) > 0 {
				team.AddURL = tbase + "/members"
			}
		}
		tv.Teams = append(tv.Teams, team)
	}
	if body, err = part("orgteams", tv); err != nil {
		return nil, err
	}
	out = append(out, section{"Teams", body})

	teamNames := map[int64]string{}
	for _, t := range teams {
		teamNames[t.ID] = t.Name
	}
	iv := orgInvitationsView{CSRF: csrf}
	for _, inv := range invs {
		v := orgInvitationView{Email: inv.Email, InvitedBy: u.name(inv.InvitedBy), Expires: timeText(c, inv.ExpiresAt),
			Gives: gives(inv, titles, teamNames)}
		if may {
			ibase := base + "/invitations/" + strconv.FormatInt(inv.ID, 10)
			if anetos.Now(c).Before(inv.ExpiresAt) {
				v.ResendURL = ibase + "/resend"
			}
			v.RevokeURL = ibase + "/revoke"
		}
		iv.Invitations = append(iv.Invitations, v)
	}
	if body, err = part("orginvitations", iv); err != nil {
		return nil, err
	}
	out = append(out, section{"Invitations", body})

	// Its records, of the org-owned resources the staff member may view
	// (D557).
	var records []orgRecordsView
	for _, res := range oa.p.res {
		if or, ok := res.(ownedResource); ok {
			v, err := or.orgRecords(c, &row)
			if err != nil {
				return nil, err
			}
			if v != nil {
				records = append(records, *v)
			}
		}
	}
	if len(records) > 0 {
		if body, err = part("orgrecords", records); err != nil {
			return nil, err
		}
		out = append(out, section{"Records", body})
	}

	if change != nil {
		cv := orgChangeView{CSRF: csrf, Kind: changeKind(change.Kind), What: strings.ToLower(changeKind(change.Kind)), Step: changeStep(change.State),
			StartedBy: u.name(change.StartedBy), Expires: timeText(c, change.ExpiresAt)}
		if change.To != "" {
			cv.To = u.name(change.To)
		}
		if change.DueAt != nil {
			cv.Due = timeText(c, *change.DueAt)
		}
		if may {
			cv.CancelURL = base + "/change/cancel"
		}
		if body, err = part("orgchange", cv); err != nil {
			return nil, err
		}
		out = append(out, section{"Pending change", body})
	}
	return out, nil
}

// gives says what an invitation gives: roles on the org or on one of its
// resources, or a team.
func gives(inv orgs.Invitation, titles map[string]string, teams map[int64]string) string {
	if inv.TeamID != nil {
		if n, ok := teams[*inv.TeamID]; ok {
			return "The team " + n
		}
		return "A team"
	}
	names := make([]string, len(inv.Roles))
	for i, r := range inv.Roles {
		names[i] = r
		if t := titles[r]; t != "" {
			names[i] = t
		}
	}
	s := strings.Join(names, ", ")
	if last := inv.Scope[strings.LastIndex(inv.Scope, "/")+1:]; inv.Scope != "" && !strings.HasPrefix(last, orgs.Kind+":") {
		s += " on " + last
	}
	return s
}

func changeKind(kind string) string {
	if kind == orgs.ChangeTransfer {
		return "Transfer"
	}
	return "Deletion"
}

func changeStep(state string) string {
	switch state {
	case orgs.AwaitingApproval:
		return "Waiting for another owner's approval"
	case orgs.AwaitingAcceptance:
		return "Waiting for the new owner to accept"
	case orgs.AwaitingConfirmation:
		return "Accepted: waiting for its starter to confirm"
	case orgs.Waiting:
		return "Confirmed: it happens when it is due"
	}
	return state
}

func (oa *orgAdmin) routes(g *web.Router) {
	n := "admin." + oa.res.Name + "."
	update := g.With(rbac.Require(oa.res.in.perm("view"), oa.res.in.perm("update")))
	confirm := oa.p.confirmFirst
	update.Post("/{id}/rename", oa.rename).Name(n + "rename")
	update.Post("/{id}/restore", confirm(oa.restore)).Name(n + "restore")
	update.Post("/{id}/change/cancel", confirm(oa.cancelChange)).Name(n + "change.cancel")
	update.Post("/{id}/members/role", confirm(oa.setRole)).Name(n + "members.role")
	update.Post("/{id}/members/{user}/remove", confirm(oa.removeMember)).Name(n + "members.remove")
	update.Post("/{id}/teams/{team}/members", confirm(oa.addToTeam)).Name(n + "teams.add")
	update.Post("/{id}/teams/{team}/members/{user}/remove", confirm(oa.removeFromTeam)).Name(n + "teams.remove")
	update.Post("/{id}/invitations/{invitation}/resend", oa.resend).Name(n + "invitations.resend")
	update.Post("/{id}/invitations/{invitation}/revoke", confirm(oa.revoke)).Name(n + "invitations.revoke")
}

// enter loads the org of the request, in use, and enters it as the
// staff member; to is its page.
func (oa *orgAdmin) enter(c *web.Ctx) (ctx context.Context, org *orgs.Org, to string, err error) {
	row, err := oa.res.find(c, false)
	if err != nil {
		return nil, nil, "", err
	}
	to = oa.res.url("/" + oa.res.keyText(row))
	if row.DeletedAt != nil {
		return nil, nil, to, orgMessage("The organization is deleted: restore it first")
	}
	ctx, err = orgs.Enter(c, &row)
	return ctx, &row, to, err
}

// orgMessage is a refusal shown on the org's page.
type orgMessage string

func (m orgMessage) Error() string { return string(m) }

// orgFailed shows the errors that are the staff member's to fix on to.
func (oa *orgAdmin) orgFailed(c *web.Ctx, err error, to string) error {
	if to == "" {
		return err // no such org: its page's error (404)
	}
	var m orgMessage
	var sc interface{ HTTPStatus() int }
	switch {
	case errors.As(err, &m):
		return failed(c, string(m)+".", to)
	case errors.Is(err, auth.ErrNotReauthenticated):
		return failed(c, "Type your password (and two-factor code): making someone an owner, or unmaking or removing one, takes it.", to)
	case errors.Is(err, auth.ErrInvalidCredentials), errors.Is(err, auth.ErrInvalidCode):
		return failed(c, "The password or the code is wrong.", to)
	case errors.Is(err, auth.ErrTwoFactorRequired):
		return failed(c, "Type your two-factor code too.", to)
	case errors.Is(err, auth.ErrForbidden):
		return failed(c, "Your roles don't allow that in this organization.", to)
	case errors.Is(err, db.ErrNotFound):
		return failed(c, "It's no longer there: it changed meanwhile.", to)
	case errors.As(err, &sc) && sc.HTTPStatus() < http.StatusInternalServerError:
		msg := err.Error()
		for _, prefix := range []string{"orgs: ", "auth: ", "rbac: "} {
			msg = strings.TrimPrefix(msg, prefix)
		}
		return failed(c, strings.ToUpper(msg[:1])+msg[1:]+".", to)
	}
	if msg, ok := userError(err); ok {
		return failed(c, msg, to)
	}
	return err
}

func (oa *orgAdmin) rename(c *web.Ctx) error {
	ctx, org, to, err := oa.enter(c)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	name := c.Request().PostFormValue("name")
	if err := rbac.AuthorizeIn(ctx, org.Scope(), orgs.Manage); err != nil {
		return oa.orgFailed(c, err, to)
	}
	if err := orgs.Rename(ctx, org, name); err != nil {
		return oa.orgFailed(c, err, to)
	}
	return done(c, "Organization renamed.", to)
}

func (oa *orgAdmin) restore(c *web.Ctx) error {
	row, err := oa.res.find(c, false)
	if err != nil {
		return err
	}
	to := oa.res.url("/" + oa.res.keyText(row))
	if row.DeletedAt == nil {
		return failed(c, "The organization isn't deleted.", to)
	}
	switch err := orgs.Restore(c, &row); {
	case errors.Is(err, orgs.ErrNoOwner):
		return failed(c, "The organization has no owner left: restore it with the app's command, giving it one: orgs:restore --owner=<user-id> "+row.Slug+".", to)
	case errors.Is(err, db.ErrNotFound):
		return failed(c, "It can't be restored: its grace is over, it's a personal organization, or your roles don't allow it.", to)
	case err != nil:
		return oa.orgFailed(c, err, to)
	}
	return done(c, "Organization restored; its owners are emailed.", to)
}

func (oa *orgAdmin) cancelChange(c *web.Ctx) error {
	ctx, org, to, err := oa.enter(c)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	if err := orgs.CancelChange(ctx, org); errors.Is(err, orgs.ErrNoChange) {
		return failed(c, "It has no pending transfer or deletion any more.", to)
	} else if err != nil {
		return oa.orgFailed(c, err, to)
	}
	return done(c, "Canceled; its owners are emailed.", to)
}

// prove checks the staff member's password and code, when given, for a
// change that needs them: making or unmaking an owner, or removing one
// (orgs asks auth.Reauthenticated). Other changes ignore them: a
// password the browser filled in doesn't get in their way.
func (oa *orgAdmin) prove(c *web.Ctx, org *orgs.Org, user, role string) error {
	r := c.Request()
	pw, code := r.PostFormValue("password"), r.PostFormValue("code")
	if pw == "" && code == "" {
		return nil
	}
	if role != orgs.OwnerRole {
		given, err := rbac.GivenTo(c, user)
		if err != nil {
			return err
		}
		if !slices.Contains(given, rbac.Given{Scope: org.Scope(), Role: orgs.OwnerRole}) {
			return nil
		}
	}
	return oa.p.sec.reauthenticate(c, pw, code)
}

// member checks that user is a member of the org, and that the staff
// member may change them (only owners change owners).
func (oa *orgAdmin) member(ctx context.Context, org *orgs.Org, user string) error {
	if err := rbac.AuthorizeIn(ctx, org.Scope(), orgs.ManageMembers); err != nil {
		return err
	}
	ok, err := orgs.IsMember(ctx, org, user)
	if err != nil {
		return err
	}
	if !ok {
		return orgMessage("They aren't a member of the organization any more")
	}
	return rbac.AuthorizeRolesOf(ctx, org.Scope(), user)
}

func (oa *orgAdmin) setRole(c *web.Ctx) error {
	ctx, org, to, err := oa.enter(c)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	user, role := c.Request().PostFormValue("user"), c.Request().PostFormValue("role")
	roles, err := orgRoles(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(roles, func(r rbac.Role) bool { return r.Name == role }) {
		return failed(c, "Choose one of the organization's roles.", to)
	}
	if err := oa.member(ctx, org, user); err != nil {
		return oa.orgFailed(c, err, to)
	}
	if err := rbac.AuthorizeRole(ctx, org.Scope(), role); err != nil {
		return oa.orgFailed(c, err, to)
	}
	if err := oa.prove(c, org, user, role); err != nil {
		return oa.orgFailed(c, err, to)
	}
	if err := orgs.Sync(ctx, org, user, org.Scope(), role); err != nil {
		return oa.orgFailed(c, err, to)
	}
	return done(c, "Role saved.", to)
}

func (oa *orgAdmin) removeMember(c *web.Ctx) error {
	ctx, org, to, err := oa.enter(c)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	user := c.Param("user")
	if err := oa.member(ctx, org, user); err != nil {
		return oa.orgFailed(c, err, to)
	}
	if err := oa.prove(c, org, user, ""); err != nil {
		return oa.orgFailed(c, err, to)
	}
	if err := orgs.RemoveMember(ctx, org, user); err != nil {
		return oa.orgFailed(c, err, to)
	}
	return done(c, "Member removed.", to)
}

// team loads the org's team of the request, and checks the staff member
// may change its members (who get its roles: rbac.AuthorizeGroup).
func (oa *orgAdmin) team(ctx context.Context, c *web.Ctx, org *orgs.Org) (int64, error) {
	id, err := strconv.ParseInt(c.Param("team"), 10, 64)
	if err != nil {
		return 0, db.ErrNotFound
	}
	if _, err := orgs.FindTeam(ctx, org, id); err != nil {
		return 0, err
	}
	if err := rbac.AuthorizeIn(ctx, org.Scope(), orgs.ManageTeams); err != nil {
		return 0, err
	}
	return id, rbac.AuthorizeGroup(ctx, id)
}

func (oa *orgAdmin) addToTeam(c *web.Ctx) error {
	ctx, org, to, err := oa.enter(c)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	id, err := oa.team(ctx, c, org)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	user := c.Request().PostFormValue("user")
	if err := orgs.AddToTeam(ctx, org, id, user); err != nil {
		return oa.orgFailed(c, err, to)
	}
	return done(c, "Added to the team.", to)
}

func (oa *orgAdmin) removeFromTeam(c *web.Ctx) error {
	ctx, org, to, err := oa.enter(c)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	id, err := oa.team(ctx, c, org)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	if err := orgs.RemoveFromTeam(ctx, org, id, c.Param("user")); err != nil {
		return oa.orgFailed(c, err, to)
	}
	return done(c, "Taken off the team.", to)
}

func invitationID(c *web.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Param("invitation"), 10, 64)
	if err != nil {
		return 0, db.ErrNotFound
	}
	return id, nil
}

func (oa *orgAdmin) resend(c *web.Ctx) error {
	ctx, org, to, err := oa.enter(c)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	id, err := invitationID(c)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	inv, err := orgs.ResendInvitation(ctx, org, id)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	return done(c, fmt.Sprintf("Invitation sent again to %s.", inv.Email), to)
}

func (oa *orgAdmin) revoke(c *web.Ctx) error {
	ctx, org, to, err := oa.enter(c)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	id, err := invitationID(c)
	if err != nil {
		return oa.orgFailed(c, err, to)
	}
	if err := orgs.RevokeInvitation(ctx, org, id); err != nil {
		return oa.orgFailed(c, err, to)
	}
	return done(c, "Invitation revoked.", to)
}

// userOrgView is an org of a user, on their page.
type userOrgView struct {
	Name, URL, Role, Joined string
	Personal                bool
}

// userOrgs is the user's page's Organizations section (D551): their
// orgs with their role on each, for staff who may see the orgs pages.
func (p *Panel) userOrgs(ctx context.Context, userID string) (*section, error) {
	res, ok := p.byName[p.orgsName]
	if !ok || !rbac.Can(ctx, res.info().perm("view")) || !rbac.Can(ctx, orgs.EnterAny) {
		return nil, nil
	}
	list, err := orgs.Of(ctx, userID)
	if err != nil {
		return nil, err
	}
	roles, err := orgRoles(ctx)
	if err != nil {
		return nil, err
	}
	given, err := rbac.GivenTo(ctx, userID)
	if err != nil {
		return nil, err
	}
	joined, err := orgs.JoinedAt(ctx, userID)
	if err != nil {
		return nil, err
	}
	var views []userOrgView
	for _, o := range list {
		v := userOrgView{Name: o.Name, URL: p.base + "/" + p.orgsName + "/" + strconv.FormatInt(o.ID, 10),
			Personal: o.PersonalFor != nil && *o.PersonalFor == userID}
		var names []string
		for _, r := range roles {
			if slices.Contains(given, rbac.Given{Scope: o.Scope(), Role: r.Name}) {
				names = append(names, r.DisplayName())
			}
		}
		v.Role = strings.Join(names, ", ")
		if v.Role == "" {
			v.Role = "None on the org (a resource's or a team's)"
		}
		if t, ok := joined[o.ID]; ok {
			v.Joined = timeText(ctx, t)
		}
		views = append(views, v)
	}
	body, err := part("userorgs", views)
	if err != nil {
		return nil, err
	}
	return &section{"Organizations", body}, nil
}
