// SPDX-License-Identifier: Apache-2.0

// Package rowfilter connects package db to the row filters of package
// orgs: which rows of a model a context may read and write. It is internal
// (design D446): apps can't register filters of their own.
//
// A filter fails closed: when the context lacks what it needs (a current
// org, a user), Where and Write return an error and the statement never
// runs. [Unfiltered] marks a context in which no filter applies, for work
// that acts on every tenant on purpose.
package rowfilter

import (
	"context"
	"errors"
	"reflect"
)

// Cond is a condition on a column of the filtered model's table: the
// column's value is one of Values, or one of the rows Subquery selects.
// No values and no subquery: no row matches.
type Cond struct {
	// Column is a column of the model's table, unqualified.
	Column string
	// Values are the values the column may have.
	Values []any
	// Subquery, when not empty, selects the values instead (one column),
	// with ? placeholders for Args. It must not read the filtered table
	// itself: MySQL refuses that in an UPDATE or DELETE of the table.
	Subquery string
	// Args are Subquery's arguments.
	Args []any
	// Visibility marks a condition that narrows the tenant's rows to the
	// ones the context may see: the unique validation rule skips it, as
	// a value must be unique among all the tenant's rows.
	Visibility bool
}

// Row gives a filter a row being written, by column.
type Row interface {
	// Get returns the column's value, false for a column the model lacks.
	Get(column string) (any, bool)
	// Set sets the column's value, converted to the field's type.
	Set(column string, v any) error
}

// Filter decides which rows of one model's table a context may read and
// write.
type Filter interface {
	// Where returns the conditions a read, update or delete of the table
	// adds, all of which must hold, or an error to refuse it.
	Where(ctx context.Context) ([]Cond, error)
	// Write checks a row about to be inserted (insert) or updated, and may
	// set the columns it owns (a tenant's), or returns an error to refuse
	// the write.
	Write(ctx context.Context, row Row, insert bool) error
	// Columns returns the columns only the filter sets: a bulk update
	// can't assign them, and an upsert's conflict keys must include them.
	Columns() []string
}

// Resolver returns the filter of a model, nil for a model without one.
// typ is nil when only the table is known (the validation rules unique
// and exists), and table is then as the rule writes it: the resolver must
// match it whatever its case, and with a schema prefix, or the rule runs
// unfiltered. An error refuses every statement on the model.
type Resolver func(typ reflect.Type, table string) (Filter, error)

// SetResolver installs r on database d (a *db.DB), replacing any; nil
// removes it. Package db sets this function.
var SetResolver func(d any, r Resolver) error = func(any, Resolver) error {
	return errors.New("rowfilter: package db isn't linked")
}

// Guard checks SQL written by hand (Raw, Exec, a query's Join or
// WhereRaw…) before it runs in a context with filters on, and returns an
// error to refuse it: package orgs refuses SQL naming an org-owned table,
// which no filter can cover (design D483).
type Guard func(ctx context.Context, sql string) error

// SetGuard installs g on database d (a *db.DB), replacing any; nil
// removes it. Package db sets this function.
var SetGuard func(d any, g Guard) error = func(any, Guard) error {
	return errors.New("rowfilter: package db isn't linked")
}

type unfilteredKey struct{}

// Unfiltered returns ctx in which no filter applies. Package orgs will
// log why before calling it, and security:check will report its callers.
func Unfiltered(ctx context.Context) context.Context {
	return context.WithValue(ctx, unfilteredKey{}, true)
}

// Filtered returns ctx in which filters apply again, made from one by
// [Unfiltered]: package orgs's As, In and Each act as their org and user.
func Filtered(ctx context.Context) context.Context {
	if !Off(ctx) {
		return ctx
	}
	return context.WithValue(ctx, unfilteredKey{}, false)
}

// Off reports whether ctx was made by [Unfiltered].
func Off(ctx context.Context) bool {
	on, _ := ctx.Value(unfilteredKey{}).(bool)
	return on
}

// Model describes a model for a resolver's checks: its table, its primary
// key's column and type ("" and nil without one), and its columns. It is
// set by package db.
var Model func(typ reflect.Type) (ModelInfo, error)

// ModelInfo is what [Model] returns.
type ModelInfo struct {
	Table   string
	Key     string
	KeyType reflect.Type
	Columns []Column
}

// Column is a column of a model: its name, and its struct field (index,
// type and tag).
type Column struct {
	Name  string
	Index []int
	Type  reflect.Type
	Tag   reflect.StructTag
}

// RowExists reports whether a row of table meets conds, with the filters
// of ctx: set by package db.
var RowExists func(ctx context.Context, table string, conds []Cond) (bool, error)

// Fixed is implemented by a filter whose Write checks columns besides
// its own (a child's column naming its resource): a bulk update can't
// assign them, as it writes rows without Write.
type Fixed interface {
	Fixed() []string
}
