// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// orgsFrontends are the Inertia stacks make:orgs and make:crud --org
// write pages for (design D515: React first, then Vue and Svelte), and
// the API project's SPAs ("spa-" and the framework; D530: React, then
// Vue).
var orgsFrontends = []string{"react", "vue", "svelte", "spa-react", "spa-vue", "spa-svelte"}

// Each Inertia stack's and SPA's organization pages build (design D516,
// D537): a project with make:auth, make:orgs and the kinds of orgKinds,
// through the command (which updates the frontend's types), type-checked
// and built by anetos build, its Go tests run. CI runs a framework a job,
// its stack's and its SPA's: -run 'TestOrgsFrontend/^(spa-)?react$'.
func TestOrgsFrontend(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and builds projects")
	}
	if os.Getenv("ANETOS_TEST_NODE") != "1" {
		t.Skip("set ANETOS_TEST_NODE=1 to install the frontend's packages with npm and build them with Vite")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, fw := range orgsFrontends {
		t.Run(fw, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "team")
			stack := []string{"--stack=" + fw}
			if spa, ok := strings.CutPrefix(fw, "spa-"); ok {
				stack = []string{"--stack=api", "--frontend=" + spa}
			}
			if code, out, errOut := runCmd(t, append(append([]string{"new", dir}, stack...), "--replace", repo)...); code != 0 {
				t.Fatalf("new: %d\n%s\n%s", code, out, errOut)
			}
			t.Chdir(dir)
			for _, args := range append([][]string{{"make:auth"}, {"make:orgs"}}, orgCommands()...) {
				code, out, errOut := runCmd(t, args...)
				if code != 0 || strings.Contains(out, "by hand") || (args[0] != "make:auth" && !strings.Contains(out, "Updated the frontend's types")) {
					t.Fatalf("%s: %d\n%s\n%s", strings.Join(args, " "), code, out, errOut)
				}
			}
			npm := exec.Command("npm", "install", "--no-audit", "--no-fund")
			npm.Dir = filepath.Join(dir, "frontend")
			if out, err := npm.CombinedOutput(); err != nil {
				t.Fatalf("npm install: %v\n%s", err, out)
			}
			if code, out, errOut := runCmd(t, "build", "-o", "bin/team"); code != 0 { // tsc checks every page
				t.Fatalf("build: %d\n%s\n%s", code, out, errOut)
			}
			goIn(t, dir, nil, "test", "-count=1", "./...")
		})
	}
}

// orgCommands are orgKinds as make:crud commands.
func orgCommands() [][]string {
	cmds := make([][]string, 0, len(orgKinds))
	for _, k := range orgKinds {
		cmds = append(cmds, append([]string{"make:crud"}, k...))
	}
	return cmds
}
