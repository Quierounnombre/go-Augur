// Package llm is a minimal OpenAI-compatible chat client with tool calls,
// standard library only.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// New makes a client. timeout bounds one HTTP call.
func New(baseURL string, key string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		key:     key,
		http:    &http.Client{Timeout: timeout},
		retries: retryBackoffMS(),
	}
}

// Tool builds a function tool definition.
func Tool(name string, description string, schema string) ToolDef {
	def := ToolDef{Type: TYPE_FUNCTION}
	def.Function.Name = name
	def.Function.Description = description
	def.Function.Parameters = json.RawMessage(schema)
	return def
}

// Chat sends one request, retrying rate limits and server errors.
func (client *Client) Chat(ctx context.Context, req Request) (Response, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return Response{}, fmt.Errorf("encode request: %w", err)
	}
	resp, retry, err := client.post(ctx, body)
	for _, waitMS := range client.retries {
		if !retry {
			break
		}
		err = sleep(ctx, time.Duration(waitMS)*time.Millisecond)
		if err != nil {
			return Response{}, err
		}
		resp, retry, err = client.post(ctx, body)
	}
	if err != nil {
		return Response{}, err
	}
	if len(resp.Choices) == 0 {
		return Response{}, errors.New("model returned no choices")
	}
	return resp, nil
}

// post makes one attempt and reports whether a failure is worth retrying.
func (client *Client) post(ctx context.Context, body []byte) (Response, bool, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, client.baseURL+COMPLETIONS_PATH, bytes.NewReader(body))
	if err != nil {
		return Response{}, false, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+client.key)
	httpReq.Header.Set("Content-Type", CONTENT_TYPE)
	httpReq.Header.Set("X-Title", APP_TITLE)
	httpResp, err := client.http.Do(httpReq)
	if err != nil {
		return Response{}, ctx.Err() == nil, fmt.Errorf("call model: %w", err)
	}
	defer httpResp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(httpResp.Body, MAX_BODY))
	if err != nil {
		return Response{}, true, fmt.Errorf("read model response: %w", err)
	}
	if httpResp.StatusCode != http.StatusOK {
		return Response{}, slices.Contains(retryable(), httpResp.StatusCode), fmt.Errorf("model returned %s: %s", httpResp.Status, snippet(data))
	}
	var resp Response
	err = json.Unmarshal(data, &resp)
	if err != nil {
		return Response{}, false, fmt.Errorf("decode model response: %w", err)
	}
	if resp.Error != nil {
		return Response{}, false, fmt.Errorf("model error: %s", resp.Error.Message)
	}
	return resp, false, nil
}

// Reply is the first choice's message.
func (resp Response) Reply() Message {
	return resp.Choices[FIRST_CHOICE].Message
}

func sleep(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("wait for retry: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

func snippet(data []byte) string {
	text := strings.TrimSpace(string(data))
	if len(text) > MAX_ERROR_BODY {
		return text[:MAX_ERROR_BODY] + "…"
	}
	return text
}
