// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/cache"
	"anetos.dev/anetos/cmd"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/schedule"
)

// Due is what [RunDue] did.
type Due struct {
	// Transferred are the transfers that happened.
	Transferred int
	// Lapsed are the transfers and deletions that lapsed, or no longer
	// held.
	Lapsed int
	// Purged are the deleted orgs purged.
	Purged int
}

// RunDue carries out what is due: confirmed transfers whose wait is
// over, transfers and deletions that lapsed, and deleted orgs whose
// grace is over, purged. The orgs:run-due command runs it, every hour in
// the app's schedule when it has a scheduler (schedule.New). Each org's
// work is its own transaction, so one that fails (a purge refused by
// [Orgs.BeforePurge]) is tried again at the next run, and the others go
// on; the errors are joined.
func RunDue(ctx context.Context) (Due, error) {
	o, err := from(ctx)
	if err != nil {
		return Due{}, err
	}
	var due Due
	var errs []error
	now := anetos.Now(ctx).UTC()
	lapsed, err := db.Query[Change](ctx).Where(colState.Ne(Waiting), db.Col[time.Time]("expires_at").Lte(now)).OrderBy(colID.Asc()).Get()
	if err != nil {
		return due, err
	}
	for _, c := range lapsed {
		ok, err := o.lapse(ctx, c)
		if err != nil {
			errs = append(errs, err)
		} else if ok {
			due.Lapsed++
		}
	}
	ready, err := db.Query[Change](ctx).Where(colState.Eq(Waiting), colDueAt.Lte(&now)).OrderBy(colID.Asc()).Get()
	if err != nil {
		return due, err
	}
	for _, c := range ready {
		done, ended, err := o.completeTransfer(ctx, c)
		switch {
		case err != nil && !errors.Is(err, db.ErrNotFound):
			errs = append(errs, fmt.Errorf("orgs: transfer %d: %w", c.ID, err))
		case done:
			due.Transferred++
		case ended:
			due.Lapsed++
		}
	}
	purge, err := db.Query[Org](ctx).Where(colDeletedAt.NotNull(), colPurgeAt.Lte(&now)).OrderBy(colID.Asc()).Get()
	if err != nil {
		return due, err
	}
	for i := range purge {
		purged, err := o.purge(ctx, &purge[i])
		if err != nil {
			errs = append(errs, err)
		} else if purged {
			due.Purged++
		}
	}
	return due, errors.Join(errs...)
}

// lapse ends a change whose time ran out, if it still has.
func (o *Orgs) lapse(ctx context.Context, c Change) (bool, error) {
	org, err := FindByID(ctx, c.OrgID)
	if errors.Is(err, db.ErrNotFound) {
		return false, nil // deleted meanwhile: its changes went with it
	}
	if err != nil {
		return false, err
	}
	ended := false
	err = db.Tx(ctx, func(ctx context.Context) error {
		if err := lockAny(ctx, org); err != nil {
			return err
		}
		cur, err := db.Query[Change](ctx).Where(colID.Eq(c.ID)).ForUpdate().First()
		if errors.Is(err, db.ErrNotFound) || err == nil && (cur.State == Waiting || anetos.Now(ctx).Before(cur.ExpiresAt)) {
			return nil
		}
		if err != nil {
			return err
		}
		ended = true
		return o.endChange(ctx, org, &cur, "expired", "")
	})
	if err == nil && ended {
		o.noticeStep(ctx, org, &c, c.Kind+"_canceled")
	}
	return ended, err
}

// dueCommands are orgs:run-due and orgs:restore.
func (o *Orgs) dueCommands() []cmd.Command {
	return []cmd.Command{
		{
			Name:        "orgs:run-due",
			Description: "Carry out due transfers, end lapsed ones, purge deleted orgs past their grace (hourly in the schedule)",
			Run: func(ctx context.Context, args *cmd.Args) error {
				if len(args.Args) > 0 {
					return cmd.Usagef("orgs:run-due takes no arguments")
				}
				due, err := RunDue(ctx)
				fmt.Fprintf(args.Stdout, "Transferred %d orgs, ended %d lapsed transfers or deletions, purged %d deleted orgs.\n", due.Transferred, due.Lapsed, due.Purged)
				return err
			},
		},
		{
			Name:        "orgs:restore",
			Usage:       "[--owner=<user-id>] <slug>",
			Description: "Restore a deleted org before it is purged (--owner gives it an owner, for one deleted with its last member)",
			Run: func(ctx context.Context, args *cmd.Args) error {
				fs := flag.NewFlagSet("orgs:restore", flag.ContinueOnError)
				owner := fs.String("owner", "", "a user to make the org's owner")
				if err := args.Parse(fs); err != nil {
					return err
				}
				if fs.NArg() != 1 {
					return cmd.Usagef("orgs:restore takes a deleted org's slug")
				}
				return o.restoreCommand(ctx, args, fs.Arg(0), *owner)
			},
		},
	}
}

// restoreCommand restores a deleted org from the command line: staff's
// way back for an org deleted with its last member.
func (o *Orgs) restoreCommand(ctx context.Context, args *cmd.Args, slug, owner string) error {
	org, err := db.Query[Org](ctx).Where(colSlug.Eq(slug), colDeletedAt.NotNull()).First()
	if errors.Is(err, db.ErrNotFound) || err == nil && org.Slug != slug {
		return fmt.Errorf("orgs: no deleted org %q", slug)
	}
	if err != nil {
		return err
	}
	err = o.restore(ctx, &org, "", func(ctx context.Context, cur *Org) error {
		owners, err := ownersOf(ctx, cur)
		if err != nil {
			return err
		}
		if owner == "" {
			if len(owners) == 0 {
				return errors.New("orgs: the org has no owner left: give one with --owner=<user-id>")
			}
			return nil
		}
		return assign(ctx, cur, owner, cur.Scope(), []string{OwnerRole}, "")
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(args.Stdout, "Restored %s.\n", org.Slug)
	return err
}

// ownersOf returns the org's owners, with a locking read.
func ownersOf(ctx context.Context, org *Org) ([]string, error) {
	_, owners, err := isOwner(ctx, org, "")
	return owners, err
}

// scheduler adds orgs:run-due to the app's schedule, hourly, when the
// app has a scheduler, however the setup orders schedule.New and
// orgs.New.
type scheduler struct{ o *Orgs }

func (scheduler) Name() string { return "orgs" }

func (s scheduler) Register(app *anetos.App) error {
	sch, ok := anetos.Lookup[*schedule.Scheduler](app)
	if !ok {
		return nil // no scheduler: the app runs orgs:run-due itself
	}
	var opts []schedule.TaskOption
	if _, ok := anetos.Lookup[*cache.Cache](app); ok {
		// One run at a time, on one instance: the hooks run once.
		opts = append(opts, schedule.WithoutOverlapping(), schedule.OnOneServer())
	}
	return sch.Add(schedule.Hourly(), "orgs:run-due", func(ctx context.Context) error {
		_, err := RunDue(ctx)
		return err
	}, opts...)
}

func (scheduler) Boot(context.Context, *anetos.App) error { return nil }
