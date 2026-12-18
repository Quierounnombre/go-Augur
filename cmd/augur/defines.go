package main

import "syscall"

// systemPaths are readable and executable: binaries, libraries, config.
// /run only where NixOS keeps the system and the resolver.
func systemPaths() []string {
	return []string{"/nix/store", "/run/current-system", "/run/wrappers", "/run/systemd/resolve", "/etc", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/proc", "/sys"}
}

const (
	EXIT_OK      = 0
	EXIT_ERROR   = 1
	EXIT_LIMITED = 2

	CMD_SCAN    = "scan"
	CMD_INIT    = "init"
	CMD_MCP     = "mcp"
	CURRENT_DIR = "."
	MCP_ARGS    = 1
	MCP_SERVING = "augur: serving %s (%s) over MCP on stdio\n"
	RUN_ID_TIME = "20060102T150405Z"
	STTY        = "stty"
	YES_SHORT   = "y"
	YES_LONG    = "yes"
	LIST_SEP    = ","
	ERROR_LINE  = "augur: %v\n"
	EDIL_BIN    = "edil"
	URL_MARKER  = "://"
	NO_ERRNO    = syscall.Errno(0)

	PRIVATE_TMP    = "augur-"
	TMPDIR_ENV     = "TMPDIR"
	PATH_ENV       = "PATH"
	GOCACHE_ENV    = "GOCACHE"
	GOMODCACHE_ENV = "GOMODCACHE"
	GOPATH_ENV     = "GOPATH"
	GO_CONFIG_DIR  = ".config/go"
	GITCONFIG_FILE = ".gitconfig"
	GIT_CONFIG_DIR = ".config/git"
	GIT_DIR        = ".git"
	CACHE_DIR      = ".cache"
	GO_BUILD_DIR   = "go-build"
	GO_DIR         = "go"
	MOD_CACHE_DIR  = "pkg/mod"
	DEV_DIR        = "/dev"
	CACHE_DIR_MODE = 0o755

	NO_LANDLOCK_WARNING = "augur: warning: no Landlock, Augur's own process can reach your whole home directory"
	UNCONFINED_WARNING  = "augur: warning: no cgroup, programs are confined by process group only (no process, memory or CPU limits; a program that calls setsid can outlive its call)"

	USAGE = `usage:
  augur scan <path or https URL> [--task "..."] [--context file]...
  augur init
  augur mcp [path]

scan   explore a repo read-only and update its plan
init   store the API key (read from a hidden prompt or from stdin)
mcp    serve the same tools to an MCP client (OpenCode, Claude) on stdio;
       path defaults to the current directory
`
)
