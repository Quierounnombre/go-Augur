package config

import "augur/internal/remote"

// Config is the whole of Augur's settings. In production it is rendered by
// mkAugur into the Nix store and passed through AUGUR_CONFIG.
type Config struct {
	Model   Model    `json:"model"`
	Trusted []string `json:"trusted"`
	HTTP    Allow    `json:"http"`
	Ping    Allow    `json:"ping"`
	Paths   Allow    `json:"paths"`
	Git     Git      `json:"git"`
	Limits  Limits   `json:"limits"`
	Sandbox Sandbox  `json:"sandbox"`
	SSH     SSH      `json:"ssh"`
}

// SSH lists the hosts Augur may reach and, for each, the only commands it
// may run there.
type SSH struct {
	Hosts map[string]SSHHost `json:"hosts"`
}

// SSHHost is one machine. Identity and KnownHosts are paths, never the key
// itself. Gate means the server runs augur-gate as the key's forced
// command; without it Augur wraps each command in timeout, nice, ionice and
// prlimit itself. The limits bound every command on the server.
type SSHHost struct {
	Address    string `json:"address"`
	User       string `json:"user"`
	Port       int    `json:"port"`
	Identity   string `json:"identity"`
	KnownHosts string `json:"known_hosts"`
	Gate       bool   `json:"gate"`
	remote.Limits
	Commands map[string]remote.Command `json:"commands"`
}

// Model selects an OpenAI-compatible endpoint.
type Model struct {
	BaseURL string `json:"base_url"`
	Name    string `json:"name"`
}

// Allow is an exact allowlist of hosts or domains.
type Allow struct {
	Allow []string `json:"allow"`
}

// Git lists the user's git aliases Augur may run in trusted repos.
type Git struct {
	Aliases []string `json:"aliases"`
}

// Limits bound one run. Zero values are replaced by defaults. Procs,
// MemoryMB and CPUPercent bound each program Augur runs, with everything it
// starts; the Nix wrapper bounds the whole run.
type Limits struct {
	Steps           int `json:"steps"`
	ToolOutputLines int `json:"tool_output_lines"`
	ToolOutputKB    int `json:"tool_output_kb"`
	ModelTimeoutS   int `json:"model_timeout_s"`
	ToolTimeoutS    int `json:"tool_timeout_s"`
	AnalysisTimeout int `json:"analysis_timeout_s"`
	Tokens          int `json:"tokens"`
	RunTimeoutS     int `json:"run_timeout_s"`
	Procs           int `json:"procs"`
	MemoryMB        int `json:"memory_mb"`
	CPUPercent      int `json:"cpu_percent"`
}

// Sandbox is how Augur confines the programs it runs.
type Sandbox struct {
	// AllowNoCgroup runs with process groups only where no delegated cgroup
	// exists. Off by default: Augur refuses to start instead.
	AllowNoCgroup bool `json:"allow_no_cgroup"`
	// AllowNoLandlock runs without confining Augur's own process where the
	// kernel has no Landlock. Off by default: Augur refuses to start.
	AllowNoLandlock bool `json:"allow_no_landlock"`
	// Read (read and execute) and Write add paths Augur and its programs
	// may reach under Landlock, for tools that need more than the defaults,
	// such as a Go toolchain outside the Nix store.
	Read  []string `json:"read"`
	Write []string `json:"write"`
}
