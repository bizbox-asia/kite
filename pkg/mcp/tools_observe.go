package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

var bearerOrKeyRE = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._\-]+|\b(?:ghp|gho|github_pat|sk-live|sk-test|sk)-[A-Za-z0-9_\-]{6,}`)

func redactTelemetryText(s string) string {
	return bearerOrKeyRE.ReplaceAllString(s, "[redacted]")
}

func redactHeaders(h map[string]string) map[string]string {
	if len(h) == 0 {
		return h
	}
	out := make(map[string]string, len(h))
	for k, v := range h {
		switch strings.ToLower(k) {
		case "authorization", "proxy-authorization", "cookie", "set-cookie", "x-api-key", "x-auth-token", "x-access-token":
			out[k] = "[redacted]"
		default:
			out[k] = v
		}
	}
	return out
}

func redactNetworkEntry(e kite.NetworkEntry) kite.NetworkEntry {
	e.RequestHeaders = redactHeaders(e.RequestHeaders)
	e.ResponseHeaders = redactHeaders(e.ResponseHeaders)
	if e.PostData != "" {
		e.PostData = redactTelemetryText(e.PostData)
	}
	return e
}

// callExtraObserve handles page observation tools: list_frames, wait, read,
// grep, get_html, list_console_messages, list_network_requests,
// get_network_request.
func (s *Server) callExtraObserve(ctx context.Context, name string, args map[string]any) (ToolResult, bool, *rpcError) {
	switch name {
	case "list_frames":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		frames, err := p.Frames(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		return jsonText(frames), true, nil

	case "wait":
		selector, _ := args["selector"].(string)
		text, _ := args["text"].(string)
		state, _ := args["state"].(string)
		js, _ := args["js"].(string)
		urlArg, _ := args["url"].(string)
		frame, _ := args["frame"].(string)
		networkIdle, _ := args["network_idle"].(bool)
		networkURL, _ := args["network_url"].(string)
		networkMethod, _ := args["network_method"].(string)
		networkStatus := 0
		if st, ok := numberArg(args, "network_status"); ok {
			networkStatus = int(st)
		}
		idleDur := 300 * time.Millisecond
		if ms, ok := numberArg(args, "idle_ms"); ok && ms > 0 {
			idleDur = time.Duration(ms) * time.Millisecond
		}
		textHidden, _ := args["text_hidden"].(bool)
		timeout := 30 * time.Second
		if ms, ok := numberArg(args, "timeout_ms"); ok && ms > 0 {
			timeout = time.Duration(ms) * time.Millisecond
		}
		hasNetworkMatch := networkURL != "" || networkMethod != "" || networkStatus != 0
		if raw, ok := args["time"]; ok && raw != nil {
			secs, isNum := numberArg(args, "time")
			if !isNum {
				return toolError(errors.New("wait: time must be a number")), true, nil
			}
			if selector != "" || text != "" || state != "" || textHidden || js != "" || urlArg != "" || frame != "" || networkIdle || hasNetworkMatch {
				return toolError(errors.New("wait: time cannot be combined with other conditions")), true, nil
			}
			d := time.Duration(secs * float64(time.Second))
			if d < 0 {
				return toolError(errors.New("wait: time must be >= 0")), true, nil
			}
			if err := kite.Sleep(ctx, d); err != nil {
				return toolError(err), true, nil
			}
			return toolText(fmt.Sprintf("Waited %s", d)), true, nil
		}
		if selector == "" && text == "" && state == "" && !textHidden && js == "" && urlArg == "" && frame == "" && !networkIdle && !hasNetworkMatch {
			return toolError(errors.New("wait requires selector, text, state, js, network_idle, network_url, url or text_hidden")), true, nil
		}
		if state != "" && selector == "" {
			return toolError(errors.New("wait: state requires selector")), true, nil
		}
		if textHidden && text == "" {
			return toolError(errors.New("wait: text_hidden requires text")), true, nil
		}
		if selector != "" || text != "" || state != "" || textHidden || js != "" || urlArg != "" || frame != "" {
			p, err := s.currentPage(ctx)
			if err != nil {
				return toolError(err), true, nil
			}
			if err := p.Wait(ctx, kite.WaitOptions{
				Selector:   selector,
				State:      state,
				Text:       text,
				TextHidden: textHidden,
				URL:        urlArg,
				Frame:      frame,
				JS:         js,
				Timeout:    timeout,
			}); err != nil {
				return toolError(err), true, nil
			}
		}
		if hasNetworkMatch {
			p, err := s.currentPage(ctx)
			if err != nil {
				return toolError(err), true, nil
			}
			if _, err := p.WaitForNetwork(ctx, kite.NetworkMatchOptions{
				URLContains: networkURL,
				Method:      networkMethod,
				Status:      networkStatus,
			}, timeout); err != nil {
				return toolError(err), true, nil
			}
		}
		if networkIdle {
			b, err := s.ensureBrowser(ctx)
			if err != nil {
				return toolError(err), true, nil
			}
			s.mu.Lock()
			cur := s.page
			s.mu.Unlock()
			if cur != nil {
				if err := cur.WaitNetworkIdle(ctx, idleDur, timeout); err != nil {
					return toolError(err), true, nil
				}
			} else if err := b.WaitNetworkIdle(ctx, idleDur, timeout); err != nil {
				return toolError(err), true, nil
			}
		}
		return toolText("Wait succeeded"), true, nil

	case "read":
		selector, _ := args["selector"].(string)
		offset := 0
		if raw, ok := args["offset"]; ok && raw != nil {
			n, isNum := numberArg(args, "offset")
			if !isNum {
				return toolError(errors.New("read: offset must be a number")), true, nil
			}
			if n < 0 {
				return toolError(fmt.Errorf("read: offset must be >= 0, got %d", int(n))), true, nil
			}
			offset = int(n)
		}
		maxChars := 0
		if raw, ok := args["max_chars"]; ok && raw != nil {
			n, isNum := numberArg(args, "max_chars")
			if !isNum {
				return toolError(errors.New("read: max_chars must be a number")), true, nil
			}
			if n < 0 {
				return toolError(fmt.Errorf("read: max_chars must be >= 0, got %d", int(n))), true, nil
			}
			maxChars = int(n)
		}
		maxInline := 65536
		if raw, ok := args["max_inline"]; ok && raw != nil {
			n, isNum := numberArg(args, "max_inline")
			if !isNum {
				return toolError(errors.New("read: max_inline must be a number > 0")), true, nil
			}
			if n <= 0 {
				return toolError(errors.New("read: max_inline must be > 0")), true, nil
			}
			maxInline = int(n)
		}
		closedDetails, _ := args["closed_details"].(string)
		if raw, ok := args["closed_details"]; ok && raw != nil {
			str, isString := raw.(string)
			if !isString {
				return toolError(errors.New("read: closed_details must be a string")), true, nil
			}
			closedDetails = str
		}
		includeHidden, _ := args["include_hidden"].(bool)
		if raw, ok := args["include_hidden"]; ok && raw != nil {
			v, isBool := raw.(bool)
			if !isBool {
				return toolError(errors.New("read: include_hidden must be a boolean")), true, nil
			}
			includeHidden = v
		}
		saveTo, _ := args["save_to"].(string)
		frameArg, _ := args["frame"].(string)
		modeArg, _ := args["mode"].(string)
		metadata, _ := args["metadata"].(bool)
		withRefs, _ := args["with_refs"].(bool)
		diffArg, _ := args["diff"].(bool)
		waitMs := 0
		if n, ok := numberArg(args, "wait_ms"); ok {
			waitMs = int(n)
		}
		scrollSteps := 0
		if n, ok := numberArg(args, "scroll_steps"); ok {
			scrollSteps = int(n)
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		full, err := p.Read(ctx, kite.ReadOptions{
			Selector:      selector,
			ClosedDetails: closedDetails,
			IncludeHidden: includeHidden,
			Frame:         frameArg,
			Mode:          modeArg,
			Metadata:      metadata,
			WithRefs:      withRefs,
			Diff:          diffArg,
			WaitMs:        waitMs,
			ScrollSteps:   scrollSteps,
		})
		if err != nil {
			return toolError(err), true, nil
		}
		policy := s.pathPolicy()
		if saveTo != "" {
			path, err := policy.WriteFile(saveTo, []byte(full))
			if err != nil {
				return toolError(err), true, nil
			}
			return toolText(fmt.Sprintf("Saved read to %s (%d bytes)", path, len(full))), true, nil
		}
		if len(full) > maxInline {
			autoRel := fmt.Sprintf("reads/read-%d.md", time.Now().UnixNano())
			path, err := policy.WriteFile(autoRel, []byte(full))
			if err != nil {
				return toolError(err), true, nil
			}
			previewMax := maxChars
			if previewMax == 0 {
				previewMax = 4000
			}
			preview, err := p.Read(ctx, kite.ReadOptions{
				Selector:      selector,
				Offset:        offset,
				MaxChars:      previewMax,
				ClosedDetails: closedDetails,
				IncludeHidden: includeHidden,
				Frame:         frameArg,
				Mode:          modeArg,
				Metadata:      metadata,
				WithRefs:      withRefs,
			})
			if err != nil {
				return toolError(err), true, nil
			}
			return toolText(fmt.Sprintf("Saved to %s (%d bytes)\n\n%s", path, len(full), preview)), true, nil
		}
		md, err := p.Read(ctx, kite.ReadOptions{
			Selector:      selector,
			Offset:        offset,
			MaxChars:      maxChars,
			ClosedDetails: closedDetails,
			IncludeHidden: includeHidden,
			Frame:         frameArg,
			Mode:          modeArg,
			Metadata:      metadata,
			WithRefs:      withRefs,
		})
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText(md), true, nil

	case "extract":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var opts kite.ExtractOptions
		opts.Mode, _ = args["mode"].(string)
		opts.Selector, _ = args["selector"].(string)
		opts.IncludeHidden, _ = args["include_hidden"].(bool)
		if raw, ok := args["fields"]; ok && raw != nil {
			fields, err := decodeArg[map[string]kite.ExtractField](args, "fields")
			if err != nil {
				return toolError(fmt.Errorf("extract: fields: %w", err)), true, nil
			}
			opts.Fields = fields
		}
		res, err := p.Extract(ctx, opts)
		if err != nil {
			return toolError(err), true, nil
		}
		b, mErr := json.Marshal(res)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("extract/extract-%d.json", time.Now().UnixNano()), string(b)), true, nil

	case "grep":
		pattern, err := argString(args, "pattern")
		if err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var opts kite.GrepOptions
		opts.Over, _ = args["over"].(string)
		opts.Regex, _ = args["regex"].(bool)
		if lim, ok := numberArg(args, "limit"); ok {
			opts.Limit = int(lim)
		}
		if ctxLines, ok := numberArg(args, "context"); ok {
			opts.Context = int(ctxLines)
		}
		opts.CaseSensitive, _ = args["case_sensitive"].(bool)
		opts.Frame, _ = args["frame"].(string)
		lines, err := p.Grep(ctx, pattern, opts)
		if err != nil {
			return toolError(err), true, nil
		}
		b, mErr := json.Marshal(lines)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("grep/grep-%d.json", time.Now().UnixNano()), string(b)), true, nil

	case "get_html":
		ref, _ := args["ref"].(string)
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		html, err := p.GetHTML(ctx, ref)
		if err != nil {
			return toolError(err), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("html/page-%d.html", time.Now().UnixNano()), html), true, nil

	case "list_console_messages":
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var levels []string
		if raw, ok := args["levels"]; ok && raw != nil {
			levels, err = decodeArg[[]string](args, "levels")
			if err != nil {
				return toolError(err), true, nil
			}
		}
		type consoleResult struct {
			RuntimeEventsEnabled bool                `json:"runtime_events_enabled"`
			Messages             []kite.ConsoleEntry `json:"messages"`
			Errors               []kite.PageError    `json:"errors"`
			Warning              string              `json:"warning,omitempty"`
		}
		out := consoleResult{
			RuntimeEventsEnabled: b.RuntimeEventsEnabled(),
			Messages:             make([]kite.ConsoleEntry, 0),
			Errors:               make([]kite.PageError, 0),
		}
		if !out.RuntimeEventsEnabled {
			s.mu.Lock()
			pg := s.page
			s.mu.Unlock()
			if pg != nil {
				_ = pg.CollectConsoleAndErrors(ctx)
			}
		}
		want := make(map[string]bool, len(levels))
		for _, l := range levels {
			want[strings.ToLower(l)] = true
		}
		match := func(level string) bool {
			return len(want) == 0 || want[strings.ToLower(level)]
		}
		for _, m := range b.Console() {
			if match(m.Type) {
				if !s.opts.IncludeSecrets {
					m.Text = redactTelemetryText(m.Text)
					if len(m.Args) > 0 {
						redacted := make([]string, len(m.Args))
						for i, a := range m.Args {
							redacted[i] = redactTelemetryText(a)
						}
						m.Args = redacted
					}
				}
				out.Messages = append(out.Messages, m)
			}
		}
		for _, e := range b.Errors() {
			if match(e.Level) {
				if !s.opts.IncludeSecrets {
					e.Text = redactTelemetryText(e.Text)
				}
				out.Errors = append(out.Errors, e)
			}
		}
		jb, mErr := json.Marshal(out)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("console/console-%d.json", time.Now().UnixNano()), string(jb)), true, nil

	case "observe":
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var sinceSeq int64
		if n, ok := numberArg(args, "since_seq"); ok && n > 0 {
			sinceSeq = int64(n)
		}
		clearLogs, _ := args["clear"].(bool)
		bundle := b.Observe(sinceSeq, clearLogs)
		if !s.opts.IncludeSecrets {
			for i := range bundle.Console {
				bundle.Console[i].Text = kite.RedactSecrets(bundle.Console[i].Text)
			}
			for i := range bundle.Errors {
				bundle.Errors[i].Text = kite.RedactSecrets(bundle.Errors[i].Text)
				bundle.Errors[i].URL = kite.RedactSecrets(bundle.Errors[i].URL)
			}
			for i := range bundle.Network {
				bundle.Network[i].URL = kite.RedactSecrets(bundle.Network[i].URL)
			}
			for i := range bundle.WebSockets {
				bundle.WebSockets[i].URL = kite.RedactSecrets(bundle.WebSockets[i].URL)
				bundle.WebSockets[i].Payload = kite.RedactSecrets(bundle.WebSockets[i].Payload)
			}
			for i := range bundle.Dialogs {
				bundle.Dialogs[i].Message = kite.RedactSecrets(bundle.Dialogs[i].Message)
				bundle.Dialogs[i].DefaultPrompt = kite.RedactSecrets(bundle.Dialogs[i].DefaultPrompt)
			}
		}
		jb, mErr := json.Marshal(bundle)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("observe/observe-%d.json", time.Now().UnixNano()), string(jb)), true, nil

	case "list_network_requests":
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		typ := stringOr(args, "type", "http")
		var sinceSeq int64
		if n, ok := numberArg(args, "since_seq"); ok && n > 0 {
			sinceSeq = int64(n)
		}
		if typ == "websocket" {
			ws := b.WebSockets()
			if sinceSeq > 0 {
				filtered := ws[:0]
				for _, f := range ws {
					if f.Seq > sinceSeq {
						filtered = append(filtered, f)
					}
				}
				ws = filtered
			}
			if !s.opts.IncludeSecrets {
				for i := range ws {
					ws[i].URL = kite.RedactSecrets(ws[i].URL)
					ws[i].Payload = kite.RedactSecrets(ws[i].Payload)
				}
			}
			jb, mErr := json.Marshal(ws)
			if mErr != nil {
				return toolError(mErr), true, nil
			}
			return s.deliverTextOutput(args, fmt.Sprintf("network/ws-%d.json", time.Now().UnixNano()), string(jb)), true, nil
		}
		entries := b.NetworkSince(sinceSeq)
		urlContains := stringArg(args, "url_contains")
		methodFilter := stringArg(args, "method")
		rtFilter := stringArg(args, "resource_type")
		statusFilter := 0
		if st, ok := numberArg(args, "status"); ok {
			statusFilter = int(st)
		}
		if urlContains != "" || methodFilter != "" || rtFilter != "" || statusFilter != 0 {
			filtered := entries[:0]
			for _, e := range entries {
				if urlContains != "" && !strings.Contains(e.URL, urlContains) {
					continue
				}
				if methodFilter != "" && !strings.EqualFold(e.Method, methodFilter) {
					continue
				}
				if rtFilter != "" && !strings.EqualFold(e.ResourceType, rtFilter) {
					continue
				}
				if statusFilter != 0 && e.Status != statusFilter {
					continue
				}
				filtered = append(filtered, e)
			}
			entries = filtered
		}
		if lim, ok := numberArg(args, "limit"); ok && lim > 0 && int(lim) < len(entries) {
			entries = entries[len(entries)-int(lim):]
		}
		if !s.opts.IncludeSecrets {
			for i := range entries {
				entries[i] = redactNetworkEntry(entries[i])
			}
		}
		if clearFlag, _ := args["clear"].(bool); clearFlag {
			b.ResetEvents()
		}
		if typ == "all" {
			payload := map[string]any{
				"http":      entries,
				"websocket": b.WebSockets(),
			}
			jb, mErr := json.Marshal(payload)
			if mErr != nil {
				return toolError(mErr), true, nil
			}
			return s.deliverTextOutput(args, fmt.Sprintf("network/all-%d.json", time.Now().UnixNano()), string(jb)), true, nil
		}
		jb, mErr := json.Marshal(entries)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("network/requests-%d.json", time.Now().UnixNano()), string(jb)), true, nil

	case "get_network_request":
		id, err := argString(args, "id")
		if err != nil {
			return toolError(err), true, nil
		}
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		entry, ok := b.NetworkRequest(id)
		if !ok {
			return toolError(fmt.Errorf("unknown request id %s", id)), true, nil
		}
		if wantBody, _ := args["body"].(bool); wantBody || stringArg(args, "body_path") != "" {
			body, b64, err := b.NetworkRequestBody(ctx, id)
			if err != nil {
				return toolError(err), true, nil
			}
			entry.Body = body
			entry.BodyBase64 = b64
		}
		if !s.opts.IncludeSecrets {
			entry = redactNetworkEntry(entry)
		}
		if bodyPath := stringArg(args, "body_path"); bodyPath != "" {
			saved, err := s.pathPolicy().WriteFile(bodyPath, []byte(entry.Body))
			if err != nil {
				return toolError(err), true, nil
			}
			return toolText(fmt.Sprintf("Saved response body (%d bytes) to %s", len(entry.Body), saved)), true, nil
		}
		jb, mErr := json.Marshal(entry)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("network/request-%d.json", time.Now().UnixNano()), string(jb)), true, nil

	case "fingerprint_report":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		rep, err := p.FingerprintReport(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		jb, mErr := json.Marshal(rep)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("stealth/fingerprint-%d.json", time.Now().UnixNano()), string(jb)), true, nil

	case "check_challenge":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		rep, err := p.HandleChallenge(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		result := jsonText(rep)
		result.StructuredContent = rep
		return result, true, nil

	case "web_vitals":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		vitals, err := p.WebVitals(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		result := jsonText(vitals)
		result.StructuredContent = vitals
		return result, true, nil

	}
	return ToolResult{}, false, nil
}
