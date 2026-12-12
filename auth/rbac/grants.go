// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/db"
)

// grants are one user's roles and permissions, as stored.
type grants struct {
	reg *Registry
	all map[place]*level // the user's own and their groups'
	own map[place]*level // the user's own: Assign, Grant
}

// place is where grants were given: a scope (a chain's last part, as
// stored) in a tenant ("" outside tenants; the tenant's own scope for
// its grants). The zero place is the global scope.
type place struct {
	tenant Scope
	scope  Scope
}

// chain returns the place's scope as a chain from its tenant. It doesn't
// check them, as [ChainOf] does: a row written behind the package's back
// mustn't make a listing panic.
func (p place) chain() Scope {
	if p.tenant == Global || p.tenant == p.scope {
		return p.scope
	}
	return p.tenant + "/" + p.scope
}

// level is what a user has in exactly one place.
type level struct {
	roles []string // declared or stored roles, in name order
	stale []string // roles neither declared nor stored: they allow nothing
	perms map[Permission]bool
	super bool // a super role without Except
	// nearly is true with a super role with Except (and none without):
	// every permission but those every such role excepts (except).
	nearly bool
	except map[Permission]bool
}

// empty reports whether the level allows nothing and has no role.
func (l *level) empty() bool {
	return len(l.roles) == 0 && len(l.perms) == 0 && !l.super && !l.nearly
}

// allows reports whether the level allows p.
func (l *level) allows(p Permission) bool {
	return l.super || l.nearly && !l.except[p] || l.perms[p]
}

// addSuper adds a super role's Except to the level.
func (l *level) addSuper(except []Permission) {
	switch {
	case l.super:
	case len(except) == 0:
		l.super, l.nearly, l.except = true, false, nil
	case !l.nearly:
		l.nearly = true
		l.except = make(map[Permission]bool, len(except))
		for _, p := range except {
			l.except[p] = true
		}
	default: // another: excepted only if both except it
		for p := range l.except {
			if !slices.Contains(except, p) {
				delete(l.except, p)
			}
		}
	}
}

// covers reports whether the level allows every permission r does, for a
// super role r.
func (l *level) covers(r Role) bool {
	if l.super {
		return true
	}
	if !l.nearly || len(r.Except) == 0 {
		return false
	}
	for p := range l.except {
		if !slices.Contains(r.Except, p) {
			return false
		}
	}
	return true
}

// Grants are a user's roles and permissions, read once: [Of] returns any
// user's, [Current] the logged-in user's. They include those given to
// the user's groups. A grant in [Global] applies in every scope, but in a
// tenant's scopes only for a user allowed in ([Registry.DeclareTenant]).
// A Grants is a snapshot, safe for concurrent use.
type Grants struct {
	g       *grants
	token   *auth.Token // limits a token-authenticated request; nil otherwise
	limited bool        // limited to one resource ([Grants.LimitTo])
	limit   Scope       // that resource's chain; Global for a limit that isn't one: nothing
}

// Of returns the grants of the user with userID (an AuthID). They are
// read from the database once per operation (a request, a job) and
// kept until the package's own writes change them.
func Of(ctx context.Context, userID string) (*Grants, error) {
	g, err := load(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &Grants{g: g}, nil
}

// Current returns the grants of the request's logged-in user (see [Of]),
// [auth.ErrUnauthenticated] for a guest, or the error that kept them from
// being loaded. For a request logged in with an API token, they allow
// only the permissions among the token's abilities, and have no roles
// unless the token has every ability ("*"); for a token limited to one
// resource ([auth.LimitTo]), they are limited to it ([Grants.LimitTo]).
func Current(ctx context.Context) (*Grants, error) {
	id, err := auth.CurrentID(ctx)
	if err != nil {
		return nil, err
	}
	g, err := load(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &Grants{g: g}
	if tok, ok := auth.CurrentToken(ctx); ok {
		out.token = tok
		if tok.LimitedTo != "" {
			out.limitTo(Scope(tok.LimitedTo))
		}
	}
	return out, nil
}

// LimitTo returns the grants limited to one resource, given as its chain
// from its tenant ("org:3/project:7"), as for a request logged in with an
// API token limited to it: they allow nothing outside the resource's
// chain and the scopes under it (no global check, nor one on the tenant
// itself), its tenant's [Grants.Visible] lists only it, and within it
// they allow what the user's grants do there, never more. A scope that
// isn't a declared resource's chain, or another resource than one the
// grants are already limited to, leaves them allowing nothing.
func (g *Grants) LimitTo(resource Scope) *Grants {
	out := *g
	if g.limited && resource != g.limit {
		out.limit = Global
		return &out
	}
	out.limitTo(resource)
	return &out
}

// Limit returns the resource the grants are limited to ([Grants.LimitTo]),
// and whether they are: Global for a limit that allows nothing.
func (g *Grants) Limit() (Scope, bool) { return g.limit, g.limited }

// limitTo limits g to the resource, or to nothing for a scope that
// isn't a resource's chain.
func (g *Grants) limitTo(resource Scope) {
	g.limited, g.limit = true, Global
	if g.g.reg.isResource(resource) {
		g.limit = resource
	}
}

// isResource reports whether scope is the chain of a resource from its
// tenant ([Registry.DeclareResource]).
func (r *Registry) isResource(scope Scope) bool {
	parts := scope.Parts()
	if len(parts) != 2 { // a tenant's resource: nothing between them
		return false
	}
	for _, p := range parts {
		if p.checkOne() != nil {
			return false
		}
	}
	tenant, err := r.tenantOf(scope)
	if err != nil || tenant == Global {
		return false
	}
	k := r.kinds[scope.Kind()]
	return k != nil && k.tenant == tenant.Kind()
}

// within reports whether scope is one the grants may act in: any for
// grants not limited, the resource's chain and those under it for
// limited ones.
func (g *Grants) within(scope Scope) bool {
	if !g.limited {
		return true
	}
	if g.limit == Global {
		return false
	}
	lp, sp := g.limit.Parts(), scope.Parts()
	return len(sp) >= len(lp) && slices.Equal(lp, sp[:len(lp)])
}

// levels returns the levels that apply in scope: the global one (in a
// tenant, only for a user allowed in), and those of the scope's parts in
// its tenant. It returns [ErrInvalidScope] for a scope that misses its
// tenant ([Registry.DeclareResource]).
func (g *Grants) levels(scope Scope) ([]*level, error) {
	tenant, err := g.g.reg.tenantOf(scope)
	if err != nil {
		return nil, err
	}
	if !g.within(scope) {
		return nil, nil
	}
	var out []*level
	if l := g.g.all[place{}]; l != nil && (tenant == Global || g.enters(tenant.Kind())) {
		out = append(out, l)
	}
	for _, p := range scope.Parts() {
		if l := g.g.all[place{tenant, p}]; l != nil {
			out = append(out, l)
		}
	}
	return out, nil
}

// enters reports whether the user's global grants count in the tenants
// of kind: they hold its permission to enter globally (a super role holds
// it), and a token, if any, has that ability.
func (g *Grants) enters(kind string) bool {
	k := g.g.reg.kinds[kind]
	l := g.g.all[place{}]
	if k == nil || l == nil || !l.allows(k.enter) {
		return false
	}
	return g.token == nil || g.token.Can(string(k.enter))
}

// Can reports whether the grants allow p globally.
func (g *Grants) Can(p Permission) bool { return g.CanIn(Global, p) }

// CanIn reports whether the grants allow p in scope: by a grant in scope
// (in any of a chain's scopes), or a global one. False for a permission
// that isn't declared, and for a resource's scope without its tenant's
// chain ([Registry.DeclareResource]).
func (g *Grants) CanIn(scope Scope, p Permission) bool {
	ok, _ := g.canIn(scope, p)
	return ok
}

// canIn is CanIn, with the error of an invalid scope.
func (g *Grants) canIn(scope Scope, p Permission) (bool, error) {
	if !g.g.reg.known[p] {
		return false, nil
	}
	ls, err := g.levels(scope)
	if err != nil {
		return false, err
	}
	if g.token != nil && !g.token.Can(string(p)) {
		return false, nil
	}
	for _, l := range ls {
		if l.allows(p) {
			return true, nil
		}
	}
	return false, nil
}

// rolesHidden reports whether the grants' roles are hidden: for a request
// logged in with an API token without every ability, since a role says
// nothing about what the token was given.
func (g *Grants) rolesHidden() bool { return g.token != nil && !g.token.Can("*") }

// HasRole reports whether the user has the role globally.
func (g *Grants) HasRole(role string) bool { return g.HasRoleIn(Global, role) }

// HasRoleIn reports whether the user has the role in scope (any of a
// chain's scopes) or globally, directly or through a group (false for a
// role neither declared nor in the database). For a request logged in
// with an API token, it is false unless the token has every ability
// ("*"): gate actions with permissions, which tokens narrow one by one.
func (g *Grants) HasRoleIn(scope Scope, role string) bool {
	if g.rolesHidden() {
		return false
	}
	ls, err := g.levels(scope)
	if err != nil {
		return false
	}
	for _, l := range ls {
		if slices.Contains(l.roles, role) {
			return true
		}
	}
	return false
}

// Roles returns the names of the roles the user has in exactly scope (a
// chain's last scope; not the global ones, for another scope), directly
// or through a group, in name order. Roles neither declared nor in the
// database are left out, and, as for [Grants.HasRoleIn], all of them for
// a token without every ability.
func (g *Grants) Roles(scope Scope) []string {
	pl, err := g.g.reg.placeOf(scope)
	if err != nil || g.rolesHidden() || !g.within(scope) {
		return nil
	}
	l := g.g.all[pl]
	if l == nil {
		return nil
	}
	return slices.Clone(l.roles)
}

// Permissions returns the permissions allowed in scope (by grants in it,
// and global ones), in the order they were declared.
func (g *Grants) Permissions(scope Scope) []Permission {
	var out []Permission
	for _, p := range g.g.reg.perms {
		if g.CanIn(scope, p) {
			out = append(out, p)
		}
	}
	return out
}

// Scopes returns the scopes of kind ("team") where the user has a role or
// a declared permission, directly or through a group, sorted: their
// teams. A resource's scope comes as its chain from its tenant
// ("org:3/project:7"). A global grant isn't counted: list the scopes of
// users with global roles from the app's own tables. Limited grants
// ([Grants.LimitTo]) count only the scopes they may act in.
func (g *Grants) Scopes(kind string) []Scope {
	var out []Scope
	for pl, l := range g.g.all {
		if pl.scope != Global && pl.scope.Kind() == kind && !l.empty() && g.within(pl.chain()) {
			out = append(out, pl.chain())
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Visible returns which resources of kind in tenant the user sees in
// lists: all of them, for an open kind ([Registry.DeclareOpenResource]) or
// a user allowed the kind's view permission on the tenant (an org-wide
// role, or a global one for a user allowed in); otherwise the IDs (as
// given to [ScopeOf]) of those whose chain allows it, sorted. kind must
// be declared with [Registry.DeclareResource] in tenant's kind
// ([ErrInvalidScope] otherwise). Being a member of the tenant is the
// app's to check. Grants limited to a resource ([Grants.LimitTo]) see at
// most that one: none of another kind or tenant.
func (g *Grants) Visible(tenant Scope, kind string) (all bool, ids []string, err error) {
	k := g.g.reg.kinds[kind]
	if k == nil || k.tenant == "" {
		return false, nil, fmt.Errorf("%w: %q isn't declared as a resource kind (DeclareResource)", ErrInvalidScope, kind)
	}
	if len(tenant.Parts()) != 1 || tenant.Kind() != k.tenant {
		return false, nil, fmt.Errorf("%w %q: %s resources live in %s scopes", ErrInvalidScope, string(tenant), kind, k.tenant)
	}
	if g.limited {
		if g.limit == Global || g.limit.Parts()[0] != tenant || g.limit.Kind() != kind {
			return false, nil, nil
		}
		if !k.open {
			if ok, err := g.canIn(g.limit, k.view); !ok || err != nil {
				return false, nil, err
			}
		}
		return false, []string{g.limit.ID()}, nil
	}
	if k.open {
		return true, nil, nil
	}
	if ok, err := g.canIn(tenant, k.view); ok || err != nil {
		return ok, nil, err
	}
	for pl := range g.g.all {
		if pl.tenant != tenant || pl.scope.Kind() != kind {
			continue
		}
		if ok, _ := g.canIn(pl.chain(), k.view); ok {
			ids = append(ids, pl.scope.ID())
		}
	}
	slices.Sort(ids)
	return false, ids, nil
}

// placeOf returns where a grant in scope is stored: its last part, in its
// tenant.
func (r *Registry) placeOf(scope Scope) (place, error) {
	tenant, err := r.tenantOf(scope)
	if err != nil {
		return place{}, err
	}
	return place{tenant, scope.Last()}, nil
}

// row is a stored grant, of the user or of one of their groups.
type row struct {
	tenant, scope, kind, name string
}

// load returns the user's grants, from the operation's cache or the database.
func load(ctx context.Context, userID string) (*grants, error) {
	reg, err := From(ctx)
	if err != nil {
		return nil, err
	}
	c := cacheFrom(ctx)
	var gen uint64
	if c != nil {
		c.mu.Lock()
		g, cached := c.users[userID], c.gen
		c.mu.Unlock()
		if g != nil {
			return g, nil
		}
		gen = cached
	}
	ownRows, err := db.Query[grant](ctx).Where(colUserID.Eq(userID)).OrderBy(colName.Asc()).Get()
	if err != nil {
		return nil, err
	}
	var own []row
	for _, r := range ownRows {
		if r.UserID == userID { // not a database comparing without case or accents
			own = append(own, row{r.Tenant, r.Scope, r.Kind, r.Name})
		}
	}
	groupRows, err := groupGrantsOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	g := &grants{reg: reg, all: map[place]*level{}, own: map[place]*level{}}
	assigned := map[*level][]string{}
	where := map[*level]place{}
	var stored []string // role names to look for in the database
	add := func(m map[place]*level, r row) {
		pl := place{Scope(r.tenant), Scope(r.scope)}
		l := m[pl]
		if l == nil {
			l = &level{perms: map[Permission]bool{}}
			m[pl] = l
			where[l] = pl
		}
		switch r.kind {
		case kindRole:
			if !slices.Contains(assigned[l], r.name) {
				assigned[l] = append(assigned[l], r.name)
			}
			if reg.byName[r.name] == nil && !slices.Contains(stored, r.name) {
				stored = append(stored, r.name)
			}
		case kindPermission:
			if reg.known[Permission(r.name)] {
				l.perms[Permission(r.name)] = true
			}
		}
	}
	for _, r := range own {
		add(g.own, r)
		add(g.all, r)
	}
	for _, r := range groupRows {
		add(g.all, r)
	}
	custom := map[string]*Role{}
	if len(stored) > 0 {
		if custom, err = customRoles(ctx, c, stored); err != nil {
			return nil, err
		}
	}
	for l, names := range assigned {
		slices.Sort(names)
		for _, name := range names {
			role := reg.byName[name]
			if role == nil {
				role = custom[name]
			}
			if role == nil || role.Super && !role.AllowedIn(where[l].chain()) {
				// A super role counts only where it may be given: one
				// stored under its name before it was declared, say, given
				// globally, mustn't make anyone a super user.
				l.stale = append(l.stale, name)
				continue
			}
			l.roles = append(l.roles, name)
			if role.Super {
				l.addSuper(role.Except)
			}
			for _, p := range role.Permissions {
				if reg.known[p] { // a stored role may hold a permission no longer declared
					l.perms[p] = true
				}
			}
		}
	}
	if c != nil {
		// Kept once what was read is committed: never what a transaction
		// that rolls back wrote, or a read older than a change.
		db.AfterCommit(ctx, func(context.Context) {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.gen != gen {
				return
			}
			if c.users == nil {
				c.users = map[string]*grants{}
			}
			c.users[userID] = g
		})
	}
	return g, nil
}

// customRoles returns the roles of the database with the names, from the
// operation's cache (if c isn't nil) or the database. Names not found are left
// out.
func customRoles(ctx context.Context, c *cache, names []string) (map[string]*Role, error) {
	out := map[string]*Role{}
	missing := names
	var gen uint64
	if c != nil {
		missing = nil
		c.mu.Lock()
		gen = c.gen
		for _, name := range names {
			if role, ok := c.custom[name]; ok {
				if role != nil {
					out[name] = role
				}
			} else {
				missing = append(missing, name)
			}
		}
		c.mu.Unlock()
	}
	if len(missing) == 0 {
		return out, nil
	}
	rows, err := db.Query[roleRow](ctx).Where(colName.In(missing...)).Get()
	if err != nil {
		return nil, err
	}
	found := map[string]*Role{}
	for _, row := range rows {
		role := row.role()
		found[role.Name] = &role
	}
	if c != nil {
		db.AfterCommit(ctx, func(context.Context) {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.gen != gen {
				return
			}
			if c.custom == nil {
				c.custom = map[string]*Role{}
			}
			for _, name := range missing {
				c.custom[name] = found[name] // nil: not found
			}
		})
	}
	maps.Copy(out, found)
	return out, nil
}

// forget drops users' grants from the operation's cache after a change (none:
// every user's, and the database's roles), now and again once the change
// is committed, so a read in between isn't kept.
func forget(ctx context.Context, userIDs ...string) {
	c := cacheFrom(ctx)
	if c == nil {
		return
	}
	drop := func(context.Context) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.gen++
		if len(userIDs) == 0 {
			c.users, c.custom = nil, nil
			return
		}
		for _, id := range userIDs {
			delete(c.users, id)
		}
	}
	drop(ctx)
	db.AfterCommit(ctx, drop)
}
