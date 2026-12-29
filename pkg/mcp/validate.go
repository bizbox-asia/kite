package mcp

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

var schemaRegexCache = struct {
	mu sync.RWMutex
	m  map[string]*regexp.Regexp
}{m: make(map[string]*regexp.Regexp, 64)}

func compileSchemaRegex(pattern string) (*regexp.Regexp, error) {
	schemaRegexCache.mu.RLock()
	re, ok := schemaRegexCache.m[pattern]
	schemaRegexCache.mu.RUnlock()
	if ok {
		return re, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	schemaRegexCache.mu.Lock()
	if len(schemaRegexCache.m) >= 512 {
		clear(schemaRegexCache.m)
	}
	schemaRegexCache.m[pattern] = re
	schemaRegexCache.mu.Unlock()
	return re, nil
}

// canonicalToolName maps accepted action aliases to their registered tool.
func canonicalToolName(name string) string {
	if name == "read_dwell" {
		return "human_pause"
	}
	return name
}

func (s *Server) toolByName(name string) (Tool, bool) {
	name = canonicalToolName(name)
	if s.toolIndex != nil {
		if idx, ok := s.toolIndex[name]; ok && idx >= 0 && idx < len(s.tools) {
			return s.tools[idx], true
		}
		return Tool{}, false
	}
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
	switch reqRaw := schema["required"].(type) {
	case []string:
		for _, req := range reqRaw {
			v, ok := args[req]
			if !ok || v == nil {
				return &kite.KiteError{
					Code:    kite.ErrCodeInvalidArg,
					Message: fmt.Sprintf("%s: missing required parameter %q", tool.Name, req),
					Hint:    fmt.Sprintf("Provide %q", req),
				}
			}
		}
	case []any:
		for _, item := range reqRaw {
			req, _ := item.(string)
			if req == "" {
				continue
			}
			v, ok := args[req]
			if !ok || v == nil {
				return &kite.KiteError{
					Code:    kite.ErrCodeInvalidArg,
					Message: fmt.Sprintf("%s: missing required parameter %q", tool.Name, req),
					Hint:    fmt.Sprintf("Provide %q", req),
				}
			}
		}
	}

	for k, v := range args {
		propRaw, ok := props[k]
		if !ok {
			if addl, hasAddl := schema["additionalProperties"].(bool); hasAddl && addl {
				continue
			}
			validKeys := make([]string, 0, len(props))
			for pk := range props {
				validKeys = append(validKeys, pk)
			}
			sort.Strings(validKeys)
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
	if types := schemaTypeList(prop["type"]); len(types) > 1 {
		var lastErr error
		for _, typ := range types {
			clone := make(map[string]any, len(prop))
			for k, val := range prop {
				clone[k] = val
			}
			clone["type"] = typ
			if err := validatePropValue(toolName, key, clone, v); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
		if lastErr != nil {
			return lastErr
		}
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
	addlBool, hasAddlBool := schema["additionalProperties"].(bool)
	addlSchema, hasAddlMap := schema["additionalProperties"].(map[string]any)
	propNames := make([]string, 0, len(props))
	for k := range props {
		propNames = append(propNames, k)
	}
	sort.Strings(propNames)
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
		} else if !(hasAddlBool && addlBool) && len(props) > 0 {
			hint := ""
			if suggestion := nearestKey(k, propNames); suggestion != "" {
				hint = fmt.Sprintf(" (did you mean %q?)", suggestion)
			}
			return &kite.KiteError{
				Code:    kite.ErrCodeInvalidArg,
				Message: fmt.Sprintf("%s: unknown parameter %q%s", toolName, prefix+"."+k, hint),
			}
		}
	}
	return nil
}

func schemaTypeList(raw any) []string {
	switch t := raw.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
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

func checkNumericRange(schema map[string]any, n float64) (rule, msg string, failed bool) {
	if minV, ok := toFloat64Bound(schema["minimum"]); ok && n < minV {
		return "minimum", fmt.Sprintf("must be >= %v", minV), true
	}
	if maxV, ok := toFloat64Bound(schema["maximum"]); ok && n > maxV {
		return "maximum", fmt.Sprintf("must be <= %v", maxV), true
	}
	return "", "", false
}

func checkNumericBounds(toolName, key string, prop map[string]any, n float64) error {
	if _, msg, failed := checkNumericRange(prop, n); failed {
		return invalidArgErr(toolName, key, msg)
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

// SchemaViolation describes one JSON Schema validation failure on extracted output.
type SchemaViolation struct {
	Path    string `json:"path"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

func validateJSONValue(path string, schema map[string]any, v any) []SchemaViolation {
	var out []SchemaViolation
	validateJSONRec(path, schema, v, &out)
	if len(out) > 50 {
		out = out[:50]
	}
	return out
}

func validateJSONRec(path string, schema map[string]any, v any, out *[]SchemaViolation) {
	if len(schema) == 0 || len(*out) >= 50 {
		return
	}
	add := func(rule, msg string) {
		if len(*out) < 50 {
			*out = append(*out, SchemaViolation{Path: path, Rule: rule, Message: msg})
		}
	}
	if typ, ok := schema["type"].(string); ok && typ != "" {
		if !matchesJSONType(v, typ) {
			add("type", fmt.Sprintf("expected %s", typ))
			return
		}
	}
	if enumSlice, ok := schema["enum"].([]any); ok && len(enumSlice) > 0 {
		matched := false
		for _, ev := range enumSlice {
			if fmt.Sprint(ev) == fmt.Sprint(v) {
				matched = true
				break
			}
		}
		if !matched {
			add("enum", "value not in allowed enum")
		}
	}
	switch tv := v.(type) {
	case string:
		if minL, ok := toFloat64Bound(schema["minLength"]); ok && float64(len([]rune(tv))) < minL {
			add("minLength", fmt.Sprintf("length < %v", minL))
		}
		if maxL, ok := toFloat64Bound(schema["maxLength"]); ok && float64(len([]rune(tv))) > maxL {
			add("maxLength", fmt.Sprintf("length > %v", maxL))
		}
		if pat, ok := schema["pattern"].(string); ok && pat != "" {
			if re, err := compileSchemaRegex(pat); err == nil && !re.MatchString(tv) {
				add("pattern", fmt.Sprintf("does not match %q", pat))
			}
		}
		if fmtName, ok := schema["format"].(string); ok && fmtName != "" {
			switch fmtName {
			case "uri":
				if u, err := url.Parse(tv); err != nil || !u.IsAbs() {
					add("format", "invalid uri")
				}
			case "date-time":
				if _, err := time.Parse(time.RFC3339, tv); err != nil {
					add("format", "invalid date-time")
				}
			case "email":
				at := strings.IndexByte(tv, '@')
				if at <= 0 || at == len(tv)-1 || !strings.ContainsRune(tv[at+1:], '.') || strings.ContainsAny(tv, " \t\r\n") {
					add("format", "invalid email")
				}
			}
		}
	case float64:
		if rule, _, failed := checkNumericRange(schema, tv); failed {
			if rule == "minimum" {
				minV, _ := toFloat64Bound(schema["minimum"])
				add("minimum", fmt.Sprintf("%v < %v", tv, minV))
			} else {
				maxV, _ := toFloat64Bound(schema["maximum"])
				add("maximum", fmt.Sprintf("%v > %v", tv, maxV))
			}
		}
	case []any:
		if minI, ok := toFloat64Bound(schema["minItems"]); ok && float64(len(tv)) < minI {
			add("minItems", fmt.Sprintf("len %d < %v", len(tv), minI))
		}
		if maxI, ok := toFloat64Bound(schema["maxItems"]); ok && float64(len(tv)) > maxI {
			add("maxItems", fmt.Sprintf("len %d > %v", len(tv), maxI))
		}
		if itemSchema, ok := schema["items"].(map[string]any); ok {
			for i, el := range tv {
				validateJSONRec(fmt.Sprintf("%s[%d]", path, i), itemSchema, el, out)
			}
		}
	case map[string]any:
		for _, reqKey := range stringSliceFromSchema(schema["required"]) {
			if _, exists := tv[reqKey]; !exists {
				p := reqKey
				if path != "" {
					p = path + "." + reqKey
				}
				if len(*out) < 50 {
					*out = append(*out, SchemaViolation{Path: p, Rule: "required", Message: fmt.Sprintf("missing required field %q", reqKey)})
				}
			}
		}
		if props, ok := schema["properties"].(map[string]any); ok {
			for k, val := range tv {
				if pSchema, exists := props[k].(map[string]any); exists {
					p := k
					if path != "" {
						p = path + "." + k
					}
					validateJSONRec(p, pSchema, val, out)
				}
			}
		}
	}
}

func matchesJSONType(v any, typ string) bool {
	if v == nil {
		return typ == "null"
	}
	switch typ {
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "number":
		_, ok := toFloat64Bound(v)
		return ok
	case "integer":
		f, ok := toFloat64Bound(v)
		return ok && f == float64(int64(f))
	case "array":
		_, ok := v.([]any)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	}
	return true
}
