package agent

const (
	AUDIT_EXT       = ".jsonl"
	AUDIT_FILE_MODE = 0o600
	TIME_FORMAT     = "2006-01-02T15:04:05.000Z07:00"
	BYTES_PER_KB    = 1024
	MAX_CONTEXT     = 100 * BYTES_PER_KB
	KEY_STEP        = "step"
	KEY_TOOLS       = "tools"
	KEY_ID          = "id"

	KIND_START     = "start"
	KIND_REQUEST   = "model_request"
	KIND_RESPONSE  = "model_response"
	KIND_TOOL      = "tool_call"
	KIND_RESULT    = "tool_result"
	KIND_END       = "end"
	REASON_DONE    = "done"
	REASON_STEPS   = "step limit"
	REASON_TOKENS  = "token limit"
	REASON_ERROR   = "error"
	REASON_TIME    = "run time limit"
	DEFAULT_TASK   = "Map the project and look for probable bugs."
	TRUSTED_MODE   = "trusted"
	UNTRUSTED_MODE = "untrusted"

	FINAL_PROMPT = "The %s was reached and tools are now disabled. Reply with a short summary of this run: what you checked, what you found, and what to look at next."
)
