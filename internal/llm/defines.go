package llm

import "net/http"

const (
	ROLE_SYSTEM    = "system"
	ROLE_USER      = "user"
	ROLE_ASSISTANT = "assistant"
	ROLE_TOOL      = "tool"
	TYPE_FUNCTION  = "function"

	COMPLETIONS_PATH = "/chat/completions"
	CONTENT_TYPE     = "application/json"
	APP_TITLE        = "augur"
	MAX_BODY         = 16 << 20
	MAX_ERROR_BODY   = 500
	FIRST_CHOICE     = 0
	FIRST_RETRY_MS   = 2000
	SECOND_RETRY_MS  = 5000
)

// retryBackoffMS is the wait before each retry of a failed call.
func retryBackoffMS() []int {
	return []int{FIRST_RETRY_MS, SECOND_RETRY_MS}
}

// retryable are HTTP statuses worth another try.
func retryable() []int {
	return []int{http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout}
}
