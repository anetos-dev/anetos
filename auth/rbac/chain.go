// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"fmt"
	"strings"
)

// globalKind is how a role's In names the global scope.
const globalKind = "global"

// ChainOf returns the chain of scopes: a resource's scope with those it
// lives in, outermost first. ChainOf(org, project) is "org:3/project:7".
// A check in a chain passes by a grant in any of its scopes (or a global
// one): an org's admins may edit its projects, and someone given a role
// on one project may edit that one. A grant given in a chain applies to
// its last scope. ChainOf panics for the global scope or an invalid
// scope, as chains are built from [ScopeOf]'s.
//
// Declare the kinds that live in a tenant (an org) with
// [Registry.DeclareTenant] and [Registry.DeclareResource]: their checks
// and grants then need the whole chain, starting at the tenant.
func ChainOf(scopes ...Scope) Scope {
	var parts []string
	for _, s := range scopes {
		if s == Global {
			panic("rbac: ChainOf takes scopes, not the global scope")
		}
		for _, p := range s.Parts() {
			if err := p.checkOne(); err != nil {
				panic(err.Error())
			}
			parts = append(parts, string(p))
		}
	}
	if len(parts) == 0 {
		panic("rbac: ChainOf needs a scope")
	}
	return Scope(strings.Join(parts, "/"))
}

// Parts returns the scopes of a chain, outermost first; a single scope
// for a scope that isn't a chain, none for [Global].
func (s Scope) Parts() []Scope {
	if s == Global {
		return nil
	}
	parts := strings.Split(string(s), "/")
	out := make([]Scope, len(parts))
	for i, p := range parts {
		out[i] = Scope(p)
	}
	return out
}

// Last returns the last scope of a chain (its resource), the scope itself
// for one that isn't a chain.
func (s Scope) Last() Scope {
	if i := strings.LastIndexByte(string(s), '/'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// escapeID keeps the characters a chain is built with out of an ID.
func escapeID(id string) string {
	if !strings.ContainsAny(id, "%/") {
		return id
	}
	return strings.NewReplacer("%", "%25", "/", "%2F").Replace(id)
}

// unescapeID undoes escapeID.
func unescapeID(id string) string {
	if !strings.Contains(id, "%") {
		return id
	}
	return strings.NewReplacer("%2F", "/", "%25", "%").Replace(id)
}

// kindInfo is a kind declared to live in a tenant, or to be one.
type kindInfo struct {
	tenant string     // resources: the tenant's kind; "" for a tenant
	enter  Permission // tenants: the global permission that lets staff in
	view   Permission // resources: the permission that shows one in lists
	open   bool       // resources: every member of the tenant sees them
}

// DeclareTenant declares kind (such as "org") as a tenant: the scopes of
// kind, and of the kinds declared to live in it ([Registry.DeclareResource]),
// belong to one tenant each, and global grants stop at its edge. In them,
// a global role or permission counts only for users who hold enter
// globally (site staff; a super role holds it too): an administrator of
// the site doesn't see a customer's data by being one. enter must be
// declared. Call it at setup, before the app serves.
func (r *Registry) DeclareTenant(kind string, enter Permission) error {
	if err := r.checkKind(kind); err != nil {
		return err
	}
	if !r.known[enter] {
		return fmt.Errorf("rbac: tenant %q: %w %q (declare it first)", kind, ErrUnknownPermission, enter)
	}
	r.kinds[kind] = &kindInfo{enter: enter}
	return nil
}

// DeclareResource declares kind (such as "project") as living in tenants
// of the tenant kind: its checks and grants take the chain from the
// tenant ([ChainOf]), and a resource of kind shows in lists only to users
// allowed view on its chain ([Grants.Visible]). view must be declared.
// Call it at setup, after [Registry.DeclareTenant].
func (r *Registry) DeclareResource(kind, tenant string, view Permission) error {
	if !r.known[view] {
		return fmt.Errorf("rbac: resource %q: %w %q (declare it first)", kind, ErrUnknownPermission, view)
	}
	return r.declareResource(kind, tenant, &kindInfo{tenant: tenant, view: view})
}

// DeclareOpenResource declares kind as [Registry.DeclareResource] does, but
// open: every member of a tenant sees its resources in lists; changing one
// still takes a permission on its chain.
func (r *Registry) DeclareOpenResource(kind, tenant string) error {
	return r.declareResource(kind, tenant, &kindInfo{tenant: tenant, open: true})
}

func (r *Registry) declareResource(kind, tenant string, k *kindInfo) error {
	if err := r.checkKind(kind); err != nil {
		return err
	}
	if t := r.kinds[tenant]; t == nil || t.tenant != "" {
		return fmt.Errorf("rbac: resource %q: %q isn't a tenant kind: call DeclareTenant first", kind, tenant)
	}
	r.kinds[kind] = k
	return nil
}

// ResourceTenant returns the tenant kind that resources of kind live in
// ([Registry.DeclareResource]); false if kind isn't a resource kind.
func (r *Registry) ResourceTenant(kind string) (string, bool) {
	k := r.kinds[kind]
	if k == nil || k.tenant == "" {
		return "", false
	}
	return k.tenant, true
}

func (r *Registry) checkKind(kind string) error {
	if !kindRe.MatchString(kind) || kind == globalKind {
		return fmt.Errorf("rbac: invalid scope kind %q (lowercase letters, digits, _ and -, starting with a letter; not %q)", kind, globalKind)
	}
	if r.kinds[kind] != nil {
		return fmt.Errorf("rbac: scope kind %q declared twice", kind)
	}
	return nil
}

// tenantOf returns the tenant of scope: its first part if that is a
// tenant's scope, "" for a scope outside tenants. It returns
// [ErrInvalidScope] for a scope that names a tenant's kind anywhere but
// first, or a resource's kind without its tenant first: a check or a
// grant there would miss the tenant.
func (r *Registry) tenantOf(scope Scope) (Scope, error) {
	parts := scope.Parts()
	var tenant Scope
	var tenantKind string
	for i, p := range parts {
		k := r.kinds[p.Kind()]
		if k == nil {
			continue
		}
		if k.tenant == "" { // a tenant's scope
			if i != 0 {
				return "", fmt.Errorf("%w %q: a tenant's scope (%s) comes first in a chain", ErrInvalidScope, string(scope), p.Kind())
			}
			tenant, tenantKind = p, p.Kind()
			continue
		}
		if tenant == "" || k.tenant != tenantKind {
			return "", fmt.Errorf("%w %q: %s lives in %s scopes: give its chain, rbac.ChainOf(%s, %s)", ErrInvalidScope, string(scope), p.Kind(), k.tenant, k.tenant, p.Kind())
		}
	}
	return tenant, nil
}
