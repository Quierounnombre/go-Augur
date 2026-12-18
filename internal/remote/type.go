package remote

// Command is one command a host allows. Run is the argv; a word that is
// exactly {name} is replaced by the value of parameter name, which must
// match the regex in Params. Approve is "allow" or "ask" (the default).
type Command struct {
	Run     []string          `json:"run"`
	Params  map[string]string `json:"params"`
	Approve string            `json:"approve"`
}

// Call is a command name with its parameter values, as sent to augur-gate.
type Call struct {
	Name   string
	Values map[string]string
}

// Limits bound one command on the server.
type Limits struct {
	TimeoutS int `json:"timeout_s"`
	Procs    int `json:"procs"`
	MemoryMB int `json:"memory_mb"`
}
