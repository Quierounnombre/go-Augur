package plan

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const SOURCE = `package auth

func Logout(ctx context.Context, id string) error {
	err := store.DeleteAccess(ctx, id)
	if err != nil {
		return err
	}
	return nil
}
`

func resolver(t *testing.T) func(string) (string, error) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "logout.go"), []byte(SOURCE), 0o644); err != nil {
		t.Fatal(err)
	}
	return func(name string) (string, error) {
		if name == ".env" {
			return "", errors.New(".env is denied")
		}
		return filepath.Join(dir, name), nil
	}
}

func newFinding(evidence ...Evidence) Finding {
	return Finding{Title: "t", Severity: SEVERITY_HIGH, Claim: "c", Reasoning: "r", Evidence: evidence}
}

func TestVerify(t *testing.T) {
	resolve := resolver(t)
	cases := []struct {
		name    string
		finding Finding
		status  string
		errWith string
	}{
		{"no evidence is suspected", newFinding(), STATUS_SUSPECTED, ""},
		{"exact line", newFinding(Evidence{"logout.go", 4, "err := store.DeleteAccess(ctx, id)"}), STATUS_EVIDENCED, ""},
		{"whitespace differs", newFinding(Evidence{"logout.go", 4, "  err :=   store.DeleteAccess(ctx, id)  "}), STATUS_EVIDENCED, ""},
		{"multi-line", newFinding(Evidence{"logout.go", 5, "if err != nil {\n\t\treturn err\n\t}"}), STATUS_EVIDENCED, ""},
		{"two quotes", newFinding(Evidence{"logout.go", 1, "package auth"}, Evidence{"logout.go", 8, "return nil"}), STATUS_EVIDENCED, ""},
		{"wrong line", newFinding(Evidence{"logout.go", 6, "err := store.DeleteAccess(ctx, id)"}), "", "appears at line 4"},
		{"invented code", newFinding(Evidence{"logout.go", 4, "store.DeleteRefresh(ctx, id)"}), "", "not found"},
		{"one bad quote fails all", newFinding(Evidence{"logout.go", 1, "package auth"}, Evidence{"logout.go", 2, "package auth"}), "", "appears at line 1"},
		{"past the end", newFinding(Evidence{"logout.go", 99, "return nil"}), "", "appears at line 8"},
		{"empty quote", newFinding(Evidence{"logout.go", 4, " \n "}), "", "quote is empty"},
		{"denied file", newFinding(Evidence{".env", 1, "X=1"}), "", "denied"},
		{"missing file", newFinding(Evidence{"nope.go", 1, "x"}), "", "read nope.go"},
		{"bad severity", Finding{Title: "t", Severity: "critical", Claim: "c"}, "", "severity"},
		{"no claim", Finding{Title: "t", Severity: SEVERITY_LOW}, "", "claim"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, err := Verify(tc.finding, resolve)
			if tc.errWith != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errWith) {
					t.Fatalf("got %q, %v; want error with %q", status, err, tc.errWith)
				}
				return
			}
			if err != nil || status != tc.status {
				t.Fatalf("got %q, %v; want %q", status, err, tc.status)
			}
		})
	}
}
