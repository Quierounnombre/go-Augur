package source

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"augur/internal/runner"
)

func TestCloneDir(t *testing.T) {
	good := map[string]string{
		"https://github.com/Quierounnombre/go-Edil":     "/c/github.com/Quierounnombre/go-Edil",
		"https://GitHub.com/Quierounnombre/go-Edil.git": "/c/github.com/Quierounnombre/go-Edil",
		"https://git.example.org/a/b/c":                 "/c/git.example.org/a/b/c",
	}
	for raw, want := range good {
		got, err := CloneDir("/c", raw)
		if err != nil || got != want {
			t.Errorf("CloneDir(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"http://github.com/a/b",
		"https://github.com/a/../../../etc",
		"https://github.com//b",
		"https://u:p@github.com/a/b",
		"https://github.com/a/b?x=1",
		"https://github.com/",
		"file:///tmp/x",
	} {
		if got, err := CloneDir("/c", raw); err == nil {
			t.Errorf("CloneDir(%q) accepted: %q", raw, got)
		}
	}
}

// Fetch needs an https server, which the tests do not have; the update path
// and its hardening are checked on a local clone instead.
func TestUpdateFollowsRemoteAndIgnoresHooks(t *testing.T) {
	base := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(base, "gitconfig"))
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	origin := filepath.Join(base, "origin")
	clone := filepath.Join(base, "clone")
	if err := os.MkdirAll(origin, 0o755); err != nil {
		t.Fatal(err)
	}
	run(origin, "init", "-q", "-b", "main")
	run(origin, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "one")
	run(base, "clone", "-q", origin, clone)
	marker := filepath.Join(base, "HOOK_RAN")
	hook := filepath.Join(clone, ".git", "hooks", "post-merge")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(origin, "new.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(origin, "add", "new.go")
	run(origin, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "two")
	if err := update(context.Background(), &runner.Box{}, clone, untrustedEnv(), 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(clone, "new.go")); err != nil {
		t.Fatal("update did not bring the new commit")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a hook ran")
	}
	err := update(context.Background(), &runner.Box{}, filepath.Join(base, "origin"), untrustedEnv(), 10*time.Second)
	if err == nil || !strings.Contains(err.Error(), "git fetch failed") {
		t.Fatalf("got %v", err)
	}
}
