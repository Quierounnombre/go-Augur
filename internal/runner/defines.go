package runner

const (
	GIT Binary = iota
	RG
	TREE
	CURL
	PING
	GO
)

const (
	GIT_BIN  = "git"
	RG_BIN   = "rg"
	TREE_BIN = "tree"
	CURL_BIN = "curl"
	PING_BIN = "ping"
	GO_BIN   = "go"

	ENV_SEPARATOR = "="
	NO_EXIT_CODE  = -1
)

// strippedEnv never reaches a child process.
func strippedEnv() []string {
	return []string{"AUGUR_API_KEY", "AUGUR_API_KEY_FILE", "OPENROUTER_API_KEY"}
}
