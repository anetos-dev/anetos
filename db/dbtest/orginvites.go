// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/cache"
	"anetos.dev/anetos/config"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/encryption"
	"anetos.dev/anetos/mailer"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/web"
)

// testOrgInvitations checks invitations: who may invite, the token,
// acceptance by the invited address only, the inviter checked again,
// replacing, expiring, declining, revoking, resending, the list by
// address, the email, and the invitee's endpoints.
func testOrgInvitations(t *testing.T, ctx context.Context, o *orgs.Orgs, acme, globex *orgs.Org) {
	is := func(what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	sent := mailer.NewMemoryTransport()
	ctx = mailer.WithMailer(ctx, mailer.NewWithTransport(sent, mailer.WithAppURL("https://example.test"), mailer.WithDefaultFrom(mailer.Address{Address: "app@example.test"})))
	ctx = cache.WithCache(ctx, cache.NewWithStore(cache.NewMemoryStore(), "inv"))
	as := func(user string) context.Context { return orgs.As(ctx, acme, user) }
	all := orgs.In(ctx, acme)
	p1, err := db.Query[stOProject](all).Where(db.C("name").Eq("alpha")).First()
	check(t, err)
	p1Scope := rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", p1.ID))
	editor := orgs.Target{Scope: p1Scope, Roles: []string{"editor"}}

	// Without the users' addresses, no invitations.
	_, err = orgs.Invite(as("dan"), acme, "x@example.test", editor)
	if err == nil || !strings.Contains(err.Error(), "SetContacts") {
		t.Errorf("Invite without SetContacts: %v", err)
	}
	var mu sync.Mutex
	contacts := map[string]orgs.Contact{
		"dan": {Name: "Dan", Email: "dan@acme.test", Verified: true},
		"lea": {Name: "Lea", Email: "lea@acme.test", Verified: true},
		"ivy": {Email: "ivy@acme.test", Verified: true},
		"zed": {Email: "zed@acme.test"},
		"nia": {Email: "nia@example.test"},
		"ott": {Email: "otto@example.test", Verified: true},
	}
	setContact := func(user string, c orgs.Contact) { mu.Lock(); contacts[user] = c; mu.Unlock() }
	o.SetContacts(func(_ context.Context, id string) (orgs.Contact, error) {
		mu.Lock()
		defer mu.Unlock()
		c, ok := contacts[id]
		if !ok {
			return orgs.Contact{}, db.ErrNotFound
		}
		return c, nil
	})
	t.Cleanup(func() { o.SetContacts(nil) })
	_, err = orgs.Create(orgs.As(ctx, nil, "zed"), "zed-org", "Zed")
	is("Create by an unverified user", err, orgs.ErrEmailNotVerified)

	// Who may invite: InviteMembers where the target is, and able to give it.
	reg, err := rbac.From(ctx)
	check(t, err)
	check(t, reg.DeclareRoles(rbac.Role{Name: "lead", Permissions: []rbac.Permission{soView, orgs.InviteMembers}, In: []string{"project"}}))
	check(t, orgs.Assign(ctx, acme, "lea", p1Scope, "lead"))
	check(t, orgs.Assign(ctx, acme, "ivy", p1Scope, "viewer"))
	check(t, orgs.Assign(ctx, acme, "zed", acme.Scope(), orgs.AdminRole))
	viewer := orgs.Target{Scope: p1Scope, Roles: []string{"viewer"}}
	for _, c := range []struct {
		what, by, email string
		target          orgs.Target
		want            error
	}{
		{"an unverified admin", "zed", "a@example.test", viewer, orgs.ErrEmailNotVerified},
		{"a viewer", "ivy", "a@example.test", viewer, auth.ErrForbidden},
		{"a lead giving more than she has", "lea", "a@example.test", editor, auth.ErrForbidden},
		{"a lead on the org", "lea", "a@example.test", orgs.Target{Scope: acme.Scope(), Roles: []string{orgs.AdminRole}}, auth.ErrForbidden},
		{"not an address", "dan", "not an address", viewer, orgs.ErrInvalidEmail},
		{"a name and an address", "dan", "Ada <ada@example.test>", viewer, orgs.ErrInvalidEmail},
		{"roles and a team", "dan", "a@example.test", orgs.Target{Scope: p1Scope, Roles: []string{"viewer"}, TeamID: 1}, rbac.ErrInvalidScope},
		{"nothing", "dan", "a@example.test", orgs.Target{}, rbac.ErrInvalidScope},
		{"another org's scope", "dan", "a@example.test", orgs.Target{Scope: globex.Scope(), Roles: []string{orgs.AdminRole}}, rbac.ErrInvalidScope},
		{"a project not in the org", "dan", "a@example.test", orgs.Target{Scope: rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", 999999)), Roles: []string{"viewer"}}, db.ErrNotFound},
	} {
		_, err := orgs.Invite(as(c.by), acme, c.email, c.target)
		is(c.what, err, c.want)
	}
	if n := len(sent.Sent()); n != 0 {
		t.Errorf("%d emails for refused invitations", n)
	}

	// The token: in the email's link only, stored as a hash.
	linkRe := regexp.MustCompile(`https://example\.test/invitations#([A-Za-z0-9_-]{43})\b`)
	tokenOf := func(email string) string {
		t.Helper()
		for _, msg := range slices.Backward(sent.Sent()) {
			if len(msg.To) == 1 && msg.To[0].Address == email {
				m := linkRe.FindStringSubmatch(msg.Text)
				if m == nil || !strings.Contains(msg.HTML, m[0]) {
					t.Fatalf("no link in the email to %s: %q", email, msg.Text)
				}
				return m[1]
			}
		}
		t.Fatalf("no email to %s", email)
		return ""
	}
	inv, err := orgs.Invite(as("dan"), acme, "Nia@Example.test", editor)
	check(t, err)
	niaToken := tokenOf("Nia@Example.test")
	last := sent.Sent()[len(sent.Sent())-1]
	if last.Subject != "You're invited to join "+acme.Name || !strings.Contains(last.Text, "Dan invited you to join "+acme.Name) {
		t.Errorf("the email: %q, %q", last.Subject, last.Text)
	}
	stored, err := db.Find[orgs.Invitation](ctx, inv.ID)
	check(t, err)
	if stored.Hash == niaToken || strings.Contains(stored.Hash, niaToken) || stored.EmailKey != "nia@example.test" || stored.InvitedBy != "dan" {
		t.Errorf("stored invitation: %+v", stored)
	}
	if got, err := orgs.LookupInvitation(ctx, niaToken); err != nil || got.Org.ID != acme.ID || got.Inviter.Name != "Dan" || got.Inviter.Email != "" {
		t.Errorf("LookupInvitation: %+v %v", got, err)
	}
	if email, err := orgs.InvitedEmail(ctx, niaToken); err != nil || email != "Nia@Example.test" {
		t.Errorf("InvitedEmail: %q %v", email, err)
	}
	_, err = orgs.LookupInvitation(ctx, niaToken+"x")
	is("a wrong token", err, orgs.ErrInvitationInvalid)

	// Accepting: the invited address, verified, logged in.
	_, err = orgs.AcceptInvitation(orgs.As(ctx, nil, "ott"), niaToken)
	is("another user", err, orgs.ErrWrongEmail)
	_, err = orgs.AcceptInvitation(orgs.As(ctx, nil, "nia"), niaToken)
	is("an unverified address", err, orgs.ErrEmailNotVerified)
	_, err = orgs.AcceptInvitation(ctx, niaToken)
	is("no user", err, auth.ErrUnauthenticated)
	setContact("nia", orgs.Contact{Email: "nia@example.test", Verified: true})
	org, err := orgs.AcceptInvitation(orgs.As(ctx, nil, "nia"), niaToken)
	check(t, err)
	if org.ID != acme.ID {
		t.Errorf("accepted into %+v", org)
	}
	if g, err := rbac.Of(ctx, "nia"); err != nil || !g.CanIn(p1Scope, soEdit) {
		t.Errorf("nia's grants after accepting: %v", err)
	}
	ms, err := orgs.Members(ctx, acme)
	check(t, err)
	if i := indexOf(ms, "nia"); i < 0 || ms[i].InvitedBy != "dan" {
		t.Errorf("nia's seat: %+v", ms)
	}
	_, err = orgs.AcceptInvitation(orgs.As(ctx, nil, "nia"), niaToken)
	is("a used token", err, orgs.ErrInvitationInvalid)

	// A second invitation of an address replaces the first.
	_, err = orgs.Invite(as("dan"), acme, "pat@example.test", viewer)
	check(t, err)
	first := tokenOf("pat@example.test")
	_, err = orgs.Invite(as("lea"), acme, "PAT@example.test", viewer) // the lead may give viewer on p1
	check(t, err)
	second := tokenOf("PAT@example.test")
	_, err = orgs.LookupInvitation(ctx, first)
	is("a replaced invitation", err, orgs.ErrInvitationInvalid)
	pending, err := orgs.Invitations(ctx, acme)
	check(t, err)
	n := 0
	for _, p := range pending {
		if p.EmailKey == "pat@example.test" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("pat's pending invitations: %d", n)
	}
	// The inviter, checked again: lea leaves, her invitation stops working.
	setContact("pat", orgs.Contact{Email: "pat@example.test", Verified: true})
	check(t, orgs.RemoveMember(ctx, acme, "lea"))
	_, err = orgs.AcceptInvitation(orgs.As(ctx, nil, "pat"), second)
	is("an invitation whose inviter left", err, orgs.ErrInvitationInvalid)
	if ok, _ := orgs.IsMember(ctx, acme, "pat"); ok {
		t.Error("pat got a seat from a departed inviter's invitation")
	}

	// A team, and an org role.
	team, err := orgs.CreateTeam(ctx, acme, "Reviewers")
	check(t, err)
	check(t, orgs.AssignTeam(ctx, acme, team.ID, p1Scope, "viewer"))
	_, err = orgs.Invite(as("dan"), acme, "quinn@example.test", orgs.Target{TeamID: team.ID})
	check(t, err)
	setContact("quinn", orgs.Contact{Email: "quinn@example.test", Verified: true})
	_, err = orgs.AcceptInvitation(orgs.As(ctx, nil, "quinn"), tokenOf("quinn@example.test"))
	check(t, err)
	if members, err := orgs.TeamMembers(ctx, acme, team.ID); err != nil || len(members) != 1 || members[0] != "quinn" {
		t.Errorf("the team after quinn accepted: %v %v", members, err)
	}
	_, err = orgs.Invite(as("dan"), acme, "rex@example.test", orgs.Target{Scope: acme.Scope(), Roles: []string{orgs.AdminRole}})
	check(t, err)
	setContact("rex", orgs.Contact{Email: "rex@example.test", Verified: true})
	_, err = orgs.AcceptInvitation(orgs.As(ctx, nil, "rex"), tokenOf("rex@example.test"))
	check(t, err)
	if g, _ := rbac.Of(ctx, "rex"); !g.CanIn(acme.Scope(), orgs.Manage) {
		t.Error("rex isn't an admin after accepting")
	}

	// Expiring, and pruning.
	_, err = orgs.Invite(as("dan"), acme, "sam@example.test", viewer)
	check(t, err)
	samToken := tokenOf("sam@example.test")
	later := anetos.WithClock(ctx, func() time.Time { return time.Now().Add(8 * 24 * time.Hour) })
	setContact("sam", orgs.Contact{Email: "sam@example.test", Verified: true})
	_, err = orgs.AcceptInvitation(orgs.As(later, nil, "sam"), samToken)
	is("an expired invitation", err, orgs.ErrInvitationInvalid)
	if n, err := orgs.PruneInvitations(later); err != nil || n < 1 {
		t.Errorf("PruneInvitations: %d %v", n, err)
	}
	_, err = orgs.LookupInvitation(ctx, samToken)
	is("a pruned invitation", err, orgs.ErrInvitationInvalid)

	// Resending: a new token; revoking; declining.
	inv, err = orgs.Invite(as("dan"), acme, "tom@example.test", viewer)
	check(t, err)
	old := tokenOf("tom@example.test")
	_, err = orgs.ResendInvitation(as("ivy"), acme, inv.ID)
	is("resending without the permission", err, auth.ErrForbidden)
	_, err = orgs.ResendInvitation(as("dan"), acme, inv.ID)
	check(t, err)
	fresh := tokenOf("tom@example.test")
	if fresh == old {
		t.Error("ResendInvitation kept the token")
	}
	_, err = orgs.LookupInvitation(ctx, old)
	is("a resent invitation's old token", err, orgs.ErrInvitationInvalid)
	is("revoking without the permission", orgs.RevokeInvitation(as("ivy"), acme, inv.ID), auth.ErrForbidden)
	check(t, orgs.RevokeInvitation(as("dan"), acme, inv.ID))
	_, err = orgs.LookupInvitation(ctx, fresh)
	is("a revoked invitation", err, orgs.ErrInvitationInvalid)
	_, err = orgs.Invite(as("dan"), acme, "uma2@example.test", viewer)
	check(t, err)
	check(t, orgs.DeclineInvitation(ctx, tokenOf("uma2@example.test"))) // no login needed
	is("declining twice", orgs.DeclineInvitation(ctx, tokenOf("uma2@example.test")), orgs.ErrInvitationInvalid)

	// The list by verified address, across orgs; by ID.
	check(t, orgs.Assign(ctx, globex, "dan", globex.Scope(), orgs.AdminRole))
	_, err = orgs.Invite(as("dan"), acme, "vic2@example.test", viewer)
	check(t, err)
	_, err = orgs.Invite(orgs.As(ctx, globex, "dan"), globex, "Vic2@Example.test", orgs.Target{Scope: globex.Scope(), Roles: []string{orgs.AdminRole}})
	check(t, err)
	if list, err := orgs.InvitationsFor(ctx, "vic2"); err != nil || list != nil {
		t.Errorf("InvitationsFor a user without a contact: %v %v", list, err)
	}
	setContact("vic2", orgs.Contact{Email: "VIC2@example.test", Verified: true})
	list, err := orgs.InvitationsFor(ctx, "vic2")
	check(t, err)
	if len(list) != 2 || list[0].Org.ID != globex.ID || list[1].Org.ID != acme.ID {
		t.Fatalf("InvitationsFor: %+v", list)
	}
	is("declining another's by ID", orgs.DeclineInvitationByID(orgs.As(ctx, nil, "ott"), list[0].Invitation.ID), orgs.ErrInvitationInvalid)
	_, err = orgs.AcceptInvitationByID(orgs.As(ctx, nil, "ott"), list[1].Invitation.ID)
	is("accepting another's by ID", err, orgs.ErrInvitationInvalid) // as one that isn't there
	_, err = orgs.AcceptInvitationByID(orgs.As(ctx, nil, "ott"), 99999999)
	is("accepting a missing ID", err, orgs.ErrInvitationInvalid)
	_, err = orgs.AcceptInvitationByID(ctx, list[1].Invitation.ID)
	is("accepting by ID with no user", err, auth.ErrUnauthenticated)
	if _, err := orgs.AcceptInvitationByID(orgs.As(ctx, nil, "vic2"), list[1].Invitation.ID); err != nil {
		t.Errorf("AcceptInvitationByID: %v", err)
	}
	check(t, orgs.DeclineInvitationByID(orgs.As(ctx, nil, "vic2"), list[0].Invitation.ID))
	if list, err := orgs.InvitationsFor(ctx, "vic2"); err != nil || len(list) != 0 {
		t.Errorf("InvitationsFor after: %v %v", list, err)
	}

	// Used once, even by two requests at once.
	_, err = orgs.Invite(as("dan"), acme, "wes@example.test", viewer)
	check(t, err)
	wesToken := tokenOf("wes@example.test")
	setContact("wes", orgs.Contact{Email: "wes@example.test", Verified: true})
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = orgs.AcceptInvitation(orgs.As(ctx, nil, "wes"), wesToken)
		})
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), orgs.ErrInvitationInvalid) {
		t.Errorf("two acceptances at once: %v", errs)
	}

	// Addresses: ASCII letters fold, nothing else does.
	_, err = orgs.Invite(as("dan"), acme, "boss@ibm.test", viewer)
	check(t, err)
	bossToken := tokenOf("boss@ibm.test")
	setContact("mal", orgs.Contact{Email: "boss@\u0130bm.test", Verified: true}) // İ lowercases to i
	if list, err := orgs.InvitationsFor(ctx, "mal"); err != nil || len(list) != 0 {
		t.Errorf("a look-alike address sees %d invitations: %v", len(list), err)
	}
	_, err = orgs.AcceptInvitation(orgs.As(ctx, nil, "mal"), bossToken)
	is("a look-alike address accepting", err, orgs.ErrWrongEmail)
	_, err = orgs.Invite(as("dan"), acme, "ada@x.test", viewer)
	check(t, err)
	_, err = orgs.Invite(as("dan"), acme, "ad\u00e1@x.test", viewer)
	check(t, err)
	pending, err = orgs.Invitations(ctx, acme)
	check(t, err)
	n = 0
	for _, p := range pending {
		if strings.HasSuffix(p.Email, "@x.test") {
			n++
		}
	}
	if n != 2 {
		t.Errorf("ada@ and adá@ pending: %d, want 2 (another address isn't a replacement)", n)
	}

	// Replacing is revoking: a lead can't replace an owner's invitation.
	check(t, orgs.Assign(ctx, acme, "leo", p1Scope, "lead"))
	setContact("leo", orgs.Contact{Name: "Leo", Email: "leo@acme.test", Verified: true})
	_, err = orgs.Invite(as("dan"), acme, "boss2@example.test", orgs.Target{Scope: acme.Scope(), Roles: []string{orgs.AdminRole}})
	check(t, err)
	_, err = orgs.Invite(as("leo"), acme, "boss2@example.test", viewer)
	is("a lead replacing an owner's invitation", err, auth.ErrForbidden)
	if _, err := orgs.LookupInvitation(ctx, tokenOf("boss2@example.test")); err != nil {
		t.Errorf("the owner's invitation after the refused replacement: %v", err)
	}
	// The inviter demoted, not removed: still in the org, no longer allowed.
	_, err = orgs.Invite(as("leo"), acme, "dem@example.test", viewer)
	check(t, err)
	check(t, orgs.Sync(ctx, acme, "leo", p1Scope, "viewer"))
	setContact("dem", orgs.Contact{Email: "dem@example.test", Verified: true})
	_, err = orgs.AcceptInvitation(orgs.As(ctx, nil, "dem"), tokenOf("dem@example.test"))
	is("an invitation whose inviter was demoted", err, orgs.ErrInvitationInvalid)
	// Deleted with their team.
	team2, err := orgs.CreateTeam(ctx, acme, "Short-lived")
	check(t, err)
	_, err = orgs.Invite(as("dan"), acme, "tem@example.test", orgs.Target{TeamID: team2.ID})
	check(t, err)
	check(t, orgs.DeleteTeam(ctx, acme, team2.ID))
	_, err = orgs.LookupInvitation(ctx, tokenOf("tem@example.test"))
	is("an invitation to a deleted team", err, orgs.ErrInvitationInvalid)
	// Names in the email are escaped.
	setContact("dan", orgs.Contact{Name: "Dan <b>", Email: "dan@acme.test", Verified: true})
	_, err = orgs.Invite(as("dan"), acme, "esc@example.test", viewer)
	setContact("dan", orgs.Contact{Name: "Dan", Email: "dan@acme.test", Verified: true})
	check(t, err)
	if m := sent.Sent()[len(sent.Sent())-1]; strings.Contains(m.HTML, "<b>") || !strings.Contains(m.HTML, "Dan &lt;b&gt;") {
		t.Errorf("the inviter's name in the HTML: %q", m.HTML)
	}

	// Deleted with their resource.
	p3 := stOProject{Name: "invited-to"}
	check(t, db.Create(all, &p3))
	p3Scope := rbac.ChainOf(acme.Scope(), rbac.ScopeOf("project", p3.ID))
	_, err = orgs.Invite(as("dan"), acme, "xia@example.test", orgs.Target{Scope: p3Scope, Roles: []string{"viewer"}})
	check(t, err)
	xiaToken := tokenOf("xia@example.test")
	check(t, orgs.RemoveResource(ctx, acme, p3Scope))
	_, err = orgs.LookupInvitation(ctx, xiaToken)
	is("an invitation to a removed resource", err, orgs.ErrInvitationInvalid)

	// The app's own email.
	before := len(sent.Sent())
	o.SetInvitationMail(func(ctx context.Context, m orgs.InvitationMail) (mailer.Mailable, error) {
		if m.Invitation.Email == "none@example.test" {
			return nil, nil
		}
		return &mailer.Message{To: []mailer.Address{{Address: m.Invitation.Email}}, Subject: "Join us", Text: m.URL}, nil
	})
	_, err = orgs.Invite(as("dan"), acme, "none@example.test", viewer)
	check(t, err)
	_, err = orgs.Invite(as("dan"), acme, "own@example.test", viewer)
	check(t, err)
	o.SetInvitationMail(nil)
	if msgs := sent.Sent()[before:]; len(msgs) != 1 || msgs[0].Subject != "Join us" || !linkRe.MatchString(msgs[0].Text) {
		t.Errorf("the app's emails: %+v", msgs)
	}

	testInvitationRoutes(t, ctx, o, acme, viewer, p1Scope, tokenOf, setContact)

	// ORGS_INVITE_ANY_EMAIL, in an app of its own on the same tables: any
	// logged-in user accepts with the link, never by ID.
	app, err := anetos.New(anetos.WithSource(config.Map{"APP_URL": "https://example.test", "ORGS_INVITE_ANY_EMAIL": "true"}), anetos.WithLogOutput(io.Discard))
	check(t, err)
	anetos.Provide(app, d(ctx))
	reg3, err := rbac.New(app, []rbac.Permission{soView, soEdit},
		rbac.Role{Name: "viewer", Permissions: []rbac.Permission{soView}, In: []string{"project"}})
	check(t, err)
	o3, err := orgs.New(app)
	check(t, err)
	check(t, reg3.DeclareResource("project", orgs.Kind, soView))
	check(t, o3.Own(stOProject{}, stOTask{}, stOTag{}, stONote{}))
	o3.SetContacts(func(c context.Context, id string) (orgs.Contact, error) {
		mu.Lock()
		defer mu.Unlock()
		return contacts[id], nil
	})
	ctx3 := mailer.WithMailer(db.WithDB(app.Context(context.Background()), d(ctx)), mailer.NewWithTransport(sent, mailer.WithAppURL("https://example.test"), mailer.WithDefaultFrom(mailer.Address{Address: "app@example.test"})))
	anyInv, err := orgs.Invite(orgs.As(ctx3, acme, "dan"), acme, "fwd@example.test", viewer)
	check(t, err)
	_, err = orgs.AcceptInvitationByID(orgs.As(ctx3, nil, "ott"), anyInv.ID)
	is("ANY_EMAIL by ID", err, orgs.ErrInvitationInvalid)
	if _, err := orgs.AcceptInvitation(orgs.As(ctx3, nil, "ott"), tokenOf("fwd@example.test")); err != nil {
		t.Errorf("ANY_EMAIL by link, another address: %v", err)
	}
}

func indexOf(ms []orgs.Member, user string) int {
	for i, m := range ms {
		if m.UserID == user {
			return i
		}
	}
	return -1
}

// testInvitationRoutes checks the invitee's endpoints.
func testInvitationRoutes(t *testing.T, ctx context.Context, o *orgs.Orgs, acme *orgs.Org, viewer orgs.Target, p1Scope rbac.Scope,
	tokenOf func(string) string, setContact func(string, orgs.Contact)) {
	k, _ := encryption.ParseKey(encryption.GenerateKey())
	enc, _ := encryption.NewEncrypter(k)
	cfg, err := auth.LoadConfig(nil)
	check(t, err)
	a, err := auth.NewWithConfig(cfg, auth.Users[stAuthUser]{
		ByID:    func(_ context.Context, id string) (stAuthUser, error) { return stAuthUser{id}, nil },
		ByLogin: func(context.Context, string) (stAuthUser, error) { return stAuthUser{}, auth.ErrUserNotFound },
	}, enc)
	check(t, err)
	r := web.NewRouter()
	o.InvitationRoutes(r.With(a.TokenMiddleware))
	for _, rt := range r.Routes() {
		if rt.Method == http.MethodPost && rt.Public == "" {
			t.Errorf("%s %s isn't marked public (security:check's route.api-auth)", rt.Method, rt.Pattern)
		}
	}
	call := func(method, path, user string, body any) (*httptest.ResponseRecorder, map[string]any) {
		t.Helper()
		var b bytes.Buffer
		if body != nil {
			check(t, json.NewEncoder(&b).Encode(body))
		}
		req := httptest.NewRequestWithContext(ctx, method, path, &b)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "192.0.2.10:1234"
		if user != "" {
			plain, _, err := a.CreateToken(ctx, stAuthUser{user}, "t", []string{"*"}, 0)
			check(t, err)
			req.Header.Set("Authorization", "Bearer "+plain)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w, out
	}
	_, err = orgs.Invite(orgs.As(ctx, acme, "dan"), acme, "yan@example.test", viewer)
	check(t, err)
	token := tokenOf("yan@example.test")
	w, out := call(http.MethodPost, "/invitations/lookup", "", map[string]string{"token": token})
	if w.Code != http.StatusOK || w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("lookup: %d %v %s", w.Code, w.Header(), w.Body)
	}
	if org, _ := out["org"].(map[string]any); org["slug"] != "acme" || out["email"] != "yan@example.test" || out["invited_by"] != "Dan" || out["resource"] == "" {
		t.Errorf("lookup's answer: %v", out)
	}
	if w, _ := call(http.MethodPost, "/invitations/accept", "", map[string]string{"token": token}); w.Code != http.StatusUnauthorized {
		t.Errorf("accepting as a guest: %d", w.Code)
	}
	setContact("yan", orgs.Contact{Email: "yan@example.test", Verified: true})
	if w, _ := call(http.MethodGet, "/invitations", "yan", nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"yan@example.test"`) {
		t.Errorf("GET /invitations: %d %s", w.Code, w.Body)
	}
	if w, out := call(http.MethodPost, "/invitations/accept", "yan", map[string]string{"token": token}); w.Code != http.StatusOK || out["slug"] != "acme" {
		t.Errorf("accepting: %d %s", w.Code, w.Body)
	}
	if w, _ := call(http.MethodPost, "/invitations/lookup", "", map[string]string{"token": token}); w.Code != http.StatusNotFound {
		t.Errorf("looking up a used token: %d", w.Code)
	}
	if w, _ := call(http.MethodPost, "/invitations/decline", "", map[string]string{}); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("declining nothing: %d", w.Code)
	}
	// By ID, from the user's list.
	_, err = orgs.Invite(orgs.As(ctx, acme, "dan"), acme, "zoe@example.test", viewer)
	check(t, err)
	setContact("zoe", orgs.Contact{Email: "zoe@example.test", Verified: true})
	w, out = call(http.MethodGet, "/invitations", "zoe", nil)
	list, _ := out["invitations"].([]any)
	if w.Code != http.StatusOK || len(list) != 1 {
		t.Fatalf("zoe's list: %d %s", w.Code, w.Body)
	}
	id := list[0].(map[string]any)["id"]
	if w, _ := call(http.MethodPost, "/invitations/accept", "yan", map[string]any{"id": id}); w.Code != http.StatusNotFound {
		t.Errorf("another user accepting zoe's by ID: %d", w.Code)
	}
	if w, _ := call(http.MethodPost, "/invitations/accept", "zoe", map[string]any{"id": id}); w.Code != http.StatusOK {
		t.Errorf("zoe accepting by ID: %d %s", w.Code, w.Body)
	}
	// A token limited to a resource neither invites nor accepts.
	limitedCtx := a.WithUser(orgs.As(ctx, acme, ""), "dan", auth.WithLimitTo(string(p1Scope)))
	_, err = orgs.Invite(limitedCtx, acme, "lim@example.test", viewer)
	if !errors.Is(err, auth.ErrTokenScope) {
		t.Errorf("Invite with a limited token: %v", err)
	}
	_, err = orgs.AcceptInvitation(limitedCtx, "whatever-token")
	if !errors.Is(err, orgs.ErrInvitationInvalid) && !errors.Is(err, auth.ErrTokenScope) {
		t.Errorf("AcceptInvitation with a limited token: %v", err)
	}

	// Rate-limited per address.
	limited := false
	for range 12 {
		if w, _ := call(http.MethodPost, "/invitations/lookup", "", map[string]string{"token": "guess"}); w.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Error("lookups weren't rate-limited")
	}
}
