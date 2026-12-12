// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"anetos.dev/anetos/anetostest"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/orgs"

	"anetos.dev/anetos/examples/orgs/app/mailers"
	"anetos.dev/anetos/examples/orgs/app/models"
	"anetos.dev/anetos/examples/orgs/database/demo"
)

// proof is a form's password.
var proof = url.Values{"password": {"password"}}

// with adds fields to a form.
func with(form url.Values, kv ...string) url.Values {
	out := url.Values{}
	maps.Copy(out, form)
	for i := 0; i+1 < len(kv); i += 2 {
		out.Set(kv[i], kv[i+1])
	}
	return out
}

// lastInvitation returns the link's token of the last invitation emailed
// to email.
func lastInvitation(t *testing.T, app *anetostest.App, email string) string {
	t.Helper()
	sent := anetostest.Mailables[orgs.InvitationMail](app)
	for _, m := range slices.Backward(sent) {
		if m.Invitation.Email == email {
			_, token, ok := strings.Cut(m.URL, "#")
			if !ok {
				t.Fatalf("invitation link without #: %s", m.URL)
			}
			return token
		}
	}
	t.Fatalf("no invitation emailed to %s", email)
	return ""
}

// register signs a new user up, logged in, with their address verified
// if verify.
func register(t *testing.T, app *anetostest.App, name, email string, verify bool) {
	t.Helper()
	app.PostForm("/logout", nil)
	app.Get("/register")
	app.PostForm("/register", url.Values{
		"name": {name}, "email": {email},
		"password": {"correct horse"}, "password_confirmation": {"correct horse"},
	}).AssertRedirect("/orgs")
	if verify {
		sent := anetostest.Mailables[mailers.VerifyEmail](app)
		app.Get(authLink(t, sent[len(sent)-1].URL))
	}
}

// TestPersonalOrg checks that registering creates the user's personal
// org, which can't be transferred or deleted from its page.
func TestPersonalOrg(t *testing.T) {
	app := anetostest.New(t, setup)
	register(t, app, "Gina", "gina@example.com", true)
	app.Get("/orgs").AssertOK().AssertSee("Personal")
	u, err := models.Users.ByLogin(app.Context(), "gina@example.com")
	if err != nil {
		t.Fatal(err)
	}
	personal, err := orgs.Personal(app.Context(), u.AuthID())
	if err != nil {
		t.Fatal(err)
	}
	app.Get("/orgs/"+personal.Slug+"/settings").AssertOK().AssertDontSee("Transfer the organization", "Delete the organization")
}

// region: test-invitations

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

// endregion

// TestInvitationsDeclinedWrongAndRevoked checks the other ends of an
// invitation: declined with the link alone, accepted by someone else,
// resent and revoked.
func TestInvitationsDeclinedWrongAndRevoked(t *testing.T) {
	app, w, _ := world(t)
	as(t, app, w.Ada)
	for _, email := range []string{"hal@example.com", "ivy@example.com", "jay@example.com"} {
		app.PostForm("/orgs/acme/invitations", url.Values{"email": {email}, "target": {"role:member"}}).AssertRedirect("/orgs/acme/members")
	}
	// Dan isn't Ivy.
	as(t, app, w.Dan).PostForm("/invitations/accept", url.Values{"token": {lastInvitation(t, app, "ivy@example.com")}}).
		AssertRedirect("/orgs").AssertSessionHas("error", "This invitation is for another email address: log in with that one.")
	// Hal declines, logged out.
	app.PostForm("/logout", nil)
	hal := lastInvitation(t, app, "hal@example.com")
	app.PostForm("/invitations/decline", url.Values{"token": {hal}}).AssertRedirect("/")
	app.PostForm("/invitations/open", url.Values{"token": {hal}}).AssertSee("expired, or was used or revoked")
	// Resending gives a new link; the old one stops working. Revoking
	// ends it.
	jay := lastInvitation(t, app, "jay@example.com")
	var pending []orgs.Invitation
	pending, err := orgs.Invitations(orgs.As(app.Context(), w.Acme, w.Ada.AuthID()), w.Acme)
	if err != nil {
		t.Fatal(err)
	}
	var jayID int64
	for _, inv := range pending {
		if inv.Email == "jay@example.com" {
			jayID = inv.ID
		}
	}
	as(t, app, w.Ada).PostForm("/orgs/acme/invitations/"+itoa(jayID)+"/resend", nil).AssertRedirect("/orgs/acme/members")
	app.PostForm("/invitations/open", url.Values{"token": {jay}}).AssertSee("expired, or was used or revoked")
	app.PostForm("/invitations/open", url.Values{"token": {lastInvitation(t, app, "jay@example.com")}}).AssertSee("Join Acme")
	app.DeleteForm("/orgs/acme/invitations/"+itoa(jayID), nil).AssertRedirect("/orgs/acme/members")
	app.PostForm("/invitations/open", url.Values{"token": {lastInvitation(t, app, "jay@example.com")}}).AssertSee("expired, or was used or revoked")
}

// TestInvitationToAProject checks an invitation to one project, from its
// lead, accepted from the invitee's orgs page: they see that project
// only.
func TestInvitationToAProject(t *testing.T) {
	app, w, _ := world(t)
	as(t, app, w.Bob).PostForm("/orgs/acme/projects/"+itoa(w.Website.ID)+"/invitations", url.Values{"email": {"carl@example.com"}, "role": {"contributor"}}).
		AssertRedirect("/orgs/acme/projects/" + itoa(w.Website.ID))
	// Bob views the mobile app, but can't invite to it.
	app.PostForm("/orgs/acme/projects/"+itoa(w.Mobile.ID)+"/invitations", url.Values{"email": {"carl@example.com"}, "role": {"viewer"}}).AssertForbidden()

	as(t, app, w.Carl).Get("/orgs").AssertSee("Bob invited you to Acme")
	invs, err := orgs.InvitationsFor(app.Context(), w.Carl.AuthID())
	if err != nil || len(invs) != 1 {
		t.Fatalf("invitations: %v, %v", invs, err)
	}
	// Another user's invitation is as good as none.
	as(t, app, w.Dan).PostForm("/invitations/"+itoa(invs[0].Invitation.ID)+"/accept", nil).AssertRedirect("/orgs").
		AssertSessionHas("error", "This invitation has expired, or was used or revoked.")
	as(t, app, w.Carl).PostForm("/invitations/"+itoa(invs[0].Invitation.ID)+"/accept", nil).AssertRedirect("/orgs/acme/projects")
	app.Get("/orgs/acme/projects").AssertSee("Website").AssertDontSee("Mobile app", "Billing")
	app.Get("/orgs/acme/projects/new").AssertForbidden() // no role on the org
}

// TestOwners checks that making or unmaking an owner takes the password,
// and that the org keeps one.
func TestOwners(t *testing.T) {
	app, w, _ := world(t)
	as(t, app, w.Ada)
	app.PutForm("/orgs/acme/members/"+w.Fay.AuthID(), url.Values{"role": {"org-owner"}}).AssertValidationErrors("password")
	app.PutForm("/orgs/acme/members/"+w.Fay.AuthID(), url.Values{"role": {"org-owner"}, "password": {"wrong"}}).AssertValidationErrors("password")
	app.PutForm("/orgs/acme/members/"+w.Fay.AuthID(), with(proof, "role", "org-owner")).AssertRedirect("/orgs/acme/members")
	anetostest.ActingAs(app, &w.Fay).Get("/orgs/acme/settings").AssertOK().AssertSee("Delete the organization")
	// Fay, now an owner, demotes Ada; she can't demote herself, the last
	// owner. TestAdminsDontMakeOwners checks what admins can't do.
	as(t, app, w.Fay)
	app.PutForm("/orgs/acme/members/"+w.Ada.AuthID(), with(proof, "role", "member")).AssertRedirect("/orgs/acme/members")
	as(t, app, w.Fay).PutForm("/orgs/acme/members/"+w.Fay.AuthID(), with(proof, "role", "member")).AssertValidationErrors("role")
	as(t, app, w.Dan).PutForm("/orgs/acme/members/"+w.Dan.AuthID(), url.Values{"role": {"org-admin"}}).AssertForbidden()
	app.PostForm("/orgs/acme/leave", nil).AssertRedirect("/orgs")
	app.Get("/orgs/acme/projects").AssertNotFound()
}

// changeState is the org's pending change's state, "" for none.
func changeState(t *testing.T, app *anetostest.App, org *orgs.Org, owner models.User) string {
	t.Helper()
	c, err := orgs.PendingChange(orgs.As(app.Context(), org, owner.AuthID()), org)
	if err != nil {
		return ""
	}
	return c.State
}

// withCoOwner makes Fay an owner of Acme, and lets the time pass after
// which a new owner may approve (ORGS_CHANGE_TTL).
func withCoOwner(t *testing.T, app *anetostest.App, w *demo.World) {
	t.Helper()
	as(t, app, w.Ada).PutForm("/orgs/acme/members/"+w.Fay.AuthID(), with(proof, "role", "org-owner")).AssertRedirect("/orgs/acme/members")
	app.Travel(7*24*time.Hour + time.Minute)
}

// region: test-transfer

// TestTransfer hands Acme over to Carl, every step in its own request
// with the password: Ada starts it, Fay (another owner) approves, Carl
// accepts, Ada confirms, and a day later orgs:run-due carries it out.
func TestTransfer(t *testing.T) {
	app, w, _ := world(t)
	withCoOwner(t, app, w)
	start := with(proof, "email", "carl@example.com", "slug", "acme")
	as(t, app, w.Ada).PostForm("/orgs/acme/transfer", with(start, "password", "wrong")).AssertValidationErrors("password")
	app.PostForm("/orgs/acme/transfer", with(start, "slug", "acme-inc")).AssertValidationErrors("slug")
	app.PostForm("/orgs/acme/transfer", start).AssertRedirect("/orgs/acme/settings")
	app.Get("/orgs/acme/settings").AssertSee("Waiting for another owner's approval.")
	// Ada can't approve her own; Fay does.
	app.PostForm("/orgs/acme/change/approve", proof).AssertStatus(403)
	as(t, app, w.Fay).PostForm("/orgs/acme/change/approve", proof).AssertRedirect("/orgs/acme/settings")
	if s := changeState(t, app, w.Acme, w.Ada); s != orgs.AwaitingAcceptance {
		t.Fatalf("after approval: %q", s)
	}
	// Carl accepts it from his orgs page.
	as(t, app, w.Carl).Get("/orgs").AssertSee("Acme is offered to you")
	offers, err := orgs.TransfersFor(app.Context(), w.Carl.AuthID())
	if err != nil || len(offers) != 1 {
		t.Fatalf("offers: %v, %v", offers, err)
	}
	app.PostForm("/transfers/"+itoa(offers[0].Change.ID)+"/accept", proof).AssertRedirect("/orgs")
	// Ada confirms; it happens after ORGS_TRANSFER_WAIT.
	as(t, app, w.Ada).PostForm("/orgs/acme/transfer/confirm", proof).AssertRedirect("/orgs/acme/settings")
	if s := changeState(t, app, w.Acme, w.Ada); s != orgs.Waiting {
		t.Fatalf("after confirmation: %q", s)
	}
	if due, err := orgs.RunDue(app.Context()); err != nil || due.Transferred != 0 {
		t.Fatalf("too early: %+v, %v", due, err)
	}
	app.Travel(25 * time.Hour)
	if due, err := orgs.RunDue(app.Context()); err != nil || due.Transferred != 1 {
		t.Fatalf("run-due: %+v, %v", due, err)
	}
	// Carl alone owns Acme, with its data; its members are gone.
	as(t, app, w.Carl).Get("/orgs/acme/projects").AssertSee("Website", "Mobile app", "Billing")
	for _, u := range []models.User{w.Ada, w.Bob, w.Fay} {
		as(t, app, u).Get("/orgs/acme/projects").AssertNotFound()
	}
	if len(anetostest.Mailables[orgs.Notice](app)) == 0 {
		t.Error("no notices emailed")
	}
}

// endregion

// TestTransferCanceled cancels a transfer at each of its steps: by its
// starter, its recipient or another owner; nothing changes.
func TestTransferCanceled(t *testing.T) {
	steps := []struct {
		name   string
		until  string // the state to reach
		cancel func(*testing.T, *anetostest.App, *demo.World)
	}{
		{"awaiting approval, by its starter", orgs.AwaitingApproval, func(t *testing.T, app *anetostest.App, w *demo.World) {
			as(t, app, w.Ada).PostForm("/orgs/acme/change/cancel", nil).AssertRedirect("/orgs/acme/settings")
		}},
		{"awaiting acceptance, by its recipient", orgs.AwaitingAcceptance, func(t *testing.T, app *anetostest.App, w *demo.World) {
			offers, _ := orgs.TransfersFor(app.Context(), w.Carl.AuthID())
			as(t, app, w.Carl).PostForm("/transfers/"+itoa(offers[0].Change.ID)+"/cancel", nil).AssertRedirect("/orgs")
		}},
		{"awaiting confirmation, by another owner", orgs.AwaitingConfirmation, func(t *testing.T, app *anetostest.App, w *demo.World) {
			as(t, app, w.Fay).PostForm("/orgs/acme/change/cancel", nil).AssertRedirect("/orgs/acme/settings")
		}},
		{"waiting, by its starter", orgs.Waiting, func(t *testing.T, app *anetostest.App, w *demo.World) {
			as(t, app, w.Ada).PostForm("/orgs/acme/change/cancel", nil).AssertRedirect("/orgs/acme/settings")
		}},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			app, w, _ := world(t)
			withCoOwner(t, app, w)
			as(t, app, w.Ada).PostForm("/orgs/acme/transfer", with(proof, "email", "carl@example.com", "slug", "acme"))
			if step.until != orgs.AwaitingApproval {
				as(t, app, w.Fay).PostForm("/orgs/acme/change/approve", proof)
			}
			if step.until == orgs.AwaitingConfirmation || step.until == orgs.Waiting {
				offers, _ := orgs.TransfersFor(app.Context(), w.Carl.AuthID())
				as(t, app, w.Carl).PostForm("/transfers/"+itoa(offers[0].Change.ID)+"/accept", proof)
			}
			if step.until == orgs.Waiting {
				as(t, app, w.Ada).PostForm("/orgs/acme/transfer/confirm", proof)
			}
			if s := changeState(t, app, w.Acme, w.Ada); s != step.until {
				t.Fatalf("state %q, want %q", s, step.until)
			}
			step.cancel(t, app, w)
			if s := changeState(t, app, w.Acme, w.Ada); s != "" {
				t.Fatalf("after canceling: %q", s)
			}
			app.Travel(48 * time.Hour)
			if due, err := orgs.RunDue(app.Context()); err != nil || due.Transferred != 0 {
				t.Fatalf("run-due: %+v, %v", due, err)
			}
			as(t, app, w.Bob).Get("/orgs/acme/projects").AssertOK()
			as(t, app, w.Carl).Get("/orgs/acme/projects").AssertNotFound()
		})
	}
}

// region: test-deletion

// TestDeletion deletes Acme and restores it: "not found" to everyone
// meanwhile, back as it was after.
func TestDeletion(t *testing.T) {
	app, w, _ := world(t)
	as(t, app, w.Ada).PostForm("/orgs/acme/delete", with(proof, "slug", "acme")).AssertRedirect("/orgs")
	as(t, app, w.Bob).Get("/orgs/acme/projects").AssertNotFound()
	as(t, app, w.Ada).Get("/orgs").AssertSee("Deleted organizations")
	// Only its owners restore it.
	as(t, app, w.Bob).PostForm("/deleted-orgs/"+itoa(w.Acme.ID)+"/restore", nil).AssertNotFound()
	as(t, app, w.Ada).PostForm("/deleted-orgs/"+itoa(w.Acme.ID)+"/restore", nil).AssertRedirect("/orgs")
	as(t, app, w.Bob).Get("/orgs/acme/projects").AssertSee("Website")
}

// endregion

// TestDeletionApprovedAndPurged deletes Acme once another owner approves,
// then purges it after the grace period: its rows are gone, its slug is
// free, and it can't be restored.
func TestDeletionApprovedAndPurged(t *testing.T) {
	app, w, _ := world(t)
	withCoOwner(t, app, w)
	as(t, app, w.Ada).PostForm("/orgs/acme/delete", with(proof, "slug", "acme")).AssertRedirect("/orgs/acme/settings")
	app.Get("/orgs/acme/settings").AssertSee("Deletion pending")
	as(t, app, w.Fay).PostForm("/orgs/acme/change/approve", proof).AssertRedirect("/orgs")
	as(t, app, w.Bob).Get("/orgs/acme/projects").AssertNotFound()

	app.Travel(31 * 24 * time.Hour)
	if due, err := orgs.RunDue(app.Context()); err != nil || due.Purged != 1 {
		t.Fatalf("run-due: %+v, %v", due, err)
	}
	as(t, app, w.Ada).PostForm("/deleted-orgs/"+itoa(w.Acme.ID)+"/restore", nil).AssertNotFound()
	all := orgs.Unfiltered(app.Context(), "test: count every org's rows")
	if n, err := db.Query[models.Task](all).Count(); err != nil || n != 1 { // Globex's
		t.Errorf("tasks left: %d, %v", n, err)
	}
	app.PostForm("/orgs", url.Values{"slug": {"acme"}, "name": {"Acme again"}}).AssertRedirect("/orgs/acme/projects")
}

// TestInvitationIntoATeam invites someone into a team: once they accept,
// they have the team's roles.
func TestInvitationIntoATeam(t *testing.T) {
	app, w, _ := world(t)
	as(t, app, w.Ada).PostForm("/orgs/acme/invitations", url.Values{"email": {"carl@example.com"}, "target": {"team:" + itoa(w.Design.ID)}}).
		AssertNoValidationErrors().AssertRedirect("/orgs/acme/members")
	as(t, app, w.Carl).PostForm("/invitations/accept", url.Values{"token": {lastInvitation(t, app, "carl@example.com")}}).
		AssertRedirect("/orgs/acme/projects")
	app.Get("/orgs/acme/projects").AssertSee("Mobile app").AssertDontSee("Website", "Billing")
	app.Get("/orgs/acme/teams/" + itoa(w.Design.ID)).AssertSee("Carl")
}

// TestStepsTakeThePassword checks that each step of a transfer and of a
// deletion is refused without the password in its own request.
func TestStepsTakeThePassword(t *testing.T) {
	app, w, _ := world(t)
	withCoOwner(t, app, w)
	as(t, app, w.Ada).PostForm("/orgs/acme/delete", url.Values{"slug": {"acme"}}).AssertValidationErrors("password")
	app.PostForm("/orgs/acme/transfer", url.Values{"email": {"carl@example.com"}, "slug": {"acme"}}).AssertValidationErrors("password")
	app.PostForm("/orgs/acme/transfer", with(proof, "email", "carl@example.com", "slug", "acme")).AssertNoValidationErrors()
	as(t, app, w.Fay).PostForm("/orgs/acme/change/approve", nil).AssertValidationErrors("password")
	app.PostForm("/orgs/acme/change/approve", proof).AssertNoValidationErrors()
	offers, _ := orgs.TransfersFor(app.Context(), w.Carl.AuthID())
	as(t, app, w.Carl).PostForm("/transfers/"+itoa(offers[0].Change.ID)+"/accept", nil).AssertValidationErrors("password")
	app.PostForm("/transfers/"+itoa(offers[0].Change.ID)+"/accept", proof).AssertNoValidationErrors()
	as(t, app, w.Ada).PostForm("/orgs/acme/transfer/confirm", url.Values{"password": {"wrong"}}).AssertValidationErrors("password")
	if s := changeState(t, app, w.Acme, w.Ada); s != orgs.AwaitingConfirmation {
		t.Errorf("state %q", s)
	}
}

// TestChangesLapse checks that a transfer left waiting lapses after
// ORGS_CHANGE_TTL, and that an invitation expires after ORGS_INVITE_TTL.
func TestChangesLapse(t *testing.T) {
	app, w, _ := world(t)
	as(t, app, w.Ada).PostForm("/orgs/acme/transfer", with(proof, "email", "carl@example.com", "slug", "acme")).AssertNoValidationErrors()
	token := lastInvitation(t, app, "new@example.com")
	app.Travel(7*24*time.Hour + time.Hour)
	if due, err := orgs.RunDue(app.Context()); err != nil || due.Lapsed != 1 {
		t.Fatalf("run-due: %+v, %v", due, err)
	}
	if s := changeState(t, app, w.Acme, w.Ada); s != "" {
		t.Errorf("after lapsing: %q", s)
	}
	app.PostForm("/invitations/open", url.Values{"token": {token}}).AssertSee("expired, or was used or revoked")
	if n, err := orgs.PruneInvitations(app.Context()); err != nil || n != 1 {
		t.Errorf("pruned %d, %v", n, err)
	}
}

// TestDeletionCanceled cancels a deletion waiting for approval.
func TestDeletionCanceled(t *testing.T) {
	app, w, _ := world(t)
	withCoOwner(t, app, w)
	as(t, app, w.Ada).PostForm("/orgs/acme/delete", with(proof, "slug", "acme")).AssertRedirect("/orgs/acme/settings")
	as(t, app, w.Fay).PostForm("/orgs/acme/change/cancel", nil).AssertRedirect("/orgs/acme/settings")
	if s := changeState(t, app, w.Acme, w.Ada); s != "" {
		t.Errorf("after canceling: %q", s)
	}
	as(t, app, w.Bob).Get("/orgs/acme/projects").AssertOK()
}

// TestAdminsDontMakeOwners checks what an admin can't do: make, invite or
// remove an owner, transfer or delete the org.
func TestAdminsDontMakeOwners(t *testing.T) {
	app, w, _ := world(t)
	as(t, app, w.Fay)
	app.PutForm("/orgs/acme/members/"+w.Dan.AuthID(), with(proof, "role", "org-owner")).AssertForbidden()
	app.PostForm("/orgs/acme/invitations", with(proof, "email", "x@example.com", "target", "role:org-owner")).AssertForbidden()
	app.DeleteForm("/orgs/acme/members/"+w.Ada.AuthID(), proof).AssertForbidden()
	app.PostForm("/orgs/acme/transfer", with(proof, "email", "carl@example.com", "slug", "acme")).AssertForbidden()
	app.PostForm("/orgs/acme/delete", with(proof, "slug", "acme")).AssertForbidden()
	// An admin may give the org's other roles.
	app.PutForm("/orgs/acme/members/"+w.Dan.AuthID(), url.Values{"role": {"org-admin"}}).AssertNoValidationErrors().AssertRedirect("/orgs/acme/members")
}

// TestDeleteAccount checks that deleting an account takes its user out
// of their orgs, and is refused to an org's last owner.
func TestDeleteAccount(t *testing.T) {
	app, w, _ := world(t)
	as(t, app, w.Ada).PostForm("/settings/delete", nil).AssertRedirect("/settings").
		AssertSessionHas("error", "You are the last owner of an organization with other members: give it another owner, transfer it or delete it first.")
	as(t, app, w.Bob).PostForm("/settings/delete", nil).AssertRedirect("/login")
	if ok, _ := orgs.IsMember(app.Context(), w.Acme, w.Bob.AuthID()); ok {
		t.Error("Bob, deleted, is still in Acme")
	}
	if _, err := orgs.Personal(app.Context(), w.Bob.AuthID()); err == nil {
		t.Error("Bob's personal org is still there")
	}
}
