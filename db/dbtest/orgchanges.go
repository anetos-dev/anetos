// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/password"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/cache"
	"anetos.dev/anetos/cmd"
	"anetos.dev/anetos/config"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/encryption"
	"anetos.dev/anetos/mailer"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/schedule"
)

// stPwUser is a user with a password, for reauthentication.
type stPwUser struct{ id, hash string }

func (u stPwUser) AuthID() string       { return u.id }
func (u stPwUser) AuthPassword() string { return u.hash }

// testOrgChanges checks transfers (each step, its checks, the wait, the
// reset), deletion (approval, restore, the purge), and deleting users
// with their personal and sole orgs.
func testOrgChanges(t *testing.T, ctx context.Context, app *anetos.App, o *orgs.Orgs) {
	is := func(what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	sent := mailer.NewMemoryTransport()
	ctx = mailer.WithMailer(ctx, mailer.NewWithTransport(sent, mailer.WithAppURL("https://example.test"), mailer.WithDefaultFrom(mailer.Address{Address: "app@example.test"})))
	ctx = cache.WithCache(ctx, cache.NewWithStore(cache.NewMemoryStore(), "chg"))
	hash, err := password.Hash("secret")
	check(t, err)
	k, _ := encryption.ParseKey(encryption.GenerateKey())
	enc, _ := encryption.NewEncrypter(k)
	cfg, err := auth.LoadConfig(nil)
	check(t, err)
	a, err := auth.NewWithConfig(cfg, auth.Users[stPwUser]{
		ByID:    func(_ context.Context, id string) (stPwUser, error) { return stPwUser{id, hash}, nil },
		ByLogin: func(context.Context, string) (stPwUser, error) { return stPwUser{}, auth.ErrUserNotFound },
	}, enc)
	check(t, err)
	var mu sync.Mutex
	unverified := map[string]bool{"nov": true}
	o.SetContacts(func(_ context.Context, id string) (orgs.Contact, error) {
		mu.Lock()
		defer mu.Unlock()
		return orgs.Contact{Name: strings.ToUpper(id[:1]) + id[1:], Email: id + "@example.test", Verified: !unverified[id]}, nil
	})
	t.Cleanup(func() { o.SetContacts(nil) })
	// A user's request, proving who they are (or not).
	as := func(user string, prove bool) context.Context {
		t.Helper()
		c := a.WithUser(ctx, user)
		if prove {
			check(t, a.Reauthenticate(c, "secret", ""))
		}
		return c
	}
	if err := a.Reauthenticate(a.WithUser(ctx, "own1"), "wrong", ""); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("Reauthenticate with a wrong password: %v", err)
	}
	if auth.Reauthenticated(a.WithUser(ctx, "own1")) {
		t.Error("Reauthenticated in a request that didn't")
	}
	newOrg := func(slug string) *orgs.Org {
		t.Helper()
		org, err := orgs.Create(orgs.As(ctx, nil, "own1"), slug, strings.ToUpper(slug))
		check(t, err)
		return org
	}
	run := func(args ...string) (string, error) {
		t.Helper()
		var out bytes.Buffer
		i := slices.IndexFunc(app.Commands(), func(c cmd.Command) bool { return c.Name == args[0] })
		if i < 0 {
			t.Fatalf("no command %s", args[0])
		}
		err := app.Commands()[i].Run(ctx, &cmd.Args{Name: args[0], Args: args[1:], Stdout: &out, Stderr: &out})
		return out.String(), err
	}
	// settle makes the org's owners owners of long standing, as if
	// ORGS_CHANGE_TTL had passed since they became owners (D482).
	settle := func(org *orgs.Org) {
		t.Helper()
		_, err := db.Exec(ctx, "UPDATE org_members SET owner_since = NULL WHERE org_id = ?", org.ID)
		check(t, err)
	}
	cnt := func(n int64, err error) int64 {
		t.Helper()
		check(t, err)
		return n
	}
	subjects := func() []string {
		var out []string
		for _, m := range sent.Sent() {
			out = append(out, m.To[0].Address+": "+m.Subject)
		}
		sent.Reset()
		return out
	}
	has := func(what string, got []string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !slices.Contains(got, w) {
				t.Errorf("%s: no email %q in %q", what, w, got)
			}
		}
	}

	// A transfer: an org with two owners, an admin, a member with a
	// limited token, an invitation and data.
	tco := newOrg("transfer-co")
	all := orgs.In(ctx, tco)
	proj := stOProject{Name: "kept"}
	check(t, db.Create(all, &proj))
	check(t, db.Create(all, &stOTask{ProjectID: proj.ID, Title: "kept too"}))
	projScope := rbac.ChainOf(tco.Scope(), rbac.ScopeOf("project", proj.ID))
	subjects()
	check(t, orgs.Assign(ctx, tco, "own2", tco.Scope(), orgs.OwnerRole))
	has("an owner added", subjects(), "own1@example.test: Own2 is now an owner of TRANSFER-CO", "own2@example.test: Own2 is now an owner of TRANSFER-CO")
	check(t, orgs.Assign(ctx, tco, "adm", tco.Scope(), orgs.AdminRole))
	check(t, orgs.Assign(ctx, tco, "mem", projScope, "viewer"))
	limit, err := orgs.LimitTo(ctx, tco, "mem", projScope)
	check(t, err)
	_, memTok, err := a.CreateToken(ctx, stPwUser{"mem", hash}, "ci", []string{"*"}, 0, limit)
	check(t, err)
	_, err = orgs.Invite(orgs.As(ctx, tco, "own1"), tco, "later@example.test", orgs.Target{Scope: projScope, Roles: []string{"viewer"}})
	check(t, err)
	subjects()

	_, err = orgs.StartTransfer(as("own1", false), tco, "rcp", tco.Slug)
	is("a transfer without proof", err, auth.ErrNotReauthenticated)
	_, err = orgs.StartTransfer(orgs.As(ctx, tco, "own1"), tco, "rcp", tco.Slug)
	is("a transfer through orgs.As", err, auth.ErrNotReauthenticated)
	_, err = orgs.StartTransfer(as("own1", true), tco, "rcp", "transfer-c0")
	is("a mistyped slug", err, orgs.ErrSlugMismatch)
	_, err = orgs.StartTransfer(as("adm", true), tco, "rcp", tco.Slug)
	is("a transfer by an admin", err, auth.ErrForbidden)
	_, err = orgs.StartTransfer(as("adm", true), tco, "nov", tco.Slug)
	is("a transfer by an admin, to an unverified recipient", err, auth.ErrForbidden) // learns nothing of the address
	_, err = orgs.StartTransfer(as("own1", true), tco, "nov", tco.Slug)
	is("to an unverified recipient", err, orgs.ErrEmailNotVerified)
	c, err := orgs.StartTransfer(as("own1", true), tco, "rcp", tco.Slug)
	check(t, err)
	if c.State != orgs.AwaitingApproval {
		t.Errorf("with another owner, the transfer waits for approval: %s", c.State)
	}
	got := subjects()
	has("started", got, "own1@example.test: Own1 started transferring TRANSFER-CO", "own2@example.test: Own1 started transferring TRANSFER-CO", "adm@example.test: Own1 started transferring TRANSFER-CO")
	noneTo := func(what string, got []string, addr string) {
		t.Helper()
		if slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, addr+":") }) {
			t.Errorf("%s: an email to %s: %q", what, addr, got)
		}
	}
	noneTo("started, awaiting approval", got, "rcp@example.test")
	_, err = orgs.StartDeletion(as("own2", true), tco, tco.Slug)
	is("a deletion by an owner of less than ORGS_CHANGE_TTL", err, orgs.ErrOwnersChanged)
	_, err = orgs.AcceptTransfer(as("rcp", true), tco)
	is("accepting before the approval", err, orgs.ErrNoChange)
	_, err = orgs.ApproveChange(as("own1", true), tco)
	is("approving one's own transfer", err, auth.ErrForbidden)
	_, err = orgs.ApproveChange(as("adm", true), tco)
	is("approving as an admin", err, auth.ErrForbidden)
	_, err = orgs.ApproveChange(as("own2", true), tco)
	is("approving as an owner of less than ORGS_CHANGE_TTL", err, orgs.ErrOwnersChanged)
	settle(tco)
	_, err = orgs.StartTransfer(as("own2", true), tco, "rcp", tco.Slug)
	is("a second transfer", err, orgs.ErrChangePending)
	_, err = orgs.StartDeletion(as("own2", true), tco, tco.Slug)
	is("a deletion while transferring", err, orgs.ErrChangePending)
	_, err = orgs.ApproveChange(as("own2", true), tco)
	check(t, err)
	has("approved", subjects(), "rcp@example.test: Own1 wants to transfer TRANSFER-CO to you")
	if offers, err := orgs.TransfersFor(ctx, "rcp"); err != nil || len(offers) != 1 || offers[0].Org.ID != tco.ID {
		t.Errorf("TransfersFor: %+v %v", offers, err)
	}
	_, err = orgs.AcceptTransfer(as("adm", true), tco)
	is("accepting another's transfer", err, orgs.ErrNoChange)
	_, err = orgs.AcceptTransfer(as("rcp", false), tco)
	is("accepting without proof", err, auth.ErrNotReauthenticated)
	_, err = orgs.AcceptTransfer(as("rcp", true), tco)
	check(t, err)
	_, err = orgs.ConfirmTransfer(as("own2", true), tco)
	is("confirming another owner's transfer", err, auth.ErrForbidden)
	c, err = orgs.ConfirmTransfer(as("own1", true), tco)
	check(t, err)
	if c.State != orgs.Waiting || c.DueAt == nil || time.Until(*c.DueAt) < 23*time.Hour {
		t.Errorf("confirmed: %+v", c)
	}
	subjects()
	if due, err := orgs.RunDue(ctx); err != nil || due.Transferred != 0 {
		t.Errorf("RunDue before the wait is over: %+v %v", due, err)
	}
	later := anetos.WithClock(ctx, func() time.Time { return time.Now().Add(25 * time.Hour) })
	if due, err := orgs.RunDue(later); err != nil || due.Transferred != 1 {
		t.Fatalf("RunDue after the wait: %+v %v", due, err)
	}
	ms, err := orgs.Members(ctx, tco)
	check(t, err)
	if len(ms) != 1 || ms[0].UserID != "rcp" || !slices.Equal(ms[0].Roles, []string{orgs.OwnerRole}) {
		t.Errorf("after the transfer: %+v", ms)
	}
	for _, u := range []string{"own1", "own2", "adm", "mem"} {
		if g, _ := rbac.Of(ctx, u); g.CanIn(tco.Scope(), orgs.Manage) || g.CanIn(projScope, soView) {
			t.Errorf("%s keeps access after the transfer", u)
		}
	}
	if _, err := db.Find[auth.Token](ctx, memTok.ID); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("the member's limited token after the transfer: %v", err)
	}
	if pending, _ := orgs.Invitations(ctx, tco); len(pending) != 0 {
		t.Errorf("invitations after the transfer: %d", len(pending))
	}
	if n, err := db.Query[stOTask](all).Count(); err != nil || n != 1 {
		t.Errorf("the data after the transfer: %d %v", n, err)
	}
	has("completed", subjects(), "own1@example.test: TRANSFER-CO was transferred", "adm@example.test: TRANSFER-CO was transferred", "rcp@example.test: TRANSFER-CO was transferred")

	// Canceled before the approval: the recipient, never offered it,
	// isn't told. Approving after its starter stopped owning the org.
	cco := newOrg("cancel-co")
	check(t, orgs.Assign(ctx, cco, "own2", cco.Scope(), orgs.OwnerRole))
	_, err = orgs.StartTransfer(as("own1", true), cco, "rcp", cco.Slug)
	check(t, err)
	subjects()
	check(t, orgs.CancelChange(as("own2", false), cco))
	got = subjects()
	has("canceled", got, "own1@example.test: The transfer of CANCEL-CO was canceled")
	noneTo("canceled before the approval", got, "rcp@example.test")
	_, err = orgs.StartTransfer(as("own1", true), cco, "rcp", cco.Slug)
	check(t, err)
	check(t, orgs.Unassign(ctx, cco, "own1", cco.Scope(), orgs.OwnerRole))
	_, err = orgs.ApproveChange(as("own2", true), cco)
	is("approving a transfer whose starter no longer owns the org", err, orgs.ErrNoChange)
	check(t, orgs.CancelChange(as("own2", false), cco))
	subjects()
	// A step in the caller's transaction that rolls back emails no one.
	err = db.Tx(as("own2", true), func(tc context.Context) error {
		if _, err := orgs.StartTransfer(tc, cco, "rcp", cco.Slug); err != nil {
			return err
		}
		return errors.New("rolled back")
	})
	if err == nil || err.Error() != "rolled back" {
		t.Errorf("a transfer in a transaction: %v", err)
	}
	if got := subjects(); len(got) != 0 {
		t.Errorf("emails for a rolled-back step: %q", got)
	}
	_, err = orgs.PendingChange(ctx, cco)
	is("a rolled-back transfer", err, orgs.ErrNoChange)

	// Changing another's owner role takes proof and emails the owners;
	// after one is taken away, no transfer or deletion starts for
	// ORGS_CHANGE_TTL (D482).
	cool := newOrg("cool-co")
	check(t, orgs.Assign(ctx, cool, "own2", cool.Scope(), orgs.OwnerRole))
	settle(cool)
	_, err = orgs.Invite(orgs.As(ctx, cool, "own1"), cool, "boss@example.test", orgs.Target{Scope: cool.Scope(), Roles: []string{orgs.OwnerRole}})
	is("inviting an owner without proof", err, auth.ErrNotReauthenticated)
	is("demoting an owner without proof", orgs.Unassign(as("own1", false), cool, "own2", cool.Scope(), orgs.OwnerRole), auth.ErrNotReauthenticated)
	is("removing an owner without proof", orgs.RemoveMember(as("own1", false), cool, "own2"), auth.ErrNotReauthenticated)
	subjects()
	check(t, orgs.Unassign(as("own1", true), cool, "own2", cool.Scope(), orgs.OwnerRole))
	has("an owner demoted", subjects(), "own1@example.test: Own2 is no longer an owner of COOL-CO", "own2@example.test: Own2 is no longer an owner of COOL-CO")
	_, err = orgs.StartDeletion(as("own1", true), cool, cool.Slug)
	is("deleting right after demoting the other owner", err, orgs.ErrOwnersChanged)
	_, err = orgs.StartTransfer(as("own1", true), cool, "rcp", cool.Slug)
	is("transferring right after demoting the other owner", err, orgs.ErrOwnersChanged)
	eightDays := func() time.Time { return time.Now().Add(8 * 24 * time.Hour) }
	if c, err := orgs.StartTransfer(anetos.WithClock(as("own1", true), eightDays), cool, "rcp", cool.Slug); err != nil || c.State != orgs.AwaitingAcceptance {
		t.Errorf("a transfer ORGS_CHANGE_TTL after: %+v %v", c, err)
	}
	check(t, orgs.CancelChange(as("own1", false), cool))
	check(t, orgs.Assign(ctx, cool, "own3", cool.Scope(), orgs.OwnerRole))
	check(t, orgs.RemoveMember(as("own3", false), cool, "own3")) // leaving takes no proof

	// No way around the approval: an accomplice owner can't start a
	// change for a settled owner to approve; a starter who left the owners
	// and came back is new again; orgs.As proves nothing, even inside a
	// proven request. Creating an org emails no one.
	subjects()
	byp := newOrg("byp-co")
	noneTo("creating an org", subjects(), "own1@example.test")
	check(t, orgs.Assign(ctx, byp, "own2", byp.Scope(), orgs.OwnerRole))
	settle(byp)
	sixDaysAgo := func() time.Time { return time.Now().Add(-6 * 24 * time.Hour) }
	check(t, orgs.Assign(anetos.WithClock(as("own1", true), sixDaysAgo), byp, "pup", byp.Scope(), orgs.OwnerRole))
	_, err = orgs.StartDeletion(as("pup", true), byp, byp.Slug)
	is("a deletion started by an accomplice owner", err, orgs.ErrOwnersChanged)
	is("making an owner through orgs.As in a proven request",
		orgs.Assign(orgs.As(as("own1", true), byp, "own2"), byp, "zed", byp.Scope(), orgs.OwnerRole), auth.ErrNotReauthenticated)
	_, err = orgs.Invite(orgs.As(as("own1", true), byp, "own2"), byp, "boss@example.test", orgs.Target{Scope: byp.Scope(), Roles: []string{orgs.OwnerRole}})
	is("inviting an owner through orgs.As in a proven request", err, auth.ErrNotReauthenticated)
	// Taking a new owner's role away: the wait ends when they'd have
	// been settled, a day later here, not ORGS_CHANGE_TTL from now.
	check(t, orgs.RemoveMember(as("own1", true), byp, "pup"))
	_, err = orgs.StartDeletion(as("own1", true), byp, byp.Slug)
	is("deleting right after removing a new owner", err, orgs.ErrOwnersChanged)
	twoDays := func() time.Time { return time.Now().Add(2 * 24 * time.Hour) }
	if c, err := orgs.StartDeletion(anetos.WithClock(as("own1", true), twoDays), byp, byp.Slug); err != nil || c == nil || c.State != orgs.AwaitingApproval {
		t.Fatalf("deleting once the removed new owner would have been settled: %+v %v", c, err)
	}
	check(t, orgs.Unassign(as("own2", true), byp, "own1", byp.Scope(), orgs.OwnerRole))
	check(t, orgs.Assign(as("own2", true), byp, "own1", byp.Scope(), orgs.OwnerRole))
	_, err = orgs.ApproveChange(as("own2", true), byp)
	is("approving the change of a starter who left the owners and came back", err, orgs.ErrOwnersChanged)
	check(t, orgs.CancelChange(as("own2", false), byp))

	// One owner: no approval; canceled; lapsed; refused at the end.
	solo := newOrg("solo-transfer")
	c, err = orgs.StartTransfer(as("own1", true), solo, "rcp", solo.Slug)
	check(t, err)
	if c.State != orgs.AwaitingAcceptance {
		t.Errorf("a sole owner's transfer: %s", c.State)
	}
	is("canceling as a stranger", orgs.CancelChange(as("adm", false), solo), orgs.ErrNoChange)
	check(t, orgs.CancelChange(as("rcp", false), solo)) // no proof needed to cancel
	_, err = orgs.PendingChange(ctx, solo)
	is("a canceled transfer", err, orgs.ErrNoChange)
	// Staff holding orgs.EnterAny and the change's permission, given
	// globally, cancel a change and restore an org too (the admin's org
	// pages), as themselves, without proof; EnterAny alone doesn't.
	reg, err := rbac.From(ctx)
	check(t, err)
	check(t, reg.DeclareRoles(
		rbac.Role{Name: "support", Permissions: []rbac.Permission{orgs.EnterAny, orgs.Delete, orgs.Transfer}},
		rbac.Role{Name: "peeker", Permissions: []rbac.Permission{orgs.EnterAny}},
	))
	check(t, rbac.Assign(ctx, "helper", rbac.Global, "support"))
	check(t, rbac.Assign(ctx, "peeker", rbac.Global, "peeker"))
	sc := newOrg("staff-cancel")
	_, err = orgs.StartTransfer(as("own1", true), sc, "rcp", sc.Slug)
	check(t, err)
	subjects()
	is("canceling with EnterAny alone", orgs.CancelChange(as("peeker", false), sc), orgs.ErrNoChange)
	is("canceling as another user through orgs.As", orgs.CancelChange(orgs.As(as("helper", false), sc, "peeker"), sc), orgs.ErrNoChange)
	check(t, orgs.CancelChange(as("helper", false), sc))
	has("canceled by staff", subjects(), "own1@example.test: The transfer of STAFF-CANCEL was canceled")
	_, err = orgs.PendingChange(ctx, sc)
	is("a transfer canceled by staff", err, orgs.ErrNoChange)
	is("canceling as staff without a change", orgs.CancelChange(as("helper", false), sc), orgs.ErrNoChange)
	_, err = orgs.StartTransfer(as("own1", true), solo, "rcp", solo.Slug)
	check(t, err)
	week := anetos.WithClock(ctx, func() time.Time { return time.Now().Add(8 * 24 * time.Hour) })
	if due, err := orgs.RunDue(week); err != nil || due.Lapsed < 1 {
		t.Errorf("RunDue after a week: %+v %v", due, err)
	}
	_, err = orgs.AcceptTransfer(as("rcp", true), solo)
	is("accepting a lapsed transfer", err, orgs.ErrNoChange)
	_, err = orgs.StartTransfer(as("own1", true), solo, "rcp", solo.Slug)
	check(t, err)
	_, err = orgs.AcceptTransfer(as("rcp", true), solo)
	check(t, err)
	_, err = orgs.ConfirmTransfer(as("own1", true), solo)
	check(t, err)
	o.BeforeTransfer(func(_ context.Context, org *orgs.Org, from, to string) error {
		if org.ID == solo.ID {
			return errors.New("no payment method")
		}
		return nil
	})
	if due, err := orgs.RunDue(later); err != nil || due.Transferred != 0 || due.Lapsed != 1 {
		t.Errorf("RunDue with the hook refusing: %+v %v", due, err)
	}
	o.BeforeTransfer(nil)
	if ms, _ := orgs.Members(ctx, solo); len(ms) != 1 || ms[0].UserID != "own1" {
		t.Errorf("a refused transfer changed the members: %+v", ms)
	}
	_, err = orgs.StartTransfer(as("own1", true), solo, "own1", solo.Slug)
	is("a transfer to oneself", err, orgs.ErrNoChange)

	// Deletion: approved, restored; at once; purged.
	del := newOrg("delete-co")
	check(t, orgs.Assign(ctx, del, "own2", del.Scope(), orgs.OwnerRole))
	check(t, orgs.Assign(ctx, del, "adm", del.Scope(), orgs.AdminRole))
	delAll := orgs.In(ctx, del)
	dp := stOProject{Name: "doomed"}
	check(t, db.Create(delAll, &dp))
	check(t, db.Create(delAll, &stOTask{ProjectID: dp.ID, Title: "doomed"}))
	dtag := stOTag{Name: "doomed"}
	check(t, db.Create(delAll, &dtag))
	_, err = db.Query[stOProject](delAll).Where(db.C("id").Eq(dp.ID)).Update(db.Col[int64]("tag_id").Set(dtag.ID))
	check(t, err)
	check(t, db.Create(delAll, &stONote{ProjectID: &dp.ID, Body: "doomed"}))
	_, err = orgs.StartDeletion(as("own1", true), del, "delete-c0")
	is("deleting with a mistyped slug", err, orgs.ErrSlugMismatch)
	_, err = orgs.StartDeletion(as("adm", true), del, del.Slug)
	is("deleting as an admin", err, auth.ErrForbidden)
	c, err = orgs.StartDeletion(as("own1", true), del, del.Slug)
	check(t, err)
	if c == nil || c.State != orgs.AwaitingApproval {
		t.Fatalf("a deletion with another owner: %+v", c)
	}
	subjects()
	settle(del)
	_, err = orgs.ApproveChange(as("own2", true), del)
	check(t, err)
	_, err = orgs.Find(ctx, del.Slug)
	is("a deleted org", err, db.ErrNotFound)
	_, err = orgs.LimitTo(ctx, del, "own2", rbac.ChainOf(del.Scope(), rbac.ScopeOf("project", dp.ID)))
	is("a token limited to a deleted org's resource", err, db.ErrNotFound)
	if of, _ := orgs.Of(ctx, "adm"); slices.ContainsFunc(of, func(org orgs.Org) bool { return org.ID == del.ID }) {
		t.Error("a deleted org in orgs.Of")
	}
	has("deleted", subjects(), "own1@example.test: DELETE-CO was deleted", "own2@example.test: DELETE-CO was deleted", "adm@example.test: DELETE-CO was deleted")
	if d, err := orgs.DeletedOrgs(ctx, "own2"); err != nil || len(d) != 1 || d[0].ID != del.ID {
		t.Errorf("DeletedOrgs: %+v %v", d, err)
	}
	if d, _ := orgs.DeletedOrgs(ctx, "adm"); len(d) != 0 {
		t.Errorf("an admin's DeletedOrgs: %+v", d)
	}
	is("restoring as an admin", orgs.Restore(as("adm", false), del), db.ErrNotFound)
	_, err = orgs.Enter(as("own2", false), del)
	is("entering a deleted org", err, db.ErrNotFound)
	check(t, orgs.Restore(as("own2", false), del))
	if _, err := orgs.Find(ctx, del.Slug); err != nil {
		t.Errorf("a restored org: %v", err)
	}
	check(t, orgs.RemoveMember(ctx, del, "own2"))
	if c, err := orgs.StartDeletion(as("own1", true), del, del.Slug); err != nil || c != nil {
		t.Fatalf("a sole owner's deletion: %+v %v", c, err)
	}
	if due, err := orgs.RunDue(ctx); err != nil || due.Purged != 0 {
		t.Errorf("RunDue during the grace: %+v %v", due, err)
	}
	monthLater := func() time.Time { return time.Now().Add(31 * 24 * time.Hour) }
	month := anetos.WithClock(ctx, monthLater)
	is("restoring after the grace", orgs.Restore(anetos.WithClock(as("own1", false), monthLater), del), db.ErrNotFound)
	o.BeforePurge(func(_ context.Context, org *orgs.Org) error {
		if org.ID == del.ID {
			return errors.New("the files aren't gone yet")
		}
		return nil
	})
	if due, err := orgs.RunDue(month); err == nil || due.Purged != 0 {
		t.Errorf("RunDue with BeforePurge refusing: %+v %v", due, err)
	}
	o.BeforePurge(nil)
	if due, err := orgs.RunDue(month); err != nil || due.Purged != 1 {
		t.Errorf("RunDue after the grace: %+v %v", due, err)
	}
	unf := orgs.Unfiltered(ctx, "a test")
	for _, n := range []int64{
		cnt(db.Query[stOProject](unf).Where(db.C("org_id").Eq(del.ID)).Count()),
		cnt(db.Query[stOTask](unf).Where(db.C("org_id").Eq(del.ID)).Count()),
		cnt(db.Query[stOTag](unf).Where(db.C("org_id").Eq(del.ID)).Count()),
		cnt(db.Query[stONote](unf).Where(db.C("org_id").Eq(del.ID)).Count()),
		cnt(db.Query[orgs.Org](ctx).Where(db.C("id").Eq(del.ID)).Count()),
	} {
		if n != 0 {
			t.Errorf("rows left after the purge: %d", n)
		}
	}
	if g, _ := rbac.Of(ctx, "own1"); g.HasRoleIn(del.Scope(), orgs.OwnerRole) {
		t.Error("grants left after the purge")
	}
	again, err := orgs.Create(orgs.As(ctx, nil, "own1"), "delete-co", "Again")
	if err != nil || again.ID == del.ID {
		t.Fatalf("the purged org's slug: %v", err)
	}
	if c, err := orgs.StartDeletion(as("own1", true), again, again.Slug); err != nil || c != nil {
		t.Fatalf("a sole owner's deletion: %+v %v", c, err)
	}
	is("restoring with EnterAny alone", orgs.Restore(as("peeker", false), again), db.ErrNotFound)
	check(t, orgs.Restore(as("helper", false), again))
	if _, err := orgs.Find(ctx, again.Slug); err != nil {
		t.Errorf("an org restored by staff: %v", err)
	}

	// Deleting users: their personal org, an org they're alone in; not
	// the last owner of an org with others.
	pers, err := orgs.CreatePersonal(ctx, "gone", "Personal")
	check(t, err)
	alone := func() *orgs.Org {
		org, err := orgs.Create(orgs.As(ctx, nil, "gone"), "gone-alone", "Alone")
		check(t, err)
		return org
	}()
	shared, err := orgs.Create(orgs.As(ctx, nil, "keep"), "keep-shared", "Shared")
	check(t, err)
	check(t, orgs.Assign(ctx, shared, "gone", shared.Scope(), orgs.AdminRole))
	_, err = orgs.StartTransfer(as("keep", true), shared, "gone", shared.Slug)
	check(t, err)
	check(t, orgs.Assign(ctx, pers, "friend", pers.Scope(), orgs.AdminRole)) // a personal org can have members
	subjects()
	check(t, orgs.RemoveUser(ctx, "gone"))
	if i := slices.IndexFunc(sent.Sent(), func(m *mailer.Outgoing) bool { return m.To[0].Address == "friend@example.test" }); i < 0 || !strings.Contains(sent.Sent()[i].Text, "deleted with its owner's account") {
		t.Error("the email of a personal org deleted with its user, to its members")
	}
	has("deleting a user with a personal org that has members", subjects(), "friend@example.test: Personal was deleted")
	_, err = orgs.PendingChange(ctx, shared)
	is("a transfer to a deleted user", err, orgs.ErrNoChange)
	for _, org := range []*orgs.Org{pers, alone} {
		if _, err := orgs.FindByID(ctx, org.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("%s after its user was deleted: %v", org.Slug, err)
		}
	}
	if _, err := run("orgs:restore", "--owner=staffer", pers.Slug); err == nil {
		t.Error("orgs:restore of a deleted user's personal org")
	}
	if due, err := orgs.RunDue(ctx); err != nil || due.Purged != 1 {
		t.Errorf("RunDue after the user's deletion (their personal org): %+v %v", due, err)
	}
	if n := cnt(db.Query[orgs.Org](ctx).Where(db.C("id").Eq(pers.ID)).Count()); n != 0 {
		t.Error("the personal org of a deleted user wasn't purged")
	}
	is("staff restoring an org with no owner left", orgs.Restore(as("helper", false), alone), orgs.ErrNoOwner)
	if _, err := run("orgs:restore", alone.Slug); err == nil {
		t.Error("orgs:restore of an org without an owner, without --owner")
	}
	if out, err := run("orgs:restore", "--owner=staffer", alone.Slug); err != nil {
		t.Errorf("orgs:restore --owner: %q %v", out, err)
	}
	if ms, _ := orgs.Members(ctx, alone); len(ms) != 1 || ms[0].UserID != "staffer" {
		t.Errorf("the restored org's members: %+v", ms)
	}
	check(t, orgs.Assign(ctx, shared, "keep2", shared.Scope(), orgs.AdminRole))
	is("deleting the last owner of an org with others", orgs.RemoveUser(ctx, "keep"), orgs.ErrLastOwner)
	if out, err := run("orgs:run-due"); err != nil || !strings.Contains(out, "purged 0") {
		t.Errorf("orgs:run-due: %q %v", out, err)
	}

	// orgs:run-due in the app's schedule, whichever of schedule.New and
	// orgs.New comes first.
	for _, scheduleFirst := range []bool{true, false} {
		app2, err := anetos.New(anetos.WithSource(config.Map{"APP_URL": "https://example.test"}), anetos.WithLogOutput(io.Discard))
		check(t, err)
		anetos.Provide(app2, d(ctx))
		_, err = rbac.New(app2, []rbac.Permission{soView})
		check(t, err)
		var sch *schedule.Scheduler
		if scheduleFirst {
			sch, err = schedule.New(app2)
			check(t, err)
		}
		_, err = orgs.New(app2)
		check(t, err)
		if !scheduleFirst {
			sch, err = schedule.New(app2)
			check(t, err)
		}
		check(t, app2.Boot(context.WithoutCancel(ctx)))
		if !slices.ContainsFunc(sch.Tasks(), func(ti schedule.TaskInfo) bool { return ti.Name == "orgs:run-due" }) {
			t.Errorf("orgs:run-due isn't scheduled (schedule.New first: %v): %+v", scheduleFirst, sch.Tasks())
		}
		check(t, app2.Close())
	}
}
