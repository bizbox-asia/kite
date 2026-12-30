package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func (s *Server) handleEvaluate(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
	script, err := argString(args, "script")
	if err != nil {
		return toolError(err), nil
	}
	var evalArgs []any
	if raw, ok := args["args"]; ok && raw != nil {
		evalArgs, err = decodeArg[[]any](args, "args")
		if err != nil {
			return toolError(fmt.Errorf("evaluate: args: %w", err)), nil
		}
	}
	p, err := s.currentPage(ctx)
	if err != nil {
		return toolError(err), nil
	}
	refArg, _ := args["ref"].(string)
	frameArg, _ := args["frame"].(string)
	var v kite.Value
	switch {
	case frameArg != "" && frameArg != "main":
		if refArg != "" {
			return toolError(fmt.Errorf("evaluate: frame and ref are mutually exclusive")), nil
		}
		v, err = p.EvalInFrame(ctx, frameArg, script, evalArgs...)
	case refArg != "":
		v, err = p.EvalWithRef(ctx, refArg, script, evalArgs...)
	default:
		v, err = p.Eval(ctx, script, evalArgs...)
	}
	if err != nil {
		return toolError(err), nil
	}
	out := v.String()
	if out == "" {
		// Keep the exact shape: "" for an empty string, null for null,
		// undefined when the expression produced no value. An empty text
		// block is rejected as an invalid MCP tool result by clients.
		if raw := v.Raw(); len(raw) > 0 {
			out = string(raw)
		} else {
			out = "undefined"
		}
	}
	res := s.deliverTextOutput(args, fmt.Sprintf("eval/eval-%d.txt", time.Now().UnixNano()), out)
	if !res.IsError && res.StructuredContent == nil {
		res.StructuredContent = map[string]any{"ok": true, "data": out, "value": out}
	}
	return res, nil
}

func (s *Server) handleEvaluateBatch(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
	scripts, err := decodeArg[[]string](args, "scripts")
	if err != nil {
		return toolError(err), nil
	}
	p, err := s.currentPage(ctx)
	if err != nil {
		return toolError(err), nil
	}
	tasks := make([]kite.EvalTask, len(scripts))
	for i, sc := range scripts {
		tasks[i] = kite.EvalTask{Script: sc}
	}
	vals, err := p.EvalBatch(ctx, tasks...)
	if err != nil {
		return toolError(err), nil
	}
	out := make([]any, len(vals))
	for i, r := range vals {
		if !r.OK {
			out[i] = map[string]any{"error": scrubErrorText(r.Error)}
			continue
		}
		if len(r.Value) > 0 {
			var parsed any
			if json.Unmarshal(r.Value, &parsed) == nil {
				out[i] = parsed
				continue
			}
		}
		out[i] = r.Result().String()
	}
	b, mErr := json.Marshal(out)
	if mErr != nil {
		return toolError(mErr), nil
	}
	res := s.deliverTextOutput(args, fmt.Sprintf("eval/batch-%d.json", time.Now().UnixNano()), string(b))
	if !res.IsError && res.StructuredContent == nil {
		res.StructuredContent = map[string]any{"ok": true, "data": out, "results": out}
	}
	return res, nil
}
