---
title: Invite people to an org
since: v0.8.0
group: "Organizations"
weight: 352
---

# Invite people to an org

Ask someone into an org by email, with a role on it, a role on one of
its projects, or a seat in a team.

The code here comes from [`examples/orgs`](../../../examples/orgs).

## Before you start

- Organizations set up as in [Add organizations](add-organizations.md),
  with the users' addresses given to the package (`o.SetContacts`,
  step 2 there): invitations go to addresses, and only a user with a
  verified address may invite.
- The mailer, and a queue to send the emails from
  ([Send email](mail.md), [Queues](queues.md)). Package `orgs` writes
  the email; its text is the framework's catalog, in the inviter's
  language.

## Steps

### 1. Invite into the org

`orgs.Invite` checks that the user holds `orgs.InviteMembers` where the
invitation gives something, may give it, and has a verified address;
then it stores the invitation and queues its email. A team is given
with `Target.TeamID`:

```go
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
```

(Copied from [`examples/orgs/app/handlers/members.go`](../../../examples/orgs/app/handlers/members.go), region `invite`.)

An invitation of an address that has one pending in the org replaces
it. Inviting an owner takes the password, as making one does.

### 2. Invite to one project

An invitation can give roles on a resource: the invitee joins the org
with those roles on that project only, a guest (no role on the org).
What else of the org's a guest sees is the app's: the generated pages
show them nothing else ([Organizations](../concepts/organizations.md)).
Whoever holds
`orgs.InviteMembers` on the project may send it, such as its lead
(the role holds it in [`app/access`](../../../examples/orgs/app/access/access.go)):

```go
// Invite invites someone to the project: they join the org with the role
// on this project only. orgs.Invite checks that the user may invite there
// (the lead role has orgs.InviteMembers on its project) and give the
// role.
func (Projects) Invite(c *web.Ctx, in InviteInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	project, err := db.Find[models.Project](c, in.ID)
	if err != nil {
		return nil, err
	}
	target := orgs.Target{Scope: project.Scope(), Roles: []string{in.Role}}
	if _, err := orgs.Invite(c, org, in.Email, target); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.invited", "email", in.Email))
	return web.RedirectRoute("projects.show", project.ID), nil
}
```

(Copied from [`examples/orgs/app/handlers/projects.go`](../../../examples/orgs/app/handlers/projects.go), region `invite-project`.)

### 3. Open the link

The email links to `ORGS_INVITE_URL`, by default `/invitations#<token>`.
The token is after `#`, which browsers don't send, so it stays out of
access logs and referrers. The page posts it:

```templ
// InvitationLinkPage is where an invitation's email links: its script
// (public/static/invitation.js) posts the token after # (which browsers
// don't send) and takes it out of the address bar.
templ InvitationLinkPage() {
	@Layout(i18n.T(ctx, "orgs.link.title")) {
		@ui.Narrow() {
			<h1>{ i18n.T(ctx, "orgs.link.title") }</h1>
			@ui.Form(web.MustURL(ctx, "invitations.open"), "POST", templ.Attributes{"id": "invitation"}) {
				<input type="hidden" name="token" id="token"/>
				<noscript>{ i18n.T(ctx, "orgs.link.noscript") }</noscript>
			}
			<p id="no-token" hidden>{ i18n.T(ctx, "orgs.link.no_token") }</p>
			<script src={ public.Assets.URL("invitation.js") } defer></script>
		}
	}
}
```

(Copied from [`examples/orgs/views/orgs.templ`](../../../examples/orgs/views/orgs.templ), region `link-page`.)

Its routes take the token in the body, rate-limited per client, and
answer with `no-store` and `no-referrer`:

```go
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
```

(Copied from [`examples/orgs/routes/orgs.go`](../../../examples/orgs/routes/orgs.go), region `links`.)

The handlers show the invitation with `orgs.LookupInvitation`, accept
it with `orgs.AcceptInvitation`, and decline it with
`orgs.DeclineInvitation`, which needs only the link:

```go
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
```

(Copied from [`examples/orgs/app/handlers/invitations.go`](../../../examples/orgs/app/handlers/invitations.go), region `link`.)

Accepting needs a logged-in user whose verified address is the invited
one (`orgs.ErrWrongEmail`, `orgs.ErrEmailNotVerified` otherwise): the
user gets a seat and what the invitation gives, and the invitation is
used up. The inviter must still be allowed to give it then.

### 4. List a user's invitations

A user sees the pending invitations to their verified address with
`orgs.InvitationsFor`, so a lost email doesn't matter, and accepts one
by its ID with `orgs.AcceptInvitationByID` (an ID that isn't theirs is
`orgs.ErrInvitationInvalid`). `examples/orgs` shows them on the orgs
page, beside the user's orgs.

### 5. Resend, revoke and prune

`orgs.Invitations(ctx, org)` lists an org's pending invitations;
`orgs.ResendInvitation` gives one a new link and expiry (the old link
stops working), and `orgs.RevokeInvitation` deletes it. Expired ones
are deleted by `orgs.PruneInvitations`, every night:

```go
// Expired invitations, deleted every night.
return s.Add(schedule.DailyAt("03:00"), "prune-invitations", func(ctx context.Context) error {
	_, err := orgs.PruneInvitations(ctx)
	return err
}, schedule.OnOneServer())
```

(Copied from [`examples/orgs/main.go`](../../../examples/orgs/main.go), region `prune`.)

## Complete example

[`examples/orgs`](../../../examples/orgs): log in as `ada@example.com`
(password `password`), open Acme's members page and invite someone;
the email, with its link, is in the log (`MAIL_DRIVER=log`).

## How it works

An invitation is a row of `org_invitations`: the org, the address, what
it gives, who invited, when it expires, and the SHA-256 of a 32-byte
random token. Only the email's link has the token (and a queued email's
job, until it is sent). Addresses compare with ASCII letters in
lowercase and every other character as it is. Each step is emitted as
an event and written to the audit log when the app has them.

## Testing it

The test reads the link from the recorded mailable (`orgs.InvitationMail`)
and follows it:

```go
// TestInvitations follows an invitation from the email to a member:
// opening its link logged out, registering with the invited address,
// verifying it, accepting.
func TestInvitations(t *testing.T) {
	app, w, _ := world(t)
	as(t, app, w.Fay).PostForm("/orgs/acme/invitations", url.Values{"email": {"gina@example.com"}, "target": {"role:member"}}).
		AssertRedirect("/orgs/acme/members")
	token := lastInvitation(t, app, "gina@example.com")

	// The link's page, logged out: the token is posted, never in a URL.
	app.PostForm("/logout", nil)
	app.Get("/invitations").AssertOK().AssertSee("invitation.js")
	app.PostForm("/invitations/open", url.Values{"token": {token}}).AssertOK().AssertSee("Join Acme", "Log in")

	// Accepting takes the invited address, verified.
	register(t, app, "Gina", "gina@example.com", false)
	app.PostForm("/invitations/accept", url.Values{"token": {token}}).AssertRedirect("/orgs").
		AssertSessionHas("error", "Verify your email address first.")
	sent := anetostest.Mailables[mailers.VerifyEmail](app)
	app.Get(authLink(t, sent[len(sent)-1].URL))
	app.PostForm("/invitations/accept", url.Values{"token": {token}}).AssertRedirect("/orgs/acme/projects")
	app.Get("/orgs/acme/members").AssertOK()
	// Used once.
	app.PostForm("/invitations/open", url.Values{"token": {token}}).AssertOK().AssertSee("expired, or was used or revoked")
}
```

(Copied from [`examples/orgs/flows_test.go`](../../../examples/orgs/flows_test.go), region `test-invitations`.)

## Common problems

**"verify your email address first"** (403): the inviter's or the
invitee's address isn't verified. The invitee verifies theirs and
accepts again.

**"the invitation is for another email address"** (403): the logged-in
user isn't the invited address. `ORGS_INVITE_ANY_EMAIL=true` lets
whoever has the link accept it; leave it off unless links are only ever
handed to the right person.

**The page shows "Open the link from your invitation email"**: the URL
lost its `#…` part, as some email clients' link rewriting does. The
user's orgs page lists the invitation all the same (step 4).

**An API project, or a single-page app on another origin**: the default
link, `APP_URL/invitations#…`, is the API's server, which has no page
there. Set `ORGS_INVITE_URL` to the client's page
(`https://app.example.com/invitations#{token}`, under `AUTH_CLIENT_URL`
in an API project), and serve the endpoints that page calls, after the
token middleware but not behind `a.Require` (looking up and declining
need no login):

```go
// illustrative
o.InvitationRoutes(r.Group("/api/v1", a.TokenMiddleware)) // /api/v1/invitations/…
```

They are `POST /invitations/lookup`, `/invitations/accept` and
`/invitations/decline`, with the token (or an ID) in the body, and
`GET /invitations` for the user's list: see the
[reference](../reference/orgs.md#invitation-endpoints).

**Registering through the link**: the registration page can mark the
address verified when it matches `orgs.InvitedEmail(ctx, token)`: the
user has shown they read the email. The link then works for whoever
holds it while the address has no account, so keep it as private as
the email.

## Next steps

- [Transfer and delete orgs](org-transfer-and-deletion.md).
- [The orgs reference](../reference/orgs.md#invitations).
