// Command augur-gate is the forced command of Augur's ssh key on a server:
// it runs only what its own config allows, with limits, and nothing else.
//
// authorized_keys:
//
//	command="/path/to/augur-gate /etc/augur-gate.json",restrict ssh-ed25519 AAAA... augur
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"augur/internal/gate"
)

func main() {
	if len(os.Args) > SHIM_POSITION && os.Args[SHIM_POSITION] == gate.SHIM_ARG {
		os.Exit(gate.Shim(os.Args[SHIM_POSITION+1:], os.Stderr))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	code := run(ctx)
	stop()
	os.Exit(code)
}

func run(ctx context.Context) int {
	path := os.Getenv(CONFIG_ENV)
	if len(os.Args) > CONFIG_POSITION {
		path = os.Args[CONFIG_POSITION]
	}
	if path == "" {
		fmt.Fprintln(os.Stderr, NO_CONFIG)
		return gate.EXIT_REFUSED
	}
	cfg, err := gate.Load(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, gate.REFUSED, err)
		return gate.EXIT_REFUSED
	}
	line := os.Getenv(ORIGINAL_COMMAND_ENV)
	if line == "" {
		fmt.Fprintln(os.Stderr, NO_LOGIN)
		return gate.EXIT_REFUSED
	}
	return gate.Run(ctx, cfg, line, os.Stdout, os.Stderr)
}
