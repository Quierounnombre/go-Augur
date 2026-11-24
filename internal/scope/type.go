package scope

// Scope locks every path to the repo root, plus directories granted for
// this run only. The secret denylist applies everywhere, grants included.
type Scope struct {
	root   string
	grants []string
}
