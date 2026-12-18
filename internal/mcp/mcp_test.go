package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"augur/internal/config"
	"augur/internal/plan"
	"augur/internal/runner"
	"augur/internal/scope"
	"augur/internal/tools"
)

type memoryAudit struct {
	kinds []string
}

func (audit *memoryAudit) Record(kind string, _ any) error {
	audit.kinds = append(audit.kinds, kind)
	return nil
}

type session struct {
	env     *tools.Env
	audit   *memoryAudit
	outside string
}

func newSession(t *testing.T) session {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, err := scope.New(root)
	if err != nil {
		t.Fatal(err)
	}
	statePlan, err := plan.Open(t.TempDir(), "repo")
	if err != nil {
		t.Fatal(err)
	}
	env := &tools.Env{Scope: sc, Config: config.WithDefaults(config.Config{}), Plan: statePlan, Box: &runner.Box{}, RunID: "run-mcp"}
	return session{env: env, audit: &memoryAudit{}, outside: t.TempDir()}
}

// exchange feeds the lines to a fresh server and returns every message it
// wrote, decoded.
func exchange(t *testing.T, s session, lines ...string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	server := New(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out, s.env, s.audit, "# plan\n")
	s.env.Asker = server
	if err := server.Serve(context.Background()); err != nil {
		t.Fatal(err)
	}
	var messages []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var message map[string]any
		if err := json.Unmarshal([]byte(line), &message); err != nil {
			t.Fatalf("not one JSON message per line: %q", line)
		}
		messages = append(messages, message)
	}
	return messages
}

func initialize(capabilities string) string {
	return `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":` + capabilities + `,"clientInfo":{"name":"test"}}}`
}

func callLine(id int, name string, args string) string {
	data, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call", "params": map[string]any{"name": name, "arguments": json.RawMessage(args)}})
	return string(data)
}

func text(t *testing.T, message map[string]any) (string, bool) {
	t.Helper()
	result, ok := message["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result: %v", message)
	}
	content := result["content"].([]any)[0].(map[string]any)
	return content["text"].(string), result["isError"].(bool)
}

func TestHandshakeAndToolList(t *testing.T) {
	s := newSession(t)
	messages := exchange(t, s,
		initialize(`{}`),
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
	)
	if len(messages) != 3 {
		t.Fatalf("want 3 answers (the notification gets none), got %d: %v", len(messages), messages)
	}
	init := messages[0]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-03-26" || !strings.Contains(init["instructions"].(string), "Augur rules") || !strings.Contains(init["instructions"].(string), "# plan") {
		t.Fatalf("initialize: %v", init)
	}
	var listed []string
	for _, tool := range messages[1]["result"].(map[string]any)["tools"].([]any) {
		entry := tool.(map[string]any)
		listed = append(listed, entry["name"].(string))
		if _, ok := entry["inputSchema"].(map[string]any); !ok {
			t.Fatalf("%s: schema is not an object", entry["name"])
		}
	}
	names := " " + strings.Join(listed, " ") + " "
	if !strings.Contains(names, " read ") || strings.Contains(names, " http_get ") || strings.Contains(names, " ssh_run ") {
		t.Fatalf("untrusted tool list: %s", names)
	}
	if s.audit.kinds[0] != KIND_START || s.audit.kinds[len(s.audit.kinds)-1] != KIND_END {
		t.Fatalf("audit: %v", s.audit.kinds)
	}
}

func TestToolCallsGoThroughAugur(t *testing.T) {
	s := newSession(t)
	messages := exchange(t, s,
		initialize(`{}`),
		callLine(1, "read", `{"path":"main.go"}`),
		callLine(2, "read", `{"path":"/etc/passwd"}`),
		callLine(3, "rm", `{}`),
		callLine(4, "http_get", `{"url":"https://example.com"}`),
	)
	output, isError := text(t, messages[1])
	if isError || !strings.Contains(output, "func main()") {
		t.Fatalf("read: %q", output)
	}
	for i, what := range map[int]string{2: "outside the scope", 3: "unknown tool", 4: "unknown tool"} {
		output, isError = text(t, messages[i])
		if !isError {
			t.Fatalf("%s: not an error: %q", what, output)
		}
	}
	if strings.Count(strings.Join(s.audit.kinds, " "), KIND_TOOL) != 4 {
		t.Fatalf("calls not audited: %v", s.audit.kinds)
	}
}

func TestProtocolErrors(t *testing.T) {
	s := newSession(t)
	messages := exchange(t, s,
		`{not json`,
		`{"id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","method":"some/notification"}`,
	)
	want := []float64{CODE_PARSE, CODE_INVALID, CODE_NO_METHOD}
	if len(messages) != len(want) {
		t.Fatalf("got %d answers: %v", len(messages), messages)
	}
	for i, code := range want {
		rpcErr, ok := messages[i]["error"].(map[string]any)
		if !ok || rpcErr["code"].(float64) != code {
			t.Fatalf("answer %d: %v, want code %v", i, messages[i], code)
		}
	}
	if messages[0]["id"] != nil {
		t.Fatalf("parse error must have a null id: %v", messages[0])
	}
}

func accessRequest(s session) string {
	return callLine(1, "request_access", `{"kind":"path","target":"`+s.outside+`","reason":"read the shared config"}`)
}

// The approval goes to the client as an elicitation; the client's answer
// is the line after the call.
func TestApprovalByElicitation(t *testing.T) {
	cases := map[string]struct {
		answer string
		want   string
	}{
		"accepted": {`{"jsonrpc":"2.0","id":1,"result":{"action":"accept","content":{"allow":true}}}`, "allowed for this run"},
		"unticked": {`{"jsonrpc":"2.0","id":1,"result":{"action":"accept","content":{"allow":false}}}`, "denied"},
		"declined": {`{"jsonrpc":"2.0","id":1,"result":{"action":"decline"}}`, "denied"},
		"error":    {`{"jsonrpc":"2.0","id":1,"error":{"code":-1,"message":"no UI"}}`, "could not ask"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := newSession(t)
			messages := exchange(t, s, initialize(`{"elicitation":{}}`), accessRequest(s), tc.answer)
			if len(messages) != 3 || messages[1]["method"] != METHOD_ELICIT {
				t.Fatalf("no elicitation: %v", messages)
			}
			question := messages[1]["params"].(map[string]any)["message"].(string)
			if !strings.Contains(question, s.outside) || !strings.Contains(question, "read the shared config") {
				t.Fatalf("question: %q", question)
			}
			output, _ := text(t, messages[2])
			if !strings.Contains(output, tc.want) {
				t.Fatalf("got %q, want %q", output, tc.want)
			}
		})
	}
}

func TestNoElicitationMeansDenied(t *testing.T) {
	s := newSession(t)
	messages := exchange(t, s, initialize(`{}`), accessRequest(s))
	if len(messages) != 2 {
		t.Fatalf("asked a client that cannot answer: %v", messages)
	}
	output, _ := text(t, messages[1])
	if !strings.Contains(output, "could not ask") {
		t.Fatalf("got %q", output)
	}
	content, err := s.env.Plan.Content()
	if err != nil || !strings.Contains(content, s.outside) {
		t.Fatalf("denied request not recorded in the plan: %v\n%s", err, content)
	}
}

func TestWhileWaitingForTheUser(t *testing.T) {
	s := newSession(t)
	messages := exchange(t, s,
		initialize(`{"elicitation":{}}`),
		accessRequest(s),
		`{"jsonrpc":"2.0","id":"p","method":"ping"}`,
		callLine(9, "read", `{"path":"main.go"}`),
		`{"jsonrpc":"2.0","id":1,"result":{"action":"accept","content":{"allow":true}}}`,
	)
	if len(messages) != 5 {
		t.Fatalf("got %d: %v", len(messages), messages)
	}
	if messages[2]["id"] != "p" || messages[2]["error"] != nil {
		t.Fatalf("ping not answered: %v", messages[2])
	}
	if rpcErr, ok := messages[3]["error"].(map[string]any); !ok || rpcErr["code"].(float64) != CODE_BUSY {
		t.Fatalf("concurrent call not refused: %v", messages[3])
	}
	if output, _ := text(t, messages[4]); !strings.Contains(output, "allowed") {
		t.Fatalf("got %q", output)
	}
}

func TestClosedWhileAsking(t *testing.T) {
	s := newSession(t)
	messages := exchange(t, s, initialize(`{"elicitation":{}}`), accessRequest(s))
	output, _ := text(t, messages[2])
	if !strings.Contains(output, NO_ANSWER) {
		t.Fatalf("got %q", output)
	}
}
