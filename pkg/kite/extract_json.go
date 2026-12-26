package kite

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// EmbeddedData represents JSON state harvested from SSR/SPA scripts, window globals, or captured XHR responses.
type EmbeddedData struct {
	Kind   string `json:"kind"`             // "next_data" | "nuxt_data" | "application_json" | "window_state" | "network_json"
	ID     string `json:"id,omitempty"`     // script id, global var name, or request URL
	Source string `json:"source,omitempty"` // selector, global path, or request ID
	Data   any    `json:"data"`
}

func (p *Page) extractEmbeddedJSON(ctx context.Context, opts ExtractOptions) ([]EmbeddedData, []string, error) {
	maxBytes := opts.MaxJSONBytes
	if maxBytes <= 0 {
		maxBytes = 1024 * 1024
	} else if maxBytes > 4*1024*1024 {
		maxBytes = 4 * 1024 * 1024
	}
	v, err := p.evalReadOnlyInFrame(ctx, opts.Frame, embeddedJSONScript, maxBytes)
	if err != nil {
		return nil, nil, err
	}
	var raw struct {
		Sources []struct {
			Kind   string `json:"kind"`
			ID     string `json:"id"`
			Source string `json:"source"`
			Raw    string `json:"raw"`
		} `json:"sources"`
	}
	if err := v.Unmarshal(&raw); err != nil {
		return nil, nil, err
	}

	var out []EmbeddedData
	var warnings []string
	for _, s := range raw.Sources {
		if len(s.Raw) > maxBytes {
			continue
		}
		var parsed any
		if err := json.Unmarshal([]byte(s.Raw), &parsed); err != nil {
			continue
		}
		if opts.JSONPath != "" {
			if sub, ok := extractJSONPath(parsed, opts.JSONPath); ok {
				parsed = sub
			} else {
				continue
			}
		}
		out = append(out, EmbeddedData{Kind: s.Kind, ID: s.ID, Source: s.Source, Data: parsed})
	}

	if opts.IncludeNetworkJSON && p.b != nil && p.b.log != nil {
		reqs := p.b.log.Network()
		for _, r := range reqs {
			if r.SessionID != p.SessionID && r.TargetID != p.TargetID {
				continue
			}
			if opts.NetworkURLContains != "" && !strings.Contains(r.URL, opts.NetworkURLContains) {
				continue
			}
			if r.BodyBase64 || r.Body == "" || !strings.Contains(strings.ToLower(r.MimeType), "json") {
				continue
			}
			if len(r.Body) > maxBytes {
				continue
			}
			var parsed any
			if err := json.Unmarshal([]byte(r.Body), &parsed); err != nil {
				continue
			}
			if opts.JSONPath != "" {
				if sub, ok := extractJSONPath(parsed, opts.JSONPath); ok {
					parsed = sub
				} else {
					continue
				}
			}
			out = append(out, EmbeddedData{
				Kind:   "network_json",
				ID:     r.URL,
				Source: r.ID,
				Data:   parsed,
			})
		}
	}
	return out, warnings, nil
}

// RedactJSONSecrets recursively redacts sensitive keys inside decoded JSON structures.
func RedactJSONSecrets(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(tv))
		for k, val := range tv {
			kl := strings.ToLower(k)
			if kl == "token" || kl == "secret" || kl == "password" || kl == "apikey" || kl == "api_key" ||
				kl == "authorization" || kl == "cookie" || kl == "sessionid" || kl == "access_token" || kl == "refresh_token" {
				out[k] = "[redacted]"
			} else {
				out[k] = RedactJSONSecrets(val)
			}
		}
		return out
	case []any:
		out := make([]any, len(tv))
		for i, el := range tv {
			out[i] = RedactJSONSecrets(el)
		}
		return out
	default:
		return v
	}
}

// extractJSONPath evaluates a lightweight dot/bracket JSONPath ("a.b[0].c", "items[*].name").
func extractJSONPath(data any, path string) (any, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return data, true
	}
	tokens := tokenizeJSONPath(path)
	return evalJSONPathTokens(data, tokens)
}

func tokenizeJSONPath(path string) []string {
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(path); i++ {
		switch path[i] {
		case '.':
			flush()
		case '[':
			flush()
			end := strings.IndexByte(path[i:], ']')
			if end > 0 {
				tokens = append(tokens, path[i:i+end+1])
				i += end
			}
		default:
			cur.WriteByte(path[i])
		}
	}
	flush()
	return tokens
}

func evalJSONPathTokens(cur any, tokens []string) (any, bool) {
	if len(tokens) == 0 {
		return cur, true
	}
	tok := tokens[0]
	rest := tokens[1:]
	if tok == "[*]" {
		arr, ok := cur.([]any)
		if !ok {
			return nil, false
		}
		var out []any
		for _, el := range arr {
			if sub, ok := evalJSONPathTokens(el, rest); ok {
				out = append(out, sub)
			}
		}
		return out, len(out) > 0
	}
	if strings.HasPrefix(tok, "[") && strings.HasSuffix(tok, "]") {
		idx, err := strconv.Atoi(tok[1 : len(tok)-1])
		if err != nil {
			return nil, false
		}
		arr, ok := cur.([]any)
		if !ok || idx < 0 || idx >= len(arr) {
			return nil, false
		}
		return evalJSONPathTokens(arr[idx], rest)
	}
	m, ok := cur.(map[string]any)
	if !ok {
		return nil, false
	}
	nxt, exists := m[tok]
	if !exists {
		return nil, false
	}
	return evalJSONPathTokens(nxt, rest)
}

const embeddedJSONScript = `(maxBytes) => {
  const sources = [];
  const push = (kind, id, source, raw) => {
    if (!raw || raw.length > maxBytes) return;
    sources.push({ kind, id, source, raw });
  };
  for (const s of document.querySelectorAll('script[type="application/json"], script#__NEXT_DATA__, script#__NUXT_DATA__')) {
    const id = s.id || '';
    const kind = id === '__NEXT_DATA__' ? 'next_data' : (id === '__NUXT_DATA__' ? 'nuxt_data' : 'application_json');
    push(kind, id, id ? '#' + id : 'script[type="application/json"]', (s.textContent || '').trim());
  }
  for (const g of ['__INITIAL_STATE__', '__PRELOADED_STATE__', '__APOLLO_STATE__', '__REMIX_CONTEXT__']) {
    try {
      if (window[g] && typeof window[g] === 'object') {
        push('window_state', g, 'window.' + g, JSON.stringify(window[g]));
      }
    } catch (_) {}
  }
  return { sources };
}`
