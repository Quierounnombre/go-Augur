package agent

import (
	"context"
	"encoding/json"
	"os"

	"augur/internal/llm"
	"augur/internal/tools"
)

// Chatter is the model. *llm.Client satisfies it; tests use a fake.
type Chatter interface {
	Chat(ctx context.Context, req llm.Request) (llm.Response, error)
}

// Options are the inputs of one run.
type Options struct {
	Model   string
	Chat    Chatter
	Env     *tools.Env
	Audit   *Audit
	Repo    string
	Task    string
	Context []ContextFile
}

// ContextFile is a file given with --context.
type ContextFile struct {
	Name string
	Body string
}

// Outcome is how a run ended.
type Outcome struct {
	Steps   int
	Tokens  int
	Limited bool
	Reason  string
}

// Audit writes one JSON line per event of a run.
type Audit struct {
	file    *os.File
	encoder *json.Encoder
}

// event is one audit line.
type event struct {
	Time string `json:"time"`
	Kind string `json:"kind"`
	Data any    `json:"data"`
}
