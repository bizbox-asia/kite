package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

type stepRetry struct {
	MaxAttempts int      `json:"max_attempts,omitempty"`
	BackoffMs   int      `json:"backoff_ms,omitempty"`
	RetryOn     []string `json:"retry_on,omitempty"`
}

func parseStepRetry(raw any) *stepRetry {
	if raw == nil {
		return nil
	}
	if r, ok := raw.(*stepRetry); ok {
		return r
	}
	if r, ok := raw.(stepRetry); ok {
		return &r
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var r stepRetry
	if err := json.Unmarshal(b, &r); err != nil {
		return nil
	}
	return &r
}

func (r *stepRetry) attempts() int {
	if r == nil {
		return 1
	}
	n := r.MaxAttempts
	if n <= 1 {
		return 1
	}
	if n > 5 {
		n = 5
	}
	return n
}

func (r *stepRetry) backoff() time.Duration {
	if r == nil || r.BackoffMs <= 0 {
		return 0
	}
	ms := r.BackoffMs
	if ms > 10000 {
		ms = 10000
	}
	return time.Duration(ms) * time.Millisecond
}

var defaultRetryCodes = map[string]bool{
	"timeout":                true,
	"element_not_actionable": true,
	"cdp_error":              true,
	"navigation_failed":      true,
	"rate_limited":           true,
}

func (r *stepRetry) retryable(code string) bool {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return false
	}
	if r != nil && len(r.RetryOn) > 0 {
		for _, c := range r.RetryOn {
			if strings.EqualFold(strings.TrimSpace(c), code) {
				return true
			}
		}
		return false
	}
	return defaultRetryCodes[code]
}

func stepResultErrorCode(res ToolResult, rpcErr *rpcError) string {
	if rpcErr != nil {
		if ke := kite.ClassifyError(errors.New(rpcErr.Message)); ke != nil {
			return string(ke.Code)
		}
		return ""
	}
	if sc, ok := res.StructuredContent.(map[string]any); ok {
		if c, _ := sc["code"].(string); c != "" {
			return c
		}
	}
	if res.IsError && len(res.Content) > 0 {
		if ke := kite.ClassifyError(errors.New(res.Content[0].Text)); ke != nil {
			return string(ke.Code)
		}
	}
	return ""
}

func (s *Server) callToolWithStepRetry(ctx context.Context, toolName string, args map[string]any, retry *stepRetry) (ToolResult, *rpcError, int) {
	maxAttempts := retry.attempts()
	var res ToolResult
	var rpcErr *rpcError
	attempt := 0
	for attempt < maxAttempts {
		attempt++
		res, rpcErr = s.callTool(ctx, toolName, args)
		ok := rpcErr == nil && !res.IsError
		if ok || attempt == maxAttempts {
			return res, rpcErr, attempt
		}
		code := stepResultErrorCode(res, rpcErr)
		if !retry.retryable(code) {
			return res, rpcErr, attempt
		}
		if d := retry.backoff(); d > 0 {
			select {
			case <-ctx.Done():
				return res, rpcErr, attempt
			case <-time.After(d):
			}
		}
	}
	return res, rpcErr, attempt
}

type flowCheckpoint struct {
	NextStep  int              `json:"next_step"`
	Completed int              `json:"completed"`
	Steps     []flowStepResult `json:"steps"`
	FinalText string           `json:"final_text,omitempty"`
	FinalData any              `json:"final_data,omitempty"`
}

type flowCheckpointOptions struct {
	Path   string
	Resume bool
}

func (s *Server) parseFlowCheckpoint(args map[string]any) (*flowCheckpointOptions, error) {
	raw, ok := args["checkpoint"]
	if !ok || raw == nil {
		return nil, nil
	}
	cpMap, err := decodeArg[map[string]any](args, "checkpoint")
	if err != nil {
		return nil, fmt.Errorf("run_flow: checkpoint: %w", err)
	}
	path, _ := cpMap["path"].(string)
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("run_flow: checkpoint.path is required")
	}
	abs, err := s.pathPolicy().OutputPath(path)
	if err != nil {
		return nil, err
	}
	resume, _ := cpMap["resume"].(bool)
	return &flowCheckpointOptions{Path: abs, Resume: resume}, nil
}

func loadFlowCheckpoint(opts *flowCheckpointOptions) (*flowCheckpoint, bool) {
	if opts == nil || !opts.Resume || strings.TrimSpace(opts.Path) == "" {
		return nil, false
	}
	data, err := os.ReadFile(opts.Path)
	if err != nil {
		return nil, false
	}
	var cp flowCheckpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return nil, false
	}
	if cp.NextStep < 0 {
		return nil, false
	}
	return &cp, true
}

func saveFlowCheckpoint(opts *flowCheckpointOptions, cp flowCheckpoint) error {
	if opts == nil || strings.TrimSpace(opts.Path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(opts.Path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(opts.Path, data, 0o600)
}
