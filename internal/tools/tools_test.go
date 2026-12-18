package tools

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"augur/internal/config"
	"augur/internal/plan"
	"augur/internal/runner"
	"augur/internal/scope"
)

type fixture struct {
	root    string
	outside string
	env     *Env
}

type fakeAsker struct {
	answer bool
	asked  []string
}

func (asker *fakeAsker) Ask(question string) (bool, error) {
	asker.asked = append(asker.asked, question)
	return asker.answer, nil
}

type fakeResolver map[string][]string

func (resolver fakeResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	ips, ok := resolver[host]
	if !ok {
		return nil, errors.New("no such host")
	}
	var addrs []net.IPAddr
	for _, ip := range ips {
		addrs = append(addrs, net.IPAddr{IP: net.ParseIP(ip)})
	}
	return addrs, nil
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, name string, body string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(name), 0o755))
	must(t, os.WriteFile(name, []byte(body), 0o644))
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// newFixture builds a small Go repo with two commits, an ignored build
// directory, secrets, and a gitconfig holding the user's aliases.
func newFixture(t *testing.T, trusted bool) *fixture {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside")
	gitconfig := filepath.Join(base, "gitconfig")
	write(t, gitconfig, "[user]\n\tname = T\n\temail = t@t\n[alias]\n\tl = log --decorate --pretty --oneline\n\tsb = status -s --ahead-behind -b\n\tb = branch\n\tr = remote\n")
	t.Setenv("GIT_CONFIG_GLOBAL", gitconfig)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	write(t, filepath.Join(root, "go.mod"), "module demo\n\ngo 1.22\n")
	write(t, filepath.Join(root, "main.go"), "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"hello\")\n}\n")
	write(t, filepath.Join(root, "auth", "logout.go"), "package auth\n\n// Logout removes the access token.\nfunc Logout(id string) error {\n\treturn nil\n}\n")
	write(t, filepath.Join(root, ".gitignore"), "build/\n")
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "first")
	write(t, filepath.Join(root, "auth", "logout.go"), "package auth\n\n// Logout removes the access token.\nfunc Logout(id string) error {\n\t// TODO revoke refresh\n\treturn nil\n}\n")
	git(t, root, "commit", "-qam", "second")
	write(t, filepath.Join(root, "build", "out.go"), "package build // ignored\n")
	write(t, filepath.Join(root, ".env"), "TOKEN=hunter2\n")
	write(t, filepath.Join(root, "server.pem"), "-----BEGIN hunter2-----\n")
	write(t, filepath.Join(outside, "notes.txt"), "outside notes\n")
	sc, err := scope.New(root)
	must(t, err)
	statePlan, err := plan.Open(filepath.Join(base, "state"), "repo")
	must(t, err)
	cfg := config.WithDefaults(config.Config{
		HTTP: config.Allow{Allow: []string{"pkg.go.dev", "lan.example"}},
		Ping: config.Allow{Allow: []string{"janus.local"}},
	})
	env := &Env{
		Scope:    sc,
		Config:   cfg,
		Trusted:  trusted,
		Plan:     statePlan,
		Box:      &runner.Box{},
		RunID:    "run-test",
		Resolver: fakeResolver{"pkg.go.dev": {"127.0.0.1", "192.0.2.10"}, "lan.example": {"192.168.1.5"}, "janus.local": {"127.0.0.1"}},
	}
	return &fixture{root: root, outside: outside, env: env}
}

func call(t *testing.T, env *Env, name string, args any) string {
	t.Helper()
	data, err := json.Marshal(args)
	must(t, err)
	return Call(context.Background(), env, name, string(data))
}

func contains(t *testing.T, output string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%s", want, output)
		}
	}
}

func excludes(t *testing.T, output string, unwanted ...string) {
	t.Helper()
	for _, bad := range unwanted {
		if strings.Contains(output, bad) {
			t.Errorf("unexpected %q in:\n%s", bad, output)
		}
	}
}

func names(offered []Tool) string {
	var list []string
	for _, tool := range offered {
		list = append(list, tool.Name)
	}
	return " " + strings.Join(list, " ") + " "
}

func TestToolSetsByTrust(t *testing.T) {
	trusted := names(For(true, "/bin/edil"))
	untrusted := names(For(false, "/bin/edil"))
	for _, name := range []string{"git_status", "git_fetch", "edil", "vet", "http_get", "ping"} {
		contains(t, trusted, " "+name+" ")
		excludes(t, untrusted, " "+name+" ")
	}
	for _, name := range []string{"tree", "glob", "grep", "read", "note", "finding", "request_access", "git_log", "git_blame", "git_diff"} {
		contains(t, untrusted, " "+name+" ")
	}
	excludes(t, names(For(true, "")), " edil ")
	for _, tool := range All() {
		var schema map[string]any
		if err := json.Unmarshal([]byte(tool.Schema), &schema); err != nil {
			t.Errorf("%s: schema is not JSON: %v", tool.Name, err)
		}
	}
}

func TestCallErrors(t *testing.T) {
	fx := newFixture(t, false)
	contains(t, Call(context.Background(), fx.env, "shell", "{}"), "error: unknown tool")
	contains(t, Call(context.Background(), fx.env, "http_get", `{"url":"https://pkg.go.dev"}`), "error: unknown tool")
	contains(t, Call(context.Background(), fx.env, "read", `{"path":`), "error: bad arguments")
}

func TestTree(t *testing.T) {
	fx := newFixture(t, true)
	out := call(t, fx.env, "tree", map[string]any{})
	contains(t, out, "main.go", "auth", "logout.go")
	excludes(t, out, "build", "error")
	contains(t, call(t, fx.env, "tree", map[string]any{"path": "auth", "depth": 1}), "logout.go")
	contains(t, call(t, fx.env, "tree", map[string]any{"path": "main.go"}), "error: main.go is a file")
	contains(t, call(t, fx.env, "tree", map[string]any{"path": "../outside"}), "error:", "outside the repo")
}

func TestGlob(t *testing.T) {
	fx := newFixture(t, true)
	out := call(t, fx.env, "glob", map[string]any{"pattern": "**/*.go"})
	contains(t, out, "main.go", "auth/logout.go")
	excludes(t, out, "build/out.go", "./")
	excludes(t, call(t, fx.env, "glob", map[string]any{"pattern": "*.pem"}), "server.pem")
	contains(t, call(t, fx.env, "glob", map[string]any{"pattern": "*.rs"}), "no files match")
}

func TestGrep(t *testing.T) {
	fx := newFixture(t, true)
	contains(t, call(t, fx.env, "grep", map[string]any{"pattern": "func Logout"}), "auth/logout.go:4:func Logout")
	excludes(t, call(t, fx.env, "grep", map[string]any{"pattern": "hunter2"}), "server.pem", ".env")
	contains(t, call(t, fx.env, "grep", map[string]any{"pattern": "hunter2"}), "no matches")
	// A pattern that looks like a flag is still a pattern.
	contains(t, call(t, fx.env, "grep", map[string]any{"pattern": "--files"}), "no matches")
	contains(t, call(t, fx.env, "grep", map[string]any{"pattern": "package", "include": "*.mod"}), "no matches")
	contains(t, call(t, fx.env, "grep", map[string]any{"pattern": "module", "include": "*.mod"}), "go.mod:1:module demo")
	contains(t, call(t, fx.env, "grep", map[string]any{"pattern": "notes", "path": "../outside"}), "error:", "outside the repo")
}

func TestRead(t *testing.T) {
	fx := newFixture(t, true)
	out := call(t, fx.env, "read", map[string]any{"path": "auth/logout.go"})
	contains(t, out, "     4\tfunc Logout(id string) error {", "(end of file, 7 lines)")
	page := call(t, fx.env, "read", map[string]any{"path": "auth/logout.go", "offset": 2, "limit": 2})
	contains(t, page, "     2\t", "     3\t", "[Output truncated. Continue reading with offset: 4]")
	excludes(t, page, "     1\t", "     4\t")
	contains(t, call(t, fx.env, "read", map[string]any{"path": "main.go", "offset": 50}), "offset 50 is past the end; the file has 7 lines")
	contains(t, call(t, fx.env, "read", map[string]any{"path": ".env"}), "error:", "denied")
	contains(t, call(t, fx.env, "read", map[string]any{"path": "auth"}), "use tree")
	contains(t, call(t, fx.env, "read", map[string]any{"path": filepath.Join(fx.outside, "notes.txt")}), "outside the repo")
	write(t, filepath.Join(fx.root, "blob.bin"), "a\x00b")
	contains(t, call(t, fx.env, "read", map[string]any{"path": "blob.bin"}), "binary file")
	write(t, filepath.Join(fx.root, "long.txt"), strings.Repeat("x", 5000)+"\n")
	long := call(t, fx.env, "read", map[string]any{"path": "long.txt"})
	contains(t, long, "…")
	if len(long) > 2200 {
		t.Errorf("long line not shortened: %d bytes", len(long))
	}
	fx.env.Config.Limits.ToolOutputLines = 3
	contains(t, call(t, fx.env, "read", map[string]any{"path": "main.go", "limit": 100}), "Continue reading with offset: 4")
}

func TestNoteAndFinding(t *testing.T) {
	fx := newFixture(t, false)
	contains(t, call(t, fx.env, "note", map[string]any{"kind": "question", "text": "revoke all sessions?"}), "recorded as Q1")
	contains(t, call(t, fx.env, "note", map[string]any{"kind": "learned", "text": "module demo"}), "recorded")
	good := map[string]any{
		"title": "Logout leaves refresh tokens", "severity": "high", "claim": "nothing revokes refresh tokens",
		"evidence":  []map[string]any{{"file": "auth/logout.go", "line": 5, "quote": "// TODO revoke refresh"}},
		"reasoning": "the TODO says so",
	}
	contains(t, call(t, fx.env, "finding", good), "recorded F1 as evidenced")
	bad := map[string]any{
		"title": "invented", "severity": "low", "claim": "c", "reasoning": "r",
		"evidence": []map[string]any{{"file": "auth/logout.go", "line": 5, "quote": "revokeRefresh(id)"}},
	}
	contains(t, call(t, fx.env, "finding", bad), "error: finding rejected", "not found")
	secret := map[string]any{
		"title": "t", "severity": "low", "claim": "c", "reasoning": "r",
		"evidence": []map[string]any{{"file": ".env", "line": 1, "quote": "TOKEN=hunter2"}},
	}
	contains(t, call(t, fx.env, "finding", secret), "error:", "denied")
	text, err := fx.env.Plan.Content()
	must(t, err)
	contains(t, text, "### F1 [high] [evidenced] Logout leaves refresh tokens", "- Q1: revoke all sessions?")
	excludes(t, text, "invented", "hunter2")
}

func TestRequestAccess(t *testing.T) {
	fx := newFixture(t, true)
	target := filepath.Join(fx.outside, "notes.txt")
	unattended := call(t, fx.env, "request_access", map[string]any{"kind": "path", "target": fx.outside, "reason": "shared notes"})
	contains(t, unattended, "nobody is watching")
	contains(t, call(t, fx.env, "read", map[string]any{"path": target}), "outside the repo")

	asker := &fakeAsker{answer: true}
	fx.env.Asker = asker
	contains(t, call(t, fx.env, "request_access", map[string]any{"kind": "path", "target": fx.outside, "reason": "shared notes"}), "allowed for this run")
	contains(t, call(t, fx.env, "read", map[string]any{"path": target}), "outside notes")
	contains(t, call(t, fx.env, "git_log", map[string]any{"path": target}), "error:", "git tools only work on repo paths")
	contains(t, asker.asked[0], "path access to "+fx.outside, "shared notes", "[y/N]")

	contains(t, call(t, fx.env, "http_get", map[string]any{"url": "https://go.dev/doc"}), "not an allowed domain")
	contains(t, call(t, fx.env, "request_access", map[string]any{"kind": "http", "target": "Go.dev", "reason": "docs"}), "allowed")
	contains(t, call(t, fx.env, "http_get", map[string]any{"url": "https://go.dev/doc"}), "error: resolve go.dev")

	fx.env.Asker = &fakeAsker{answer: false}
	contains(t, call(t, fx.env, "request_access", map[string]any{"kind": "ping", "target": "nas.local", "reason": "check"}), "denied")
	contains(t, call(t, fx.env, "request_access", map[string]any{"kind": "shell", "target": "x", "reason": "y"}), "error: kind must be")

	text, err := fx.env.Plan.Content()
	must(t, err)
	contains(t, text,
		"- R1: path "+fx.outside+": denied (run-test)",
		"- R2: path "+fx.outside+": allowed for this run (run-test)",
		"- Permanent: `paths.allow = [ \""+fx.outside+"\" ];`",
		"- R3: http Go.dev: allowed for this run",
		"`http.allow = [ \"go.dev\" ];`",
		"- R4: ping nas.local: denied",
	)

	untrusted := newFixture(t, false)
	untrusted.env.Asker = &fakeAsker{answer: true}
	contains(t, call(t, untrusted.env, "request_access", map[string]any{"kind": "http", "target": "go.dev", "reason": "r"}), "never available in untrusted repos")
}

func TestGitTrustedUsesAliases(t *testing.T) {
	fx := newFixture(t, true)
	log := call(t, fx.env, "git_log", map[string]any{})
	contains(t, log, "second", "first", "HEAD -> main")
	contains(t, call(t, fx.env, "git_log", map[string]any{"path": "main.go", "max": 5}), "first")
	excludes(t, call(t, fx.env, "git_log", map[string]any{"path": "main.go"}), "second")
	contains(t, call(t, fx.env, "git_status", map[string]any{}), "## main")
	contains(t, call(t, fx.env, "git_branches", map[string]any{}), "main")
	graph := call(t, fx.env, "git_log", map[string]any{"graph": true})
	contains(t, graph, "* ", "auth/logout.go")
	// sb is the user's alias: "-s -b" output; without the alias the
	// built-in would be used, with the same flags.
	fx.env.Config.Git.Aliases = []string{}
	contains(t, call(t, fx.env, "git_status", map[string]any{}), "## main")
}

func TestGitHostileInputs(t *testing.T) {
	fx := newFixture(t, true)
	write(t, filepath.Join(fx.root, "--output=pwned"), "x\n")
	call(t, fx.env, "git_log", map[string]any{"path": "--output=pwned"})
	if _, err := os.Stat(filepath.Join(fx.root, "pwned")); err == nil {
		t.Fatal("a path was taken as a flag")
	}
	contains(t, call(t, fx.env, "git_diff", map[string]any{"from": "--output=pwned", "to": "HEAD"}), "error: bad ref")
	contains(t, call(t, fx.env, "git_diff", map[string]any{"from": "nope", "to": "HEAD"}), "is not a commit")
	contains(t, call(t, fx.env, "git_diff", map[string]any{"from": "HEAD~1", "to": "HEAD"}), "+\t// TODO revoke refresh")
	contains(t, call(t, fx.env, "git_blame", map[string]any{"path": "auth/logout.go", "from": 3, "to": 1}), "error:")
	contains(t, call(t, fx.env, "git_blame", map[string]any{"path": "auth/logout.go", "from": 1, "to": 1000}), "error:")
	contains(t, call(t, fx.env, "git_blame", map[string]any{"path": "auth/logout.go", "from": 5, "to": 5}), "TODO revoke refresh")
	contains(t, call(t, fx.env, "git_blame", map[string]any{"path": ".env", "from": 1, "to": 1}), "denied")
	contains(t, call(t, fx.env, "git_fetch", map[string]any{"remote": "--upload-pack=touch pwned"}), "not a configured remote")
	bare := filepath.Join(fx.outside, "origin.git")
	git(t, fx.outside, "clone", "-q", "--bare", fx.root, bare)
	git(t, fx.root, "remote", "add", "origin", bare)
	contains(t, call(t, fx.env, "git_remotes", map[string]any{}), "origin")
	excludes(t, call(t, fx.env, "git_remotes", map[string]any{}), bare)
	excludes(t, call(t, fx.env, "git_fetch", map[string]any{"remote": "origin"}), "error")
}

// An untrusted repo's own config tries to run a command through
// core.fsmonitor; no git tool may trigger it.
func TestGitUntrustedIgnoresRepoConfig(t *testing.T) {
	fx := newFixture(t, false)
	marker := filepath.Join(fx.outside, "PWNED")
	git(t, fx.root, "config", "core.fsmonitor", "touch "+marker+"; false")
	git(t, fx.root, "config", "alias.l", "!touch "+marker)
	for _, step := range []struct {
		tool string
		args map[string]any
	}{
		{"git_log", map[string]any{}},
		{"git_log", map[string]any{"graph": true}},
		{"git_branches", map[string]any{}},
		{"git_remotes", map[string]any{}},
		{"git_blame", map[string]any{"path": "auth/logout.go", "from": 1, "to": 3}},
		{"git_diff", map[string]any{"from": "HEAD~1", "to": "HEAD"}},
	} {
		out := call(t, fx.env, step.tool, step.args)
		if strings.HasPrefix(out, "error") {
			t.Errorf("%s failed: %s", step.tool, out)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("repo config ran a command in untrusted mode")
	}
	contains(t, call(t, fx.env, "git_log", map[string]any{}), "second")
}

func TestAnalysis(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	fx := newFixture(t, true)
	write(t, filepath.Join(fx.root, "bad.go"), "package main\n\nimport \"fmt\"\n\nfunc bad() {\n\tfmt.Printf(\"%d\", \"x\")\n}\n")
	out := call(t, fx.env, "vet", map[string]any{})
	contains(t, out, "1 findings", "printf", "bad.go:6")
	excludes(t, out, fx.root)
	edil := os.Getenv("EDIL")
	if edil == "" {
		t.Skip("set EDIL to test the edil tool")
	}
	fx.env.Edil = edil
	contains(t, call(t, fx.env, "edil", map[string]any{}), "findings", "By rule:")
	untrusted := newFixture(t, false)
	contains(t, call(t, untrusted.env, "vet", map[string]any{}), "error: unknown tool")
}

func TestNetworkChecks(t *testing.T) {
	fx := newFixture(t, true)
	contains(t, call(t, fx.env, "http_get", map[string]any{"url": "http://pkg.go.dev"}), "only https")
	contains(t, call(t, fx.env, "http_get", map[string]any{"url": "https://evil.example"}), "not an allowed domain")
	contains(t, call(t, fx.env, "http_get", map[string]any{"url": "https://lan.example/admin"}), "does not resolve to a public address")
	contains(t, call(t, fx.env, "ping", map[string]any{"host": "8.8.8.8"}), "not an allowed host")
	// Sandboxes often forbid ICMP; only check the output where ping works.
	if exec.Command("ping", "-c", "1", "-W", "1", "127.0.0.1").Run() == nil {
		out := call(t, fx.env, "ping", map[string]any{"host": "janus.local"})
		contains(t, out, "127.0.0.1")
	}
	args := strings.Join(curlArgs("pkg.go.dev:443:192.0.2.10", "https://pkg.go.dev/x"), " ")
	if !strings.HasPrefix(args, "-q ") {
		t.Errorf("-q must be first: %s", args)
	}
	contains(t, args, "--noproxy *", "--proto =https", "--max-redirs 0", "--resolve pkg.go.dev:443:192.0.2.10", "-- https://pkg.go.dev/x")
	// pkg.go.dev resolves to loopback first and a public address second:
	// curl must be pinned to the public one. The run itself cannot reach
	// the network here, so only the stop matters.
	fx.env.Config.Limits.ToolTimeoutS = 1
	out := call(t, fx.env, "http_get", map[string]any{"url": "https://pkg.go.dev/net/http"})
	excludes(t, out, "error: ")
}

// git must start nothing that outlives the call, in trusted repos too.
func TestGitStartsNothingInTheBackground(t *testing.T) {
	for _, trusted := range []bool{true, false} {
		env := &Env{Trusted: trusted}
		args := strings.Join(env.gitArgs([]string{"log"}), " ")
		for _, want := range []string{"core.fsmonitor=false", "gc.auto=0", "maintenance.auto=false"} {
			if !strings.Contains(args, want) {
				t.Fatalf("trusted=%v: %q lacks %s", trusted, args, want)
			}
		}
		if !strings.HasSuffix(args, " log") {
			t.Fatalf("subcommand not last: %q", args)
		}
	}
}

func TestDescribeNamesTheLimit(t *testing.T) {
	out := describe(runner.Result{Output: "partial", Limit: runner.LIMIT_MEMORY, ExitCode: -1}, time.Second)
	if !strings.Contains(out, "memory limit") || strings.Contains(out, "exit code") {
		t.Fatalf("got %q", out)
	}
}
