package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type flowPredicate struct {
	Source string
	Op     string
	Value  any
	Values []any
	Exists bool
}

type flowBranch struct {
	Predicate *flowPredicate
	Then      []map[string]any
	Else      []map[string]any
}

var flowPredicateKeys = map[string]bool{
	"source": true, "field": true, "ref": true, "from": true, "path": true,
	"value_from": true, "on": true, "key": true,
	"op": true, "operator": true, "check": true,
	"value": true, "values": true, "expected": true, "match": true,
	"equals": true, "eq": true, "contains": true, "exists": true,
	"state_in": true, "stateIn": true, "in": true,
	"not_equals": true, "neq": true,
}

func predicateOperand(obj map[string]any, keys ...string) (any, bool) {
	for _, key := range keys {
		if v, ok := obj[key]; ok {
			return v, true
		}
	}
	return nil, false
}

func predicateString(obj map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := obj[key].(string); ok {
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func normalizeFlowPredicateOp(op string) string {
	op = strings.ToLower(strings.TrimSpace(op))
	switch op {
	case "eq", "==", "equal":
		return "equals"
	case "neq", "!=", "not_equal":
		return "not_equals"
	case "in", "statein":
		return "state_in"
	default:
		return op
	}
}

func toAnySlice(v any) ([]any, error) {
	switch t := v.(type) {
	case []any:
		return t, nil
	case []string:
		out := make([]any, len(t))
		for i, s := range t {
			out[i] = s
		}
		return out, nil
	case string:
		return []any{t}, nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		var out []any
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, fmt.Errorf("must be an array or string")
		}
		return out, nil
	}
}

func parseFlowPredicate(raw any) (*flowPredicate, error) {
	if raw == nil {
		return nil, fmt.Errorf("condition: if is required")
	}
	var obj map[string]any
	switch v := raw.(type) {
	case map[string]any:
		obj = v
	case string:
		if err := json.Unmarshal([]byte(v), &obj); err != nil {
			return nil, fmt.Errorf("condition: must be an object")
		}
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("condition: must be an object")
		}
		if err := json.Unmarshal(b, &obj); err != nil || obj == nil {
			return nil, fmt.Errorf("condition: must be an object")
		}
	}
	if obj == nil {
		return nil, fmt.Errorf("condition: must be an object")
	}
	for key := range obj {
		if !flowPredicateKeys[key] {
			return nil, fmt.Errorf("condition: unsupported field %q", key)
		}
	}
	source := predicateString(obj, "source", "field", "ref", "from", "path", "value_from", "on", "key")
	if source == "" {
		return nil, fmt.Errorf("condition: source is required")
	}
	pred := &flowPredicate{Source: source}
	explicit := predicateString(obj, "op", "operator", "check")
	if explicit != "" {
		op := normalizeFlowPredicateOp(explicit)
		pred.Op = op
		switch op {
		case "equals", "not_equals", "contains":
			val, ok := predicateOperand(obj, "value", "expected", "match", op)
			if !ok {
				return nil, fmt.Errorf("condition: operator %q requires a value", explicit)
			}
			pred.Value = val
		case "exists":
			if val, ok := predicateOperand(obj, "value", "exists"); ok {
				b, isBool := val.(bool)
				if !isBool {
					return nil, fmt.Errorf("condition: exists operator requires a boolean")
				}
				pred.Exists = b
			} else {
				pred.Exists = true
			}
		case "state_in":
			val, ok := predicateOperand(obj, "value", "values", "state_in", "stateIn", "in", "expected")
			if !ok {
				return nil, fmt.Errorf("condition: operator %q requires a value list", explicit)
			}
			vals, err := toAnySlice(val)
			if err != nil {
				return nil, fmt.Errorf("condition: state_in %v", err)
			}
			pred.Values = vals
		default:
			return nil, fmt.Errorf("condition: unsupported operator %q", explicit)
		}
		return pred, nil
	}
	// Direct operator keys such as {source: "...", equals: "ok"}.
	if val, ok := obj["equals"]; ok {
		pred.Op, pred.Value = "equals", val
	} else if val, ok := obj["eq"]; ok {
		pred.Op, pred.Value = "equals", val
	} else if val, ok := obj["not_equals"]; ok {
		pred.Op, pred.Value = "not_equals", val
	} else if val, ok := obj["neq"]; ok {
		pred.Op, pred.Value = "not_equals", val
	} else if val, ok := obj["contains"]; ok {
		pred.Op, pred.Value = "contains", val
	} else if val, ok := obj["exists"]; ok {
		if val == nil {
			pred.Exists = true
		} else if b, isBool := val.(bool); isBool {
			pred.Exists = b
		} else {
			return nil, fmt.Errorf("condition: exists must be a boolean")
		}
		pred.Op = "exists"
	} else if val, ok := obj["state_in"]; ok {
		vals, err := toAnySlice(val)
		if err != nil {
			return nil, fmt.Errorf("condition: state_in %v", err)
		}
		pred.Op, pred.Values = "state_in", vals
	} else if val, ok := obj["stateIn"]; ok {
		vals, err := toAnySlice(val)
		if err != nil {
			return nil, fmt.Errorf("condition: state_in %v", err)
		}
		pred.Op, pred.Values = "state_in", vals
	} else if val, ok := obj["in"]; ok {
		vals, err := toAnySlice(val)
		if err != nil {
			return nil, fmt.Errorf("condition: state_in %v", err)
		}
		pred.Op, pred.Values = "state_in", vals
	}
	if pred.Op == "" {
		return nil, fmt.Errorf("condition: operator is required (equals, contains, exists, state_in)")
	}
	return pred, nil
}

func validateFlowConditionSource(source string, current, total int) error {
	src := strings.TrimSpace(source)
	lower := strings.ToLower(src)
	switch lower {
	case "url", "current_url", "current.url", "page_url", "location", "href",
		"diagnose", "diagnose.state", "diagnose_state", "page.state",
		"diagnose.confidence", "diagnose.evidence",
		"page.url", "page.diagnose", "page.diagnose.state":
		return nil
	}
	if strings.HasPrefix(lower, "url.") || strings.HasPrefix(lower, "current.url.") || strings.HasPrefix(lower, "page.url.") ||
		strings.HasPrefix(lower, "diagnose.") || strings.HasPrefix(lower, "page.diagnose.") {
		suffix := src
		for _, prefix := range []string{"current.url.", "page.url.", "url.", "page.diagnose.", "diagnose."} {
			if strings.HasPrefix(lower, prefix) {
				suffix = src[len(prefix):]
				break
			}
		}
		if suffix == "" {
			return fmt.Errorf("condition: invalid source %q", source)
		}
		if _, err := parseJSONPath(suffix); err != nil {
			return fmt.Errorf("condition: invalid source path %q", source)
		}
		return nil
	}
	if !strings.HasPrefix(src, "steps.") {
		return fmt.Errorf("condition: unsupported source %q", source)
	}
	rest := strings.TrimPrefix(src, "steps.")
	stepPart, pathPart := rest, ""
	if idx := strings.IndexAny(rest, ".["); idx >= 0 {
		stepPart = rest[:idx]
		pathPart = strings.TrimPrefix(rest[idx:], ".")
	}
	if stepPart == "last" {
		if current <= 0 {
			return flowInvalidArg("run_flow: condition source %q has no previous step", source)
		}
	} else {
		idx, err := strconv.Atoi(stepPart)
		if err != nil || idx < 0 {
			return flowInvalidArg("run_flow: condition source %q has an invalid step reference", source)
		}
		if idx >= current {
			return flowInvalidArg("run_flow: condition source %q must point to an earlier step (current step %d)", source, current)
		}
		_ = total
	}
	if pathPart != "" {
		if _, err := parseJSONPath(pathPart); err != nil {
			return fmt.Errorf("condition: invalid source path %q", source)
		}
	}
	return nil
}

func resolveFlowConditionStepSource(src string, states []flowStepState, current int) (any, bool) {
	rest := strings.TrimPrefix(src, "steps.")
	stepPart, pathPart := rest, ""
	if idx := strings.IndexAny(rest, ".["); idx >= 0 {
		stepPart = rest[:idx]
		pathPart = strings.TrimPrefix(rest[idx:], ".")
	}
	idx := -1
	if stepPart == "last" {
		idx = current - 1
	} else {
		n, err := strconv.Atoi(stepPart)
		if err != nil {
			return nil, false
		}
		idx = n
	}
	if idx < 0 || idx >= current || idx >= len(states) {
		return nil, false
	}
	state := states[idx]
	if pathPart == "" {
		if state.Data != nil {
			return state.Data, true
		}
		return state.Text, true
	}
	if pathPart == "text" {
		return state.Text, true
	}
	segs, err := parseJSONPath(pathPart)
	if err != nil {
		return nil, false
	}
	return resolveJSONPath(state.Data, segs)
}

func currentFlowURL(ctx context.Context, s *Server) (string, error) {
	p, err := s.currentPage(ctx)
	if err != nil {
		return "", err
	}
	v, err := p.Eval(ctx, "String(location.href)")
	if err != nil {
		return "", err
	}
	return v.String(), nil
}

func resolveURLSource(rawURL, suffix string) (any, bool) {
	if strings.TrimSpace(suffix) == "" {
		return rawURL, true
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, false
	}
	search := ""
	if u.RawQuery != "" {
		search = "?" + u.RawQuery
	}
	origin := u.Scheme + "://" + u.Host
	fields := map[string]any{
		"url":      rawURL,
		"href":     rawURL,
		"scheme":   u.Scheme,
		"host":     u.Host,
		"hostname": u.Hostname(),
		"port":     u.Port(),
		"path":     u.Path,
		"pathname": u.Path,
		"query":    u.RawQuery,
		"search":   search,
		"origin":   origin,
	}
	segs, err := parseJSONPath(suffix)
	if err != nil {
		return nil, false
	}
	return resolveJSONPath(fields, segs)
}

func (s *Server) resolveFlowPredicateSource(ctx context.Context, source string, states []flowStepState, current, total int) (any, bool, error) {
	src := strings.TrimSpace(source)
	lower := strings.ToLower(src)
	isURL := lower == "url" || lower == "current_url" || lower == "current.url" || lower == "page_url" ||
		lower == "location" || lower == "href" || strings.HasPrefix(lower, "url.") ||
		strings.HasPrefix(lower, "current.url.") || strings.HasPrefix(lower, "page.url")
	if isURL {
		rawURL, err := currentFlowURL(ctx, s)
		if err != nil {
			return nil, false, err
		}
		suffix := ""
		for _, prefix := range []string{"current.url.", "page.url.", "url."} {
			if strings.HasPrefix(lower, prefix) {
				suffix = src[len(prefix):]
				break
			}
		}
		val, ok := resolveURLSource(rawURL, suffix)
		return val, ok, nil
	}
	isDiagnose := lower == "diagnose" || lower == "diagnose.state" || lower == "diagnose_state" ||
		lower == "page.state" || lower == "diagnose.confidence" || lower == "diagnose.evidence" ||
		lower == "page.diagnose" || lower == "page.diagnose.state" ||
		strings.HasPrefix(lower, "diagnose.") || strings.HasPrefix(lower, "page.diagnose.")
	if isDiagnose {
		p, err := s.currentPage(ctx)
		if err != nil {
			return nil, false, err
		}
		d, err := p.Diagnose(ctx)
		if err != nil {
			return nil, false, err
		}
		evidence := make([]any, len(d.Evidence))
		for i, e := range d.Evidence {
			evidence[i] = e
		}
		fields := map[string]any{
			"state":      string(d.State),
			"confidence": d.Confidence,
			"evidence":   evidence,
		}
		switch lower {
		case "diagnose", "diagnose.state", "diagnose_state", "page.state", "page.diagnose", "page.diagnose.state":
			return fields["state"], true, nil
		case "diagnose.confidence", "page.diagnose.confidence":
			return fields["confidence"], true, nil
		case "diagnose.evidence", "page.diagnose.evidence":
			return fields["evidence"], true, nil
		}
		suffix := src
		for _, prefix := range []string{"page.diagnose.", "diagnose."} {
			if strings.HasPrefix(lower, prefix) {
				suffix = src[len(prefix):]
				break
			}
		}
		segs, err := parseJSONPath(suffix)
		if err != nil {
			return nil, false, fmt.Errorf("condition: invalid source path %q", source)
		}
		val, ok := resolveJSONPath(fields, segs)
		return val, ok, nil
	}
	if strings.HasPrefix(src, "steps.") {
		val, ok := resolveFlowConditionStepSource(src, states, current)
		return val, ok, nil
	}
	return nil, false, fmt.Errorf("condition: unsupported source %q", source)
}

func flowStringValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	if b, ok := v.(bool); ok {
		return strconv.FormatBool(b)
	}
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func flowValuesEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	as, aok := a.(string)
	bs, bok := b.(string)
	if aok && bok {
		return as == bs
	}
	return flowStringValue(a) == flowStringValue(b)
}

func flowValueExists(ok bool, val any) bool {
	if !ok || val == nil {
		return false
	}
	switch t := val.(type) {
	case string:
		return t != ""
	case []any:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	default:
		return true
	}
}

func flowValueContains(val, want any) bool {
	if want == nil {
		return false
	}
	ws := flowStringValue(want)
	switch t := val.(type) {
	case string:
		return strings.Contains(t, ws)
	case []any:
		for _, elem := range t {
			if flowValuesEqual(elem, want) {
				return true
			}
			if es, ok := elem.(string); ok && strings.Contains(es, ws) {
				return true
			}
		}
		return false
	case map[string]any:
		return strings.Contains(flowStringValue(t), ws)
	default:
		return strings.Contains(flowStringValue(val), ws)
	}
}

func (s *Server) evalFlowPredicate(ctx context.Context, pred *flowPredicate, states []flowStepState, current, total int) (bool, error) {
	if pred == nil {
		return false, fmt.Errorf("condition: missing predicate")
	}
	val, ok, err := s.resolveFlowPredicateSource(ctx, pred.Source, states, current, total)
	if err != nil {
		return false, err
	}
	switch pred.Op {
	case "equals":
		return ok && flowValuesEqual(val, pred.Value), nil
	case "not_equals":
		return !ok || !flowValuesEqual(val, pred.Value), nil
	case "contains":
		return ok && flowValueContains(val, pred.Value), nil
	case "exists":
		exists := flowValueExists(ok, val)
		if pred.Exists {
			return exists, nil
		}
		return !exists, nil
	case "state_in":
		if !ok {
			return false, nil
		}
		for _, want := range pred.Values {
			if flowValuesEqual(val, want) {
				return true, nil
			}
			if vs, ok := val.(string); ok {
				if ws, ok := want.(string); ok && strings.Contains(vs, ws) {
					return true, nil
				}
			}
		}
		return false, nil
	default:
		return false, fmt.Errorf("condition: unsupported operator %q", pred.Op)
	}
}

func parseBranchStepList(raw any, name string) ([]map[string]any, error) {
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
				return nil, fmt.Errorf("%s[%d] must be a step object", name, i)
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
		return nil, fmt.Errorf("%s must be an array of step objects or a single step object", name)
	}
}

func validateFlowBranchInnerStep(s *Server, step map[string]any, refCurrent, total int, checkArgs bool) error {
	if step == nil {
		return fmt.Errorf("step must be an object")
	}
	if step["if"] != nil {
		return fmt.Errorf("nested if branches are not supported")
	}
	if step["on_error"] != nil {
		return fmt.Errorf("on_error is not supported inside branch steps")
	}
	toolName, _ := step["tool"].(string)
	if toolName == "" {
		return fmt.Errorf("missing tool")
	}
	toolName = canonicalToolName(toolName)
	if toolName == "run_flow" {
		return fmt.Errorf("nested run_flow is not allowed")
	}
	tl, ok := s.toolByName(toolName)
	if !ok {
		return fmt.Errorf("unknown tool %q", toolName)
	}
	if args, _ := step["args"].(map[string]any); args != nil {
		if err := validateTemplateValue(args, refCurrent, total, false); err != nil {
			return err
		}
		if checkArgs {
			if err := validateToolArgs(tl, args); err != nil {
				return err
			}
		}
	}
	if _, err := parseStepReadDwell(step); err != nil {
		return fmt.Errorf("read_dwell: %w", err)
	}
	if err := validateStepRetry(step["retry"]); err != nil {
		return fmt.Errorf("retry: %w", err)
	}
	return nil
}

func (s *Server) dryRunFlowBranch(step map[string]any, i, total int, p *dryRunPreview) bool {
	validated := true
	rawIf, hasIf := step["if"]
	if !hasIf || rawIf == nil {
		p.addError(i, "if", fmt.Sprintf("run_flow: step %d if: condition: if is required", i))
		validated = false
	} else if pred, err := parseFlowPredicate(rawIf); err != nil {
		p.addError(i, "if", fmt.Sprintf("run_flow: step %d if: %v", i, err))
		validated = false
	} else if err := validateFlowConditionSource(pred.Source, i, total); err != nil {
		p.addError(i, "if", fmt.Sprintf("run_flow: step %d if: %v", i, err))
		validated = false
	}
	thenRaw, hasThen := step["then"]
	if !hasThen || thenRaw == nil {
		p.addError(i, "then", fmt.Sprintf("run_flow: step %d then: branch is required", i))
		validated = false
	} else if thenSteps, err := parseBranchStepList(thenRaw, "then"); err != nil {
		p.addError(i, "then", fmt.Sprintf("run_flow: step %d then: %v", i, err))
		validated = false
	} else if len(thenSteps) == 0 {
		p.addError(i, "then", fmt.Sprintf("run_flow: step %d then: branch must contain at least one step", i))
		validated = false
	} else {
		for j, st := range thenSteps {
			if err := validateFlowBranchInnerStep(s, st, i+1, total, true); err != nil {
				p.addError(i, "then", fmt.Sprintf("run_flow: step %d then[%d]: %v", i, j, err))
				validated = false
			}
		}
	}
	if elseRaw, hasElse := step["else"]; hasElse && elseRaw != nil {
		if elseSteps, err := parseBranchStepList(elseRaw, "else"); err != nil {
			p.addError(i, "else", fmt.Sprintf("run_flow: step %d else: %v", i, err))
			validated = false
		} else {
			for j, st := range elseSteps {
				if err := validateFlowBranchInnerStep(s, st, i+1, total, true); err != nil {
					p.addError(i, "else", fmt.Sprintf("run_flow: step %d else[%d]: %v", i, j, err))
					validated = false
				}
			}
		}
	}
	return validated
}

func parseFlowBranch(s *Server, step map[string]any, current, total int, checkArgs bool) (*flowBranch, error) {
	rawIf, ok := step["if"]
	if !ok || rawIf == nil {
		return nil, fmt.Errorf("condition: if is required")
	}
	pred, err := parseFlowPredicate(rawIf)
	if err != nil {
		return nil, err
	}
	if err := validateFlowConditionSource(pred.Source, current, total); err != nil {
		return nil, err
	}
	thenRaw, hasThen := step["then"]
	if !hasThen || thenRaw == nil {
		return nil, fmt.Errorf("condition: then branch is required")
	}
	thenSteps, err := parseBranchStepList(thenRaw, "then")
	if err != nil {
		return nil, err
	}
	if len(thenSteps) == 0 {
		return nil, fmt.Errorf("condition: then branch must contain at least one step")
	}
	elseSteps, err := parseBranchStepList(step["else"], "else")
	if err != nil {
		return nil, err
	}
	if len(thenSteps)+len(elseSteps) > maxFlowSteps {
		return nil, fmt.Errorf("condition: branch steps exceed max %d", maxFlowSteps)
	}
	refCurrent := current + 1
	for i, st := range thenSteps {
		if err := validateFlowBranchInnerStep(s, st, refCurrent, total, checkArgs); err != nil {
			return nil, fmt.Errorf("then[%d]: %w", i, err)
		}
	}
	for i, st := range elseSteps {
		if err := validateFlowBranchInnerStep(s, st, refCurrent, total, checkArgs); err != nil {
			return nil, fmt.Errorf("else[%d]: %w", i, err)
		}
	}
	return &flowBranch{Predicate: pred, Then: thenSteps, Else: elseSteps}, nil
}

func (s *Server) runFlowBranchSteps(ctx context.Context, steps []map[string]any, states []flowStepState, index, total int, branch string) ([]flowStepResult, flowStepState, bool, string) {
	results := make([]flowStepResult, 0, len(steps))
	var state flowStepState
	refCurrent := index + 1
	for _, step := range steps {
		toolName, _ := step["tool"].(string)
		toolName = canonicalToolName(toolName)
		stepArgs, _ := step["args"].(map[string]any)
		if stepArgs == nil {
			stepArgs = map[string]any{}
		} else {
			interpolated, err := interpolateFlowValue(stepArgs, states, refCurrent, total, false)
			if err != nil {
				sr := flowStepResult{Index: index, Tool: toolName, IsError: true, Text: err.Error(), Branch: branch}
				results = append(results, sr)
				return results, flowStepState{Text: sr.Text}, false, sr.Text
			}
			stepArgs, _ = interpolated.(map[string]any)
		}
		tl, ok := s.toolByName(toolName)
		if !ok {
			errText := fmt.Sprintf("unknown tool %q", toolName)
			sr := flowStepResult{Index: index, Tool: toolName, IsError: true, Text: errText, Branch: branch}
			results = append(results, sr)
			return results, flowStepState{Text: sr.Text}, false, sr.Text
		}
		if err := validateToolArgs(tl, stepArgs); err != nil {
			sr := flowStepResult{Index: index, Tool: toolName, IsError: true, Text: scrubErrorText(err.Error()), Branch: branch}
			results = append(results, sr)
			return results, flowStepState{Text: sr.Text}, false, sr.Text
		}
		retryCfg := parseStepRetry(step["retry"])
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
			Index:   index,
			Tool:    toolName,
			IsError: rpcErr != nil || res.IsError,
			Text:    txt,
			Data:    res.StructuredContent,
			Branch:  branch,
		}
		if retryCfg != nil || attempts > 1 {
			sr.Attempts = attempts
		}
		if !sr.IsError {
			if dwell, dErr := parseStepReadDwell(step); dErr == nil && dwell != nil {
				if p, pErr := s.currentPage(ctx); pErr == nil {
					if pres, pErr := p.HumanPause(ctx, *dwell); pErr == nil {
						sr.PauseMs = pres.DurationMs
						sr.DriftEvents = pres.DriftEvents
					}
				}
			}
		}
		results = append(results, sr)
		if sr.IsError {
			return results, flowStepState{Text: txt, Data: normalizeFlowData(res.StructuredContent)}, false, txt
		}
		state = flowStepState{Text: txt, Data: normalizeFlowData(res.StructuredContent)}
		states[index] = state
	}
	return results, state, true, ""
}
