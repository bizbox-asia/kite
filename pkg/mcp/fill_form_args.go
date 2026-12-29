package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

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
