package mcp

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func (s *Server) toolByName(name string) (Tool, bool) {
	for _, t := range s.tools {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}

// validateToolArgs strictly validates args against tool.InputSchema:
// required keys, property types (no string->number coercion), enums,
// numeric bounds, and unknown keys (with nearest-key suggestion).
func validateToolArgs(tool Tool, args map[string]any) error {
	schema := tool.InputSchema
	if schema == nil {
		return nil
	}
	if args == nil {
		args = map[string]any{}
	}
	props, _ := schema["properties"].(map[string]any)
	reqList := stringSliceFromSchema(schema["required"])
	for _, req := range reqList {
		v, ok := args[req]
		if !ok || v == nil {
			return &kite.KiteError{
				Code:    kite.ErrCodeInvalidArg,
				Message: fmt.Sprintf("%s: missing required parameter %q", tool.Name, req),
				Hint:    fmt.Sprintf("Provide %q", req),
			}
		}
	}

	validKeys := make([]string, 0, len(props))
	for k := range props {
		validKeys = append(validKeys, k)
	}
	sort.Strings(validKeys)

	for k, v := range args {
		propRaw, ok := props[k]
		if !ok {
			if addl, hasAddl := schema["additionalProperties"].(bool); hasAddl && addl {
				continue
			}
			msg := fmt.Sprintf("%s: unknown parameter %q", tool.Name, k)
			if sug := nearestKey(k, validKeys); sug != "" {
				msg += fmt.Sprintf(" (did you mean %q?)", sug)
			}
			if len(validKeys) > 0 {
				msg += fmt.Sprintf("; valid parameters: %s", strings.Join(validKeys, ", "))
			}
			return &kite.KiteError{
				Code:    kite.ErrCodeInvalidArg,
				Message: msg,
			}
		}
		if v == nil {
			continue
		}
		prop, _ := propRaw.(map[string]any)
		if err := validatePropValue(tool.Name, k, prop, v); err != nil {
			return err
		}
	}
	return nil
}

func validatePropValue(toolName, key string, prop map[string]any, v any) error {
	if prop == nil {
		return nil
	}
	if typ, _ := prop["type"].(string); typ != "" {
		switch typ {
		case "string":
			if _, ok := v.(string); !ok {
				return invalidArgErr(toolName, key, "expected string")
			}
		case "boolean":
			if _, ok := v.(bool); !ok {
				return invalidArgErr(toolName, key, "expected boolean")
			}
		case "number":
			n, ok := v.(float64)
			if !ok {
				return invalidArgErr(toolName, key, "expected number")
			}
			if err := checkNumericBounds(toolName, key, prop, n); err != nil {
				return err
			}
		case "integer":
			n, ok := v.(float64)
			if !ok || math.Trunc(n) != n {
				return invalidArgErr(toolName, key, "expected integer")
			}
			if err := checkNumericBounds(toolName, key, prop, n); err != nil {
				return err
			}
		case "array":
			arr, ok := v.([]any)
			if !ok {
				if str, isString := v.(string); isString {
					var decoded any
					if err := json.Unmarshal([]byte(str), &decoded); err != nil {
						return invalidArgErr(toolName, key, "expected array or JSON-encoded array: "+err.Error())
					}
					arr, ok = decoded.([]any)
				}
				if !ok {
					return invalidArgErr(toolName, key, "expected array")
				}
			}
			if itemSchema, ok := prop["items"].(map[string]any); ok {
				for idx, elem := range arr {
					if err := validatePropValue(toolName, fmt.Sprintf("%s[%d]", key, idx), itemSchema, elem); err != nil {
						return err
					}
				}
			}
		case "object":
			obj, ok := v.(map[string]any)
			if !ok {
				if str, isString := v.(string); isString {
					var decoded any
					if err := json.Unmarshal([]byte(str), &decoded); err != nil {
						return invalidArgErr(toolName, key, "expected object or JSON-encoded object: "+err.Error())
					}
					obj, ok = decoded.(map[string]any)
				}
				if !ok {
					return invalidArgErr(toolName, key, "expected object")
				}
			}
			if err := validateNestedObject(toolName, key, prop, obj); err != nil {
				return err
			}
		}
	}
	if enumVals := stringSliceFromSchema(prop["enum"]); len(enumVals) > 0 {
		s, ok := v.(string)
		if !ok {
			return invalidArgErr(toolName, key, fmt.Sprintf("must be one of [%s]", strings.Join(enumVals, ", ")))
		}
		found := false
		for _, ev := range enumVals {
			if s == ev {
				found = true
				break
			}
		}
		if !found {
			return invalidArgErr(toolName, key, fmt.Sprintf("must be one of [%s], got %q", strings.Join(enumVals, ", "), s))
		}
	}
	return nil
}

func validateNestedObject(toolName, prefix string, schema map[string]any, obj map[string]any) error {
	props, _ := schema["properties"].(map[string]any)
	for _, req := range stringSliceFromSchema(schema["required"]) {
		if val, ok := obj[req]; !ok || val == nil {
			return invalidArgErr(toolName, prefix+"."+req, "is required")
		}
	}
	addlSchema, hasAddlMap := schema["additionalProperties"].(map[string]any)
	for k, v := range obj {
		if v == nil {
			continue
		}
		if pRaw, ok := props[k]; ok {
			if pMap, ok := pRaw.(map[string]any); ok {
				if err := validatePropValue(toolName, prefix+"."+k, pMap, v); err != nil {
					return err
				}
			}
		} else if hasAddlMap {
			if err := validatePropValue(toolName, prefix+"."+k, addlSchema, v); err != nil {
				return err
			}
		}
	}
	return nil
}

func toFloat64Bound(raw any) (float64, bool) {
	switch n := raw.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func checkNumericBounds(toolName, key string, prop map[string]any, n float64) error {
	if minV, ok := toFloat64Bound(prop["minimum"]); ok && n < minV {
		return invalidArgErr(toolName, key, fmt.Sprintf("must be >= %v", minV))
	}
	if maxV, ok := toFloat64Bound(prop["maximum"]); ok && n > maxV {
		return invalidArgErr(toolName, key, fmt.Sprintf("must be <= %v", maxV))
	}
	return nil
}

func invalidArgErr(toolName, key, reason string) error {
	return &kite.KiteError{
		Code:    kite.ErrCodeInvalidArg,
		Message: fmt.Sprintf("%s: parameter %q %s", toolName, key, reason),
	}
}

func stringSliceFromSchema(raw any) []string {
	switch v := raw.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func nearestKey(target string, candidates []string) string {
	best := ""
	bestDist := 4
	for _, c := range candidates {
		d := levenshtein(target, c)
		if d < bestDist {
			bestDist = d
			best = c
		}
	}
	return best
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			m := prev[j] + 1
			if curr[j-1]+1 < m {
				m = curr[j-1] + 1
			}
			if prev[j-1]+cost < m {
				m = prev[j-1] + cost
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}
