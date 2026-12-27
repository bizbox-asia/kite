package kite

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// This file implements dynamic field mapping for extract: values read from
// embedded/network JSON (source=json), literal constants (source=const),
// sibling-field templates (source=template) and dynamic-key maps (map=true).

// sortedFieldKeys returns map keys in deterministic order so template fields
// and diagnostics behave identically across runs.
func sortedFieldKeys(fields map[string]ExtractField) []string {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// fieldsNeedJSON reports whether any field (recursively) reads embedded/network JSON.
func fieldsNeedJSON(fields map[string]ExtractField) bool {
	for _, f := range fields {
		if f.Source == "json" {
			return true
		}
		if len(f.Fields) > 0 && fieldsNeedJSON(f.Fields) {
			return true
		}
	}
	return false
}

// resolveJSONValue evaluates spec.JSONPath against the parent JSON value (for
// nested JSON mappings) and then against the embedded JSON sources in order.
func resolveJSONValue(embedded []EmbeddedData, spec ExtractField, parent any) (any, bool) {
	if parent != nil {
		if v, ok := extractJSONPath(parent, spec.JSONPath); ok {
			return v, true
		}
	}
	filter := strings.ToLower(strings.TrimSpace(spec.JSONSource))
	for _, src := range embedded {
		if filter != "" {
			hay := strings.ToLower(src.Kind + " " + src.ID + " " + src.Source)
			if !strings.Contains(hay, filter) {
				continue
			}
		}
		if v, ok := extractJSONPath(src.Data, spec.JSONPath); ok {
			return v, true
		}
	}
	return nil, false
}

// asAnySlice normalises JSON arrays decoded as []any or []map[string]any.
func asAnySlice(v any) ([]any, bool) {
	switch tv := v.(type) {
	case []any:
		return tv, true
	case []map[string]any:
		out := make([]any, len(tv))
		for i := range tv {
			out[i] = tv[i]
		}
		return out, true
	default:
		return nil, false
	}
}

// evalJSONLeaf converts one resolved JSON value using the field's transforms,
// regex and type coercion.
func evalJSONLeaf(v any, spec ExtractField, baseURI string, rawClean bool, fd *FieldDiagnostics) (any, bool) {
	if v == nil {
		return nil, false
	}
	switch tv := v.(type) {
	case string:
		return evalScalarSpec(tv, spec, baseURI, rawClean, fd)
	case float64:
		switch spec.Type {
		case "", "number", "json":
			return tv, true
		case "int":
			if tv == math.Trunc(tv) {
				return int64(tv), true
			}
			fd.CoercionErrors++
			return nil, false
		default:
			return evalScalarSpec(strconv.FormatFloat(tv, 'f', -1, 64), spec, baseURI, rawClean, fd)
		}
	case bool:
		switch spec.Type {
		case "", "bool", "json":
			return tv, true
		default:
			return evalScalarSpec(strconv.FormatBool(tv), spec, baseURI, rawClean, fd)
		}
	case []any, map[string]any:
		if spec.Type == "" || spec.Type == "json" {
			return tv, true
		}
		return nil, false
	default:
		if spec.Type == "" || spec.Type == "json" {
			return tv, true
		}
		return evalScalarSpec(fmt.Sprint(tv), spec, baseURI, rawClean, fd)
	}
}

// extractJSONFieldValue resolves a source=json field, including nested field
// trees evaluated relative to each resolved JSON object.
func extractJSONFieldValue(spec ExtractField, embedded []EmbeddedData, parent any, baseURI string, rawClean bool, fd *FieldDiagnostics) any {
	val, ok := resolveJSONValue(embedded, spec, parent)
	if !ok {
		fd.MissedCount++
		if spec.Required {
			fd.RequiredMisses++
		}
		if spec.Default != nil {
			return spec.Default
		}
		if spec.NullOnMiss {
			return nil
		}
		return ""
	}
	fd.MatchedCount++

	if len(spec.Fields) > 0 {
		if spec.All {
			sub := make([]map[string]any, 0)
			if arr, isArr := asAnySlice(val); isArr {
				for _, el := range arr {
					sub = append(sub, processRawItem(nil, spec.Fields, baseURI, rawClean, map[string]FieldDiagnostics{}, embedded, el))
				}
			} else if val != nil {
				sub = append(sub, processRawItem(nil, spec.Fields, baseURI, rawClean, map[string]FieldDiagnostics{}, embedded, val))
			}
			return sub
		}
		obj := val
		if arr, isArr := asAnySlice(val); isArr && len(arr) > 0 {
			obj = arr[0]
		}
		return processRawItem(nil, spec.Fields, baseURI, rawClean, map[string]FieldDiagnostics{}, embedded, obj)
	}

	if spec.All {
		if arr, isArr := asAnySlice(val); isArr {
			out := make([]any, 0, len(arr))
			for _, el := range arr {
				if v, ok := evalJSONLeaf(el, spec, baseURI, rawClean, fd); ok {
					out = append(out, v)
				}
			}
			return out
		}
		if v, ok := evalJSONLeaf(val, spec, baseURI, rawClean, fd); ok {
			return []any{v}
		}
		return []any{}
	}

	if v, ok := evalJSONLeaf(val, spec, baseURI, rawClean, fd); ok {
		return v
	}
	if spec.Default != nil {
		return spec.Default
	}
	if spec.NullOnMiss || spec.Type != "" {
		return nil
	}
	return ""
}

// extractConstFieldValue returns a literal value; string literals still run
// through regex/transforms/type coercion when any of those are configured.
func extractConstFieldValue(spec ExtractField, baseURI string, rawClean bool, fd *FieldDiagnostics) any {
	if spec.Value == nil {
		fd.MissedCount++
		if spec.Default != nil {
			return spec.Default
		}
		if spec.NullOnMiss {
			return nil
		}
		return ""
	}
	fd.MatchedCount++
	if s, ok := spec.Value.(string); ok && (spec.Type != "" || spec.Regex != "" || len(spec.Transforms) > 0) {
		if v, ok := evalScalarSpec(s, spec, baseURI, rawClean, fd); ok {
			return v
		}
		if spec.Default != nil {
			return spec.Default
		}
		if spec.NullOnMiss || spec.Type != "" {
			return nil
		}
		return ""
	}
	return spec.Value
}

var extractTemplatePlaceholder = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)*)\}`)

// lookupTemplateValue resolves one template key: a direct sibling field, or a
// dotted path over nested maps/slices ("specs.Publisher", "authors.0.name").
func lookupTemplateValue(item map[string]any, key string) (any, bool) {
	if v, ok := item[key]; ok {
		return v, true
	}
	if !strings.Contains(key, ".") {
		return nil, false
	}
	var cur any = item
	for _, part := range strings.Split(key, ".") {
		switch c := cur.(type) {
		case map[string]any:
			v, ok := c[part]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(c) {
				return nil, false
			}
			cur = c[i]
		case []map[string]any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(c) {
				return nil, false
			}
			cur = c[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

// expandFieldTemplate substitutes "{field}" placeholders with sibling values
// (dotted paths such as "{specs.Publisher}" are supported).
func expandFieldTemplate(tpl string, item map[string]any) string {
	if strings.TrimSpace(tpl) == "" {
		return ""
	}
	out := extractTemplatePlaceholder.ReplaceAllStringFunc(tpl, func(token string) string {
		key := token[1 : len(token)-1]
		v, ok := lookupTemplateValue(item, key)
		if !ok || v == nil {
			return ""
		}
		switch tv := v.(type) {
		case string:
			return tv
		case float64:
			return strconv.FormatFloat(tv, 'f', -1, 64)
		default:
			if b, err := json.Marshal(tv); err == nil {
				return strings.Trim(string(b), `"`)
			}
			return fmt.Sprint(tv)
		}
	})
	return strings.TrimSpace(out)
}
