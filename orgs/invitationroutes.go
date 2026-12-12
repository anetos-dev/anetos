// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"net/http"
	"time"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/web"
	"anetos.dev/anetos/web/ratelimit"
)

// InvitationLink is an invitation's token, from its link.
type InvitationLink struct {
	// Token is the token in the invitation's link.
	Token string `json:"token" validate:"required|max:100"`
}

// InvitationRef names an invitation: by its link's token, or by its ID
// for one listed to the user (GET /invitations).
type InvitationRef struct {
	// Token is the token in the invitation's link.
	Token string `json:"token,omitempty" validate:"required_without:id|max:100"`
	// ID is the invitation's ID, from the user's list.
	ID *int64 `json:"id,omitempty" validate:"min:1"`
}

// InvitationView is an invitation as the invited person sees it.
type InvitationView struct {
	// ID is the invitation's ID.
	ID int64 `json:"id"`
	// Org is the org it invites into.
	Org OrgRef `json:"org"`
	// Email is the address invited.
	Email string `json:"email"`
	// Roles are the roles it gives; none for a team.
	Roles []string `json:"roles"`
	// Resource is the resource the roles are on ("project:7"); "" for the
	// org.
	Resource string `json:"resource,omitempty"`
	// Team is the team it adds to; "" for roles.
	Team string `json:"team,omitempty"`
	// InvitedBy is the inviter's name, when the app gives names.
	InvitedBy string `json:"invited_by,omitempty"`
	// ExpiresAt is when it stops working.
	ExpiresAt time.Time `json:"expires_at"`
}

// OrgRef is an org, as invitations show it.
type OrgRef struct {
	// Slug names the org in URLs.
	Slug string `json:"slug"`
	// Name is the org's name.
	Name string `json:"name"`
}

// InvitationList is the user's pending invitations.
type InvitationList struct {
	// Invitations are the invitations, newest first.
	Invitations []InvitationView `json:"invitations"`
}

func viewOf(in *Invited) InvitationView {
	v := InvitationView{ID: in.Invitation.ID, Org: OrgRef{Slug: in.Org.Slug, Name: in.Org.Name}, Email: in.Invitation.Email,
		Roles: in.Invitation.Roles, Team: in.Team, InvitedBy: in.Inviter.Name, ExpiresAt: in.Invitation.ExpiresAt}
	if v.Roles == nil {
		v.Roles = []string{}
	}
	if s := rbac.Scope(in.Invitation.Scope); s != "" && s != in.Org.Scope() {
		v.Resource = string(s.Last())
	}
	return v
}

// InvitationRoutes adds the endpoints the page of an invitation's link
// calls (an SPA's, or a page's script), under r:
//
//   - POST /invitations/lookup {token}: the invitation, to show (no login).
//   - POST /invitations/accept {token} or {id}: accepts it for the
//     logged-in user ([AcceptInvitation], [AcceptInvitationByID]); answers
//     the org.
//   - POST /invitations/decline {token} or {id}: declines it (204).
//   - GET /invitations: the logged-in user's pending invitations
//     ([InvitationsFor]).
//
// The token is sent in the body, never in a URL. The POSTs are limited
// to 10 a minute and 100 an hour per client IP address (package web/ratelimit,
// which needs the app's cache); every answer is "Referrer-Policy:
// no-referrer" and "Cache-Control: no-store". Put r after the auth
// middleware (the session's, with web.CSRF, or auth's TokenMiddleware),
// not behind auth's Require: looking up and declining need no login.
//
//	o.InvitationRoutes(api) // /api/v1/invitations/…
func (o *Orgs) InvitationRoutes(r *web.Router) {
	g := r.With(noReferrer)
	limited := g.With(ratelimit.Middleware("orgs.invitations", ratelimit.PerMinute(10), ratelimit.PerHour(100)))
	limited.Post("/invitations/lookup", web.H(lookupInvitation)).Name("orgs.invitations.lookup").
		Public("the invitation's token is the credential")
	limited.Post("/invitations/accept", web.H(acceptInvitation)).Name("orgs.invitations.accept").
		Public("the handler requires a logged-in user whose address is the invited one")
	limited.Post("/invitations/decline", web.H(declineInvitation)).Name("orgs.invitations.decline").
		Public("the invitation's token, or a logged-in user whose address is the invited one")
	g.Get("/invitations", web.H(listInvitations)).Name("orgs.invitations.index")
}

// noReferrer keeps the answers out of referrers and caches.
func noReferrer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func lookupInvitation(c *web.Ctx, in InvitationLink) (InvitationView, error) {
	inv, err := LookupInvitation(c, in.Token)
	if err != nil {
		return InvitationView{}, err
	}
	return viewOf(inv), nil
}

func acceptInvitation(c *web.Ctx, in InvitationRef) (OrgRef, error) {
	var org *Org
	var err error
	if in.Token != "" {
		org, err = AcceptInvitation(c, in.Token)
	} else {
		org, err = AcceptInvitationByID(c, *in.ID)
	}
	if err != nil {
		return OrgRef{}, err
	}
	return OrgRef{Slug: org.Slug, Name: org.Name}, nil
}

func declineInvitation(c *web.Ctx, in InvitationRef) (web.Empty, error) {
	if in.Token != "" {
		return web.Empty{}, DeclineInvitation(c, in.Token)
	}
	return web.Empty{}, DeclineInvitationByID(c, *in.ID)
}

func listInvitations(c *web.Ctx, _ struct{}) (InvitationList, error) {
	user, err := auth.CurrentID(c)
	if err != nil {
		return InvitationList{}, err
	}
	invs, err := InvitationsFor(c, user)
	if err != nil {
		return InvitationList{}, err
	}
	out := InvitationList{Invitations: make([]InvitationView, 0, len(invs))}
	for i := range invs {
		out.Invitations = append(out.Invitations, viewOf(&invs[i]))
	}
	return out, nil
}
