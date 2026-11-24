package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Dir is the state directory of a repo: outside the repo, named after it
// plus a short hash of its full path or URL, so two repos named alike never
// share a plan.
func Dir(target string) (string, error) {
	base := os.Getenv(STATE_ENV)
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home: %w", err)
		}
		base = filepath.Join(home, STATE_DIR)
	}
	sum := sha256.Sum256([]byte(target))
	name := filepath.Base(strings.TrimSuffix(strings.TrimRight(target, "/"), ".git"))
	return filepath.Join(base, APP_DIR, name+"-"+hex.EncodeToString(sum[:])[:HASH_CHARS]), nil
}

// Open returns the plan in dir, creating it with empty sections if needed.
func Open(dir string, name string) (*Plan, error) {
	err := os.MkdirAll(filepath.Join(dir, RUNS_DIR), DIR_MODE)
	if err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	plan := &Plan{path: filepath.Join(dir, FILE_NAME)}
	_, err = os.Stat(plan.path)
	if err == nil {
		return plan, nil
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("stat plan: %w", err)
	}
	var skeleton strings.Builder
	fmt.Fprintf(&skeleton, "# Augur plan: %s\n", name)
	for _, section := range sections() {
		fmt.Fprintf(&skeleton, "\n%s%s\n", HEADER_PREFIX, section)
	}
	return plan, plan.write(skeleton.String())
}

// Path is the plan file.
func (plan *Plan) Path() string {
	return plan.path
}

// Content is the whole plan, including the user's answers.
func (plan *Plan) Content() (string, error) {
	data, err := os.ReadFile(plan.path)
	if err != nil {
		return "", fmt.Errorf("read plan: %w", err)
	}
	return string(data), nil
}

// Note appends to Learned, Questions or Proposed changes and returns the id
// given to questions and changes.
func (plan *Plan) Note(kind string, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New(EMPTY_TEXT)
	}
	switch kind {
	case NOTE_LEARNED:
		return "", plan.append(SECTION_LEARNED, "- "+indent(text))
	case NOTE_QUESTION:
		return plan.appendNumbered(SECTION_QUESTION, QUESTION_ID_RE, "Q", func(id string) string {
			return fmt.Sprintf("- %s: %s\n\t- Answer:", id, indent(text))
		})
	case NOTE_CHANGE:
		return plan.appendNumbered(SECTION_CHANGES, CHANGE_ID_RE, "P", func(id string) string {
			return fmt.Sprintf("- [ ] %s: %s", id, indent(text))
		})
	}
	return "", fmt.Errorf("unknown note kind %q; use %s, %s or %s", kind, NOTE_LEARNED, NOTE_QUESTION, NOTE_CHANGE)
}

// AddFinding records a finding whose evidence was already verified.
func (plan *Plan) AddFinding(finding Finding, status string) (string, error) {
	return plan.appendNumbered(SECTION_FINDINGS, FINDING_ID_RE, "F", func(id string) string {
		return renderFinding(id, finding, status)
	})
}

// AddRequest records an access request and how to make it permanent.
func (plan *Plan) AddRequest(request AccessRequest) (string, error) {
	return plan.appendNumbered(SECTION_ACCESS, REQUEST_ID_RE, "R", func(id string) string {
		outcome := DENIED_TEXT
		if request.Allowed {
			outcome = ALLOWED_TEXT
		}
		entry := fmt.Sprintf("- %s: %s %s: %s (%s)\n\t- Reason: %s", id, request.Kind, request.Target, outcome, request.When, indent(request.Reason))
		if request.Nix != "" {
			entry += "\n\t- Permanent: `" + request.Nix + "`"
		}
		return entry
	})
}

// AddSummary records the model's closing text for a run under Learned.
func (plan *Plan) AddSummary(run string, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	return plan.append(SECTION_LEARNED, fmt.Sprintf("- Run %s summary:\n\t%s", run, indent(text)))
}

func renderFinding(id string, finding Finding, status string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "### %s [%s] [%s] %s\n", id, finding.Severity, status, oneLine(finding.Title))
	fmt.Fprintf(&out, "- Claim: %s\n", indent(finding.Claim))
	if len(finding.Evidence) > 0 {
		out.WriteString("- Evidence:\n")
	}
	for _, evidence := range finding.Evidence {
		fmt.Fprintf(&out, "\t- %s:%d\n\t\t```\n\t\t%s\n\t\t```\n", evidence.File, evidence.Line, strings.ReplaceAll(evidence.Quote, NEWLINE, "\n\t\t"))
	}
	fmt.Fprintf(&out, "- Reasoning: %s", indent(finding.Reasoning))
	if strings.TrimSpace(finding.Test) != "" {
		fmt.Fprintf(&out, "\n- Test:\n\t```go\n\t%s\n\t```", strings.ReplaceAll(strings.TrimSpace(finding.Test), NEWLINE, "\n\t"))
	}
	return out.String()
}

func (plan *Plan) appendNumbered(section string, pattern string, prefix string, render func(string) string) (string, error) {
	content, err := plan.Content()
	if err != nil {
		return "", err
	}
	id := prefix + strconv.Itoa(nextID(content, pattern))
	return id, plan.append(section, render(id))
}

func nextID(content string, pattern string) int {
	highest := FIRST_ID - 1
	for _, match := range regexp.MustCompile(pattern).FindAllStringSubmatch(content, -1) {
		number, err := strconv.Atoi(match[1])
		if err == nil && number > highest {
			highest = number
		}
	}
	return highest + 1
}

// append inserts entry at the end of a section, before the next header.
func (plan *Plan) append(section string, entry string) error {
	content, err := plan.Content()
	if err != nil {
		return err
	}
	lines := strings.Split(content, NEWLINE)
	start := indexOf(lines, HEADER_PREFIX+section)
	if start < 0 {
		lines = append(lines, "", HEADER_PREFIX+section)
		start = len(lines) - 1
	}
	end := indexPrefix(lines, HEADER_PREFIX, start+1)
	insert := end
	for insert > start+1 && strings.TrimSpace(lines[insert-1]) == "" {
		insert--
	}
	block := []string{entry}
	if insert < len(lines) {
		block = append(block, "")
	}
	updated := append(append(append([]string{}, lines[:insert]...), block...), lines[end:]...)
	return plan.write(strings.TrimRight(strings.Join(updated, NEWLINE), NEWLINE) + NEWLINE)
}

func indexOf(lines []string, wanted string) int {
	for index := range lines {
		if strings.TrimSpace(lines[index]) == wanted {
			return index
		}
	}
	return -1
}

func indexPrefix(lines []string, prefix string, from int) int {
	for index := from; index < len(lines); index++ {
		if strings.HasPrefix(lines[index], prefix) {
			return index
		}
	}
	return len(lines)
}

// write replaces the file atomically, so a crash never leaves half a plan.
func (plan *Plan) write(content string) error {
	tmp := plan.path + TMP_SUFFIX
	err := os.WriteFile(tmp, []byte(content), FILE_MODE)
	if err != nil {
		return fmt.Errorf("write plan: %w", err)
	}
	err = os.Rename(tmp, plan.path)
	if err != nil {
		return fmt.Errorf("replace plan: %w", err)
	}
	return nil
}

// indent keeps multi-line text inside its list item.
func indent(text string) string {
	return strings.ReplaceAll(strings.TrimSpace(text), NEWLINE, NEWLINE+INDENT)
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), SPACE)
}
