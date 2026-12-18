package sandbox

// Rules say what Augur, and everything it starts, may touch on the file
// system. Anything not listed is denied. A path that does not exist is
// skipped.
type Rules struct {
	ReadExec  []string
	Read      []string
	ReadWrite []string
	Devices   []string
}

// Sentinel is a constant error.
type Sentinel string
