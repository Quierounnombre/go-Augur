package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"augur/internal/remote"
)

const NOBODY = 65534

// The gate re-executes itself (/proc/self/exe) to apply the limits: here
// that is the test binary.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == SHIM_ARG {
		os.Exit(Shim(os.Args[2:], os.Stderr))
	}
	os.Exit(m.Run())
}

// asNobody re-runs the current test as an unprivileged user when running
// as root, because the gate refuses root. It returns true in the parent.
func asNobody(t *testing.T) bool {
	t.Helper()
	if os.Geteuid() != ROOT_UID {
		return false
	}
	dir, err := os.MkdirTemp("", "gate-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "gate.test")
	data, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, data, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run=^"+t.Name()+"$", "-test.v", "-test.count=1")
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=/tmp", "HOME=/tmp"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: NOBODY, Gid: NOBODY}}
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS") {
		t.Fatalf("as nobody: %v\n%s", err, out)
	}
	return true
}

func unique() string {
	return fmt.Sprintf("4%d.%09d", time.Now().Second(), time.Now().Nanosecond())
}

func survivors(t *testing.T, pattern string) string {
	t.Helper()
	time.Sleep(100 * time.Millisecond)
	out, _ := exec.Command("pgrep", "-f", pattern).Output()
	return strings.TrimSpace(string(out))
}

// run executes line through the gate and returns the exit code and output.
func runGate(t *testing.T, cfg Config, line string) (int, string) {
	t.Helper()
	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	cfg.Limits = cfg.Limits.WithDefaults()
	code := Run(context.Background(), cfg, line, out, out)
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(out)
	if err != nil {
		t.Fatal(err)
	}
	return code, string(data)
}

func config(commands map[string]remote.Command) Config {
	// Procs is high: a test that is not about the process limit must not
	// fail because the user already runs many tasks (a build user does).
	return Config{Commands: commands, Limits: remote.Limits{TimeoutS: 5, Procs: 4096, MemoryMB: 256}}
}

func TestRefusesRoot(t *testing.T) {
	if os.Geteuid() != ROOT_UID {
		t.Skip("not root")
	}
	code, out := runGate(t, config(map[string]remote.Command{"id": {Run: []string{"id"}}}), "id")
	if code != EXIT_REFUSED || !strings.Contains(out, "root") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestRefusesWhatItDoesNotKnow(t *testing.T) {
	if asNobody(t) {
		return
	}
	cfg := config(map[string]remote.Command{"echo": {Run: []string{"echo", "{word}"}, Params: map[string]string{"word": "[a-z]+"}}})
	for _, line := range []string{"rm x=1", "echo", "echo word=ABC", "echo word=a;id", "echo word=a other=b", "", "echo word=$(id)"} {
		code, out := runGate(t, cfg, line)
		if code != EXIT_REFUSED || !strings.Contains(out, "refused") {
			t.Fatalf("%q: exit %d: %s", line, code, out)
		}
	}
}

func TestRunsWithoutShell(t *testing.T) {
	if asNobody(t) {
		return
	}
	cfg := config(map[string]remote.Command{
		"echo": {Run: []string{"echo", "{word}", "$HOME;id"}, Params: map[string]string{"word": "[a-z]+"}},
		"fail": {Run: []string{"sh", "-c", "exit 3"}},
	})
	code, out := runGate(t, cfg, "echo word=hello")
	if code != EXIT_OK || out != "hello $HOME;id\n" {
		t.Fatalf("exit %d: %q", code, out)
	}
	code, _ = runGate(t, cfg, "fail")
	if code != 3 {
		t.Fatalf("exit code not passed back: %d", code)
	}
}

// Each check is one program and no fork: RLIMIT_NPROC counts every task of
// the user, and a build user (or go test itself) may already be near 40.
func TestAppliesLimits(t *testing.T) {
	if asNobody(t) {
		return
	}
	cfg := config(map[string]remote.Command{
		"limits": {Run: []string{"cat", "/proc/self/limits"}},
		"nice":   {Run: []string{"nice"}},
		"ionice": {Run: []string{"ionice"}},
	})
	cfg.Limits = remote.Limits{TimeoutS: 5, Procs: 40, MemoryMB: 300}
	_, limits := runGate(t, cfg, "limits")
	for _, want := range []string{"Max processes", "Max address space"} {
		value := limitValue(limits, want)
		expected := map[string]string{"Max processes": "40", "Max address space": fmt.Sprint(300 * 1024 * 1024)}[want]
		if value != expected {
			t.Fatalf("%s: %q, want %s\n%s", want, value, expected, limits)
		}
	}
	if _, out := runGate(t, cfg, "nice"); strings.TrimSpace(out) != "19" {
		t.Fatalf("nice: %q", out)
	}
	if _, out := runGate(t, cfg, "ionice"); strings.TrimSpace(out) != "idle" {
		t.Fatalf("ionice: %q", out)
	}
}

// limitValue is the soft limit on the line of /proc/self/limits that starts
// with name.
func limitValue(limits string, name string) string {
	for _, line := range strings.Split(limits, "\n") {
		rest, found := strings.CutPrefix(line, name)
		if found {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				return fields[0]
			}
		}
	}
	return ""
}

// The command exits at once and leaves children behind, one of them out of
// the process group: none may survive. config's process limit is high on
// purpose: this test is about cleanup, not the limit.
func TestNothingOutlivesTheCommand(t *testing.T) {
	if asNobody(t) {
		return
	}
	stay, escape := unique(), unique()
	cfg := config(map[string]remote.Command{"leave": {Run: []string{"sh", "-c", "sleep " + stay + " & setsid sleep " + escape + " & sleep 0.3; echo left"}}})
	start := time.Now()
	code, out := runGate(t, cfg, "leave")
	if code != EXIT_OK || !strings.Contains(out, "left") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("took %v", elapsed)
	}
	if left := survivors(t, "sleep "+stay) + survivors(t, "sleep "+escape); left != "" {
		t.Fatalf("survived: %s", left)
	}
}

// A fork loop hits the process limit at once; whatever it started dies.
func TestForkLoopIsContained(t *testing.T) {
	if asNobody(t) {
		return
	}
	marker := unique()
	cfg := config(map[string]remote.Command{"bomb": {Run: []string{"sh", "-c", "while :; do sleep " + marker + " & done"}}})
	cfg.Limits = remote.Limits{TimeoutS: 2, Procs: 24, MemoryMB: 256}
	start := time.Now()
	code, out := runGate(t, cfg, "bomb")
	if code == EXIT_OK || !(strings.Contains(out, "fork") || strings.Contains(out, "killed after")) {
		t.Fatalf("exit %d: %.300s", code, out)
	}
	if elapsed := time.Since(start); elapsed > 6*time.Second {
		t.Fatalf("took %v", elapsed)
	}
	if left := survivors(t, "sleep "+marker); left != "" {
		t.Fatalf("%d survived", len(strings.Fields(left)))
	}
}

func TestTimeoutKillsTheGroup(t *testing.T) {
	if asNobody(t) {
		return
	}
	marker := unique()
	cfg := config(map[string]remote.Command{"slow": {Run: []string{"sh", "-c", "sleep " + marker + "; echo never"}}})
	cfg.Limits = remote.Limits{TimeoutS: 1, Procs: 4096, MemoryMB: 256}
	code, out := runGate(t, cfg, "slow")
	if code != EXIT_TIMEOUT || !strings.Contains(out, "killed after 1s") || strings.Contains(out, "never") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if left := survivors(t, "sleep "+marker); left != "" {
		t.Fatalf("survived: %s", left)
	}
}

func TestLoadFailsClosed(t *testing.T) {
	dir := t.TempDir()
	write := func(cfg any) string {
		data, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "gate.json")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	bad := []any{
		map[string]any{},
		map[string]any{"commands": map[string]any{"x": map[string]any{"run": []string{"cat", "{f}"}}}},
		map[string]any{"commands": map[string]any{"Bad Name": map[string]any{"run": []string{"df"}}}},
	}
	for _, cfg := range bad {
		if _, err := Load(write(cfg)); err == nil {
			t.Fatalf("accepted %v", cfg)
		}
	}
	cfg, err := Load(write(map[string]any{"commands": map[string]any{"disk": map[string]any{"run": []string{"df", "-h"}}}}))
	if err != nil || cfg.Limits.TimeoutS != remote.DEFAULT_TIMEOUT_S {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	if _, err := Load(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("missing config accepted")
	}
}
