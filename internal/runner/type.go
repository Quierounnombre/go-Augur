package runner

import (
	"bytes"
	"os"
	"time"
)

// Binary is one of the fixed programs Augur may run. There is no way to
// run anything else.
type Binary int

// Request is one fixed program with arguments built by Augur, never by the
// model. Box is required: nothing runs unconfined.
type Request struct {
	Binary   Binary
	Args     []string
	Dir      string
	Env      []string
	Timeout  time.Duration
	MaxBytes int
	Box      *Box
}

// Result is the program's combined output, capped. Limit names the box
// limit that killed it, if any.
type Result struct {
	Output    string
	ExitCode  int
	Truncated bool
	TimedOut  bool
	Limit     string
}

// capped keeps the first max bytes written and drops the rest.
type capped struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

// Box confines every program of one run. With a cgroup v2 directory each
// call gets its own child cgroup with the limits, and everything in it is
// killed when the call ends. The zero Box has no cgroup: calls are confined
// by process group only, which a program that calls setsid escapes. NewBox
// decides which one a run gets. A Box is not safe for concurrent use.
type Box struct {
	dir    string
	limits BoxLimits
	calls  int
}

// BoxLimits bound one call. Zero leaves that resource unlimited.
type BoxLimits struct {
	Procs      int
	MemoryMB   int
	CPUPercent int
}

// BoxConfig is what NewBox needs from Augur's config.
type BoxConfig struct {
	Limits        BoxLimits
	AllowNoCgroup bool
}

// call is one confined program: its cgroup, or nothing without one.
type call struct {
	dir string
	fd  *os.File
}

// setting is one value written to a cgroup control file.
type setting struct {
	file  string
	value string
}
