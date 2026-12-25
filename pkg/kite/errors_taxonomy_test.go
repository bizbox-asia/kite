package kite

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestClassifyErrorTaxonomy(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		wantCode  ErrorCode
		retryable bool
	}{
		{"nil", nil, "", false},
		{"timeout", context.DeadlineExceeded, ErrCodeTimeout, true},
		{"wrapped timeout", fmt.Errorf("nav: %w", context.DeadlineExceeded), ErrCodeTimeout, true},
		{"canceled", context.Canceled, ErrCodeCanceled, false},
		{"page_closed", ErrPageClosed, ErrCodePageClosed, false},
		{"stale_ref", ErrUnknownRef, ErrCodeStaleRef, true},
		{"no_snapshot", ErrNoSnapshot, ErrCodeStaleRef, true},
		{"not_actionable", fmt.Errorf("%w: e1 is obscured after 5s", ErrUnknownRef), ErrCodeStaleRef, true},
		{"obscured", errors.New("click e1: obscured by div"), ErrCodeElementNotActionable, true},
		{"readonly", errors.New("fill e1: readonly"), ErrCodeElementNotActionable, false},
		{"navigation", errors.New("navigate https://x.test: net::ERR_NAME_NOT_RESOLVED"), ErrCodeNavigationFailed, true},
		{"proxy", errors.New("proxy connect failed: 407"), ErrCodeProxyFailed, true},
		{"challenge", errors.New("human_handoff_required: turnstile"), ErrCodeChallengeRequired, false},
		{"typed", &KiteError{Code: ErrCodeRateLimited, Message: "slow down", Retryable: true, RetryAfterMs: 1500}, ErrCodeRateLimited, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ke := ClassifyError(tc.err)
			if tc.err == nil {
				if ke != nil {
					t.Fatalf("ClassifyError(nil) = %+v, want nil", ke)
				}
				return
			}
			if ke == nil {
				t.Fatal("ClassifyError returned nil")
			}
			if ke.Code != tc.wantCode {
				t.Errorf("Code = %q, want %q", ke.Code, tc.wantCode)
			}
			if ke.Retryable != tc.retryable {
				t.Errorf("Retryable = %v, want %v", ke.Retryable, tc.retryable)
			}
		})
	}

	wrapped := &KiteError{Code: ErrCodePageClosed, Message: "gone", Err: ErrPageClosed}
	if !errors.Is(wrapped, ErrPageClosed) {
		t.Fatal("KiteError.Unwrap must preserve sentinel errors.Is")
	}
}
