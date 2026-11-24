package scope

const (
	PARENT         = ".."
	GIT_DIR        = ".git"
	ENV_PATTERN    = ".env*"
	ENV_EXAMPLE    = ".env.example"
	DENIED_MESSAGE = "%s is denied: secrets and git internals are never readable"
	RESOLVE_FAILED = "resolve %s: %w"
	OUTSIDE_FORMAT = "%s is outside the repo; use request_access to ask for it"
)

// secretPatterns are matched against a file's base name.
func secretPatterns() []string {
	return []string{"*.pem", "*.key", "*.p12", "*.pfx", "id_rsa*", "id_dsa*", "id_ecdsa*", "id_ed25519*"}
}

// SecretGlobs are the denylist as ripgrep globs, to exclude secrets from
// content searches as well as from reads.
func SecretGlobs() []string {
	return append([]string{ENV_PATTERN, GIT_DIR}, secretPatterns()...)
}
