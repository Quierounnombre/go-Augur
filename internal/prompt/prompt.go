// Package prompt holds the system prompt: OpenCode's Explore agent prompt,
// copied as is under its MIT license (see OPENCODE_LICENSE), followed by
// Augur's own rules.
package prompt

import (
	_ "embed"
)

//go:embed explore.md
var EXPLORE string

//go:embed augur.md
var AUGUR string

// System is the full system prompt.
func System() string {
	return EXPLORE + SECTION_BREAK + AUGUR
}
