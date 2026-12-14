// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// orgsProject makes a project of stack (web, api, an Inertia stack, or
// spa-<framework>: the API stack with that SPA, its packages not
// installed) with make:auth and make:orgs (with flags), and returns its
// directory.
func orgsProject(t *testing.T, stack, db string, flags ...string) string {
	t.Helper()
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "team")
	args := []string{"new", dir, "--stack=" + stack, "--replace", repo}
	if spa, ok := strings.CutPrefix(stack, "spa-"); ok {
		args = []string{"new", dir, "--stack=api", "--frontend=" + spa, "--skip-install", "--replace", repo}
	}
	if db != "" {
		args = append(args, "--db="+db)
	}
	if code, out, errOut := runCmd(t, args...); code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(dir)
	if code, _, errOut := runCmd(t, "make:orgs"); code != 1 || !strings.Contains(errOut, "make:auth first") {
		t.Errorf("make:orgs before make:auth: %d %s", code, errOut)
	}
	if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	code, out, errOut := runCmd(t, append([]string{"make:orgs"}, flags...)...)
	if code != 0 {
		t.Fatalf("make:orgs: %d\n%s\n%s", code, out, errOut)
	}
	for _, want := range []string{"updated app/handlers/accounts.go", "updated main.go: setup calls setupOrgs",
		"updated main.go: schedules prunes", "updated .env.example: ORGS_* settings"} {
		if !strings.Contains(out, want) {
			t.Errorf("make:orgs didn't say %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Change by hand") {
		t.Errorf("make:orgs left edits by hand in a new project:\n%s", out)
	}
	if code, _, errOut := runCmd(t, "make:orgs"); code != 1 || !strings.Contains(errOut, "exists") {
		t.Errorf("make:orgs twice: %d %s", code, errOut)
	}
	return dir
}

// goIn runs go with args in dir, with env added.
func goIn(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	c := exec.Command("go", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), env...)
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, b)
	}
}

// TestMakeOrgs makes a web project and an API project with make:auth and
// make:orgs, and runs their tests: every route of routes/orgs.go
// crossing orgs and permissions, and the flows (invitations, owners,
// transfers, deletions).
func TestMakeOrgs(t *testing.T) {
	if testing.Short() {
		t.Skip("creates, builds and tests projects")
	}
	t.Run("web", func(t *testing.T) {
		dir := orgsProject(t, "web", "")
		for file, want := range map[string]string{
			"app/handlers/accounts.go": `const HomeURL = "/orgs/enter"`,
			"views/layout.templ":       "@mainNav()",
			".env.example":             "# ORGS_PERSONAL=true",
		} {
			if !strings.Contains(read(t, filepath.Join(dir, file)), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
		if !strings.Contains(read(t, filepath.Join(dir, "views/layout.templ")), `view.Flash(ctx, "error")`) {
			t.Error("the layout doesn't show error messages")
		}
		goIn(t, dir, nil, "vet", "./...")
		goIn(t, dir, nil, "test", "-count=1", "./...")
		// With account deletion on, the hooks take the user out of their
		// orgs, and keep an org's last owner (TestDeleteAccountLeavesOrgs
		// skips while it's off, as a new project has it).
		routes := filepath.Join(dir, "routes/auth.go")
		on := strings.Replace(read(t, routes), "AllowAccountDeletion: false", "AllowAccountDeletion: true", 1)
		if err := os.WriteFile(routes, []byte(on), 0o644); err != nil {
			t.Fatal(err)
		}
		c := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestDeleteAccountLeavesOrgs$", ".")
		c.Dir = dir
		if b, err := c.CombinedOutput(); err != nil || !strings.Contains(string(b), "--- PASS: TestDeleteAccountLeavesOrgs") {
			t.Errorf("account deletion: %v\n%s", err, b)
		}
	})
	t.Run("api", func(t *testing.T) {
		dir := orgsProject(t, "api", "")
		// The invitations' links go to the client app (AUTH_CLIENT_URL).
		for file, client := range map[string]string{".env.example": "http://localhost:5173", "deploy/production.env.example": "https://app.example.com"} {
			env := read(t, filepath.Join(dir, file))
			if !strings.Contains(env, "\nAUTH_CLIENT_URL="+client+"\n") || !strings.Contains(env, "\nORGS_INVITE_URL="+client+"/invitations#{token}\n") {
				t.Errorf("%s's ORGS_INVITE_URL:\n%s", file, env)
			}
		}
		if !strings.Contains(read(t, filepath.Join(dir, "openapi.json")), "/api/v1/orgs/{org}/members") {
			t.Error("openapi.json lacks the org endpoints")
		}
		goIn(t, dir, nil, "vet", "./...")
		goIn(t, dir, nil, "test", "-count=1", "./...")
	})
	t.Run("no personal orgs", func(t *testing.T) {
		dir := orgsProject(t, "web", "", "--no-personal")
		if !strings.Contains(read(t, filepath.Join(dir, ".env")), "\nORGS_PERSONAL=false\n") {
			t.Error(".env doesn't turn personal orgs off")
		}
		goIn(t, dir, nil, "test", "-count=1", "./...")
	})
}

// TestMakeOrgsWithAdmin checks make:orgs and make:admin in either order:
// one rbac.New, setupOrgs and setupAdmin both called, and the tests pass.
func TestMakeOrgsWithAdmin(t *testing.T) {
	if testing.Short() {
		t.Skip("creates, builds and tests projects")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, order := range [][]string{{"make:orgs", "make:admin"}, {"make:admin", "make:orgs"}} {
		t.Run(strings.Join(order, " then "), func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "team")
			if code, out, errOut := runCmd(t, "new", dir, "--replace", repo); code != 0 {
				t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
			}
			t.Chdir(dir)
			for _, cmd := range append([]string{"make:auth"}, order...) {
				if code, out, errOut := runCmd(t, cmd); code != 0 || strings.Contains(out, "Change by hand") {
					t.Fatalf("%s: %d\n%s\n%s", cmd, code, out, errOut)
				}
			}
			main := read(t, filepath.Join(dir, "main.go"))
			if !strings.Contains(main, "setupOrgs(app") || !strings.Contains(main, "setupAdmin(app") {
				t.Errorf("main.go doesn't call both:\n%s", main)
			}
			goIn(t, dir, nil, "test", "-count=1", "./...")
		})
	}
}

// TestMakeOrgsHandEdited checks make:orgs in a project whose files it
// edits were changed: it writes its own files, and lists the edits left
// to make by hand.
func TestMakeOrgsHandEdited(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds projects")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "team")
	if code, out, errOut := runCmd(t, "new", dir, "--replace", repo); code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(dir)
	if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	accounts := filepath.Join(dir, "app/handlers/accounts.go")
	edited := strings.Replace(read(t, accounts), `const HomeURL = "/dashboard"`, `const HomeURL = "/home"`, 1)
	if err := os.WriteFile(accounts, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runCmd(t, "make:orgs"); code != 0 || !strings.Contains(out, "Change by hand") ||
		!strings.Contains(out, "orgs.CreatePersonal(ctx, u.AuthID()") || strings.Contains(out, "updated app/handlers/accounts.go") {
		t.Fatalf("make:orgs: %d\n%s\n%s", code, out, errOut)
	}
	if read(t, accounts) != edited {
		t.Error("make:orgs changed the edited hooks")
	}
}

// TestMakeOrgsSPAHandEdited checks make:orgs in an API project whose
// SPA's layout and login were changed: it writes the org pages and their
// routes, and lists the nav and the landing to change by hand.
func TestMakeOrgsSPAHandEdited(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds projects")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "team")
	if code, out, errOut := runCmd(t, "new", dir, "--stack=api", "--frontend=react", "--skip-install", "--replace", repo); code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(dir)
	if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	for file, edit := range map[string][2]string{
		"frontend/src/Layout.tsx": {`<NavLink to="/" label={t('nav.home')} />`, `<NavLink to="/" label="Home" />`},
		"frontend/src/auth.tsx":   {"state?.from ?? '/account'", "state?.from ?? '/home'"},
	} {
		full := filepath.Join(dir, file)
		src := read(t, full)
		if !strings.Contains(src, edit[0]) {
			t.Fatalf("%s lacks %q", file, edit[0])
		}
		if err := os.WriteFile(full, []byte(strings.Replace(src, edit[0], edit[1], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code, out, errOut := runCmd(t, "make:orgs")
	if code != 0 || !strings.Contains(out, "frontend/src/Layout.tsx: <MainNav /> in the header's nav") ||
		!strings.Contains(out, "frontend/src/auth.tsx: GuestOnly sends") || !strings.Contains(out, "updated frontend/src/routes.tsx: the org pages' routes") ||
		!strings.Contains(out, "created frontend/src/pages/Org/Members.tsx") || strings.Contains(out, "updated frontend/src/Layout.tsx") {
		t.Fatalf("make:orgs: %d\n%s\n%s", code, out, errOut)
	}
}

// TestMakeOrgsWithoutHooks checks make:orgs in a project whose make:auth
// is from before v0.9, without app/handlers/accounts.go: it writes the
// file and lists the calls to add, and the project builds.
func TestMakeOrgsWithoutHooks(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds projects")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "team")
	if code, out, errOut := runCmd(t, "new", dir, "--replace", repo); code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(dir)
	if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	// make:auth before v0.9: no accounts.go (its calls stay, for the build).
	if err := os.Remove(filepath.Join(dir, "app/handlers/accounts.go")); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCmd(t, "make:orgs")
	if code != 0 || !strings.Contains(out, "created app/handlers/accounts.go") {
		t.Fatalf("make:orgs: %d\n%s\n%s", code, out, errOut)
	}
	for _, want := range []string{"if err := userCreated(ctx, u)", "if err := deletingUser(ctx, u)", "auth.WithDefaultHomeURL(handlers.HomeURL)", "auth_test.go"} {
		if !strings.Contains(out, want) {
			t.Errorf("make:orgs didn't say %q:\n%s", want, out)
		}
	}
	goIn(t, dir, nil, "vet", "./...")
}

// TestMakeOrgsServerDatabases runs the generated tests of a web and an
// API project on PostgreSQL and MySQL, in the databases of
// ANETOS_TEST_STACK_POSTGRES_URL and ANETOS_TEST_STACK_MYSQL_URL, which
// it empties first (CI's frontend job has them).
func TestMakeOrgsServerDatabases(t *testing.T) {
	if testing.Short() {
		t.Skip("creates, builds and tests projects")
	}
	for _, d := range []struct{ name, env string }{{"postgres", "ANETOS_TEST_STACK_POSTGRES_URL"}, {"mysql", "ANETOS_TEST_STACK_MYSQL_URL"}} {
		for _, stack := range []string{"web", "api"} {
			t.Run(d.name+"/"+stack, func(t *testing.T) {
				url := os.Getenv(d.env)
				if url == "" {
					t.Skip("set " + d.env + " to a database of its own, which the test empties")
				}
				dir := orgsProject(t, stack, d.name)
				// The environment's DB_URL wins over .env and .env.testing.
				goIn(t, dir, []string{"DB_URL=" + url}, "run", ".", "migrate:fresh")
				goIn(t, dir, []string{"DB_URL=" + url}, "test", "-count=1", "./...")
			})
		}
	}
}
