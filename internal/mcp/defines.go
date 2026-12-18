package mcp

const (
	JSONRPC_VERSION = "2.0"
	SERVER_NAME     = "augur"
	SERVER_VERSION  = "0.2.0"
	MAX_MESSAGE     = 8 * 1024 * 1024
	FIRST_BUFFER    = 64 * 1024
	LINE_END        = '\n'

	METHOD_INITIALIZE = "initialize"
	METHOD_PING       = "ping"
	METHOD_TOOLS_LIST = "tools/list"
	METHOD_TOOLS_CALL = "tools/call"
	METHOD_ELICIT     = "elicitation/create"
	ELICIT_ACCEPT     = "accept"
	CONTENT_TEXT      = "text"
	TOOL_ERROR_PREFIX = "error: "
	PLAN_HEADING      = "\n\nCurrent plan:\n```markdown\n%s```\n"

	CODE_PARSE      = -32700
	CODE_INVALID    = -32600
	CODE_NO_METHOD  = -32601
	CODE_BAD_PARAMS = -32602
	CODE_BUSY       = -32000
	MSG_PARSE       = "parse error"
	MSG_INVALID     = "not a JSON-RPC 2.0 request"
	MSG_NO_METHOD   = "method not found: %s"
	MSG_BUSY        = "busy: waiting for the user's answer to an earlier call"
	NO_ELICITATION  = "the client cannot ask the user"
	NO_ANSWER       = "the client closed the connection before answering"
	ELICIT_FAILED   = "the client could not ask the user: %s"
	WRITE_FAILED    = "write to client: %w"
	READ_FAILED     = "read from client: %w"

	KEY_TYPE             = "type"
	KEY_ALLOW            = "allow"
	KEY_MODE             = "mode"
	KEY_TRUSTED          = "trusted"
	KEY_TOOLS            = "tools"
	KEY_NAME             = "name"
	KEY_VERSION          = "version"
	KEY_DESCRIPTION      = "description"
	KEY_INPUT_SCHEMA     = "inputSchema"
	KEY_ARGUMENTS        = "arguments"
	KEY_OUTPUT           = "output"
	KEY_MESSAGE          = "message"
	KEY_REQUESTED_SCHEMA = "requestedSchema"
	KEY_PROTOCOL         = "protocolVersion"
	KEY_CAPABILITIES     = "capabilities"
	KEY_LIST_CHANGED     = "listChanged"
	KEY_SERVER_INFO      = "serverInfo"
	KEY_INSTRUCTIONS     = "instructions"
	KEY_PROPERTIES       = "properties"
	KEY_REQUIRED         = "required"
	KEY_TITLE            = "title"
	TYPE_OBJECT          = "object"
	TYPE_BOOLEAN         = "boolean"
	TITLE_ALLOW          = "Allow"
	JSON_NULL            = "null"

	KIND_START  = "start"
	KIND_TOOL   = "tool"
	KIND_RESULT = "result"
	KIND_END    = "end"
	MODE_MCP    = "mcp"
)

// supportedVersions are the protocol revisions Augur speaks, newest first.
func supportedVersions() []string {
	return []string{"2025-06-18", "2025-03-26", "2024-11-05"}
}

// approvalSchema is the form an approval shows: one yes/no field.
func approvalSchema() map[string]any {
	return map[string]any{
		KEY_TYPE:       TYPE_OBJECT,
		KEY_PROPERTIES: map[string]any{KEY_ALLOW: map[string]any{KEY_TYPE: TYPE_BOOLEAN, KEY_TITLE: TITLE_ALLOW}},
		KEY_REQUIRED:   []string{KEY_ALLOW},
	}
}
