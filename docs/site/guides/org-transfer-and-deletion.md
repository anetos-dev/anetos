---
title: Transfer and delete orgs
since: v0.8.0
group: "Organizations"
weight: 353
---

# Transfer and delete orgs

Let an org's owners hand it over to another user, or delete it, with
the approvals, proof and waiting periods that keep a mistake or a
stolen session from doing either (for users with a password: see step 1
for those who log in only with Google or GitHub).

The code here comes from [`examples/orgs`](../../../examples/orgs). The
flow, step by step, is in
[Organizations](../concepts/organizations.md#transfer-and-deletion).

## Before you start

- Organizations set up as in [Add organizations](add-organizations.md),
  with the users' addresses (`o.SetContacts`): each step is emailed to
  those it concerns.
- A scheduler ([Schedule tasks](scheduling.md)): package `orgs` adds
  `orgs:run-due` to it, every hour, to carry out confirmed transfers and
  purge deleted orgs. Without one, run `go run . orgs:run-due` hourly
  from cron.
- Password login, and two-factor authentication if you offer it: every
  step asks for them again.

## Steps

### 1. Ask for the password in the request

Each step but canceling needs the user to prove who they are in that
same request: `a.Reauthenticate` checks the password, and the
two-factor code for users who have it on. A confirmation from earlier
(`a.RequireConfirmed`) isn't enough; package `orgs` refuses a step
without it (`auth.ErrNotReauthenticated`, 403).

```go
// prove checks the user's password (and code) in this request: package
// orgs refuses a step of a transfer or a deletion, and making or removing
// another owner, without it (auth.ErrNotReauthenticated). A wrong
// password or code goes back to the form as its error.
func prove(c *web.Ctx, a *auth.Auth[*models.User], p Proof) error {
	err := a.Reauthenticate(c, p.Password, p.Code)
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		return validate.Fail("password", i18n.T(c, "orgs.errors.password"))
	case errors.Is(err, auth.ErrTwoFactorRequired), errors.Is(err, auth.ErrInvalidCode):
		return validate.Fail("code", i18n.T(c, "orgs.errors.code"))
	}
	return err
}
```

(Copied from [`examples/orgs/app/handlers/orgs_common.go`](../../../examples/orgs/app/handlers/orgs_common.go), region `prove`.)

A user who logs in with Google or GitHub only has no password: having
logged in within `AUTH_CONFIRM_TTL` counts instead, with the code. For
them, a session stolen in that time is enough.

### 2. Start a transfer

An owner starts it, to a user with a verified address, typing the org's
slug again. Personal orgs aren't transferred. Check the password before
looking the recipient up, so the form doesn't tell who has an account:

```go
// StartTransfer starts handing the org over to another user. Another
// owner approves it if the org has one, the recipient accepts it, its
// starter confirms it, and it happens after ORGS_TRANSFER_WAIT: the
// recipient is then its only owner, and its members, teams and
// invitations are gone. Its data stays.
func (h Settings) StartTransfer(c *web.Ctx, in TransferInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeIn(c, org.Scope(), orgs.Transfer); err != nil {
		return nil, err
	}
	// The password first: without it, the form mustn't tell whether an
	// address has an account.
	if err := prove(c, h.Auth, in.Proof); err != nil {
		return nil, err
	}
	to, err := models.Users.ByLogin(c, in.Email)
	if errors.Is(err, db.ErrNotFound) {
		return nil, validate.Fail("email", i18n.T(c, "orgs.errors.no_account"))
	}
	if err != nil {
		return nil, err
	}
	if _, err := orgs.StartTransfer(c, org, to.AuthID(), in.Slug); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.transfer_started"))
	return web.RedirectRoute("orgs.settings"), nil
}
```

(Copied from [`examples/orgs/app/handlers/settings_org.go`](../../../examples/orgs/app/handlers/settings_org.go), region `transfer`.)

### 3. Approve, accept and confirm

When the org has another owner, one of them approves
(`orgs.ApproveChange`); with one owner, or `ORGS_CHANGE_APPROVAL=false`,
the transfer goes straight to the recipient. Its starter confirms it
once the recipient has accepted:

```go
// ProofInput is a step's password and code.
type ProofInput struct {
	Proof
}

// ConfirmTransfer confirms an accepted transfer: its starter, again. It
// happens after ORGS_TRANSFER_WAIT.
func (h Settings) ConfirmTransfer(c *web.Ctx, in ProofInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := prove(c, h.Auth, in.Proof); err != nil {
		return nil, err
	}
	if _, err := orgs.ConfirmTransfer(c, org); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.transfer_confirmed"))
	return web.RedirectRoute("orgs.settings"), nil
}

// Approve approves a transfer or a deletion another owner started.
func (h Settings) Approve(c *web.Ctx, in ProofInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := prove(c, h.Auth, in.Proof); err != nil {
		return nil, err
	}
	change, err := orgs.ApproveChange(c, org)
	if err != nil {
		return nil, formError(c, err)
	}
	if change.Kind == orgs.ChangeDeletion { // approved: deleted now
		c.Session().Flash("status", i18n.T(c, "orgs.status.deleted", "org", org.Name))
		return web.RedirectRoute("orgs.index"), nil
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.approved"))
	return web.RedirectRoute("orgs.settings"), nil
}
```

(Copied from [`examples/orgs/app/handlers/settings_org.go`](../../../examples/orgs/app/handlers/settings_org.go), region `next-steps`.)

The recipient isn't a member, so they accept outside the org: their
orgs page lists the transfers offered to them (`orgs.TransfersFor`).

```go
// AcceptInput accepts a transfer: its ID and the user's password.
type AcceptInput struct {
	ID int64 `path:"id"`
	Proof
}

// AcceptTransfer accepts a transfer offered to the user: the owner who
// started it then confirms it, and it happens after the waiting period.
func (h Orgs) AcceptTransfer(c *web.Ctx, in AcceptInput) (web.Responder, error) {
	o, err := offer(c, in.ID)
	if err != nil {
		return nil, err
	}
	if err := prove(c, h.Auth, in.Proof); err != nil {
		return nil, err
	}
	if _, err := orgs.AcceptTransfer(c, &o.Org); err != nil {
		return nil, formError(c, err)
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.transfer_accepted", "org", o.Org.Name))
	return web.RedirectRoute("orgs.index"), nil
}
```

(Copied from [`examples/orgs/app/handlers/orgs.go`](../../../examples/orgs/app/handlers/orgs.go), region `accept`.)

`orgs.PendingChange` gives the org's transfer or deletion and the step
it waits for (`Change.State`), for the settings page. Its starter, its
recipient or any owner (or site staff holding `orgs.EnterAny` and
`orgs.Transfer` or `orgs.Delete` given globally, as from the admin)
cancels it with `orgs.CancelChange`, without a password, until it
happens; unless confirmed, it lapses after
`ORGS_CHANGE_TTL` (7 days).

### 4. Let it happen

A confirmed transfer waits `ORGS_TRANSFER_WAIT` (24 hours), while it can
still be canceled; then `orgs:run-due` carries it out: the recipient is
the org's only owner, and its members, teams, invitations and limited
tokens are gone. Its data stays.

To refuse some transfers (a recipient without a payment method, in an
app that bills orgs), set a hook, which runs when one starts and again
before it happens:

```go
// illustrative
o.BeforeTransfer(func(ctx context.Context, org *orgs.Org, from, to string) error {
	if !billing.HasCard(ctx, to) {
		return errors.New("the new owner needs a payment method")
	}
	return nil
})
```

### 5. Delete an org

An owner deletes it, typing its slug. With another owner, it waits for
their approval, as a transfer does; then the org is "not found" to
everyone, its invitations, pending transfer and limited tokens end, and
its members are emailed.

```go
// StartDeletion deletes the org, at once or once another owner approves:
// it is then "not found" to everyone, its owners may restore it from
// their orgs page for ORGS_DELETE_GRACE, and orgs:run-due purges it
// after.
func (h Settings) StartDeletion(c *web.Ctx, in DeleteInput) (web.Responder, error) {
	org, err := current(c)
	if err != nil {
		return nil, err
	}
	if err := rbac.AuthorizeIn(c, org.Scope(), orgs.Delete); err != nil {
		return nil, err
	}
	if err := prove(c, h.Auth, in.Proof); err != nil {
		return nil, err
	}
	change, err := orgs.StartDeletion(c, org, in.Slug)
	if err != nil {
		return nil, formError(c, err)
	}
	if change != nil { // waits for another owner
		c.Session().Flash("status", i18n.T(c, "orgs.status.deletion_started"))
		return web.RedirectRoute("orgs.settings"), nil
	}
	c.Session().Flash("status", i18n.T(c, "orgs.status.deleted", "org", org.Name))
	return web.RedirectRoute("orgs.index"), nil
}
```

(Copied from [`examples/orgs/app/handlers/settings_org.go`](../../../examples/orgs/app/handlers/settings_org.go), region `delete`.)

### 6. Restore it

Its owners see it with `orgs.DeletedOrgs` and bring it back with
`orgs.Restore` within `ORGS_DELETE_GRACE` (30 days): its members, roles
and teams are as they were.

```go
// Restore brings back a deleted org the user owns, within the grace
// period.
func (Orgs) Restore(c *web.Ctx, in OrgID) (web.Responder, error) {
	uid, err := auth.CurrentID(c)
	if err != nil {
		return nil, err
	}
	deleted, err := orgs.DeletedOrgs(c, uid)
	if err != nil {
		return nil, err
	}
	for i := range deleted {
		if deleted[i].ID == in.ID {
			if err := orgs.Restore(c, &deleted[i]); err != nil {
				return nil, err
			}
			c.Session().Flash("status", i18n.T(c, "orgs.status.restored", "org", deleted[i].Name))
			return web.RedirectRoute("orgs.index"), nil
		}
	}
	return nil, db.ErrNotFound
}
```

(Copied from [`examples/orgs/app/handlers/orgs.go`](../../../examples/orgs/app/handlers/orgs.go), region `restore`.)

After the grace, `orgs:run-due` purges it: its rows in every table
listed with `o.Own` (children first), its grants, teams and members,
and the org. Its slug is free again; the audit log keeps its entries.
Delete what package db doesn't know about (files, outside services) in
a hook, which an error makes run again at the next run:

```go
// illustrative
o.BeforePurge(func(ctx context.Context, org *orgs.Org) error {
	disk, err := storage.From(ctx)
	if err != nil {
		return err
	}
	_, err = disk.DeleteAll(ctx, "orgs/"+strconv.FormatInt(org.ID, 10))
	return err
})
```

Site staff restore a deleted org from the [admin](admin.md#6-manage-organizations)
(`orgs.Restore` lets them as it does owners when they hold
`orgs.EnterAny` and `orgs.Delete` given globally), or with
`orgs:restore <slug>`, which also gives an org with no owner left one:
`--owner=<user-id>`.

### 7. Delete users

When a user deletes their account, call `orgs.RemoveUser` in the same
transaction: it takes them out of every org, deletes their personal org
and the orgs where they are the only member (restorable by staff during
the grace), and ends the transfers they take part in. It refuses while
they are the last owner of an org with other members, who must transfer
it, give it another owner or delete it first (`orgs.ErrLastOwner`).
`examples/orgs` does it in `DeleteAccount`
([`app/handlers/settings.go`](../../../examples/orgs/app/handlers/settings.go)).

## Complete example

[`examples/orgs`](../../../examples/orgs): its settings page shows each
org's transfer and deletion forms, and the pending one's step, to its
owners.

## How it works

A transfer or a deletion is a row of `org_changes`, one at most per
org, with its state, starter, recipient, approver, and the times it is
due and lapses. Each step locks the org's row, checks the change is at
that step and the user may take it, and writes the change, the audit
entry (when the app has an audit log) and the emails (sent once the
transaction commits). With `ORGS_CHANGE_APPROVAL` on, a new owner of an
org that had one can't start or approve a change for `ORGS_CHANGE_TTL`,
and taking another owner's role away stops changes from starting for as
long: the other owners are emailed and have that long to react.

## Testing it

Move the test's clock past the waits with `app.Travel`, and run
`orgs.RunDue` as the scheduler would:

```go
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
```

(Copied from [`examples/orgs/flows_test.go`](../../../examples/orgs/flows_test.go), region `test-transfer`.)

```go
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
```

(Copied from [`examples/orgs/flows_test.go`](../../../examples/orgs/flows_test.go), region `test-deletion`.)

## Common problems

The codes below are package `orgs`' own (its errors' HTTP status). The
generated handlers show these 409s as a form error instead: on the slug
field of the transfer or deletion form, on the password field of a
step's form (approving, confirming, accepting); from the API, a 422
with `errors.slug` or `errors.password`.

**"the org's owners changed recently"** (409): with
`ORGS_CHANGE_APPROVAL` on, an owner was added less than
`ORGS_CHANGE_TTL` ago, or another's owner role was taken away. Wait, so
every owner can react. An owner added while a change waits for approval
can't approve it either: as both last `ORGS_CHANGE_TTL`, the change
lapses unless an owner from before approves it.

**"the org has a transfer or a deletion pending"** (409): an org has one
at a time. Cancel it first.

**"no such transfer or deletion pending"** (404): the step isn't the
one the change waits for (confirming before the recipient accepted), or
it lapsed.

**Not for a personal org** (409): personal orgs aren't transferred, nor
deleted on their own: they go with their user.

## Next steps

- [The orgs reference](../reference/orgs.md#transfer-and-deletion).
- [Settings](../reference/configuration.md#organizations).
