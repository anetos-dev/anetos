// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"anetos.dev/anetos/cli/internal/scaffold"
)

// Each frontend builds in each kit (design D412): a framework's Inertia
// stack and its SPA, with make:auth's and make:crud's pages, switched
// through the six kits with css:use, type-checked and built by Vite each
// time. CI runs a framework a job: -run 'TestFrontendKits/react'.
func TestFrontendKits(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds projects")
	}
	if os.Getenv("ANETOS_TEST_NODE") != "1" {
		t.Skip("set ANETOS_TEST_NODE=1 to install the frontends' packages with npm and build them with Vite")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, fw := range scaffold.SPAFrameworks {
		t.Run(fw, func(t *testing.T) {
			for _, kind := range []string{"stack", "spa"} {
				dir := filepath.Join(t.TempDir(), "shop")
				args := []string{"new", dir, "--stack=" + fw, "--replace", repo}
				if kind == "spa" {
					args = []string{"new", dir, "--stack=api", "--frontend=" + fw, "--replace", repo}
				}
				if code, out, errOut := runCmd(t, args...); code != 0 {
					t.Fatalf("%s: new: %d\n%s\n%s", kind, code, out, errOut)
				}
				t.Chdir(dir)
				if code, out, errOut := runCmd(t, "make:auth"); code != 0 || strings.Contains(out, "by hand") {
					t.Fatalf("%s: make:auth: %d\n%s\n%s", kind, code, out, errOut)
				}
				if code, out, errOut := runCmd(t, "make:crud", "Task", "title:string", "notes:text:optional", "points:int", "done:bool", "due:date:optional"); code != 0 || strings.Contains(out, "by hand") {
					t.Fatalf("%s: make:crud: %d\n%s\n%s", kind, code, out, errOut)
				}
				for _, kit := range scaffold.Kits {
					if code, out, errOut := runCmd(t, "css:use", kit, "--force"); code != 0 || strings.Contains(out, "by hand") {
						t.Errorf("%s: css:use %s: %d\n%s\n%s", kind, kit, code, out, errOut)
						continue
					}
					cmd := exec.Command("npm", "run", "build")
					cmd.Dir = filepath.Join(dir, "frontend")
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Errorf("%s in %s: npm run build: %v\n%s", kind, kit, err, out)
					}
				}
			}
		})
	}
}
