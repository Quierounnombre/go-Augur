package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func open(t *testing.T) *Plan {
	t.Helper()
	plan, err := Open(t.TempDir(), "janus")
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func readPlan(t *testing.T, plan *Plan) string {
	t.Helper()
	text, err := plan.Content()
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestOpenCreatesSkeletonOnce(t *testing.T) {
	dir := t.TempDir()
	plan, err := Open(dir, "janus")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Note(NOTE_LEARNED, "kept"); err != nil {
		t.Fatal(err)
	}
	again, err := Open(dir, "janus")
	if err != nil {
		t.Fatal(err)
	}
	text := readPlan(t, again)
	for _, section := range sections() {
		if strings.Count(text, "## "+section) != 1 {
			t.Fatalf("section %q not exactly once:\n%s", section, text)
		}
	}
	if !strings.Contains(text, "- kept") {
		t.Fatal("reopening wiped the plan")
	}
	info, err := os.Stat(plan.Path())
	if err != nil || info.Mode().Perm() != FILE_MODE {
		t.Fatalf("mode %v, %v", info.Mode().Perm(), err)
	}
}

func TestNotesLandInTheirSectionsWithIDs(t *testing.T) {
	plan := open(t)
	steps := []struct{ kind, text, id string }{
		{NOTE_LEARNED, "entry point is cmd/janus", ""},
		{NOTE_QUESTION, "revoke every session?", "Q1"},
		{NOTE_CHANGE, "revoke refresh tokens", "P1"},
		{NOTE_QUESTION, "keep JWKS cache?", "Q2"},
		{NOTE_LEARNED, "uses gin\nand dex", ""},
	}
	for _, step := range steps {
		id, err := plan.Note(step.kind, step.text)
		if err != nil || id != step.id {
			t.Fatalf("Note(%s) = %q, %v; want %q", step.kind, id, err, step.id)
		}
	}
	text := readPlan(t, plan)
	learned := between(text, "## Learned", "## Findings")
	if !strings.Contains(learned, "- entry point is cmd/janus") || !strings.Contains(learned, "- uses gin\n\tand dex") {
		t.Fatalf("learned section:\n%s", learned)
	}
	questions := between(text, "## Questions", "## Access requests")
	if !strings.Contains(questions, "- Q1: revoke every session?\n\t- Answer:") || !strings.Contains(questions, "- Q2:") {
		t.Fatalf("questions section:\n%s", questions)
	}
	if !strings.Contains(between(text, "## Proposed changes", ""), "- [ ] P1: revoke refresh tokens") {
		t.Fatalf("changes:\n%s", text)
	}
	if _, err := plan.Note("todo", "x"); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if _, err := plan.Note(NOTE_LEARNED, "   "); err == nil {
		t.Fatal("empty note accepted")
	}
}

// IDs continue across runs and survive the user ticking boxes.
func TestIDsContinueAfterUserEdits(t *testing.T) {
	plan := open(t)
	if _, err := plan.Note(NOTE_CHANGE, "first"); err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(readPlan(t, plan), "- [ ] P1", "- [x] P1", 1)
	if err := os.WriteFile(plan.Path(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	id, err := plan.Note(NOTE_CHANGE, "second")
	if err != nil || id != "P2" {
		t.Fatalf("got %q, %v", id, err)
	}
	if !strings.Contains(readPlan(t, plan), "- [x] P1: first") {
		t.Fatal("user's approval lost")
	}
}

func TestFindingAndRequestRendering(t *testing.T) {
	plan := open(t)
	finding := Finding{
		Title:     "Refresh token survives logout",
		Severity:  SEVERITY_HIGH,
		Claim:     "logout deletes the access token only",
		Evidence:  []Evidence{{File: "auth/logout.go", Line: 41, Quote: "store.DeleteAccess(ctx, id)"}},
		Reasoning: "refresh is never touched",
		Test:      "func TestF1(t *testing.T) {}",
	}
	id, err := plan.AddFinding(finding, STATUS_EVIDENCED)
	if err != nil || id != "F1" {
		t.Fatalf("%q %v", id, err)
	}
	reqID, err := plan.AddRequest(AccessRequest{Kind: "http", Target: "pkg.go.dev", Reason: "read docs", Allowed: true, Nix: `http.allow = [ "pkg.go.dev" ];`, When: "run-1"})
	if err != nil || reqID != "R1" {
		t.Fatalf("%q %v", reqID, err)
	}
	text := readPlan(t, plan)
	for _, want := range []string{
		"### F1 [high] [evidenced] Refresh token survives logout",
		"\t- auth/logout.go:41",
		"store.DeleteAccess(ctx, id)",
		"- Test:\n\t```go\n\tfunc TestF1",
		"- R1: http pkg.go.dev: allowed for this run (run-1)",
		"- Permanent: `http.allow = [ \"pkg.go.dev\" ];`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Index(text, "### F1") > strings.Index(text, "## Questions") {
		t.Fatal("finding outside its section")
	}
}

func TestDirIsStableAndDistinct(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/state")
	first, err := Dir("/home/v/code/janus")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := Dir("/home/v/code/janus")
	other, _ := Dir("/home/v/old/janus")
	url, _ := Dir("https://github.com/Quierounnombre/go-Edil.git")
	if first != again || first == other || !strings.HasPrefix(filepath.Base(first), "janus-") {
		t.Fatalf("%s %s %s", first, again, other)
	}
	if !strings.HasPrefix(filepath.Base(url), "go-Edil-") || !strings.HasPrefix(url, "/state/augur/") {
		t.Fatal(url)
	}
}

func between(text string, from string, to string) string {
	start := strings.Index(text, from)
	if to == "" {
		return text[start:]
	}
	return text[start:strings.Index(text, to)]
}
