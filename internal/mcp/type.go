package mcp

import (
	"bufio"
	"encoding/json"
	"io"

	"augur/internal/tools"
)

// Server serves Augur's tools over stdio, one JSON-RPC message per line.
// It is also the run's Asker: approvals go to the client as elicitations.
// It handles one message at a time and is not safe for concurrent use.
type Server struct {
	in     *bufio.Scanner
	out    io.Writer
	env    *tools.Env
	audit  Recorder
	elicit bool
	nextID int
	plan   string
}

// Recorder keeps the audit log; *agent.Audit satisfies it.
type Recorder interface {
	Record(kind string, data any) error
}

// incoming is any message from the client: a request, a notification, or
// the response to one of our own requests.
type incoming struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

// outgoing is a response to the client, or a request of ours (an
// elicitation).
type outgoing struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id"`
	Method  string    `json:"method,omitempty"`
	Params  any       `json:"params,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type initializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
	Capabilities    struct {
		Elicitation *json.RawMessage `json:"elicitation"`
	} `json:"capabilities"`
}

type callParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type callResult struct {
	Content []textContent `json:"content"`
	IsError bool          `json:"isError"`
}

type elicitResult struct {
	Action  string `json:"action"`
	Content struct {
		Allow bool `json:"allow"`
	} `json:"content"`
}
