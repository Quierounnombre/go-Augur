package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const OK_BODY = `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"c1","type":"function","function":{"name":"read","arguments":"{\"path\":\"main.go\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`

func fast(client *Client) *Client {
	client.retries = []int{1, 1}
	return client
}

func TestChatSendsRequestAndParsesToolCalls(t *testing.T) {
	var got Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("path %s auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Error(err)
		}
		io.WriteString(w, OK_BODY)
	}))
	defer server.Close()
	client := New(server.URL+"/api/v1/", "k", time.Second)
	resp, err := client.Chat(context.Background(), Request{
		Model:    "m",
		Messages: []Message{{Role: ROLE_USER, Content: "hi"}},
		Tools:    []ToolDef{Tool("read", "read a file", `{"type":"object"}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := resp.Reply().ToolCalls[0]
	if call.ID != "c1" || call.Function.Name != "read" || call.Function.Arguments != `{"path":"main.go"}` || resp.Usage.TotalTokens != 15 {
		t.Fatalf("%+v", resp)
	}
	if got.Model != "m" || got.Tools[0].Function.Name != "read" || string(got.Tools[0].Function.Parameters) != `{"type":"object"}` {
		t.Fatalf("request %+v", got)
	}
}

func TestChatOmitsToolsWhenNone(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"tools"`) {
			t.Errorf("tools sent: %s", body)
		}
		io.WriteString(w, OK_BODY)
	}))
	defer server.Close()
	if _, err := New(server.URL, "k", time.Second).Chat(context.Background(), Request{Model: "m"}); err != nil {
		t.Fatal(err)
	}
}

func TestChatRetriesRateLimits(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			http.Error(w, "slow down", http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, OK_BODY)
	}))
	defer server.Close()
	if _, err := fast(New(server.URL, "k", time.Second)).Chat(context.Background(), Request{}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatalf("calls %d", calls.Load())
	}
}

func TestChatErrors(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
		want   string
		calls  int32
	}{
		"bad request is not retried": {http.StatusBadRequest, `{"error":"bad model"}`, "400 Bad Request", 1},
		"server errors are retried":  {http.StatusBadGateway, "down", "502", 3},
		"no choices":                 {http.StatusOK, `{"choices":[]}`, "no choices", 1},
		"error object":               {http.StatusOK, `{"error":{"message":"quota"}}`, "quota", 1},
		"not JSON":                   {http.StatusOK, `<html>`, "decode", 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			_, err := fast(New(server.URL, "secret-key", time.Second)).Chat(context.Background(), Request{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "secret-key") {
				t.Fatal("key leaked into an error")
			}
			if calls.Load() != tc.calls {
				t.Fatalf("calls %d, want %d", calls.Load(), tc.calls)
			}
		})
	}
}

func TestChatHonorsContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := New(server.URL, "k", 10*time.Second).Chat(ctx, Request{}); err == nil {
		t.Fatal("no error after cancel")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("cancel not honored")
	}
}
