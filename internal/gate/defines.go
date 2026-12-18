package gate

import (
	"syscall"
	"time"
)

const (
	// SHIM_ARG makes augur-gate apply the limits to itself and exec the
	// command: the only race-free way to limit a process from Go.
	SHIM_ARG = "--exec-confined"
	SELF_EXE = "/proc/self/exe"

	SHIM_PROCS_INDEX  = 0
	SHIM_MEMORY_INDEX = 1
	SHIM_ARGV_INDEX   = 2

	EXIT_OK      = 0
	EXIT_REFUSED = 126
	EXIT_TIMEOUT = 124
	EXIT_FAILED  = 1

	KILL_GRACE  = 2 * time.Second
	REAP_WAIT   = 2 * time.Second
	REAP_POLL   = 10 * time.Millisecond
	NICE_LOWEST = 19

	// Linux values the syscall package does not name.
	RLIMIT_NPROC           = 6
	PR_SET_CHILD_SUBREAPER = 36
	IOPRIO_WHO_PROCESS     = 1
	IOPRIO_CLASS_IDLE      = 3
	IOPRIO_CLASS_SHIFT     = 13
	PRIO_PROCESS           = 0
	SELF                   = 0
	ENABLE                 = 1
	BYTES_PER_MB           = 1024 * 1024

	ROOT_UID       = 0
	ANY_EXECUTE    = 0o111
	NO_BITS        = 0
	PATH_SEPARATOR = "/"
	DECIMAL        = 10
	BITS_64        = 64
	AS_ROOT        = "never runs as root: the limits would not apply; use a dedicated user"
	NOT_FOUND      = "%s not found in PATH"
	NOT_EXECUTABLE = "%s is not an executable file"
	NO_ERRNO       = syscall.Errno(0)
	NO_POINTER     = 0
	NO_ARG         = 0
	ANY_CHILD      = -1
	NO_PID         = 0
	GLOB_ANY       = "*"
	NEWLINE        = "\n"
	TASKS_DIR      = "/proc/self/task"
	CHILDREN_FILE  = "children"
	PATH_KEY       = "PATH"
	ENV_ASSIGN     = "="
	PATH_ENV       = PATH_KEY + ENV_ASSIGN
	REFUSED        = "augur-gate: refused: %v\n"
	TIMED_OUT      = "augur-gate: killed after %s\n"
	FAILED         = "augur-gate: %v\n"
	UNKNOWN        = "unknown command %q"
	SHIM_USAGE     = "augur-gate: bad %s call"
	SHIM_FAILED    = "augur-gate: exec %s: %v\n"
	READ_CONFIG    = "read gate config: %w"
	PARSE_CONFIG   = "parse gate config %s: %w"
	NO_COMMANDS    = "gate config %s has no commands"
	LEFT_RUNNING   = "processes still running after %s"
)

// keptEnv is the environment a command gets: nothing from the client.
func keptEnv() []string {
	return []string{"HOME", "USER", "LOGNAME", "LANG", "TZ"}
}
