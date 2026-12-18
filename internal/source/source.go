// Package source turns the scan target into a local directory: a path is
// used as is, an https URL is cloned shallow into Augur's cache.
package source

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"augur/internal/netcheck"
	"augur/internal/runner"
)

// CacheDir is where clones live, outside every repo.
func CacheDir() (string, error) {
	base := os.Getenv(CACHE_ENV)
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home: %w", err)
		}
		base = filepath.Join(home, CACHE_DIR)
	}
	return filepath.Join(base, REPOS_DIR), nil
}

// CloneDir maps a URL to cache/<host>/<path>, refusing anything that could
// climb out of the cache.
func CloneDir(cache string, raw string) (string, error) {
	_, err := netcheck.CheckURL(raw)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("bad URL: %w", err)
	}
	segments := strings.Split(strings.Trim(parsed.Path, SLASH), SLASH)
	if parsed.RawQuery != "" || parsed.Fragment != "" || len(segments) < MIN_SEGMENTS || slices.Contains(segments, PARENT_SEGMENT) || slices.Contains(segments, "") {
		return "", errors.New("repository URL must be https://host/owner/name")
	}
	segments[len(segments)-1] = strings.TrimSuffix(segments[len(segments)-1], GIT_SUFFIX)
	return filepath.Join(append([]string{cache, netcheck.Normalize(parsed.Hostname())}, segments...)...), nil
}

// Fetch clones the URL, or updates an earlier clone to the remote's HEAD.
// Untrusted URLs are fetched without the user's git config.
func Fetch(ctx context.Context, box *runner.Box, raw string, trusted bool, timeout time.Duration) (string, error) {
	cache, err := CacheDir()
	if err != nil {
		return "", err
	}
	dir, err := CloneDir(cache, raw)
	if err != nil {
		return "", err
	}
	env := []string{NO_PROMPT}
	if !trusted {
		env = untrustedEnv()
	}
	_, err = os.Stat(filepath.Join(dir, GIT_SUFFIX))
	if err == nil {
		return dir, update(ctx, box, dir, env, timeout)
	}
	err = os.MkdirAll(filepath.Dir(dir), DIR_MODE)
	if err != nil {
		return "", fmt.Errorf("create cache: %w", err)
	}
	args := append(cloneHardening(), "clone", SHALLOW, ONE, NO_SUBMODULES, END_OF_FLAGS, raw, dir)
	return dir, git(ctx, box, filepath.Dir(dir), args, env, timeout)
}

func update(ctx context.Context, box *runner.Box, dir string, env []string, timeout time.Duration) error {
	err := git(ctx, box, dir, append(cloneHardening(), "fetch", SHALLOW, ONE, NO_SUBMODULES, "origin", "HEAD"), env, timeout)
	if err != nil {
		return err
	}
	return git(ctx, box, dir, append(cloneHardening(), "reset", "--hard", "--quiet", "FETCH_HEAD"), env, timeout)
}

func git(ctx context.Context, box *runner.Box, dir string, args []string, env []string, timeout time.Duration) error {
	result, err := runner.Run(ctx, runner.Request{Binary: runner.GIT, Args: args, Dir: dir, Env: env, Timeout: timeout, MaxBytes: MAX_OUTPUT, Box: box})
	if err != nil {
		return err
	}
	if result.TimedOut || result.ExitCode != EXIT_OK {
		return fmt.Errorf("git %s failed: %s", args[len(cloneHardening())], strings.TrimSpace(result.Output))
	}
	return nil
}
