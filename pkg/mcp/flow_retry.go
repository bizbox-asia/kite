package mcp

import (
	"bytes"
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
	Max         int      `json:"max,omitempty"`
	BackoffMs   int      `json:"backoff_ms,omitempty"`
	RetryOn     []string `json:"retry_on,omitempty"`
	OnCodes     []string `json:"on_codes,omitempty"`
}

func parseStepRetry(raw any) *stepRetry {
	r, err := decodeStepRetry(raw, false)
	if err != nil {
		return nil
	}
	return r
}

func decodeStepRetry(raw any, strict bool) (*stepRetry, error) {
	if raw == nil {
		return nil, nil
	}
	if r, ok := raw.(*stepRetry); ok {
		return r, nil
	}
	if r, ok := raw.(stepRetry); ok {
		return &r, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if strict {
		dec.DisallowUnknownFields()
	}
	var r stepRetry
	if err := dec.Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

func validateStepRetry(raw any) error {
	if raw == nil {
		return nil
	}
	r, err := decodeStepRetry(raw, true)
	if err != nil {
		return err
	}
	if r == nil {
		return nil
	}
	if _, ok := raw.(*stepRetry); ok {
		return validateStepRetryValues(r.MaxAttempts, r.Max, r.BackoffMs)
	}
	if _, ok := raw.(stepRetry); ok {
		return validateStepRetryValues(r.MaxAttempts, r.Max, r.BackoffMs)
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(b, &obj); err != nil || obj == nil {
		return fmt.Errorf("must be an object")
	}
	inRange := func(key string, min, max int) error {
		rawVal, ok := obj[key]
		if !ok || string(rawVal) == "null" {
			return nil
		}
		var n int
		if err := json.Unmarshal(rawVal, &n); err != nil {
			return fmt.Errorf("%s must be an integer", key)
		}
		if n < min || n > max {
			return fmt.Errorf("%s must be between %d and %d", key, min, max)
		}
		return nil
	}
	if err := inRange("max", 1, 5); err != nil {
		return err
	}
	if err := inRange("max_attempts", 1, 5); err != nil {
		return err
	}
	if err := inRange("backoff_ms", 0, 10000); err != nil {
		return err
	}
	for _, key := range []string{"on_codes", "retry_on"} {
		rawVal, ok := obj[key]
		if !ok || string(rawVal) == "null" {
			continue
		}
		var codes []string
		if err := json.Unmarshal(rawVal, &codes); err != nil {
			return fmt.Errorf("%s must be an array of strings", key)
		}
	}
	return nil
}

func validateStepRetryValues(maxAttempts, max, backoffMs int) error {
	if maxAttempts < 0 || maxAttempts > 5 {
		return fmt.Errorf("max_attempts must be between 1 and 5")
	}
	if max < 0 || max > 5 {
		return fmt.Errorf("max must be between 1 and 5")
	}
	if backoffMs < 0 || backoffMs > 10000 {
		return fmt.Errorf("backoff_ms must be between 0 and 10000")
	}
	return nil
}

func (r *stepRetry) attempts() int {
	if r == nil {
		return 1
	}
	n := r.MaxAttempts
	if r.Max > 0 {
		n = r.Max
	}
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
	if r != nil && (r.RetryOn != nil || r.OnCodes != nil) {
		for _, c := range append(append([]string{}, r.RetryOn...), r.OnCodes...) {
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

func parseOnErrorSteps(raw any) ([]map[string]any, error) {
	if raw == nil {
		return nil, nil
	}
	switch v := raw.(type) {
	case []map[string]any:
		out := make([]map[string]any, len(v))
		copy(out, v)
		return out, nil
	case map[string]any:
		return []map[string]any{v}, nil
	case []any:
		out := make([]map[string]any, 0, len(v))
		for i, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("on_error step %d must be an object", i)
			}
			out = append(out, m)
		}
		return out, nil
	default:
		b, err := json.Marshal(raw)
		if err == nil {
			var arr []map[string]any
			if json.Unmarshal(b, &arr) == nil {
				return arr, nil
			}
			var one map[string]any
			if json.Unmarshal(b, &one) == nil && one != nil {
				return []map[string]any{one}, nil
			}
		}
		return nil, fmt.Errorf("on_error must be an array of step objects or a single step object")
	}
}

func validateOnErrorStep(s *Server, fb map[string]any, current, total int) error {
	toolName, _ := fb["tool"].(string)
	if toolName == "" {
		return fmt.Errorf("missing tool")
	}
	toolName = canonicalToolName(toolName)
	if toolName == "run_flow" {
		return fmt.Errorf("nested run_flow is not allowed")
	}
	if _, ok := s.toolByName(toolName); !ok {
		return fmt.Errorf("unknown tool %q", toolName)
	}
	if args, _ := fb["args"].(map[string]any); args != nil {
		if err := validateTemplateValue(args, current, total, false); err != nil {
			return err
		}
	}
	if _, err := parseStepReadDwell(fb); err != nil {
		return fmt.Errorf("read_dwell: %w", err)
	}
	if err := validateStepRetry(fb["retry"]); err != nil {
		return fmt.Errorf("retry: %w", err)
	}
	if fb["on_error"] != nil {
		return fmt.Errorf("nested on_error is not allowed")
	}
	return nil
}

func parseAndValidateOnErrorSteps(s *Server, step map[string]any, current, total int) ([]map[string]any, error) {
	raw, ok := step["on_error"]
	if !ok || raw == nil {
		return nil, nil
	}
	steps, err := parseOnErrorSteps(raw)
	if err != nil {
		return nil, err
	}
	for j, fb := range steps {
		if err := validateOnErrorStep(s, fb, current, total); err != nil {
			return nil, fmt.Errorf("on_error[%d]: %w", j, err)
		}
	}
	return steps, nil
}

func (s *Server) runFlowOnError(ctx context.Context, fallbackSteps []map[string]any, states []flowStepState, index, total int) ([]flowStepResult, flowStepState, bool, string) {
	results := make([]flowStepResult, 0, len(fallbackSteps))
	var state flowStepState
	for _, fb := range fallbackSteps {
		toolName, _ := fb["tool"].(string)
		toolName = canonicalToolName(toolName)
		stepArgs, _ := fb["args"].(map[string]any)
		if stepArgs == nil {
			stepArgs = map[string]any{}
		} else {
			interpolated, err := interpolateFlowValue(stepArgs, states, index, total, false)
			if err != nil {
				sr := flowStepResult{Index: index, Tool: toolName, IsError: true, Text: err.Error(), Fallback: true}
				results = append(results, sr)
				return results, flowStepState{Text: sr.Text}, false, sr.Text
			}
			stepArgs, _ = interpolated.(map[string]any)
		}
		if tool, ok := s.toolByName(toolName); ok {
			if err := validateToolArgs(tool, stepArgs); err != nil {
				sr := flowStepResult{Index: index, Tool: toolName, IsError: true, Text: scrubErrorText(err.Error()), Fallback: true}
				results = append(results, sr)
				return results, flowStepState{Text: sr.Text}, false, sr.Text
			}
		} else {
			errText := fmt.Sprintf("unknown tool %q", toolName)
			sr := flowStepResult{Index: index, Tool: toolName, IsError: true, Text: errText, Fallback: true}
			results = append(results, sr)
			return results, flowStepState{Text: sr.Text}, false, sr.Text
		}
		retryCfg := parseStepRetry(fb["retry"])
		res, rpcErr, attempts := s.callToolWithStepRetry(ctx, toolName, stepArgs, retryCfg)
		var txt string
		if rpcErr != nil {
			txt = rpcErr.Message
		} else if len(res.Content) > 0 {
			parts := make([]string, 0, len(res.Content))
			for _, c := range res.Content {
				if c.Text != "" {
					parts = append(parts, c.Text)
				}
			}
			txt = strings.Join(parts, "\n")
		}
		sr := flowStepResult{
			Index:    index,
			Tool:     toolName,
			IsError:  rpcErr != nil || res.IsError,
			Text:     txt,
			Data:     res.StructuredContent,
			Fallback: true,
		}
		if retryCfg != nil || attempts > 1 {
			sr.Attempts = attempts
		}
		results = append(results, sr)
		if sr.IsError {
			return results, flowStepState{Text: txt}, false, txt
		}
		state = flowStepState{Text: txt, Data: normalizeFlowData(res.StructuredContent)}
		states[index] = state
	}
	return results, state, true, ""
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
