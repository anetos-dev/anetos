// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"

	"bookmarks/app/models"
)

// The account hooks (anetos make:auth): what else happens when a user is
// created. It does nothing yet; anetos make:orgs fills it in while this
// file is as make:auth wrote it.

// userCreated runs in the transaction that creates a user, at
// registration: an error undoes the user.
func userCreated(ctx context.Context, u *models.User) error {
	return nil
}
