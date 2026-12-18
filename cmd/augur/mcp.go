package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"augur/internal/config"
	"augur/internal/mcp"
)

// serveMCP serves one local repo's tools to an MCP client until it closes
// stdin. No model and no API key here: the client's model does the
// thinking, Augur still decides what may run.
func serveMCP(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) int {
	// The read loop cannot be interrupted: let a signal end the process as
	// usual. Children die with it (Pdeathsig) and the scope with them.
	signal.Reset(os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	err := serveRepo(ctx, args, stdin, stdout, stderr)
	if err != nil {
		fmt.Fprintf(stderr, ERROR_LINE, err)
		return EXIT_ERROR
	}
	return EXIT_OK
}

func serveRepo(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) error {
	if len(args) > MCP_ARGS {
		return errors.New("mcp takes at most one repo path")
	}
	target := CURRENT_DIR
	if len(args) == MCP_ARGS {
		target = args[0]
	}
	if config.IsURL(target) {
		return errors.New("mcp serves local repos only; clone it first")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	box, err := newBox(cfg, stderr)
	if err != nil {
		return err
	}
	defer box.Close()
	repo, err := prepare(ctx, cfg, box, target)
	if err != nil {
		return err
	}
	env, audit, err := setupRun(cfg, box, repo)
	if err != nil {
		return err
	}
	defer audit.Close()
	current, err := env.Plan.Content()
	if err != nil {
		return err
	}
	server := mcp.New(stdin, stdout, env, audit, current)
	env.Asker = server
	private, err := confine(cfg, env, box, stderr)
	defer os.RemoveAll(private)
	if err != nil {
		return err
	}
	fmt.Fprintf(stderr, MCP_SERVING, repo.dir, modeName(repo.trusted))
	return server.Serve(ctx)
}
