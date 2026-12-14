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
			if len(manual) != 1 || !strings.HasPrefix(manual[0], "frontend/src/main.ts: the org pages' routes need make:auth's guard") {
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
