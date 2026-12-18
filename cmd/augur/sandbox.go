package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"augur/internal/config"
	"augur/internal/runner"
	"augur/internal/sandbox"
	"augur/internal/tools"
)

// confine locks the file system for Augur and everything it starts: from
// here on only the run's own paths are reachable. It returns the private
// temp dir to remove at the end, or "" when nothing was confined.
func confine(cfg config.Config, env *tools.Env, box *runner.Box, stderr io.Writer) (string, error) {
	private, err := os.MkdirTemp("", PRIVATE_TMP)
	if err != nil {
		return "", err
	}
	// Programs and Augur itself use this one, not the shared /tmp.
	err = os.Setenv(TMPDIR_ENV, private)
	if err != nil {
		return private, err
	}
	// A rule needs its path to exist: the Go caches are made now, as they
	// could not be made under the lock.
	home := homeDir()
	for _, cache := range []string{goCache(home), goModCache(home)} {
		err = os.MkdirAll(cache, CACHE_DIR_MODE)
		if err != nil {
			return private, err
		}
	}
	err = sandbox.Restrict(policy(cfg, env, box, private))
	if err == nil {
		env.FixedPaths = true
		return private, nil
	}
	if errors.Is(err, sandbox.ERR_UNAVAILABLE) && cfg.Sandbox.AllowNoLandlock {
		fmt.Fprintln(stderr, NO_LANDLOCK_WARNING)
		return private, nil
	}
	return private, err
}

// policy: the system read-only, the repo and allowed paths read-only, the
// run's state and caches writable, nothing else of the home directory.
func policy(cfg config.Config, env *tools.Env, box *runner.Box, private string) sandbox.Rules {
	home := homeDir()
	rules := sandbox.Rules{
		ReadExec:  slices.Concat(systemPaths(), filepath.SplitList(os.Getenv(PATH_ENV)), cfg.Sandbox.Read),
		Read:      slices.Concat([]string{env.Scope.Root(), filepath.Join(home, GO_CONFIG_DIR)}, env.Scope.Grants()),
		ReadWrite: slices.Concat([]string{filepath.Dir(env.Plan.Path()), private, goCache(home), goModCache(home)}, cfg.Sandbox.Write),
		Devices:   []string{DEV_DIR},
	}
	if box.Dir() != "" {
		rules.ReadWrite = append(rules.ReadWrite, box.Dir())
	}
	if !env.Trusted {
		return rules
	}
	// Trusted: the user's git config, git_fetch writes into .git, and the
	// ssh keys and known_hosts of the configured hosts.
	rules.Read = append(rules.Read, filepath.Join(home, GITCONFIG_FILE), filepath.Join(home, GIT_CONFIG_DIR))
	rules.ReadWrite = append(rules.ReadWrite, filepath.Join(env.Scope.Root(), GIT_DIR))
	for _, host := range cfg.SSH.Hosts {
		rules.Read = append(rules.Read, host.Identity, host.KnownHosts)
	}
	return rules
}

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	return home
}

func goCache(home string) string {
	value := os.Getenv(GOCACHE_ENV)
	if value != "" {
		return value
	}
	return filepath.Join(home, CACHE_DIR, GO_BUILD_DIR)
}

func goModCache(home string) string {
	value := os.Getenv(GOMODCACHE_ENV)
	if value != "" {
		return value
	}
	gopath := os.Getenv(GOPATH_ENV)
	if gopath == "" {
		gopath = filepath.Join(home, GO_DIR)
	}
	return filepath.Join(gopath, MOD_CACHE_DIR)
}
