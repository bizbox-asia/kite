package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// wantRecovery pins the first recovery action for every ErrorCode so a new code
// cannot be added without deciding what an agent should do next.
var wantRecovery = map[kite.ErrorCode]struct {
	kind string
	tool string
}{
	kite.ErrCodeInvalidArg:           {kind: "fix"},
	kite.ErrCodeNotFound:             {kind: "inspect", tool: "snapshot"},
	kite.ErrCodeTimeout:              {kind: "retry"},
	kite.ErrCodeCanceled:             {kind: "fix"},
	kite.ErrCodePageClosed:           {kind: "refresh", tool: "tabs"},
	kite.ErrCodeTargetDestroyed:      {kind: "refresh", tool: "tabs"},
	kite.ErrCodeNavigationFailed:     {kind: "retry"},
	kite.ErrCodeElementNotActionable: {kind: "inspect", tool: "snapshot"},
	kite.ErrCodeStaleRef:             {kind: "refresh", tool: "snapshot"},
	kite.ErrCodePolicyDenied:         {kind: "fix"},
	kite.ErrCodePathRejected:         {kind: "fix"},
	kite.ErrCodeProxyFailed:          {kind: "retry"},
	kite.ErrCodeLeakDetected:         {kind: "inspect", tool: "fingerprint_report"},
	kite.ErrCodeChallengeRequired:    {kind: "inspect", tool: "handoff"},
	kite.ErrCodeHeadfulRequired:      {kind: "fix"},
	kite.ErrCodeSchemaMismatch:       {kind: "fix"},
	kite.ErrCodeRateLimited:          {kind: "wait", tool: "wait"},
	kite.ErrCodeOptionNotFound:       {kind: "inspect"},
	kite.ErrCodeBudgetExceeded:       {kind: "fix"},
	kite.ErrCodeCDPError:             {kind: "refresh", tool: "session"},
	kite.ErrCodeInternal:             {kind: "retry"},
}

type recoveryEnvelope struct {
	NextActions []struct {
		Kind   string         `json:"kind"`
		Tool   string         `json:"tool"`
		Args   map[string]any `json:"args"`
		Reason string         `json:"reason"`
	} `json:"next_actions"`
	DocsURL string `json:"docs_url"`
}

func decodeRecovery(t *testing.T, res ToolResult) recoveryEnvelope {
	t.Helper()
	sc, ok := res.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("StructuredContent = %T, want map[string]any", res.StructuredContent)
	}
	raw, err := json.Marshal(sc)
	if err != nil {
		t.Fatalf("marshal structuredContent: %v", err)
	}
	var env recoveryEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal recovery envelope: %v", err)
	}
	return env
}

func TestRecoveryActionsCoverEveryErrorCode(t *testing.T) {
	// Given
	codes := kite.AllErrorCodes()
	if len(codes) != len(wantRecovery) {
		t.Fatalf("AllErrorCodes() has %d codes but wantRecovery pins %d; decide the recovery action for the new code", len(codes), len(wantRecovery))
	}
	for _, code := range codes {
		t.Run(string(code), func(t *testing.T) {
			// When
			res := toolError(&kite.KiteError{Code: code, Message: "boom"})

			// Then
			env := decodeRecovery(t, res)
			if len(env.NextActions) == 0 {
				t.Fatal("next_actions is empty")
			}
			want := wantRecovery[code]
			first := env.NextActions[0]
			if first.Kind != want.kind {
				t.Fatalf("first action kind = %q, want %q", first.Kind, want.kind)
			}
			if first.Tool != want.tool {
				t.Fatalf("first action tool = %q, want %q", first.Tool, want.tool)
			}
			for i, a := range env.NextActions {
				if a.Kind == "" || a.Reason == "" {
					t.Fatalf("action %d incomplete: %+v", i, a)
				}
			}
			if !strings.HasSuffix(env.DocsURL, "#"+string(code)) {
				t.Fatalf("docs_url = %q, want suffix #%s", env.DocsURL, code)
			}
		})
	}
}

func TestRecoveryActionsForRateLimitedUseRetryAfter(t *testing.T) {
	// Given
	res := toolError(&kite.KiteError{Code: kite.ErrCodeRateLimited, Message: "slow down", RetryAfterMs: 2500})

	// When
	env := decodeRecovery(t, res)

	// Then
	if len(env.NextActions) == 0 || env.NextActions[0].Tool != "wait" {
		t.Fatalf("next_actions = %+v, want a wait action", env.NextActions)
	}
	if got := env.NextActions[0].Args["time"]; got != 2.5 {
		t.Fatalf("wait args[time] = %#v, want 2.5 seconds from retry_after_ms", got)
	}
}

func TestRecoveryActionsDoNotLeakSecrets(t *testing.T) { // Given
	res := toolError(&kite.KiteError{
		Code:    kite.ErrCodeProxyFailed,
		Message: "proxy http://alice:secretpass@127.0.0.1:8080 failed",
	})

	// When
	raw, err := json.Marshal(res.StructuredContent)

	// Then
	if err != nil {
		t.Fatalf("marshal structuredContent: %v", err)
	}
	if strings.Contains(string(raw), "secretpass") {
		t.Fatalf("secret leaked into structuredContent: %s", raw)
	}
}

func TestErrorsDocHasAnchorForEveryErrorCode(t *testing.T) {
	// Given
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "ERRORS.md"))
	if err != nil {
		t.Fatalf("read docs/ERRORS.md: %v", err)
	}

	// Then
	for _, code := range kite.AllErrorCodes() {
		if !strings.Contains(string(doc), "\n## "+string(code)+"\n") {
			t.Errorf("docs/ERRORS.md has no %q section for docs_url anchor", code)
		}
	}
}
