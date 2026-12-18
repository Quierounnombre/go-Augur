package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"augur/internal/agent"
	"augur/internal/config"
	"augur/internal/llm"
	"augur/internal/plan"
	"augur/internal/runner"
	"augur/internal/scope"
	"augur/internal/source"
	"augur/internal/tools"
)

func scan(ctx context.Context, args []string, stdin *os.File, stdout io.Writer, stderr io.Writer) int {
	target, task, contextPaths, err := parseScan(args, stderr)
	if err != nil {
		fmt.Fprintf(stderr, ERROR_LINE, err)
		return EXIT_ERROR
	}
	outcome, err := scanTarget(ctx, scanRequest{target: target, task: task, contextPaths: contextPaths, stdin: stdin, stdout: stdout, stderr: stderr})
	if err != nil {
		fmt.Fprintf(stderr, ERROR_LINE, err)
		return EXIT_ERROR
	}
	if outcome.Limited {
		return EXIT_LIMITED
	}
	return EXIT_OK
}

// parseScan accepts flags before or after the target.
func parseScan(args []string, stderr io.Writer) (string, string, []string, error) {
	flags := flag.NewFlagSet(CMD_SCAN, flag.ContinueOnError)
	flags.SetOutput(stderr)
	task := flags.String("task", "", "what to focus on")
	var contextPaths listFlag
	flags.Var(&contextPaths, "context", "file given to the model up front (repeatable)")
	var positional []string
	rest := args
	for {
		err := flags.Parse(rest)
		if err != nil {
			return "", "", nil, err
		}
		rest = flags.Args()
		if len(rest) == 0 {
			break
		}
		positional = append(positional, rest[0])
		rest = rest[1:]
	}
	if len(positional) != 1 {
		return "", "", nil, errors.New("scan takes exactly one repo: a path or an https URL")
	}
	return positional[0], *task, contextPaths, nil
}

func scanTarget(ctx context.Context, req scanRequest) (agent.Outcome, error) {
	cfg, err := config.Load()
	if err != nil {
		return agent.Outcome{}, err
	}
	if cfg.Model.Name == "" {
		return agent.Outcome{}, errors.New("no model: set model.name in the config")
	}
	key, err := config.APIKey()
	if err != nil {
		return agent.Outcome{}, err
	}
	contextFiles, err := agent.LoadContext(req.contextPaths)
	if err != nil {
		return agent.Outcome{}, err
	}
	box, err := newBox(cfg, req.stderr)
	if err != nil {
		return agent.Outcome{}, err
	}
	defer box.Close()
	repo, err := prepare(ctx, cfg, box, req.target)
	if err != nil {
		return agent.Outcome{}, err
	}
	fmt.Fprintf(req.stderr, "augur: scanning %s (%s), model %s\n", repo.dir, modeName(repo.trusted), cfg.Model.Name)
	env, audit, err := setupRun(cfg, box, repo)
	if err != nil {
		return agent.Outcome{}, err
	}
	defer audit.Close()
	asker := newAsker(req.stdin, req.stderr)
	if asker != nil {
		env.Asker = asker
	}
	private, err := confine(cfg, env, box, req.stderr)
	defer os.RemoveAll(private)
	if err != nil {
		return agent.Outcome{}, err
	}
	outcome, err := agent.Run(ctx, agent.Options{
		Model:   cfg.Model.Name,
		Chat:    llm.New(cfg.Model.BaseURL, key, cfg.Limits.ModelTimeout()),
		Env:     env,
		Audit:   audit,
		Repo:    filepath.Base(repo.dir),
		Task:    req.task,
		Context: contextFiles,
	})
	fmt.Fprintf(req.stdout, "plan:  %s\naudit: %s\nsteps: %d, tokens: %d, ended: %s\n", env.Plan.Path(), audit.Path(), outcome.Steps, outcome.Tokens, outcome.Reason)
	return outcome, err
}

// newBox confines every program of the run, or warns when the config allows
// running without a cgroup and there is none.
func newBox(cfg config.Config, stderr io.Writer) (*runner.Box, error) {
	limits := runner.BoxLimits{Procs: cfg.Limits.Procs, MemoryMB: cfg.Limits.MemoryMB, CPUPercent: cfg.Limits.CPUPercent}
	box, err := runner.NewBox(runner.BoxConfig{Limits: limits, AllowNoCgroup: cfg.Sandbox.AllowNoCgroup})
	if err != nil {
		return nil, err
	}
	if !box.Confined() {
		fmt.Fprintln(stderr, UNCONFINED_WARNING)
	}
	return box, nil
}

// prepare resolves the target to a local directory and decides trust.
func prepare(ctx context.Context, cfg config.Config, box *runner.Box, target string) (preparedRepo, error) {
	if strings.Contains(target, URL_MARKER) && !config.IsURL(target) {
		return preparedRepo{}, errors.New("only https URLs are supported")
	}
	trusted, err := cfg.IsTrusted(target)
	if err != nil {
		return preparedRepo{}, err
	}
	if !config.IsURL(target) {
		root, scopeErr := scope.New(target)
		if scopeErr != nil {
			return preparedRepo{}, scopeErr
		}
		return preparedRepo{dir: root.Root(), key: root.Root(), trusted: trusted}, nil
	}
	dir, err := source.Fetch(ctx, box, target, trusted, cfg.Limits.AnalysisDuration())
	if err != nil {
		return preparedRepo{}, err
	}
	return preparedRepo{dir: dir, key: target, trusted: trusted}, nil
}

// setupRun builds the run's tool environment and audit log. Nobody is
// asked anything until the caller sets an Asker.
func setupRun(cfg config.Config, box *runner.Box, repo preparedRepo) (*tools.Env, *agent.Audit, error) {
	root, err := scope.New(repo.dir)
	if err != nil {
		return nil, nil, err
	}
	// A broken paths.allow entry is a config error: fail closed.
	for _, extra := range cfg.Paths.Allow {
		err = root.Grant(extra)
		if err != nil {
			return nil, nil, fmt.Errorf("paths.allow: %w", err)
		}
	}
	stateDir, err := plan.Dir(repo.key)
	if err != nil {
		return nil, nil, err
	}
	repoPlan, err := plan.Open(stateDir, filepath.Base(repo.dir))
	if err != nil {
		return nil, nil, err
	}
	runID := time.Now().UTC().Format(RUN_ID_TIME)
	audit, err := agent.OpenAudit(filepath.Join(stateDir, plan.RUNS_DIR), runID)
	if err != nil {
		return nil, nil, err
	}
	env := &tools.Env{Scope: root, Config: cfg, Trusted: repo.trusted, Plan: repoPlan, Box: box, RunID: runID, Edil: findEdil()}
	return env, audit, nil
}

func findEdil() string {
	found, err := exec.LookPath(EDIL_BIN)
	if err != nil {
		return ""
	}
	return found
}

func modeName(trusted bool) string {
	if trusted {
		return agent.TRUSTED_MODE
	}
	return agent.UNTRUSTED_MODE
}
