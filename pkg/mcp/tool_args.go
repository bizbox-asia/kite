package mcp

import (
	"context"
	"encoding/json"
	"fmt"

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
