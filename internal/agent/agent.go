// Package agent runs the loop: ask the model, run the tools it calls, feed
// the results back, until it is done or a limit is hit.
package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"augur/internal/llm"
	"augur/internal/prompt"
	"augur/internal/scope"
	"augur/internal/tools"
)

// Run executes one scan. The plan is written as the model goes, so even a
// run that fails halfway leaves its findings behind.
func Run(ctx context.Context, opts Options) (Outcome, error) {
	limits := opts.Env.Config.Limits
	defs := toolDefs(opts.Env)
	intro, err := introduction(opts)
	if err != nil {
		return Outcome{}, err
	}
	messages := []llm.Message{
		{Role: llm.ROLE_SYSTEM, Content: prompt.System()},
		{Role: llm.ROLE_USER, Content: intro},
	}
	err = opts.Audit.Record(KIND_START, map[string]any{"repo": opts.Repo, "model": opts.Model, "trusted": opts.Env.Trusted, "task": opts.Task, KEY_TOOLS: len(defs)})
	if err != nil {
		return Outcome{}, err
	}
	runCtx, cancel := context.WithTimeout(ctx, limits.RunTimeout())
	defer cancel()
	outcome := Outcome{Reason: REASON_STEPS}
	for outcome.Steps < limits.Steps && outcome.Tokens < limits.Tokens && !timeUp(runCtx) {
		outcome.Steps++
		reply, stepErr := step(runCtx, opts, &outcome, llm.Request{Model: opts.Model, Messages: messages, Tools: defs})
		if stepErr != nil && timeUp(runCtx) {
			break
		}
		if stepErr != nil {
			outcome.Reason = REASON_ERROR
			return outcome, stepErr
		}
		messages = append(messages, reply)
		if len(reply.ToolCalls) == 0 {
			outcome.Reason = REASON_DONE
			return outcome, finish(opts, outcome, reply.Content)
		}
		results, toolErr := runTools(runCtx, opts, reply.ToolCalls)
		if toolErr != nil {
			outcome.Reason = REASON_ERROR
			return outcome, toolErr
		}
		messages = append(messages, results...)
	}
	if outcome.Tokens >= limits.Tokens {
		outcome.Reason = REASON_TOKENS
	}
	if timeUp(runCtx) {
		outcome.Reason = REASON_TIME
	}
	outcome.Limited = true
	// The closing call gets the caller's context: the run's own time is up,
	// but the user may still want the summary, and an interrupt still stops it.
	return outcome, closing(ctx, opts, &outcome, messages)
}

// timeUp reports whether the run's time limit, not an interrupt, ended it.
func timeUp(runCtx context.Context) bool {
	return errors.Is(runCtx.Err(), context.DeadlineExceeded)
}

// closing asks for a text-only summary once a limit is hit.
func closing(ctx context.Context, opts Options, outcome *Outcome, messages []llm.Message) error {
	messages = append(messages, llm.Message{Role: llm.ROLE_USER, Content: fmt.Sprintf(FINAL_PROMPT, outcome.Reason)})
	reply, err := step(ctx, opts, outcome, llm.Request{Model: opts.Model, Messages: messages})
	if err != nil {
		return err
	}
	return finish(opts, *outcome, reply.Content)
}

// step makes one model call within the model timeout and counts its tokens.
func step(ctx context.Context, opts Options, outcome *Outcome, req llm.Request) (llm.Message, error) {
	err := opts.Audit.Record(KIND_REQUEST, map[string]any{KEY_STEP: outcome.Steps, "messages": len(req.Messages), KEY_TOOLS: len(req.Tools) > 0})
	if err != nil {
		return llm.Message{}, err
	}
	callCtx, cancel := context.WithTimeout(ctx, opts.Env.Config.Limits.ModelTimeout())
	defer cancel()
	resp, err := opts.Chat.Chat(callCtx, req)
	if err != nil {
		return llm.Message{}, fmt.Errorf("step %d: %w", outcome.Steps, err)
	}
	outcome.Tokens += resp.Usage.TotalTokens
	reply := resp.Reply()
	reply.Role = llm.ROLE_ASSISTANT
	err = opts.Audit.Record(KIND_RESPONSE, map[string]any{KEY_STEP: outcome.Steps, "message": reply, "usage": resp.Usage})
	if err != nil {
		return llm.Message{}, err
	}
	return reply, nil
}

// runTools runs each requested tool in order and returns the tool messages.
func runTools(ctx context.Context, opts Options, calls []llm.ToolCall) ([]llm.Message, error) {
	var results []llm.Message
	for _, call := range calls {
		err := opts.Audit.Record(KIND_TOOL, map[string]any{KEY_ID: call.ID, "name": call.Function.Name, "arguments": call.Function.Arguments})
		if err != nil {
			return nil, err
		}
		output := tools.Call(ctx, opts.Env, call.Function.Name, call.Function.Arguments)
		err = opts.Audit.Record(KIND_RESULT, map[string]any{KEY_ID: call.ID, "output": output})
		if err != nil {
			return nil, err
		}
		results = append(results, llm.Message{Role: llm.ROLE_TOOL, ToolCallID: call.ID, Content: output})
	}
	return results, nil
}

func finish(opts Options, outcome Outcome, summary string) error {
	err := opts.Env.Plan.AddSummary(opts.Env.RunID, summary)
	if err != nil {
		return err
	}
	return opts.Audit.Record(KIND_END, outcome)
}

func toolDefs(env *tools.Env) []llm.ToolDef {
	var defs []llm.ToolDef
	for _, tool := range env.Offered() {
		defs = append(defs, llm.Tool(tool.Name, tool.Description, tool.Schema))
	}
	return defs
}

// introduction is the first user message: the repo, the task, the context
// files and the current plan with the user's answers.
func introduction(opts Options) (string, error) {
	mode := UNTRUSTED_MODE
	if opts.Env.Trusted {
		mode = TRUSTED_MODE
	}
	task := strings.TrimSpace(opts.Task)
	if task == "" {
		task = DEFAULT_TASK
	}
	current, err := opts.Env.Plan.Content()
	if err != nil {
		return "", err
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Repository: %s (%s mode)\nStep budget: %d model calls\n\nTask: %s\n", opts.Repo, mode, opts.Env.Config.Limits.Steps, task)
	for _, file := range opts.Context {
		fmt.Fprintf(&out, "\nContext file %s:\n```\n%s\n```\n", file.Name, file.Body)
	}
	fmt.Fprintf(&out, "\nCurrent plan:\n```markdown\n%s```\n", current)
	return out.String(), nil
}

// LoadContext reads --context files. They may live anywhere the user
// chose, but the secret denylist still applies and each is capped.
func LoadContext(paths []string) ([]ContextFile, error) {
	var files []ContextFile
	for _, name := range paths {
		if scope.IsDenied(name) {
			return nil, fmt.Errorf("%s is a secret or git internal file; refusing to send it", name)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("read context: %w", err)
		}
		if len(data) > MAX_CONTEXT {
			return nil, fmt.Errorf("%s is larger than %d KB", name, MAX_CONTEXT/BYTES_PER_KB)
		}
		files = append(files, ContextFile{Name: name, Body: string(data)})
	}
	return files, nil
}
