package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type namedBox struct {
	name string
	box  *Box
}

// testCgroupBox makes a box in a fresh cgroup below the test's own, or skips
// when this machine cannot give one (no cgroup2, no permission, or a needed
// controller is bound elsewhere).
func testCgroupBox(t *testing.T, limits BoxLimits) *Box {
	t.Helper()
	mount, err := cgroupMount()
	if err != nil {
		t.Skipf("no cgroup2: %v", err)
	}
	relative, err := unifiedPath()
	if err != nil {
		t.Skipf("no cgroup2: %v", err)
	}
	base := filepath.Join(mount, relative)
	// Alone in a delegated cgroup (the test binary started with
	// systemd-run --user --scope -p Delegate=yes): claim it as Augur does,
	// so the controllers can be enabled below it.
	if requireAlone(base) == nil {
		if _, err := cgroupBox(limits); err != nil {
			t.Logf("could not claim %s: %v", base, err)
		}
	}
	dir := filepath.Join(base, fmt.Sprintf("augur-test-%d-%d", os.Getpid(), time.Now().UnixNano()))
	if err := os.Mkdir(dir, CGROUP_DIR_MODE); err != nil {
		t.Skipf("cannot create a cgroup: %v", err)
	}
	t.Cleanup(func() { os.Remove(dir) })
	if err := requireControllers(dir, limits); err != nil {
		t.Skipf("controllers: %v", err)
	}
	box, err := newBoxAt(dir, limits)
	if err != nil {
		t.Skipf("cgroup box: %v", err)
	}
	t.Cleanup(func() {
		if err := box.Close(); err != nil {
			t.Error(err)
		}
	})
	return box
}

// boxes is every kind of box this machine supports.
func boxes(t *testing.T) []namedBox {
	t.Helper()
	all := []namedBox{{name: "process-group", box: &Box{}}}
	mount, err := cgroupMount()
	relative, pathErr := unifiedPath()
	if err == nil && pathErr == nil {
		probe := filepath.Join(mount, relative, fmt.Sprintf("augur-probe-%d", os.Getpid()))
		if os.Mkdir(probe, CGROUP_DIR_MODE) == nil {
			os.Remove(probe)
			all = append(all, namedBox{name: "cgroup", box: testCgroupBox(t, BoxLimits{})})
		}
	}
	return all
}

// uniqueSleep is a sleep command line pgrep can find without matching
// anything else.
func uniqueSleep() string {
	return fmt.Sprintf("sleep 3%d.%09d", time.Now().Second(), time.Now().Nanosecond())
}

func survivors(t *testing.T, pattern string) string {
	t.Helper()
	if _, err := exec.LookPath("pgrep"); err != nil {
		t.Skip("pgrep not available to check for survivors")
	}
	time.Sleep(100 * time.Millisecond)
	out, _ := exec.Command("pgrep", "-f", pattern).Output()
	return strings.TrimSpace(string(out))
}

func alias(script string) []string {
	return []string{"-c", "alias.x=!" + script, "x"}
}

func TestRunRefusesWithoutBox(t *testing.T) {
	_, err := Run(context.Background(), Request{Binary: GIT, Args: []string{"--version"}, Timeout: time.Second, MaxBytes: 100})
	if err == nil || !strings.Contains(err.Error(), "no box") {
		t.Fatalf("ran without a box: %v", err)
	}
}

func TestRunCapturesOutputAndExitCode(t *testing.T) {
	for _, each := range boxes(t) {
		t.Run(each.name, func(t *testing.T) {
			ctx := context.Background()
			ok, err := Run(ctx, Request{Binary: GIT, Args: []string{"--version"}, Timeout: 5 * time.Second, MaxBytes: 1000, Box: each.box})
			if err != nil || ok.ExitCode != 0 || !strings.HasPrefix(ok.Output, "git version") {
				t.Fatalf("got %+v, %v", ok, err)
			}
			bad, err := Run(ctx, Request{Binary: GIT, Args: []string{"no-such-command"}, Timeout: 5 * time.Second, MaxBytes: 1000, Box: each.box})
			if err != nil {
				t.Fatalf("non-zero exit returned an error: %v", err)
			}
			if bad.ExitCode == 0 || bad.Output == "" {
				t.Fatalf("got %+v", bad)
			}
		})
	}
}

func TestRunCapsOutput(t *testing.T) {
	result, err := Run(context.Background(), Request{Binary: GIT, Args: []string{"help", "-a"}, Timeout: 5 * time.Second, MaxBytes: 64, Box: &Box{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Output) != 64 || !result.Truncated {
		t.Fatalf("len %d truncated %v", len(result.Output), result.Truncated)
	}
}

// The alias runs a shell that starts sleep: a grandchild. The timeout must
// kill the whole call, not only git.
func TestRunTimeoutKillsGrandchild(t *testing.T) {
	for _, each := range boxes(t) {
		t.Run(each.name, func(t *testing.T) {
			sleep := uniqueSleep()
			start := time.Now()
			result, err := Run(context.Background(), Request{Binary: GIT, Args: alias(sleep), Timeout: 300 * time.Millisecond, MaxBytes: 1000, Box: each.box})
			if err != nil {
				t.Fatal(err)
			}
			if !result.TimedOut {
				t.Fatalf("not marked as timed out: %+v", result)
			}
			if elapsed := time.Since(start); elapsed > 5*time.Second {
				t.Fatalf("took %v", elapsed)
			}
			if left := survivors(t, sleep); left != "" {
				t.Fatalf("grandchild survived: %s", left)
			}
		})
	}
}

// The program exits at once but leaves a child behind that keeps the output
// pipe open. Run must neither wait for it nor leave it running.
func TestRunKillsBackgroundChildAfterExit(t *testing.T) {
	for _, each := range boxes(t) {
		t.Run(each.name, func(t *testing.T) {
			sleep := uniqueSleep()
			start := time.Now()
			result, err := Run(context.Background(), Request{Binary: GIT, Args: alias(sleep + " & echo started"), Timeout: 20 * time.Second, MaxBytes: 1000, Box: each.box})
			if err != nil {
				t.Fatal(err)
			}
			if result.TimedOut || !strings.Contains(result.Output, "started") {
				t.Fatalf("got %+v", result)
			}
			if elapsed := time.Since(start); elapsed > KILL_GRACE+3*time.Second {
				t.Fatalf("waited %v for the leftover", elapsed)
			}
			if left := survivors(t, sleep); left != "" {
				t.Fatalf("background child survived: %s", left)
			}
		})
	}
}

// setsid takes the child out of the process group: only a cgroup catches it.
func TestRunKillsDetachedChild(t *testing.T) {
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("setsid not available")
	}
	box := testCgroupBox(t, BoxLimits{})
	sleep := uniqueSleep()
	_, err := Run(context.Background(), Request{Binary: GIT, Args: alias("setsid -f " + sleep + " </dev/null >/dev/null 2>&1; echo detached"), Timeout: 20 * time.Second, MaxBytes: 1000, Box: box})
	if err != nil {
		t.Fatal(err)
	}
	if left := survivors(t, sleep); left != "" {
		t.Fatalf("detached child survived: %s", left)
	}
}

func TestRunStopsForkLoop(t *testing.T) {
	for _, each := range boxes(t) {
		t.Run(each.name, func(t *testing.T) {
			sleep := uniqueSleep()
			result, err := Run(context.Background(), Request{Binary: GIT, Args: alias("while :; do " + sleep + " & done"), Timeout: 300 * time.Millisecond, MaxBytes: 1000, Box: each.box})
			if err != nil {
				t.Fatal(err)
			}
			if !result.TimedOut {
				t.Fatalf("got %+v", result)
			}
			if left := survivors(t, sleep); left != "" {
				t.Fatalf("%d processes survived", len(strings.Fields(left)))
			}
		})
	}
}

func TestRunProcessLimit(t *testing.T) {
	box := testCgroupBox(t, BoxLimits{Procs: 16})
	sleep := uniqueSleep()
	result, err := Run(context.Background(), Request{Binary: GIT, Args: alias("while :; do " + sleep + " & done"), Timeout: time.Second, MaxBytes: 1000, Box: box})
	if err != nil {
		t.Fatal(err)
	}
	if result.Limit != LIMIT_PROCS {
		t.Fatalf("limit not reported: %+v", result)
	}
	if left := survivors(t, sleep); left != "" {
		t.Fatalf("processes survived: %s", left)
	}
}

func TestRunMemoryLimit(t *testing.T) {
	box := testCgroupBox(t, BoxLimits{MemoryMB: 64})
	result, err := Run(context.Background(), Request{Binary: GIT, Args: alias(`x=$(head -c 400000000 /dev/zero | tr "\0" a); echo ${#x}`), Timeout: 20 * time.Second, MaxBytes: 1000, Box: box})
	if err != nil {
		t.Fatal(err)
	}
	if result.Limit != LIMIT_MEMORY {
		t.Fatalf("limit not reported: %+v", result)
	}
}

// A crashed run leaves a populated call cgroup behind: the next box clears it.
func TestBoxCloseClearsLeftovers(t *testing.T) {
	box := testCgroupBox(t, BoxLimits{})
	jail, err := box.open()
	if err != nil {
		t.Fatal(err)
	}
	sleep := uniqueSleep()
	cmd := exec.Command("sh", "-c", sleep)
	cmd.SysProcAttr = jail.procAttr()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := box.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("leftover was not killed")
	}
	if _, err := os.Stat(jail.dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("call cgroup not removed: %v", err)
	}
}

func TestRequireControllers(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FILE_CONTROLLERS), []byte("cpu memory pids\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := requireControllers(dir, BoxLimits{Procs: 1, MemoryMB: 1, CPUPercent: 1}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FILE_CONTROLLERS), []byte("cpu\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := requireControllers(dir, BoxLimits{Procs: 1}); err == nil || !strings.Contains(err.Error(), "pids") {
		t.Fatalf("missing pids not reported: %v", err)
	}
}

func TestMountPoint(t *testing.T) {
	mount, found := mountPoint("35 24 0:30 / /sys/fs/cgroup rw,nosuid shared:9 - cgroup2 cgroup2 rw,nsdelegate")
	if !found || mount != "/sys/fs/cgroup" {
		t.Fatalf("got %q %v", mount, found)
	}
	if _, found := mountPoint("36 24 0:31 / /sys/fs/cgroup/pids rw - cgroup cgroup rw,pids"); found {
		t.Fatal("v1 mount taken as cgroup2")
	}
}

func TestClaimNeedsOwnCgroup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FILE_CONTROLLERS), []byte("cpu memory pids\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FILE_PROCS), []byte(fmt.Sprintf("%d\n1\n", os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	err := claim(dir, BoxLimits{Procs: 1})
	if err == nil || !strings.Contains(err.Error(), "shared") {
		t.Fatalf("claimed a shared cgroup: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, SUPERVISOR_DIR)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("touched a shared cgroup")
	}
}

// go test shares its cgroup with the go command, so NewBox must refuse here
// unless running unconfined is allowed.
func TestNewBoxFailsClosed(t *testing.T) {
	box, err := NewBox(BoxConfig{Limits: BoxLimits{Procs: 1}})
	if err == nil {
		box.Close()
		t.Skip("running alone in a delegated cgroup: nothing to check")
	}
	box, err = NewBox(BoxConfig{Limits: BoxLimits{Procs: 1}, AllowNoCgroup: true})
	if err != nil || box.Confined() {
		t.Fatalf("got %+v, %v", box, err)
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
