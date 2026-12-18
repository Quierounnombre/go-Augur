// Package mcp serves Augur's tools to an MCP client (OpenCode, Claude, a
// harness) over stdio. The client's model decides what to call; every call
// still goes through tools.Call, with Augur's scope, allowlists, limits,
// plan and audit log.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"augur/internal/prompt"
	"augur/internal/tools"
)

// New makes a server for one run. plan is the current plan, given to the
// client with Augur's rules when it connects.
func New(in io.Reader, out io.Writer, env *tools.Env, audit Recorder, plan string) *Server {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, FIRST_BUFFER), MAX_MESSAGE)
	return &Server{in: scanner, out: out, env: env, audit: audit, plan: plan}
}

// Serve answers messages until the client closes stdin or ctx ends.
func (server *Server) Serve(ctx context.Context) error {
	err := server.audit.Record(KIND_START, map[string]any{KEY_MODE: MODE_MCP, KEY_TRUSTED: server.env.Trusted})
	if err != nil {
		return err
	}
	for ctx.Err() == nil && server.in.Scan() {
		line := bytes.TrimSpace(server.in.Bytes())
		if len(line) == 0 {
			continue
		}
		err = server.handle(ctx, line)
		if err != nil {
			return err
		}
	}
	scanErr := server.in.Err()
	if scanErr != nil {
		return fmt.Errorf(READ_FAILED, scanErr)
	}
	return server.audit.Record(KIND_END, map[string]any{KEY_MODE: MODE_MCP})
}

// handle answers one message. Only a failure to write ends the session:
// anything wrong with the message itself is answered as an error.
func (server *Server) handle(ctx context.Context, line []byte) error {
	var message incoming
	err := json.Unmarshal(line, &message)
	if err != nil {
		return server.fail(nil, CODE_PARSE, MSG_PARSE)
	}
	if message.JSONRPC != JSONRPC_VERSION {
		return server.fail(message.ID, CODE_INVALID, MSG_INVALID)
	}
	if message.Method == "" {
		return nil
	}
	isNotification := len(message.ID) == 0
	result, rpcErr := server.dispatch(ctx, message)
	if isNotification {
		return nil
	}
	if rpcErr != nil {
		return server.fail(message.ID, rpcErr.Code, rpcErr.Message)
	}
	return server.write(outgoing{JSONRPC: JSONRPC_VERSION, ID: message.ID, Result: result})
}

func (server *Server) dispatch(ctx context.Context, message incoming) (any, *rpcError) {
	switch message.Method {
	case METHOD_INITIALIZE:
		return server.initialize(message.Params)
	case METHOD_PING:
		return map[string]any{}, nil
	case METHOD_TOOLS_LIST:
		return server.listTools(), nil
	case METHOD_TOOLS_CALL:
		return server.callTool(ctx, message.Params)
	}
	return nil, &rpcError{Code: CODE_NO_METHOD, Message: fmt.Sprintf(MSG_NO_METHOD, message.Method)}
}

// initialize agrees on a protocol revision and gives the client Augur's
// rules and the current plan as instructions.
func (server *Server) initialize(raw json.RawMessage) (any, *rpcError) {
	var params initializeParams
	err := json.Unmarshal(raw, &params)
	if err != nil {
		return nil, &rpcError{Code: CODE_BAD_PARAMS, Message: err.Error()}
	}
	server.elicit = params.Capabilities.Elicitation != nil
	version := supportedVersions()[0]
	if slices.Contains(supportedVersions(), params.ProtocolVersion) {
		version = params.ProtocolVersion
	}
	return map[string]any{
		KEY_PROTOCOL:     version,
		KEY_CAPABILITIES: map[string]any{KEY_TOOLS: map[string]any{KEY_LIST_CHANGED: false}},
		KEY_SERVER_INFO:  map[string]any{KEY_NAME: SERVER_NAME, KEY_VERSION: SERVER_VERSION},
		KEY_INSTRUCTIONS: prompt.AUGUR + fmt.Sprintf(PLAN_HEADING, server.plan),
	}, nil
}

func (server *Server) listTools() any {
	var listed []map[string]any
	for _, tool := range server.env.Offered() {
		listed = append(listed, map[string]any{KEY_NAME: tool.Name, KEY_DESCRIPTION: tool.Description, KEY_INPUT_SCHEMA: json.RawMessage(tool.Schema)})
	}
	return map[string]any{KEY_TOOLS: listed}
}

// callTool runs one tool through tools.Call, as a scan would. A tool
// failure is a result with isError, so the model sees it and can adapt.
func (server *Server) callTool(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	var params callParams
	err := json.Unmarshal(raw, &params)
	if err != nil {
		return nil, &rpcError{Code: CODE_BAD_PARAMS, Message: err.Error()}
	}
	arguments := string(params.Arguments)
	err = server.audit.Record(KIND_TOOL, map[string]any{KEY_NAME: params.Name, KEY_ARGUMENTS: arguments})
	if err != nil {
		return nil, &rpcError{Code: CODE_BUSY, Message: err.Error()}
	}
	output := tools.Call(ctx, server.env, params.Name, arguments)
	err = server.audit.Record(KIND_RESULT, map[string]any{KEY_NAME: params.Name, KEY_OUTPUT: output})
	if err != nil {
		return nil, &rpcError{Code: CODE_BUSY, Message: err.Error()}
	}
	return callResult{Content: []textContent{{Type: CONTENT_TEXT, Text: output}}, IsError: strings.HasPrefix(output, TOOL_ERROR_PREFIX)}, nil
}

// Ask sends the question to the client as an elicitation and waits for the
// answer. Requests that arrive meanwhile are answered busy (ping is
// answered); notifications are dropped.
func (server *Server) Ask(question string) (bool, error) {
	if !server.elicit {
		return false, errors.New(NO_ELICITATION)
	}
	server.nextID++
	id := server.nextID
	err := server.write(outgoing{JSONRPC: JSONRPC_VERSION, ID: id, Method: METHOD_ELICIT, Params: map[string]any{KEY_MESSAGE: question, KEY_REQUESTED_SCHEMA: approvalSchema()}})
	if err != nil {
		return false, err
	}
	for server.in.Scan() {
		var message incoming
		decodeErr := json.Unmarshal(server.in.Bytes(), &message)
		if decodeErr != nil {
			continue
		}
		if message.Method == "" && string(message.ID) == fmt.Sprint(id) {
			return answer(message)
		}
		writeErr := server.answerWhileWaiting(message)
		if writeErr != nil {
			return false, writeErr
		}
	}
	return false, errors.New(NO_ANSWER)
}

func answer(message incoming) (bool, error) {
	if message.Error != nil {
		return false, fmt.Errorf(ELICIT_FAILED, message.Error.Message)
	}
	var result elicitResult
	err := json.Unmarshal(message.Result, &result)
	if err != nil {
		return false, err
	}
	return result.Action == ELICIT_ACCEPT && result.Content.Allow, nil
}

func (server *Server) answerWhileWaiting(message incoming) error {
	if message.Method == "" || len(message.ID) == 0 {
		return nil
	}
	if message.Method == METHOD_PING {
		return server.write(outgoing{JSONRPC: JSONRPC_VERSION, ID: message.ID, Result: map[string]any{}})
	}
	return server.fail(message.ID, CODE_BUSY, MSG_BUSY)
}

func (server *Server) fail(id json.RawMessage, code int, message string) error {
	if len(id) == 0 {
		id = json.RawMessage(JSON_NULL)
	}
	return server.write(outgoing{JSONRPC: JSONRPC_VERSION, ID: id, Error: &rpcError{Code: code, Message: message}})
}

// write sends one message: JSON never contains a raw newline, so one line
// is one message.
func (server *Server) write(message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf(WRITE_FAILED, err)
	}
	_, err = server.out.Write(append(data, LINE_END))
	if err != nil {
		return fmt.Errorf(WRITE_FAILED, err)
	}
	return nil
}
