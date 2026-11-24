package main

import "syscall"

const (
	EXIT_OK      = 0
	EXIT_ERROR   = 1
	EXIT_LIMITED = 2

	CMD_SCAN    = "scan"
	CMD_INIT    = "init"
	RUN_ID_TIME = "20060102T150405Z"
	STTY        = "stty"
	YES_SHORT   = "y"
	YES_LONG    = "yes"
	LIST_SEP    = ","
	ERROR_LINE  = "augur: %v\n"
	EDIL_BIN    = "edil"
	URL_MARKER  = "://"
	NO_ERRNO    = syscall.Errno(0)

	USAGE = `usage:
  augur scan <path or https URL> [--task "..."] [--context file]...
  augur init

scan   explore a repo read-only and update its plan
init   store the API key (read from a hidden prompt or from stdin)
`
)
