// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"context"
	"errors"
	"testing"

	"anetos.dev/anetos/db"
	"anetos.dev/anetos/orgs"
)

// testOrgRawSQL checks that SQL written by hand naming an org-owned
// table is refused outside orgs.Unfiltered, at every entry point that
// takes some (D483).
func testOrgRawSQL(t *testing.T, ctx context.Context, acme *orgs.Org) {
	t.Helper()
	ada := orgs.As(ctx, acme, "ada")
	refused := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, orgs.ErrRawSQL) {
			t.Errorf("%s: %v, want orgs.ErrRawSQL", what, err)
		}
	}
	_, err := db.Raw[stOProject](ada, "SELECT * FROM st_o_projects")
	refused("Raw", err)
	d, _ := db.From(ctx)
	_, err = db.RawFirst[int64](ada, "SELECT COUNT(*) FROM "+d.Dialect().QuoteIdent("ST_O_PROJECTS"))
	refused("RawFirst, quoted, in capitals", err)
	_, err = db.Raw[int64](ctx, "SELECT COUNT(*) FROM st_o_tasks") // no org either
	refused("Raw without an org", err)
	for _, q := range []string{
		"SELECT COUNT(*) FROM (SELECT 1) AS x, st_o_projects",
		"SELECT COUNT(*) FROM (st_o_projects)",
		"SELECT COUNT(*) FROM orgs o JOIN org_members m ON m.org_id = o.id, st_o_projects p",
		"SELECT COUNT(*) FROM orgs o /* a comment */ CROSS JOIN st_o_projects",
	} {
		_, err = db.RawFirst[int64](ada, q)
		refused(q, err)
	}
	switch d.Dialect().Name() {
	case "mysql":
		for _, q := range []string{
			"SELECT 1 /*! + (SELECT COUNT(*) FROM st_o_projects) */",
			"SELECT 0 --1 + (SELECT COUNT(*) FROM st_o_projects)",
			"SELECT COUNT(*) FROM orgs STRAIGHT_JOIN st_o_projects",
		} {
			_, err = db.RawFirst[int64](ada, q)
			refused(q, err)
		}
		_, err = db.Exec(ada, "INSERT st_o_tags (org_id, name) VALUES (?, ?)", acme.ID, "x")
		refused("INSERT without INTO", err)
	case "postgres":
		_, err = db.RawFirst[int64](ada, "SELECT (ARRAY[(SELECT COUNT(*) FROM st_o_projects)])[1]")
		refused("an array's brackets", err)
		_, err = db.Raw[stOProject](ada, "TABLE st_o_projects")
		refused("TABLE", err)
	}
	_, err = db.Exec(ada, "UPDATE st_o_tasks SET title = 'x' WHERE id = ?", 0)
	refused("Exec", err)
	_, err = db.Exec(ada, "INSERT INTO st_o_tags (org_id, name) VALUES (?, ?)", acme.ID, "x")
	refused("Exec INSERT", err)
	_, err = db.Query[stOProject](ada).Join("JOIN st_o_tasks t ON t.project_id = st_o_projects.id").Get()
	refused("Join", err)
	_, err = db.Query[stOProject](ada).Join(", st_o_tasks t").Get()
	refused("Join adding a table to the FROM list", err)
	_, err = db.Query[stOProject](ada).Join("CROSS JOIN").Join("st_o_tasks t ON 1 = 1").Get()
	refused("a join written in two parts", err)
	tasks := db.RelOf[stOProject, stOTask]("Tasks")
	_, err = db.Query[stOProject](ada).WhereHas(tasks.Where(db.SQL("id IN (SELECT id FROM st_o_notes)"))).Get()
	refused("WhereHas on a relation with SQL in its Where", err)
	_, err = db.Query[stOProject](ada).WhereHas(tasks, db.SQL("id IN (SELECT id FROM st_o_notes)")).Get()
	refused("WhereHas with an SQL condition", err)
	if _, err := db.Query[stOProject](ada).WhereHas(tasks, db.SQL("LOWER(title) = ?", "x")).Get(); err != nil {
		t.Errorf("WhereHas with SQL naming no table: %v", err)
	}
	_, err = db.Query[stOProject](ada).WhereRaw("id IN (SELECT project_id FROM st_o_tasks)").Count()
	refused("WhereRaw", err)
	_, err = db.Query[stOProject](ada).Where(db.Or(db.C("name").Eq("x"), db.SQL("EXISTS (SELECT 1 FROM st_o_notes)"))).Get()
	refused("a db.SQL condition inside Or", err)
	_, err = db.Query[stOProject](ada).OrderBy(db.OrderRaw("(SELECT COUNT(*) FROM st_o_tasks WHERE project_id = st_o_projects.id)")).Get()
	refused("OrderRaw", err)
	_, err = db.Select[struct{ N int64 }](db.Query[stOProject](ada), "(SELECT COUNT(*) FROM st_o_tags) AS n")
	refused("Select's terms", err)
	_, err = db.Query[stOProject](ada).Where(db.C("id").Eq(int64(0))).Update(db.C("name").SetRaw("(SELECT name FROM st_o_tags LIMIT 1)"))
	refused("SetRaw", err)

	// Fine: hand-written SQL that names no owned table, and owned tables
	// in an unfiltered context.
	if _, err := db.Query[stOProject](ada).WhereRaw("LOWER(name) = ?", "alpha").OrderBy(db.OrderRaw("LOWER(name)")).Get(); err != nil {
		t.Errorf("WhereRaw and OrderRaw without a table: %v", err)
	}
	if _, err := db.Raw[int64](ada, "SELECT COUNT(*) FROM orgs"); err != nil {
		t.Errorf("Raw on a table no org owns: %v", err)
	}
	if _, err := db.Query[stOProject](ada).Update(db.C("name").SetRaw("name")); err != nil {
		t.Errorf("SetRaw without a table: %v", err)
	}
	unf := orgs.Unfiltered(ctx, "the test reads every org's projects")
	// As, In and Each filter again, even from an unfiltered context.
	_, err = db.Raw[int64](orgs.As(unf, acme, "ada"), "SELECT COUNT(*) FROM st_o_projects")
	refused("Raw in As from an unfiltered context", err)
	_, err = db.Raw[int64](orgs.In(unf, acme), "SELECT COUNT(*) FROM st_o_projects")
	refused("Raw in In from an unfiltered context", err)
	all, err := db.Query[stOProject](unf).Count()
	check(t, err)
	if mine, err := db.Query[stOProject](orgs.In(unf, acme)).Count(); err != nil || mine >= all {
		t.Errorf("In from an unfiltered context: %d of %d, %v", mine, all, err)
	}
	if n, err := db.RawFirst[int64](unf, "SELECT COUNT(*) FROM st_o_projects WHERE org_id = ?", acme.ID); err != nil || n == 0 {
		t.Errorf("Raw in orgs.Unfiltered: %d, %v", n, err)
	}
}
