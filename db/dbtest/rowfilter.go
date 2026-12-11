// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"anetos.dev/anetos/db"
	"anetos.dev/anetos/db/migrate"
	"anetos.dev/anetos/internal/rowfilter"
	"anetos.dev/anetos/validate"
)

func init() {
	extra = append(extra, test{"RowFilters", testRowFilters})
}

var rowFilterTables = []string{"st_f_task_labels", "st_f_access", "st_f_tasks", "st_f_labels", "st_f_projects", "st_f_notes"}

// The row filter fixtures: projects, tasks and labels belong to a tenant;
// tasks belong to a project and have labels.

type stFProject struct {
	ID       int64  `db:"id,pk"`
	TenantID int64  `db:"tenant_id"`
	Name     string `db:"name"`

	Tasks []stFTask `rel:"has_many,fk=project_id"`
}

func (stFProject) TableName() string { return "st_f_projects" }

type stFTask struct {
	ID        int64  `db:"id,pk"`
	TenantID  int64  `db:"tenant_id"`
	ProjectID int64  `db:"project_id"`
	Title     string `db:"title"`
	ParentID  *int64 `db:"parent_id"`
	db.SoftDeletes

	Project  *stFProject `rel:"belongs_to"`
	Labels   []stFLabel  `rel:"many_to_many,pivot=st_f_task_labels,fk=task_id,related_fk=label_id"`
	Subtasks []stFTask   `rel:"has_many,fk=parent_id"`
}

func (stFTask) TableName() string { return "st_f_tasks" }

type stFLabel struct {
	ID       int64  `db:"id,pk"`
	TenantID int64  `db:"tenant_id"`
	Name     string `db:"name"`
}

func (stFLabel) TableName() string { return "st_f_labels" }

// stFNote is a model whose filter only narrows what a user sees (it owns
// no column): its owner's notes.
type stFNote struct {
	ID    int64  `db:"id,pk"`
	Owner string `db:"owner"`
	Name  string `db:"name"`
}

func (stFNote) TableName() string { return "st_f_notes" }

// stFBroken is a model whose filter can't be resolved.
type stFBroken struct {
	ID int64 `db:"id,pk"`
}

func (stFBroken) TableName() string { return "st_f_broken" }

type stFProjectForm struct {
	Name string `json:"name" validate:"unique:st_f_projects,name"`
	Task int64  `json:"task" validate:"exists:st_f_tasks,id"`
}

var (
	projectTasks = db.RelOf[stFProject, stFTask]("Tasks")
	taskProject  = db.RelOf[stFTask, stFProject]("Project")
	taskLabels   = db.RelOf[stFTask, stFLabel]("Labels")
	taskSubtasks = db.RelOf[stFTask, stFTask]("Subtasks")
	fTenant      = db.Col[int64]("tenant_id")
	fName        = db.Col[string]("name")
	fTitle       = db.Col[string]("title")
)

// The stand-in filter: a tenant from the context (none: refused), and
// for projects, optionally, the ones a user may see.

type fTenantKey struct{}
type fVisibleKey struct{}

type fVisible struct {
	ids  []any  // these
	user string // or those st_f_access gives this user (a subquery)
}

var errNoTenant = errors.New("no tenant in the context")

type tenantFilter struct{ projects bool }

func (f tenantFilter) Where(ctx context.Context) ([]rowfilter.Cond, error) {
	tenant, ok := ctx.Value(fTenantKey{}).(int64)
	if !ok {
		return nil, errNoTenant
	}
	conds := []rowfilter.Cond{{Column: "tenant_id", Values: []any{tenant}}}
	if v, ok := ctx.Value(fVisibleKey{}).(fVisible); ok && f.projects {
		if v.user != "" {
			conds = append(conds, rowfilter.Cond{Column: "id", Subquery: "SELECT project_id FROM st_f_access WHERE user_name = ?", Args: []any{v.user}, Visibility: true})
		} else {
			conds = append(conds, rowfilter.Cond{Column: "id", Values: v.ids, Visibility: true})
		}
	}
	return conds, nil
}

func (f tenantFilter) Write(ctx context.Context, row rowfilter.Row, insert bool) error {
	tenant, ok := ctx.Value(fTenantKey{}).(int64)
	if !ok {
		return errNoTenant
	}
	v, _ := row.Get("tenant_id")
	have := reflect.ValueOf(v).Int()
	switch {
	case insert && have == 0:
		return row.Set("tenant_id", tenant)
	case have != tenant:
		return errors.New("another tenant's row")
	}
	return nil
}

func (tenantFilter) Columns() []string { return []string{"tenant_id"} }

type fUserKey struct{}

// ownerFilter shows a user their notes.
type ownerFilter struct{}

func (ownerFilter) Where(ctx context.Context) ([]rowfilter.Cond, error) {
	user, ok := ctx.Value(fUserKey{}).(string)
	if !ok {
		return nil, errNoTenant
	}
	return []rowfilter.Cond{{Column: "owner", Values: []any{user}, Visibility: true}}, nil
}

func (ownerFilter) Write(context.Context, rowfilter.Row, bool) error { return nil }
func (ownerFilter) Columns() []string                                { return nil }

// fWatcher accepts every write of a watched table.
type fWatcher struct{ writes int }

func (w *fWatcher) Written(context.Context, *db.Write) error {
	w.writes++
	return nil
}

func fResolver(typ reflect.Type, table string) (rowfilter.Filter, error) {
	switch table {
	case "st_f_projects":
		return tenantFilter{projects: true}, nil
	case "st_f_tasks", "st_f_labels":
		return tenantFilter{}, nil
	case "st_f_notes":
		return ownerFilter{}, nil
	case "st_f_broken":
		return nil, errors.New("broken filter")
	}
	return nil, nil
}

// testRowFilters checks every entry point of package db against a row
// filter (design D446–D451): reads, counts, aggregates, pagination, bulk
// and row writes, upserts, relations, pivots, validation rules, vector
// chunks and Similar, failing closed without a tenant; Raw isn't
// filtered. It runs twice: on plain tables, then on watched ones
// (DB.Watch), whose writes take other paths.
func testRowFilters(t *testing.T, ctx context.Context) {
	t.Run("Plain", func(t *testing.T) { rowFilters(t, ctx, false) })
	t.Run("Watched", func(t *testing.T) { rowFilters(t, ctx, true) })
}

func rowFilters(t *testing.T, ctx context.Context, watched bool) {
	s, err := migrate.NewSchema(ctx)
	check(t, err)
	drop := func() {
		ctx := context.WithoutCancel(ctx)
		_ = s.DropEmbeddings("st_f_tasks")
		for _, table := range rowFilterTables {
			_, _ = db.Exec(ctx, "DROP TABLE IF EXISTS "+table)
		}
	}
	drop()
	t.Cleanup(drop)
	check(t, s.Create("st_f_projects", func(t *migrate.Table) {
		t.ID()
		t.BigInteger("tenant_id")
		t.String("name", 50)
		t.Unique("tenant_id", "name")
	}))
	check(t, s.Create("st_f_tasks", func(t *migrate.Table) {
		t.ID()
		t.BigInteger("tenant_id")
		t.ForeignID("project_id")
		t.String("title", 50)
		t.ForeignID("parent_id").Nullable()
		t.SoftDeletes()
	}))
	check(t, s.Create("st_f_labels", func(t *migrate.Table) {
		t.ID()
		t.BigInteger("tenant_id")
		t.String("name", 50)
	}))
	check(t, s.Create("st_f_task_labels", func(t *migrate.Table) {
		t.ForeignID("task_id")
		t.ForeignID("label_id")
		t.Primary("task_id", "label_id")
	}))
	check(t, s.Create("st_f_access", func(t *migrate.Table) {
		t.String("user_name", 50)
		t.ForeignID("project_id")
	}))
	check(t, s.Create("st_f_notes", func(t *migrate.Table) {
		t.ID()
		t.String("owner", 50)
		t.String("name", 50).Unique()
	}))
	w := &fWatcher{}
	if watched {
		for _, table := range []string{"st_f_projects", "st_f_tasks", "st_f_labels", "st_f_notes"} {
			if len(d(ctx).Watchers(table)) == 0 {
				check(t, d(ctx).Watch(table, w))
			}
		}
	}

	if err := rowfilter.SetResolver("not a database", fResolver); err == nil {
		t.Error("SetResolver on a string")
	}
	check(t, rowfilter.SetResolver(d(ctx), fResolver))
	t.Cleanup(func() { _ = rowfilter.SetResolver(d(ctx), nil) })
	tenant := func(id int64) context.Context { return context.WithValue(ctx, fTenantKey{}, id) }
	ctxA, ctxB, all := tenant(1), tenant(2), rowfilter.Unfiltered(ctx)
	seeing := func(v fVisible) context.Context { return context.WithValue(ctxA, fVisibleKey{}, v) }
	refused := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, errNoTenant) {
			t.Errorf("%s without a tenant: %v", what, err)
		}
	}
	notFound := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("%s: %v, want ErrNotFound", what, err)
		}
	}
	names := func(ctx context.Context) []string {
		t.Helper()
		ns, err := db.Pluck(db.Query[stFProject](ctx).OrderBy(fName.Asc(), fTenant.Asc()), fName)
		check(t, err)
		return ns
	}

	// Inserts get the tenant; another tenant's row is refused.
	alpha, beta := stFProject{Name: "alpha"}, stFProject{Name: "beta"}
	check(t, db.Create(ctxA, &alpha))
	check(t, db.Create(ctxA, &beta))
	if alpha.TenantID != 1 {
		t.Errorf("tenant set on create = %d", alpha.TenantID)
	}
	bAlpha := stFProject{Name: "alpha"}
	check(t, db.Create(ctxB, &bAlpha))
	if err := db.Create(ctxA, &stFProject{TenantID: 2, Name: "x"}); err == nil {
		t.Error("created a row of another tenant")
	}
	refused("Create", db.Create(ctx, &stFProject{Name: "x"}))
	many := []stFProject{{Name: "gamma"}, {Name: "delta"}}
	check(t, db.CreateMany(ctxA, many))
	if many[1].TenantID != 1 {
		t.Errorf("CreateMany tenant = %d", many[1].TenantID)
	}

	// Reads.
	if got := names(ctxA); !slices.Equal(got, []string{"alpha", "beta", "delta", "gamma"}) {
		t.Errorf("A sees %v", got)
	}
	if got := names(ctxB); !slices.Equal(got, []string{"alpha"}) {
		t.Errorf("B sees %v", got)
	}
	if got := names(all); len(got) != 5 {
		t.Errorf("unfiltered: %v", got)
	}
	_, err = db.Query[stFProject](ctx).Get()
	refused("Get", err)
	_, err = db.Query[stFProject](ctx).Count()
	refused("Count", err)
	_, err = db.Query[stFBroken](ctxA).Get()
	if err == nil || !strings.Contains(err.Error(), "broken filter") {
		t.Errorf("unresolvable filter: %v", err)
	}
	_, err = db.Query[stFProject](ctxA).Find(bAlpha.ID)
	notFound("Find another tenant's", err)
	if ok, err := db.Query[stFProject](ctxA).Where(id.Eq(bAlpha.ID)).Exists(); err != nil || ok {
		t.Errorf("Exists another tenant's: %v %v", ok, err)
	}
	if n, err := db.Query[stFProject](ctxB).Count(); err != nil || n != 1 {
		t.Errorf("B count = %d, %v", n, err)
	}
	if mx, err := db.Max(db.Query[stFProject](ctxA), id); err != nil || mx <= bAlpha.ID { // CreateMany's rows came last
		t.Errorf("A max id = %d, %v", mx, err)
	}
	if n, err := db.Sum(db.Query[stFProject](ctxB), id); err != nil || n != bAlpha.ID {
		t.Errorf("B sum id = %d, %v", n, err)
	}
	type nameCount struct {
		N int64 `db:"n"`
	}
	if rows, err := db.Select[nameCount](db.Query[stFProject](ctxB), "COUNT(*) AS n"); err != nil || len(rows) != 1 || rows[0].N != 1 {
		t.Errorf("B Select = %v, %v", rows, err)
	}
	if p, err := db.Query[stFProject](ctxA).Paginate(1, 3); err != nil || p.Total != 4 || len(p.Data) != 3 {
		t.Errorf("A page = %+v, %v", p, err)
	}
	if p, err := db.Query[stFProject](ctxB).CursorPaginate("", 10); err != nil || len(p.Data) != 1 {
		t.Errorf("B cursor page = %+v, %v", p, err)
	}
	type count struct {
		N int64 `db:"n"`
	}
	if raw, err := db.RawFirst[count](ctxA, "SELECT COUNT(*) AS n FROM st_f_projects"); err != nil || raw.N != 5 {
		t.Errorf("Raw counted %d, want 5 (not filtered); %v", raw.N, err)
	}

	// Visibility lists: values, none, a subquery.
	if got := names(seeing(fVisible{ids: []any{alpha.ID, bAlpha.ID}})); !slices.Equal(got, []string{"alpha"}) {
		t.Errorf("A seeing alpha: %v", got)
	}
	if got := names(seeing(fVisible{ids: []any{}})); len(got) != 0 {
		t.Errorf("A seeing none: %v", got)
	}
	mustExec(t, ctx, "INSERT INTO st_f_access (user_name, project_id) VALUES (?, ?), (?, ?), (?, ?)", "kai", beta.ID, "kai", bAlpha.ID, "ann", alpha.ID)
	kai := seeing(fVisible{user: "kai"})
	if got := names(kai); !slices.Equal(got, []string{"beta"}) {
		t.Errorf("kai sees %v", got)
	}
	if n, err := db.Query[stFProject](kai).Update(fName.Set("beta2")); err != nil || n != 1 {
		t.Errorf("kai's bulk update: %d, %v", n, err)
	}
	if n, err := db.Query[stFProject](kai).Where(fName.Eq("delta")).Delete(); err != nil || n != 0 {
		t.Errorf("kai deleted %d deltas he can't see, %v", n, err)
	}

	// Bulk writes: only the tenant's rows; the tenant column is the
	// filter's.
	if n, err := db.Query[stFProject](ctxA).Where(fName.Eq("alpha")).Update(fName.Set("alpha1")); err != nil || n != 1 {
		t.Errorf("A renamed %d alphas, %v", n, err)
	}
	if _, err := db.Query[stFProject](ctxA).Update(fTenant.Set(2)); err == nil || !strings.Contains(err.Error(), "filter sets it") {
		t.Errorf("moving rows to another tenant: %v", err)
	}
	if _, err := db.Query[stFProject](ctxA).Update(db.Col[int64]("TENANT_ID").Set(2)); err == nil {
		t.Error("moved rows to another tenant with the column's name in capitals")
	}
	if _, err := db.Query[stFProject](all).Update(fTenant.Set(9)); err != nil {
		// unfiltered: no filter owns the column
		t.Errorf("unfiltered tenant update: %v", err)
	} else {
		mustExec(t, ctx, "UPDATE st_f_projects SET tenant_id = 1 WHERE id <> ?", bAlpha.ID)
		mustExec(t, ctx, "UPDATE st_f_projects SET tenant_id = 2 WHERE id = ?", bAlpha.ID)
	}
	_, err = db.Query[stFProject](ctx).Update(fName.Set("x"))
	refused("bulk Update", err)
	if n, err := db.Query[stFProject](ctxA).Where(fName.Eq("gamma")).Delete(); err != nil || n != 1 {
		t.Errorf("A deleted %d gammas, %v", n, err)
	}
	if n, err := db.Query[stFProject](ctxB).Where(fName.Eq("delta")).Delete(); err != nil || n != 0 {
		t.Errorf("B deleted %d of A's deltas, %v", n, err)
	}

	// Writes by row.
	other := bAlpha
	other.Name = "stolen"
	if err := db.Update(ctxA, &other); err == nil {
		t.Error("updated another tenant's row") // the filter refuses its tenant
	}
	other.TenantID = 1
	notFound("Update another tenant's row as ours", db.Update(ctxA, &other))
	moved := alpha
	moved.TenantID = 2
	if err := db.Update(ctxA, &moved); err == nil {
		t.Error("Update moved a row to another tenant")
	}
	alpha.Name = "alpha2"
	check(t, db.Update(ctxA, &alpha))
	check(t, db.Save(ctxA, &alpha))
	refused("Update", db.Update(ctx, &alpha))
	notFound("Delete another tenant's row", db.Delete(ctxA, &bAlpha))
	if got := names(ctxB); !slices.Equal(got, []string{"alpha"}) {
		t.Errorf("B after A's writes: %v", got)
	}

	// Upserts: the filter's column is in the conflict key and never
	// updated; a conflicting row hidden from the context is refused.
	if err := db.Upsert(ctxA, []stFProject{{Name: "beta2"}}, []string{"name"}, "name"); err == nil || !strings.Contains(err.Error(), "conflict columns") {
		t.Errorf("upsert without the tenant in the key: %v", err)
	}
	if err := db.Upsert(ctxA, []stFProject{{Name: "beta2"}}, []string{"tenant_id", "name"}, "tenant_id"); err == nil {
		t.Error("upsert updating the tenant")
	}
	check(t, db.Upsert(ctxA, []stFProject{{Name: "alpha"}, {Name: "epsilon"}}, []string{"tenant_id", "name"}, "name"))
	if got := names(ctxB); !slices.Equal(got, []string{"alpha"}) {
		t.Errorf("B after A's upsert: %v", got)
	}
	if got := names(ctxA); !slices.Equal(got, []string{"alpha", "alpha2", "beta2", "delta", "epsilon"}) {
		t.Errorf("A after its upsert: %v", got)
	}
	notFound("upsert of a hidden row", db.Upsert(kai, []stFProject{{Name: "delta"}}, []string{"tenant_id", "name"}, "name"))
	check(t, db.Upsert(kai, []stFProject{{Name: "beta2"}}, []string{"tenant_id", "name"}, "name"))
	if err := db.Upsert(ctxA, []stFProject{{ID: bAlpha.ID, Name: "taken"}}, []string{"tenant_id", "name"}, "name"); err == nil {
		t.Error("upsert of another tenant's primary key")
	}
	if got := names(ctxB); !slices.Equal(got, []string{"alpha"}) {
		t.Errorf("B after A's upsert by key: %v", got)
	}
	big := make([]stFProject, 600) // more conflicts than one check holds
	for i := range big {
		big[i].Name = "p" + strconv.Itoa(i)
	}
	check(t, db.Upsert(ctxA, big, []string{"tenant_id", "name"}, "name"))
	check(t, db.Upsert(ctxA, big, []string{"tenant_id", "name"}, "name"))
	if n, err := db.Query[stFProject](ctxA).Where(fName.Like("p%")).Delete(); err != nil || n != 600 {
		t.Errorf("deleted %d of the 600, %v", n, err)
	}

	// A filter owning no column: Upsert still won't touch hidden rows.
	bob, ann := context.WithValue(ctx, fUserKey{}, "bob"), context.WithValue(ctx, fUserKey{}, "ann")
	check(t, db.Create(bob, &stFNote{Owner: "bob", Name: "urgent"}))
	notFound("upsert over a hidden note", db.Upsert(ann, []stFNote{{Owner: "ann", Name: "urgent"}}, []string{"name"}, "owner"))
	check(t, db.Upsert(bob, []stFNote{{Owner: "bob", Name: "urgent"}}, []string{"name"}, "owner"))
	if ns, err := db.Query[stFNote](bob).Get(); err != nil || len(ns) != 1 {
		t.Errorf("bob's notes: %v, %v", ns, err)
	}

	// Relations: the related model's filter applies (a task of B's on A's
	// project stays hidden from A).
	t1 := stFTask{ProjectID: alpha.ID, Title: "t1"}
	t2 := stFTask{ProjectID: alpha.ID, Title: "t2"}
	check(t, db.Create(ctxA, &t1))
	check(t, db.Create(ctxA, &t2))
	stray := stFTask{TenantID: 2, ProjectID: alpha.ID, Title: "stray"}
	check(t, db.Create(all, &stray))
	ps, err := db.Query[stFProject](ctxA).Where(id.Eq(alpha.ID)).With(projectTasks).Get()
	check(t, err)
	if len(ps) != 1 || len(ps[0].Tasks) != 2 {
		t.Errorf("A's alpha with tasks: %+v", ps)
	}
	ps, err = db.Query[stFProject](all).Where(id.Eq(alpha.ID)).With(projectTasks).Get()
	check(t, err)
	if len(ps) != 1 || len(ps[0].Tasks) != 3 {
		t.Errorf("unfiltered alpha with tasks: %+v", ps)
	}
	ts, err := db.Query[stFTask](ctxB).With(taskProject).Get()
	check(t, err)
	if len(ts) != 1 || ts[0].Project != nil {
		t.Errorf("B's stray task sees A's project: %+v", ts)
	}
	if n, err := db.Query[stFProject](ctxA).WhereHas(projectTasks, fTitle.Eq("stray")).Count(); err != nil || n != 0 {
		t.Errorf("A WhereHas a hidden task: %d, %v", n, err)
	}
	if n, err := db.Query[stFProject](ctxA).WhereHas(projectTasks, fTitle.Eq("t1")).Count(); err != nil || n != 1 {
		t.Errorf("A WhereHas t1: %d, %v", n, err)
	}
	if n, err := db.Query[stFProject](all).WhereHas(projectTasks, fTitle.Eq("stray")).Count(); err != nil || n != 1 {
		t.Errorf("unfiltered WhereHas stray: %d, %v", n, err)
	}
	notFound("Delete a hidden task", db.Delete(ctxA, &stray))
	notFound("ForceDelete a hidden task", db.ForceDelete(ctxA, &stray))
	if n, err := db.Query[stFProject](ctxA).WhereDoesntHave(projectTasks).Count(); err != nil || n != 4 {
		t.Errorf("A's projects without (visible) tasks: %d, %v", n, err) // all but alpha2
	}
	// WhereHas takes the filter of the context the query runs in.
	if n, err := db.Query[stFProject](all).WhereHas(projectTasks, fTitle.Eq("stray")).WithContext(ctxA).Count(); err != nil || n != 0 {
		t.Errorf("WhereHas built unfiltered, run in A: %d, %v", n, err)
	}
	if n, err := db.Query[stFProject](context.Background()).WhereHas(projectTasks, fTitle.Eq("stray")).WithContext(ctxA).Count(); err != nil || n != 0 {
		t.Errorf("WhereHas built without a database, run in A: %d, %v", n, err)
	}
	// A related table that is the same table (an alias).
	sub := stFTask{TenantID: 2, ProjectID: alpha.ID, Title: "sub", ParentID: &t1.ID}
	check(t, db.Create(all, &sub))
	if n, err := db.Query[stFTask](ctxA).WhereHas(taskSubtasks).Count(); err != nil || n != 0 {
		t.Errorf("A's tasks with a hidden subtask: %d, %v", n, err)
	}
	if n, err := db.Query[stFTask](all).WhereHas(taskSubtasks).Count(); err != nil || n != 1 {
		t.Errorf("tasks with a subtask, unfiltered: %d, %v", n, err)
	}
	loaded := alpha
	check(t, db.Load(ctxA, &loaded, projectTasks.With(taskSubtasks)))
	if len(loaded.Tasks) != 2 || len(loaded.Tasks[0].Subtasks) != 0 {
		t.Errorf("Load in A: %+v", loaded.Tasks)
	}
	check(t, db.Load(all, &loaded, projectTasks.With(taskSubtasks)))
	if len(loaded.Tasks) != 4 || len(loaded.Tasks[0].Subtasks) != 1 {
		t.Errorf("Load unfiltered: %+v", loaded.Tasks)
	}
	var seen int
	for _, err := range db.Query[stFTask](ctxB).All() {
		check(t, err)
		seen++
	}
	if seen != 2 {
		t.Errorf("B's tasks by All: %d", seen)
	}
	// Restoring by row and in bulk: only visible rows.
	check(t, db.Delete(ctxA, &t2))
	check(t, db.Delete(all, &sub))
	notFound("Restore a hidden task", db.Restore(ctxA, &sub))
	if n, err := db.Query[stFTask](ctxA).Restore(); err != nil || n != 1 {
		t.Errorf("A restored %d tasks, %v", n, err)
	}
	if n, err := db.Query[stFTask](ctxB).OnlyTrashed().Count(); err != nil || n != 1 {
		t.Errorf("B's trashed tasks: %d, %v", n, err)
	}

	// Pivots: both rows must be visible.
	la, lb := stFLabel{Name: "urgent"}, stFLabel{Name: "theirs"}
	check(t, db.Create(ctxA, &la))
	check(t, db.Create(ctxB, &lb))
	check(t, db.Attach(ctxA, &t1, taskLabels, la.ID))
	notFound("Attach another tenant's label", db.Attach(ctxA, &t1, taskLabels, lb.ID))
	notFound("Sync to another tenant's label", db.Sync(ctxA, &t1, taskLabels, la.ID, lb.ID))
	notFound("Attach to another tenant's task", db.Attach(ctxB, &t1, taskLabels, lb.ID))
	refused("Attach", db.Attach(ctx, &t1, taskLabels, la.ID))
	check(t, db.Attach(all, &t1, taskLabels, lb.ID)) // a stray link
	ts, err = db.Query[stFTask](ctxA).Where(id.Eq(t1.ID)).With(taskLabels).Get()
	check(t, err)
	if len(ts) != 1 || len(ts[0].Labels) != 1 || ts[0].Labels[0].Name != "urgent" {
		t.Errorf("A's t1 labels: %+v", ts)
	}
	if n, err := db.Query[stFTask](ctxA).WhereHas(taskLabels, fName.Eq("theirs")).Count(); err != nil || n != 0 {
		t.Errorf("A's tasks with a hidden label: %d, %v", n, err)
	}
	// Links to hidden rows are left alone.
	links := func() int64 {
		t.Helper()
		c, err := db.RawFirst[count](ctx, "SELECT COUNT(*) AS n FROM st_f_task_labels WHERE task_id = ?", t1.ID)
		check(t, err)
		return c.N
	}
	check(t, db.Detach(ctxA, &t1, taskLabels, lb.ID))
	check(t, db.Sync(ctxA, &t1, taskLabels))
	if n := links(); n != 1 {
		t.Errorf("after A's Detach and Sync: %d links, want the hidden one", n)
	}
	check(t, db.Sync(ctxA, &t1, taskLabels, la.ID))
	check(t, db.DetachAll(ctxA, &t1, taskLabels))
	if n := links(); n != 1 {
		t.Errorf("after A's DetachAll: %d links, want the hidden one", n)
	}
	check(t, db.Attach(ctxA, &t1, taskLabels, la.ID))

	// Validation rules, by table.
	form := func(ctx context.Context, f stFProjectForm) map[string]string {
		t.Helper()
		err := validate.Struct(ctx, &f)
		if err == nil {
			return nil
		}
		ve, ok := errors.AsType[*validate.Errors](err)
		if !ok {
			t.Fatal(err)
		}
		return ve.FieldErrors()
	}
	if errs := form(ctxA, stFProjectForm{Name: "alpha", Task: t1.ID}); errs["name"] == "" || errs["task"] != "" {
		t.Errorf("A: %v", errs)
	}
	if errs := form(ctxB, stFProjectForm{Name: "delta", Task: t1.ID}); errs["name"] != "" || errs["task"] == "" {
		t.Errorf("B: %v", errs)
	}
	refused("validation", validate.Struct(ctx, &stFProjectForm{Name: "alpha"}))
	// unique: among all the tenant's rows; exists: among those seen.
	if errs := form(kai, stFProjectForm{Name: "delta", Task: t1.ID}); errs["name"] == "" || errs["task"] != "" {
		t.Errorf("kai: %v", errs)
	}

	// Replacing the resolver drops the filters it gave.
	check(t, rowfilter.SetResolver(d(ctx), func(reflect.Type, string) (rowfilter.Filter, error) { return nil, nil }))
	if got := names(ctx); len(got) < 5 {
		t.Errorf("no filters: %v", got)
	}
	check(t, rowfilter.SetResolver(d(ctx), fResolver))
	_, err = db.Query[stFProject](ctx).Get()
	refused("Get after the resolver's return", err)
	if watched && w.writes == 0 {
		t.Error("the watcher saw no write")
	}

	// Vector chunks: those of visible records; pruning sees every record.
	if ok, err := d(ctx).Supports(ctx, db.VectorSearch); err != nil || !ok {
		check(t, err)
		return
	}
	check(t, s.CreateEmbeddings("st_f_tasks", 32))
	vec := func(x float32) db.Vector {
		v := make(db.Vector, 32)
		v[0], v[1] = 1, x
		return v
	}
	chunk := func(text string, x float32) []db.Chunk {
		return []db.Chunk{{Content: text, ContentHash: text, EmbeddingModel: "m", Embedding: vec(x)}}
	}
	check(t, db.ReplaceChunks[stFTask](ctxA, t1.ID, chunk("one", 0.1)))
	strays := slices.Repeat(chunk("stray", 0.2), db.SimilarCandidates+1) // nearer than t1's, more than the candidates
	check(t, db.ReplaceChunks[stFTask](all, stray.ID, strays))
	notFound("ReplaceChunks of a hidden task", db.ReplaceChunks[stFTask](ctxA, stray.ID, chunk("mine now", 0)))
	refused("ReplaceChunks", db.ReplaceChunks[stFTask](ctx, t1.ID, chunk("x", 0)))
	cs, err := db.Chunks[stFTask](ctxA)
	check(t, err)
	if len(cs) != 1 || cs[0].Content != "one" {
		t.Errorf("A's chunks: %+v", cs)
	}
	cs, err = db.Chunks[stFTask](ctxB, t1.ID, stray.ID)
	check(t, err)
	if len(cs) != len(strays) || cs[0].Content != "stray" {
		t.Errorf("B's chunks: %d", len(cs))
	}
	found, err := db.Query[stFTask](ctxA).Similar("m", vec(0.2)).Get()
	check(t, err)
	if len(found) != 1 || found[0].ID != t1.ID {
		t.Errorf("A's similar tasks: %+v", found)
	}
	ms, err := db.NearestChunks[stFTask](ctxA, "", vec(0.2), t1.ID, stray.ID)
	check(t, err)
	if len(ms) != 1 || ms[0].RecordID != t1.ID {
		t.Errorf("A's nearest chunks: %+v", ms)
	}
	_, err = db.Chunks[stFTask](ctx)
	refused("Chunks", err)
	// Without a foreign key (MariaDB), the stray's chunk outlives it.
	check(t, db.ForceDelete(all, &stray))
	if _, err := db.PruneChunks[stFTask](ctxA); err != nil {
		t.Errorf("PruneChunks: %v", err)
	}
	if cs, err := db.Chunks[stFTask](all); err != nil || len(cs) != 1 || cs[0].RecordID != t1.ID {
		t.Errorf("chunks left after pruning: %+v, %v", cs, err)
	}
}
