// SPDX-License-Identifier: Apache-2.0

package main

import (
	"debug/elf"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"anetos.dev/anetos/cli/internal/scaffold"
)

// TestNewProject creates a project against this checkout, adds code with
// the make commands, and checks that it builds, passes its test, and runs
// its commands. It downloads templ if the module cache doesn't have it.
func TestNewProject(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds a project")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "blog")
	code, out, errOut := runCmd(t, "new", dir, "--module", "example.com/blog", "--replace", repo)
	if code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	if !strings.Contains(out, "go tool templ generate") || !strings.Contains(out, "go run . migrate") {
		t.Errorf("output:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "views", "home_templ.go")); err != nil {
		t.Errorf("views not generated: %v", err)
	}

	t.Chdir(filepath.Join(dir, "app")) // make commands find the root
	for _, args := range [][]string{
		{"make:model", "Post", "--migration"},
		{"make:handler", "Posts"},
		{"make:middleware", "Admin"},
		{"make:agent", "Support"},
	} {
		if code, out, errOut := runCmd(t, args...); code != 0 {
			t.Fatalf("%v: %d\n%s\n%s", args, code, out, errOut)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "app", "models", "models_gen.go")); err != nil || !strings.Contains(string(b), "PostCols") {
		t.Errorf("models_gen.go: %v %s", err, b)
	}
	if code, _, _ := runCmd(t, "make:handler", "Posts"); code != 1 {
		t.Error("make:handler overwrote a file")
	}
	// Accounts: the generated code builds, and its tests (auth_test.go)
	// pass with the rest below.
	if code, out, errOut := runCmd(t, "make:auth"); code != 0 || !strings.Contains(out, "updated main.go: setup calls setupAuth") {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	if code, _, errOut := runCmd(t, "make:auth"); code != 1 || !strings.Contains(errOut, "exists") {
		t.Errorf("make:auth twice: %d %s", code, errOut)
	}
	if b := read(t, filepath.Join(dir, "views", "layout.templ")); !strings.Contains(b, "\t\t\t\t}\n\t\t\t\t@AccountMenu()\n\t\t\t}\n") {
		t.Errorf("make:auth didn't add AccountMenu to the layout:\n%s", b)
	}
	// Pages for three models: their tests (articles_test.go…) pass with
	// the rest below; each is routed and in the nav.
	for _, args := range [][]string{
		{"make:crud", "Article", "title:string", "body:text", "published:bool", "views:int", "rating:float", "due_on:date:optional", "contact:email:unique", "notes:text:optional"},
		// Names that were package names, keywords, initialisms or YAML's.
		{"make:crud", "APIKey", "name:string:unique", "true:bool", "null:string:optional"},
		// No required string: rows are #ID.
		{"make:crud", "View", "type:int", "range:float", "default:text:optional", "image_url:string:optional", "taken_on:date"},
	} {
		code, out, errOut := runCmd(t, args...)
		if code != 0 || !strings.Contains(out, "updated routes/web.go: Register calls ") || !strings.Contains(out, "updated views/layout.templ: the nav links to ") {
			t.Fatalf("%v: %d\n%s\n%s", args, code, out, errOut)
		}
	}
	if b := read(t, filepath.Join(dir, "routes", "web.go")); !strings.Contains(b, "\tArticles(pages) // anetos make:crud\n\tAPIKeys(pages)  // anetos make:crud\n\tViews(pages)    // anetos make:crud\n}") {
		t.Errorf("routes/web.go:\n%s", b)
	}
	// The nav marks the list's link on all its pages.
	navTest := "package main\n\nimport (\n\t\"testing\"\n\n\t\"anetos.dev/anetos/anetostest\"\n)\n\n" +
		"func TestNavCurrent(t *testing.T) {\n\tapp := anetostest.New(t, setup)\n" +
		"\tapp.Get(\"/articles/new\").AssertOK().AssertSee(`<a href=\"/articles\" aria-current=\"page\">`)\n" +
		"\tapp.Get(\"/api-keys\").AssertOK().AssertSee(`<a href=\"/api-keys\" aria-current=\"page\">`).AssertDontSee(`<a href=\"/articles\" aria-current`)\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "nav_test.go"), []byte(navTest), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		err  string
	}{
		{[]string{"make:crud", "Post", "title:string"}, "_create_posts_table.go exists"},
		{[]string{"make:crud", "Article", "title:string"}, "_create_articles_table.go exists"},
		{[]string{"make:crud", "Note", "title"}, "name:type"},
		{[]string{"make:crud", "Note", "title:uuid"}, "unknown type"},
		{[]string{"make:crud", "Note", "body:text:unique"}, "can't be unique"},
		{[]string{"make:crud", "Note", "id:int"}, "has it already"},
	} {
		if code, _, errOut := runCmd(t, c.args...); code != 1 || !strings.Contains(errOut, c.err) {
			t.Errorf("%v: %d %s", c.args, code, errOut)
		}
	}
	// The admin, with a resource for posts: it builds, and its test
	// (admin_test.go) passes with the rest below.
	if code, out, errOut := runCmd(t, "make:admin"); code != 0 || !strings.Contains(out, "updated main.go: setup calls setupAdmin") {
		t.Fatalf("make:admin: %d\n%s\n%s", code, out, errOut)
	}
	postGo := filepath.Join(dir, "app", "models", "post.go")
	post := strings.Replace(read(t, postGo), "\tdb.Model // id, created_at, updated_at\n",
		"\tdb.Model // id, created_at, updated_at\n\tTitle string `db:\"title\"`\n\tPublishedAt *time.Time `db:\"published_at\"`\n\tViews int `db:\"views\"`\n", 1)
	post = strings.Replace(post, `import "anetos.dev/anetos/db"`, "import (\n\t\"time\"\n\n\t\"anetos.dev/anetos/db\"\n)", 1)
	if err := os.WriteFile(postGo, []byte(post), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runCmd(t, "make:admin-resource", "Post"); code != 0 || !strings.Contains(out, "created app/admin/posts.go") {
		t.Fatalf("make:admin-resource: %d\n%s\n%s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, "generate"); code != 0 {
		t.Fatalf("gen: %d\n%s\n%s", code, out, errOut)
	}

	goRun := func(args ...string) string {
		t.Helper()
		c := exec.Command("go", args...)
		c.Dir = dir // go test: anetostest uses an in-memory database
		b, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("go %v: %v\n%s", args, err, b)
		}
		return string(b)
	}
	// anetos add, with the plugin from this checkout: --replace replaced
	// every module of the checkout.
	const postmark = "anetos.dev/anetos/plugins/postmark"
	if code, out, errOut := runCmd(t, "add", postmark); code != 0 ||
		!strings.Contains(out, "POSTMARK_WEBHOOK_USER, POSTMARK_WEBHOOK_PASSWORD") {
		t.Fatalf("add: %d\n%s\n%s", code, out, errOut)
	}
	if mod := read(t, filepath.Join(dir, "go.mod")); !regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(postmark) + ` v\S+$`).MatchString(mod) {
		t.Errorf("go.mod doesn't require the plugin directly:\n%s", mod)
	}
	if b, err := os.ReadFile(filepath.Join(dir, ".env.example")); err != nil ||
		!strings.Contains(string(b), "\n# postmark plugin\nPOSTMARK_WEBHOOK_USER=\nPOSTMARK_WEBHOOK_PASSWORD=\n") {
		t.Errorf(".env.example: %v\n%s", err, b)
	}
	if code, _, errOut := runCmd(t, "add", postmark); code != 1 || !strings.Contains(errOut, "already") {
		t.Errorf("add twice: %d %s", code, errOut)
	}
	if code, _, errOut := runCmd(t, "add", "example.com/nope@v1.0.0"); code != 1 || !strings.Contains(errOut, "as they were") {
		t.Errorf("add of a missing module: %d %s", code, errOut)
	}
	// A plugin the app refuses (here, for its version requirement) isn't
	// added.
	tooNew := filepath.Join(t.TempDir(), "toonew")
	for name, src := range map[string]string{
		"go.mod": "module example.com/toonew\n\ngo 1.26\n\nrequire anetos.dev/anetos v0.0.0-00010101000000-000000000000\n",
		"toonew.go": "package toonew\n\nimport \"anetos.dev/anetos/ext\"\n\n" +
			"type p struct{}\n\nfunc (p) Name() string     { return \"toonew\" }\nfunc (p) Requires() string { return \">= v9.0.0\" }\n\n" +
			"// Plugin needs Anetos 9.\nfunc Plugin() ext.Plugin { return p{} }\n",
	} {
		if err := os.MkdirAll(tooNew, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tooNew, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	goMod := read(t, filepath.Join(dir, "go.mod"))
	goRun("mod", "edit", "-replace", "example.com/toonew="+tooNew)
	goMod2 := read(t, filepath.Join(dir, "go.mod"))
	if code, _, errOut := runCmd(t, "add", "example.com/toonew@v0.0.0-00010101000000-000000000000"); code != 1 ||
		!strings.Contains(errOut, "requires Anetos >= v9.0.0") || !strings.Contains(errOut, "as they were") {
		t.Errorf("add of a plugin for Anetos 9: %d %s", code, errOut)
	}
	if got := read(t, filepath.Join(dir, "go.mod")); got != goMod2 {
		t.Errorf("go.mod changed:\n%s", got)
	}
	if strings.Contains(read(t, filepath.Join(dir, "plugins.go")), "toonew") {
		t.Error("plugins.go lists the refused plugin")
	}
	goRun("mod", "edit", "-dropreplace", "example.com/toonew")
	if got := read(t, filepath.Join(dir, "go.mod")); got != goMod {
		t.Errorf("go.mod after dropping the replace:\n%s", got)
	}

	// check: generate, build, vet, test (every generator's tests pass),
	// doctor and the security check, as JSON.
	code, out, errOut = runCmd(t, "check", "--json")
	var report struct {
		OK    bool
		Steps []checkStep
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != 0 || !report.OK || len(report.Steps) != 6 {
		t.Fatalf("check --json: %d %v\n%s\n%s", code, err, out, errOut)
	}
	if doc := report.Steps[4]; doc.Step != "doctor" || !regexp.MustCompile(`ok\s+agents`).MatchString(doc.Output) {
		t.Errorf("check's doctor step: %+v", doc)
	}
	if sec := report.Steps[5]; sec.Step != "security" || !sec.OK || !strings.Contains(sec.Output, "0 problems, 0 warnings") {
		t.Errorf("check's security step: %+v", sec)
	}
	if b := read(t, filepath.Join(dir, "AGENTS.md")); !strings.Contains(b, "go tool anetos check") || !strings.Contains(b, "The database is SQLite.") {
		t.Errorf("AGENTS.md:\n%s", b)
	}
	if b := read(t, filepath.Join(dir, ".mcp.json")); !strings.Contains(b, `"anetos"`) || !strings.Contains(b, `"mcp"`) {
		t.Errorf(".mcp.json:\n%s", b)
	}
	// The MCP server's tools that ask the app.
	cs := mcpSession(t, dir)
	if out, isErr := callTool(t, cs, "route_list", nil); isErr || !strings.Contains(out, `"name": "articles.index"`) || !strings.Contains(out, `"web.CSRF"`) {
		t.Errorf("route_list: %v\n%.500s", isErr, out)
	}
	if out, isErr := callTool(t, cs, "app_about", nil); isErr || !strings.Contains(out, `"APP_KEY": "(set)"`) {
		t.Errorf("app_about: %v\n%.500s", isErr, out)
	}
	if out, isErr := callTool(t, cs, "db_schema", nil); isErr || !strings.HasPrefix(out, "[") { // not migrated yet
		t.Errorf("db_schema: %v\n%.500s", isErr, out)
	}
	if out, isErr := callTool(t, cs, "model_list", nil); isErr || !strings.Contains(out, `"name": "Post"`) {
		t.Errorf("model_list: %v\n%.500s", isErr, out)
	}
	if out, isErr := callTool(t, cs, "doctor", nil); isErr || !strings.Contains(out, "Checking the project") {
		t.Errorf("doctor: %v\n%.500s", isErr, out)
	}
	if out, isErr := callTool(t, cs, "security_check", map[string]any{"level": "advanced"}); isErr || !strings.Contains(out, `"level": "advanced"`) {
		t.Errorf("security_check: %v\n%.500s", isErr, out)
	}
	// The production build: one static binary, at bin/blog by default.
	if code, out, errOut := runCmd(t, "build", "--version=v9.9.9"); code != 0 || !strings.Contains(out, "built bin/blog (") {
		t.Fatalf("build: %d\n%s\n%s", code, out, errOut)
	}
	bin := filepath.Join(dir, "bin", "blog")
	// For another system: the generators still run on this one.
	if code, out, errOut := runCmd(t, "build", "--target=linux/arm64", "-o", filepath.Join(dir, "bin", "blog-arm64")); code != 0 || !strings.Contains(out, "built bin/blog-arm64 (linux/arm64, ") {
		t.Fatalf("build --target=linux/arm64: %d\n%s\n%s", code, out, errOut)
	}
	if f, err := elf.Open(filepath.Join(dir, "bin", "blog-arm64")); err != nil || f.Machine != elf.EM_AARCH64 {
		t.Errorf("bin/blog-arm64: %v %v", err, f)
	} else {
		f.Close()
	}
	if code, out, errOut := runCmd(t, "build", "--target=windows/amd64"); code != 0 || !strings.Contains(out, "built bin/blog.exe (windows/amd64, ") {
		t.Fatalf("build --target=windows/amd64: %d\n%s\n%s", code, out, errOut)
	}
	app := func(args ...string) string {
		t.Helper()
		c := exec.Command(bin, args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "DB_NAME="+filepath.Join(dir, "app.db"))
		b, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, b)
		}
		return string(b)
	}
	if out := app("migrate"); !strings.Contains(out, "create_posts_table") || !strings.Contains(out, "create_postmark_suppressions") ||
		!strings.Contains(out, "create_users_table") || !strings.Contains(out, "create_api_tokens_table") {
		t.Errorf("migrate:\n%s", out)
	}
	// doctor: the app's checks, in production; and anetos doctor, with
	// the project's own, in development.
	c := exec.Command(bin, "doctor", "--strict")
	c.Dir = dir
	c.Env = append(os.Environ(), "DB_NAME="+filepath.Join(dir, "app.db"), "APP_ENV=production", "APP_DEBUG=false", "APP_URL=https://blog.acme.io", "MAIL_FROM_ADDRESS=hello@acme.io")
	b, err := c.CombinedOutput()
	if out := strings.Join(strings.Fields(string(b)), " "); err == nil || !strings.Contains(out, "Checking blog (APP_ENV=production).") ||
		!strings.Contains(out, "warning mail: MAIL_DRIVER=log in production") || !strings.Contains(out, "ok migrations") ||
		!strings.Contains(out, "ok session") || !strings.Contains(out, "0 problems, 1 warning") {
		t.Errorf("doctor --strict in production: %v\n%s", err, b)
	}
	// A new project with accounts, an admin and pages has nothing the
	// security check's basic rules find.
	if code, out, errOut := runCmd(t, "security:check", "--no-vuln"); code != 0 || !strings.Contains(out, "0 problems, 0 warnings") {
		t.Errorf("security:check: %d\n%s\n%s", code, out, errOut)
	}
	// With --url, the running site's checks join the report (a stand-in
	// site, without the security headers).
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<h1>Blog</h1>")) }))
	defer site.Close()
	if code, out, errOut := runCmd(t, "security:check", "--no-vuln", "--url="+site.URL+"/", "--format=json"); code != 0 ||
		!strings.Contains(out, `"where": "X-Content-Type-Options"`) || !strings.Contains(out, `"rule": "live.headers"`) {
		t.Errorf("security:check --url: %d\n%s\n%s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, "doctor"); code != 0 || !strings.Contains(out, "Checking the project (Anetos ") ||
		!regexp.MustCompile(`ok\s+\.env`).MatchString(out) || !strings.Contains(out, "Checking blog (APP_ENV=development).") {
		t.Errorf("anetos doctor: %d\n%s\n%s", code, out, errOut)
	}
	if err := os.Chmod(filepath.Join(dir, ".env"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runCmd(t, "doctor", "--strict"); code != 1 || !strings.Contains(out, "warning  .env: other users of this machine can read it") {
		t.Errorf("anetos doctor --strict with a readable .env: %d\n%s\n%s", code, out, errOut)
	}
	if out := app("route:list"); !regexp.MustCompile(`GET\s+/\s+home`).MatchString(out) ||
		!regexp.MustCompile(`DELETE\s+/api-keys/\{id\}\s+api-keys\.delete`).MatchString(out) ||
		!regexp.MustCompile(`GET\s+/admin/posts/\{id\}/edit\s+admin\.posts\.edit`).MatchString(out) {
		t.Errorf("route:list:\n%s", out)
	}
	if out := app("version"); !strings.HasPrefix(out, "blog v9.9.9\nAnetos ") {
		t.Errorf("version:\n%s", out)
	}
	// version needs no settings: main prints it before setup (outside
	// the project, without its .env and APP_KEY).
	c = exec.Command(bin, "version")
	c.Dir = t.TempDir()
	c.Env = append(os.Environ(), "APP_ENV=production", "APP_KEY=")
	if b, err := c.CombinedOutput(); err != nil || !strings.HasPrefix(string(b), "blog v9.9.9\n") {
		t.Errorf("version without settings: %v\n%s", err, b)
	}
	if out := app("help"); !strings.Contains(out, "migrate:status") || !strings.Contains(out, "serve") {
		t.Errorf("help:\n%s", out)
	}
	// Every key the pages use is in the catalogs (locale:check reads the
	// source from the project's folder).
	if out := app("locale:check"); !strings.Contains(out, "locale:check: en OK") {
		t.Errorf("locale:check:\n%s", out)
	}
	if out := app("schedule:list"); !strings.Contains(out, "No scheduled tasks.") {
		t.Errorf("schedule:list:\n%s", out)
	}
	if out := app("plugin:list"); !regexp.MustCompile(`postmark\s.*\s/postmark\s+config, migrations`).MatchString(out) {
		t.Errorf("plugin:list:\n%s", out)
	}
	if out := app("postmark:suppressions"); !strings.Contains(out, "No suppressed addresses.") {
		t.Errorf("postmark:suppressions:\n%s", out)
	}

	if code, out, errOut := runCmd(t, "remove", postmark); code != 0 || !strings.Contains(out, "Removed") {
		t.Fatalf("remove: %d\n%s\n%s", code, out, errOut)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "plugins.go")); err != nil || strings.Contains(string(b), "postmark") {
		t.Errorf("plugins.go after remove: %v\n%s", err, b)
	}
	if code, _, errOut := runCmd(t, "remove", postmark); code != 1 || !strings.Contains(errOut, "isn't in plugins.go") {
		t.Errorf("remove twice: %d %s", code, errOut)
	}
}

// TestNewAPIProject creates an API project (--stack=api) against this
// checkout: it builds, passes its tests, has no views or sessions, and
// the generators of pages refuse in it. PostgreSQL and MySQL projects
// build too.
func TestNewAPIProject(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds a project")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCmd(t, "new", filepath.Join(t.TempDir(), "x"), "--stack=api", "--css=none", "--skip-install"); code != 1 || !strings.Contains(errOut, "--css is for the web stack") {
		t.Errorf("--stack=api --css=none: %d %s", code, errOut)
	}
	if code, _, errOut := runCmd(t, "new", filepath.Join(t.TempDir(), "x"), "--stack=solid", "--skip-install"); code != 1 || !strings.Contains(errOut, "--stack must be one of web, api") {
		t.Errorf("--stack=solid: %d %s", code, errOut)
	}
	dir := filepath.Join(t.TempDir(), "shop")
	code, out, errOut := runCmd(t, "new", dir, "--module", "example.com/shop", "--stack=api", "--replace", repo)
	if code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	if strings.Contains(out, "templ") || !strings.Contains(out, "http://localhost:8080/api/v1") || !strings.Contains(out, "go run . openapi") {
		t.Errorf("output:\n%s", out)
	}
	if spec := read(t, filepath.Join(dir, "openapi.json")); !strings.Contains(spec, `"operationId": "api.welcome"`) {
		t.Errorf("openapi.json:\n%s", spec)
	}
	for _, no := range []string{"views", "public", "routes/web.go"} {
		if _, err := os.Stat(filepath.Join(dir, no)); err == nil {
			t.Errorf("an API project has %s", no)
		}
	}
	if mod := read(t, filepath.Join(dir, "go.mod")); strings.Contains(mod, "github.com/a-h/templ") {
		t.Errorf("go.mod:\n%s", mod)
	}

	t.Chdir(dir)
	if code, out, errOut := runCmd(t, "make:handler", "Orders"); code != 0 || !strings.Contains(out, "created app/handlers/orders.go") {
		t.Fatalf("make:handler: %d\n%s\n%s", code, out, errOut)
	}
	// A resource's JSON endpoints: their test (products_test.go) passes
	// with the rest below.
	if code, out, errOut := runCmd(t, "make:crud", "Product", "name:string:unique", "price:float", "stock:int", "launch_on:date:optional"); code != 0 ||
		!strings.Contains(out, "updated routes/api.go: Register calls Products(api)") || strings.Contains(out, "templ") ||
		!strings.Contains(out, "Updated openapi.json") {
		t.Fatalf("make:crud: %d\n%s\n%s", code, out, errOut)
	}
	if code, _, errOut := runCmd(t, "make:admin"); code != 1 || !strings.Contains(errOut, "the admin is for web projects") {
		t.Errorf("make:admin: %d %s", code, errOut)
	}
	// The API's accounts: their tests (auth_test.go) pass with the rest
	// below.
	if code, out, errOut := runCmd(t, "make:auth"); code != 0 || !strings.Contains(out, "updated main.go: setup calls setupAuth") ||
		!strings.Contains(out, "updated .env: AUTH_CLIENT_URL") || strings.Contains(out, "templ") || !strings.Contains(out, "Updated openapi.json") {
		t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
	}
	// The API's routes and code pass the basic rules; at the advanced
	// level, make:crud's endpoints, which don't ask for a login, are
	// pointed out (route.api-auth), and make:auth's aren't; so are its
	// handlers that load a product by ID without an access check
	// (source.owner, from the tool's rules about the code).
	if code, out, errOut := runCmd(t, "security:check", "--no-vuln"); code != 0 || !strings.Contains(out, "0 problems, 0 warnings") {
		t.Errorf("security:check: %d\n%s\n%s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, "security:check", "--no-vuln", "--level=advanced", "--format=json"); code != 0 || !strings.Contains(out, `"where": "POST /api/v1/products"`) ||
		strings.Contains(out, "/api/v1/register") || !strings.Contains(out, `"where": "app/handlers.Products.Show"`) {
		t.Errorf("security:check --level=advanced: %d\n%s\n%s", code, out, errOut)
	}
	goRun := func(args ...string) string {
		t.Helper()
		c := exec.Command("go", args...)
		c.Dir = dir
		b, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("go %v: %v\n%s", args, err, b)
		}
		return string(b)
	}
	goRun("vet", "./...")
	if out := goRun("test", "-v", "."); !strings.Contains(out, "--- PASS: TestWelcome") || !strings.Contains(out, "--- PASS: TestNotFound") ||
		!strings.Contains(out, "--- PASS: TestTwoFactor") || !strings.Contains(out, "--- PASS: TestChangePassword") ||
		!strings.Contains(out, "--- PASS: TestProducts") || !strings.Contains(out, "--- PASS: TestOpenAPI") {
		t.Errorf("go test:\n%s", out)
	}
	if code, out, errOut := runCmd(t, "build"); code != 0 || !strings.Contains(out, "built bin/shop (") {
		t.Fatalf("build: %d\n%s\n%s", code, out, errOut)
	}
	app := func(args ...string) string {
		t.Helper()
		c := exec.Command(filepath.Join(dir, "bin", "shop"), args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "DB_NAME="+filepath.Join(dir, "app.db"))
		b, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, b)
		}
		return string(b)
	}
	if out := app("migrate"); !strings.Contains(out, "create_jobs_tables") || !strings.Contains(out, "create_users_table") ||
		!strings.Contains(out, "create_api_tokens_table") || strings.Contains(out, "sessions") {
		t.Errorf("migrate:\n%s", out)
	}
	if out := app("route:list"); !regexp.MustCompile(`GET\s+/api/v1\s+api\.welcome`).MatchString(out) ||
		!regexp.MustCompile(`POST\s+/api/v1/login/two-factor\s+api\.login\.two-factor`).MatchString(out) ||
		!regexp.MustCompile(`DELETE\s+/api/v1/products/\{id\}\s+api\.products\.delete`).MatchString(out) {
		t.Errorf("route:list:\n%s", out)
	}
	// The API's description is up to date, and has the accounts' and the
	// products' operations.
	if out := app("openapi", "--check"); !strings.Contains(out, "openapi.json is up to date") {
		t.Errorf("openapi --check:\n%s", out)
	}
	if spec := read(t, filepath.Join(dir, "openapi.json")); !strings.Contains(spec, `"operationId": "api.products.create"`) ||
		!strings.Contains(spec, `"operationId": "api.tokens.create"`) || !strings.Contains(spec, `"bearer": [`) {
		t.Errorf("openapi.json:\n%s", spec)
	}
	if out := app("locale:check"); !strings.Contains(out, "locale:check: en OK") {
		t.Errorf("locale:check:\n%s", out)
	}
	// make:auth's sessions are its SPA's (HTTP_SPA_ORIGINS): checked, and
	// fine as they are.
	if out := app("doctor"); !strings.Contains(out, "ok  session") || !strings.Contains(out, "0 problems, 0 warnings") {
		t.Errorf("doctor:\n%s", out)
	}

	for _, d := range []string{"postgres", "mysql"} {
		t.Run(d, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "shop-"+d)
			if code, out, errOut := runCmd(t, "new", dir, "--db", d, "--stack=api", "--replace", repo); code != 0 {
				t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
			}
			t.Chdir(dir)
			if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
				t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
			}
			c := exec.Command("go", "vet", "./...")
			c.Dir = dir
			if b, err := c.CombinedOutput(); err != nil {
				t.Fatalf("go vet: %v\n%s", err, b)
			}
		})
	}
}

// TestNewProjectKits builds a project made with --css=none, whose
// views/ui writes plain HTML, with make:crud's and make:auth's pages:
// they call the same components as with the starter theme (design D292).
// Then css:use switches it to each other kit, with which the same pages
// build and pass their tests (design D298, D304).
func TestNewProjectKits(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds a project")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	kitCSS, err := os.ReadFile(filepath.Join(repo, "cli", "internal", "scaffold", "templates", "kits", "tailwind", "public", "static", "app.css"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "plain")
	if code, out, errOut := runCmd(t, "new", dir, "--css=none", "--replace", repo); code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	t.Chdir(dir)
	for _, args := range [][]string{
		{"make:crud", "Product", "name:string", "price:float", "in_stock:bool", "notes:text:optional"},
		{"make:auth"},
	} {
		if code, out, errOut := runCmd(t, args...); code != 0 {
			t.Fatalf("%v: %d\n%s\n%s", args, code, out, errOut)
		}
	}
	if b := read(t, filepath.Join(dir, "views", "ui", "page.templ")); strings.Contains(b, "class=") {
		t.Errorf("--css=none's views/ui has classes:\n%s", b)
	}
	goIn := func(args ...string) {
		t.Helper()
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	// The layout's language switcher, with each kit below: links to the
	// page in the other languages, none with one (design D390).
	switcher := `package main

import (
	"testing"

	"anetos.dev/anetos/anetostest"
)

func TestLanguageSwitcher(t *testing.T) {
	two := anetostest.New(t, setup, anetostest.Env(map[string]string{"APP_LOCALES": "en,fr"}))
	two.WithHeader("Accept", "text/html").Get("/").AssertOK().
		AssertSee(` + "`" + `aria-label="Languages"` + "`" + `, ` + "`" + `href="/?locale=fr" hreflang="fr" lang="fr"` + "`" + `).
		AssertDontSee(` + "`" + `hreflang="en"` + "`" + `)
	one := anetostest.New(t, setup)
	one.Get("/").AssertOK().AssertDontSee(` + "`" + `aria-label="Languages"` + "`" + `)
}
`
	if err := os.WriteFile(filepath.Join(dir, "switcher_test.go"), []byte(switcher), 0o644); err != nil {
		t.Fatal(err)
	}
	goIn("test", "./...")
	if os.Getenv("ANETOS_TEST_TAILWIND") != "1" {
		t.Setenv("ANETOS_TAILWIND", filepath.Join(dir, "no-tailwind")) // css:use goes on without it
	}
	// css:use switches the project to each kit; the same pages build and
	// pass their tests with each (design D298, D304).
	for _, kit := range slices.Concat(scaffold.Kits[2:], []string{"anetos"}) {
		code, out, errOut := runCmd(t, "css:use", kit)
		if code != 0 {
			t.Fatalf("css:use %s: %d\n%s\n%s", kit, code, out, errOut)
		}
		if code, out, _ := runCmd(t, "css:use"); code != 0 || !strings.HasPrefix(out, kit+" ") {
			t.Errorf("css:use: %d %q", code, out)
		}
		goIn("test", "./...") // css:use built it; go test vets it too
		if kit == "tailwind" && os.Getenv("ANETOS_TEST_TAILWIND") == "1" {
			// The pages add no classes: Tailwind compiles the stylesheet
			// the kit carries (design D301).
			if css := read(t, filepath.Join(dir, "public", "static", "app.css")); css != string(kitCSS) {
				t.Errorf("Tailwind writes another app.css (%d bytes) than the kit's (%d) for the pages of make:crud and make:auth", len(css), len(kitCSS))
			}
		}
	}
	// The round trip ends with the starter theme's files, as anetos new
	// writes them.
	fresh := filepath.Join(t.TempDir(), "plain")
	if code, out, errOut := runCmd(t, "new", fresh, "--skip-install", "--replace", repo); code != 0 {
		t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
	}
	for _, f := range []string{"views/ui/shell.templ", "views/ui/classes.go", "public/static/app.css", "views/ui/css.json"} {
		if read(t, filepath.Join(dir, f)) != read(t, filepath.Join(fresh, f)) {
			t.Errorf("after css:use anetos, %s isn't a new project's", f)
		}
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// make:auth's and make:crud's code compiles in PostgreSQL and MySQL projects too (their
// tests need a server, so they only build here).
func TestMakeAuthServerDatabases(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds projects")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"postgres", "mysql"} {
		t.Run(d, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "shop-"+d)
			if code, out, errOut := runCmd(t, "new", dir, "--module", "example.com/my.shop-"+d, "--db", d, "--replace", repo); code != 0 {
				t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
			}
			t.Chdir(dir)
			if code, out, errOut := runCmd(t, "make:auth"); code != 0 {
				t.Fatalf("make:auth: %d\n%s\n%s", code, out, errOut)
			}
			if code, out, errOut := runCmd(t, "make:crud", "Product", "name:string:unique", "price:float", "stock:int", "on_sale:bool", "launch_on:date:optional", "notes:text:optional"); code != 0 {
				t.Fatalf("make:crud: %d\n%s\n%s", code, out, errOut)
			}
			c := exec.Command("go", "vet", "./...")
			c.Dir = dir
			if b, err := c.CombinedOutput(); err != nil {
				t.Fatalf("go vet: %v\n%s", err, b)
			}
		})
	}
}

// TestInstallStepsVersion checks that a project gets the core, its
// driver and the tool at one version, the tool's own: every module is
// released with the same version (design D319).
func TestInstallStepsVersion(t *testing.T) {
	for _, c := range []struct{ tool, want string }{
		{"v0.5.0", "v0.5.0"},
		{"v0.5.0-rc.1", "v0.5.0-rc.1"},
		{"v0.5.0-rehearsal.20261011120000.5", "v0.5.0-rehearsal.20261011120000.5"},
		{"(devel)", "latest"},
		{"v0.0.0", "latest"},
		{"v0.0.0-00010101000000-000000000000", "latest"},
		{"v0.0.0-20261011120000-abcdefabcdef", "latest"},
		{"v0.5.0-rc.1.0.20261011120000-abcdefabcdef", "latest"},
		{"v0.4.1-0.20261011120000-abcdefabcdef", "latest"},
	} {
		if got := releaseVersion(c.tool); got != c.want {
			t.Errorf("releaseVersion(%q) = %q, want %q", c.tool, got, c.want)
		}
	}
	defer func(f func() string) { toolVersion = f }(toolVersion)
	toolVersion = func() string { return "v0.5.0-rc.1" }
	v := anetosVersion()
	if v != "v0.5.0-rc.1" {
		t.Fatalf("anetosVersion = %q", v)
	}
	steps := installSteps("postgres", "web", false, false)
	want := [][]string{
		{"get", "anetos.dev/anetos@" + v, "anetos.dev/anetos/drivers/postgres@" + v},
		{"get", "-tool", "anetos.dev/anetos/cli/cmd/anetos@" + v},
	}
	if len(steps) < 2 || !slices.Equal(steps[0], want[0]) || !slices.Equal(steps[1], want[1]) {
		t.Errorf("installSteps = %q, want it to start with %q", steps, want)
	}
	for _, s := range installSteps("sqlite", "api", true, false) {
		if s[0] == "get" && strings.HasPrefix(s[len(s)-1], "anetos.dev/") {
			t.Errorf("with --replace: %q", s)
		}
		if slices.Equal(s, []string{"run", ".", "types"}) {
			t.Errorf("types without a frontend: %q", s)
		}
	}
	// An API project's SPA: its client, after openapi.json.
	if steps := installSteps("sqlite", "api", true, true); !slices.Equal(steps[len(steps)-2], []string{"run", ".", "openapi"}) ||
		!slices.Equal(steps[len(steps)-1], []string{"run", ".", "types"}) {
		t.Errorf("api with --vite: %q", steps)
	}
}
