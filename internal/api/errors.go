package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/modelpod/cli/internal/exitcode"
)

// Error represents a structured error from the ModelPod server or MCP tool.
type Error struct {
	HTTPStatus int    `json:"http_status,omitempty"`
	Code       string `json:"code,omitempty"`
	Message    string `json:"message"`
	JobID      string `json:"job_id,omitempty"`
	exitCode   int
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.HTTPStatus > 0 {
		return fmt.Sprintf("HTTP %d", e.HTTPStatus)
	}
	return "request failed"
}

// ExitCode implements exitcode.Coder.
func (e *Error) ExitCode() int {
	if e.exitCode != 0 {
		return e.exitCode
	}
	switch e.HTTPStatus {
	case http.StatusUnauthorized, http.StatusForbidden:
		return exitcode.Auth
	case http.StatusNotFound:
		return exitcode.NotFound
	case http.StatusTooManyRequests:
		return exitcode.RateLimit
	case http.StatusPaymentRequired:
		return exitcode.Billing
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return exitcode.Validation
	default:
		return exitcode.General
	}
}

// classifyToolError maps MCP tool error messages to semantic exit codes.
func classifyToolError(msg string) *Error {
	lower := strings.ToLower(msg)
	code := exitcode.General
	errCode := "tool_error"
	switch {
	case strings.Contains(lower, "not signed in") || strings.Contains(lower, "unauthorized") || strings.Contains(lower, "invalid token"):
		code = exitcode.Auth
		errCode = "unauthorized"
	case strings.Contains(lower, "insufficient credits") || strings.Contains(lower, "balance") || strings.Contains(lower, "slot limit") || strings.Contains(lower, "plan limit"):
		code = exitcode.Billing
		errCode = "insufficient_credits"
	case strings.Contains(lower, "not found"):
		code = exitcode.NotFound
		errCode = "not_found"
	case strings.Contains(lower, "rate limit") || strings.Contains(lower, "too many requests"):
		code = exitcode.RateLimit
		errCode = "rate_limited"
	case strings.Contains(lower, "required") || strings.Contains(lower, "invalid") || strings.Contains(lower, "unsupported") || strings.Contains(lower, "must be") || strings.Contains(lower, "restricted") || strings.Contains(lower, "nsfw"):
		code = exitcode.Validation
		errCode = "validation_error"
	}
	return &Error{
		Code:     errCode,
		Message:  strings.TrimSpace(msg),
		exitCode: code,
	}
}
