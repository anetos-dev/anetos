// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"regexp"
	"strings"
	"text/tabwriter"

	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/cmd"
	"anetos.dev/anetos/db"
)

// addCommands adds orgs:list, orgs:show, orgs:assign, orgs:unassign,
// orgs:personal, orgs:invitations:prune, orgs:run-due and orgs:restore.
func (o *Orgs) addCommands() error {
	for _, c := range append([]cmd.Command{
		{
			Name:        "orgs:list",
			Description: "List the orgs, with their members' numbers",
			Run: func(ctx context.Context, args *cmd.Args) error {
				if len(args.Args) > 0 {
					return cmd.Usagef("orgs:list takes no arguments")
				}
				return listOrgs(ctx, args)
			},
		},
		{
			Name:        "orgs:show",
			Usage:       "<slug>",
			Description: "Show an org's members, their roles on the org, and its teams",
			Run: func(ctx context.Context, args *cmd.Args) error {
				if len(args.Args) != 1 {
					return cmd.Usagef("orgs:show takes an org's slug")
				}
				return showOrg(ctx, args, args.Args[0])
			},
		},
		assignCommand("orgs:assign", "Give a user a role in an org (on the org, or on a resource: --resource=project:7)"),
		assignCommand("orgs:unassign", "Take a user's role away in an org (on the org, or on a resource: --resource=project:7)"),
		{
			Name:        "orgs:personal",
			Description: "Create the personal orgs of the users who have none (the app gives its users with Orgs.SetUsers)",
			Run: func(ctx context.Context, args *cmd.Args) error {
				if len(args.Args) > 0 {
					return cmd.Usagef("orgs:personal takes no arguments")
				}
				return o.createPersonals(ctx, args)
			},
		},
		{
			Name:        "orgs:invitations:prune",
			Description: "Delete the invitations that have expired (run it daily)",
			Run: func(ctx context.Context, args *cmd.Args) error {
				if len(args.Args) > 0 {
					return cmd.Usagef("orgs:invitations:prune takes no arguments")
				}
				n, err := PruneInvitations(ctx)
				if err != nil {
					return err
				}
				_, err = fmt.Fprintf(args.Stdout, "Deleted %d expired invitations.\n", n)
				return err
			},
		},
	}, o.dueCommands()...) {
		if err := o.app.AddCommand(c); err != nil {
			return err
		}
	}
	return nil
}

func listOrgs(ctx context.Context, args *cmd.Args) error {
	all, err := db.Query[Org](ctx).OrderBy(colSlug.Asc()).Get()
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(args.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "SLUG\tNAME\tMEMBERS\tPERSONAL\tDELETED")
	for _, org := range all {
		n, err := db.Query[memberRow](ctx).Where(colOrgID.Eq(org.ID)).Count()
		if err != nil {
			return err
		}
		personal := ""
		if org.IsPersonal() {
			personal = *org.PersonalFor
		}
		deleted := ""
		if org.DeletedAt != nil && org.PurgeAt != nil {
			deleted = "purged after " + org.PurgeAt.UTC().Format("2006-01-02 15:04") + " UTC"
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\n", org.Slug, org.Name, n, personal, deleted)
	}
	return tw.Flush()
}

func showOrg(ctx context.Context, args *cmd.Args, slug string) error {
	org, err := Find(ctx, slug)
	if err != nil {
		return fmt.Errorf("orgs: no org %q: %w", slug, err)
	}
	ms, err := Members(ctx, org)
	if err != nil {
		return err
	}
	teams, err := Teams(ctx, org)
	if err != nil {
		return err
	}
	w := args.Stdout
	fmt.Fprintf(w, "%s (%s), %s\n\n", org.Name, org.Slug, org.Scope().String())
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "MEMBER\tROLES\tJOINED\tINVITED BY")
	for _, m := range ms {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", m.UserID, strings.Join(m.Roles, ", "), m.JoinedAt.Format("2006-01-02"), m.InvitedBy)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if len(teams) == 0 {
		return nil
	}
	fmt.Fprintln(w)
	tw = tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "TEAM\tID\tMEMBERS")
	for _, t := range teams {
		members, err := rbac.GroupMembers(ctx, t.ID)
		if err != nil {
			return err
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\n", t.Name, t.ID, strings.Join(members, ", "))
	}
	return tw.Flush()
}

// kindRe is what an rbac scope kind looks like.
var kindRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

func assignCommand(name, description string) cmd.Command {
	return cmd.Command{
		Name:        name,
		Usage:       "[--resource=project:7] <slug> <user-id> <role>",
		Description: description,
		Run: func(ctx context.Context, args *cmd.Args) error {
			fs := flag.NewFlagSet(name, flag.ContinueOnError)
			resource := fs.String("resource", "", "a resource of the org (kind:id), empty for the org itself")
			if err := args.Parse(fs); err != nil {
				return err
			}
			if fs.NArg() != 3 {
				return cmd.Usagef("%s takes an org's slug, a user ID and a role", name)
			}
			org, err := Find(ctx, fs.Arg(0))
			if err != nil {
				return fmt.Errorf("orgs: no org %q: %w", fs.Arg(0), err)
			}
			user, role, scope := fs.Arg(1), fs.Arg(2), org.Scope()
			if *resource != "" {
				kind, id, ok := strings.Cut(*resource, ":")
				if !ok || !kindRe.MatchString(kind) || kind == "global" || id == "" || len(id) > 100 {
					return cmd.Usagef("%s: --resource is kind:id, such as project:7", name)
				}
				scope = rbac.ChainOf(scope, rbac.ScopeOf(kind, id))
			}
			if name == "orgs:assign" {
				if err := Assign(ctx, org, user, scope, role); err != nil {
					return err
				}
				_, err := fmt.Fprintf(args.Stdout, "User %s has role %s (%s).\n", user, role, scope)
				return err
			}
			if err := Unassign(ctx, org, user, scope, role); err != nil {
				return err
			}
			_, err = fmt.Fprintf(args.Stdout, "User %s no longer has role %s (%s).\n", user, role, scope)
			return err
		},
	}
}

func (o *Orgs) createPersonals(ctx context.Context, args *cmd.Args) error {
	if !o.cfg.Personal {
		_, err := fmt.Fprintln(args.Stdout, "Personal orgs are off (ORGS_PERSONAL=false).")
		return err
	}
	o.mu.RLock()
	users := o.users
	o.mu.RUnlock()
	if users == nil {
		return errors.New("orgs: orgs:personal needs the app's users: call Orgs.SetUsers at setup")
	}
	made := 0
	err := users(ctx, func(userID, name string) error {
		if _, err := Personal(ctx, userID); err == nil {
			return nil
		} else if !errors.Is(err, db.ErrNotFound) {
			return err
		}
		org, err := CreatePersonal(ctx, userID, name)
		if err != nil {
			return fmt.Errorf("orgs: the personal org of %s: %w", userID, err)
		}
		made++
		_, err = fmt.Fprintf(args.Stdout, "Created %s for %s.\n", org.Slug, userID)
		return err
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(args.Stdout, "%d personal org(s) created.\n", made)
	return err
}
