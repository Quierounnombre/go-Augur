package config

const (
	CONFIG_ENV       = "AUGUR_CONFIG"
	KEY_ENV          = "AUGUR_API_KEY"
	KEY_FILE_ENV     = "AUGUR_API_KEY_FILE"
	KEY_DIR          = ".config/augur"
	KEY_FILE_NAME    = "key"
	KEY_FILE_MODE    = 0o600
	KEY_DIR_MODE     = 0o700
	DEFAULT_BASE_URL = "https://openrouter.ai/api/v1"

	DEFAULT_STEPS          = 50
	DEFAULT_OUTPUT_LINES   = 2000
	DEFAULT_OUTPUT_KB      = 50
	DEFAULT_MODEL_TIMEOUT  = 120
	DEFAULT_TOOL_TIMEOUT   = 30
	DEFAULT_ANALYSIS       = 300
	DEFAULT_TOKENS         = 500000
	DEFAULT_RUN_TIMEOUT    = 1800
	DEFAULT_PROCS          = 64
	DEFAULT_MEMORY_MB      = 2048
	DEFAULT_CPU_PERCENT    = 100
	GIT_SUFFIX             = ".git"
	URL_SEPARATOR          = "/"
	HTTPS_PREFIX           = "https://"
	ALIAS_LOG              = "l"
	ALIAS_LOG_GRAPH        = "lol"
	ALIAS_STATUS_SHORT     = "s"
	ALIAS_STATUS           = "sb"
	ALIAS_BRANCH           = "b"
	ALIAS_REMOTE           = "r"
	NO_KEY_MESSAGE         = "no API key: run augur init, or set " + KEY_ENV + " or " + KEY_FILE_ENV
	EMPTY_KEY_MESSAGE      = "API key is empty"
	KEY_LINE_TERMINATORS   = "\r\n"
	TRUST_RESOLVE_FAILURES = "cannot resolve %s: %w"
	BYTES_PER_KB           = 1024
	HOME_PREFIX            = "~/"
	FIND_HOME_FAILED       = "find home: %w"
	DEFAULT_SSH_PORT       = 22
	MAX_PORT               = 65535
	DEFAULT_KNOWN_HOSTS    = "~/.ssh/known_hosts"
	NIX_STORE              = "/nix/store/"
	OPTION_PREFIX          = "-"
	USER_HOST_SEPARATOR    = "@"
	SSH_HOST_ERROR         = "ssh.hosts.%s: %w"
	BAD_HOST_NAME          = "not a valid host name: use a-z, 0-9, _ and -"
	BAD_ADDRESS            = "address %q: use a plain host name or IP address"
	BAD_USER               = "user %q is not a valid user name"
	BAD_PORT               = "port %d is out of range"
	NO_IDENTITY            = "identity: give the absolute path of a private key file"
	KEY_IN_STORE           = "identity %s is in the Nix store, which anyone on the machine can read"
	BAD_KNOWN_HOSTS        = "known_hosts must be an absolute path"
	NO_COMMANDS            = "no commands: a host without commands is not reachable"
)
