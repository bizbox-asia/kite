package mcp

import (
	"context"
	"fmt"
	"strings"
)

const maxFlowSteps = 20

type flowStepResult struct {
	Index   int    `json:"index"`
	Tool    string `json:"tool"`
	IsError bool   `json:"is_error,omitempty"`
	Text    string `json:"text,omitempty"`
	Data    any    `json:"data,omitempty"`
}

func (s *Server) runFlowTool(ctx context.Context, args map[string]any) ToolResult {
	rawSteps, err := decodeArg[[]map[string]any](args, "steps")
	if err != nil {
		return toolError(fmt.Errorf("run_flow: %w", err))
	}
	if len(rawSteps) == 0 {
		return toolError(fmt.Errorf("run_flow: steps must not be empty"))
	}
	if len(rawSteps) > maxFlowSteps {
		return toolError(fmt.Errorf("run_flow: max %d steps allowed, got %d", maxFlowSteps, len(rawSteps)))
	}
	stopOnError := true
	if v, ok := args["stop_on_error"].(bool); ok {
		stopOnError = v
	}

	results := make([]flowStepResult, 0, len(rawSteps))
	var finalText string
	var finalData any
	completed := 0
	failed := 0

	for i, step := range rawSteps {
		toolName, _ := step["tool"].(string)
		if toolName == "" {
			return toolError(fmt.Errorf("run_flow: step %d missing tool", i))
		}
		if toolName == "run_flow" {
			return toolError(fmt.Errorf("run_flow: nested run_flow at step %d is not allowed", i))
		}
		stepArgs, _ := step["args"].(map[string]any)
		if stepArgs == nil {
			stepArgs = map[string]any{}
		}
		if tool, ok := s.toolByName(toolName); ok {
			if vErr := validateToolArgs(tool, stepArgs); vErr != nil {
				failed++
				finalText = ""
				finalData = nil
				sr := flowStepResult{Index: i, Tool: toolName, IsError: true, Text: scrubErrorText(vErr.Error())}
				results = append(results, sr)
				if stopOnError {
					res := jsonText(map[string]any{"completed": completed, "failed": failed, "failed_step": i, "steps": results})
					res.IsError = true
					return res
				}
				continue
			}
		} else {
			return toolError(fmt.Errorf("run_flow: step %d unknown tool %q", i, toolName))
		}

		res, rpcErr := s.callTool(ctx, toolName, stepArgs)
		var txt string
		if rpcErr != nil {
			failed++
			finalText = ""
			finalData = nil
			txt = rpcErr.Message
			sr := flowStepResult{Index: i, Tool: toolName, IsError: true, Text: txt}
			results = append(results, sr)
			if stopOnError {
				out := jsonText(map[string]any{"completed": completed, "failed": failed, "failed_step": i, "steps": results})
				out.IsError = true
				return out
			}
			continue
		}
		if len(res.Content) > 0 {
			var parts []string
			for _, c := range res.Content {
				if c.Text != "" {
					parts = append(parts, c.Text)
				}
			}
			txt = strings.Join(parts, "\n")
		}
		sr := flowStepResult{
			Index:   i,
			Tool:    toolName,
			IsError: res.IsError,
			Text:    txt,
			Data:    res.StructuredContent,
		}
		results = append(results, sr)
		if res.IsError {
			failed++
			finalText = ""
			finalData = nil
			if stopOnError {
				out := jsonText(map[string]any{"completed": completed, "failed": failed, "failed_step": i, "steps": results})
				out.IsError = true
				return out
			}
			continue
		}
		completed++
		finalText = txt
		finalData = res.StructuredContent
	}

	payload := map[string]any{
		"completed": completed,
		"failed":    failed,
		"steps":     results,
	}
	if finalData != nil {
		payload["result"] = finalData
	} else if finalText != "" {
		payload["result"] = finalText
	}
	out := jsonText(payload)
	if failed > 0 {
		out.IsError = true
	}
	return out
}
