package config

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

// Limits bound one run. Zero values are replaced by defaults.
type Limits struct {
	Steps           int `json:"steps"`
	ToolOutputLines int `json:"tool_output_lines"`
	ToolOutputKB    int `json:"tool_output_kb"`
	ModelTimeoutS   int `json:"model_timeout_s"`
	ToolTimeoutS    int `json:"tool_timeout_s"`
	AnalysisTimeout int `json:"analysis_timeout_s"`
	Tokens          int `json:"tokens"`
}
