package tools

import (
	"time"

	"augur/internal/config"
)

const (
	TOOL_TREE           = "tree"
	TOOL_GLOB           = "glob"
	TOOL_GREP           = "grep"
	TOOL_READ           = "read"
	TOOL_NOTE           = "note"
	TOOL_FINDING        = "finding"
	TOOL_REQUEST_ACCESS = "request_access"
	TOOL_GIT_LOG        = "git_log"
	TOOL_GIT_STATUS     = "git_status"
	TOOL_GIT_BRANCHES   = "git_branches"
	TOOL_GIT_REMOTES    = "git_remotes"
	TOOL_GIT_BLAME      = "git_blame"
	TOOL_GIT_DIFF       = "git_diff"
	TOOL_GIT_FETCH      = "git_fetch"
	TOOL_EDIL           = "edil"
	TOOL_VET            = "vet"
	TOOL_HTTP_GET       = "http_get"
	TOOL_PING           = "ping"
	TOOL_SSH_COMMANDS   = "ssh_commands"
	TOOL_SSH_RUN        = "ssh_run"

	ACCESS_PATH = "path"
	ACCESS_HTTP = "http"
	ACCESS_PING = "ping"

	CURRENT_DIR       = "."
	DEFAULT_DEPTH     = 2
	MAX_DEPTH         = 6
	DEFAULT_LOG       = 20
	MAX_LOG           = 200
	MAX_BLAME_LINES   = 400
	MAX_LINE_CHARS    = 2000
	BINARY_SNIFF      = 8000
	FIRST_LINE        = 1
	MAX_SUMMARY       = 20
	RG_NO_MATCH       = 1
	CURL_MAX_TIME     = "10"
	CURL_MAX_FILESIZE = "1000000"
	PING_COUNT        = "1"
	PING_WAIT         = "2"
	NUL_BYTE          = 0
	NEWLINE           = "\n"
	LINE_FORMAT       = "%6d\t%s\n"
	ERROR_PREFIX      = "error: "
	DASH              = "-"
	GOTOOLCHAIN_LOCAL = "GOTOOLCHAIN=local"
	// VET_GOFLAGS caps go vet's parallel compiles, and replaces any GOFLAGS
	// from the environment (such as -toolexec).
	VET_GOFLAGS       = "GOFLAGS=-p=2"
	VET_HEADER_PREFIX = "#"
	ALL_PACKAGES      = "./..."
	TRUNCATED_LINE    = "…"
	VET_OUTPUT_FACTOR = 20
	EXIT_OK           = 0
	EMPTY_COUNT       = 0
	SLASH             = "/"
	END_OF_FLAGS      = "--"
	NO_PAGER          = "--no-pager"
	FLAG_CONFIG       = "-c"
	FLAG_LIMIT        = "-L"
	FLAG_GLOB         = "--glob"
	GIT_LOG           = "log"
	GIT_DECORATE      = "--decorate"
	GIT_REMOTE        = "remote"
	GIT_BLAME         = "blame"
	NO_TEXTCONV       = "--no-textconv"
	STAT_FAILED       = "stat %s: %w"
	EMPTY_PATTERN     = "pattern is empty"
	YES_NO_SUFFIX     = " Allow for this run? [y/N] "

	WORD_SEPARATOR      = " "
	DEV_NULL            = "/dev/null"
	SSH_MARGIN          = 15 * time.Second
	SSH_FLAG_CONFIG     = "-F"
	SSH_FLAG_OPTION     = "-o"
	SSH_FLAG_IDENTITY   = "-i"
	SSH_FLAG_PORT       = "-p"
	SSH_FLAG_USER       = "-l"
	SSH_HOST_LINE       = "%s (%s@%s:%d, killed on the server after %ds)\n"
	SSH_COMMAND_LINE    = "  %s: %s [%s]\n"
	SSH_PARAM_LINE      = "    {%s} must match %s\n"
	SSH_RUNS            = "runs"
	SSH_ASKS            = "asks the user first"
	SSH_UNKNOWN_HOST    = "%s is not a configured ssh host; see ssh_commands"
	SSH_UNKNOWN_COMMAND = "%s is not a command of %s; see ssh_commands"
	SSH_QUESTION        = "Augur wants to run on %s: %s.%s"

	NOT_TRUSTED_MESSAGE = "this tool is only available in trusted repos"
	PATHS_FIXED_MESSAGE = "the file system is locked for this run; the request is recorded in the plan with the Nix line that allows it from the next run"
	NO_ASKER_MESSAGE    = "nobody is watching this run; request denied and recorded in the plan"
	NOT_INSIDE_REPO     = "%s is outside the repo; git tools only work on repo paths"
)

// sshOptions are fixed for every connection; only the paths come from the
// host's config.
func sshOptions(host config.SSHHost) []string {
	return []string{
		"BatchMode=yes",
		"ConnectTimeout=10",
		"ServerAliveInterval=5",
		"ServerAliveCountMax=2",
		"StrictHostKeyChecking=yes",
		"UserKnownHostsFile=" + host.KnownHosts,
		"GlobalKnownHostsFile=/dev/null",
		"IdentitiesOnly=yes",
		"IdentityAgent=none",
		"ForwardAgent=no",
		"ForwardX11=no",
		"ClearAllForwardings=yes",
		"ControlMaster=no",
		"ControlPath=none",
		"PermitLocalCommand=no",
		"RequestTTY=no",
		"UpdateHostKeys=no",
		"LogLevel=ERROR",
	}
}

// isSSHTool reports whether a tool needs ssh hosts to be useful.
func isSSHTool(name string) bool {
	return name == TOOL_SSH_COMMANDS || name == TOOL_SSH_RUN
}

// hardenedGitArgs come before every git subcommand in untrusted repos.
func hardenedGitArgs() []string {
	return append([]string{FLAG_CONFIG, "core.hooksPath=/dev/null", NO_PAGER}, noBackgroundGit()...)
}

// noBackgroundGit stops git from starting anything that outlives the call
// (auto gc and maintenance detach, fsmonitor runs a daemon), in every mode:
// the rest of a trusted repo's config still applies.
func noBackgroundGit() []string {
	return []string{FLAG_CONFIG, "core.fsmonitor=false", FLAG_CONFIG, "gc.auto=0", FLAG_CONFIG, "maintenance.auto=false"}
}

// hardenedGitEnv ignores the user's and the system's git config.
func hardenedGitEnv() []string {
	return []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
}

// gitEnv applies to every git call: never take index locks, never prompt.
func gitEnv() []string {
	return []string{"GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0"}
}

const (
	DESC_TREE     = "Show the directory tree, git-ignored files hidden. depth 1 is a plain listing."
	DESC_GLOB     = "Find files by name pattern, e.g. **/*_test.go. Git-ignored files are hidden."
	DESC_GREP     = "Search file contents with ripgrep. Returns path:line:text. Use include to filter files by glob."
	DESC_READ     = "Read a file with line numbers. Use offset and limit for large files; prefer one large read over many small ones."
	DESC_NOTE     = "Record something in the plan. kind=learned for facts about the project, kind=question for what you cannot decide alone, kind=change to propose a change."
	DESC_FIND     = "Record a finding with proof. evidence quotes the exact code at file:line; Augur checks every quote and rejects the finding if one does not match. Without evidence the finding is only suspected. test is an optional Go test that should fail if the finding is true."
	DESC_ACC      = "Ask the user for access beyond your limits: kind=path for a directory outside the repo, kind=http for a domain, kind=ping for a host. Explain why in reason."
	DESC_LOG      = "Recent commits, optionally for one path. graph=true adds the graph and changed files."
	DESC_STAT     = "Short git status of the working tree."
	DESC_BRAN     = "List branches."
	DESC_REM      = "List remote names."
	DESC_BLAM     = "Who last changed each line in a range of a file."
	DESC_DIFF     = "Diff between two commits or refs, optionally for one path."
	DESC_FET      = "Fetch from a configured remote. Updates remote refs only; never merges."
	DESC_EDIL     = "Run the Edil linter on the repo. Returns findings counted per rule and the first findings."
	DESC_VET      = "Run go vet on the repo. Returns findings counted per check and the first findings."
	DESC_HTTP     = "GET an https URL on an allowed domain. Returns headers and the start of the body. Redirects are not followed: request the Location yourself."
	DESC_PING     = "Check whether an allowed host answers one ping."
	DESC_SSH_CMDS = "List the ssh hosts you may reach and the only commands you may run on each, with their parameters and whether the user is asked first."
	DESC_SSH_RUN  = "Run one listed command on one listed ssh host. params gives a value for each {parameter} of the command; values must match its pattern. Commands marked ask wait for the user's yes."

	SCHEMA_TREE    = `{"type":"object","properties":{"path":{"type":"string","description":"directory, relative to the repo root"},"depth":{"type":"integer","minimum":1,"maximum":6}}}`
	SCHEMA_GLOB    = `{"type":"object","properties":{"pattern":{"type":"string"}},"required":["pattern"]}`
	SCHEMA_GREP    = `{"type":"object","properties":{"pattern":{"type":"string","description":"regular expression"},"path":{"type":"string"},"include":{"type":"string","description":"glob, e.g. *.go"}},"required":["pattern"]}`
	SCHEMA_READ    = `{"type":"object","properties":{"path":{"type":"string"},"offset":{"type":"integer","minimum":1},"limit":{"type":"integer","minimum":1}},"required":["path"]}`
	SCHEMA_NOTE    = `{"type":"object","properties":{"kind":{"type":"string","enum":["learned","question","change"]},"text":{"type":"string"}},"required":["kind","text"]}`
	SCHEMA_FIND    = `{"type":"object","properties":{"title":{"type":"string"},"severity":{"type":"string","enum":["high","medium","low"]},"claim":{"type":"string"},"evidence":{"type":"array","items":{"type":"object","properties":{"file":{"type":"string"},"line":{"type":"integer","minimum":1},"quote":{"type":"string"}},"required":["file","line","quote"]}},"reasoning":{"type":"string"},"test":{"type":"string"}},"required":["title","severity","claim","evidence","reasoning"]}`
	SCHEMA_ACC     = `{"type":"object","properties":{"kind":{"type":"string","enum":["path","http","ping"]},"target":{"type":"string"},"reason":{"type":"string"}},"required":["kind","target","reason"]}`
	SCHEMA_LOG     = `{"type":"object","properties":{"path":{"type":"string"},"max":{"type":"integer","minimum":1,"maximum":200},"graph":{"type":"boolean"}}}`
	SCHEMA_NONE    = `{"type":"object","properties":{}}`
	SCHEMA_BLAM    = `{"type":"object","properties":{"path":{"type":"string"},"from":{"type":"integer","minimum":1},"to":{"type":"integer","minimum":1}},"required":["path","from","to"]}`
	SCHEMA_DIFF    = `{"type":"object","properties":{"from":{"type":"string"},"to":{"type":"string"},"path":{"type":"string"}},"required":["from","to"]}`
	SCHEMA_FET     = `{"type":"object","properties":{"remote":{"type":"string"}},"required":["remote"]}`
	SCHEMA_URL     = `{"type":"object","properties":{"url":{"type":"string"}},"required":["url"]}`
	SCHEMA_HOST    = `{"type":"object","properties":{"host":{"type":"string"}},"required":["host"]}`
	SCHEMA_SSH_RUN = `{"type":"object","properties":{"host":{"type":"string"},"command":{"type":"string"},"params":{"type":"object","additionalProperties":{"type":"string"}}},"required":["host","command"]}`
)
