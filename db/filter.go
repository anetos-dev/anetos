// SPDX-License-Identifier: Apache-2.0

package db

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"anetos.dev/anetos/internal/rowfilter"
)

// Row filters (internal/rowfilter, design D446): package orgs installs a
// resolver on the database, which gives each model's filter. Every read,
// count, aggregate, bulk write, write by row, relation, pivot, validation
// rule and vector chunk of a filtered model goes through it. SQL written
// by hand (Raw, Exec, a Join's or WhereRaw's SQL) can't be filtered: an
// installed guard checks it, and refuses it on an owned table (D483).

func init() {
	rowfilter.Model = func(typ reflect.Type) (rowfilter.ModelInfo, error) {
		m, err := metaOf(typ)
		if err != nil {
			return rowfilter.ModelInfo{}, err
		}
		info := rowfilter.ModelInfo{Table: m.table, Columns: make([]rowfilter.Column, len(m.cols))}
		if m.pk >= 0 {
			info.Key, info.KeyType = m.cols[m.pk].name, m.cols[m.pk].typ
		}
		for i, c := range m.cols {
			info.Columns[i] = rowfilter.Column{Name: c.name, Index: slices.Clone(c.index), Type: c.typ, Tag: m.typ.FieldByIndex(c.index).Tag}
		}
		return info, nil
	}
	rowfilter.RowExists = func(ctx context.Context, table string, conds []rowfilter.Cond) (bool, error) {
		exprs := make([]Expr, 0, len(conds))
		for _, c := range conds {
			exprs = append(exprs, inExpr{c.Column, c.Values, false})
		}
		return rowExists(ctx, table, exprs, false)
	}
	rowfilter.SetGuard = func(d any, g rowfilter.Guard) error {
		db, ok := d.(*DB)
		if !ok || db == nil {
			return fmt.Errorf("rowfilter: %T isn't a *db.DB", d)
		}
		if g == nil {
			db.guard.Store(nil)
		} else {
			db.guard.Store(&g)
		}
		return nil
	}
	rowfilter.SetResolver = func(d any, r rowfilter.Resolver) error {
		db, ok := d.(*DB)
		if !ok || db == nil {
			return fmt.Errorf("rowfilter: %T isn't a *db.DB", d)
		}
		if r == nil {
			db.filter.Store(nil)
		} else {
			db.filter.Store(&filterState{resolve: r})
		}
		return nil
	}
}

// filterState is an installed resolver and the filters it gave, replaced
// together: a filter resolved by an old resolver is never cached for a
// new one.
type filterState struct {
	resolve rowfilter.Resolver
	cache   sync.Map // filterKey → filterEntry
}

// filterKey identifies a resolved filter: by model type, or by table
// alone (typ nil) for the validation rules.
type filterKey struct {
	typ   reflect.Type
	table string
}

type filterEntry struct {
	f   rowfilter.Filter
	err error
}

// filtering reports whether d has a resolver.
func (d *DB) filtering() bool { return d.filter.Load() != nil }

// guarding reports whether SQL written by hand is checked in ctx: a
// guard is installed and ctx isn't unfiltered.
func (d *DB) guarding(ctx context.Context) bool {
	return d.guard.Load() != nil && !rowfilter.Off(ctx)
}

// guardSQL checks SQL written by hand with the installed guard, unless
// ctx is unfiltered.
func (d *DB) guardSQL(ctx context.Context, sqls ...string) error {
	g := d.guard.Load()
	if g == nil || rowfilter.Off(ctx) {
		return nil
	}
	for _, s := range sqls {
		if err := (*g)(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

// handSQL adds the SQL written by hand in e (db.SQL, WhereRaw, at any
// depth of And, Or, Not and WhereHas's conditions) to out. The
// framework's own fragments (a filter's subquery, search) aren't the
// app's and aren't collected.
func handSQL(e Expr, out *[]string) {
	switch e := e.(type) {
	case rawExpr:
		*out = append(*out, e.sql)
	case logicExpr:
		for _, p := range e.parts {
			handSQL(p, out)
		}
	case notExpr:
		handSQL(e.e, out)
	case hasExpr:
		for _, c := range slices.Concat(e.s.wheres, e.conds) { // the relation's own Where too
			handSQL(c, out)
		}
	}
}

// guardAssignments checks the SQL of a bulk update's assignments
// (SetRaw) with the guard.
func (q *Q[T]) guardAssignments(as []Assignment) error {
	d, err := From(q.ctx)
	if err != nil || !d.guarding(q.ctx) {
		return nil //nolint:nilerr // update reports a missing database
	}
	var raws []string
	for _, a := range as {
		handSQL(a.expr, &raws)
	}
	return d.guardSQL(q.ctx, raws...)
}

// handWritten returns the query's SQL written by hand: its joins, as
// one FROM clause (Join(", tasks") adds a table to it), its conditions'
// and HAVING's SQL fragments (db.SQL, WhereRaw) and OrderRaw terms.
// GROUP BY's terms are quoted as columns.
func (q *Q[T]) handWritten() []string {
	var raws, joins []string
	for _, e := range q.joins {
		handSQL(e, &joins)
	}
	if len(joins) > 0 {
		raws = append(raws, "SELECT 1 FROM anetos_query "+strings.Join(joins, " "))
	}
	for _, groups := range [][]Expr{q.wheres, q.havings} {
		for _, e := range groups {
			handSQL(e, &raws)
		}
	}
	for _, o := range q.orders {
		if o.raw != nil {
			handSQL(o.raw, &raws)
		}
	}
	return raws
}

// filterOf returns the filter of the model of type typ (nil: known by
// table only) and table, resolved once; nil without a resolver.
func (d *DB) filterOf(typ reflect.Type, table string) (rowfilter.Filter, error) {
	st := d.filter.Load()
	if st == nil {
		return nil, nil
	}
	key := filterKey{typ, table}
	if v, ok := st.cache.Load(key); ok {
		e := v.(filterEntry)
		return e.f, e.err
	}
	f, err := st.resolve(typ, table)
	if err != nil {
		err = fmt.Errorf("db: %s: %w", table, err)
	}
	v, _ := st.cache.LoadOrStore(key, filterEntry{f, err})
	e := v.(filterEntry)
	return e.f, e.err
}

// modelFilter returns the filter of m in ctx: nil without one, or in a
// context made by rowfilter.Unfiltered.
func (d *DB) modelFilter(ctx context.Context, m *meta) (rowfilter.Filter, error) {
	if !d.filtering() || rowfilter.Off(ctx) {
		return nil, nil
	}
	return d.filterOf(m.typ, m.table)
}

// filterConds returns the conditions m's filter adds in ctx, on columns
// qualified with qual (the table, or an alias).
func (d *DB) filterConds(ctx context.Context, m *meta, qual string) ([]Expr, error) {
	f, err := d.modelFilter(ctx, m)
	if f == nil || err != nil {
		return nil, err
	}
	return whereOf(ctx, f, qual, false)
}

// whereOf returns f's conditions in ctx as expressions on qual's columns,
// without the visibility conditions when tenant.
func whereOf(ctx context.Context, f rowfilter.Filter, qual string, tenant bool) ([]Expr, error) {
	conds, err := f.Where(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Expr, 0, len(conds))
	for _, c := range conds {
		if tenant && c.Visibility {
			continue
		}
		col := c.Column
		if qual != "" {
			col = qual + "." + col
		}
		if c.Subquery != "" {
			out = append(out, subqueryIn{col, c.Subquery, c.Args})
		} else {
			out = append(out, inExpr{col, slices.Clone(c.Values), false})
		}
	}
	return out, nil
}

// subqueryIn is col IN (subquery).
type subqueryIn struct {
	col  string
	sql  string
	args []any
}

func (e subqueryIn) build(b *sqlBuilder) {
	b.name(e.col)
	b.write(" IN (")
	b.raw(e.sql, e.args)
	b.write(")")
}

// filterWrite runs m's filter on a row about to be written (insert or
// update); v is the row's struct value (addressable).
func (d *DB) filterWrite(ctx context.Context, m *meta, v reflect.Value, insert bool) error {
	f, err := d.modelFilter(ctx, m)
	if f == nil || err != nil {
		return err
	}
	return f.Write(ctx, rowValue{m, v}, insert)
}

// rowValue gives a filter a row's columns (rowfilter.Row).
type rowValue struct {
	m *meta
	v reflect.Value
}

func (r rowValue) Get(column string) (any, bool) {
	i, ok := r.m.byName[column]
	if !ok {
		return nil, false
	}
	f := fieldOf(r.v, r.m.cols[i].index)
	if !f.IsValid() {
		return nil, true // behind a nil embedded pointer: NULL
	}
	return f.Interface(), true
}

func (r rowValue) Set(column string, v any) error {
	i, ok := r.m.byName[column]
	if !ok {
		return fmt.Errorf("db: %s has no column %s", r.m.typ, column)
	}
	f := fieldAlloc(r.v, r.m.cols[i].index)
	if err := setConverted(f, reflect.ValueOf(v)); err != nil {
		return fmt.Errorf("db: can't set %s.%s (%s) to %v: %w", r.m.typ, column, f.Type(), v, err)
	}
	return nil
}

// setConverted sets f to val: as it is, as a number of another numeric
// type that holds it exactly, between string and []byte, or through a
// pointer (allocated); nil sets the zero value.
func setConverted(f, val reflect.Value) error {
	switch {
	case !val.IsValid():
		f.SetZero()
		return nil
	case val.Type().AssignableTo(f.Type()):
		f.Set(val)
		return nil
	case f.Kind() == reflect.Pointer:
		p := reflect.New(f.Type().Elem())
		if err := setConverted(p.Elem(), val); err != nil {
			return err
		}
		f.Set(p)
		return nil
	}
	switch {
	case isInt(val.Kind()) && isInt(f.Kind()):
		n := val.Int()
		if f.OverflowInt(n) {
			return errors.New("out of range")
		}
		f.SetInt(n)
	case isInt(val.Kind()) && isUint(f.Kind()):
		n := val.Int()
		if n < 0 || f.OverflowUint(uint64(n)) {
			return errors.New("out of range")
		}
		f.SetUint(uint64(n))
	case isUint(val.Kind()) && isUint(f.Kind()):
		n := val.Uint()
		if f.OverflowUint(n) {
			return errors.New("out of range")
		}
		f.SetUint(n)
	case isUint(val.Kind()) && isInt(f.Kind()):
		n := val.Uint()
		if n > 1<<63-1 || f.OverflowInt(int64(n)) {
			return errors.New("out of range")
		}
		f.SetInt(int64(n))
	case val.Kind() == reflect.String && f.Kind() == reflect.String,
		val.Kind() == reflect.String && f.Kind() == reflect.Slice && f.Type().Elem().Kind() == reflect.Uint8,
		val.Kind() == reflect.Slice && val.Type().Elem().Kind() == reflect.Uint8 && f.Kind() == reflect.String:
		f.Set(val.Convert(f.Type()))
	default:
		return errors.New("incompatible type")
	}
	return nil
}

func isInt(k reflect.Kind) bool  { return k >= reflect.Int && k <= reflect.Int64 }
func isUint(k reflect.Kind) bool { return k >= reflect.Uint && k <= reflect.Uintptr }

// owns reports whether col is one of the filter's columns, ignoring case
// as SQLite and MySQL do.
func owns(owned []string, col string) bool {
	return slices.ContainsFunc(owned, func(o string) bool { return strings.EqualFold(o, col) })
}

// filtered returns q with its model's filter conditions added, once; an
// error from the filter (fail closed) becomes the query's.
func (q *Q[T]) filtered() *Q[T] {
	if q.err != nil || q.filterDone || q.m == nil {
		return q
	}
	d, err := From(q.ctx)
	if err != nil || !d.filtering() {
		return q //nolint:nilerr // prepare reports a missing database
	}
	c := q.clone()
	c.filterDone = true
	if d.guarding(q.ctx) {
		if err := d.guardSQL(q.ctx, q.handWritten()...); err != nil {
			c.err = err
			return c
		}
	}
	conds, err := d.filterConds(q.ctx, q.m, q.m.table)
	if err != nil {
		c.err = err
		return c
	}
	c.wheres = append(c.wheres, conds...)
	if c.similar != nil && len(conds) > 0 {
		// The candidates are chosen among the visible rows (vector.go).
		s := *c.similar
		s.filter = conds
		c.similar = &s
	}
	return c
}

// checkAssignments refuses a bulk update of the columns only the filter
// sets (moving rows to another tenant).
func (q *Q[T]) checkAssignments(cols []string) error {
	d, err := From(q.ctx)
	if err != nil {
		return nil //nolint:nilerr // write reports a missing database
	}
	f, err := d.modelFilter(q.ctx, q.m)
	if f == nil || err != nil {
		return err
	}
	owned := f.Columns()
	var fixed []string
	if fx, ok := f.(rowfilter.Fixed); ok {
		fixed = fx.Fixed()
	}
	for _, c := range cols {
		if owns(owned, c) {
			return fmt.Errorf("db: Update can't set %s.%s: its filter sets it", q.m.table, c)
		}
		if owns(fixed, c) {
			return fmt.Errorf("db: Update can't set %s.%s: its filter checks it row by row: change it with Update or Save on each row", q.m.table, c)
		}
	}
	return nil
}
