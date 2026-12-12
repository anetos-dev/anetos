// SPDX-License-Identifier: Apache-2.0

package orgs

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"anetos.dev/anetos"
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/config"
	"anetos.dev/anetos/web"
)

func TestSlugs(t *testing.T) {
	o := &Orgs{cfg: Config{PathPrefix: "w", ReservedSlugs: "billing-team, Pricing"}}
	for _, ok := range []string{"acme", "a1b", "acme-corp", "abc", strings.Repeat("a", 40)} {
		if err := o.checkSlug(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "ab", "Acme", "1abc", "-abc", "abc-", "a--b", "a_b", "a.b", strings.Repeat("a", 41),
		"admin", "www", "w", "billing-team", "pricing", "u-abcdefghij"} {
		if err := o.checkSlug(bad); !errors.Is(err, ErrInvalidSlug) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestConfigValidate(t *testing.T) {
	good := Config{Strategy: StrategyPath, PathPrefix: "orgs"}
	if err := good.Validate(); err != nil {
		t.Error(err)
	}
	for _, c := range []Config{
		{Strategy: "header", PathPrefix: "orgs"},
		{Strategy: StrategyPath, PathPrefix: "/orgs"},
		{Strategy: StrategyPath, PathPrefix: "Orgs"},
		{Strategy: StrategyPath, PathPrefix: "orgs", ReservedSlugs: "ok, not a slug"},
	} {
		if err := c.Validate(); err == nil {
			t.Errorf("%+v: no error", c)
		}
	}
}

func TestSubdomain(t *testing.T) {
	base, _ := url.Parse("https://example.test:8443")
	o := &Orgs{cfg: Config{Strategy: StrategySubdomain}, base: base}
	for host, want := range map[string]string{
		"acme.example.test":      "acme",
		"ACME.example.test:8443": "acme",
		"example.test":           "",
		"a.b.example.test":       "",
		"acme.example.test.evil": "",
		"acme.otherexample.test": "",
		"acmeexample.test":       "",
	} {
		if got := o.subdomain(host); got != want {
			t.Errorf("%s: %q, want %q", host, got, want)
		}
	}
}

func TestNewChecks(t *testing.T) {
	newApp := func(src config.Map) *anetos.App {
		app, err := anetos.New(anetos.WithSource(src), anetos.WithLogOutput(io.Discard))
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	if _, err := New(newApp(config.Map{})); err == nil || !strings.Contains(err.Error(), "rbac.New") {
		t.Errorf("without rbac: %v", err)
	}
	app := newApp(config.Map{"ORGS_STRATEGY": "subdomain"})
	if _, err := rbac.New(app, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := New(app); err == nil {
		t.Error("without a database")
	}
	if _, err := New(newApp(config.Map{"ORGS_STRATEGY": "cookie"})); err == nil {
		t.Error("an unknown strategy")
	}
}

func TestURLSubdomain(t *testing.T) {
	base, _ := url.Parse("https://example.test")
	o := &Orgs{cfg: Config{Strategy: StrategySubdomain, PathPrefix: "orgs"}, base: base}
	r := web.NewRouter()
	in := o.Group(r)
	in.Get("/projects", func(*web.Ctx) error { return nil }).Name("projects.index")
	ctx := context.WithValue(context.Background(), orgsKey{}, o)
	org := &Org{ID: 1, Slug: "acme"}
	// web.URL needs a request's router: serve one to get its context.
	var got string
	var err error
	r.Get("/probe", func(c *web.Ctx) error {
		got, err = URL(context.WithValue(c, orgsKey{}, o), org, "projects.index")
		return nil
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/probe", nil))
	if err != nil || got != "https://acme.example.test/projects" {
		t.Errorf("URL: %q, %v", got, err)
	}
}

func TestTableKey(t *testing.T) {
	for in, want := range map[string]string{
		"projects": "projects", "PROJECTS": "projects", "public.projects": "projects",
		"main.Projects": "projects", "db.`projects`": "projects", `"projects"`: "projects",
	} {
		if got := tableKey(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
