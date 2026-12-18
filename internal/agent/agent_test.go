package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"augur/internal/config"
	"augur/internal/llm"
	"augur/internal/plan"
	"augur/internal/runner"
	"augur/internal/scope"
	"augur/internal/tools"
)

// fakeModel replays a script: each call gets the next reply.
type fakeModel struct {
	t        *testing.T
	script   []func(req llm.Request) (llm.Message, error)
	requests []llm.Request
	tokens   int
}

func (model *fakeModel) Chat(_ context.Context, req llm.Request) (llm.Response, error) {
	model.requests = append(model.requests, req)
	index := len(model.requests) - 1
	if index >= len(model.script) {
		index = len(model.script) - 1
	}
	msg, err := model.script[index](req)
	if err != nil {
		return llm.Response{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{"message": msg}},
		"usage":   map[string]int{"total_tokens": model.tokens},
	})
	var resp llm.Response
	if err := json.Unmarshal(payload, &resp); err != nil {
		model.t.Fatal(err)
	}
	return resp, nil
}

func toolCall(id string, name string, args any) llm.Message {
	data, _ := json.Marshal(args)
	call := llm.ToolCall{ID: id, Type: "function"}
	call.Function.Name = name
	call.Function.Arguments = string(data)
	return llm.Message{Role: "assistant", ToolCalls: []llm.ToolCall{call}}
}

func says(msg llm.Message) func(llm.Request) (llm.Message, error) {
	return func(llm.Request) (llm.Message, error) { return msg, nil }
}

func text(content string) func(llm.Request) (llm.Message, error) {
	return says(llm.Message{Role: "assistant", Content: content})
}

type setup struct {
	opts  Options
	plan  *plan.Plan
	state string
}

func newSetup(t *testing.T, model *fakeModel, limits config.Limits) setup {
	t.Helper()
	root := t.TempDir()
	write := func(name string, body string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("auth/logout.go", "package auth\n\nfunc Logout() error {\n\t// TODO revoke refresh\n\treturn nil\n}\n")
	sc, err := scope.New(root)
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	statePlan, err := plan.Open(state, "repo")
	if err != nil {
		t.Fatal(err)
	}
	audit, err := OpenAudit(filepath.Join(state, plan.RUNS_DIR), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { audit.Close() })
	env := &tools.Env{Scope: sc, Config: config.WithDefaults(config.Config{Limits: limits}), Plan: statePlan, Box: &runner.Box{}, RunID: "run-1"}
	return setup{
		opts:  Options{Model: "m", Chat: model, Env: env, Audit: audit, Repo: "repo"},
		plan:  statePlan,
		state: state,
	}
}

func planText(t *testing.T, statePlan *plan.Plan) string {
	t.Helper()
	content, err := statePlan.Content()
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestRunRecordsAsItGoes(t *testing.T) {
	model := &fakeModel{t: t, tokens: 100}
	model.script = []func(llm.Request) (llm.Message, error){
		says(toolCall("c1", "read", map[string]any{"path": "auth/logout.go"})),
		func(req llm.Request) (llm.Message, error) {
			last := req.Messages[len(req.Messages)-1]
			if last.Role != "tool" || last.ToolCallID != "c1" || !strings.Contains(last.Content, "TODO revoke refresh") {
				t.Errorf("tool result not fed back: %+v", last)
			}
			return toolCall("c2", "finding", map[string]any{
				"title": "Refresh survives logout", "severity": "high", "claim": "logout does not revoke refresh tokens",
				"evidence":  []map[string]any{{"file": "auth/logout.go", "line": 4, "quote": "// TODO revoke refresh"}},
				"reasoning": "the TODO",
			}), nil
		},
		says(toolCall("c3", "note", map[string]any{"kind": "change", "text": "Revoke refresh tokens on logout (fixes F1)"})),
		text("Checked auth. One evidenced finding."),
	}
	s := newSetup(t, model, config.Limits{})
	outcome, err := Run(context.Background(), s.opts)
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Reason != REASON_DONE || outcome.Limited || outcome.Steps != 4 || outcome.Tokens != 400 {
		t.Fatalf("%+v", outcome)
	}
	content := planText(t, s.plan)
	for _, want := range []string{"### F1 [high] [evidenced] Refresh survives logout", "- [ ] P1: Revoke refresh tokens on logout (fixes F1)", "- Run run-1 summary:\n\tChecked auth."} {
		if !strings.Contains(content, want) {
			t.Errorf("plan missing %q:\n%s", want, content)
		}
	}
	first := model.requests[0]
	if first.Messages[0].Role != "system" || !strings.Contains(first.Messages[0].Content, "Augur rules") || len(first.Tools) == 0 {
		t.Fatal("system prompt or tools missing")
	}
	for _, tool := range first.Tools {
		if tool.Function.Name == "http_get" || tool.Function.Name == "git_status" {
			t.Errorf("untrusted run offered %s", tool.Function.Name)
		}
	}
	kinds := auditKinds(t, s.state)
	if kinds[0] != KIND_START || kinds[len(kinds)-1] != KIND_END || strings.Count(strings.Join(kinds, " "), KIND_TOOL) != 3 {
		t.Fatalf("audit kinds %v", kinds)
	}
}

func TestStepLimitEndsWithTextOnlySummary(t *testing.T) {
	model := &fakeModel{t: t, tokens: 1}
	model.script = []func(llm.Request) (llm.Message, error){
		func(req llm.Request) (llm.Message, error) {
			if len(req.Tools) == 0 {
				return llm.Message{Role: "assistant", Content: "ran out of steps"}, nil
			}
			return toolCall("c", "tree", map[string]any{}), nil
		},
	}
	s := newSetup(t, model, config.Limits{Steps: 3})
	outcome, err := Run(context.Background(), s.opts)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Limited || outcome.Reason != REASON_STEPS || len(model.requests) != 4 {
		t.Fatalf("%+v after %d calls", outcome, len(model.requests))
	}
	final := model.requests[3]
	if len(final.Tools) != 0 || !strings.Contains(final.Messages[len(final.Messages)-1].Content, "step limit was reached") {
		t.Fatal("final call still had tools or no limit notice")
	}
	if !strings.Contains(planText(t, s.plan), "ran out of steps") {
		t.Fatal("closing summary not recorded")
	}
}

func TestTokenLimit(t *testing.T) {
	model := &fakeModel{t: t, tokens: 600}
	model.script = []func(llm.Request) (llm.Message, error){
		func(req llm.Request) (llm.Message, error) {
			if len(req.Tools) == 0 {
				return llm.Message{Role: "assistant", Content: "budget gone"}, nil
			}
			return toolCall("c", "tree", map[string]any{}), nil
		},
	}
	s := newSetup(t, model, config.Limits{Tokens: 1000})
	outcome, err := Run(context.Background(), s.opts)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Limited || outcome.Reason != REASON_TOKENS || outcome.Steps != 2 || len(model.requests) != 3 {
		t.Fatalf("%+v", outcome)
	}
}

// The model is slow but never done: the run's own clock ends it, and the
// summary call still goes out.
func TestRunTimeLimit(t *testing.T) {
	model := &fakeModel{t: t, tokens: 1}
	model.script = []func(llm.Request) (llm.Message, error){
		func(req llm.Request) (llm.Message, error) {
			if len(req.Tools) == 0 {
				return llm.Message{Role: "assistant", Content: "out of time"}, nil
			}
			time.Sleep(400 * time.Millisecond)
			return toolCall("c", "tree", map[string]any{}), nil
		},
	}
	s := newSetup(t, model, config.Limits{RunTimeoutS: 1, Steps: 100})
	start := time.Now()
	outcome, err := Run(context.Background(), s.opts)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Limited || outcome.Reason != REASON_TIME || outcome.Steps >= 100 {
		t.Fatalf("%+v", outcome)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("took %v", elapsed)
	}
	if !strings.Contains(planText(t, s.plan), "out of time") {
		t.Fatal("closing summary not recorded")
	}
}

func TestModelErrorKeepsPartialPlan(t *testing.T) {
	model := &fakeModel{t: t}
	model.script = []func(llm.Request) (llm.Message, error){
		says(toolCall("c", "note", map[string]any{"kind": "learned", "text": "saved before the crash"})),
		func(llm.Request) (llm.Message, error) { return llm.Message{}, errors.New("provider down") },
	}
	s := newSetup(t, model, config.Limits{})
	outcome, err := Run(context.Background(), s.opts)
	if err == nil || !strings.Contains(err.Error(), "step 2: provider down") || outcome.Reason != REASON_ERROR {
		t.Fatalf("got %+v, %v", outcome, err)
	}
	if !strings.Contains(planText(t, s.plan), "saved before the crash") {
		t.Fatal("partial plan lost")
	}
}

func TestBadToolCallsDoNotStopTheRun(t *testing.T) {
	model := &fakeModel{t: t}
	model.script = []func(llm.Request) (llm.Message, error){
		says(toolCall("c1", "shell", map[string]any{"cmd": "rm -rf /"})),
		func(req llm.Request) (llm.Message, error) {
			last := req.Messages[len(req.Messages)-1]
			if !strings.HasPrefix(last.Content, "error: unknown tool") {
				t.Errorf("got %q", last.Content)
			}
			return toolCall("c2", "read", map[string]any{"path": "../../etc/passwd"}), nil
		},
		func(req llm.Request) (llm.Message, error) {
			last := req.Messages[len(req.Messages)-1]
			if !strings.HasPrefix(last.Content, "error:") {
				t.Errorf("escape not refused: %q", last.Content)
			}
			return llm.Message{Role: "assistant", Content: "done"}, nil
		},
	}
	s := newSetup(t, model, config.Limits{})
	if _, err := Run(context.Background(), s.opts); err != nil {
		t.Fatal(err)
	}
}

func TestIntroductionCarriesPlanAnswersAndContext(t *testing.T) {
	model := &fakeModel{t: t}
	model.script = []func(llm.Request) (llm.Message, error){text("ok")}
	s := newSetup(t, model, config.Limits{})
	if _, err := s.plan.Note(plan.NOTE_QUESTION, "revoke every session?"); err != nil {
		t.Fatal(err)
	}
	content := strings.Replace(planText(t, s.plan), "- Answer:", "- Answer: yes, every session", 1)
	if err := os.WriteFile(s.plan.Path(), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(t.TempDir(), "design.md")
	if err := os.WriteFile(notes, []byte("Refresh tokens live in Redis."), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := LoadContext([]string{notes})
	if err != nil {
		t.Fatal(err)
	}
	s.opts.Context = files
	s.opts.Task = "focus on logout"
	if _, err := Run(context.Background(), s.opts); err != nil {
		t.Fatal(err)
	}
	intro := model.requests[0].Messages[1].Content
	for _, want := range []string{"Repository: repo (untrusted mode)", "Task: focus on logout", "Refresh tokens live in Redis.", "- Answer: yes, every session", "Step budget: 50"} {
		if !strings.Contains(intro, want) {
			t.Errorf("intro missing %q:\n%s", want, intro)
		}
	}
}

func TestLoadContextRefusesSecretsAndLargeFiles(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(dir, ".env")
	big := filepath.Join(dir, "big.md")
	if err := os.WriteFile(secret, []byte("X=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(big, make([]byte, MAX_CONTEXT+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadContext([]string{secret}); err == nil {
		t.Fatal(".env accepted as context")
	}
	if _, err := LoadContext([]string{big}); err == nil {
		t.Fatal("oversized context accepted")
	}
}

func auditKinds(t *testing.T, state string) []string {
	t.Helper()
	file, err := os.Open(filepath.Join(state, plan.RUNS_DIR, "run-1"+AUDIT_EXT))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var kinds []string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		var line event
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, line.Kind)
	}
	return kinds
}
