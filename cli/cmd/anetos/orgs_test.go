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
			if o, a := strings.Index(main, "setupOrgs(app"), strings.Index(main, "setupAdmin(app"); o < 0 || a < 0 || o > a {
				t.Errorf("main.go doesn't call setupOrgs, then setupAdmin:\n%s", main)
			}
			// The admin has the orgs pages, and the app one rbac.New.
			admin, orgsGo := read(t, filepath.Join(dir, "admin.go")), read(t, filepath.Join(dir, "orgs.go"))
			if !strings.Contains(admin, "admin.Orgs(p)") {
				t.Errorf("admin.go doesn't add the orgs pages:\n%s", admin)
			}
			if n := strings.Count(admin+orgsGo+main, "rbac.New("); n != 1 {
				t.Errorf("%d calls of rbac.New", n)
			}
			if order[0] == "make:admin" && !strings.Contains(orgsGo, `{Name: "admin", Title: "Administrator", Super: true}`) {
				t.Errorf("setupOrgs lost make:admin's role:\n%s", orgsGo)
			}
			// An org kind in the admin: staff see its records and the orgs.
			for _, args := range [][]string{{"make:crud", "Project", "name:string", "--org"}, {"make:admin-resource", "Project"}} {
				if code, out, errOut := runCmd(t, args...); code != 0 {
					t.Fatalf("%s: %d\n%s\n%s", args[0], code, out, errOut)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "admin_orgs_test.go"), []byte(adminOrgsTest), 0o644); err != nil {
				t.Fatal(err)
			}
			goIn(t, dir, nil, "test", "-count=1", "./...")
		})
	}
}

// TestMakeOrgsAfterChangedAdmin checks make:orgs after make:admin when
// main.go or admin.go changed: setupOrgs sets up the roles either way,
// and the steps it prints, once made, give an app that builds and passes
// its tests.
func TestMakeOrgsAfterChangedAdmin(t *testing.T) {
	if testing.Short() {
		t.Skip("creates, builds and tests projects")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(t.TempDir(), "team")
	if code, out, errOut := runCmd(t, "new", base, "--replace", repo); code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(base)
	for _, cmd := range []string{"make:auth", "make:admin"} {
		if code, out, errOut := runCmd(t, cmd); code != 0 {
			t.Fatalf("%s: %d\n%s\n%s", cmd, code, out, errOut)
		}
	}
	const setupAdmin = "\tif err := setupAdmin(app, srv.Router(), sessions, a); err != nil {\n"
	const setupOrgs = "\tif _, err := setupOrgs(app, srv.Router(), sessions, a); err != nil {\n\t\treturn nil, err\n\t}\n"
	edit := func(t *testing.T, file, old, new string) {
		t.Helper()
		src := read(t, file)
		if !strings.Contains(src, old) {
			t.Fatalf("%s lacks %q", file, old)
		}
		if err := os.WriteFile(file, []byte(strings.Replace(src, old, new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	copyTo := func(t *testing.T, name string) string {
		t.Helper()
		dir := filepath.Join(filepath.Dir(base), name)
		if err := os.CopyFS(dir, os.DirFS(base)); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		return dir
	}

	t.Run("main.go changed", func(t *testing.T) {
		dir := copyTo(t, "main-changed")
		edit(t, "main.go", "\t// The admin interface (anetos make:admin) at ADMIN_PATH (/admin).\n", "\t// The admin.\n")
		code, out, errOut := runCmd(t, "make:orgs")
		if code != 0 || !strings.Contains(out, "call setupOrgs (orgs.go) before setupAdmin") || strings.Contains(out, "updated main.go: setup calls setupOrgs") {
			t.Fatalf("make:orgs: %d\n%s\n%s", code, out, errOut)
		}
		if admin := read(t, "admin.go"); strings.Contains(admin, "rbac.New(") || !strings.Contains(admin, "admin.Orgs(p)") {
			t.Errorf("admin.go:\n%s", admin)
		}
		edit(t, "main.go", setupAdmin, setupOrgs+setupAdmin)
		goIn(t, dir, nil, "test", "-count=1", ".")
	})

	t.Run("admin.go changed", func(t *testing.T) {
		dir := copyTo(t, "admin-changed")
		edit(t, "admin.go", `{{Name: "admin", Title: "Administrator", Super: true}}`,
			`{{Name: "admin", Title: "Administrator", Super: true}, {Name: "support", Title: "Support"}}`)
		before := read(t, "admin.go")
		code, out, errOut := runCmd(t, "make:orgs")
		if code != 0 || !strings.Contains(out, "remove its rbac.New") || !strings.Contains(out, "before setupAdmin") ||
			!strings.Contains(out, "admin.Orgs(p)") || strings.Contains(out, "call setupOrgs after it") {
			t.Fatalf("make:orgs: %d\n%s\n%s", code, out, errOut)
		}
		if read(t, "admin.go") != before {
			t.Error("make:orgs changed the changed admin.go")
		}
		if !strings.Contains(read(t, "orgs.go"), `{Name: "admin", Title: "Administrator", Super: true}`) {
			t.Error("setupOrgs doesn't set up the admin role")
		}
		// The printed steps: the roles out of setupAdmin, setupOrgs first,
		// the orgs pages.
		admin := read(t, "admin.go")
		start := strings.Index(admin, "\t// Roles and permissions")
		end := strings.Index(admin, "\tp, err := admin.New(")
		if start < 0 || end < start {
			t.Fatalf("admin.go:\n%s", admin)
		}
		admin = admin[:start] + admin[end:]
		admin = strings.Replace(admin, "\t\"anetos.dev/anetos/auth/rbac\"\n\t\"anetos.dev/anetos/db/migrate\"\n", "", 1)
		admin = strings.Replace(admin, "\tif err := admin.Roles(p); err != nil {\n\t\treturn err\n\t}\n",
			"\tif err := admin.Roles(p); err != nil {\n\t\treturn err\n\t}\n\tif err := admin.Orgs(p); err != nil {\n\t\treturn err\n\t}\n", 1)
		if err := os.WriteFile("admin.go", []byte(admin), 0o644); err != nil {
			t.Fatal(err)
		}
		edit(t, "main.go", setupAdmin, setupOrgs+setupAdmin)
		goIn(t, dir, nil, "test", "-count=1", ".")
	})
}

// adminOrgsTest is a test TestMakeOrgsWithAdmin adds to the project:
// staff holding orgs.EnterAny see an org's projects and the orgs.
const adminOrgsTest = `package main

import (
	"testing"
	"time"

	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/orgs"

	"team/app/models"
)

func TestAdminOrgs(t *testing.T) {
	app := authRegister(t)
	ctx := app.Context()
	ada, err := db.Query[models.User](ctx).Where(models.UserCols.Email.Eq("ada@example.com")).First()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Query[models.User](ctx).WhereKeys(ada.ID).Update(db.C("email_verified_at").Set(time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	if err := rbac.Grant(ctx, ada.AuthID(), rbac.Global, "admin.access", "admin.projects.view", "admin.projects.create", "admin.orgs.view", orgs.EnterAny); err != nil {
		t.Fatal(err)
	}
	acme, err := orgs.Create(orgs.As(ctx, nil, ada.AuthID()), "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(orgs.In(ctx, acme), &models.Project{Name: "Rocket"}); err != nil {
		t.Fatal(err)
	}
	app.Get("/admin/projects").AssertOK().AssertSee("Rocket", "Acme")
	app.Get("/admin/projects/new").AssertOK().AssertSee("which organization?")
	app.Get("/admin/orgs").AssertOK().AssertSee("Acme")
}
`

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
