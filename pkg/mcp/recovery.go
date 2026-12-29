package mcp

import (
	"context"
	"errors"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// errorsDocsBase is the stable location of the error-code reference.
const errorsDocsBase = "https://github.com/bizbox-asia/kite/blob/main/docs/ERRORS.md"

// recoveryAction is one machine-readable next step attached to a tool error.
// Kind classes the remedy; Tool is set when an MCP tool can carry it out.
type recoveryAction struct {
	Kind   string         `json:"kind"`
	Tool   string         `json:"tool,omitempty"`
	Args   map[string]any `json:"args,omitempty"`
	Reason string         `json:"reason"`
}

func errorsDocsURL(code kite.ErrorCode) string {
	return errorsDocsBase + "#" + string(code)
}

// recoveryFor maps a classified error to the actions an agent should consider
// next. Every ErrorCode gets at least one action; codes without a concrete
// tool still carry a fix or retry reason so the agent does not have to guess.
func recoveryFor(ke *kite.KiteError) []recoveryAction {
	switch ke.Code {
	case kite.ErrCodeInvalidArg:
		return []recoveryAction{{Kind: "fix", Reason: "Fix the arguments; the tool contract is in docs_url."}}
	case kite.ErrCodeNotFound:
		return []recoveryAction{{Kind: "inspect", Tool: "snapshot", Args: map[string]any{"mode": "interactive"}, Reason: "Inspect what actually exists on the page before retrying."}}
	case kite.ErrCodeTimeout:
		return []recoveryAction{{Kind: "retry", Reason: "Retry with a larger timeout_ms, or wait for the slow step to finish."}}
	case kite.ErrCodeCanceled:
		return []recoveryAction{{Kind: "fix", Reason: "Do not retry: the call was canceled."}}
	case kite.ErrCodePageClosed:
		return []recoveryAction{{Kind: "refresh", Tool: "tabs", Args: map[string]any{"action": "list"}, Reason: "The page is gone; list tabs and switch to or open an active page."}}
	case kite.ErrCodeTargetDestroyed:
		return []recoveryAction{{Kind: "refresh", Tool: "tabs", Args: map[string]any{"action": "list"}, Reason: "The tab or target is gone; list tabs and switch."}}
	case kite.ErrCodeNavigationFailed:
		return []recoveryAction{{Kind: "retry", Reason: "Check the URL and retry; DNS or network failures are often transient."}}
	case kite.ErrCodeElementNotActionable:
		return []recoveryAction{{Kind: "inspect", Tool: "snapshot", Args: map[string]any{"mode": "interactive"}, Reason: "Re-inspect the element, then wait for it to become visible or use force when justified."}}
	case kite.ErrCodeStaleRef:
		return []recoveryAction{{Kind: "refresh", Tool: "snapshot", Args: map[string]any{"mode": "interactive"}, Reason: "Take a fresh snapshot and retry with the new ref."}}
	case kite.ErrCodePolicyDenied:
		return []recoveryAction{{Kind: "fix", Reason: "The operator policy denied this call; do not retry."}}
	case kite.ErrCodePathRejected:
		return []recoveryAction{{Kind: "fix", Reason: "Use a path inside the configured output directory."}}
	case kite.ErrCodeProxyFailed:
		return []recoveryAction{{Kind: "retry", Reason: "Retry once; if it persists, check the proxy configuration."}}
	case kite.ErrCodeLeakDetected:
		return []recoveryAction{{Kind: "inspect", Tool: "fingerprint_report", Reason: "Inspect the fingerprint and WebRTC leak report."}}
	case kite.ErrCodeChallengeRequired:
		return []recoveryAction{{Kind: "inspect", Tool: "handoff", Reason: "Hand off to a human to complete the challenge in the visible browser."}}
	case kite.ErrCodeHeadfulRequired:
		return []recoveryAction{{Kind: "fix", Reason: "Run kite-mcp without --headless so a human can act in the visible browser."}}
	case kite.ErrCodeSchemaMismatch:
		return []recoveryAction{{Kind: "fix", Reason: "Fix the schema or the extracted fields; see the issues list."}}
	case kite.ErrCodeRateLimited:
		waitSeconds := 1.0
		if ke.RetryAfterMs > 0 {
			waitSeconds = float64(ke.RetryAfterMs) / 1000
		}
		return []recoveryAction{{Kind: "wait", Tool: "wait", Args: map[string]any{"time": waitSeconds}, Reason: "Back off before retrying."}}
	case kite.ErrCodeOptionNotFound:
		return []recoveryAction{{Kind: "inspect", Reason: "Inspect the combobox and retry with one of the visible option labels or exact:true."}}
	case kite.ErrCodeBudgetExceeded:
		return []recoveryAction{{Kind: "fix", Reason: "Session budget exceeded; open a new session or raise max_calls/max_bytes_out/max_wall_ms."}}
	case kite.ErrCodeCDPError:
		return []recoveryAction{{Kind: "refresh", Tool: "session", Args: map[string]any{"action": "list"}, Reason: "The CDP session may be unhealthy; inspect sessions and reconnect."}}
	case kite.ErrCodeInternal:
		return []recoveryAction{{Kind: "retry", Reason: "Retry once; if it persists, report with logs and docs_url."}}
	}
	return []recoveryAction{{Kind: "retry", Reason: "Retry once; if it persists, report with logs and docs_url."}}
}

// autoRecoverArg reads the per-call auto_recover flag. It defaults to true so
// a stale ref that came from an SPA re-render recovers once automatically.
func autoRecoverArg(args map[string]any) bool {
	if raw, ok := args["auto_recover"]; ok && raw != nil {
		if b, ok := raw.(bool); ok {
			return b
		}
	}
	return true
}

func isStaleRefErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, kite.ErrStaleRef) || errors.Is(err, kite.ErrUnknownRef) {
		return true
	}
	ke := kite.ClassifyError(err)
	return ke != nil && ke.Code == kite.ErrCodeStaleRef
}

// runWithRefRecovery runs an action with oldRef. On a stale/unknown ref error,
// when autoRecover is enabled, it re-snapshots once via Page.RecoverRef and
// retries with the uniquely re-resolved ref. Any ambiguity or missing target
// fails closed with ErrStaleRef and no retry.
func runWithRefRecovery(
	ctx context.Context,
	p *kite.Page,
	oldRef string,
	autoRecover bool,
	run func(ref string) error,
) (string, *kite.RefRecovery, error) {
	err := run(oldRef)
	if err == nil || !autoRecover || oldRef == "" || !isStaleRefErr(err) {
		return oldRef, nil, err
	}
	recVal, recErr := p.RecoverRef(ctx, oldRef)
	if recErr != nil {
		return oldRef, nil, recErr
	}
	rec := &recVal
	if retryErr := run(rec.NewRef); retryErr != nil {
		return rec.NewRef, rec, retryErr
	}
	return rec.NewRef, rec, nil
}

func refRecoveryMap(rec *kite.RefRecovery) map[string]any {
	return map[string]any{
		"recovered":           true,
		"old_ref":             rec.OldRef,
		"new_ref":             rec.NewRef,
		"snapshot_generation": rec.SnapshotGeneration,
	}
}

func applyRefRecovery(res ToolResult, rec *kite.RefRecovery) ToolResult {
	if rec == nil {
		return res
	}
	res.StructuredContent = refRecoveryMap(rec)
	return res
}
