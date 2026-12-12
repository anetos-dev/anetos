// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"anetos.dev/anetos/db"
)

// CreatePersonal creates the user's personal org, named name (the app's
// words, from its catalog: "Personal", "Ada's workspace"), with the user
// its owner; it returns the one they have if any. Its slug is generated
// ("u-" and ten random letters and digits), so no username shows in
// URLs; its name can change. Call it when a user registers, and the
// orgs:personal command for users who registered before. With
// ORGS_PERSONAL=false, it does nothing and returns nil, nil.
func CreatePersonal(ctx context.Context, userID, name string) (*Org, error) {
	o, err := from(ctx)
	if err != nil {
		return nil, err
	}
	if !o.cfg.Personal {
		return nil, nil
	}
	if userID == "" || len(userID) > 100 {
		return nil, fmt.Errorf("orgs: invalid user ID %q (1 to 100 bytes)", userID)
	}
	if name, err = checkName(name); err != nil {
		return nil, err
	}
	if org, err := Personal(ctx, userID); err == nil || !errors.Is(err, db.ErrNotFound) {
		return org, err
	}
	for range 5 {
		slug := "u-" + randomText(10)
		if taken, err := db.Query[Org](ctx).Where(colSlug.Eq(slug)).Exists(); err != nil {
			return nil, err
		} else if taken {
			continue
		}
		org, err := create(ctx, &Org{Slug: slug, Name: name, CreatedBy: userID, PersonalFor: &userID}, userID)
		if err != nil && !db.InTx(ctx) {
			// Two at once for one user (a sign-up sent twice): the other's.
			if p, perr := Personal(context.WithoutCancel(ctx), userID); perr == nil {
				return p, nil
			}
		}
		return org, err
	}
	return nil, errors.New("orgs: no free slug for a personal org after 5 tries")
}

// Personal returns the user's personal org, or db.ErrNotFound (404).
func Personal(ctx context.Context, userID string) (*Org, error) {
	rows, err := db.Query[Org](ctx).Where(colPersonalFor.Eq(userID), colDeletedAt.IsNull()).Get()
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if p := rows[i].PersonalFor; p != nil && *p == userID { // not a database comparing without case
			return &rows[i], nil
		}
	}
	return nil, db.ErrNotFound
}

// randomText returns n random lowercase letters and digits.
func randomText(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	rand.Read(b) //nolint:errcheck // crypto/rand.Read doesn't fail
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

// Users walks the app's users, for the orgs:personal command: fn calls
// each with a user's ID and the name of their personal org.
type Users func(ctx context.Context, each func(userID, name string) error) error

// SetUsers gives the orgs:personal command the app's users, to create
// the personal orgs of those without one:
//
//	o.SetUsers(func(ctx context.Context, each func(id, name string) error) error {
//		for u, err := range db.Query[models.User](ctx).All() {
//			if err != nil {
//				return err
//			}
//			if err := each(strconv.FormatInt(u.ID, 10), "Personal"); err != nil {
//				return err
//			}
//		}
//		return nil
//	})
func (o *Orgs) SetUsers(fn Users) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.users = fn
}
