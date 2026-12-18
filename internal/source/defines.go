package source

const (
	CACHE_ENV      = "XDG_CACHE_HOME"
	CACHE_DIR      = ".cache"
	REPOS_DIR      = "augur/repos"
	GIT_SUFFIX     = ".git"
	DIR_MODE       = 0o700
	PARENT_SEGMENT = ".."
	EXIT_OK        = 0
	END_OF_FLAGS   = "--"
	MAX_OUTPUT     = 4096
	SHALLOW        = "--depth"
	ONE            = "1"
	NO_SUBMODULES  = "--no-recurse-submodules"
	SLASH          = "/"
	NO_PROMPT      = "GIT_TERMINAL_PROMPT=0"
	FLAG_CONFIG    = "-c"
	MIN_SEGMENTS   = 2
)

// cloneHardening applies to every clone and update: Augur's cache is its
// own, so no user hooks or config ever run there, and git starts nothing in
// the background (auto gc, maintenance, fsmonitor) to outlive the call.
func cloneHardening() []string {
	return []string{FLAG_CONFIG, "core.hooksPath=/dev/null", FLAG_CONFIG, "core.fsmonitor=false", FLAG_CONFIG, "gc.auto=0", FLAG_CONFIG, "maintenance.auto=false", "--no-pager"}
}

func untrustedEnv() []string {
	return []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", NO_PROMPT}
}
