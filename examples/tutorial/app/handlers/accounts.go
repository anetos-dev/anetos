package handlers

import (
	"context"

	"tracker/app/models"
)

// The account hooks (anetos make:auth): what else happens when a user is
// created or an account deleted, and where logging in leads. They do
// nothing yet; anetos make:orgs fills them in while this file is as
// make:auth wrote it.

// HomeURL is where logging in and registering lead (setupAuth's
// default), unless AUTH_HOME_URL names another page.
const HomeURL = "/dashboard"

// userCreated runs in the transaction that creates a user, at
// registration and at a first login with Google or GitHub: an error
// undoes the user.
func userCreated(ctx context.Context, u *models.User) error {
	return nil
}

// deletingUser runs in the transaction that deletes an account, before
// the user's row goes: an error keeps the account, and an accountKept
// error goes back to the settings page with its message.
func deletingUser(ctx context.Context, u *models.User) error {
	return nil
}

// accountKept is why an account can't be deleted yet, for its owner.
type accountKept struct {
	message string
}

// Error returns the message.
func (e *accountKept) Error() string { return e.message }
