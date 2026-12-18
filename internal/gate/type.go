package gate

import "augur/internal/remote"

// Config is the server's own list of what Augur may run there, with the
// limits for every run. Path is the PATH commands are looked up in; empty
// keeps the one sshd gives.
type Config struct {
	Commands map[string]remote.Command `json:"commands"`
	Limits   remote.Limits             `json:"limits"`
	Path     string                    `json:"path"`
}
