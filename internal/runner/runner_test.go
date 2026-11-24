package runner

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRunCapturesOutputAndExitCode(t *testing.T) {
	ctx := context.Background()
	ok, err := Run(ctx, Request{Binary: GIT, Args: []string{"--version"}, Timeout: 5 * time.Second, MaxBytes: 1000})
	if err != nil || ok.ExitCode != 0 || !strings.HasPrefix(ok.Output, "git version") {
		t.Fatalf("got %+v, %v", ok, err)
	}
	bad, err := Run(ctx, Request{Binary: GIT, Args: []string{"no-such-command"}, Timeout: 5 * time.Second, MaxBytes: 1000})
	if err != nil {
		t.Fatalf("non-zero exit returned an error: %v", err)
	}
	if bad.ExitCode == 0 || bad.Output == "" {
		t.Fatalf("got %+v", bad)
	}
}

func TestRunCapsOutput(t *testing.T) {
	result, err := Run(context.Background(), Request{Binary: GIT, Args: []string{"help", "-a"}, Timeout: 5 * time.Second, MaxBytes: 64})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Output) != 64 || !result.Truncated {
		t.Fatalf("len %d truncated %v", len(result.Output), result.Truncated)
	}
}

// The alias runs a shell that starts sleep: a grandchild. The timeout must
// kill the whole group, not only git.
func TestRunTimeoutKillsProcessGroup(t *testing.T) {
	marker := "augur-runner-test-" + time.Now().Format("150405.000000")
	start := time.Now()
	result, err := Run(context.Background(), Request{
		Binary:   GIT,
		Args:     []string{"-c", "alias.slow=!sleep 30 # " + marker, "slow"},
		Timeout:  300 * time.Millisecond,
		MaxBytes: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.TimedOut {
		t.Fatalf("not marked as timed out: %+v", result)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("took %v", elapsed)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := exec.LookPath("pgrep"); err != nil {
		t.Skip("pgrep not available to check for survivors")
	}
	if out, _ := exec.Command("pgrep", "-f", marker).Output(); len(out) > 0 {
		t.Fatalf("grandchild survived: %s", out)
	}
}

func TestChildEnvDropsKeys(t *testing.T) {
	t.Setenv("AUGUR_API_KEY", "secret")
	t.Setenv("AUGUR_API_KEY_FILE", "/x")
	t.Setenv("AUGUR_KEEP", "yes")
	env := strings.Join(childEnv(), "\n")
	if strings.Contains(env, "AUGUR_API_KEY") {
		t.Fatal("key leaked into child env")
	}
	if !strings.Contains(env, "AUGUR_KEEP=yes") {
		t.Fatal("unrelated variable dropped")
	}
	if os.Getenv("AUGUR_API_KEY") != "secret" {
		t.Fatal("own environment changed")
	}
}

func TestUnknownBinary(t *testing.T) {
	if _, err := Run(context.Background(), Request{Binary: Binary(99), Timeout: time.Second}); err == nil {
		t.Fatal("unknown binary ran")
	}
}
