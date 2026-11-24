package main

import (
	"bufio"
	"io"
	"os"
)

// listFlag collects a repeatable flag such as --context.
type listFlag []string

// terminalAsker asks yes/no questions on the user's terminal.
type terminalAsker struct {
	in  *bufio.Reader
	out io.Writer
}

// scanRequest is one scan as typed on the command line.
type scanRequest struct {
	target       string
	task         string
	contextPaths []string
	stdin        *os.File
	stdout       io.Writer
	stderr       io.Writer
}

// preparedRepo is a scan target resolved to a local directory. key names
// its plan: the resolved path, or the URL for clones.
type preparedRepo struct {
	dir     string
	key     string
	trusted bool
}
