// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Each frontend (an Inertia stack's, an SPA's) in each kit (design
// D407–D409): the kit's files and record, its packages and Vite's plugin,
// no template text left, and, with make:auth's and make:crud's pages, no
// class outside the components.
func TestFrontKits(t *testing.T) {
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, fw := range SPAFrameworks {
		for _, spa := range []bool{false, true} {
			for _, kit := range Kits {
				kind := "stack"
				if spa {
					kind = "spa"
				}
				t.Run(fw+"/"+kind+"/"+kit, func(t *testing.T) {
					dir := filepath.Join(t.TempDir(), "shop")
					p := Project{Dir: dir, Module: "example.com/shop", DB: "sqlite", Replace: "../../..", Stack: fw, CSS: kit}
					if spa {
						p.Stack, p.Frontend = "api", fw
					}
					if _, err := Create(p); err != nil {
						t.Fatal(err)
					}
					if _, err := MakeAuth(dir, now); err != nil {
						t.Fatal(err)
					}
					if _, err := MakeCrud(dir, "Task", []string{"title:string", "notes:text:optional", "done:bool"}, now.Add(time.Minute)); err != nil {
						t.Fatal(err)
					}
					rec, err := readFrontKitRecord(dir)
					theme := "frontend/src/theme.css"
					if spa {
						theme = "frontend/" + spaKits[fw].lib + "/theme.css"
					}
					if err != nil || rec.Kit != kit || rec.Files[theme] == "" || len(rec.Files) < 2 {
						t.Fatalf("frontend/css.json: %+v %v", rec, err)
					}
					css := read(t, filepath.Join(dir, filepath.FromSlash(theme)))
					imports := map[string]string{"pico": "@import '@picocss/pico/css/pico.min.css';", "bootstrap": "@import 'bootstrap/dist/css/bootstrap.min.css';",
						"bulma": "@import 'bulma/css/bulma.min.css';", "tailwind": "@import 'tailwindcss';"}
					if want := imports[kit]; want != "" && !strings.HasPrefix(css, want+"\n") || want == "" && strings.Contains(css, "@import") {
						t.Errorf("theme.css:\n%.300s", css)
					}
					pkg := read(t, filepath.Join(dir, "frontend", "package.json"))
					for k, pkgs := range frontKitPackages {
						for _, name := range pkgs {
							if has := strings.Contains(pkg, `"`+name+`": "^`+KitVersions[k]+`"`); has != (k == kit) {
								t.Errorf("package.json has %s: %v:\n%s", name, has, pkg)
							}
						}
					}
					if vite := read(t, filepath.Join(dir, "frontend", "vite.config.ts")); strings.Contains(vite, "tailwindcss()") != (kit == "tailwind") ||
						strings.Contains(vite, tailwindImport) != (kit == "tailwind") {
						t.Errorf("vite.config.ts:\n%s", vite)
					}
					err = filepath.WalkDir(filepath.Join(dir, "frontend"), func(p string, d fs.DirEntry, err error) error {
						if err != nil || d.IsDir() {
							return err
						}
						rel, _ := filepath.Rel(dir, p)
						rel = filepath.ToSlash(rel)
						b := read(t, p)
						if strings.Contains(b, "[[") && !strings.HasSuffix(rel, ".json") {
							t.Errorf("%s has template text:\n%s", rel, b)
						}
						ui := spaKits[fw].uiDir()
						if !spa {
							ui = inertiaStacks[fw].ui
						}
						switch ext := filepath.Ext(rel); {
						case strings.HasPrefix(rel, "frontend/"+ui), ext != ".tsx" && ext != ".vue" && ext != ".svelte":
						case classAttr.MatchString(b):
							t.Errorf("%s has classes of its own:\n%s", rel, b)
						}
						return nil
					})
					if err != nil {
						t.Fatal(err)
					}
				})
			}
		}
	}
}

// css:use's switch of a frontend (design D411): the kit's files, its
// packages and Vite's plugin, the record; a changed file stops it unless
// forced; a frontend without a record needs force.
func TestUseFrontKit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shop")
	if _, err := Create(Project{Dir: dir, Module: "example.com/shop", DB: "sqlite", Stack: "api", Frontend: "react"}); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(dir, "frontend", "package.json")
	vite := filepath.Join(dir, "frontend", "vite.config.ts")
	theme := filepath.Join(dir, "frontend", "src", "theme.css")
	c, err := UseFrontKit(dir, "bootstrap", false)
	if err != nil || c.From != "anetos" || c.To != "bootstrap" || !slices.Contains(c.Written, "frontend/src/components/ui.tsx") ||
		!slices.Contains(c.Written, "frontend/package.json") || slices.Contains(c.Written, "frontend/vite.config.ts") || len(c.Manual) != 0 {
		t.Fatalf("bootstrap: %+v %v", c, err)
	}
	if p := read(t, pkg); !strings.Contains(p, `    "bootstrap": "^`+KitVersions["bootstrap"]+`",`+"\n") {
		t.Errorf("package.json:\n%s", p)
	}
	if rec, err := readFrontKitRecord(dir); err != nil || rec.Kit != "bootstrap" {
		t.Errorf("record: %+v %v", rec, err)
	}
	if c, err := UseFrontKit(dir, "tailwind", false); err != nil || !slices.Contains(c.Written, "frontend/vite.config.ts") {
		t.Fatalf("tailwind: %+v %v", c, err)
	}
	if p := read(t, pkg); strings.Contains(p, `"bootstrap"`) || !strings.Contains(p, `"tailwindcss": "^`) || !strings.Contains(p, `"@tailwindcss/vite": "^`) {
		t.Errorf("package.json:\n%s", p)
	}
	if v := read(t, vite); !strings.Contains(v, tailwindImport+"\nimport { defineConfig } from 'vite'") || !strings.Contains(v, "plugins: [tailwindcss(), react()],") {
		t.Errorf("vite.config.ts:\n%s", v)
	}
	// A theme.css of the app's own stops the switch, unless forced.
	write(t, theme, read(t, theme)+"/* mine */\n")
	if c, err := UseFrontKit(dir, "pico", false); !errors.Is(err, ErrKitChanged) || !slices.Equal(c.Changed, []string{"frontend/src/theme.css"}) {
		t.Fatalf("changed: %+v %v", c, err)
	}
	if strings.Contains(read(t, theme), "pico") || !strings.Contains(read(t, pkg), "tailwindcss") {
		t.Error("a refused switch wrote files")
	}
	if c, err := UseFrontKit(dir, "anetos", true); err != nil || !slices.Equal(c.Changed, []string{"frontend/src/theme.css"}) {
		t.Fatalf("forced: %+v %v", c, err)
	}
	if v, p := read(t, vite), read(t, pkg); strings.Contains(v, "tailwind") || strings.Contains(p, "tailwind") {
		t.Errorf("back to the starter theme:\n%s\n%s", v, p)
	}
	// The same kit again: nothing to write.
	if c, err := UseFrontKit(dir, "anetos", false); err != nil || len(c.Written) != 0 {
		t.Errorf("again: %+v %v", c, err)
	}
	// Without a record.
	if err := os.Rename(filepath.Join(dir, "frontend", "css.json"), filepath.Join(dir, "frontend", "kit.bak")); err != nil {
		t.Fatal(err)
	}
	if _, err := UseFrontKit(dir, "pico", false); !errors.Is(err, ErrNoFrontKitRecord) {
		t.Errorf("no record: %v", err)
	}
	if _, err := UseFrontKit(dir, "pico", true); err != nil {
		t.Errorf("no record, forced: %v", err)
	}
	// A project without anetos's frontend.
	web := filepath.Join(t.TempDir(), "web")
	if _, err := Create(Project{Dir: web, DB: "sqlite"}); err != nil {
		t.Fatal(err)
	}
	if _, err := UseFrontKit(web, "pico", true); err == nil {
		t.Error("a web project's frontend switched")
	}
}

// The kits' packages go in package.json's devDependencies, sorted, the
// other kits' out (dependencies too); CRLF stays; a file whose objects
// aren't one entry a line is the app's to change.
func TestSetDevDependencies(t *testing.T) {
	src := "{\r\n  \"dependencies\": {\r\n    \"bulma\": \"^1.0.0\",\r\n    \"react\": \"^19.0.0\"\r\n  },\r\n  \"devDependencies\": {\r\n    \"bootstrap\": \"^5.3.0\",\r\n    \"vite\": \"^8.0.0\"\r\n  }\r\n}\r\n"
	// The app's own dependencies stay; a kit's package among them isn't
	// added to devDependencies too.
	got, ok := setDevDependencies([]byte(src), []string{"bootstrap", "bulma"}, map[string]string{"@picocss/pico": "^2.1.1", "bulma": "^1.0.4"})
	want := "{\r\n  \"dependencies\": {\r\n    \"bulma\": \"^1.0.0\",\r\n    \"react\": \"^19.0.0\"\r\n  },\r\n  \"devDependencies\": {\r\n    \"@picocss/pico\": \"^2.1.1\",\r\n    \"vite\": \"^8.0.0\"\r\n  }\r\n}\r\n"
	if !ok || string(got) != want {
		t.Errorf("got %v:\n%q\nwant:\n%q", ok, got, want)
	}
	if _, ok := setDevDependencies([]byte(`{"devDependencies": {"vite": "^8.0.0"}}`), nil, map[string]string{"bulma": "^1.0.4"}); ok {
		t.Error("an object on one line was changed")
	}
	if got, ok := setDevDependencies([]byte("{\n  \"name\": \"x\"\n}\n"), []string{"bulma"}, nil); !ok || string(got) != "{\n  \"name\": \"x\"\n}\n" {
		t.Errorf("no devDependencies, nothing to add: %v %q", ok, got)
	}
}

// Tailwind's plugin goes first in plugins, in a line of them or a plugin
// a line, and comes out again; a config without the import or plugins
// anetos wrote is the app's to change.
func TestSetTailwindPlugin(t *testing.T) {
	line := "import react from '@vitejs/plugin-react'\nimport { defineConfig } from 'vite'\n\nexport default defineConfig({\n  plugins: [react()],\n})\n"
	on, ok := setTailwindPlugin([]byte(line), true)
	if want := "import react from '@vitejs/plugin-react'\n" + tailwindImport + "\nimport { defineConfig } from 'vite'\n\nexport default defineConfig({\n  plugins: [tailwindcss(), react()],\n})\n"; !ok || string(on) != want {
		t.Errorf("on: %v\n%s", ok, on)
	}
	if off, ok := setTailwindPlugin(on, false); !ok || string(off) != line {
		t.Errorf("off: %v\n%s", ok, off)
	}
	lines := "import { sveltekit } from '@sveltejs/kit/vite'\r\nimport { defineConfig } from 'vite'\r\n\r\nexport default defineConfig({\r\n  plugins: [\r\n    sveltekit({}),\r\n  ],\r\n})\r\n"
	on, ok = setTailwindPlugin([]byte(lines), true)
	if !ok || !strings.Contains(string(on), "  plugins: [\r\n    tailwindcss(),\r\n    sveltekit({}),") || !strings.Contains(string(on), tailwindImport+"\r\nimport { defineConfig }") {
		t.Errorf("a plugin a line: %v\n%q", ok, on)
	}
	if off, ok := setTailwindPlugin(on, false); !ok || string(off) != lines {
		t.Errorf("a plugin a line, off: %v\n%q", ok, off)
	}
	if _, ok := setTailwindPlugin([]byte("export default {}\n"), true); ok {
		t.Error("a config of the app's own was changed")
	}
	// Formatted by the app's tools (double quotes, semicolons): left for
	// the developer, said so, never kept quietly.
	formatted := "import react from \"@vitejs/plugin-react\";\nimport tailwindcss from \"@tailwindcss/vite\";\nimport { defineConfig } from \"vite\";\n\nexport default defineConfig({\n  plugins: [tailwindcss(), react()],\n});\n"
	if _, ok := setTailwindPlugin([]byte(formatted), false); ok {
		t.Error("a formatted import taken out quietly, or kept")
	}
	if out, ok := setTailwindPlugin([]byte(formatted), true); !ok || string(out) != formatted {
		t.Errorf("a formatted import added again: %v\n%s", ok, out)
	}
}

// make:auth finds a layout's import of the components as anetos writes
// it, and as a formatter wraps it.
func TestUIImport(t *testing.T) {
	for _, src := range []string{
		"import { Flash, Header } from './components/ui'\n",
		"  import { Flash, Header } from './components/ui'\r\n",
		"import {\n  Flash,\n  Header,\n} from \"./components/ui\";\n",
	} {
		if m := uiImport.FindStringSubmatchIndex(src); m == nil || m[0] != 0 {
			t.Errorf("not found in %q", src)
		}
	}
	if uiImport.MatchString("import { Flash } from './components/ui/Flash'\n") {
		t.Error("another module's import found")
	}
}

// css:use makes a frontend what anetos new makes with that kit: its
// files and the Dockerfile; and it keeps what isn't the kit's (the
// Svelte SPA's title, from the project's name, in a folder renamed).
func TestUseFrontKitAsNew(t *testing.T) {
	tree := func(dir string) map[string]string {
		m := map[string]string{"Dockerfile": read(t, filepath.Join(dir, "Dockerfile"))}
		err := filepath.WalkDir(filepath.Join(dir, "frontend"), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(dir, p)
			m[filepath.ToSlash(rel)] = read(t, p)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	for _, p := range []Project{{Stack: "react"}, {Stack: "vue"}, {Stack: "svelte"}, {Stack: "api", Frontend: "react"}, {Stack: "api", Frontend: "vue"}, {Stack: "api", Frontend: "svelte"}} {
		name := p.Stack + p.Frontend
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			from := filepath.Join(base, "from", "shop")
			p := p
			p.Module, p.DB, p.Dir = "example.com/shop", "sqlite", from
			if _, err := Create(p); err != nil {
				t.Fatal(err)
			}
			for _, kit := range Kits[1:] {
				if _, err := UseFrontKit(from, kit, false); err != nil {
					t.Fatalf("%s: %v", kit, err)
				}
				q := p
				q.Dir, q.CSS = filepath.Join(base, kit, "shop"), kit
				if _, err := Create(q); err != nil {
					t.Fatal(err)
				}
				got, want := tree(from), tree(q.Dir)
				for f, w := range want {
					if got[f] != w {
						t.Errorf("%s: %s differs from anetos new's", kit, f)
					}
				}
				for f := range got {
					if _, ok := want[f]; !ok {
						t.Errorf("%s: %s isn't anetos new's", kit, f)
					}
				}
			}
			moved := filepath.Join(base, "my-clone")
			if err := os.Rename(from, moved); err != nil {
				t.Fatal(err)
			}
			if _, err := UseFrontKit(moved, "anetos", false); err != nil {
				t.Fatal(err)
			}
			if p.Frontend == "svelte" {
				if f := "frontend/src/lib/components/ui/Title.svelte"; !strings.Contains(read(t, filepath.Join(moved, f)), "'Shop'") {
					t.Errorf("the title changed:\n%s", read(t, filepath.Join(moved, f)))
				}
			}
		})
	}
}

// make:auth refuses a frontend whose components were written before
// v0.7 (no NavItem), whose build its AccountMenu would break.
func TestMakeAuthOldFrontend(t *testing.T) {
	for _, stack := range []string{"react", "vue", "svelte"} {
		dir := filepath.Join(t.TempDir(), "shop")
		if _, err := Create(Project{Dir: dir, Module: "shop", DB: "sqlite", Stack: stack}); err != nil {
			t.Fatal(err)
		}
		s := inertiaStacks[stack]
		ui := filepath.Join(dir, "frontend", filepath.FromSlash(s.ui))
		if strings.HasSuffix(s.ui, "/") {
			if err := os.Remove(filepath.Join(ui, "NavItem"+s.ext)); err != nil {
				t.Fatal(err)
			}
		} else {
			write(t, ui, strings.ReplaceAll(read(t, ui), "function NavItem(", "function Other("))
		}
		if _, err := MakeAuth(dir, time.Now()); err == nil || !strings.Contains(err.Error(), "css:use anetos --force") {
			t.Errorf("%s: %v", stack, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "app", "models", "user.go")); err == nil {
			t.Errorf("%s: make:auth wrote files", stack)
		}
	}
}
