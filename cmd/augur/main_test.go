package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"augur/internal/sandbox"
)

const MAIN_ENV = "AUGUR_TEST_RUN_MAIN"

// Scans and MCP sessions lock the file system of the process (Landlock),
// so they run in a copy of the test binary acting as augur.
func TestMain(m *testing.M) {
	if os.Getenv(MAIN_ENV) != "" {
		os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// augurProcess runs augur in a child process with stdin from the file.
func augurProcess(t *testing.T, stdin *os.File, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), MAIN_ENV+"=1")
	cmd.Stdin = stdin
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

// fakeProvider is an OpenAI-compatible server that replays scripted replies.
type fakeProvider struct {
	mu       sync.Mutex
	replies  []string
	requests []map[string]any
	auth     []string
}

func (provider *fakeProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	provider.mu.Lock()
	defer provider.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	var req map[string]any
	_ = json.Unmarshal(body, &req)
	provider.requests = append(provider.requests, req)
	provider.auth = append(provider.auth, r.Header.Get("Authorization"))
	index := min(len(provider.requests)-1, len(provider.replies)-1)
	io.WriteString(w, provider.replies[index])
}

func reply(message map[string]any) string {
	data, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{"message": message}},
		"usage":   map[string]int{"total_tokens": 10},
	})
	return string(data)
}

func callTool(name string, args map[string]any) string {
	data, _ := json.Marshal(args)
	return reply(map[string]any{"role": "assistant", "content": "", "tool_calls": []map[string]any{{
		"id": "c-" + name, "type": "function", "function": map[string]any{"name": name, "arguments": string(data)},
	}}})
}

func say(text string) string {
	return reply(map[string]any{"role": "assistant", "content": text})
}

type world struct {
	repo   string
	home   string
	config string
}

func newWorld(t *testing.T, provider *fakeProvider, extra map[string]any) world {
	t.Helper()
	server := httptest.NewServer(provider)
	t.Cleanup(server.Close)
	base := t.TempDir()
	home := filepath.Join(base, "home")
	repo := filepath.Join(base, "janus")
	for _, dir := range []string{home, filepath.Join(repo, "auth")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "auth", "logout.go"), []byte("package auth\n\nfunc Logout() error {\n\t// TODO revoke refresh\n\treturn nil\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// go test shares its cgroup with the go command, so no box can be
	// claimed here: the tests run with process groups only.
	cfg := map[string]any{"model": map[string]any{"base_url": server.URL, "name": "test/model"}, "sandbox": map[string]any{"allow_no_cgroup": true, "allow_no_landlock": true}}
	for key, value := range extra {
		cfg[key] = value
	}
	data, _ := json.Marshal(cfg)
	configPath := filepath.Join(base, "config.json")
	if err := os.WriteFile(configPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("AUGUR_CONFIG", configPath)
	t.Setenv("AUGUR_API_KEY", "sk-test")
	t.Setenv("AUGUR_API_KEY_FILE", "")
	return world{repo: repo, home: home, config: configPath}
}

func devNull(t *testing.T) *os.File {
	t.Helper()
	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return file
}

func runAugur(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return augurProcess(t, devNull(t), args...)
}

func planPath(t *testing.T, stdout string) string {
	t.Helper()
	for _, line := range strings.Split(stdout, "\n") {
		if path, ok := strings.CutPrefix(line, "plan:  "); ok {
			return path
		}
	}
	t.Fatalf("no plan path in:\n%s", stdout)
	return ""
}

func TestScanEndToEnd(t *testing.T) {
	provider := &fakeProvider{replies: []string{
		callTool("read", map[string]any{"path": "auth/logout.go"}),
		callTool("finding", map[string]any{
			"title": "Refresh survives logout", "severity": "high", "claim": "logout never revokes refresh tokens",
			"evidence":  []map[string]any{{"file": "auth/logout.go", "line": 4, "quote": "// TODO revoke refresh"}},
			"reasoning": "the TODO",
		}),
		callTool("note", map[string]any{"kind": "question", "text": "Revoke every session on logout?"}),
		say("Scanned auth; one evidenced finding."),
	}}
	w := newWorld(t, provider, nil)
	code, stdout, stderr := runAugur(t, "scan", w.repo, "--task", "focus on logout")
	if code != EXIT_OK {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "(untrusted), model test/model") || !strings.Contains(stdout, "steps: 4, tokens: 40, ended: done") {
		t.Fatalf("stdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
	planFile := planPath(t, stdout)
	if !strings.HasPrefix(planFile, filepath.Join(w.home, "state", "augur", "janus-")) {
		t.Fatalf("plan outside the state dir: %s", planFile)
	}
	content, err := os.ReadFile(planFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Augur plan: janus", "### F1 [high] [evidenced]", "- Q1: Revoke every session on logout?", "Scanned auth"} {
		if !strings.Contains(string(content), want) {
			t.Errorf("plan missing %q:\n%s", want, content)
		}
	}
	if provider.auth[0] != "Bearer sk-test" {
		t.Fatalf("auth header %q", provider.auth[0])
	}
	intro := provider.requests[0]["messages"].([]any)[1].(map[string]any)["content"].(string)
	if !strings.Contains(intro, "Task: focus on logout") {
		t.Fatalf("task not sent:\n%s", intro)
	}
	entries, _ := os.ReadDir(filepath.Join(filepath.Dir(planFile), "runs"))
	if len(entries) != 1 {
		t.Fatalf("audit logs: %v", entries)
	}
	if entries, _ := os.ReadDir(w.repo); len(entries) != 1 {
		t.Fatalf("the scan wrote into the repo: %v", entries)
	}

	// A second run on the same repo continues the same plan.
	provider.requests = nil
	provider.replies = []string{say("Nothing new.")}
	code, stdout, _ = runAugur(t, "scan", "--task", "again", w.repo)
	if code != EXIT_OK || planPath(t, stdout) != planFile {
		t.Fatalf("exit %d, plan %s", code, planPath(t, stdout))
	}
	intro = provider.requests[0]["messages"].([]any)[1].(map[string]any)["content"].(string)
	if !strings.Contains(intro, "### F1 [high] [evidenced]") {
		t.Fatal("second run did not see the first run's plan")
	}
}

func TestScanTrustedOffersMoreTools(t *testing.T) {
	provider := &fakeProvider{replies: []string{say("ok")}}
	w := newWorld(t, provider, nil)
	writeConfig(t, w, map[string]any{"trusted": []string{w.repo}})
	code, _, stderr := runAugur(t, "scan", w.repo)
	if code != EXIT_OK || !strings.Contains(stderr, "(trusted)") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	tools, _ := json.Marshal(provider.requests[0]["tools"])
	for _, name := range []string{`"git_status"`, `"vet"`, `"http_get"`} {
		if !strings.Contains(string(tools), name) {
			t.Errorf("trusted run missing %s", name)
		}
	}
}

func TestScanStepLimitExitsTwo(t *testing.T) {
	provider := &fakeProvider{replies: []string{callTool("tree", map[string]any{})}}
	w := newWorld(t, provider, map[string]any{"limits": map[string]any{"steps": 2}})
	code, stdout, _ := runAugur(t, "scan", w.repo)
	if code != EXIT_LIMITED || !strings.Contains(stdout, "ended: step limit") {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
}

func TestScanErrors(t *testing.T) {
	provider := &fakeProvider{replies: []string{say("ok")}}
	w := newWorld(t, provider, nil)
	cases := map[string]struct {
		args  []string
		setup func()
		want  string
	}{
		"no target":       {[]string{"scan"}, nil, "exactly one repo"},
		"two targets":     {[]string{"scan", w.repo, w.repo}, nil, "exactly one repo"},
		"missing repo":    {[]string{"scan", filepath.Join(w.repo, "nope")}, nil, "resolve"},
		"file as repo":    {[]string{"scan", filepath.Join(w.repo, "auth", "logout.go")}, nil, "not a directory"},
		"http URL":        {[]string{"scan", "http://github.com/a/b"}, nil, "only https"},
		"secret context":  {[]string{"scan", w.repo, "--context", filepath.Join(w.repo, ".env")}, nil, "secret"},
		"unknown flag":    {[]string{"scan", w.repo, "--yolo"}, nil, "flag provided but not defined"},
		"no key":          {[]string{"scan", w.repo}, func() { t.Setenv("AUGUR_API_KEY", "") }, "no API key"},
		"bad paths.allow": {[]string{"scan", w.repo}, func() { writeConfig(t, w, map[string]any{"paths": map[string]any{"allow": []string{"/no/such/dir"}}}) }, "paths.allow"},
		"no model":        {[]string{"scan", w.repo}, func() { writeConfig(t, w, map[string]any{"model": map[string]any{"name": ""}}) }, "no model"},
		"no cgroup":       {[]string{"scan", w.repo}, func() { writeConfig(t, w, map[string]any{"sandbox": map[string]any{"allow_no_cgroup": false}}) }, "no usable cgroup"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			original, _ := os.ReadFile(w.config)
			defer os.WriteFile(w.config, original, 0o644)
			t.Setenv("AUGUR_API_KEY", "sk-test")
			if tc.setup != nil {
				tc.setup()
			}
			code, _, stderr := runAugur(t, tc.args...)
			if code != EXIT_ERROR || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, stderr %q; want %q", code, stderr, tc.want)
			}
		})
	}
	if code, _, stderr := runAugur(t); code != EXIT_ERROR || !strings.Contains(stderr, "usage") {
		t.Fatal("no usage without arguments")
	}
	if code, _, stderr := runAugur(t, "push"); code != EXIT_ERROR || !strings.Contains(stderr, "usage") {
		t.Fatal("unknown command accepted")
	}
}

func writeConfig(t *testing.T, w world, override map[string]any) {
	t.Helper()
	raw, _ := os.ReadFile(w.config)
	cfg := map[string]any{}
	_ = json.Unmarshal(raw, &cfg)
	for key, value := range override {
		if nested, ok := value.(map[string]any); ok {
			merged, _ := cfg[key].(map[string]any)
			if merged == nil {
				merged = map[string]any{}
			}
			for k, v := range nested {
				merged[k] = v
			}
			value = merged
		}
		cfg[key] = value
	}
	raw, _ = json.Marshal(cfg)
	if err := os.WriteFile(w.config, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInitFromStdin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(writer, "sk-or-123\n")
	writer.Close()
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"init"}, reader, &stdout, &stderr); code != EXIT_OK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	keyFile := filepath.Join(home, ".config", "augur", "key")
	info, err := os.Stat(keyFile)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	data, _ := os.ReadFile(keyFile)
	if string(data) != "sk-or-123" || strings.Contains(stdout.String(), "sk-or-123") {
		t.Fatalf("key %q, stdout %q", data, stdout.String())
	}
}

func TestDevNullIsNotATerminal(t *testing.T) {
	if isTerminal(devNull(t)) {
		t.Fatal("/dev/null taken for a terminal")
	}
	if newAsker(devNull(t), io.Discard) != nil {
		t.Fatal("asker created without a terminal")
	}
}

// augur mcp serves the repo's tools on stdio: protocol only on stdout, no
// API key needed, and the same plan as a scan.
func TestMCPEndToEnd(t *testing.T) {
	provider := &fakeProvider{}
	w := newWorld(t, provider, nil)
	t.Setenv("AUGUR_API_KEY", "")
	input := filepath.Join(t.TempDir(), "in.jsonl")
	lines := strings.Join([]string{
		`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{}}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"note","arguments":{"kind":"learned","text":"served over MCP"}}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(input, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	stdin, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	code, stdout, stderr := augurProcess(t, stdin, "mcp", w.repo)
	if code != EXIT_OK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		if !strings.HasPrefix(line, `{"jsonrpc":"2.0"`) {
			t.Fatalf("stdout carries more than the protocol: %q", line)
		}
	}
	if !strings.Contains(stdout, "recorded") || !strings.Contains(stderr, "over MCP") {
		t.Fatalf("stdout %s\nstderr %s", stdout, stderr)
	}
	if code, _, stderr := runAugur(t, "mcp", "https://github.com/a/b"); code != EXIT_ERROR || !strings.Contains(stderr, "local repos only") {
		t.Fatalf("remote repo served: %d %s", code, stderr)
	}
}

// With Landlock on, the file system is fixed for the run: a path request
// is recorded for next time instead of being asked and granted.
func TestScanLocksTheFileSystem(t *testing.T) {
	if _, err := sandbox.ABI(); err != nil {
		t.Skip(err)
	}
	provider := &fakeProvider{replies: []string{
		callTool("request_access", map[string]any{"kind": "path", "target": "/etc", "reason": "read system config"}),
		say("done"),
	}}
	w := newWorld(t, provider, nil)
	code, stdout, stderr := runAugur(t, "scan", w.repo)
	if code != EXIT_OK {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	messages := provider.requests[1]["messages"].([]any)
	result := messages[len(messages)-1].(map[string]any)["content"].(string)
	if !strings.Contains(result, "locked") {
		t.Fatalf("tool result: %q", result)
	}
	content, err := os.ReadFile(planPath(t, stdout))
	if err != nil || !strings.Contains(string(content), `paths.allow = [ "/etc" ];`) {
		t.Fatalf("request not recorded: %v\n%s", err, content)
	}
}
