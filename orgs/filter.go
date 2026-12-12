// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"anetos.dev/anetos/auth"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/internal/rowfilter"
	"anetos.dev/anetos/internal/sqlscan"
)

// model is an org-owned model listed with Own.
type model struct {
	typ   reflect.Type
	table string
	key   string       // its primary key's column
	keyT  reflect.Type // and type
	kind  string       // a resource's rbac kind; "" otherwise
	child string       // a child's column naming its resource
	ckind string       // and the resource's kind
	ckeyT reflect.Type // and the column's type
}

// resourceKind is implemented by resources: models whose rows are
// granted roles on, under the org ("project").
type resourceKind interface{ ScopeKind() string }

var (
	ownerType    = reflect.TypeFor[owner]()
	resourceType = reflect.TypeFor[resourceKind]()
)

// Own lists the app's org-owned models (each embedding [Owned]), so
// package db filters them: every query, write and load sees only the
// current org's rows. Among them:
//
//   - a resource has a ScopeKind method returning its rbac kind, declared
//     with rbac's Registry.DeclareResource (or DeclareOpenResource) in
//     the "org" tenant: a user sees the resources they're allowed its
//     view permission on (an org-wide grant shows them all);
//   - a child of a resource tags the column naming its resource
//     orgs:"resource" (its kind from the column's name, project_id:
//     "project") or orgs:"resource=board": a user sees the children of
//     the resources they see, and can't write one under another.
//
// It checks the declarations and returns their errors; call it at
// setup, before the app serves. A model embedding Owned that isn't
// listed fails every statement.
//
//	err := o.Own(Project{}, Task{}, Tag{})
func (o *Orgs) Own(models ...any) error {
	var errs []error
	for _, v := range models {
		typ := reflect.TypeOf(v)
		for typ != nil && typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ == nil || typ.Kind() != reflect.Struct {
			errs = append(errs, fmt.Errorf("orgs: Own(%T): pass a model struct", v))
			continue
		}
		m, err := o.describe(typ)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		o.mu.Lock()
		o.models[typ] = m
		o.tables[tableKey(m.table)] = m
		o.mu.Unlock()
	}
	// Forget filters resolved before (a model queried before it was
	// listed, a child before its resource).
	if err := rowfilter.SetResolver(o.db, o.resolve); err != nil {
		errs = append(errs, err)
	}
	if err := rowfilter.SetGuard(o.db, o.guard); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// guard refuses SQL written by hand (db.Raw, db.Exec, a query's Join,
// WhereRaw and db.SQL conditions, OrderRaw, Select's terms, SetRaw) that
// names an org-owned table, outside [Unfiltered]: no filter can cover it
// (D483). Package sqlscan reads where it names one, as the database
// reads the SQL.
func (o *Orgs) guard(_ context.Context, sql string) error {
	tables := o.sqlTables(sql)
	if len(tables) == 0 {
		return nil
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	for _, t := range tables {
		if m := o.tables[tableKey(t)]; m != nil {
			return fmt.Errorf("%w: %q names %s, which no row filter can cover: use the query builder (db.Query, WhereHas), "+
				"or orgs.Unfiltered(ctx, reason) and filter by org_id yourself", ErrRawSQL, snippet(sql), m.table)
		}
	}
	return nil
}

// sqlTables returns the tables sql names, read as the database reads
// it; kept for the next time (the framework's SQL and most apps' is
// constant), up to sqlCacheSize statements.
func (o *Orgs) sqlTables(sql string) []string {
	if v, ok := o.sqlCache.Load(sql); ok {
		return v.([]string)
	}
	tables := sqlscan.TablesIn(o.db.Dialect().Name(), sql)
	if len(sql) <= 4096 && o.sqlCached.Add(1) <= sqlCacheSize {
		o.sqlCache.Store(sql, tables)
	}
	return tables
}

// sqlCacheSize is how many statements sqlTables keeps.
const sqlCacheSize = 4096

// snippet is the start of sql for an error message: one line, at most
// 80 characters.
func snippet(sql string) string {
	sql = strings.Join(strings.Fields(sql), " ")
	if r := []rune(sql); len(r) > 80 {
		return string(r[:77]) + "..."
	}
	return sql
}

// tableKey is a table's name as the filters look it up: in lowercase,
// without a schema ("public.Projects": "projects").
func tableKey(table string) string {
	table = strings.ToLower(strings.TrimSpace(table))
	if i := strings.LastIndexByte(table, '.'); i >= 0 {
		table = table[i+1:]
	}
	return strings.Trim(table, "`\"[]")
}

// resourceModel returns the listed resource model of kind, nil if none.
func (o *Orgs) resourceModel(kind string) *model {
	o.mu.RLock()
	defer o.mu.RUnlock()
	for _, m := range o.models {
		if m.kind == kind {
			return m
		}
	}
	return nil
}

// describe checks typ's declarations.
func (o *Orgs) describe(typ reflect.Type) (*model, error) {
	if !typ.Implements(ownerType) {
		return nil, fmt.Errorf("orgs: %s doesn't embed orgs.Owned", typ)
	}
	info, err := rowfilter.Model(typ)
	if err != nil {
		return nil, err
	}
	m := &model{typ: typ, table: info.Table, key: info.Key, keyT: info.KeyType}
	if !hasColumn(info, "org_id") {
		return nil, fmt.Errorf("orgs: %s has no org_id column", typ)
	}
	if typ.Implements(resourceType) || reflect.PointerTo(typ).Implements(resourceType) {
		m.kind = reflect.New(typ).Interface().(resourceKind).ScopeKind()
		if m.key == "" {
			return nil, fmt.Errorf("orgs: resource %s has no primary key", typ)
		}
		if err := o.checkResource(m.kind); err != nil {
			return nil, fmt.Errorf("orgs: resource %s: %w", typ, err)
		}
	}
	for _, c := range info.Columns {
		tag, ok := c.Tag.Lookup("orgs")
		if !ok {
			continue
		}
		kind, ok := strings.CutPrefix(tag, "resource")
		if !ok || kind != "" && !strings.HasPrefix(kind, "=") {
			return nil, fmt.Errorf("orgs: %s.%s: the tag orgs:%q isn't orgs:\"resource\" or orgs:\"resource=kind\"", typ, c.Name, tag)
		}
		if m.child != "" {
			return nil, fmt.Errorf("orgs: %s tags two columns orgs:\"resource\" (%s, %s)", typ, m.child, c.Name)
		}
		kind = strings.TrimPrefix(kind, "=")
		if kind == "" {
			kind = strings.TrimSuffix(c.Name, "_id")
		}
		if err := o.checkResource(kind); err != nil {
			return nil, fmt.Errorf("orgs: %s.%s: %w", typ, c.Name, err)
		}
		m.child, m.ckind, m.ckeyT = c.Name, kind, c.Type
	}
	if m.kind != "" && m.child != "" {
		return nil, fmt.Errorf("orgs: %s is a resource and a child: a resource's resource is its org", typ)
	}
	return m, nil
}

func hasColumn(info rowfilter.ModelInfo, name string) bool {
	for _, c := range info.Columns {
		if c.Name == name {
			return true
		}
	}
	return false
}

// checkResource returns an error unless kind is a resource kind of the
// org tenant.
func (o *Orgs) checkResource(kind string) error {
	tenant, ok := o.reg.ResourceTenant(kind)
	if !ok || tenant != Kind {
		return fmt.Errorf("%q isn't a resource kind of orgs: declare it with rbac's DeclareResource(%q, %q, view) or DeclareOpenResource", kind, kind, Kind)
	}
	return nil
}

// OwnedTables returns the tables of the models listed with [Orgs.Own],
// sorted.
func (o *Orgs) OwnedTables() []string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	out := make([]string, 0, len(o.models))
	for _, m := range o.models {
		out = append(out, m.table)
	}
	slices.Sort(out)
	return out
}

// Owns reports whether model (a struct or a pointer to one) is listed
// with [Orgs.Own].
func (o *Orgs) Owns(model any) bool {
	typ := reflect.TypeOf(model)
	for typ != nil && typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.models[typ] != nil
}

// resolve is the row filter resolver of package db.
func (o *Orgs) resolve(typ reflect.Type, table string) (rowfilter.Filter, error) {
	o.mu.RLock()
	m := o.models[typ]
	byTable := o.tables[tableKey(table)]
	o.mu.RUnlock()
	switch {
	case m != nil:
		return filter{o: o, m: m}, nil
	case typ == nil && byTable != nil: // a validation rule, by table
		return filter{o: o, m: byTable}, nil
	case typ != nil && typ.Implements(ownerType):
		return nil, fmt.Errorf("orgs: %s embeds orgs.Owned but isn't listed: call Own(%s{}) at setup", typ, typ.Name())
	case byTable != nil:
		return nil, fmt.Errorf("orgs: %s maps the org-owned table %s: embed orgs.Owned in it and list it with Own, or use %s", typ, table, byTable.typ)
	}
	return nil, nil
}

// filter is an org-owned model's row filter.
type filter struct {
	o *Orgs
	m *model
}

// Columns is the column the filter owns.
func (filter) Columns() []string { return []string{"org_id"} }

// Fixed is a child's column naming its resource, which Write checks: a
// bulk update can't set it.
func (f filter) Fixed() []string {
	if f.m.child == "" {
		return nil
	}
	return []string{f.m.child}
}

// Where returns the conditions on the model's rows in ctx.
func (f filter) Where(ctx context.Context) ([]rowfilter.Cond, error) {
	st := stateOf(ctx)
	if st == nil || st.org == nil {
		return nil, appBug{fmt.Errorf("%w: %s is org-owned: serve it in an org's routes (Orgs.Group), or use orgs.As or orgs.Each", ErrNoOrg, f.m.typ)}
	}
	conds := []rowfilter.Cond{{Column: "org_id", Values: []any{st.org.ID}}}
	switch {
	case f.m.kind != "":
		vals, all, err := visible(ctx, st, f.m.kind, f.m.keyT)
		if err != nil || all {
			return conds, err
		}
		return append(conds, rowfilter.Cond{Column: f.m.key, Values: vals, Visibility: true}), nil
	case f.m.child != "":
		vals, all, err := visible(ctx, st, f.m.ckind, f.m.ckeyT)
		if err != nil || all {
			return conds, err
		}
		return append(conds, rowfilter.Cond{Column: f.m.child, Values: vals, Visibility: true}), nil
	}
	if _, limited := limitOf(ctx, st); limited {
		// A token limited to a resource sees none of the org's other data.
		return append(conds, rowfilter.Cond{Column: "org_id", Values: []any{}, Visibility: true}), nil
	}
	return conds, nil
}

// visible returns the IDs of the resources of kind the user of ctx may
// see in the current org, as values of typ; all if every one.
func visible(ctx context.Context, st *state, kind string, typ reflect.Type) ([]any, bool, error) {
	if st.each {
		return nil, true, nil
	}
	_, g, err := userOf(ctx, st)
	if err != nil {
		return nil, false, err
	}
	all, ids, err := g.Visible(st.org.Scope(), kind)
	if err != nil || all {
		return nil, all, err
	}
	vals := make([]any, 0, len(ids))
	for _, id := range ids {
		if v, ok := convert(id, typ); ok {
			vals = append(vals, v)
		}
	}
	return vals, false, nil
}

// sameKey reports whether a key's value (an integer or a string, or a
// pointer to one) is id.
func sameKey(v any, id string) bool {
	rv := reflect.ValueOf(v)
	for rv.IsValid() && rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	return rv.IsValid() && fmt.Sprint(rv.Interface()) == id
}

// convert returns id as a value of typ (a key's type: an integer or a
// string, or a pointer to one); false if it isn't one, which no row has.
func convert(id string, typ reflect.Type) (any, bool) {
	for typ != nil && typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ == nil {
		return id, true
	}
	switch typ.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(id, 10, 64)
		return n, err == nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(id, 10, 64)
		return n, err == nil
	}
	return id, true
}

// Write checks a row about to be inserted or updated: it belongs to the
// current org (an insert gets it), and a child's resource is visible.
func (f filter) Write(ctx context.Context, row rowfilter.Row, insert bool) error {
	st := stateOf(ctx)
	if st == nil || st.org == nil {
		return appBug{fmt.Errorf("%w: %s is org-owned: serve it in an org's routes (Orgs.Group), or use orgs.As or orgs.Each", ErrNoOrg, f.m.typ)}
	}
	v, _ := row.Get("org_id")
	have, _ := v.(int64)
	switch {
	case insert && have == 0:
		if err := row.Set("org_id", st.org.ID); err != nil {
			return err
		}
	case have != st.org.ID:
		return fmt.Errorf("orgs: %s: a row of another org: %w", f.m.typ, db.ErrNotFound)
	}
	limit, limited := limitOf(ctx, st)
	if limited {
		// Within the resource only: no new resource, no row of the org's
		// own, no child outside it.
		switch {
		case f.m.kind != "" && insert:
			return fmt.Errorf("orgs: %s: the API token is limited to %s: %w", f.m.typ, limit, auth.ErrTokenScope)
		case f.m.kind != "":
			key, _ := row.Get(f.m.key)
			if f.m.kind != rbac.Scope(limit).Kind() || !sameKey(key, rbac.Scope(limit).ID()) {
				return fmt.Errorf("orgs: %s: the API token is limited to %s: %w", f.m.typ, limit, auth.ErrTokenScope)
			}
			return nil
		case f.m.child == "":
			return fmt.Errorf("orgs: %s: the API token is limited to %s: %w", f.m.typ, limit, auth.ErrTokenScope)
		}
	}
	if f.m.child == "" {
		return nil
	}
	got, _ := row.Get(f.m.child)
	res := reflect.ValueOf(got)
	for res.IsValid() && res.Kind() == reflect.Pointer {
		res = res.Elem()
	}
	if !res.IsValid() {
		if limited {
			return fmt.Errorf("orgs: %s: the API token is limited to %s: %w", f.m.typ, limit, auth.ErrTokenScope)
		}
		return nil // a nil pointer: no resource
	}
	key := fmt.Sprint(res.Interface())
	vals, all, err := visible(ctx, st, f.m.ckind, f.m.ckeyT)
	if err != nil {
		return err
	}
	if !all && !slices.ContainsFunc(vals, func(v any) bool { return fmt.Sprint(v) == key }) {
		return fmt.Errorf("orgs: %s: its %s isn't one the user may see: %w", f.m.typ, f.m.ckind, db.ErrNotFound)
	}
	// The resource is the org's: a grant may name another org's ID
	// (given by mistake), and with every resource visible none is named.
	if r := f.o.resourceModel(f.m.ckind); r != nil {
		ok, err := rowfilter.RowExists(rowfilter.Unfiltered(ctx), r.table, []rowfilter.Cond{
			{Column: "org_id", Values: []any{st.org.ID}}, {Column: r.key, Values: []any{res.Interface()}}})
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("orgs: %s: its %s isn't the org's: %w", f.m.typ, f.m.ckind, db.ErrNotFound)
		}
	}
	return nil
}
