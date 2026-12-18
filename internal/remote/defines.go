package remote

const (
	APPROVE_ALLOW = "allow"
	APPROVE_ASK   = "ask"

	// SAFE_WORD is the only alphabet that passes a shell unquoted and
	// unchanged. VALID_NAME names hosts, commands and parameters.
	SAFE_WORD  = `^[A-Za-z0-9@%+=:,./_-]+$`
	VALID_NAME = `^[a-z0-9_-]+$`

	PLACEHOLDER_OPEN  = "{"
	PLACEHOLDER_CLOSE = "}"
	ANCHOR_FORMAT     = "^(?:%s)$"
	WIRE_ASSIGN       = "="
	WIRE_SEPARATOR    = " "
	OPTION_PREFIX     = "-"
	MAX_VALUE_LEN     = 256

	DEFAULT_TIMEOUT_S = 20
	DEFAULT_PROCS     = 32
	DEFAULT_MEMORY_MB = 512
	BYTES_PER_MB      = 1024 * 1024

	// The direct-mode wrapper: coreutils and util-linux on the server.
	TIMEOUT_BIN   = "timeout"
	KILL_AFTER    = "-k"
	KILL_AFTER_S  = "5"
	NICE_BIN      = "nice"
	NICE_FLAG     = "-n"
	NICE_LOWEST   = "19"
	IONICE_BIN    = "ionice"
	IONICE_CLASS  = "-c"
	IONICE_IDLE   = "3"
	PRLIMIT_BIN   = "prlimit"
	PRLIMIT_PROCS = "--nproc=%d"
	PRLIMIT_AS    = "--as=%d"

	EMPTY_RUN       = "command %s runs nothing"
	BAD_NAME        = "%q is not a valid name: use a-z, 0-9, _ and -"
	BAD_REGEX       = "command %s: parameter %s: %w"
	UNDECLARED      = "command %s uses {%s}, which has no regex in params"
	UNUSED          = "command %s: parameter %s is never used in run"
	BAD_APPROVE     = "command %s: approve must be %q or %q"
	UNSAFE_WORD     = "command %s: %q goes through the remote shell; use only letters, digits and @%%+=:,./_- or set gate = true"
	MISSING_VALUE   = "parameter %s is missing"
	UNKNOWN_PARAM   = "command takes no parameter %s"
	UNSAFE_VALUE    = "parameter %s: only letters, digits and @%%+=:,./_- are allowed, at most %d characters, not starting with -"
	NO_MATCH        = "parameter %s: %q does not match %s"
	EMPTY_WIRE      = "no command given"
	BAD_WIRE_PARAM  = "bad parameter %q: expected name=value"
	DUPLICATE_PARAM = "parameter %s given twice"
)
