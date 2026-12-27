package mcp

import (
	"context"
	"errors"

	"github.com/bizbox-asia/kite/pkg/kite"
)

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
