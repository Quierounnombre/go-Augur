package runner

import (
	"bytes"
	"time"
)

// Binary is one of the fixed programs Augur may run. There is no way to
// run anything else.
type Binary int

// Request is one fixed program with arguments built by Augur, never by the
// model.
type Request struct {
	Binary   Binary
	Args     []string
	Dir      string
	Env      []string
	Timeout  time.Duration
	MaxBytes int
}

// Result is the program's combined output, capped.
type Result struct {
	Output    string
	ExitCode  int
	Truncated bool
	TimedOut  bool
}

// capped keeps the first max bytes written and drops the rest.
type capped struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}
