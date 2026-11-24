package plan

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

// Verify checks every quote against the file at its line, comparing with
// whitespace collapsed. It returns the finding's status: suspected without
// evidence, evidenced when every quote matches. Any mismatch is an error
// that tells the model what is really there.
func Verify(finding Finding, resolve func(string) (string, error)) (string, error) {
	if !slices.Contains([]string{SEVERITY_HIGH, SEVERITY_MEDIUM, SEVERITY_LOW}, finding.Severity) {
		return "", fmt.Errorf("severity must be %s, %s or %s", SEVERITY_HIGH, SEVERITY_MEDIUM, SEVERITY_LOW)
	}
	if strings.TrimSpace(finding.Title) == "" || strings.TrimSpace(finding.Claim) == "" {
		return "", fmt.Errorf("a finding needs a title and a claim")
	}
	if len(finding.Evidence) == 0 {
		return STATUS_SUSPECTED, nil
	}
	for _, evidence := range finding.Evidence {
		err := verifyOne(evidence, resolve)
		if err != nil {
			return "", err
		}
	}
	return STATUS_EVIDENCED, nil
}

func verifyOne(evidence Evidence, resolve func(string) (string, error)) error {
	quote := quoteLines(evidence.Quote)
	if len(quote) == 0 {
		return fmt.Errorf("%s:%d: quote is empty", evidence.File, evidence.Line)
	}
	resolved, err := resolve(evidence.File)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return fmt.Errorf("read %s: %w", evidence.File, err)
	}
	lines := strings.Split(string(data), NEWLINE)
	if matchesAt(lines, quote, evidence.Line-1) {
		return nil
	}
	actual := matchAnywhere(lines, quote)
	if actual > 0 {
		return fmt.Errorf("%s:%d: quote does not match that line; it appears at line %d", evidence.File, evidence.Line, actual)
	}
	return fmt.Errorf("%s:%d: quote not found in the file; quote the code exactly as read", evidence.File, evidence.Line)
}

// quoteLines drops leading and trailing blank lines and collapses spaces.
func quoteLines(quote string) []string {
	var lines []string
	for _, line := range strings.Split(strings.Trim(quote, NEWLINE), NEWLINE) {
		lines = append(lines, normalizeSpace(line))
	}
	if strings.Join(lines, "") == "" {
		return nil
	}
	return lines
}

func matchesAt(lines []string, quote []string, start int) bool {
	if start < 0 || start+len(quote) > len(lines) {
		return false
	}
	for offset, want := range quote {
		if normalizeSpace(lines[start+offset]) != want {
			return false
		}
	}
	return true
}

// matchAnywhere returns the 1-based line where the quote starts, or 0.
func matchAnywhere(lines []string, quote []string) int {
	for start := range lines {
		if matchesAt(lines, quote, start) {
			return start + 1
		}
	}
	return 0
}

func normalizeSpace(line string) string {
	return strings.Join(strings.Fields(line), SPACE)
}
