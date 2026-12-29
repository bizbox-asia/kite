package kite

import (
	"context"
	"encoding/json"
	"fmt"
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
	v, err := p.evalEmbeddedJSONInFrame(ctx, opts.Frame, maxBytes)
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

// embeddedJSONScript runs against an explicit window/document pair so it can
// read page-defined globals (window.__INITIAL_STATE__, etc.) from the main
// world of either the main frame or a same-origin child frame.
const embeddedJSONScript = `(maxBytes, win, doc) => {
  win = win || window;
  doc = doc || document;
  const sources = [];
  const push = (kind, id, source, raw) => {
    if (!raw || raw.length > maxBytes) return;
    sources.push({ kind, id, source, raw });
  };
  for (const s of doc.querySelectorAll('script[type="application/json"], script#__NEXT_DATA__, script#__NUXT_DATA__')) {
    const id = s.id || '';
    const kind = id === '__NEXT_DATA__' ? 'next_data' : (id === '__NUXT_DATA__' ? 'nuxt_data' : 'application_json');
    push(kind, id, id ? '#' + id : 'script[type="application/json"]', (s.textContent || '').trim());
  }
  for (const s of doc.querySelectorAll('script[type="application/ld+json"]')) {
    const id = s.id || '';
    push('jsonld', id, id ? '#' + id : 'script[type="application/ld+json"]', (s.textContent || '').trim());
  }
  for (const g of ['__INITIAL_STATE__', '__PRELOADED_STATE__', '__APOLLO_STATE__', '__REMIX_CONTEXT__']) {
    try {
      if (win[g] && typeof win[g] === 'object') {
        push('window_state', g, 'window.' + g, JSON.stringify(win[g]));
      }
    } catch (_) {}
  }
  return { sources };
}`

// embeddedJSONFrameScript resolves the same "f1"-style frame ref used by
// framesScript in the main world and runs embeddedJSONScript against that
// same-origin frame's window/document.
const embeddedJSONFrameScript = `(frameRef, maxBytes) => {
  const n = parseInt(String(frameRef).replace(/^f/, ''), 10);
  if (!(n > 0)) return { sources: [] };
  let idx = 0;
  let found = null;
  const walk = (doc) => {
    if (!doc || found) return;
    for (const el of doc.querySelectorAll('iframe, frame')) {
      idx++;
      if (idx === n) { found = el; return; }
      let child = null;
      try { child = el.contentDocument; } catch (e) { child = null; }
      if (child) { walk(child); if (found) return; }
    }
  };
  walk(document);
  if (!found) return { sources: [] };
  let w = null, d = null;
  try { w = found.contentWindow; d = found.contentDocument; } catch (e) {}
  if (!w || !d) return { sources: [] };
  return (%s)(maxBytes, w, d);
}`

func (p *Page) evalEmbeddedJSONInFrame(ctx context.Context, frame string, maxBytes int) (Value, error) {
	if frame == "" || frame == "main" {
		return p.evalMainReadOnly(ctx, embeddedJSONScript, maxBytes)
	}
	targetSession, _, sameOrigin, err := p.resolveFrameTarget(ctx, frame)
	if err != nil {
		return Value{}, err
	}
	if targetSession != p.SessionID {
		// Cross-origin (OOPIF) frame: the child session's default context is
		// the frame's main world.
		return p.evalInSessionContext(ctx, targetSession, 0, embeddedJSONScript, maxBytes)
	}
	if sameOrigin {
		// Same-origin iframe in the main renderer: run the script against the
		// frame's window/document from the main world.
		script := fmt.Sprintf(embeddedJSONFrameScript, embeddedJSONScript)
		return p.evalMainReadOnly(ctx, script, frame, maxBytes)
	}
	// Cross-origin iframe in the same renderer: main-world globals are not
	// reachable, but the isolated world can still read its DOM script tags.
	return p.evalReadOnlyInFrame(ctx, frame, embeddedJSONScript, maxBytes)
}

// ExtractItemSource makes a JSON array (embedded state, captured network JSON
// or JSON-LD @graph) the source of records instead of DOM containers.
type ExtractItemSource struct {
	Kind       string `json:"kind,omitempty"`       // jsonld | embedded_json | network_json
	Path       string `json:"path,omitempty"`       // JSONPath to the array within the source
	JSONSource string `json:"jsonSource,omitempty"` // substring filter over source kind/id/url
	Filter     string `json:"filter,omitempty"`     // regex/substring filter over serialized elements
}

func validateItemsFrom(src *ExtractItemSource) error {
	if src == nil {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(src.Kind)) {
	case "", "jsonld", "embedded_json", "network_json":
		return nil
	default:
		return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: items_from unknown kind %q", src.Kind)}
	}
}

func itemsFromSourceMatches(kind, requested string) bool {
	requested = strings.ToLower(strings.TrimSpace(requested))
	if requested == "" {
		requested = "embedded_json"
	}
	switch requested {
	case "jsonld":
		return kind == "jsonld"
	case "network_json":
		return kind == "network_json"
	case "embedded_json":
		return kind != "jsonld" && kind != "network_json"
	default:
		return false
	}
}

func resolveItemsFrom(embedded []EmbeddedData, src *ExtractItemSource) ([]any, string, error) {
	requested := strings.ToLower(strings.TrimSpace(src.Kind))
	if requested == "" {
		requested = "embedded_json"
	}
	sourceFilter := strings.ToLower(strings.TrimSpace(src.JSONSource))
	var elements []any
	sourceMatched := false
	for _, ed := range embedded {
		if !itemsFromSourceMatches(ed.Kind, requested) {
			continue
		}
		if sourceFilter != "" {
			hay := strings.ToLower(ed.Kind + " " + ed.ID + " " + ed.Source)
			if !strings.Contains(hay, sourceFilter) {
				continue
			}
		}
		sourceMatched = true
		val, ok := extractJSONPath(ed.Data, src.Path)
		if !ok {
			continue
		}
		arr, isArr := asAnySlice(val)
		if !isArr {
			return nil, "", &KiteError{
				Code:    ErrCodeInvalidArg,
				Message: fmt.Sprintf("extract: items_from path %q is not an array", src.Path),
			}
		}
		elements = append(elements, arr...)
	}
	if len(elements) == 0 {
		if !sourceMatched {
			return nil, fmt.Sprintf("items_from: no %s source found", requested), nil
		}
		return nil, fmt.Sprintf("items_from: path %q not found in %s source", src.Path, requested), nil
	}
	if src.Filter != "" {
		re, reErr := compileExtractRegex(src.Filter)
		filtered := make([]any, 0, len(elements))
		for _, el := range elements {
			raw, _ := json.Marshal(el)
			s := string(raw)
			if reErr == nil {
				if re.MatchString(s) {
					filtered = append(filtered, el)
				}
			} else if strings.Contains(s, src.Filter) {
				filtered = append(filtered, el)
			}
		}
		elements = filtered
	}
	return elements, "", nil
}
