package kite

import (
	"context"
	"errors"
	"strings"

	"github.com/bizbox-asia/kite/internal/cdp"
)

// ErrorCode is a stable snake_case machine-readable error category.
type ErrorCode string

const (
	ErrCodeInvalidArg           ErrorCode = "invalid_arg"
	ErrCodeNotFound             ErrorCode = "not_found"
	ErrCodeTimeout              ErrorCode = "timeout"
	ErrCodeCanceled             ErrorCode = "canceled"
	ErrCodePageClosed           ErrorCode = "page_closed"
	ErrCodeTargetDestroyed      ErrorCode = "target_destroyed"
	ErrCodeNavigationFailed     ErrorCode = "navigation_failed"
	ErrCodeElementNotActionable ErrorCode = "element_not_actionable"
	ErrCodeStaleRef             ErrorCode = "stale_ref"
	ErrCodePolicyDenied         ErrorCode = "policy_denied"
	ErrCodePathRejected         ErrorCode = "path_rejected"
	ErrCodeProxyFailed          ErrorCode = "proxy_failed"
	ErrCodeLeakDetected         ErrorCode = "leak_detected"
	ErrCodeChallengeRequired    ErrorCode = "challenge_required"
	ErrCodeHeadfulRequired      ErrorCode = "headful_required"
	ErrCodeSchemaMismatch       ErrorCode = "schema_mismatch"
	ErrCodeRateLimited          ErrorCode = "rate_limited"
	ErrCodeOptionNotFound       ErrorCode = "option_not_found"
	ErrCodeBudgetExceeded       ErrorCode = "budget_exceeded"
	ErrCodeCDPError             ErrorCode = "cdp_error"
	ErrCodeInternal             ErrorCode = "internal"
)

// AllErrorCodes returns every stable ErrorCode in declaration order. It is the
// canonical list used by documentation, schema export and recovery mapping
// tests, so a new code is visible everywhere it must be handled.
func AllErrorCodes() []ErrorCode {
	return []ErrorCode{
		ErrCodeInvalidArg,
		ErrCodeNotFound,
		ErrCodeTimeout,
		ErrCodeCanceled,
		ErrCodePageClosed,
		ErrCodeTargetDestroyed,
		ErrCodeNavigationFailed,
		ErrCodeElementNotActionable,
		ErrCodeStaleRef,
		ErrCodePolicyDenied,
		ErrCodePathRejected,
		ErrCodeProxyFailed,
		ErrCodeLeakDetected,
		ErrCodeChallengeRequired,
		ErrCodeHeadfulRequired,
		ErrCodeSchemaMismatch,
		ErrCodeRateLimited,
		ErrCodeOptionNotFound,
		ErrCodeBudgetExceeded,
		ErrCodeCDPError,
		ErrCodeInternal,
	}
}

// KiteError is a classified error with a stable ErrorCode and retry guidance.
type KiteError struct {
	Code         ErrorCode `json:"code"`
	Message      string    `json:"message"`
	Retryable    bool      `json:"retryable"`
	Hint         string    `json:"hint,omitempty"`
	RetryAfterMs int       `json:"retry_after_ms,omitempty"`
	// Provider and Kind are set on challenge_required errors so clients can
	// tell which anti-bot gate was detected without re-probing the page.
	Provider string `json:"provider,omitempty"`
	Kind     string `json:"kind,omitempty"`
	// Candidates lists visible option labels for option_not_found errors.
	Candidates []string `json:"candidates,omitempty"`
	Err        error    `json:"-"`
}

func (e *KiteError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return string(e.Code)
}

func (e *KiteError) Unwrap() error { return e.Err }

// ClassifyError maps err to a *KiteError using sentinel errors and message
// heuristics. Returns nil when err is nil.
func ClassifyError(err error) *KiteError {
	if err == nil {
		return nil
	}
	var ke *KiteError
	if errors.As(err, &ke) {
		return ke
	}
	var valErr *ExtractValidationError
	if errors.As(err, &valErr) {
		return &KiteError{Code: ErrCodeSchemaMismatch, Message: err.Error(), Retryable: false, Err: err}
	}
	msg := err.Error()
	lower := strings.ToLower(msg)

	var cdpErr *cdp.Error
	if errors.As(err, &cdpErr) {
		retryable := strings.Contains(lower, "cannot find context") || strings.Contains(lower, "execution context") || strings.Contains(lower, "session")
		return &KiteError{Code: ErrCodeCDPError, Message: msg, Retryable: retryable, Err: err}
	}

	switch {
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(lower, "timed out") || strings.Contains(lower, "timeout"):
		return &KiteError{Code: ErrCodeTimeout, Message: msg, Retryable: true, Hint: "Retry with a larger timeout_ms", Err: err}
	case errors.Is(err, context.Canceled) || strings.Contains(lower, "context canceled"):
		return &KiteError{Code: ErrCodeCanceled, Message: msg, Retryable: false, Err: err}
	case errors.Is(err, ErrPageClosed):
		return &KiteError{Code: ErrCodePageClosed, Message: msg, Retryable: false, Hint: "Open or switch to an active page", Err: err}
	case errors.Is(err, ErrUnknownRef) || errors.Is(err, ErrNoSnapshot) || errors.Is(err, ErrStaleRef):
		return &KiteError{Code: ErrCodeStaleRef, Message: msg, Retryable: true, Hint: "Take a fresh snapshot and retry", Err: err}
	case strings.Contains(lower, "target destroyed") || strings.Contains(lower, "session closed"):
		return &KiteError{Code: ErrCodeTargetDestroyed, Message: msg, Retryable: true, Hint: "Re-open page or retry", Err: err}
	case errors.Is(err, ErrElementHidden) || errors.Is(err, ErrElementObscured) || errors.Is(err, ErrElementOutsideViewport) || errors.Is(err, ErrElementPointerEvents) ||
		strings.Contains(lower, "obscured") || strings.Contains(lower, "outside-viewport") || strings.Contains(lower, "pointer-events") || strings.Contains(lower, "hidden"):
		return &KiteError{Code: ErrCodeElementNotActionable, Message: msg, Retryable: true, Hint: "Wait for element stability/visibility or pass force: true", Err: err}
	case errors.Is(err, ErrElementDisabled) || errors.Is(err, ErrElementInert) || errors.Is(err, ErrElementReadOnly):
		return &KiteError{Code: ErrCodeElementNotActionable, Message: msg, Retryable: false, Err: err}
	case strings.Contains(lower, "readonly") || strings.Contains(lower, "aria-disabled") || strings.Contains(lower, "inert") || strings.Contains(lower, "disabled"):
		return &KiteError{Code: ErrCodeElementNotActionable, Message: msg, Retryable: false, Err: err}
	case strings.Contains(lower, "human_handoff_required") || strings.Contains(lower, "challenge"):
		return &KiteError{Code: ErrCodeChallengeRequired, Message: msg, Retryable: false, Hint: "Hand off to a human to complete the challenge", Err: err}
	case strings.Contains(lower, "proxy"):
		return &KiteError{Code: ErrCodeProxyFailed, Message: msg, Retryable: true, Err: err}
	case strings.Contains(lower, "leak"):
		return &KiteError{Code: ErrCodeLeakDetected, Message: msg, Retryable: false, Err: err}
	case strings.Contains(lower, "navigate ") || strings.Contains(lower, "net::err_"):
		return &KiteError{Code: ErrCodeNavigationFailed, Message: msg, Retryable: true, Err: err}
	case strings.Contains(lower, "429") || strings.Contains(lower, "rate limit") || strings.Contains(lower, "too many requests"):
		return &KiteError{Code: ErrCodeRateLimited, Message: msg, Retryable: true, Err: err}
	case strings.Contains(lower, "option_not_found") || strings.Contains(lower, "option not found"):
		return &KiteError{Code: ErrCodeOptionNotFound, Message: msg, Retryable: false, Err: err}
	case strings.Contains(lower, "not found"):
		return &KiteError{Code: ErrCodeNotFound, Message: msg, Retryable: false, Err: err}
	case strings.Contains(lower, "outside") || strings.Contains(lower, "traversal") || strings.Contains(lower, "invalid path") || strings.Contains(lower, "escape segment") || strings.Contains(lower, "symlink"):
		return &KiteError{Code: ErrCodePathRejected, Message: msg, Retryable: false, Err: err}
	case strings.Contains(lower, "blocked") || strings.Contains(lower, "refusing") || strings.Contains(lower, "denied") || strings.Contains(lower, "unsafe"):
		return &KiteError{Code: ErrCodePolicyDenied, Message: msg, Retryable: false, Err: err}
	case strings.Contains(lower, "missing ") || strings.Contains(lower, "must be") || strings.Contains(lower, "invalid"):
		return &KiteError{Code: ErrCodeInvalidArg, Message: msg, Retryable: false, Err: err}
	default:
		return &KiteError{Code: ErrCodeInternal, Message: msg, Retryable: false, Err: err}
	}
}
