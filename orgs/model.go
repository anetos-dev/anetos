// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"errors"
	"net/http"
	"time"

	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/db/migrate"
)

// Org is an organization.
type Org struct {
	// ID is the org's primary key; its rbac scope is "org:<ID>".
	ID int64 `db:"id,pk" json:"id"`
	// Slug names the org in URLs: permanent, unique across the site.
	Slug string `db:"slug" json:"slug"`
	// Name is the org's name for people, which its owners and admins can
	// change.
	Name string `db:"name" json:"name"`
	// CreatedBy is the ID of the user who created the org.
	CreatedBy string `db:"created_by" json:"-"`
	// PersonalFor is the ID of the user whose personal org it is
	// ([CreatePersonal]); nil for other orgs.
	PersonalFor *string `db:"personal_for" json:"-"`
	// DeletedAt is when the org was deleted ([StartDeletion]); nil for
	// an org in use. A deleted org is "not found" until it is restored
	// or purged.
	DeletedAt *time.Time `db:"deleted_at" json:"-"`
	// DeletedBy is who deleted it, "" for an org in use.
	DeletedBy string `db:"deleted_by" json:"-"`
	// PurgeAt is when a deleted org's data goes for good
	// (ORGS_DELETE_GRACE); nil for an org in use.
	PurgeAt *time.Time `db:"purge_at" json:"-"`
	// OwnerRemovedAt is when someone last took another user's owner role
	// away; for ORGS_CHANGE_TTL after it, no transfer or deletion starts
	// ([ErrOwnersChanged]).
	OwnerRemovedAt *time.Time `db:"owner_removed_at" json:"-"`
	db.Timestamps
}

// IsPersonal reports whether the org is a user's personal org.
func (o *Org) IsPersonal() bool { return o.PersonalFor != nil }

// TableName returns the orgs' table.
func (Org) TableName() string { return "orgs" }

// Scope returns the org's rbac scope, "org:<ID>": the tenant its
// resources' chains start with (rbac.ChainOf(org.Scope(), …)).
func (o *Org) Scope() rbac.Scope { return rbac.ScopeOf(Kind, o.ID) }

// Owned makes a model org-owned: embed it, and list the model with
// [Orgs.Own]. It adds the org_id column, which package db fills from the
// current org on insert and filters every statement by.
type Owned struct {
	// OrgID is the ID of the org the row belongs to.
	OrgID int64 `db:"org_id" json:"org_id"`
}

func (Owned) orgOwned() {}

// owner is implemented by the models embedding Owned.
type owner interface{ orgOwned() }

// memberRow is a member's seat in an org: anyone with a grant or a group
// in it has one.
type memberRow struct {
	ID        int64     `db:"id,pk"`
	OrgID     int64     `db:"org_id"`
	UserID    string    `db:"user_id"`
	JoinedAt  time.Time `db:"joined_at"`
	InvitedBy string    `db:"invited_by"`
	// OwnerSince is when they became an owner of an org that had another
	// one; nil for its first owner and for non-owners.
	OwnerSince *time.Time `db:"owner_since"`
}

func (memberRow) TableName() string { return "org_members" }

var (
	colID     = db.Col[int64]("id")
	colOrgID  = db.Col[int64]("org_id")
	colSlug   = db.Col[string]("slug")
	colName   = db.Col[string]("name")
	colUserID = db.Col[string]("user_id")

	colPersonalFor  = db.Col[string]("personal_for")
	colDeletedAt    = db.Col[*time.Time]("deleted_at")
	colDeletedBy    = db.Col[string]("deleted_by")
	colPurgeAt      = db.Col[*time.Time]("purge_at")
	colOwnerRemoved = db.Col[*time.Time]("owner_removed_at")
	colOwnerSince   = db.Col[*time.Time]("owner_since")
)

// Migrations returns the migrations creating the package's tables (orgs,
// org_members, org_invitations, org_changes), for migrate.New. They need
// rbac's ([rbac.Migrations]).
func Migrations() *migrate.Set {
	s := migrate.NewSet("orgs")
	s.AddFunc("2026_12_12_000100_create_orgs_tables",
		func(s *migrate.Schema) error {
			if err := s.Create("orgs", func(t *migrate.Table) {
				t.ID()
				t.String("slug", 40).Unique()
				t.String("name", 100)
				t.String("created_by", 100)
				t.Timestamps()
			}); err != nil {
				return err
			}
			if err := s.Create("org_members", func(t *migrate.Table) {
				t.ID()
				t.ForeignID("org_id").References("orgs").CascadeOnDelete()
				t.String("user_id", 100)
				t.Timestamp("joined_at")
				t.String("invited_by", 100).Default("")
				t.Unique("org_id", "user_id")
				t.Index("user_id")
			}); err != nil {
				return err
			}
			if s.Dialect() == "mysql" {
				// User IDs compare byte for byte, as rbac's.
				return s.Exec("ALTER TABLE org_members MODIFY user_id VARBINARY(400) NOT NULL, MODIFY invited_by VARBINARY(400) NOT NULL DEFAULT ''")
			}
			return nil
		},
		func(s *migrate.Schema) error {
			return errors.Join(s.Drop("org_members"), s.Drop("orgs"))
		})
	s.AddFunc("2026_12_12_000200_add_orgs_personal_for", func(s *migrate.Schema) error {
		if err := s.Alter("orgs", func(t *migrate.Table) {
			t.String("personal_for", 100).Nullable().Unique()
		}); err != nil {
			return err
		}
		if s.Dialect() == "mysql" {
			return s.Exec("ALTER TABLE orgs MODIFY personal_for VARBINARY(400) NULL")
		}
		return nil
	}, func(s *migrate.Schema) error {
		return s.Alter("orgs", func(t *migrate.Table) {
			t.DropUnique("personal_for")
			t.DropColumn("personal_for")
		})
	})
	s.AddFunc("2026_12_12_000300_create_org_invitations_table", func(s *migrate.Schema) error {
		if err := s.Create("org_invitations", func(t *migrate.Table) {
			t.ID()
			t.ForeignID("org_id").References("orgs").CascadeOnDelete()
			t.String("email", 254)
			t.String("email_key", 254)
			t.String("scope", 100).Default("")
			t.JSON("roles")
			t.ForeignID("team_id").Nullable().References("rbac_groups").CascadeOnDelete()
			t.String("invited_by", 100)
			t.String("token_hash", 64).Unique()
			t.Timestamp("expires_at")
			t.Timestamps()
			t.Unique("org_id", "email_key")
			t.Index("email_key")
			t.Index("expires_at")
		}); err != nil {
			return err
		}
		if s.Dialect() == "mysql" {
			// Compared byte for byte, as rbac's: an address or a scope
			// differing only in case or accents is another one.
			return s.Exec("ALTER TABLE org_invitations MODIFY invited_by VARBINARY(400) NOT NULL, MODIFY email_key VARBINARY(1016) NOT NULL, MODIFY scope VARBINARY(400) NOT NULL DEFAULT ''")
		}
		return nil
	}, func(s *migrate.Schema) error { return s.Drop("org_invitations") })
	s.AddFunc("2026_12_12_000400_add_orgs_transfers_and_deletion", func(s *migrate.Schema) error {
		if err := s.Alter("orgs", func(t *migrate.Table) {
			t.Timestamp("deleted_at").Nullable()
			t.String("deleted_by", 100).Default("")
			t.Timestamp("purge_at").Nullable()
			t.Timestamp("owner_removed_at").Nullable()
			t.Index("purge_at")
		}); err != nil {
			return err
		}
		if err := s.Alter("org_members", func(t *migrate.Table) {
			t.Timestamp("owner_since").Nullable()
		}); err != nil {
			return err
		}
		if err := s.Create("org_changes", func(t *migrate.Table) {
			t.ID()
			t.ForeignID("org_id").Unique().References("orgs").CascadeOnDelete()
			t.String("kind", 20)
			t.String("state", 30)
			t.String("started_by", 100)
			t.String("to_user", 100).Default("")
			t.String("approved_by", 100).Default("")
			t.Timestamp("due_at").Nullable()
			t.Timestamp("expires_at")
			t.Timestamps()
			t.Index("to_user")
			t.Index("started_by")
		}); err != nil {
			return err
		}
		if s.Dialect() == "mysql" {
			return errors.Join(
				s.Exec("ALTER TABLE orgs MODIFY deleted_by VARBINARY(400) NOT NULL DEFAULT ''"),
				s.Exec("ALTER TABLE org_changes MODIFY started_by VARBINARY(400) NOT NULL, MODIFY to_user VARBINARY(400) NOT NULL DEFAULT '', MODIFY approved_by VARBINARY(400) NOT NULL DEFAULT ''"))
		}
		return nil
	}, func(s *migrate.Schema) error {
		return errors.Join(s.Drop("org_changes"),
			s.Alter("org_members", func(t *migrate.Table) { t.DropColumn("owner_since") }),
			s.Alter("orgs", func(t *migrate.Table) {
				t.DropIndex("purge_at")
				t.DropColumn("deleted_at", "deleted_by", "purge_at", "owner_removed_at")
			}))
	})
	return s
}

// OwnedColumns adds an org-owned table's org_id column, with a foreign key
// to orgs, and a unique key on (org_id, id) for its children's composite
// foreign keys ([References]):
//
//	s.Create("projects", func(t *migrate.Table) {
//		t.ID()
//		orgs.OwnedColumns(t)
//		t.String("name", 100)
//		t.Unique("org_id", "name") // unique keys include org_id
//	})
func OwnedColumns(t *migrate.Table) {
	t.ForeignID("org_id").References("orgs")
	t.Unique("org_id", "id")
}

// References adds a composite foreign key from (org_id, column) to table's
// (org_id, id): the database then refuses a row pointing at another org's,
// under the filters. table must have [OwnedColumns]:
//
//	t.ForeignID("project_id")
//	orgs.References(t, "project_id", "projects").CascadeOnDelete()
func References(t *migrate.Table, column, table string) *migrate.Foreign {
	return t.Foreign("org_id", column).References(table, "org_id", "id")
}

// Errors. Those with a status can be returned by a handler as they are.
var (
	// ErrNoOrg is wrapped by the error of a statement on an org-owned
	// model with no current org ([Orgs.Group], [As], [Each]): the app's
	// bug (500).
	ErrNoOrg = errors.New("orgs: no current org")
	// ErrNoUser is wrapped by the error of a statement on a resource or a
	// child with no user to show it to: the app's bug (500).
	ErrNoUser = errors.New("orgs: no user to show the org's resources to")
	// ErrInvalidSlug is returned for a slug that isn't one, or is
	// reserved (422).
	ErrInvalidSlug error = &statusError{"orgs: invalid slug", http.StatusUnprocessableEntity}
	// ErrSlugTaken is returned for a slug another org has (409).
	ErrSlugTaken error = &statusError{"orgs: the slug is taken", http.StatusConflict}
	// ErrNoOwner is returned when staff restore a deleted org with no
	// owner left: restore it with orgs:restore --owner=<user-id> (409).
	ErrNoOwner error = &statusError{"orgs: the org has no owner left", http.StatusConflict}
	// ErrInvalidName is returned for an org's name that is empty or
	// longer than 100 characters (422).
	ErrInvalidName error = &statusError{"orgs: invalid name", http.StatusUnprocessableEntity}
	// ErrLastOwner is returned when a change would leave an org without
	// an owner (409).
	ErrLastOwner error = &statusError{"orgs: the org's last owner can't go", http.StatusConflict}
	// ErrNotMember is returned for a user without a seat in the org (404).
	ErrNotMember error = &statusError{"orgs: not a member of the org", http.StatusNotFound}
	// ErrTeamOwner is returned when giving a team the owner role: owners
	// are people (422).
	ErrTeamOwner error = &statusError{"orgs: a team can't be an org's owner", http.StatusUnprocessableEntity}
	// ErrPersonalOrg is returned for what a personal org refuses: being
	// transferred, deleted by itself (it goes with its user, [RemoveUser]),
	// restored, or losing its user as owner (409).
	ErrPersonalOrg error = &statusError{"orgs: not for a personal org", http.StatusConflict}
	// ErrInvitationInvalid is returned for an invitation that doesn't
	// exist, has expired, was used or revoked, or whose inviter can no
	// longer give what it gives (404).
	ErrInvitationInvalid error = &statusError{"orgs: the invitation is invalid or has expired", http.StatusNotFound}
	// ErrWrongEmail is returned when a user accepts an invitation for
	// another email address than their verified one (403).
	ErrWrongEmail error = &statusError{"orgs: the invitation is for another email address", http.StatusForbidden}
	// ErrEmailNotVerified is returned when a user without a verified
	// email address creates an org or invites, with [Orgs.SetContacts]
	// set (403).
	ErrEmailNotVerified error = &statusError{"orgs: verify your email address first", http.StatusForbidden}
	// ErrInvalidEmail is returned for an invitation to something that
	// isn't an email address (422).
	ErrInvalidEmail error = &statusError{"orgs: invalid email address", http.StatusUnprocessableEntity}
	// ErrSlugMismatch is returned when the slug typed to confirm a
	// transfer or a deletion isn't the org's (422).
	ErrSlugMismatch error = &statusError{"orgs: the slug typed isn't the org's", http.StatusUnprocessableEntity}
	// ErrRawSQL is returned for SQL written by hand (db.Raw, db.Exec, a
	// query's Join or WhereRaw…) that names an org-owned table, outside
	// [Unfiltered]: the row filters can't cover it (500, a programming
	// error).
	ErrRawSQL error = &statusError{"orgs: SQL written by hand names an org-owned table", http.StatusInternalServerError}
	// ErrOwnersChanged is returned for a transfer or a deletion started
	// within ORGS_CHANGE_TTL of an owner's removal by someone else, or
	// started or approved by an owner of less than ORGS_CHANGE_TTL (with
	// ORGS_CHANGE_APPROVAL on, in an org that had an owner): owners are told
	// of each change and have that long to act (409).
	ErrOwnersChanged error = &statusError{"orgs: the org's owners changed recently", http.StatusConflict}
	// ErrChangePending is returned when an org already has a transfer or
	// a deletion pending (409).
	ErrChangePending error = &statusError{"orgs: the org has a transfer or a deletion pending", http.StatusConflict}
	// ErrNoChange is returned for a step of a transfer or a deletion the
	// org doesn't have pending, or not at that step (404).
	ErrNoChange error = &statusError{"orgs: no such transfer or deletion pending", http.StatusNotFound}
)

type statusError struct {
	msg    string
	status int
}

func (e *statusError) Error() string   { return e.msg }
func (e *statusError) HTTPStatus() int { return e.status }

// appBug is an error of the app's code (500).
type appBug struct{ err error }

func (e appBug) Error() string   { return e.err.Error() }
func (e appBug) Unwrap() error   { return e.err }
func (e appBug) HTTPStatus() int { return http.StatusInternalServerError }
