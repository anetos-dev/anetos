// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"anetos.dev/anetos"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/db/migrate"
	"anetos.dev/anetos/internal/rowfilter"
	"anetos.dev/anetos/internal/securitycheck"
)

// The security:check rules of orgs (design D484, D485), which judge the
// places in the code the anetos tool found (securitycheck.Site), and
// the doctor check (D486).
const (
	ruleRawSQL     = "orgs.raw-sql"
	ruleUnfiltered = "orgs.unfiltered"
)

// addChecks adds orgs' security:check rules and its doctor check.
func (o *Orgs) addChecks(app *anetos.App) {
	app.AddSecurityRule(anetos.SecurityRule{ID: ruleRawSQL, Summary: "SQL written by hand on an org-owned table",
		OWASP: anetos.OWASPAccessControl, Docs: securitycheck.RuleDocs(ruleRawSQL), Run: o.rawSQLRule})
	app.AddSecurityRule(anetos.SecurityRule{ID: ruleUnfiltered, Summary: "Code that steps outside the org filters, and why",
		OWASP: anetos.OWASPAccessControl, Docs: securitycheck.RuleDocs(ruleUnfiltered), Run: o.unfilteredRule})
	app.AddCheck(anetos.Check{Name: "orgs", Booted: true, Security: true, Run: o.doctor})
}

// owned returns the org-owned tables among tables, as Own listed them.
func (o *Orgs) owned(tables []string) []string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	var out []string
	for _, t := range tables {
		if m := o.tables[tableKey(t)]; m != nil && !slices.Contains(out, m.table) {
			out = append(out, m.table)
		}
	}
	return out
}

// rawSQLRule finds SQL written by hand (constant, as the tool read it)
// naming an org-owned table, without a reason on its line and outside a
// context the function got from Unfiltered (D429, D484).
func (o *Orgs) rawSQLRule(ctx context.Context, _ *anetos.App) []anetos.SecurityFinding {
	sites, _ := securitycheck.Sites(ctx)
	var out []anetos.SecurityFinding
	for _, s := range sites {
		if s.Kind != securitycheck.SiteSQL || s.Unfiltered || s.Marked && s.Reason != "" {
			continue
		}
		tables := o.owned(s.Tables)
		if len(tables) == 0 {
			continue
		}
		msg := fmt.Sprintf("%s runs SQL written by hand on %s, org-owned: no row filter covers it, and the database refuses it at run time "+
			"outside orgs.Unfiltered. Use the query builder (db.Query, WhereHas); or, for work on every org, run it in "+
			"orgs.Unfiltered(ctx, reason), filter by org_id yourself, and say why on the line: %s <reason>",
			s.Call, strings.Join(tables, ", "), securitycheck.UnfilteredMark)
		if s.Marked {
			msg = s.Call + "'s line is marked " + securitycheck.UnfilteredMark + " without a reason: say why it acts on " +
				strings.Join(tables, ", ") + " across orgs (" + securitycheck.UnfilteredMark + " <reason>)"
		}
		out = append(out, anetos.SecurityFinding{Severity: anetos.Problem, Where: s.Where, File: s.File, Line: s.Line, Message: msg})
	}
	return out
}

// unfilteredRule lists the code that steps outside the org filters, with
// its reason: each orgs.Unfiltered call and each marked line of SQL on
// an owned table, as notes; a reason the tool couldn't read is a warning
// (D485).
func (o *Orgs) unfilteredRule(ctx context.Context, _ *anetos.App) []anetos.SecurityFinding {
	sites, _ := securitycheck.Sites(ctx)
	var out []anetos.SecurityFinding
	for _, s := range sites {
		f := anetos.SecurityFinding{Severity: anetos.Note, Where: s.Where, File: s.File, Line: s.Line}
		switch {
		case s.Kind == securitycheck.SiteUnfiltered && s.Constant:
			f.Message = fmt.Sprintf("orgs.Unfiltered: the code after it reads and writes every org's rows, for %q", s.Reason)
		case s.Kind == securitycheck.SiteUnfiltered:
			f.Severity = anetos.Warning
			f.Message = "orgs.Unfiltered with a reason that isn't a constant: the check can't show why the code reads and writes every org's rows; write the reason as a constant string"
		case s.Kind == securitycheck.SiteSQL && s.Marked && s.Reason != "" && !s.Unfiltered && len(o.owned(s.Tables)) > 0:
			f.Message = fmt.Sprintf("%s runs SQL written by hand on %s across orgs, for %q; it runs only in a context from orgs.Unfiltered",
				s.Call, strings.Join(o.owned(s.Tables), ", "), s.Reason)
		default:
			continue
		}
		out = append(out, f)
	}
	return out
}

// doctorLimit is how many findings of a kind doctor lists before
// counting the rest.
const doctorLimit = 10

// doctor checks the members against their grants, the orgs' owners, and
// the owned tables' schema (D486). The queries join in the database, and
// each kind lists its first findings and counts the rest.
func (o *Orgs) doctor(ctx context.Context) []anetos.Finding {
	ctx = rowfilter.Unfiltered(db.WithDB(ctx, o.db))
	tenant := "'" + Kind + ":' || o.id" // the org's tenant in rbac's tables
	if o.db.Dialect().Name() == "mysql" {
		tenant = "CONCAT('" + Kind + ":', o.id)"
	}
	var out []anetos.Finding
	type row struct {
		Slug   string `db:"slug"`
		UserID string `db:"user_id"`
	}
	kinds := []struct {
		sev          anetos.Severity
		query, order string
		msg          func(r row) string
	}{
		{anetos.Problem, `SELECT o.slug, a.user_id FROM orgs o JOIN (
				SELECT tenant, user_id FROM rbac_grants
				UNION SELECT g.tenant, m.user_id FROM rbac_group_members m JOIN rbac_groups g ON g.id = m.group_id
			) a ON a.tenant = ` + tenant + `
			WHERE o.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM org_members s WHERE s.org_id = o.id AND s.user_id = a.user_id)`,
			"o.slug, a.user_id",
			func(r row) string {
				return fmt.Sprintf("user %s has grants or teams in %s but no seat (org_members): they reach its data without being listed as a member; remove their access with orgs.RemoveMember, or give it again with orgs.Assign", r.UserID, r.Slug)
			}},
		{anetos.Warning, `SELECT o.slug, s.user_id FROM org_members s JOIN orgs o ON o.id = s.org_id
			WHERE o.deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM rbac_grants g WHERE g.tenant = ` + tenant + ` AND g.user_id = s.user_id)
			AND NOT EXISTS (SELECT 1 FROM rbac_group_members m JOIN rbac_groups g ON g.id = m.group_id WHERE g.tenant = ` + tenant + ` AND m.user_id = s.user_id)`,
			"o.slug, s.user_id",
			func(r row) string {
				return fmt.Sprintf("user %s has a seat in %s but no grant or team there: listed as a member who can do nothing; remove them with orgs.RemoveMember", r.UserID, r.Slug)
			}},
		{anetos.Problem, `SELECT o.slug, '' AS user_id FROM orgs o WHERE o.deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM rbac_grants g WHERE g.tenant = ` + tenant + ` AND g.scope = g.tenant AND g.kind = 'role' AND g.name = '` + OwnerRole + `')`,
			"o.slug",
			func(r row) string {
				return fmt.Sprintf("%s has no owner: nobody can transfer or delete it, or make owners; give one with orgs.Assign(ctx, org, user, org.Scope(), orgs.OwnerRole)", r.Slug)
			}},
	}
	for _, k := range kinds {
		rows, err := db.Raw[row](ctx, k.query+" ORDER BY "+k.order+" LIMIT "+strconv.Itoa(doctorLimit+1))
		if err != nil {
			out = append(out, anetos.Finding{Severity: anetos.Warning, Message: "couldn't check the members and their grants: " + err.Error()})
			break
		}
		for i, r := range rows {
			if i == doctorLimit {
				n, err := db.RawFirst[int64](ctx, "SELECT COUNT(*) FROM ("+k.query+") found")
				if err == nil {
					out = append(out, anetos.Finding{Severity: k.sev, Message: fmt.Sprintf("and %d more like it", n-doctorLimit)})
				}
				break
			}
			out = append(out, anetos.Finding{Severity: k.sev, Message: k.msg(r)})
		}
	}
	return append(out, o.schemaFindings(ctx)...)
}

// schemaFindings checks each owned table has org_id, NOT NULL with its
// foreign key to orgs, and that its
// unique keys are unique per org (D448): a key unique across orgs tells
// one org what another has, and keeps it from using the value. A key
// with org_id, the primary key, or a child's resource column (whose
// writes the filter checks) is per org.
func (o *Orgs) schemaFindings(ctx context.Context) []anetos.Finding {
	r, err := migrate.NewRunner(o.db, nil)
	if err != nil {
		return []anetos.Finding{{Severity: anetos.Warning, Message: "couldn't read the schema: " + err.Error()}}
	}
	tables, err := r.Inspect(ctx)
	if err != nil {
		return []anetos.Finding{{Severity: anetos.Warning, Message: "couldn't read the schema: " + err.Error()}}
	}
	var out []anetos.Finding
	has := func(cols []string, name string) bool {
		return slices.ContainsFunc(cols, func(c string) bool { return strings.EqualFold(c, name) })
	}
	for _, name := range o.OwnedTables() {
		i := slices.IndexFunc(tables, func(t migrate.TableInfo) bool { return tableKey(t.Name) == tableKey(name) })
		if i < 0 {
			continue // not migrated yet: migrate's check says so
		}
		t := tables[i]
		col := slices.IndexFunc(t.Columns, func(c migrate.ColumnInfo) bool { return strings.EqualFold(c.Name, "org_id") })
		if col < 0 {
			out = append(out, anetos.Finding{Severity: anetos.Problem, Message: fmt.Sprintf(
				"the org-owned table %s has no org_id column: add it in a migration (orgs.OwnedColumns)", name)})
			continue
		}
		// An org_id added to a table that had rows, half done: NULL is no
		// org's, so those rows are no one's; without the foreign key, a
		// row can name an org that doesn't exist.
		if t.Columns[col].Nullable {
			out = append(out, anetos.Finding{Severity: anetos.Problem, Message: fmt.Sprintf(
				"the org_id column of the org-owned table %s takes NULL, and no one sees a row without an org: set every row's org, then make it NOT NULL", name)})
		}
		if !slices.ContainsFunc(t.ForeignKeys, func(f migrate.ForeignKeyInfo) bool {
			return len(f.Columns) == 1 && strings.EqualFold(f.Columns[0], "org_id") && tableKey(f.Table) == tableKey("orgs")
		}) {
			out = append(out, anetos.Finding{Severity: anetos.Warning, Message: fmt.Sprintf(
				"the org_id column of the org-owned table %s has no foreign key to orgs: add it as orgs.OwnedColumns does", name)})
		}
		perOrg := []string{"org_id"}
		o.mu.RLock()
		if m := o.tables[tableKey(name)]; m != nil && m.child != "" {
			perOrg = append(perOrg, m.child)
		}
		o.mu.RUnlock()
		var pk []string
		for _, c := range t.Columns {
			if c.PrimaryKey {
				pk = append(pk, c.Name)
			}
		}
		for _, ix := range t.Indexes {
			if !ix.Unique || ix.Primary || slices.ContainsFunc(perOrg, func(c string) bool { return has(ix.Columns, c) }) {
				continue
			}
			if len(pk) > 0 && !slices.ContainsFunc(pk, func(c string) bool { return !has(ix.Columns, c) }) {
				continue // holds the primary key
			}
			out = append(out, anetos.Finding{Severity: anetos.Warning, Message: fmt.Sprintf(
				"the unique key %s of the org-owned table %s (%s) leaves org_id out: one org's value keeps others from using it, and tells them it exists; make it unique per org (t.Unique(\"org_id\", …))",
				ix.Name, name, strings.Join(ix.Columns, ", "))})
		}
	}
	return out
}
