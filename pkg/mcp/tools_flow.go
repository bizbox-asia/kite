package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const maxFlowSteps = 20

type flowStepResult struct {
	Index       int     `json:"index"`
	Tool        string  `json:"tool"`
	IsError     bool    `json:"is_error,omitempty"`
	Text        string  `json:"text,omitempty"`
	Data        any     `json:"data,omitempty"`
	Attempts    int     `json:"attempts,omitempty"`
	PauseMs     float64 `json:"pause_ms,omitempty"`
	DriftEvents int     `json:"drift_events,omitempty"`
	Fallback    bool    `json:"fallback,omitempty"`
	Branch      string  `json:"branch,omitempty"`
	Skipped     bool    `json:"skipped,omitempty"`
}

func (s *Server) runFlowTool(ctx context.Context, args map[string]any) ToolResult {
	if dry, _ := args["dry_run"].(bool); dry {
		return s.runFlowDryRun(args)
	}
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
	var outputs map[string]any
	if rawOutputs, ok := args["outputs"]; ok && rawOutputs != nil {
		var oErr error
		outputs, oErr = decodeArg[map[string]any](args, "outputs")
		if oErr != nil {
			return toolError(flowInvalidArg("run_flow: outputs: %v", oErr))
		}
	}

	// Validate step names and all template references before executing any
	// step so a static reference error has no side effects.
	fallbacks := make([][]map[string]any, len(rawSteps))
	branches := make([]*flowBranch, len(rawSteps))
	for i, step := range rawSteps {
		if rawIf, hasIf := step["if"]; hasIf && rawIf != nil {
			branch, bErr := parseFlowBranch(s, step, i, len(rawSteps), false)
			if bErr != nil {
				return toolError(fmt.Errorf("run_flow: step %d %w", i, bErr))
			}
			branches[i] = branch
			continue
		}
		toolName, _ := step["tool"].(string)
		if toolName == "" {
			return toolError(fmt.Errorf("run_flow: step %d missing tool", i))
		}
		toolName = canonicalToolName(toolName)
		if toolName == "run_flow" {
			return toolError(fmt.Errorf("run_flow: nested run_flow at step %d is not allowed", i))
		}
		if _, ok := s.toolByName(toolName); !ok {
			return toolError(fmt.Errorf("run_flow: step %d unknown tool %q", i, toolName))
		}
		if stepArgs, _ := step["args"].(map[string]any); stepArgs != nil {
			if tplErr := validateTemplateValue(stepArgs, i, len(rawSteps), false); tplErr != nil {
				return toolError(tplErr)
			}
		}
		if _, dErr := parseStepReadDwell(step); dErr != nil {
			return toolError(fmt.Errorf("run_flow: step %d read_dwell: %w", i, dErr))
		}
		if rErr := validateStepRetry(step["retry"]); rErr != nil {
			return toolError(fmt.Errorf("run_flow: step %d retry: %w", i, rErr))
		}
		fbSteps, fbErr := parseAndValidateOnErrorSteps(s, step, i, len(rawSteps))
		if fbErr != nil {
			return toolError(fmt.Errorf("run_flow: step %d %w", i, fbErr))
		}
		fallbacks[i] = fbSteps
	}
	if outputs != nil {
		if tplErr := validateTemplateValue(outputs, len(rawSteps), len(rawSteps), true); tplErr != nil {
			return toolError(tplErr)
		}
	}
	cpOpts, cpErr := s.parseFlowCheckpoint(args)
	if cpErr != nil {
		return toolError(cpErr)
	}
	resumedFrom := 0
	var loaded *flowCheckpoint
	if loaded, _ = loadFlowCheckpoint(cpOpts); loaded != nil {
		resumedFrom = loaded.NextStep
		if resumedFrom > len(rawSteps) {
			resumedFrom = len(rawSteps)
		}
	}

	results := make([]flowStepResult, 0, len(rawSteps))
	states := make([]flowStepState, len(rawSteps))
	var finalText string
	var finalData any
	completed := 0
	failed := 0
	if loaded != nil {
		for _, sr := range loaded.Steps {
			if sr.Index < 0 || sr.Index >= len(rawSteps) {
				continue
			}
			results = append(results, sr)
			states[sr.Index] = flowStepState{Text: sr.Text, Data: normalizeFlowData(sr.Data)}
		}
		completed = loaded.Completed
		finalText = loaded.FinalText
		finalData = loaded.FinalData
	}
	saveCheckpoint := func(next int) {
		if cpOpts == nil {
			return
		}
		cp := flowCheckpoint{
			NextStep:  next,
			Completed: completed,
			Steps:     results,
			FinalText: finalText,
			FinalData: finalData,
		}
		if err := saveFlowCheckpoint(cpOpts, cp); err != nil {
			s.logStderr("run_flow checkpoint: %v", err)
		}
	}
	tryFallback := func(i int) (bool, string) {
		if len(fallbacks[i]) == 0 {
			return false, ""
		}
		fbResults, fbState, ok, errText := s.runFlowOnError(ctx, fallbacks[i], states, i, len(rawSteps))
		results = append(results, fbResults...)
		if ok {
			states[i] = fbState
			completed++
			finalText = fbState.Text
			finalData = fbState.Data
			saveCheckpoint(i + 1)
			return true, ""
		}
		return false, errText
	}

	for i, step := range rawSteps {
		if i < resumedFrom {
			continue
		}
		if branches[i] != nil {
			branch := branches[i]
			matched, pErr := s.evalFlowPredicate(ctx, branch.Predicate, states, i, len(rawSteps))
			if pErr != nil {
				return toolError(fmt.Errorf("run_flow: step %d if: %w", i, pErr))
			}
			branchName := "else"
			chosen := branch.Else
			if matched {
				branchName = "then"
				chosen = branch.Then
			}
			if len(chosen) == 0 {
				sr := flowStepResult{Index: i, Tool: "if", Text: "branch skipped: condition false", Branch: "none", Skipped: true}
				results = append(results, sr)
				states[i] = flowStepState{Text: sr.Text}
				completed++
				saveCheckpoint(i + 1)
				continue
			}
			bResults, bState, ok, errText := s.runFlowBranchSteps(ctx, chosen, states, i, len(rawSteps), branchName)
			results = append(results, bResults...)
			if !ok {
				states[i] = flowStepState{Text: errText}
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
			states[i] = bState
			completed++
			finalText = bState.Text
			finalData = bState.Data
			saveCheckpoint(i + 1)
			continue
		}
		toolName, _ := step["tool"].(string)
		if toolName == "" {
			return toolError(fmt.Errorf("run_flow: step %d missing tool", i))
		}
		toolName = canonicalToolName(toolName)
		if toolName == "run_flow" {
			return toolError(fmt.Errorf("run_flow: nested run_flow at step %d is not allowed", i))
		}
		stepArgs, _ := step["args"].(map[string]any)
		if stepArgs == nil {
			stepArgs = map[string]any{}
		} else {
			var iErr error
			interpolated, iErr := interpolateFlowValue(stepArgs, states, i, len(rawSteps), false)
			if iErr != nil {
				return toolError(iErr)
			}
			stepArgs, _ = interpolated.(map[string]any)
		}
		if tool, ok := s.toolByName(toolName); ok {
			if vErr := validateToolArgs(tool, stepArgs); vErr != nil {
				sr := flowStepResult{Index: i, Tool: toolName, IsError: true, Text: scrubErrorText(vErr.Error())}
				results = append(results, sr)
				states[i] = flowStepState{Text: sr.Text}
				if recovered, _ := tryFallback(i); recovered {
					continue
				}
				failed++
				finalText = ""
				finalData = nil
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

		stepRetryCfg := parseStepRetry(step["retry"])
		res, rpcErr, attempts := s.callToolWithStepRetry(ctx, toolName, stepArgs, stepRetryCfg)
		var txt string
		if rpcErr != nil {
			finalText = ""
			finalData = nil
			txt = rpcErr.Message
			sr := flowStepResult{Index: i, Tool: toolName, IsError: true, Text: txt}
			if stepRetryCfg != nil || attempts > 1 {
				sr.Attempts = attempts
			}
			results = append(results, sr)
			states[i] = flowStepState{Text: txt}
			if recovered, _ := tryFallback(i); recovered {
				continue
			}
			failed++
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
		if stepRetryCfg != nil || attempts > 1 {
			sr.Attempts = attempts
		}
		if !res.IsError {
			if dwell, dErr := parseStepReadDwell(step); dErr != nil {
				return toolError(fmt.Errorf("run_flow: step %d read_dwell: %w", i, dErr))
			} else if dwell != nil {
				p, pErr := s.currentPage(ctx)
				if pErr != nil {
					return toolError(pErr)
				}
				pres, pErr := p.HumanPause(ctx, *dwell)
				if pErr != nil {
					return toolError(pErr)
				}
				sr.PauseMs = pres.DurationMs
				sr.DriftEvents = pres.DriftEvents
			}
		}
		results = append(results, sr)
		states[i] = flowStepState{Text: txt, Data: normalizeFlowData(res.StructuredContent)}
		if res.IsError {
			finalText = ""
			finalData = nil
			if recovered, _ := tryFallback(i); recovered {
				continue
			}
			failed++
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
		saveCheckpoint(i + 1)
	}

	payload := map[string]any{
		"completed": completed,
		"failed":    failed,
		"steps":     results,
	}
	if resumedFrom > 0 {
		payload["resumed_from"] = resumedFrom
	}
	if finalData != nil {
		payload["result"] = finalData
	} else if finalText != "" {
		payload["result"] = finalText
	}
	if len(outputs) > 0 {
		resolved := make(map[string]any, len(outputs))
		for name, template := range outputs {
			val, oErr := interpolateFlowValue(template, states, len(rawSteps), len(rawSteps), true)
			if oErr != nil {
				return toolError(oErr)
			}
			resolved[name] = val
		}
		payload["outputs"] = resolved
	}
	saveCheckpoint(len(rawSteps))
	if saveTo := stringArg(args, "save_to"); saveTo != "" {
		b, mErr := json.Marshal(payload)
		if mErr != nil {
			return toolError(fmt.Errorf("run_flow: %w", mErr))
		}
		path, wErr := s.pathPolicy().WriteFile(saveTo, b)
		if wErr != nil {
			return toolError(wErr)
		}
		s.cacheArtifact(saveTo, b)
		res := toolText(fmt.Sprintf("Saved to %s (%d bytes)", path, len(b)))
		res.StructuredContent = map[string]any{
			"ok":       failed == 0,
			"data":     "",
			"saved_to": path,
			"bytes":    len(b),
		}
		if failed > 0 {
			res.IsError = true
		}
		return res
	}
	out := jsonText(payload)
	if failed > 0 {
		out.IsError = true
	}
	return out
}
