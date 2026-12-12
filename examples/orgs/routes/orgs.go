// SPDX-License-Identifier: Apache-2.0

package routes

import (
	"net/http"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/session"
	"anetos.dev/anetos/web"
	"anetos.dev/anetos/web/ratelimit"

	"anetos.dev/anetos/examples/orgs/app/handlers"
	"anetos.dev/anetos/examples/orgs/app/models"
)

// Orgs adds the routes of organizations: a user's orgs, invitations and
// transfer offers outside any org; inside one (/orgs/{org}/…, o.Group),
// its projects and tasks, members, teams and settings; and the API's
// routes for tokens, in an org too (/api/orgs/{org}/…).
func Orgs(r *web.Router, sessions *session.Manager, a *auth.Auth[*models.User], o *orgs.Orgs) {
	pages := r.Group("", sessions.Middleware, web.CSRF(), a.Middleware)

	// region: links
	// An invitation's link: the page reads the token after # and posts
	// it, so it stays out of logs. The routes taking a token are
	// rate-limited per client and answer with no-store and no-referrer;
	// declining needs only the link, accepting a login.
	invite := handlers.Invitations{Auth: a}
	links := pages.With(noStore)
	tokens := links.With(ratelimit.Middleware("invitations", ratelimit.PerMinute(10), ratelimit.PerHour(100)))
	links.Get("/invitations", invite.LinkPage).Name("invitations.link")
	tokens.Post("/invitations/open", web.H(invite.Open)).Name("invitations.open")
	tokens.Post("/invitations/decline", web.H(invite.DeclineLink)).Name("invitations.decline-link")
	tokens.With(a.Require).Post("/invitations/accept", web.H(invite.AcceptLink)).Name("invitations.accept-link")
	// endregion

	loggedIn := pages.Group("", a.Require)

	// region: outside
	// Outside any org: the user's orgs, a new org, their invitations and
	// transfer offers, and the orgs they may restore.
	home := handlers.Orgs{Auth: a}
	loggedIn.Get("/orgs", home.Index).Name("orgs.index")
	loggedIn.Post("/orgs", web.H(home.Create)).Name("orgs.create")
	loggedIn.Post("/invitations/{id}/accept", web.H(invite.Accept)).Name("invitations.accept")
	loggedIn.Post("/invitations/{id}/decline", web.H(invite.Decline)).Name("invitations.decline")
	loggedIn.Post("/transfers/{id}/accept", web.H(home.AcceptTransfer)).Name("transfers.accept")
	loggedIn.Post("/transfers/{id}/cancel", web.H(home.CancelOffer)).Name("transfers.cancel")
	loggedIn.Post("/deleted-orgs/{id}/restore", web.H(home.Restore)).Name("orgs.restore")
	// endregion

	// region: in-org
	// In an org: o.Group finds it from the path and lets in its members
	// only (404 for anyone else). Route URLs fill {org} from the current
	// org: web.URL(ctx, "projects.index") is /orgs/acme/projects.
	in := o.Group(loggedIn)
	projects := handlers.Projects{Auth: a}
	in.Get("/projects", web.H(projects.Index)).Name("projects.index")
	in.Get("/projects/new", projects.New).Name("projects.new")
	in.Post("/projects", web.H(projects.Create)).Name("projects.create")
	in.Get("/projects/{id}", web.H(projects.Show)).Name("projects.show")
	in.Get("/projects/{id}/edit", web.H(projects.Edit)).Name("projects.edit")
	in.Put("/projects/{id}", web.H(projects.Update)).Name("projects.update")
	in.Delete("/projects/{id}", web.H(projects.Delete)).Name("projects.delete")
	in.Post("/projects/{id}/tasks", web.H(projects.CreateTask)).Name("tasks.create")
	in.Put("/projects/{id}/tasks/{task}", web.H(projects.UpdateTask)).Name("tasks.update")
	in.Delete("/projects/{id}/tasks/{task}", web.H(projects.DeleteTask)).Name("tasks.delete")
	in.Post("/projects/{id}/people", web.H(projects.Give)).Name("projects.people.give")
	in.Post("/projects/{id}/people/remove", web.H(projects.TakeAway)).Name("projects.people.remove")
	in.Post("/projects/{id}/invitations", web.H(projects.Invite)).Name("projects.invite")
	// A token works without the browser: the password again first.
	in.With(a.RequireConfirmed).Post("/projects/{id}/tokens", web.H(projects.CreateToken)).Name("projects.tokens.create")
	// endregion

	members := handlers.Members{Auth: a}
	in.Get("/members", members.Index).Name("members.index")
	in.Put("/members/{user}", web.H(members.SetRole)).Name("members.update")
	in.Delete("/members/{user}", web.H(members.Remove)).Name("members.remove")
	in.Post("/leave", members.Leave).Name("orgs.leave")
	in.Post("/invitations", web.H(members.Invite)).Name("invitations.create")
	in.Post("/invitations/{id}/resend", web.H(members.Resend)).Name("invitations.resend")
	in.Delete("/invitations/{id}", web.H(members.Revoke)).Name("invitations.revoke")

	teams := handlers.Teams{}
	in.Get("/teams", teams.Index).Name("teams.index")
	in.Post("/teams", web.H(teams.Create)).Name("teams.create")
	in.Get("/teams/{id}", web.H(teams.Show)).Name("teams.show")
	in.Put("/teams/{id}", web.H(teams.Rename)).Name("teams.update")
	in.Delete("/teams/{id}", web.H(teams.Delete)).Name("teams.delete")
	in.Post("/teams/{id}/members", web.H(teams.AddMember)).Name("teams.members.add")
	in.Delete("/teams/{id}/members/{user}", web.H(teams.RemoveMember)).Name("teams.members.remove")

	// region: changes
	// The org's settings: its name, and its transfer and deletion, each
	// step taking the password (and the two-factor code) in its request.
	settings := handlers.Settings{Auth: a}
	in.Get("/settings", settings.Show).Name("orgs.settings")
	in.Put("/settings", web.H(settings.Rename)).Name("orgs.rename")
	in.Post("/transfer", web.H(settings.StartTransfer)).Name("orgs.transfer")
	in.Post("/transfer/confirm", web.H(settings.ConfirmTransfer)).Name("orgs.transfer.confirm")
	in.Post("/change/approve", web.H(settings.Approve)).Name("orgs.change.approve")
	in.Post("/change/cancel", settings.Cancel).Name("orgs.change.cancel")
	in.Post("/delete", web.H(settings.StartDeletion)).Name("orgs.delete")
	// endregion

	// region: api
	// The API, with tokens: a token limited to a project
	// (projects.tokens.create) works only in its org's routes, and sees
	// that project and its tasks there.
	api := o.Group(r.Group("/api", a.TokenMiddleware, a.Require))
	api.Get("/projects/{id}/tasks", web.H(handlers.ListTasks)).Name("api.tasks.index")
	api.Post("/projects/{id}/tasks", web.H(handlers.AddTask)).Name("api.tasks.create")
	// endregion
}

// noStore keeps an invitation's pages, which hold its token, out of
// caches and referrers.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
