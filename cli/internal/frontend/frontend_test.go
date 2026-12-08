// SPDX-License-Identifier: Apache-2.0

package frontend

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckNodeVersion(t *testing.T) {
	for v, ok := range map[string]bool{
		"v20.19.0": true, "v20.18.3": false, "v21.7.0": false, "v22.11.0": false, "v22.12.0": true,
		"v24.1.0": true, "v18.20.0": false, "v16.0.0": false, "something else": true,
	} {
		err := checkNodeVersion(v)
		if (err == nil) != ok || err != nil && !strings.Contains(err.Error(), "needs Node.js 20.19 or 22.12 or later; this is "+v) {
			t.Errorf("%s: %v", v, err)
		}
	}
}

// The lockfile names the package manager; npm without one.
func TestManagerOf(t *testing.T) {
	for lock, want := range map[string]string{"": "npm install", "package-lock.json": "npm ci", "pnpm-lock.yaml": "pnpm install --frozen-lockfile",
		"yarn.lock": "yarn install", "bun.lock": "bun install --frozen-lockfile", "bun.lockb": "bun install --frozen-lockfile"} {
		dir := t.TempDir()
		if lock != "" {
			write(t, filepath.Join(dir, lock), "")
		}
		m := ManagerOf(dir)
		if got := m.Name + " " + strings.Join(m.Install, " "); got != want || m.Lockfile != lock {
			t.Errorf("%q: %s (%s)", lock, got, m.Lockfile)
		}
	}
}

// Packages are installed when node_modules is missing or older than
// package.json or the lockfile.
func TestNeedsInstall(t *testing.T) {
	dir := t.TempDir()
	if Uses(dir) {
		t.Error("Uses without frontend/package.json")
	}
	// An API project's frontend/ is an app of its own.
	api := t.TempDir()
	write(t, filepath.Join(api, "routes", "api.go"), "package routes\n")
	write(t, filepath.Join(api, Dir, "package.json"), "{}")
	if Uses(api) || SPA(api) {
		t.Error("Uses in an api project")
	}
	// One that serves it as its SPA (vite.SPA in main.go): it is the
	// app's.
	write(t, filepath.Join(api, "main.go"), "package main\n\n// vite.SPA(app, public.Files) in setup\n")
	if Uses(api) || SPA(api) {
		t.Error("Uses in an api project that names vite.SPA in a comment")
	}
	write(t, filepath.Join(api, "main.go"), "package main\n\nfunc setup() {\n\tspa, err := vite.SPA(app, public.Files)\n}\n")
	if !Uses(api) || !SPA(api) || SPA(dir) {
		t.Error("an api project's SPA")
	}
	if got := strings.Join(SPADevArgs("vite.js"), " "); got != "vite.js --clearScreen false" {
		t.Errorf("SPADevArgs: %s", got)
	}
	fe := filepath.Join(dir, Dir)
	write(t, filepath.Join(fe, "package.json"), "{}")
	write(t, filepath.Join(fe, "package-lock.json"), "{}")
	if !Uses(dir) || !NeedsInstall(fe) {
		t.Fatal("no node_modules")
	}
	write(t, filepath.Join(fe, "node_modules", ".package-lock.json"), "{}")
	old := time.Now().Add(-time.Hour)
	for _, f := range []string{"package.json", "package-lock.json"} {
		if err := os.Chtimes(filepath.Join(fe, f), old, old); err != nil {
			t.Fatal(err)
		}
	}
	if NeedsInstall(fe) {
		t.Error("node_modules newer than both")
	}
	now := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(fe, "package-lock.json"), now, now); err != nil {
		t.Fatal(err)
	}
	if !NeedsInstall(fe) {
		t.Error("a lockfile newer than node_modules")
	}
	if _, err := ViteScript(fe); err == nil || !strings.Contains(err.Error(), "has no vite") {
		t.Errorf("ViteScript without vite: %v", err)
	}
	script := filepath.Join(fe, "node_modules", "vite", "bin", "vite.js")
	write(t, script, "")
	if p, err := ViteScript(fe); err != nil || p != script {
		t.Errorf("ViteScript: %q, %v", p, err)
	}
	if got := strings.Join(DevArgs("vite.js", 5173), " "); got != "vite.js --host 127.0.0.1 --port 5173 --strictPort --clearScreen false" {
		t.Errorf("DevArgs: %s", got)
	}
}

// UsesTypes: an app whose main package calls typescript.Register.
func TestUsesTypes(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "main_test.go"), "package main // typescript.Register(")
	write(t, filepath.Join(dir, "main.go"), "package main\n\n// typescript.Register(app, srv, cfg) later\n")
	if UsesTypes(dir) {
		t.Error("a test file or a comment counted")
	}
	write(t, filepath.Join(dir, "types.go"), "package main\n\nvar _ = typescript.Register(app, srv, cfg)\n")
	if !UsesTypes(dir) {
		t.Error("not found")
	}
}

// A React SPA needs Node.js 22.22 or later (React Router 8).
func TestCheckNodeSPAVersion(t *testing.T) {
	for v, ok := range map[string]bool{"v22.22.0": true, "v22.21.9": false, "v24.1.0": true, "v20.19.0": false, "weird": true} {
		if err := checkNodeSPAVersion(v); (err == nil) != ok {
			t.Errorf("%s: %v", v, err)
		}
	}
}

// TestCheckNodeIn: React Router and SvelteKit apps ask for their Node.js, other
// frontends for Vite's.
func TestCheckNodeIn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script as node")
	}
	bin := t.TempDir()
	write(t, filepath.Join(bin, "node"), "#!/bin/sh\necho v22.12.0\n")
	if err := os.Chmod(filepath.Join(bin, "node"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	plain, spa := t.TempDir(), t.TempDir()
	write(t, filepath.Join(plain, "package.json"), `{"devDependencies": {"vite": "^8.0.0"}}`)
	write(t, filepath.Join(spa, "package.json"), `{"dependencies": {"react-router": "^8.5.1"}}`)
	if err := CheckNodeIn(t.Context(), plain); err != nil {
		t.Errorf("plain: %v", err)
	}
	if err := CheckNodeIn(t.Context(), spa); err == nil || !strings.Contains(err.Error(), MinNodeSPA) {
		t.Errorf("spa: %v", err)
	}
	kit := t.TempDir()
	write(t, filepath.Join(kit, "package.json"), `{"devDependencies": {"@sveltejs/kit": "^3.5.2"}}`)
	if err := CheckNodeIn(t.Context(), kit); err == nil || !strings.Contains(err.Error(), "22.17 or later, for SvelteKit") {
		t.Errorf("SvelteKit: %v", err)
	}
}
