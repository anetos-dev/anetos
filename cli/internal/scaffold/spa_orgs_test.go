// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAddSPAOrgsVueNavImport checks make:orgs' edits to a Vue SPA's
// layout: NavLink's import goes with the last NavLink, and stays while
// another (a plain make:crud's) is left; a main.ts without make:auth's
// guard is named.
func TestAddSPAOrgsVueNavImport(t *testing.T) {
	layout := `<script setup lang="ts">
import NavLink from './components/NavLink.vue'
import { Nav } from './components/ui'
</script>

<template>
  <Nav>
    <NavLink to="/" :label="t('nav.home')" />
%s  </Nav>
</template>
`
	for _, c := range []struct {
		name, extra string
		kept        bool
	}{
		{"alone", "", false},
		{"with a kind's link", "    <NavLink to=\"/posts\" :label=\"t('posts.title')\" />\n", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			for file, src := range map[string]string{
				"frontend/src/Layout.vue": strings.Replace(layout, "%s", c.extra, 1),
				"frontend/src/router.ts":  "import NotFound from './pages/NotFound.vue'\n\nconst routes = [\n      { path: ':path(.*)*', component: NotFound },\n]\n",
				"frontend/src/auth.ts":    "    if (to.meta.guest && user.value) return '/account'\n  await router.replace(ok ? from : '/account')\n",
				"frontend/src/main.ts":    "app.use(router)\n",
			} {
				full := filepath.Join(root, filepath.FromSlash(file))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			manual, err := addSPAOrgs(root, "vue")
			if err != nil {
				t.Fatal(err)
			}
			if len(manual) != 1 || !strings.HasPrefix(manual[0], "frontend/src/main.ts: the org pages need make:auth's login check, guardRoutes(router)") {
				t.Errorf("manual: %q", manual)
			}
			b, err := os.ReadFile(filepath.Join(root, "frontend/src/Layout.vue"))
			if err != nil {
				t.Fatal(err)
			}
			got := string(b)
			if !strings.Contains(got, "<MainNav />") || strings.Contains(got, "NavLink to=\"/\"") {
				t.Errorf("no MainNav in place of the home link:\n%s", got)
			}
			if kept := strings.Contains(got, "import NavLink from"); kept != c.kept {
				t.Errorf("NavLink's import kept: %v, want %v:\n%s", kept, c.kept, got)
			}
			auth, err := os.ReadFile(filepath.Join(root, "frontend/src/auth.ts"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(auth), "'/account'") {
				t.Errorf("auth.ts still lands on /account:\n%s", auth)
			}
		})
	}
}

// TestAddSPAOrgsSvelte checks make:orgs' edits to a Svelte SPA, on
// make:auth's own auth.svelte.ts and (user)/+layout.ts: MainNav in place
// of the layout's home link, NavLink's import gone with it, a user
// landing on their orgs, returnAfterLogin added once (also when the app
// changed the landing, which is then named, and with CRLF line ends); a
// (user) layout without the login check is named.
func TestAddSPAOrgsSvelte(t *testing.T) {
	files, err := spaAuthFiles("svelte")
	if err != nil {
		t.Fatal(err)
	}
	var auth, user string
	for _, f := range files {
		switch f.rel {
		case "frontend/src/lib/auth.svelte.ts":
			auth = string(f.content)
		case "frontend/src/routes/(user)/+layout.ts":
			user = string(f.content)
		}
	}
	if !strings.Contains(auth, "redirect(307, '/account')") || !strings.Contains(user, "requireUser(") {
		t.Fatalf("make:auth's files changed: auth.svelte.ts\n%s\n(user)/+layout.ts\n%s", auth, user)
	}
	layout := "<script lang=\"ts\">\n  import NavLink from '#lib/components/NavLink.svelte'\n  import { Nav } from '#lib/components/ui/index.js'\n</script>\n\n<Nav label={t('nav.label')}>\n  <NavLink to=\"/\" label={t('nav.home')} />\n</Nav>\n"
	landing := "frontend/src/lib/auth.svelte.ts: a user who logs in goes to their orgs"
	check := "frontend/src/routes/(user)/+layout.ts: the org pages need make:auth's login check, requireUser(url)"
	for _, c := range []struct {
		name, auth, user string
		crlf             bool
		manual           []string
	}{
		{"as make:auth wrote them", auth, user, false, nil},
		{"with CRLF", auth, user, true, nil},
		{"the landing changed", strings.Replace(auth, "returnTo ?? '/account'", "returnTo ?? '/dashboard'", 1), user, false, []string{landing}},
		{"no login check", auth, strings.Replace(user, "requireUser(", "checkUser(", 1), false, []string{check}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			files := map[string]string{
				"frontend/src/routes/+layout.svelte":    layout,
				"frontend/src/lib/auth.svelte.ts":       c.auth,
				"frontend/src/routes/(user)/+layout.ts": c.user,
			}
			for file, src := range files {
				if c.crlf {
					src = strings.ReplaceAll(src, "\n", "\r\n")
				}
				full := filepath.Join(root, filepath.FromSlash(file))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 { // a second run changes nothing more
				manual, err := addSPAOrgs(root, "svelte")
				if err != nil {
					t.Fatal(err)
				}
				if len(manual) != len(c.manual) {
					t.Fatalf("manual: %q", manual)
				}
				for i, m := range manual {
					if !strings.HasPrefix(m, c.manual[i]) {
						t.Errorf("manual[%d]: %q, want %q…", i, m, c.manual[i])
					}
				}
			}
			got := map[string]string{}
			for file := range files {
				b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
				if err != nil {
					t.Fatal(err)
				}
				if c.crlf && strings.Count(string(b), "\n") != strings.Count(string(b), "\r\n") {
					t.Errorf("%s lost its CRLF line ends", file)
				}
				got[file] = strings.ReplaceAll(string(b), "\r\n", "\n")
			}
			l := got["frontend/src/routes/+layout.svelte"]
			if !strings.Contains(l, "  <MainNav />\n") || strings.Contains(l, "NavLink") || !strings.Contains(l, "  import MainNav from '#lib/components/MainNav.svelte'\n") {
				t.Errorf("the layout:\n%s", l)
			}
			a := got["frontend/src/lib/auth.svelte.ts"]
			if strings.Count(a, "export function returnAfterLogin(to: string) {\n  returnTo = to\n}\n") != 1 {
				t.Errorf("auth.svelte.ts lacks returnAfterLogin:\n%s", a)
			}
			if lands := !strings.Contains(a, "'/account'") && strings.Contains(a, "returnTo ?? '/orgs'") && strings.Contains(a, "redirect(307, '/orgs')"); lands != (c.manual == nil || c.manual[0] != landing) {
				t.Errorf("auth.svelte.ts lands on /orgs: %v:\n%s", lands, a)
			}
		})
	}
}

// TestSvelteRoute checks route patterns as SvelteKit's folders.
func TestSvelteRoute(t *testing.T) {
	for in, want := range map[string]string{
		"projects":                    "projects",
		"projects/:project/tasks":     "projects/[project]/tasks",
		"a/:b/c/:d/e":                 "a/[b]/c/[d]/e",
		"projects/:project/tasks/:id": "projects/[project]/tasks/[id]",
	} {
		if got := svelteRoute(in); got != want {
			t.Errorf("svelteRoute(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestSPAOrgsPages checks where make:orgs says it wrote an SPA's pages.
func TestSPAOrgsPages(t *testing.T) {
	for fw, want := range map[string]string{
		"react":  "pages/Orgs, pages/Org, orgs.tsx",
		"vue":    "pages/Orgs, pages/Org, orgs.ts",
		"svelte": "routes/(user)/orgs, routes/invitations, lib/orgs.svelte.ts",
		"":       "",
	} {
		if got := SPAOrgsPages(fw); got != want {
			t.Errorf("SPAOrgsPages(%q) = %q, want %q", fw, got, want)
		}
	}
}
