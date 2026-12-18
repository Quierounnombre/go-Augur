package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"augur/internal/config"
	"augur/internal/runner"
)

// git runs one git subcommand. Trusted repos use the user's config as is;
// untrusted ones get the hardened prefix and environment.
func (env *Env) git(ctx context.Context, args ...string) (string, error) {
	return env.run(ctx, runner.GIT, env.gitArgs(args), env.gitEnvFor())
}

func (env *Env) gitArgs(args []string) []string {
	if env.Trusted {
		return append(append([]string{NO_PAGER}, noBackgroundGit()...), args...)
	}
	return append(hardenedGitArgs(), args...)
}

func (env *Env) gitEnvFor() []string {
	if env.Trusted {
		return gitEnv()
	}
	return append(gitEnv(), hardenedGitEnv()...)
}

// alias returns the user's alias when it is allowed in the config and
// actually defined in their gitconfig, in a trusted repo; else the built-in
// command, so a machine without the aliases still works.
func (env *Env) alias(ctx context.Context, name string, builtin ...string) []string {
	if env.Trusted && env.Config.HasAlias(name) && env.aliasDefined(ctx, name) {
		return []string{name}
	}
	return builtin
}

func (env *Env) aliasDefined(ctx context.Context, name string) bool {
	known, cached := env.aliases[name]
	if cached {
		return known
	}
	result, err := runner.Run(ctx, runner.Request{
		Box:      env.Box,
		Binary:   runner.GIT,
		Args:     []string{"config", "--get", "alias." + name},
		Dir:      env.Scope.Root(),
		Env:      gitEnv(),
		Timeout:  env.Config.Limits.ToolTimeout(),
		MaxBytes: env.Config.Limits.OutputBytes(),
	})
	known = err == nil && result.ExitCode == EXIT_OK
	if env.aliases == nil {
		env.aliases = map[string]bool{}
	}
	env.aliases[name] = known
	return known
}

func handleGitLog(ctx context.Context, env *Env, args json.RawMessage) (string, error) {
	var input struct {
		Path  string `json:"path"`
		Max   int    `json:"max"`
		Graph bool   `json:"graph"`
	}
	err := decode(args, &input)
	if err != nil {
		return "", err
	}
	target, err := env.repoPath(input.Path)
	if err != nil {
		return "", err
	}
	command := env.alias(ctx, config.ALIAS_LOG, GIT_LOG, "--oneline", GIT_DECORATE)
	if input.Graph {
		command = env.alias(ctx, config.ALIAS_LOG_GRAPH, GIT_LOG, GIT_DECORATE, "--graph", "--stat")
	}
	count := strconv.Itoa(clamp(input.Max, DEFAULT_LOG, MAX_LOG))
	return env.git(ctx, append(command, "-n", count, END_OF_FLAGS, target)...)
}

func handleGitStatus(ctx context.Context, env *Env, _ json.RawMessage) (string, error) {
	// Status may run clean filters from a repo's config, so it exists only
	// in trusted repos.
	err := requireTrusted(env)
	if err != nil {
		return "", err
	}
	return env.git(ctx, env.alias(ctx, config.ALIAS_STATUS, "status", "-s", "-b")...)
}

func handleGitBranches(ctx context.Context, env *Env, _ json.RawMessage) (string, error) {
	return env.git(ctx, env.alias(ctx, config.ALIAS_BRANCH, "branch", "--list", "-a")...)
}

// handleGitRemotes lists names only: remote URLs can embed tokens.
func handleGitRemotes(ctx context.Context, env *Env, _ json.RawMessage) (string, error) {
	return env.git(ctx, env.alias(ctx, config.ALIAS_REMOTE, GIT_REMOTE)...)
}

func handleGitBlame(ctx context.Context, env *Env, args json.RawMessage) (string, error) {
	var input struct {
		Path string `json:"path"`
		From int    `json:"from"`
		To   int    `json:"to"`
	}
	err := decode(args, &input)
	if err != nil {
		return "", err
	}
	if input.Path == "" {
		return "", errors.New("path is empty")
	}
	target, err := env.repoPath(input.Path)
	if err != nil {
		return "", err
	}
	if input.From < FIRST_LINE || input.To < input.From || input.To-input.From >= MAX_BLAME_LINES {
		return "", fmt.Errorf("need 1 <= from <= to and at most %d lines", MAX_BLAME_LINES)
	}
	lines := fmt.Sprintf("%d,%d", input.From, input.To)
	if env.Trusted {
		return env.git(ctx, GIT_BLAME, FLAG_LIMIT, lines, END_OF_FLAGS, target)
	}
	// Untrusted: blame the committed file, never the working tree, so no
	// filter from the repo's config runs.
	return env.git(ctx, GIT_BLAME, NO_TEXTCONV, FLAG_LIMIT, lines, "HEAD", END_OF_FLAGS, target)
}

func handleGitDiff(ctx context.Context, env *Env, args json.RawMessage) (string, error) {
	var input struct {
		From string `json:"from"`
		To   string `json:"to"`
		Path string `json:"path"`
	}
	err := decode(args, &input)
	if err != nil {
		return "", err
	}
	for _, ref := range []string{input.From, input.To} {
		err = env.checkRef(ctx, ref)
		if err != nil {
			return "", err
		}
	}
	target, err := env.repoPath(input.Path)
	if err != nil {
		return "", err
	}
	diffArgs := []string{"diff"}
	if !env.Trusted {
		diffArgs = append(diffArgs, "--no-ext-diff", NO_TEXTCONV)
	}
	return env.git(ctx, append(diffArgs, input.From, input.To, END_OF_FLAGS, target)...)
}

// checkRef accepts only refs that name an existing commit and cannot be
// mistaken for a flag.
func (env *Env) checkRef(ctx context.Context, ref string) error {
	if ref == "" || strings.HasPrefix(ref, DASH) {
		return fmt.Errorf("bad ref %q", ref)
	}
	result, err := runner.Run(ctx, runner.Request{
		Box:      env.Box,
		Binary:   runner.GIT,
		Args:     env.gitArgs([]string{"rev-parse", "--verify", "--quiet", "--end-of-options", ref + "^{commit}"}),
		Dir:      env.Scope.Root(),
		Env:      env.gitEnvFor(),
		Timeout:  env.Config.Limits.ToolTimeout(),
		MaxBytes: env.Config.Limits.OutputBytes(),
	})
	if err != nil {
		return err
	}
	if result.ExitCode != EXIT_OK {
		return fmt.Errorf("%q is not a commit in this repo", ref)
	}
	return nil
}

func handleGitFetch(ctx context.Context, env *Env, args json.RawMessage) (string, error) {
	err := requireTrusted(env)
	if err != nil {
		return "", err
	}
	var input struct {
		Remote string `json:"remote"`
	}
	err = decode(args, &input)
	if err != nil {
		return "", err
	}
	remotes, err := runner.Run(ctx, runner.Request{
		Box:      env.Box,
		Binary:   runner.GIT,
		Args:     []string{NO_PAGER, GIT_REMOTE},
		Dir:      env.Scope.Root(),
		Env:      gitEnv(),
		Timeout:  env.Config.Limits.ToolTimeout(),
		MaxBytes: env.Config.Limits.OutputBytes(),
	})
	if err != nil {
		return "", err
	}
	if !slices.Contains(strings.Fields(remotes.Output), input.Remote) {
		return "", fmt.Errorf("%q is not a configured remote", input.Remote)
	}
	return env.git(ctx, "fetch", "--no-recurse-submodules", END_OF_FLAGS, input.Remote)
}
