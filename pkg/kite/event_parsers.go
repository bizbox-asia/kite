package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func parseConsole(raw json.RawMessage) ConsoleEntry {
	var e struct {
		Type       string  `json:"type"`
		Timestamp  float64 `json:"timestamp"`
		StackTrace *struct {
			CallFrames []struct {
				URL          string `json:"url"`
				LineNumber   int    `json:"lineNumber"`
				ColumnNumber int    `json:"columnNumber"`
				FunctionName string `json:"functionName"`
			} `json:"callFrames"`
		} `json:"stackTrace"`
		Args []struct {
			Value       json.RawMessage `json:"value"`
			Description string          `json:"description"`
		} `json:"args"`
	}
	_ = json.Unmarshal(raw, &e)
	parts := make([]string, 0, len(e.Args))
	for _, a := range e.Args {
		parts = append(parts, argText(a.Value, a.Description))
	}
	entry := ConsoleEntry{
		Type:      e.Type,
		Level:     normalizeConsoleLevel(e.Type),
		Text:      strings.Join(parts, " "),
		Timestamp: e.Timestamp,
		Args:      parts,
	}
	if e.StackTrace != nil && len(e.StackTrace.CallFrames) > 0 {
		f := e.StackTrace.CallFrames[0]
		entry.URL = f.URL
		entry.Line = f.LineNumber + 1
		entry.Column = f.ColumnNumber + 1
		var frames []string
		for _, cf := range e.StackTrace.CallFrames {
			name := cf.FunctionName
			if name == "" {
				name = "<anonymous>"
			}
			frames = append(frames, "    at "+name+" ("+cf.URL+")")
		}
		entry.Stack = strings.Join(frames, "\n")
	}
	return entry
}

func argText(value json.RawMessage, desc string) string {
	if len(value) == 0 || string(value) == "null" {
		return desc
	}
	var s string
	if err := json.Unmarshal(value, &s); err == nil {
		return s
	}
	return strings.TrimSpace(string(value))
}

func isTextLikeMIME(mime string) bool {
	m := strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	if m == "" {
		return false
	}
	if strings.HasPrefix(m, "text/") {
		return true
	}
	switch m {
	case "application/json", "application/javascript", "application/x-javascript",
		"application/xml", "application/xhtml+xml", "application/x-www-form-urlencoded",
		"image/svg+xml":
		return true
	}
	return strings.HasSuffix(m, "+json") || strings.HasSuffix(m, "+xml")
}

func normalizeConsoleLevel(t string) string {
	switch strings.ToLower(t) {
	case "error", "assert":
		return "error"
	case "warning", "warn":
		return "warn"
	case "info":
		return "info"
	case "debug":
		return "debug"
	default:
		return "log"
	}
}

func headerValue(headers map[string]string, name string) string {
	for k, v := range headers {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

func parseRequestWillBeSent(raw json.RawMessage) NetworkEntry {
	var e struct {
		RequestID string  `json:"requestId"`
		Type      string  `json:"type"`
		Timestamp float64 `json:"timestamp"`
		WallTime  float64 `json:"wallTime"`
		FrameID   string  `json:"frameId"`
		LoaderID  string  `json:"loaderId"`
		Request   struct {
			Method   string            `json:"method"`
			URL      string            `json:"url"`
			Headers  map[string]string `json:"headers"`
			PostData string            `json:"postData"`
		} `json:"request"`
		RedirectResponse *struct {
			URL        string `json:"url"`
			Status     int    `json:"status"`
			StatusText string `json:"statusText"`
		} `json:"redirectResponse"`
	}
	_ = json.Unmarshal(raw, &e)
	entry := NetworkEntry{
		ID:             e.RequestID,
		Method:         e.Request.Method,
		URL:            e.Request.URL,
		ResourceType:   e.Type,
		RequestHeaders: e.Request.Headers,
		StartedAt:      e.Timestamp,
		WallTime:       e.WallTime,
		PostData:       e.Request.PostData,
		PostDataMime:   headerValue(e.Request.Headers, "Content-Type"),
		FrameID:        e.FrameID,
		LoaderID:       e.LoaderID,
	}
	if e.RedirectResponse != nil {
		entry.Redirects = []RedirectHop{{
			URL:        e.RedirectResponse.URL,
			Status:     e.RedirectResponse.Status,
			StatusText: e.RedirectResponse.StatusText,
		}}
	}
	return entry
}

func parseResponseReceived(raw json.RawMessage) NetworkEntry {
	var e struct {
		RequestID string `json:"requestId"`
		Type      string `json:"type"`
		Response  struct {
			Status            int               `json:"status"`
			StatusText        string            `json:"statusText"`
			URL               string            `json:"url"`
			MimeType          string            `json:"mimeType"`
			Headers           map[string]string `json:"headers"`
			Protocol          string            `json:"protocol"`
			RemoteIPAddress   string            `json:"remoteIPAddress"`
			RemotePort        int               `json:"remotePort"`
			EncodedDataLength float64           `json:"encodedDataLength"`
			FromDiskCache     bool              `json:"fromDiskCache"`
			FromServiceWorker bool              `json:"fromServiceWorker"`
			Timing            *struct {
				RequestTime       float64 `json:"requestTime"`
				ProxyStart        float64 `json:"proxyStart"`
				ProxyEnd          float64 `json:"proxyEnd"`
				DNSStart          float64 `json:"dnsStart"`
				DNSEnd            float64 `json:"dnsEnd"`
				ConnectStart      float64 `json:"connectStart"`
				ConnectEnd        float64 `json:"connectEnd"`
				SSLStart          float64 `json:"sslStart"`
				SSLEnd            float64 `json:"sslEnd"`
				SendStart         float64 `json:"sendStart"`
				SendEnd           float64 `json:"sendEnd"`
				ReceiveHeadersEnd float64 `json:"receiveHeadersEnd"`
			} `json:"timing"`
		} `json:"response"`
	}
	_ = json.Unmarshal(raw, &e)
	r := e.Response
	entry := NetworkEntry{
		ID:                e.RequestID,
		Status:            r.Status,
		StatusText:        r.StatusText,
		URL:               r.URL,
		MimeType:          r.MimeType,
		ResponseHeaders:   r.Headers,
		Protocol:          r.Protocol,
		RemoteIP:          r.RemoteIPAddress,
		RemotePort:        r.RemotePort,
		EncodedDataLength: r.EncodedDataLength,
		FromCache:         r.FromDiskCache || r.FromServiceWorker,
	}
	if r.Timing != nil {
		wait := r.Timing.ReceiveHeadersEnd - r.Timing.SendEnd
		if wait < 0 {
			wait = 0
		}
		entry.Timings = &ResourceTiming{
			RequestTime:       r.Timing.RequestTime,
			ProxyStart:        r.Timing.ProxyStart,
			ProxyEnd:          r.Timing.ProxyEnd,
			DNSStart:          r.Timing.DNSStart,
			DNSEnd:            r.Timing.DNSEnd,
			ConnectStart:      r.Timing.ConnectStart,
			ConnectEnd:        r.Timing.ConnectEnd,
			SSLStart:          r.Timing.SSLStart,
			SSLEnd:            r.Timing.SSLEnd,
			SendStart:         r.Timing.SendStart,
			SendEnd:           r.Timing.SendEnd,
			ReceiveHeadersEnd: r.Timing.ReceiveHeadersEnd,
			WaitMs:            wait,
		}
	}
	return entry
}

func parseLoadingFailed(raw json.RawMessage) NetworkEntry {
	var e struct {
		RequestID     string  `json:"requestId"`
		ErrorText     string  `json:"errorText"`
		BlockedReason string  `json:"blockedReason"`
		Canceled      bool    `json:"canceled"`
		Timestamp     float64 `json:"timestamp"`
	}
	_ = json.Unmarshal(raw, &e)
	return NetworkEntry{
		ID:            e.RequestID,
		Failed:        e.ErrorText,
		BlockedReason: e.BlockedReason,
		Canceled:      e.Canceled,
		FinishedAt:    e.Timestamp,
	}
}

// PageError is one uncaught JavaScript exception or browser log entry.

func parseExceptionThrown(raw json.RawMessage) PageError {
	var e struct {
		Timestamp        float64 `json:"timestamp"`
		ExceptionDetails struct {
			Text         string `json:"text"`
			LineNumber   int    `json:"lineNumber"`
			ColumnNumber int    `json:"columnNumber"`
			URL          string `json:"url"`
			StackTrace   struct {
				CallFrames []struct {
					FunctionName string `json:"functionName"`
					URL          string `json:"url"`
					LineNumber   int    `json:"lineNumber"`
					ColumnNumber int    `json:"columnNumber"`
				} `json:"callFrames"`
			} `json:"stackTrace"`
			Exception *struct {
				Type        string `json:"type"`
				Subtype     string `json:"subtype"`
				ClassName   string `json:"className"`
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	_ = json.Unmarshal(raw, &e)
	d := e.ExceptionDetails
	desc := ""
	if d.Exception != nil {
		desc = d.Exception.Description
	}
	text := strings.TrimSpace(d.Text)
	if desc != "" {
		first := desc
		if i := strings.IndexByte(first, '\n'); i >= 0 {
			first = first[:i]
		}
		if text != "" && !strings.Contains(first, text) {
			text = text + " " + first
		} else {
			text = first
		}
	}
	if text == "" {
		text = "Uncaught exception"
	}
	url := d.URL
	if url == "" && len(d.StackTrace.CallFrames) > 0 {
		url = d.StackTrace.CallFrames[0].URL
	}
	stack := desc
	if stack == "" && len(d.StackTrace.CallFrames) > 0 {
		frames := make([]string, 0, len(d.StackTrace.CallFrames))
		for _, f := range d.StackTrace.CallFrames {
			name := f.FunctionName
			if name == "" {
				name = "<anonymous>"
			}
			frames = append(frames, fmt.Sprintf("    at %s (%s:%d:%d)", name, f.URL, f.LineNumber+1, f.ColumnNumber+1))
		}
		stack = strings.Join(frames, "\n")
	}
	return PageError{
		Kind:      "exception",
		Source:    "js",
		Level:     "error",
		Text:      text,
		URL:       url,
		Line:      d.LineNumber + 1,
		Column:    d.ColumnNumber + 1,
		Stack:     stack,
		Timestamp: e.Timestamp,
	}
}

// parseLogEntryAdded converts a CDP Log.entryAdded payload into a PageError.
// Log entries already carry their own coordinates (0 means unspecified).
func parseLogEntryAdded(raw json.RawMessage) PageError {
	var e struct {
		Entry struct {
			Source         string  `json:"source"`
			Level          string  `json:"level"`
			Text           string  `json:"text"`
			URL            string  `json:"url"`
			LineNumber     int     `json:"lineNumber"`
			ColumnNumber   int     `json:"columnNumber"`
			Timestamp      float64 `json:"timestamp"`
			NetworkRequest string  `json:"networkRequestId"`
		} `json:"entry"`
	}
	_ = json.Unmarshal(raw, &e)
	return PageError{
		Kind:      "log",
		Source:    e.Entry.Source,
		Level:     e.Entry.Level,
		Text:      e.Entry.Text,
		URL:       e.Entry.URL,
		Line:      e.Entry.LineNumber,
		Column:    e.Entry.ColumnNumber,
		Timestamp: e.Entry.Timestamp,
	}
}

// runtimeFreeCaptureScript captures console messages, uncaught errors, and
// unhandled promise rejections inside the page without enabling CDP Runtime.
const runtimeFreeCaptureScript = `(() => {
  if (window.__kite_rf_installed) return;
  Object.defineProperty(window, '__kite_rf_installed', { value: true, configurable: false });
  const buf = { console: [], errors: [] };
  Object.defineProperty(window, '__kite_rf_buf', { value: buf, configurable: false });
  const push = (arr, item) => {
    arr.push(item);
    if (arr.length > 200) arr.shift();
  };
  const fmt = (v) => {
    if (typeof v === 'string') return v;
    if (v instanceof Error) return v.message || String(v);
    try { return JSON.stringify(v); } catch (e) { return String(v); }
  };
  for (const [m, typ] of [['log','log'],['info','info'],['debug','debug'],['warn','warning'],['error','error']]) {
    const orig = console[m];
    if (typeof orig !== 'function') continue;
    console[m] = function(...args) {
      try {
        push(buf.console, { type: typ, text: args.map(fmt).join(' '), ts: Date.now() });
      } catch (e) {}
      return orig.apply(this, args);
    };
  }
  window.addEventListener('error', (e) => {
    try {
      push(buf.errors, {
        kind: 'exception',
        source: 'javascript',
        level: 'error',
        text: e.message || (e.error && e.error.message) || 'Uncaught error',
        url: e.filename || '',
        line: e.lineno || 0,
        column: e.colno || 0,
        ts: Date.now()
      });
    } catch (_) {}
  });
  window.addEventListener('unhandledrejection', (e) => {
    try {
      const r = e.reason;
      push(buf.errors, {
        kind: 'exception',
        source: 'javascript',
        level: 'error',
        text: (r && r.message) ? r.message : ('Unhandled rejection: ' + fmt(r)),
        ts: Date.now()
      });
    } catch (_) {}
  });
})();`

// CollectConsoleAndErrors drains console messages and page errors captured by
// the runtime-free init script into Browser's event log. It is a no-op when
// RuntimeEvents are enabled (since CDP delivers those events directly).
func (p *Page) CollectConsoleAndErrors(ctx context.Context) error {
	if p == nil || p.b == nil || p.b.runtimeEvents {
		return nil
	}
	v, err := p.Eval(ctx, `() => {
		const buf = window.__kite_rf_buf;
		if (!buf) return { console: [], errors: [] };
		const out = { console: buf.console.splice(0), errors: buf.errors.splice(0) };
		return out;
	}`)
	if err != nil {
		return err
	}
	var drained struct {
		Console []struct {
			Type string  `json:"type"`
			Text string  `json:"text"`
			TS   float64 `json:"ts"`
		} `json:"console"`
		Errors []struct {
			Kind   string  `json:"kind"`
			Source string  `json:"source"`
			Level  string  `json:"level"`
			Text   string  `json:"text"`
			URL    string  `json:"url"`
			Line   int     `json:"line"`
			Column int     `json:"column"`
			TS     float64 `json:"ts"`
		} `json:"errors"`
	}
	if err := v.Unmarshal(&drained); err != nil {
		return err
	}
	for _, c := range drained.Console {
		p.b.log.AddConsole(ConsoleEntry{
			Type:      c.Type,
			Text:      c.Text,
			Timestamp: c.TS,
			TargetID:  p.TargetID,
			SessionID: p.SessionID,
		})
	}
	for _, e := range drained.Errors {
		p.b.log.AddError(PageError{
			Kind:      e.Kind,
			Source:    e.Source,
			Level:     e.Level,
			Text:      e.Text,
			URL:       e.URL,
			Line:      e.Line,
			Column:    e.Column,
			Timestamp: e.TS,
			TargetID:  p.TargetID,
			SessionID: p.SessionID,
		})
	}
	return nil
}
