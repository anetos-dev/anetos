// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"errors"
	"strconv"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/validate"
	"anetos.dev/anetos/web"

	"anetos.dev/anetos/examples/orgs/app/models"
)

// errNoOrg is a route of an org's without one: a bug in routes/orgs.go.
var errNoOrg = errors.New("handlers: the route isn't in o.Group")

// region: current

// current returns the request's org, which o.Group found from the path.
func current(ctx context.Context) (*orgs.Org, error) {
	org, ok := orgs.Current(ctx)
	if !ok {
		return nil, errNoOrg
	}
	return org, nil
}

// endregion

// Proof is what a form taking a dangerous step asks for: the password,
// and the two-factor code for users who have it on.
type Proof struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

// region: prove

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

// endregion

// formErrors are the errors of package orgs a form shows next to a field,
// with their message's key; any other goes to the error page.
var formErrors = []struct {
	err   error
	field string
	key   string
}{
	{orgs.ErrInvalidSlug, "slug", "orgs.errors.invalid_slug"},
	{orgs.ErrSlugTaken, "slug", "orgs.errors.slug_taken"},
	{orgs.ErrInvalidName, "name", "orgs.errors.invalid_name"},
	{orgs.ErrSlugMismatch, "slug", "orgs.errors.slug_mismatch"},
	{orgs.ErrEmailNotVerified, "email", "orgs.errors.verify_email"},
	{orgs.ErrInvalidEmail, "email", "orgs.errors.invalid_email"},
	{orgs.ErrLastOwner, "role", "orgs.errors.last_owner"},
	{orgs.ErrTeamOwner, "role", "orgs.errors.team_owner"},
	{orgs.ErrPersonalOrg, "slug", "orgs.errors.personal"},
	{orgs.ErrChangePending, "slug", "orgs.errors.change_pending"},
	{orgs.ErrOwnersChanged, "slug", "orgs.errors.owners_changed"},
	{auth.ErrNotReauthenticated, "password", "orgs.errors.password"},
}

// formError turns err into a form's error when it is one of formErrors.
func formError(ctx context.Context, err error) error {
	for _, f := range formErrors {
		if errors.Is(err, f.err) {
			return validate.Fail(f.field, i18n.T(ctx, f.key))
		}
	}
	return err
}

// userID is a user's ID as packages auth and orgs take it.
func userID(id int64) string { return strconv.FormatInt(id, 10) }

// usersByID loads the users with the IDs, for names on the pages.
func usersByID(ctx context.Context, ids []string) (map[string]models.User, error) {
	nums := make([]int64, 0, len(ids))
	for _, id := range ids {
		if n, err := strconv.ParseInt(id, 10, 64); err == nil {
			nums = append(nums, n)
		}
	}
	users := map[string]models.User{}
	if len(nums) == 0 {
		return users, nil
	}
	rows, err := db.Query[models.User](ctx).Where(models.UserCols.ID.In(nums...)).Get()
	if err != nil {
		return nil, err
	}
	for _, u := range rows {
		users[userID(u.ID)] = u
	}
	return users, nil
}
