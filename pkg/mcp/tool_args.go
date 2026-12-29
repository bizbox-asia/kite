package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func pageInfo(ctx context.Context, p *kite.Page) (url, title string, err error) {
	v, err := p.Eval(ctx, "({ url: location.href, title: document.title })")
	if err != nil {
		return "", "", err
	}
	var info struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	if err := v.Unmarshal(&info); err != nil {
		return "", "", err
	}
	return info.URL, info.Title, nil
}

func jsonText(v any) ToolResult {
	b, err := json.Marshal(v)
	if err != nil {
		return toolError(err)
	}
	return toolText(string(b))
}

func stringOr(args map[string]any, key, def string) string {
	if v, ok := args[key].(string); ok && v != "" {
		return v
	}
	return def
}

func numberArg(args map[string]any, key string) (float64, bool) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return 0, false
	}
	switch n := raw.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

// decodeArg accepts either a JSON value or a JSON-encoded string for key.
func decodeArg[T any](args map[string]any, key string) (T, error) {
	var out T
	raw, ok := args[key]
	if !ok || raw == nil {
		return out, fmt.Errorf("missing %s", key)
	}
	if s, isString := raw.(string); isString {
		if err := json.Unmarshal([]byte(s), &out); err != nil {
			return out, fmt.Errorf("%s: %w", key, err)
		}
		return out, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return out, fmt.Errorf("%s: %w", key, err)
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, fmt.Errorf("%s: %w", key, err)
	}
	return out, nil
}

func fillFormValueString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			parts = append(parts, fillFormValueString(item))
		}
		return strings.Join(parts, ",")
	default:
		return fmt.Sprint(v)
	}
}

func fillFormFieldsFromMap(obj map[string]any) []kite.FillField {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]kite.FillField, 0, len(keys))
	for _, k := range keys {
		out = append(out, kite.FillField{Key: k, Value: fillFormValueString(obj[k])})
	}
	return out
}

func decodeFillFormFields(raw any) ([]kite.FillField, error) {
	if raw == nil {
		return nil, nil
	}
	switch v := raw.(type) {
	case []kite.FillField:
		return v, nil
	case map[string]any:
		return fillFormFieldsFromMap(v), nil
	case []any:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		var out []kite.FillField
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, fmt.Errorf("fill_form: fields: %w", err)
		}
		return out, nil
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil, nil
		}
		if strings.HasPrefix(trimmed, "[") {
			var out []kite.FillField
			if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
				return nil, fmt.Errorf("fill_form: fields: %w", err)
			}
			return out, nil
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
			return nil, fmt.Errorf("fill_form: fields: %w", err)
		}
		return fillFormFieldsFromMap(obj), nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("fill_form: fields: %w", err)
		}
		var fields []kite.FillField
		if err := json.Unmarshal(b, &fields); err == nil {
			return fields, nil
		}
		var obj map[string]any
		if err := json.Unmarshal(b, &obj); err != nil {
			return nil, fmt.Errorf("fill_form: fields: %w", err)
		}
		return fillFormFieldsFromMap(obj), nil
	}
}
