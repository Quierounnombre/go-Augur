package runner

import "time"

const (
	GIT Binary = iota
	RG
	TREE
	CURL
	PING
	GO
	SSH
)

const (
	GIT_BIN  = "git"
	RG_BIN   = "rg"
	TREE_BIN = "tree"
	CURL_BIN = "curl"
	PING_BIN = "ping"
	GO_BIN   = "go"
	SSH_BIN  = "ssh"

	ENV_SEPARATOR = "="
	NO_EXIT_CODE  = -1
	NO_BOX        = "runner: no box: every program must run confined"
	OPEN_FAILED   = "confine call: %w"
	END_FAILED    = "clean up after %s: %w"
	RUN_FAILED    = "run %s: %w"

	// KILL_GRACE is how long Wait may wait for output pipes after the
	// program exits or is killed: a leftover holding them cannot hang Augur.
	KILL_GRACE = 2 * time.Second
)

// The cgroup v2 box.
const (
	CGROUP_FS          = "cgroup2"
	SELF_CGROUP        = "/proc/self/cgroup"
	SELF_MOUNTS        = "/proc/self/mountinfo"
	UNIFIED_PREFIX     = "0::"
	MOUNT_SEPARATOR    = " - "
	MOUNT_POINT_FIELD  = 4
	SUPERVISOR_DIR     = "augur"
	CALL_PREFIX        = "call-"
	CALL_NAME          = CALL_PREFIX + "%d"
	GLOB_ANY           = "*"
	CGROUP_DIR_MODE    = 0o755
	CGROUP_FILE_MODE   = 0o644
	FILE_PROCS         = "cgroup.procs"
	FILE_KILL          = "cgroup.kill"
	FILE_EVENTS        = "cgroup.events"
	FILE_CONTROLLERS   = "cgroup.controllers"
	FILE_SUBTREE       = "cgroup.subtree_control"
	FILE_PIDS_MAX      = "pids.max"
	FILE_PIDS_EVENTS   = "pids.events"
	FILE_MEMORY_MAX    = "memory.max"
	FILE_SWAP_MAX      = "memory.swap.max"
	FILE_OOM_GROUP     = "memory.oom.group"
	FILE_MEMORY_EVENTS = "memory.events"
	FILE_CPU_MAX       = "cpu.max"
	CONTROLLER_PIDS    = "pids"
	CONTROLLER_MEMORY  = "memory"
	CONTROLLER_CPU     = "cpu"
	ENABLE_PREFIX      = "+"
	SELF_PID           = "0"
	KILL_ALL           = "1"
	OOM_GROUP_ON       = "1"
	NO_SWAP            = "0"
	EMPTY_EVENT        = "populated 0"
	EVENT_PIDS_MAX     = "max"
	EVENT_OOM_KILL     = "oom_kill"
	EVENT_SEPARATOR    = " "
	LINE_SEPARATOR     = "\n"
	CPU_MAX_FORMAT     = "%d %d"
	CPU_PERIOD_US      = 100000
	PERCENT            = 100
	BYTES_PER_MB       = 1024 * 1024
	EMPTY_POLL         = 10 * time.Millisecond
	EMPTY_WAIT         = 2 * time.Second

	LIMIT_PROCS  = "process limit"
	LIMIT_MEMORY = "memory limit"

	NO_UNIFIED         = "not in a cgroup v2 hierarchy"
	NO_CGROUP_MOUNT    = "no cgroup2 mount"
	NO_CGROUP          = "no usable cgroup v2 (start augur through its Nix wrapper, or set sandbox.allow_no_cgroup): %w"
	MISSING_CONTROLLER = "controller %s is not delegated to %s"
	NOT_OWN            = "%s is shared with other processes: not Augur's own cgroup"
	ENABLE_FAILED      = "enable %s in %s: %w"
	NOT_EMPTY          = "%s still has processes after %s"
)

// strippedEnv never reaches a child process.
func strippedEnv() []string {
	return []string{"AUGUR_API_KEY", "AUGUR_API_KEY_FILE", "OPENROUTER_API_KEY"}
}
