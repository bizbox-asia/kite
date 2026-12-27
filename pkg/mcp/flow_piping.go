package mcp

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

type flowStepState struct {
	Text string
	Data any
}

type templatePart struct {
	Literal string
	Expr    string
}

type flowRef struct {
	IsLast bool
	Index  int
	Path   []string
}

func flowInvalidArg(format string, args ...any) error {
	return &kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: fmt.Sprintf(format, args...)}
}

func parseTemplate(s string) ([]templatePart, error) {
	var parts []templatePart
	rest := s
	for {
		i := strings.Index(rest, "{{")
		if i < 0 {
			if rest != "" {
				parts = append(parts, templatePart{Literal: rest})
			}
			return parts, nil
		}
		if i > 0 {
			parts = append(parts, templatePart{Literal: rest[:i]})
		}
		rest = rest[i+2:]
		j := strings.Index(rest, "}}")
		if j < 0 {
			return nil, flowInvalidArg("run_flow: unterminated {{ reference")
		}
		expr := strings.TrimSpace(rest[:j])
		if expr == "" || strings.Contains(expr, "{{") {
			return nil, flowInvalidArg("run_flow: invalid reference %q", expr)
		}
		parts = append(parts, templatePart{Expr: expr})
		rest = rest[j+2:]
	}
}

func parseJSONPath(path string) ([]string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, flowInvalidArg("run_flow: reference path is empty")
	}
	var segs []string
	i := 0
	for i < len(path) {
		switch path[i] {
		case '.':
			i++
			if i >= len(path) || path[i] == '.' || path[i] == '[' {
				return nil, flowInvalidArg("run_flow: invalid path %q", path)
			}
		case '[':
			end := strings.IndexByte(path[i:], ']')
			if end < 0 {
				return nil, flowInvalidArg("run_flow: invalid path %q", path)
			}
			raw := strings.TrimSpace(path[i+1 : i+end])
			if raw == "" {
				return nil, flowInvalidArg("run_flow: invalid path %q", path)
			}
			if (raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '\'' && raw[len(raw)-1] == '\'') {
				raw = raw[1 : len(raw)-1]
			}
			if raw == "" {
				return nil, flowInvalidArg("run_flow: invalid path %q", path)
			}
			segs = append(segs, raw)
			i += end + 1
		default:
			start := i
			for i < len(path) && path[i] != '.' && path[i] != '[' {
				i++
			}
			seg := path[start:i]
			if seg == "" {
				return nil, flowInvalidArg("run_flow: invalid path %q", path)
			}
			segs = append(segs, seg)
		}
	}
	if len(segs) == 0 {
		return nil, flowInvalidArg("run_flow: invalid path %q", path)
	}
	return segs, nil
}

func parseFlowRef(expr string, current, total int, output bool) (flowRef, error) {
	expr = strings.TrimSpace(expr)
	if !strings.HasPrefix(expr, "steps.") {
		return flowRef{}, flowInvalidArg("run_flow: unsupported reference %q (expected steps.N.<path> or steps.last.text)", expr)
	}
	rest := strings.TrimPrefix(expr, "steps.")
	dot := strings.IndexByte(rest, '.')
	if dot <= 0 || dot == len(rest)-1 {
		return flowRef{}, flowInvalidArg("run_flow: reference %q is missing a JSON path", expr)
	}
	stepPart := rest[:dot]
	pathPart := rest[dot+1:]
	segs, err := parseJSONPath(pathPart)
	if err != nil {
		return flowRef{}, err
	}
	ref := flowRef{Path: segs}
	if stepPart == "last" {
		ref.IsLast = true
		if output {
			if total == 0 {
				return flowRef{}, flowInvalidArg("run_flow: reference %q has no previous step", expr)
			}
			ref.Index = total - 1
		} else {
			if current == 0 {
				return flowRef{}, flowInvalidArg("run_flow: reference %q has no previous step", expr)
			}
			ref.Index = current - 1
		}
		return ref, nil
	}
	idx, err := strconv.Atoi(stepPart)
	if err != nil || idx < 0 {
		return flowRef{}, flowInvalidArg("run_flow: invalid step reference %q", expr)
	}
	if output {
		if idx >= total {
			return flowRef{}, flowInvalidArg("run_flow: reference %q points to unknown step %d", expr, idx)
		}
	} else if idx >= current {
		return flowRef{}, flowInvalidArg("run_flow: reference %q must point to an earlier step (current step %d)", expr, idx)
	}
	ref.Index = idx
	return ref, nil
}

func validateTemplateString(s string, current, total int, output bool) error {
	parts, err := parseTemplate(s)
	if err != nil {
		return err
	}
	for _, part := range parts {
		if part.Expr == "" {
			continue
		}
		if _, err := parseFlowRef(part.Expr, current, total, output); err != nil {
			return err
		}
	}
	return nil
}

func validateTemplateValue(v any, current, total int, output bool) error {
	switch t := v.(type) {
	case string:
		return validateTemplateString(t, current, total, output)
	case map[string]any:
		for _, child := range t {
			if err := validateTemplateValue(child, current, total, output); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range t {
			if err := validateTemplateValue(child, current, total, output); err != nil {
				return err
			}
		}
	}
	return nil
}

func normalizeFlowData(v any) any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return v
	}
	return out
}

func resolveJSONPath(value any, segs []string) (any, bool) {
	cur := value
	for _, seg := range segs {
		switch t := cur.(type) {
		case map[string]any:
			next, ok := t[seg]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(t) {
				return nil, false
			}
			cur = t[idx]
		default:
			return nil, false
		}
	}
	return cur, true
}

func resolveFlowRef(ref flowRef, states []flowStepState) (any, bool) {
	if ref.Index < 0 || ref.Index >= len(states) {
		return nil, false
	}
	state := states[ref.Index]
	if len(ref.Path) == 1 && ref.Path[0] == "text" {
		return state.Text, true
	}
	return resolveJSONPath(state.Data, ref.Path)
}

func stringifyFlowValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func interpolateTemplateString(s string, states []flowStepState, current, total int, output bool) (string, error) {
	parts, err := parseTemplate(s)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, part := range parts {
		if part.Expr == "" {
			b.WriteString(part.Literal)
			continue
		}
		ref, err := parseFlowRef(part.Expr, current, total, output)
		if err != nil {
			return "", err
		}
		val, ok := resolveFlowRef(ref, states)
		if !ok {
			return "", flowInvalidArg("run_flow: unresolved reference {{%s}}", part.Expr)
		}
		b.WriteString(stringifyFlowValue(val))
	}
	return b.String(), nil
}

func interpolateFlowValue(v any, states []flowStepState, current, total int, output bool) (any, error) {
	switch t := v.(type) {
	case string:
		return interpolateTemplateString(t, states, current, total, output)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, child := range t {
			cv, err := interpolateFlowValue(child, states, current, total, output)
			if err != nil {
				return nil, err
			}
			out[k] = cv
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, child := range t {
			cv, err := interpolateFlowValue(child, states, current, total, output)
			if err != nil {
				return nil, err
			}
			out[i] = cv
		}
		return out, nil
	default:
		return v, nil
	}
}
