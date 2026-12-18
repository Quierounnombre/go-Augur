package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"augur/internal/config"
	"augur/internal/remote"
	"augur/internal/runner"
	"augur/internal/scope"
)

// sshServer is a real sshd on 127.0.0.1 that only the test's key can use,
// running as the current user: the "server" is this machine, so the tests
// can look for leftovers with pgrep.
type sshServer struct {
	host config.SSHHost
	dir  string
}

func startSSHD(t *testing.T, forced string) sshServer {
	t.Helper()
	sshd, err := exec.LookPath("sshd")
	if err != nil {
		sshd = "/usr/sbin/sshd"
	}
	keygen, keygenErr := exec.LookPath("ssh-keygen")
	if _, statErr := os.Stat(sshd); statErr != nil || keygenErr != nil {
		t.Skip("sshd or ssh-keygen not available")
	}
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("ssh not available")
	}
	current, err := user.Current()
	must(t, err)
	requireLoginShell(t, current.Username)
	dir := t.TempDir()
	for _, key := range []string{"host_key", "client_key"} {
		out, keyErr := exec.Command(keygen, "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(dir, key)).CombinedOutput()
		if keyErr != nil {
			t.Fatalf("ssh-keygen: %v %s", keyErr, out)
		}
	}
	clientPub, err := os.ReadFile(filepath.Join(dir, "client_key.pub"))
	must(t, err)
	options := "restrict"
	if forced != "" {
		options = fmt.Sprintf("command=%q,restrict", forced)
	}
	must(t, os.WriteFile(filepath.Join(dir, "authorized_keys"), []byte(options+" "+string(clientPub)), 0o600))
	port := freePort(t)
	sshdConfig := fmt.Sprintf("Port %d\nListenAddress 127.0.0.1\nHostKey %s\nAuthorizedKeysFile %s\nPidFile none\nUsePAM no\nStrictModes no\nPasswordAuthentication no\nKbdInteractiveAuthentication no\nPubkeyAuthentication yes\nPermitRootLogin prohibit-password\nLogLevel ERROR\n",
		port, filepath.Join(dir, "host_key"), filepath.Join(dir, "authorized_keys"))
	configPath := filepath.Join(dir, "sshd_config")
	must(t, os.WriteFile(configPath, []byte(sshdConfig), 0o600))
	if out, testErr := exec.Command(sshd, "-t", "-f", configPath).CombinedOutput(); testErr != nil {
		t.Skipf("sshd cannot run here: %s", out)
	}
	server := exec.Command(sshd, "-D", "-e", "-f", configPath)
	must(t, server.Start())
	t.Cleanup(func() {
		server.Process.Kill()
		server.Wait()
	})
	waitForPort(t, port)
	hostPub, err := os.ReadFile(filepath.Join(dir, "host_key.pub"))
	must(t, err)
	knownHosts := filepath.Join(dir, "known_hosts")
	must(t, os.WriteFile(knownHosts, []byte(fmt.Sprintf("[127.0.0.1]:%d %s", port, hostPub)), 0o600))
	host := config.SSHHost{Address: "127.0.0.1", User: current.Username, Port: port, Identity: filepath.Join(dir, "client_key"), KnownHosts: knownHosts}
	host.Limits = remote.Limits{TimeoutS: 2}.WithDefaults()
	// Build sandboxes run as users without a login shell: sshd cannot run
	// any command for them, forced or not.
	if forced == "" {
		probe := exec.Command("ssh", sshArgs(host, "true")...)
		if out, probeErr := probe.CombinedOutput(); probeErr != nil {
			t.Skipf("cannot log in to the test sshd as %s: %v %s", current.Username, probeErr, out)
		}
	}
	return sshServer{host: host, dir: dir}
}

// requireLoginShell skips when sshd could not run anything for the user, as
// for build users whose shell is /noshell or nologin.
func requireLoginShell(t *testing.T, name string) {
	t.Helper()
	passwd, err := os.ReadFile("/etc/passwd")
	must(t, err)
	for _, line := range strings.Split(string(passwd), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 7 || fields[0] != name {
			continue
		}
		info, statErr := os.Stat(fields[6])
		if statErr != nil || info.Mode().Perm()&0o111 == 0 || strings.Contains(fields[6], "nologin") || strings.HasSuffix(fields[6], "/false") {
			t.Skipf("%s has no login shell (%s)", name, fields[6])
		}
		return
	}
	t.Skipf("%s is not in /etc/passwd", name)
}

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

func waitForPort(t *testing.T, port int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			conn.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("sshd did not start")
}

func sshEnv(t *testing.T, host config.SSHHost, asker Asker) *Env {
	t.Helper()
	root, err := scope.New(t.TempDir())
	must(t, err)
	cfg := config.WithDefaults(config.Config{SSH: config.SSH{Hosts: map[string]config.SSHHost{"box": host}}})
	must(t, cfg.Validate())
	env := &Env{Scope: root, Config: cfg, Trusted: true, Box: &runner.Box{}, RunID: "run-ssh"}
	if asker != nil {
		env.Asker = asker
	}
	return env
}

func sshRun(env *Env, command string, params map[string]string) string {
	args, _ := json.Marshal(map[string]any{"host": "box", "command": command, "params": params})
	return Call(context.Background(), env, TOOL_SSH_RUN, string(args))
}

func uniqueSleep() string {
	return fmt.Sprintf("3%d.%09d", time.Now().Second(), time.Now().Nanosecond())
}

func leftovers(t *testing.T, pattern string) string {
	t.Helper()
	time.Sleep(200 * time.Millisecond)
	out, _ := exec.Command("pgrep", "-f", pattern).Output()
	return strings.TrimSpace(string(out))
}

// Direct mode: Augur wraps the command itself. The slow command outlives
// the local ssh unless the remote timeout kills it on the server.
func TestSSHDirect(t *testing.T) {
	server := startSSHD(t, "")
	sleep := uniqueSleep()
	host := server.host
	host.Commands = map[string]remote.Command{
		"echo": {Run: []string{"echo", "{word}"}, Params: map[string]string{"word": "[a-z]+"}, Approve: remote.APPROVE_ALLOW},
		"slow": {Run: []string{"sleep", sleep}, Approve: remote.APPROVE_ALLOW},
		"who":  {Run: []string{"id", "-un"}},
	}
	asker := &fakeAsker{answer: false}
	env := sshEnv(t, host, asker)

	if out := sshRun(env, "echo", map[string]string{"word": "hello"}); strings.TrimSpace(out) != "hello" {
		t.Fatalf("echo: %q", out)
	}
	if out := sshRun(env, "echo", map[string]string{"word": "a;id"}); !strings.HasPrefix(out, ERROR_PREFIX) {
		t.Fatalf("injection reached the server: %q", out)
	}
	if out := sshRun(env, "who", nil); !strings.Contains(out, "denied") || len(asker.asked) != 1 || !strings.Contains(asker.asked[0], "id -un") {
		t.Fatalf("ask: %q, asked %v", out, asker.asked)
	}
	asker.answer = true
	if out := sshRun(env, "who", nil); strings.HasPrefix(out, ERROR_PREFIX) {
		t.Fatalf("approved command did not run: %q", out)
	}
	if out := sshRun(env, "reboot", nil); !strings.Contains(out, "not a command") {
		t.Fatalf("unknown command: %q", out)
	}
	start := time.Now()
	out := sshRun(env, "slow", nil)
	if elapsed := time.Since(start); elapsed > 10*time.Second || !strings.Contains(out, "exit code 124") {
		t.Fatalf("slow: %q after %v", out, elapsed)
	}
	if left := leftovers(t, "sleep "+sleep); left != "" {
		t.Fatalf("still running on the server: %s", left)
	}
}

// Gate mode: the server's forced command decides. Running as root, the gate
// refuses everything, and that refusal must come back through ssh.
func TestSSHGate(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not available to build augur-gate")
	}
	dir := t.TempDir()
	gateBinary := filepath.Join(dir, "augur-gate")
	_, thisFile, _, _ := runtime.Caller(0)
	moduleRoot := filepath.Join(filepath.Dir(thisFile), "..", "..")
	build := exec.Command("go", "build", "-o", gateBinary, "./cmd/augur-gate")
	build.Dir = moduleRoot
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build augur-gate: %v %s", err, out)
	}
	commands := map[string]remote.Command{
		"echo": {Run: []string{"echo", "{word}", "1 hour ago"}, Params: map[string]string{"word": "[a-z]+"}, Approve: remote.APPROVE_ALLOW},
	}
	gateConfig, err := json.Marshal(map[string]any{"commands": commands, "limits": map[string]int{"timeout_s": 5}})
	must(t, err)
	gatePath := filepath.Join(dir, "gate.json")
	must(t, os.WriteFile(gatePath, gateConfig, 0o644))
	server := startSSHD(t, gateBinary+" "+gatePath)
	host := server.host
	host.Gate = true
	host.Commands = commands
	env := sshEnv(t, host, nil)
	out := sshRun(env, "echo", map[string]string{"word": "hello"})
	if os.Geteuid() == 0 {
		if !strings.Contains(out, "never runs as root") {
			t.Fatalf("gate did not refuse root: %q", out)
		}
		return
	}
	if strings.TrimSpace(out) != "hello 1 hour ago" {
		t.Fatalf("got %q", out)
	}
}

func TestSSHArgsKeepUserConfigOut(t *testing.T) {
	host := config.SSHHost{Address: "nas.local", User: "augur", Port: 2222, Identity: "/k", KnownHosts: "/kh"}
	args := strings.Join(sshArgs(host, "disk"), " ")
	for _, want := range []string{"-F /dev/null", "BatchMode=yes", "UserKnownHostsFile=/kh", "IdentitiesOnly=yes", "IdentityAgent=none", "ClearAllForwardings=yes", "ControlMaster=no", "PermitLocalCommand=no", "-i /k", "-p 2222", "-l augur", "-- nas.local disk"} {
		if !strings.Contains(args, want) {
			t.Fatalf("%q lacks %q", args, want)
		}
	}
	if !strings.HasSuffix(args, "-- nas.local disk") {
		t.Fatalf("destination and command must come last: %q", args)
	}
}

func TestSSHToolsNeedHostsAndTrust(t *testing.T) {
	root, err := scope.New(t.TempDir())
	must(t, err)
	env := &Env{Scope: root, Config: config.WithDefaults(config.Config{}), Trusted: true, Box: &runner.Box{}}
	excludes(t, names(env.Offered()), " ssh_run ")
	env.Config.SSH.Hosts = map[string]config.SSHHost{"box": {}}
	contains(t, names(env.Offered()), " ssh_run ")
	env.Trusted = false
	excludes(t, names(env.Offered()), " ssh_run ")
}
