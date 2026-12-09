// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// Every label tag make:crud and make:auth write is a key of the catalogs
// they write (design D418): a missing one would show "auth.labels.x" in
// the messages.
func TestLabelKeys(t *testing.T) {
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, p := range []Project{
		{Module: "example.com/shop", DB: "sqlite", Replace: "../../.."},
		{Module: "example.com/shop", DB: "sqlite", Replace: "../../..", Stack: "api"},
		{Module: "example.com/shop", DB: "sqlite", Replace: "../../..", Stack: "api", Frontend: "react"},
	} {
		name := p.Stack + p.Frontend
		t.Run(name, func(t *testing.T) {
			p.Dir = filepath.Join(t.TempDir(), "shop")
			if _, err := Create(p); err != nil {
				t.Fatal(err)
			}
			if _, err := MakeAuth(p.Dir, now); err != nil {
				t.Fatal(err)
			}
			if _, err := MakeCrud(p.Dir, "BlogPost", []string{"title:string", "image_url:string:optional", "on:bool", "due_on:date"}, now.Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
			catalog := map[string]bool{}
			matches, _ := filepath.Glob(filepath.Join(p.Dir, "locales", "en", "*.yaml"))
			for _, m := range matches {
				var tree map[string]any
				if err := yaml.Unmarshal([]byte(read(t, m)), &tree); err != nil {
					t.Fatalf("%s: %v", m, err)
				}
				flatten("", tree, catalog)
			}
			tag := regexp.MustCompile(`label:"([^"]+)"`)
			handlers, _ := filepath.Glob(filepath.Join(p.Dir, "app", "handlers", "*.go"))
			used := 0
			for _, h := range handlers {
				src, err := os.ReadFile(h)
				if err != nil {
					t.Fatal(err)
				}
				for _, m := range tag.FindAllStringSubmatch(string(src), -1) {
					used++
					if !catalog[m[1]] {
						t.Errorf("%s: label %q isn't a key of locales/en", filepath.Base(h), m[1])
					}
				}
			}
			// The account pages' fields have labels; the models' only
			// where there is a catalog: in web projects and with an SPA.
			wantCrud := name != "api"
			if hasCrud := strings.Contains(read(t, filepath.Join(p.Dir, "app", "handlers", "blog_posts.go")), `label:"blog_posts.labels.title"`); hasCrud != wantCrud {
				t.Errorf("blog_posts.go has labels: %v, want %v", hasCrud, wantCrud)
			}
			if !catalog["auth.labels.email"] || used < 10 {
				t.Errorf("%d labels; auth.labels.email in the catalog: %v", used, catalog["auth.labels.email"])
			}
			if wantCrud && (!catalog["blog_posts.labels.on"] || !catalog["blog_posts.labels.image_url"]) {
				t.Errorf("blog_posts.yaml's labels: %v", catalog)
			}
		})
	}
}

// flatten adds tree's string leaves to keys, by dotted key.
func flatten(prefix string, tree map[string]any, keys map[string]bool) {
	for k, v := range tree {
		switch v := v.(type) {
		case map[string]any:
			flatten(prefix+k+".", v, keys)
		case string:
			keys[prefix+k] = true
		}
	}
}
