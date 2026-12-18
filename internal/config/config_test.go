package config

import (
	"os"
	"path/filepath"
	"testing"

	"augur/internal/remote"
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
	if cfg.Limits.RunTimeoutS != DEFAULT_RUN_TIMEOUT || cfg.Limits.Procs != DEFAULT_PROCS || cfg.Limits.MemoryMB != DEFAULT_MEMORY_MB || cfg.Limits.CPUPercent != DEFAULT_CPU_PERCENT || cfg.Sandbox.AllowNoCgroup {
		t.Fatalf("unexpected box defaults: %+v %+v", cfg.Limits, cfg.Sandbox)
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

func validHost() SSHHost {
	return SSHHost{
		Address:    "nas.local",
		User:       "augur",
		Identity:   "/home/v/.ssh/augur",
		KnownHosts: "/home/v/.ssh/known_hosts",
		Commands:   map[string]remote.Command{"disk": {Run: []string{"df", "-h"}}},
	}
}

func TestSSHDefaultsAndValidation(t *testing.T) {
	cfg := WithDefaults(Config{SSH: SSH{Hosts: map[string]SSHHost{"nas": validHost()}}})
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	host := cfg.SSH.Hosts["nas"]
	if host.Port != DEFAULT_SSH_PORT || host.TimeoutS != remote.DEFAULT_TIMEOUT_S || host.Procs != remote.DEFAULT_PROCS {
		t.Fatalf("defaults not applied: %+v", host)
	}
	broken := map[string]func(*SSHHost){
		"option address":   func(h *SSHHost) { h.Address = "-oProxyCommand=x" },
		"user in address":  func(h *SSHHost) { h.Address = "root@nas" },
		"shell address":    func(h *SSHHost) { h.Address = "nas;id" },
		"bad user":         func(h *SSHHost) { h.User = "a b" },
		"relative key":     func(h *SSHHost) { h.Identity = "augur" },
		"key in store":     func(h *SSHHost) { h.Identity = "/nix/store/abc-key" },
		"no commands":      func(h *SSHHost) { h.Commands = nil },
		"unsafe direct":    func(h *SSHHost) { h.Commands = map[string]remote.Command{"x": {Run: []string{"echo", "$(id)"}}} },
		"port":             func(h *SSHHost) { h.Port = 70000 },
		"undeclared param": func(h *SSHHost) { h.Commands = map[string]remote.Command{"x": {Run: []string{"cat", "{f}"}}} },
	}
	for name, breakIt := range broken {
		host := validHost()
		breakIt(&host)
		cfg := WithDefaults(Config{SSH: SSH{Hosts: map[string]SSHHost{"nas": host}}})
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	gated := validHost()
	gated.Gate = true
	gated.Commands = map[string]remote.Command{"x": {Run: []string{"journalctl", "--since", "1 hour ago"}}}
	if err := WithDefaults(Config{SSH: SSH{Hosts: map[string]SSHHost{"nas": gated}}}).Validate(); err != nil {
		t.Fatalf("gate mode should allow any word: %v", err)
	}
	if err := WithDefaults(Config{SSH: SSH{Hosts: map[string]SSHHost{"Bad Name": validHost()}}}).Validate(); err == nil {
		t.Fatal("bad host name accepted")
	}
}
