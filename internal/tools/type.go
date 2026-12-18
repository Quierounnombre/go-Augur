package tools

import (
	"context"
	"encoding/json"
	"net"

	"augur/internal/config"
	"augur/internal/plan"
	"augur/internal/runner"
	"augur/internal/scope"
)

// Env is everything a tool may touch during one run.
type Env struct {
	Scope    *scope.Scope
	Config   config.Config
	Trusted  bool
	Plan     *plan.Plan
	Box      *runner.Box
	Asker    Asker
	Resolver Resolver
	RunID    string
	// FixedPaths: the file system is locked for the run (Landlock), so a
	// path request is recorded for the next run instead of asked.
	FixedPaths bool
	// Edil is the path of the edil binary; empty disables the edil tool.
	Edil      string
	allowHTTP []string
	allowPing []string
	aliases   map[string]bool
}

// Asker asks the user a yes/no question. A nil Asker means nobody is
// watching, and every request is denied.
type Asker interface {
	Ask(question string) (bool, error)
}

// Resolver looks up hosts; *net.Resolver satisfies it.
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Tool is one capability offered to the model. Schema is the JSON Schema
// of its arguments.
type Tool struct {
	Name        string
	Description string
	Schema      string
	TrustedOnly bool
	Handle      func(ctx context.Context, env *Env, args json.RawMessage) (string, error)
}

// readPage renders lines [offset, offset+limit) with line numbers.
type readPage struct {
	offset   int
	limit    int
	maxBytes int
}

// diagnostic is one go vet or Edil finding.
type diagnostic struct {
	rule    string
	posn    string
	message string
}
