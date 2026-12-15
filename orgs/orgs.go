// SPDX-License-Identifier: Apache-2.0

// Package orgs gives an app organizations: tenants whose members see
// and change only their org's data. An org is one level, never nested;
// the app's models belong to one ([Owned]); some are resources (an app's
// projects) on which roles are granted, others children of a resource
// (a project's tasks). Access in an org comes from roles granted, with
// package auth/rbac, to its members on the org or on a resource.
//
// Isolation is automatic and fails closed: once [Orgs.Own] lists a
// model, every query, write and load of package db sees only the current
// org's rows, and of a resource or a child only those the user may see;
// with no current org, it fails rather than return every org's rows.
//
//	o, err := orgs.New(app) // after rbac.New and db.Connect
//	err = o.Own(Project{}, Task{})
//	in := o.Group(loggedIn) // /orgs/{org}/…
//	in.Get("/projects", h.Projects).Name("projects.index")
//
// Grants in an org are written through this package ([Assign],
// [Unassign], [Sync], [RemoveMember]), which keeps each member's seat with
// them; rbac refuses them written directly. The org's owners and admins
// hold every permission in it ([OwnerRole], [AdminRole]).
//
// The current org comes from the URL ([Orgs.Group]); outside a request,
// from [As] or [Each]. Jobs and async event listeners keep the org and
// the user of the work that started them.
//
// A user's API token can be limited to one resource of an org
// ([LimitTo]): it works only in that org's routes, and sees only the
// resource and its children there.
package orgs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/config"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/i18n"
	"anetos.dev/anetos/internal/rowfilter"
	"anetos.dev/anetos/internal/tenantgate"
	"anetos.dev/anetos/mailer"
)

// Kind is the rbac scope kind of an org: its scope is "org:<ID>"
// ([Org.Scope]), the tenant of its resources' chains.
const Kind = "org"

// The permissions orgs declares on the app's rbac registry.
const (
	// EnterAny lets site staff into any org, given globally: they then
	// have their global roles' permissions there. Every entry is logged.
	// With Delete (or Transfer) given globally too, staff restore a
	// deleted org and cancel a pending deletion (or transfer).
	EnterAny rbac.Permission = "orgs.enter-any"
	// Manage allows renaming an org and changing its settings.
	Manage rbac.Permission = "orgs.manage"
	// ManageMembers allows giving and taking away the org's roles and
	// removing members (with rbac.AuthorizeRole and
	// rbac.AuthorizeRolesOf: only owners make or remove owners).
	ManageMembers rbac.Permission = "orgs.members"
	// ManageTeams allows creating, renaming and deleting the org's teams,
	// changing their members and, with rbac.AuthorizeRole, their roles.
	ManageTeams rbac.Permission = "orgs.teams"
	// Delete allows deleting the org: its owners only.
	Delete rbac.Permission = "orgs.delete"
	// Transfer allows transferring the org: its owners only.
	Transfer rbac.Permission = "orgs.transfer"
	// InviteMembers allows inviting people into the org ([Invite]), on
	// the org or, given on a resource, to that resource; inviting also
	// takes being allowed to give what the invitation gives
	// (rbac.Grants.AuthorizeRole).
	InviteMembers rbac.Permission = "orgs.invite"
)

// The roles orgs declares, given only on an org.
const (
	// OwnerRole holds every permission in the org, the app's included.
	// An org has at least one owner ([ErrLastOwner]).
	OwnerRole = "org-owner"
	// AdminRole holds every permission in the org but [Delete] and
	// [Transfer]; it can't make or remove owners.
	AdminRole = "org-admin"
)

// The strategies ([Config.Strategy]): where a request's org comes from.
const (
	StrategyPath      = "path"
	StrategySubdomain = "subdomain"
)

// Config is the package's settings.
type Config struct {
	// Strategy is where the current org is: path (the default,
	// /orgs/{org}/…) or subdomain ({org}.example.com, under APP_URL's
	// host). ORGS_STRATEGY.
	Strategy string `env:"ORGS_STRATEGY" default:"path"`
	// PathPrefix is the first segment of an org's paths with the path
	// strategy: "orgs" (the default), "w", "workspaces".
	// ORGS_PATH_PREFIX.
	PathPrefix string `env:"ORGS_PATH_PREFIX" default:"orgs"`
	// ReservedSlugs are words no org may take as its slug, besides the
	// package's own (admin, api, www, new, settings…), separated by
	// commas. ORGS_RESERVED_SLUGS.
	ReservedSlugs string `env:"ORGS_RESERVED_SLUGS"`
	// Personal is whether users have a personal org ([CreatePersonal]).
	// ORGS_PERSONAL, default true.
	Personal bool `env:"ORGS_PERSONAL" default:"true"`
	// InviteTTL is how long an invitation can be accepted ([Invite]).
	// ORGS_INVITE_TTL, default 168h (7 days); 1h to 720h.
	InviteTTL time.Duration `env:"ORGS_INVITE_TTL" default:"168h"`
	// InviteURL is the app's page an invitation's email links to, with
	// {token} where the token goes: a path on APP_URL (the default,
	// /invitations#{token}) or an absolute URL, for an SPA on another
	// origin. Keep the token in the fragment (after #), which browsers
	// don't send: in the path or query it reaches the access log and
	// referrers. ORGS_INVITE_URL.
	InviteURL string `env:"ORGS_INVITE_URL" default:"/invitations#{token}"`
	// InviteAnyEmail lets any logged-in user accept an invitation with
	// its link, not only one whose verified email address is the invited
	// one. ORGS_INVITE_ANY_EMAIL, default false.
	InviteAnyEmail bool `env:"ORGS_INVITE_ANY_EMAIL" default:"false"`
	// ChangeApproval is whether a transfer or a deletion started by an
	// owner waits for another owner's approval, when the org has another
	// ([StartTransfer], [StartDeletion]). ORGS_CHANGE_APPROVAL, default
	// true.
	ChangeApproval bool `env:"ORGS_CHANGE_APPROVAL" default:"true"`
	// ChangeTTL is how long a transfer or a deletion waits for its next
	// step before it lapses. ORGS_CHANGE_TTL, default 168h (7 days); 1h to
	// 720h.
	ChangeTTL time.Duration `env:"ORGS_CHANGE_TTL" default:"168h"`
	// TransferWait is how long a confirmed transfer waits before it
	// happens, while it can be canceled. ORGS_TRANSFER_WAIT, default 24h;
	// 0 to 720h.
	TransferWait time.Duration `env:"ORGS_TRANSFER_WAIT" default:"24h"`
	// DeleteGrace is how long a deleted org can be restored before its
	// data is purged. ORGS_DELETE_GRACE, default 720h (30 days); 0 to
	// 8760h.
	DeleteGrace time.Duration `env:"ORGS_DELETE_GRACE" default:"720h"`
}

var prefixRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// Validate checks the settings.
func (c Config) Validate() error {
	var errs []error
	if c.Strategy != StrategyPath && c.Strategy != StrategySubdomain {
		errs = append(errs, fmt.Errorf("orgs: ORGS_STRATEGY is %q: use path or subdomain", c.Strategy))
	}
	if !prefixRe.MatchString(c.PathPrefix) {
		errs = append(errs, fmt.Errorf("orgs: ORGS_PATH_PREFIX is %q: use lowercase letters, digits and hyphens, a letter first", c.PathPrefix))
	}
	if c.InviteTTL < time.Hour || c.InviteTTL > 720*time.Hour {
		errs = append(errs, fmt.Errorf("orgs: ORGS_INVITE_TTL is %s: use 1h to 720h", c.InviteTTL))
	}
	if c.ChangeTTL < time.Hour || c.ChangeTTL > 720*time.Hour {
		errs = append(errs, fmt.Errorf("orgs: ORGS_CHANGE_TTL is %s: use 1h to 720h", c.ChangeTTL))
	}
	if c.TransferWait < 0 || c.TransferWait > 720*time.Hour {
		errs = append(errs, fmt.Errorf("orgs: ORGS_TRANSFER_WAIT is %s: use 0 to 720h", c.TransferWait))
	}
	if c.DeleteGrace < 0 || c.DeleteGrace > 8760*time.Hour {
		errs = append(errs, fmt.Errorf("orgs: ORGS_DELETE_GRACE is %s: use 0 to 8760h", c.DeleteGrace))
	}
	if strings.Count(c.InviteURL, "{token}") != 1 {
		errs = append(errs, fmt.Errorf("orgs: ORGS_INVITE_URL is %q: it needs {token}, once", c.InviteURL))
	} else if !validInviteURL(c.InviteURL) {
		errs = append(errs, fmt.Errorf("orgs: ORGS_INVITE_URL is %q: use a path starting with / or an http(s) URL", c.InviteURL))
	}
	for _, w := range c.reserved() {
		if !slugRe.MatchString(w) && !prefixRe.MatchString(w) {
			errs = append(errs, fmt.Errorf("orgs: ORGS_RESERVED_SLUGS has %q, which isn't a slug", w))
		}
	}
	return errors.Join(errs...)
}

// validInviteURL reports whether s is a path on the app's host or an
// http(s) URL.
func validInviteURL(s string) bool {
	u, err := url.Parse(strings.Replace(s, "{token}", "t", 1))
	switch {
	case err != nil:
		return false
	case u.Scheme == "" && u.Host == "":
		return strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//")
	default:
		return (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
	}
}

func (c Config) reserved() []string {
	var out []string
	for w := range strings.SplitSeq(c.ReservedSlugs, ",") {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// Orgs is the package set up for an app ([New]).
type Orgs struct {
	app  *anetos.App
	cfg  Config
	reg  *rbac.Registry
	db   *db.DB
	log  *slog.Logger
	base *url.URL // APP_URL, for the subdomain strategy and its URLs

	mu         sync.RWMutex
	models     map[reflect.Type]*model // Own
	tables     map[string]*model
	sqlCache   sync.Map                                                             // SQL written by hand → the tables it names (guard)
	sqlCached  atomic.Int64                                                         // how many sqlCache holds
	users      Users                                                                // SetUsers
	contacts   Contacts                                                             // SetContacts
	inviteMail func(ctx context.Context, m InvitationMail) (mailer.Mailable, error) // SetInvitationMail
	noticeMail func(ctx context.Context, n Notice) (mailer.Mailable, error)         // SetNoticeMail

	beforeTransfer func(ctx context.Context, org *Org, from, to string) error // BeforeTransfer
	beforePurge    func(ctx context.Context, org *Org) error                  // BeforePurge
}

type orgsKey struct{}

// New sets organizations up for the app: it declares the package's
// permissions, the org as an rbac tenant and the owner and admin roles on
// the app's registry (call rbac.New first), installs the filters on the
// app's database (call db.Connect first), and makes jobs and async
// listeners keep the current org. The tables come from [Migrations]; list
// the org-owned models with [Orgs.Own].
func New(app *anetos.App) (*Orgs, error) {
	if _, ok := anetos.Lookup[*Orgs](app); ok {
		return nil, errors.New("orgs: New called twice for one app")
	}
	cfg, err := config.Get[Config](app.Source())
	if err != nil {
		return nil, err
	}
	reg, ok := anetos.Lookup[*rbac.Registry](app)
	if !ok {
		return nil, errors.New("orgs: New needs the app's roles and permissions: call rbac.New first")
	}
	d, ok := anetos.Lookup[*db.DB](app)
	if !ok {
		return nil, errors.New("orgs: New needs the app's database: call db.Connect first")
	}
	o := &Orgs{app: app, cfg: cfg, reg: reg, db: d, log: app.Logger().With("component", "orgs"),
		models: map[reflect.Type]*model{}, tables: map[string]*model{}}
	if u, err := url.Parse(app.Config().URL); err == nil && u.Host != "" {
		o.base = u
	}
	if cfg.Strategy == StrategySubdomain {
		if o.base == nil {
			return nil, errors.New("orgs: ORGS_STRATEGY=subdomain needs APP_URL, whose host the orgs' hosts are under")
		}
		if tr, ok := anetos.Lookup[*i18n.Translator](app); ok && tr.Config().Strategy == i18n.StrategySubdomain {
			return nil, errors.New("orgs: ORGS_STRATEGY=subdomain can't be used with APP_LOCALE_STRATEGY=subdomain: put one of them in the path")
		}
	}
	if err := reg.Declare(EnterAny, Manage, ManageMembers, ManageTeams, Delete, Transfer, InviteMembers); err != nil {
		return nil, fmt.Errorf("orgs: %w", err)
	}
	if err := reg.DeclareTenant(Kind, EnterAny); err != nil {
		return nil, fmt.Errorf("orgs: %w", err)
	}
	if err := reg.DeclareRoles(
		rbac.Role{Name: OwnerRole, Title: "Owner", Super: true, In: []string{Kind}},
		rbac.Role{Name: AdminRole, Title: "Admin", Super: true, Except: []rbac.Permission{Delete, Transfer}, In: []string{Kind}},
	); err != nil {
		return nil, fmt.Errorf("orgs: %w", err)
	}
	if err := tenantgate.Guard(reg, Kind, "orgs"); err != nil {
		return nil, err
	}
	if err := rowfilter.SetResolver(d, o.resolve); err != nil {
		return nil, err
	}
	app.AddCarrier(anetos.Carrier{Name: "orgs", Capture: capture, Restore: restore})
	if err := o.addCommands(); err != nil {
		return nil, err
	}
	app.Use(scheduler{o}) // schedule.New may come later
	o.addChecks(app)
	app.AddContextValue(orgsKey{}, o)
	anetos.Provide(app, o)
	return o, nil
}

// from returns the package set up for the app of ctx.
func from(ctx context.Context) (*Orgs, error) {
	if o, ok := ctx.Value(orgsKey{}).(*Orgs); ok {
		return o, nil
	}
	return nil, errors.New("orgs: no organizations in the context: call orgs.New in the app's setup")
}

// Config returns the settings.
func (o *Orgs) Config() Config { return o.cfg }

// reservedSlugs are words no org's slug may be: the app's paths and hosts
// they could be mistaken for.
var reservedSlugs = []string{
	"about", "account", "accounts", "admin", "api", "app", "assets", "auth", "billing",
	"blog", "build", "cdn", "dashboard", "docs", "help", "home", "login", "logout",
	"mail", "me", "new", "org", "orgs", "public", "register", "root", "settings",
	"signup", "static", "status", "support", "system", "www",
}

// slugRe is what a slug looks like: 3–40 lowercase letters, digits and
// hyphens, a letter first, no hyphen last or doubled.
var slugRe = regexp.MustCompile(`^[a-z](?:[a-z0-9]|-[a-z0-9]){2,39}$`)

// checkSlug returns [ErrInvalidSlug] unless slug may name an org.
func (o *Orgs) checkSlug(slug string) error {
	if !slugRe.MatchString(slug) || len(slug) > 40 {
		return fmt.Errorf("%w %q: use 3 to 40 lowercase letters, digits and hyphens, a letter first", ErrInvalidSlug, slug)
	}
	if slices.Contains(reservedSlugs, slug) || slices.Contains(o.cfg.reserved(), slug) || slug == o.cfg.PathPrefix {
		return fmt.Errorf("%w %q: the word is reserved", ErrInvalidSlug, slug)
	}
	if strings.HasPrefix(slug, "u-") {
		return fmt.Errorf("%w %q: slugs starting u- are personal orgs'", ErrInvalidSlug, slug)
	}
	return nil
}
