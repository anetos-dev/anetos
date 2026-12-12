// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"anetos.dev/anetos"
	"anetos.dev/anetos/cmd"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/internal/securitycheck"
	"anetos.dev/anetos/orgs"
)

// testOrgChecks runs orgs' doctor check and its security:check rules
// (D484–D486).
func testOrgChecks(t *testing.T, ctx context.Context, app *anetos.App, acme *orgs.Org) {
	t.Helper()
	run := func(args ...string) (string, error) {
		t.Helper()
		var out bytes.Buffer
		i := slices.IndexFunc(app.Commands(), func(c cmd.Command) bool { return c.Name == args[0] })
		if i < 0 {
			t.Fatalf("no command %s", args[0])
		}
		err := app.Commands()[i].Run(ctx, &cmd.Args{Name: args[0], Args: args[1:], Stdout: &out, Stderr: &out})
		return out.String(), err
	}
	orgsLines := func(out string) []string {
		var lines []string
		for l := range strings.SplitSeq(out, "\n") {
			if strings.Contains(l, "orgs: ") || strings.HasSuffix(strings.TrimSpace(l), " orgs") {
				lines = append(lines, strings.Join(strings.Fields(l), " "))
			}
		}
		return lines
	}
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.Exec(ctx, q, args...)
		check(t, err)
	}

	// Booted, so doctor leaves the app open for the tests after it.
	check(t, app.Boot(ctx))

	// A consistent state: nothing to report.
	out, _ := run("doctor")
	if got := orgsLines(out); !slices.Equal(got, []string{"ok orgs"}) {
		t.Errorf("doctor, consistent:\n%s", out)
	}

	// A seat without grants, grants without a seat, an org without an
	// owner, a unique key without org_id.
	lonely, err := orgs.Create(orgs.As(ctx, nil, "dan"), "lonely-co", "Lonely")
	check(t, err)
	for i := range 12 { // more than doctor lists
		exec("INSERT INTO org_members (org_id, user_id, invited_by, joined_at) VALUES (?, ?, ?, ?)", acme.ID, fmt.Sprintf("ghost%02d", i), "", anetos.Now(ctx).UTC())
	}
	exec("INSERT INTO rbac_grants (user_id, tenant, scope, kind, name, created_at, updated_at) VALUES (?, ?, ?, 'role', ?, ?, ?)",
		"sneak", string(acme.Scope()), string(acme.Scope()), orgs.AdminRole, anetos.Now(ctx).UTC(), anetos.Now(ctx).UTC())
	exec("DELETE FROM rbac_grants WHERE tenant = ? AND name = ?", string(lonely.Scope()), orgs.OwnerRole)
	exec("CREATE UNIQUE INDEX st_o_tags_doctor ON st_o_tags (code)")
	exec("CREATE UNIQUE INDEX st_o_tags_pk ON st_o_tags (id, code)")                // holds the primary key: per org
	exec("CREATE UNIQUE INDEX st_o_tasks_doctor ON st_o_tasks (project_id, title)") // a child's resource: per org
	// An owned table whose org_id was added to existing rows, half done:
	// NULL allowed, no foreign key.
	o, err := anetos.Resolve[*orgs.Orgs](app)
	check(t, err)
	check(t, o.Own(stOLoose{}))
	exec("CREATE TABLE st_o_loose (id BIGINT PRIMARY KEY, org_id BIGINT NULL)")
	out, _ = run("doctor")
	for _, want := range []string{
		"problem orgs: user sneak has grants or teams in acme but no seat",
		"warning orgs: user ghost00 has a seat in acme but no grant or team there",
		"warning orgs: user ghost09 has a seat in acme but no grant or team there",
		"warning orgs: and 3 more like it", // ghost10, ghost11, and dan in lonely-co
		"problem orgs: lonely-co has no owner",
		"warning orgs: the unique key st_o_tags_doctor of the org-owned table st_o_tags (code) leaves org_id out",
		"problem orgs: the org_id column of the org-owned table st_o_loose takes NULL",
		"warning orgs: the org_id column of the org-owned table st_o_loose has no foreign key to orgs",
	} {
		if !slices.ContainsFunc(orgsLines(out), func(l string) bool { return strings.HasPrefix(l, want) }) {
			t.Errorf("doctor: no %q in\n%s", want, out)
		}
	}
	if n := len(orgsLines(out)); n != 16 {
		t.Errorf("doctor: %d orgs findings, want 16:\n%s", n, out)
	}

	// The security check: the tool's sites, judged with the owned tables.
	sites := securitycheck.ToolFindings{Rules: []securitycheck.Rule{}, Findings: []securitycheck.Finding{}, Sites: []securitycheck.Site{
		{Kind: securitycheck.SiteSQL, Where: "app.export", File: "app/export.go", Line: 10, Call: "db.Raw", Tables: []string{"users", "ST_O_TASKS"}, Constant: true},
		{Kind: securitycheck.SiteSQL, Where: "app.export", File: "app/export.go", Line: 11, Call: "db.Exec", Tables: []string{"st_o_notes"}, Constant: true, Marked: true},
		{Kind: securitycheck.SiteSQL, Where: "app.export", File: "app/export.go", Line: 12, Call: "db.Exec", Tables: []string{"st_o_notes"}, Constant: true, Marked: true, Reason: "nightly cleanup"},
		{Kind: securitycheck.SiteSQL, Where: "app.export", File: "app/export.go", Line: 13, Call: "db.Raw", Tables: []string{"st_o_tags"}, Constant: true, Unfiltered: true},
		{Kind: securitycheck.SiteSQL, Where: "app.export", File: "app/export.go", Line: 14, Call: "db.Raw", Tables: []string{"users"}, Constant: true},
		{Kind: securitycheck.SiteUnfiltered, Where: "app.export", File: "app/export.go", Line: 13, Call: "orgs.Unfiltered", Constant: true, Reason: "the export"},
		{Kind: securitycheck.SiteUnfiltered, Where: "app.report", File: "app/report.go", Line: 5, Call: "orgs.Unfiltered"},
	}}
	file := filepath.Join(t.TempDir(), "findings.json")
	b, err := json.Marshal(sites)
	check(t, err)
	check(t, os.WriteFile(file, b, 0o644))
	report := filepath.Join(t.TempDir(), "report.json")
	if out, err := run("security:check", "--format=json", "--findings="+file, "--out="+report); err != nil && !strings.Contains(err.Error(), "problem") {
		t.Errorf("security:check: %v\n%s", err, out)
	}
	var rep securitycheck.Report
	b, err = os.ReadFile(report)
	check(t, err)
	check(t, json.Unmarshal(b, &rep))
	var got []string
	for _, f := range rep.Findings {
		if strings.HasPrefix(f.Rule, "orgs.") {
			got = append(got, f.Rule+" "+f.Severity.String()+" "+f.File+":"+strconv.Itoa(f.Line))
		}
	}
	slices.Sort(got)
	want := []string{
		"orgs.raw-sql problem app/export.go:10",
		"orgs.raw-sql problem app/export.go:11",
		"orgs.unfiltered note app/export.go:12",
		"orgs.unfiltered note app/export.go:13",
		"orgs.unfiltered warning app/report.go:5",
	}
	if !slices.Equal(got, want) {
		t.Errorf("security:check's orgs findings:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	sarif := filepath.Join(t.TempDir(), "report.sarif")
	_, _ = run("security:check", "--format=sarif", "--findings="+file, "--out="+sarif)
	b, err = os.ReadFile(sarif)
	check(t, err)
	for _, id := range []string{"orgs.raw-sql", "orgs.unfiltered"} {
		if !strings.Contains(string(b), securitycheck.RuleDocs(id)) {
			t.Errorf("the SARIF report doesn't link rule %s to %s", id, securitycheck.RuleDocs(id))
		}
	}

	// Put things back.
	exec("DELETE FROM org_members WHERE user_id LIKE ?", "ghost%")
	exec("DELETE FROM rbac_grants WHERE user_id = ?", "sneak")
	check(t, orgs.Assign(ctx, lonely, "dan", lonely.Scope(), orgs.OwnerRole))
	for _, ix := range [][2]string{{"st_o_tags_doctor", "st_o_tags"}, {"st_o_tags_pk", "st_o_tags"}, {"st_o_tasks_doctor", "st_o_tasks"}} {
		if d, _ := db.From(ctx); d.Dialect().Name() == "mysql" {
			exec("DROP INDEX " + ix[0] + " ON " + ix[1])
		} else {
			exec("DROP INDEX " + ix[0])
		}
	}
	exec("DROP TABLE st_o_loose")
	exec("CREATE TABLE st_o_loose (id BIGINT PRIMARY KEY, org_id BIGINT NOT NULL, FOREIGN KEY (org_id) REFERENCES orgs (id))")
	out, _ = run("doctor")
	if got := orgsLines(out); !slices.Equal(got, []string{"ok orgs"}) {
		t.Errorf("doctor, put back:\n%s", out)
	}
}
