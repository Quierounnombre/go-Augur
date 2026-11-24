package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultsWithoutConfig(t *testing.T) {
	t.Setenv(CONFIG_ENV, "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Limits.Steps != DEFAULT_STEPS || cfg.Model.BaseURL != DEFAULT_BASE_URL || len(cfg.Trusted) != 0 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if !cfg.HasAlias("sb") || cfg.HasAlias("aa") {
		t.Fatalf("aliases: %v", cfg.Git.Aliases)
	}
}

func TestLoadKeepsSetValues(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.json")
	body := `{"model":{"name":"m"},"limits":{"steps":7},"git":{"aliases":["l"]}}`
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(CONFIG_ENV, file)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Limits.Steps != 7 || cfg.Limits.Tokens != DEFAULT_TOKENS || cfg.Model.Name != "m" {
		t.Fatalf("unexpected: %+v", cfg)
	}
	if cfg.HasAlias("sb") {
		t.Fatal("explicit alias list was extended with defaults")
	}
}

func TestLoadRejectsBadJSON(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(file, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(CONFIG_ENV, file)
	if _, err := Load(); err == nil {
		t.Fatal("bad JSON accepted")
	}
}

func TestIsTrustedIsExact(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "janus")
	other := filepath.Join(base, "janus2")
	for _, dir := range []string{repo, other} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(repo, link); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Trusted: []string{repo, "https://github.com/Quierounnombre/go-Edil", filepath.Join(base, "gone")}}
	cases := map[string]bool{
		repo:       true,
		repo + "/": true,
		link:       true,
		other:      false,
		base:       false,
		"https://github.com/Quierounnombre/go-Edil.git": true,
		"https://github.com/Quierounnombre/go-Edil/":    true,
		"https://github.com/Quierounnombre/go-Edil2":    false,
		"https://github.com/Quierounnombre":             false,
	}
	for target, want := range cases {
		got, err := cfg.IsTrusted(target)
		if err != nil {
			t.Fatalf("IsTrusted(%q): %v", target, err)
		}
		if got != want {
			t.Errorf("IsTrusted(%q) = %v, want %v", target, got, want)
		}
	}
}

func TestKeyOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(KEY_ENV, "")
	t.Setenv(KEY_FILE_ENV, "")
	if _, err := APIKey(); err == nil {
		t.Fatal("key found with nothing configured")
	}
	saved, err := SaveKey("from-init\n")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(saved)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != KEY_FILE_MODE {
		t.Fatalf("key mode %v", info.Mode().Perm())
	}
	if key, _ := APIKey(); key != "from-init" {
		t.Fatalf("init key: %q", key)
	}
	file := filepath.Join(home, "agenix")
	if err := os.WriteFile(file, []byte("from-file"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(KEY_FILE_ENV, file)
	if key, _ := APIKey(); key != "from-file" {
		t.Fatalf("file key: %q", key)
	}
	t.Setenv(KEY_ENV, "from-env")
	if key, _ := APIKey(); key != "from-env" {
		t.Fatalf("env key: %q", key)
	}
	if _, err := SaveKey(""); err == nil {
		t.Fatal("empty key saved")
	}
}
