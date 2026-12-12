// SPDX-License-Identifier: Apache-2.0

package secscan

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"anetos.dev/anetos/cli/internal/testmod"
)

// Keys in the forms the search knows, made when the tests run: written
// whole, they'd stop a push to GitHub (push protection) as real keys do.
const (
	fakeStripe = "sk_" + "live_" + "4eC39HqLyjWDarjtT1zdp7dc"
	fakeAWS    = "AKIA" + "IOSFODNN7EXAMPL" // + E: AWS's example key
)

func TestSecrets(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("config/keys.go", "package config\n\nconst stripeKey = \""+fakeStripe+"\"\nvar apiToken = \"q8Zt3LmP0vW7xKc2RbN9\"\nvar name = \"a long ordinary name here\"\n")
	// Code that looks like an assignment of a secret, and isn't.
	write("app/code.go", "package app\n\n"+
		"secret := sha256.Sum256([]byte(key))\n"+
		"tokenHash := base64.RawURLEncoding.EncodeToString(sum[:])\n"+
		"secretKey := hkdf.Expand(sha256.New, master, info2)\n"+
		"apiKey := cfg.Services.Stripe2Key\n"+
		"csrfToken := web.CSRFToken(ctx1)\n"+
		"tokens := strings.Fields(input2)\n"+
		"PasswordHash: hash.Argon2id(p),\n"+
		"cfg := map[string]string{\"tokenizer\": \"bert-base-uncased-v2\"}\n"+
		"user := User{PasswordHash: \"$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy\"}\n"+
		"inviteToken := \"3f2b8c1e-9a4d-4e6f-8b2a-1c3d5e7f9a0b\"\n"+
		"awsDocs := \""+fakeAWS+"E\"\n")
	write("deploy/values.yaml", "db:\n  password: \"Xr7pQ2mZ9wL4tK8v\"\n  user: anetos\nclient_secret: your-client-secret-here\n")
	write(".env", "APP_KEY=base64:c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0MTI=\nAWS="+fakeAWS+"A\n")
	write("main_test.go", "package main\n\nconst key = \""+fakeAWS+"A\"\n")
	write("node_modules/x/index.js", "const k = '"+fakeAWS+"A'\n")
	write("keys/id_rsa.example", "-----BEGIN RSA PRIVATE KEY-----\n")
	got, err := secrets(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"config/keys.go:3":      "problem",
		"config/keys.go:4":      "warning",
		"deploy/values.yaml:2":  "warning",
		"keys/id_rsa.example:1": "problem",
	}
	seen := map[string]string{}
	for _, f := range got {
		seen[f.File+":"+strconv.Itoa(f.Line)] = f.Severity
		if strings.Contains(f.Message, "4eC39HqLyjWD") || strings.Contains(f.Message, "Xr7pQ2mZ9w") {
			t.Errorf("the secret isn't masked: %s", f.Message)
		}
	}
	for at, sev := range want {
		if seen[at] != sev {
			t.Errorf("%s: %q, want %s (all: %v)", at, seen[at], sev, seen)
		}
	}
	if len(seen) != len(want) {
		t.Errorf("findings: %v", seen)
	}
}

func TestTemplLine(t *testing.T) {
	dir := t.TempDir()
	gen := filepath.Join(dir, "page_templ.go")
	g := "package views\n\nfunc a() {\n\treturn templ.Error{Err: err, FileName: `views/page.templ`, Line: 4, Col: 2}\n}\n\nfunc b() {\n\t_ = templ.Raw(p.Bio).Render(ctx, w)\n}\n"
	if err := os.WriteFile(gen, []byte(g), 0o644); err != nil {
		t.Fatal(err)
	}
	src := "package views\n\ntempl Page(p P) {\n\t<h1>{ p.Name }</h1>\n\t@templ.Raw(p.Head)\n\t@templ.Raw(p.Bio)\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "page.templ"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	start := strings.Index(g, "templ.Raw(p.Bio)")
	file, line := templLine(gen, start, start+len("templ.Raw(p.Bio)"), 8)
	if filepath.Base(file) != "page.templ" || line != 6 {
		t.Errorf("templLine = %s:%d, want page.templ:6", file, line)
	}
}

func TestVulnFindings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/shop\n\ngo 1.26\n\nrequire (\n\tgolang.org/x/net v0.50.0\n\tgithub.com/x/y v1.0.0\n)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stream := `{"config":{"protocol_version":"v1.0.0"}}
{"osv":{"id":"GO-2026-0001","summary":"Panic in http2 frames."}}
{"osv":{"id":"GO-2026-0002","summary":"Bad parse."}}
{"finding":{"osv":"GO-2026-0001","fixed_version":"v0.60.0","trace":[{"module":"golang.org/x/net","version":"v0.50.0","package":"golang.org/x/net/http2"}]}}
{"finding":{"osv":"GO-2026-0001","fixed_version":"v0.60.0","trace":[{"module":"golang.org/x/net","version":"v0.50.0","package":"golang.org/x/net/http2","function":"ReadFrame","receiver":"*Framer","position":{"filename":"http2/frame.go","line":500}},{"module":"golang.org/x/net","version":"v0.50.0","package":"golang.org/x/net/http2","function":"serve","position":{"filename":"http2/server.go","line":90}},{"module":"example.com/shop","package":"example.com/shop/app","function":"Serve","position":{"filename":"app/serve.go","line":12}},{"module":"example.com/shop","package":"example.com/shop","function":"main","position":{"filename":"main.go","line":7}}]}}
{"finding":{"osv":"GO-2026-0002","fixed_version":"v1.27.3","trace":[{"module":"stdlib","version":"v1.27.1","package":"net/url"}]}}
{"finding":{"osv":"GO-2026-0003","trace":[{"module":"github.com/x/y","version":"v1.0.0"}]}}
`
	got := vulnFindings(strings.NewReader(stream), dir)
	if len(got) != 2 {
		t.Fatalf("findings: %+v", got)
	}
	called, imported := got[0], got[1]
	if called.Severity != "problem" || called.File != "app/serve.go" || called.Line != 12 || !strings.Contains(called.Message, "Framer.ReadFrame") ||
		!strings.Contains(called.Message, "go get golang.org/x/net@v0.60.0") || !strings.Contains(called.Message, "Panic in http2 frames") {
		t.Errorf("called: %+v", called)
	}
	if imported.Severity != "note" || imported.File != "go.mod" || imported.Line != 3 || !strings.Contains(imported.Message, "Go 1.27.3 or later") {
		t.Errorf("imported: %+v", imported)
	}
}

// TestRulesDocumented checks that every rule has its section in the
// guide, where reports link to.
func TestRulesDocumented(t *testing.T) {
	guide, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "site", "guides", "security-check.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range ruleList(Advanced) {
		if !strings.Contains(string(guide), "\n### `"+r.ID+"`\n") {
			t.Errorf("rule %s has no section in docs/site/guides/security-check.md", r.ID)
		}
		if !strings.HasSuffix(r.Docs, "#"+strings.ReplaceAll(r.ID, ".", "")) || r.Summary == "" || r.OWASP == "" {
			t.Errorf("rule %+v", r)
		}
	}
	if n := len(ruleList(Basic)); n != 15 {
		t.Errorf("%d basic rules, want 15", n)
	}
}

// TestScan runs the rules on a module that uses the real core: a
// handler's SQL from the request, a key in a file, and an advanced rule
// left out at the basic level.
func TestScan(t *testing.T) {
	if testing.Short() {
		t.Skip("loads packages")
	}
	dir := t.TempDir()
	core, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	goMod, goSum, err := testmod.Files(core)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod": goMod, "go.sum": goSum,
		"main.go": `package main

import (
	"context"
	"net/http"
	"os"
	"time"

	"anetos.dev/anetos/db"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/web"
)

type Post struct {
	db.Model
	Title string
}

func search(c *web.Ctx) error {
	_, err := db.Raw[Post](c, "SELECT * FROM posts WHERE title = '"+c.Query("q")+"'")
	return err
}

func file(w http.ResponseWriter, r *http.Request) {
	_, _ = os.ReadFile(r.FormValue("name"))
}

func export(ctx context.Context, reason string) error {
	_, err := db.Raw[Post](ctx, "SELECT * FROM tasks")
	//anetos:unfiltered nightly cleanup of every org's tasks
	_, _ = db.Exec(ctx, "DELETE FROM tasks WHERE done")
	_, _ = db.Exec(ctx, "DELETE FROM notes") //anetos:unfiltered
	_, _ = db.Raw[Post](orgs.Unfiltered(ctx, "the export"), "SELECT * FROM tasks JOIN notes ON 1")
	_ = orgs.Unfiltered(ctx, reason)
	all := orgs.Unfiltered(ctx, "the counts")
	_, _ = db.Query[Post](all).Join("JOIN notes ON 1").Count()
	_, _ = db.Query[Post](ctx).WhereRaw("LOWER(title) = ?", "x").Get()
	return err
}

// cleanup: contexts the check must follow, both ways (review108).
func cleanup(ctx context.Context, admin bool) {
	if admin {
		ctx = orgs.Unfiltered(ctx, "admin")
	}
	_, _ = db.Raw[Post](ctx, "SELECT * FROM tasks")
	all := orgs.Unfiltered(ctx, "all")
	_ = db.Tx(all, func(ctx context.Context) error {
		_, err := db.Exec(ctx, "DELETE FROM projects")
		return err
	})
	tctx, cancel := context.WithTimeout(all, time.Second)
	defer cancel()
	_, _ = db.Raw[Post](tctx, "SELECT * FROM notes")
	_, _ = db.Query[Post](all).Where(db.SQL("id IN (SELECT 1 FROM tags)")).Get()
	_, _ = db.Query[Post](ctx).
		Join("JOIN labels ON 1"). //anetos:unfiltered the labels of every org
		Get()
}

// sweep sets its parameter from orgs.Unfiltered before using it.
func sweep(ctx context.Context) {
	ctx = orgs.Unfiltered(ctx, "the sweep")
	_, _ = db.Exec(ctx, "DELETE FROM sweeps")
}

// chains: a copy taken before Unfiltered, and WithContext after a join
// (review109).
func chains(ctx context.Context) {
	before := ctx
	ctx = orgs.Unfiltered(ctx, "later")
	_, _ = db.Raw[Post](before, "SELECT * FROM copies")
	_, _ = db.Query[Post](orgs.Unfiltered(ctx, "x")).Join("JOIN rewrapped ON 1").WithContext(before).Get()
}

func main() {}
`,
		"config/stripe.yaml": "key: " + fakeStripe + "\n",
	}
	for name, src := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rep, err := Scan(t.Context(), Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range rep.Findings {
		got[f.Rule] = f.Severity + " " + f.Where + " " + f.File + ":" + strconv.Itoa(f.Line)
	}
	want := map[string]string{"source.sql": "problem main.search main.go:20", "source.secret": "problem config/stripe.yaml config/stripe.yaml:1"}
	if len(got) != len(want) {
		t.Errorf("findings: %v", got)
	}
	for r, w := range want {
		if got[r] != w {
			t.Errorf("%s: %q, want %q", r, got[r], w)
		}
	}
	// SQL written by hand and orgs.Unfiltered calls, for the app's rules.
	var sites []string
	for _, st := range rep.Sites {
		if st.Where != "main.export" {
			continue
		}
		sites = append(sites, fmt.Sprintf("%s %s %s:%d %s %v %v %q %v %v", st.Kind, st.Where, st.File, st.Line, st.Call, st.Tables, st.Constant, st.Reason, st.Marked, st.Unfiltered))
	}
	wantSites := []string{
		`sql main.export main.go:29 db.Raw [tasks] true "" false false`,
		`sql main.export main.go:31 db.Exec [tasks] true "nightly cleanup of every org's tasks" true false`,
		`sql main.export main.go:32 db.Exec [notes] true "" true false`,
		`sql main.export main.go:33 db.Raw [tasks notes] true "" false true`,
		`unfiltered main.export main.go:33 orgs.Unfiltered [] true "the export" false false`,
		`unfiltered main.export main.go:34 orgs.Unfiltered [] false "" false false`,
		`unfiltered main.export main.go:35 orgs.Unfiltered [] true "the counts" false false`,
		`sql main.export main.go:36 db.Q.Join [notes] true "" false true`,
	}
	if !slices.Equal(sites, wantSites) {
		t.Errorf("sites:\n%s\nwant\n%s", strings.Join(sites, "\n"), strings.Join(wantSites, "\n"))
	}
	byTable := map[string]string{}
	for _, st := range rep.Sites {
		if (st.Where == "main.cleanup" || st.Where == "main.sweep" || st.Where == "main.chains") && st.Kind == "sql" {
			byTable[st.Tables[0]] = fmt.Sprintf("%s unfiltered=%v marked=%v line=%d", st.Call, st.Unfiltered, st.Marked, st.Line)
		}
	}
	for table, want := range map[string]string{
		"tasks":     "db.Raw unfiltered=false marked=false line=46", // a parameter set only in an if
		"projects":  "db.Exec unfiltered=true marked=false line=49", // db.Tx's function literal
		"notes":     "db.Raw unfiltered=true marked=false line=54",  // context.WithTimeout
		"tags":      "db.SQL unfiltered=true marked=false line=55",  // in a Where of an unfiltered query
		"labels":    "db.Q.Join unfiltered=false marked=true line=57",
		"sweeps":    "db.Exec unfiltered=true marked=false line=64", // a parameter set first
		"copies":    "db.Raw unfiltered=false marked=false line=72",
		"rewrapped": "db.Q.Join unfiltered=false marked=false line=73",
	} {
		if byTable[table] != want {
			t.Errorf("cleanup's SQL on %s: %q, want %q", table, byTable[table], want)
		}
	}
	rep, err = Scan(t.Context(), Options{Dir: dir, Level: Advanced})
	if err != nil || !slices.ContainsFunc(rep.Findings, func(f Finding) bool { return f.Rule == "source.path" }) {
		t.Errorf("advanced: %v %+v", err, rep.Findings)
	}
	// A project that doesn't build is an error.
	if err := os.WriteFile(filepath.Join(dir, "broken.go"), []byte("package main\n\nvar x int = \"text\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(t.Context(), Options{Dir: dir}); err == nil || !strings.Contains(err.Error(), "doesn't build") {
		t.Errorf("a broken project: %v", err)
	}
}
