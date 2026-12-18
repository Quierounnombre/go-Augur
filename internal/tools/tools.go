// Package tools is everything the model can do. Each tool takes typed
// arguments and builds its own command line; there is no shell and no way
// to pass raw flags.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"augur/internal/runner"
)

// All lists every tool. For filters it by trust.
func All() []Tool {
	return []Tool{
		{Name: TOOL_TREE, Description: DESC_TREE, Schema: SCHEMA_TREE, Handle: handleTree},
		{Name: TOOL_GLOB, Description: DESC_GLOB, Schema: SCHEMA_GLOB, Handle: handleGlob},
		{Name: TOOL_GREP, Description: DESC_GREP, Schema: SCHEMA_GREP, Handle: handleGrep},
		{Name: TOOL_READ, Description: DESC_READ, Schema: SCHEMA_READ, Handle: handleRead},
		{Name: TOOL_NOTE, Description: DESC_NOTE, Schema: SCHEMA_NOTE, Handle: handleNote},
		{Name: TOOL_FINDING, Description: DESC_FIND, Schema: SCHEMA_FIND, Handle: handleFinding},
		{Name: TOOL_REQUEST_ACCESS, Description: DESC_ACC, Schema: SCHEMA_ACC, Handle: handleAccess},
		{Name: TOOL_GIT_LOG, Description: DESC_LOG, Schema: SCHEMA_LOG, Handle: handleGitLog},
		{Name: TOOL_GIT_STATUS, Description: DESC_STAT, Schema: SCHEMA_NONE, Handle: handleGitStatus, TrustedOnly: true},
		{Name: TOOL_GIT_BRANCHES, Description: DESC_BRAN, Schema: SCHEMA_NONE, Handle: handleGitBranches},
		{Name: TOOL_GIT_REMOTES, Description: DESC_REM, Schema: SCHEMA_NONE, Handle: handleGitRemotes},
		{Name: TOOL_GIT_BLAME, Description: DESC_BLAM, Schema: SCHEMA_BLAM, Handle: handleGitBlame},
		{Name: TOOL_GIT_DIFF, Description: DESC_DIFF, Schema: SCHEMA_DIFF, Handle: handleGitDiff},
		{Name: TOOL_GIT_FETCH, Description: DESC_FET, Schema: SCHEMA_FET, Handle: handleGitFetch, TrustedOnly: true},
		{Name: TOOL_EDIL, Description: DESC_EDIL, Schema: SCHEMA_NONE, Handle: handleEdil, TrustedOnly: true},
		{Name: TOOL_VET, Description: DESC_VET, Schema: SCHEMA_NONE, Handle: handleVet, TrustedOnly: true},
		{Name: TOOL_HTTP_GET, Description: DESC_HTTP, Schema: SCHEMA_URL, Handle: handleHTTPGet, TrustedOnly: true},
		{Name: TOOL_PING, Description: DESC_PING, Schema: SCHEMA_HOST, Handle: handlePing, TrustedOnly: true},
		{Name: TOOL_SSH_COMMANDS, Description: DESC_SSH_CMDS, Schema: SCHEMA_NONE, Handle: handleSSHCommands, TrustedOnly: true},
		{Name: TOOL_SSH_RUN, Description: DESC_SSH_RUN, Schema: SCHEMA_SSH_RUN, Handle: handleSSHRun, TrustedOnly: true},
	}
}

// For returns the tools offered in a run: untrusted repos never even see
// the trusted-only ones. Edil is dropped when its binary is missing.
func For(trusted bool, edil string) []Tool {
	var offered []Tool
	for _, tool := range All() {
		if tool.TrustedOnly && !trusted {
			continue
		}
		if tool.Name == TOOL_EDIL && edil == "" {
			continue
		}
		offered = append(offered, tool)
	}
	return offered
}

// Offered is the tools of this run: For, without the ssh tools when no host
// is configured.
func (env *Env) Offered() []Tool {
	var offered []Tool
	for _, tool := range For(env.Trusted, env.Edil) {
		if isSSHTool(tool.Name) && len(env.Config.SSH.Hosts) == 0 {
			continue
		}
		offered = append(offered, tool)
	}
	return offered
}

// Call runs one tool and always returns text for the model: failures are
// reported to it as "error: ...", never as a crash of the run.
func Call(ctx context.Context, env *Env, name string, args string) string {
	for _, tool := range env.Offered() {
		if tool.Name != name {
			continue
		}
		output, err := tool.Handle(ctx, env, json.RawMessage(args))
		if err != nil {
			return ERROR_PREFIX + err.Error()
		}
		return output
	}
	return fmt.Sprintf("%sunknown tool %q", ERROR_PREFIX, name)
}

// decode reads tool arguments; an empty argument string means no arguments.
func decode(args json.RawMessage, target any) error {
	if strings.TrimSpace(string(args)) == "" {
		return nil
	}
	err := json.Unmarshal(args, target)
	if err != nil {
		return fmt.Errorf("bad arguments: %w", err)
	}
	return nil
}

// run executes a fixed binary in the repo root with the run's limits.
func (env *Env) run(ctx context.Context, binary runner.Binary, args []string, extraEnv []string) (string, error) {
	return env.runFor(ctx, runner.Request{Binary: binary, Args: args, Env: extraEnv, Timeout: env.Config.Limits.ToolTimeout()})
}

func (env *Env) runFor(ctx context.Context, req runner.Request) (string, error) {
	req.Dir = env.Scope.Root()
	req.Box = env.Box
	req.MaxBytes = env.Config.Limits.OutputBytes()
	result, err := runner.Run(ctx, req)
	if err != nil {
		return "", err
	}
	return describe(result, req.Timeout), nil
}

// describe adds what the model needs to know about how a command ended.
func describe(result runner.Result, timeout time.Duration) string {
	var out strings.Builder
	out.WriteString(result.Output)
	if result.Truncated {
		out.WriteString("\n[output truncated: narrow the request]")
	}
	if result.Limit != "" {
		fmt.Fprintf(&out, "\n[killed: hit the %s for one call]", result.Limit)
		return out.String()
	}
	if result.TimedOut {
		fmt.Fprintf(&out, "\n[stopped after %s]", timeout)
		return out.String()
	}
	if result.ExitCode != EXIT_OK {
		fmt.Fprintf(&out, "\n[exit code %d]", result.ExitCode)
	}
	return out.String()
}

// repoPath resolves a model-given path and returns it relative to the root,
// refusing anything outside the repo itself (grants do not apply to git).
func (env *Env) repoPath(input string) (string, error) {
	if input == "" {
		return CURRENT_DIR, nil
	}
	resolved, err := env.Scope.Resolve(input)
	if err != nil {
		return "", err
	}
	rel := env.Scope.Rel(resolved)
	if rel == resolved {
		return "", fmt.Errorf(NOT_INSIDE_REPO, input)
	}
	return rel, nil
}

func requireTrusted(env *Env) error {
	if !env.Trusted {
		return errors.New(NOT_TRUSTED_MESSAGE)
	}
	return nil
}

func clamp(value int, fallback int, ceiling int) int {
	if value <= 0 {
		return fallback
	}
	return min(value, ceiling)
}
