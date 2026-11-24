package scope

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{root, outside, filepath.Join(root, "pkg"), filepath.Join(root, ".git")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(root, "main.go"):        "package main\n",
		filepath.Join(root, "pkg", "a.go"):    "package pkg\n",
		filepath.Join(root, ".env"):           "TOKEN=x\n",
		filepath.Join(root, ".env.local"):     "TOKEN=x\n",
		filepath.Join(root, ".env.example"):   "TOKEN=\n",
		filepath.Join(root, "server.pem"):     "pem\n",
		filepath.Join(root, "id_ed25519"):     "key\n",
		filepath.Join(root, "id_mapper.go"):   "package main\n",
		filepath.Join(root, ".git", "config"): "[core]\n",
		filepath.Join(outside, "secret.go"):   "package x\n",
	}
	for name, body := range files {
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, outside
}

func TestResolve(t *testing.T) {
	root, outside := setup(t)
	if err := os.Symlink(filepath.Join(outside, "secret.go"), filepath.Join(root, "escape.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, ".env"), filepath.Join(root, "innocent.txt")); err != nil {
		t.Fatal(err)
	}
	scope, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		input string
		want  string // "" means must fail
		cause string
	}{
		{"main.go", "main.go", ""},
		{"pkg/a.go", "pkg/a.go", ""},
		{"", ".", ""},
		{".env.example", ".env.example", ""},
		{"id_mapper.go", "id_mapper.go", ""},
		{"../outside/secret.go", "", "outside"},
		{filepath.Join(outside, "secret.go"), "", "outside"},
		{"pkg/../../outside/secret.go", "", "outside"},
		{"escape.go", "", "outside"},
		{".env", "", "denied"},
		{".env.local", "", "denied"},
		{"server.pem", "", "denied"},
		{"id_ed25519", "", "denied"},
		{".git/config", "", "denied"},
		{"innocent.txt", "", "denied"},
		{"missing.go", "", "cannot open"},
	}
	for _, tc := range cases {
		got, err := scope.Resolve(tc.input)
		if tc.want == "" {
			if err == nil || !strings.Contains(err.Error(), tc.cause) {
				t.Errorf("Resolve(%q) = %q, %v; want error containing %q", tc.input, got, err, tc.cause)
			}
			continue
		}
		if err != nil {
			t.Errorf("Resolve(%q) failed: %v", tc.input, err)
			continue
		}
		if rel := scope.Rel(got); rel != tc.want {
			t.Errorf("Resolve(%q) = %q, want %q", tc.input, rel, tc.want)
		}
	}
}

func TestGrantIsPerScopeAndKeepsDenylist(t *testing.T) {
	root, outside := setup(t)
	if err := os.WriteFile(filepath.Join(outside, ".env"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	scope, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(outside, "secret.go")
	if _, err := scope.Resolve(target); err == nil {
		t.Fatal("outside path allowed before grant")
	}
	if err := scope.Grant(outside); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Resolve(target); err != nil {
		t.Fatalf("granted path refused: %v", err)
	}
	if _, err := scope.Resolve(filepath.Join(outside, ".env")); err == nil {
		t.Fatal("grant unlocked a secret file")
	}
	fresh, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.Resolve(target); err == nil {
		t.Fatal("grant leaked into a new scope")
	}
}

func TestNewRejectsFiles(t *testing.T) {
	root, _ := setup(t)
	if _, err := New(filepath.Join(root, "main.go")); err == nil {
		t.Fatal("New accepted a file as root")
	}
}
