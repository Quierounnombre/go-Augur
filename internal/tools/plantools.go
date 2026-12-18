package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"augur/internal/netcheck"
	"augur/internal/plan"
)

func handleNote(_ context.Context, env *Env, args json.RawMessage) (string, error) {
	var input struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
	err := decode(args, &input)
	if err != nil {
		return "", err
	}
	id, err := env.Plan.Note(input.Kind, input.Text)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "recorded", nil
	}
	return "recorded as " + id, nil
}

func handleFinding(_ context.Context, env *Env, args json.RawMessage) (string, error) {
	var finding plan.Finding
	err := decode(args, &finding)
	if err != nil {
		return "", err
	}
	status, err := plan.Verify(finding, env.Scope.Resolve)
	if err != nil {
		return "", fmt.Errorf("finding rejected: %w", err)
	}
	id, err := env.Plan.AddFinding(finding, status)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("recorded %s as %s", id, status), nil
}

// handleAccess asks the user, applies a yes for this run only, and records
// the request either way with the Nix line that would make it permanent.
func handleAccess(_ context.Context, env *Env, args json.RawMessage) (string, error) {
	var input struct {
		Kind   string `json:"kind"`
		Target string `json:"target"`
		Reason string `json:"reason"`
	}
	err := decode(args, &input)
	if err != nil {
		return "", err
	}
	nix, err := env.permanentLine(input.Kind, input.Target)
	if err != nil {
		return "", err
	}
	allowed, answer := false, PATHS_FIXED_MESSAGE
	if input.Kind != ACCESS_PATH || !env.FixedPaths {
		allowed, answer = env.ask(input.Kind, input.Target, input.Reason)
	}
	var grantErr error
	if allowed {
		grantErr = env.grant(input.Kind, input.Target)
	}
	_, err = env.Plan.AddRequest(plan.AccessRequest{
		Kind: input.Kind, Target: input.Target, Reason: input.Reason, Allowed: allowed && grantErr == nil, Nix: nix, When: env.RunID,
	})
	if err != nil {
		return "", err
	}
	if grantErr != nil {
		return "", fmt.Errorf("allowed, but the grant failed: %w", grantErr)
	}
	return answer, nil
}

func (env *Env) permanentLine(kind string, target string) (string, error) {
	if strings.TrimSpace(target) == "" {
		return "", errors.New("target is empty")
	}
	switch kind {
	case ACCESS_PATH:
		return fmt.Sprintf("paths.allow = [ %q ];", target), nil
	case ACCESS_HTTP, ACCESS_PING:
		if !env.Trusted {
			return "", errors.New("network access is never available in untrusted repos")
		}
		return fmt.Sprintf("%s.allow = [ %q ];", kind, netcheck.Normalize(target)), nil
	}
	return "", fmt.Errorf("kind must be %s, %s or %s", ACCESS_PATH, ACCESS_HTTP, ACCESS_PING)
}

func (env *Env) ask(kind string, target string, reason string) (bool, string) {
	return env.confirm(fmt.Sprintf("Augur asks for %s access to %s: %s.%s", kind, target, reason, YES_NO_SUFFIX))
}

// confirm asks the user a yes/no question; nobody watching means no.
func (env *Env) confirm(question string) (bool, string) {
	if env.Asker == nil {
		return false, NO_ASKER_MESSAGE
	}
	allowed, err := env.Asker.Ask(question)
	if err != nil {
		return false, "could not ask the user: " + err.Error()
	}
	if !allowed {
		return false, "the user denied the request"
	}
	return true, "allowed for this run"
}

func (env *Env) grant(kind string, target string) error {
	switch kind {
	case ACCESS_PATH:
		expanded, err := expandHome(target)
		if err != nil {
			return err
		}
		return env.Scope.Grant(expanded)
	case ACCESS_HTTP:
		env.allowHTTP = append(env.allowHTTP, netcheck.Normalize(target))
	case ACCESS_PING:
		env.allowPing = append(env.allowPing, netcheck.Normalize(target))
	}
	return nil
}

func expandHome(target string) (string, error) {
	rest, found := strings.CutPrefix(target, "~/")
	if !found {
		return target, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home: %w", err)
	}
	return filepath.Join(home, rest), nil
}
