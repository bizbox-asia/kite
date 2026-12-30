package mcp

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func isSensitiveHeader(k string) bool {
	return strings.EqualFold(k, "authorization") ||
		strings.EqualFold(k, "proxy-authorization") ||
		strings.EqualFold(k, "cookie") ||
		strings.EqualFold(k, "set-cookie") ||
		strings.EqualFold(k, "x-api-key") ||
		strings.EqualFold(k, "x-auth-token") ||
		strings.EqualFold(k, "x-access-token")
}

func redactHeaders(h map[string]string) map[string]string {
	if len(h) == 0 {
		return h
	}
	out := make(map[string]string, len(h))
	for k, v := range h {
		if isSensitiveHeader(k) {
			out[k] = "[redacted]"
		} else {
			out[k] = kite.RedactSecrets(v)
		}
	}
	return out
}

func isTextLikeBody(mimeType string, decoded []byte) bool {
	if utf8.Valid(decoded) {
		return true
	}
	m := strings.ToLower(strings.TrimSpace(mimeType))
	return strings.HasPrefix(m, "text/") ||
		strings.Contains(m, "json") ||
		strings.Contains(m, "xml") ||
		strings.Contains(m, "javascript") ||
		strings.Contains(m, "x-www-form-urlencoded")
}

func redactNetworkEntry(e kite.NetworkEntry) kite.NetworkEntry {
	e.URL = kite.RedactSecrets(e.URL)
	e.RequestHeaders = redactHeaders(e.RequestHeaders)
	e.ResponseHeaders = redactHeaders(e.ResponseHeaders)
	e.PostData = kite.RedactSecrets(e.PostData)
	if e.Body != "" {
		if e.BodyBase64 {
			if decoded, err := base64.StdEncoding.DecodeString(e.Body); err == nil {
				if isTextLikeBody(e.MimeType, decoded) {
					orig := string(decoded)
					if red := kite.RedactSecrets(orig); red != orig {
						e.Body = base64.StdEncoding.EncodeToString([]byte(red))
					}
				}
			}
		} else {
			e.Body = kite.RedactSecrets(e.Body)
		}
	}
	for i := range e.Redirects {
		e.Redirects[i].URL = kite.RedactSecrets(e.Redirects[i].URL)
	}
	e.Failed = kite.RedactSecrets(e.Failed)
	return e
}

func redactConsoleEntry(e kite.ConsoleEntry) kite.ConsoleEntry {
	e.Text = kite.RedactSecrets(e.Text)
	e.URL = kite.RedactSecrets(e.URL)
	e.Stack = kite.RedactSecrets(e.Stack)
	if len(e.Args) > 0 {
		args := make([]string, len(e.Args))
		for i, a := range e.Args {
			args[i] = kite.RedactSecrets(a)
		}
		e.Args = args
	}
	return e
}

func redactPageError(e kite.PageError) kite.PageError {
	e.Text = kite.RedactSecrets(e.Text)
	e.URL = kite.RedactSecrets(e.URL)
	e.Stack = kite.RedactSecrets(e.Stack)
	return e
}

func redactWebSocketFrame(f kite.WebSocketFrame) kite.WebSocketFrame {
	f.URL = kite.RedactSecrets(f.URL)
	f.Payload = kite.RedactSecrets(f.Payload)
	return f
}

func redactObserveResult(bundle *kite.ObserveResult) {
	if bundle == nil {
		return
	}
	for i := range bundle.Console {
		bundle.Console[i] = redactConsoleEntry(bundle.Console[i])
	}
	for i := range bundle.Errors {
		bundle.Errors[i] = redactPageError(bundle.Errors[i])
	}
	for i := range bundle.Network {
		bundle.Network[i] = redactNetworkEntry(bundle.Network[i])
	}
	for i := range bundle.WebSockets {
		bundle.WebSockets[i] = redactWebSocketFrame(bundle.WebSockets[i])
	}
	for i := range bundle.Dialogs {
		bundle.Dialogs[i].Message = kite.RedactSecrets(bundle.Dialogs[i].Message)
		bundle.Dialogs[i].DefaultPrompt = kite.RedactSecrets(bundle.Dialogs[i].DefaultPrompt)
		bundle.Dialogs[i].URL = kite.RedactSecrets(bundle.Dialogs[i].URL)
	}
}

func redactExtractResult(res *kite.ExtractResult, includeSecrets bool) {
	if res == nil || includeSecrets {
		return
	}
	for fi := range res.Forms {
		for ci := range res.Forms[fi].Fields {
			if res.Forms[fi].Fields[ci].Type == "password" && res.Forms[fi].Fields[ci].Value != "" {
				res.Forms[fi].Fields[ci].Value = "[redacted]"
			}
		}
	}
	for ei := range res.Embedded {
		res.Embedded[ei].Data = kite.RedactJSONSecrets(res.Embedded[ei].Data)
	}
	for i := range res.Items {
		if m, ok := redactAnySecrets(kite.RedactJSONSecrets(res.Items[i])).(map[string]any); ok {
			res.Items[i] = m
		}
	}
	if res.Shape != nil {
		res.Shape = redactAnySecrets(kite.RedactJSONSecrets(res.Shape))
	}
}

func redactAnySecrets(v any) any {
	switch tv := v.(type) {
	case string:
		return kite.RedactSecrets(tv)
	case []any:
		out := make([]any, len(tv))
		for i, el := range tv {
			out[i] = redactAnySecrets(el)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(tv))
		for k, val := range tv {
			out[k] = redactAnySecrets(val)
		}
		return out
	default:
		return v
	}
}

func redactSchemaOrgResult(res *kite.SchemaOrgResult, includeSecrets bool) (any, []byte, error) {
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	if includeSecrets {
		return res, b, nil
	}
	var generic any
	if err := json.Unmarshal(b, &generic); err != nil {
		return nil, nil, err
	}
	redacted := redactAnySecrets(kite.RedactJSONSecrets(generic))
	rb, err := json.MarshalIndent(redacted, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return redacted, rb, nil
}
