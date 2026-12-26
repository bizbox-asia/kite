package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func redactTelemetryText(s string) string {
	return kite.RedactSecrets(s)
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
			out[k] = kite.RedactSecrets(v)
		}
	}
	return out
}

func isTextLikeBody(mimeType string, decoded []byte) bool {
	m := strings.ToLower(strings.TrimSpace(mimeType))
	if m == "" {
		return utf8.Valid(decoded)
	}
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
					e.Body = base64.StdEncoding.EncodeToString([]byte(kite.RedactSecrets(string(decoded))))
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

type networkEntryOutput struct {
	kite.NetworkEntry
	Enabled      bool   `json:"enabled"`
	Dropped      uint64 `json:"dropped"`
	BodyCapture  string `json:"body_capture"`
	MaxBodyBytes int    `json:"max_body_bytes"`
}

type webSocketFrameOutput struct {
	kite.WebSocketFrame
	Enabled      bool   `json:"enabled"`
	Dropped      uint64 `json:"dropped"`
	BodyCapture  string `json:"body_capture"`
	MaxBodyBytes int    `json:"max_body_bytes"`
}

func networkCaptureMeta(b *kite.Browser) (enabled bool, dropped uint64, maxBodyBytes int) {
	if b == nil {
		return false, 0, 0
	}
	return b.BodyCaptureEnabled(), b.BodyCaptureDropped(), b.MaxBodyBytes()
}

func wrapNetworkEntries(b *kite.Browser, entries []kite.NetworkEntry) []networkEntryOutput {
	enabled, dropped, maxBodyBytes := networkCaptureMeta(b)
	out := make([]networkEntryOutput, 0, len(entries))
	for _, e := range entries {
		status := e.BodyCaptureStatus
		if status == "" {
			if enabled {
				status = "pending"
			} else {
				status = "disabled"
			}
		}
		out = append(out, networkEntryOutput{
			NetworkEntry: e,
			Enabled:      enabled,
			Dropped:      dropped,
			BodyCapture:  status,
			MaxBodyBytes: maxBodyBytes,
		})
	}
	return out
}

func wrapWebSocketFrames(b *kite.Browser, frames []kite.WebSocketFrame) []webSocketFrameOutput {
	enabled, dropped, maxBodyBytes := networkCaptureMeta(b)
	status := "disabled"
	if enabled {
		status = "not_applicable"
	}
	out := make([]webSocketFrameOutput, 0, len(frames))
	for _, f := range frames {
		out = append(out, webSocketFrameOutput{
			WebSocketFrame: f,
			Enabled:        enabled,
			Dropped:        dropped,
			BodyCapture:    status,
			MaxBodyBytes:   maxBodyBytes,
		})
	}
	return out
}

func trimTail[T any](items []T, limit int) []T {
	if limit > 0 && len(items) > limit {
		return items[len(items)-limit:]
	}
	return items
}

func filterWebSocketFrames(frames []kite.WebSocketFrame, sinceSeq int64, urlContains string) []kite.WebSocketFrame {
	out := make([]kite.WebSocketFrame, 0, len(frames))
	for _, f := range frames {
		if sinceSeq > 0 && f.Seq <= sinceSeq {
			continue
		}
		if urlContains != "" && !strings.Contains(f.URL, urlContains) {
			continue
		}
		out = append(out, f)
	}
	return out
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
			if !isNum || n < 1 || n > 4194304 {
				return toolError(errors.New("read: max_inline must be between 1 and 4194304")), true, nil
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
		metadataFormat, _ := args["metadata_format"].(string)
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
			Selector:       selector,
			ClosedDetails:  closedDetails,
			IncludeHidden:  includeHidden,
			Frame:          frameArg,
			Mode:           modeArg,
			Metadata:       metadata,
			MetadataFormat: metadataFormat,
			WithRefs:       withRefs,
			Diff:           diffArg,
			WaitMs:         waitMs,
			ScrollSteps:    scrollSteps,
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
			res := toolText(fmt.Sprintf("Saved read to %s (%d bytes)", path, len(full)))
			res.StructuredContent = map[string]any{"saved_to": path, "bytes": len(full)}
			return res, true, nil
		}
		chunk := kite.PaginateRead(full, offset, maxChars)
		if len(chunk) > maxInline {
			autoRel := fmt.Sprintf("reads/read-%d.md", time.Now().UnixNano())
			path, err := policy.WriteFile(autoRel, []byte(full))
			if err != nil {
				return toolError(err), true, nil
			}
			previewMax := maxChars
			if previewMax == 0 {
				previewMax = 4000
			}
			preview := kite.PaginateRead(full, offset, previewMax)
			res := toolText(fmt.Sprintf("Saved to %s (%d bytes)\n\n%s", path, len(full), preview))
			res.StructuredContent = map[string]any{
				"saved_to":  path,
				"bytes":     len(full),
				"truncated": true,
				"preview":   preview,
			}
			return res, true, nil
		}
		res := toolText(chunk)
		sc := map[string]any{"markdown": chunk}
		if structured, _ := args["structured"].(bool); structured {
			if lr, lErr := p.ReadStructured(ctx, kite.LoadOptions{
				IncludeMetadata:   true,
				IncludeTables:     true,
				IncludePagination: true,
			}); lErr == nil {
				sc["metadata"] = lr.Metadata
				if lr.Metadata != nil {
					sc["jsonld"] = lr.Metadata.JSONLD
				}
				if lr.Extract != nil {
					sc["tables"] = lr.Extract.Tables
				}
				if exDisc, dErr := p.Extract(ctx, kite.ExtractOptions{Mode: "links"}); dErr == nil {
					sc["links"] = exDisc.Links
				}
				sc["pagination"] = lr.Pagination
			}
		}
		res.StructuredContent = sc
		return res, true, nil

	case "extract":
		if schemaRef, _ := args["schema_ref"].(string); schemaRef != "" {
			if err := validateSchemaName(schemaRef); err != nil {
				return toolError(err), true, nil
			}
			rawSchema, _, err := s.pathPolicy().ReadFile("extract-schemas/" + schemaRef + ".json")
			if err != nil {
				return toolError(err), true, nil
			}
			var saved map[string]any
			if err := json.Unmarshal(rawSchema, &saved); err != nil {
				return toolError(err), true, nil
			}
			for k, v := range saved {
				if _, exists := args[k]; !exists {
					args[k] = v
				}
			}
		}
		if saveAs, _ := args["save_schema_as"].(string); saveAs != "" {
			if err := validateSchemaName(saveAs); err != nil {
				return toolError(err), true, nil
			}
			tpl := map[string]any{}
			for _, k := range []string{"mode", "selector", "fields", "output_schema", "dedupe_by"} {
				if v, ok := args[k]; ok && v != nil {
					tpl[k] = v
				}
			}
			tb, _ := json.MarshalIndent(tpl, "", "  ")
			if _, err := s.pathPolicy().WriteFile("extract-schemas/"+saveAs+".json", tb); err != nil {
				return toolError(err), true, nil
			}
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		opts, err := parseExtractOptions(args)
		if err != nil {
			return toolError(err), true, nil
		}
		var res kite.ExtractResult
		if rawPg, ok := args["pagination"]; ok && rawPg != nil {
			pgMap, pgErr := decodeArg[map[string]any](args, "pagination")
			if pgErr != nil {
				return toolError(fmt.Errorf("extract: pagination: %w", pgErr)), true, nil
			}
			var pgOpts kite.PaginationOptions
			pgOpts.NextSelector, _ = pgMap["next_selector"].(string)
			pgOpts.RelNext, _ = pgMap["rel_next"].(bool)
			if mp, ok := numberArg(pgMap, "max_pages"); ok {
				pgOpts.MaxPages = int(mp)
			}
			if wm, ok := numberArg(pgMap, "wait_ms"); ok {
				pgOpts.WaitMs = int(wm)
			}
			if ss, ok := numberArg(pgMap, "scroll_steps"); ok {
				pgOpts.ScrollSteps = int(ss)
			}
			if b, ok := pgMap["stop_when_empty"].(bool); ok {
				pgOpts.StopWhenEmpty = &b
			}
			if b, ok := pgMap["stop_on_same_url"].(bool); ok {
				pgOpts.StopOnSameURL = &b
			}
			if b, ok := pgMap["stop_on_no_new_items"].(bool); ok {
				pgOpts.StopOnNoNewItem = &b
			}
			res, err = p.ExtractPaginated(ctx, opts, pgOpts)
		} else {
			res, err = p.Extract(ctx, opts)
		}
		if err != nil {
			return toolError(err), true, nil
		}
		redactExtractResult(&res, s.opts.IncludeSecrets)

		violations, schemaErrRes := validateExtractOutputSchema(args, res.Items)
		if schemaErrRes != nil {
			return *schemaErrRes, true, nil
		}

		format, _ := args["format"].(string)
		csvSafe := true
		if v, ok := args["csv_safe"].(bool); ok {
			csvSafe = v
		}
		selectFields, _ := decodeArg[[]string](args, "select_fields")
		excludeEmpty, _ := args["exclude_empty"].(bool)
		res = projectExtractResult(res, selectFields, excludeEmpty)

		textOut, fErr := formatExtractOutput(res, format, csvSafe)
		if fErr != nil {
			return toolError(fErr), true, nil
		}
		ext := "json"
		if format == "csv" {
			ext = "csv"
		} else if format == "jsonl" {
			ext = "jsonl"
		}
		maxInline, mErr := parseMaxInlineArg(args)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		saveTo := stringArg(args, "save_to")
		if saveTo == "" && len(textOut) > maxInline && (format == "" || format == "json" || format == "compact") {
			autoRel := fmt.Sprintf("extract/extract-%d.%s", time.Now().UnixNano(), ext)
			savedPath, wErr := s.pathPolicy().WriteFile(autoRel, []byte(textOut))
			if wErr != nil {
				return toolError(wErr), true, nil
			}
			preview := previewExtractJSON(res, savedPath, 4000)
			out := toolText(fmt.Sprintf("Saved to %s (%d bytes)\n\n%s", savedPath, len(textOut), preview))
			sc := map[string]any{
				"saved_to":    savedPath,
				"bytes":       len(textOut),
				"total_items": len(res.Items),
				"truncated":   true,
				"preview":     preview,
			}
			if len(violations) > 0 {
				sc["schemaViolations"] = violations
			}
			out.StructuredContent = sc
			return out, true, nil
		}
		out := s.deliverTextOutput(args, fmt.Sprintf("extract/extract-%d.%s", time.Now().UnixNano(), ext), textOut)
		if !out.IsError {
			if out.StructuredContent == nil {
				out.StructuredContent = extractStructuredContent(res, violations)
			} else if len(violations) > 0 {
				if scMap, ok := out.StructuredContent.(map[string]any); ok {
					scMap["schemaViolations"] = violations
				}
			}
		}
		return out, true, nil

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
		meta, _ := args["metadata"].(bool)
		if !meta {
			meta, _ = args["with_line_numbers"].(bool)
		}
		opts.Metadata = meta
		if meta {
			matches, err := p.GrepMatches(ctx, pattern, opts)
			if err != nil {
				return toolError(err), true, nil
			}
			b, mErr := json.Marshal(matches)
			if mErr != nil {
				return toolError(mErr), true, nil
			}
			res := s.deliverTextOutput(args, fmt.Sprintf("grep/grep-%d.json", time.Now().UnixNano()), string(b))
			if !res.IsError && res.StructuredContent == nil {
				res.StructuredContent = map[string]any{"matches": matches, "count": len(matches)}
			}
			return res, true, nil
		}
		lines, err := p.Grep(ctx, pattern, opts)
		if err != nil {
			return toolError(err), true, nil
		}
		b, mErr := json.Marshal(lines)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		res := s.deliverTextOutput(args, fmt.Sprintf("grep/grep-%d.json", time.Now().UnixNano()), string(b))
		if !res.IsError && res.StructuredContent == nil {
			res.StructuredContent = map[string]any{"lines": lines, "count": len(lines)}
		}
		return res, true, nil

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
		limit := 0
		if lim, ok := numberArg(args, "limit"); ok && lim > 0 {
			limit = int(lim)
		}
		var sinceSeq int64
		if n, ok := numberArg(args, "since_seq"); ok && n > 0 {
			sinceSeq = int64(n)
		}
		clearFlag, _ := args["clear"].(bool)
		type consoleResult struct {
			RuntimeEventsEnabled bool                `json:"runtime_events_enabled"`
			Messages             []kite.ConsoleEntry `json:"messages"`
			Errors               []kite.PageError    `json:"errors"`
			Seq                  int64               `json:"seq"`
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
		rawMsgs, rawErrs, seq := b.TakeConsole(sinceSeq, clearFlag)
		out.Seq = seq
		for _, m := range rawMsgs {
			if match(m.Type) {
				out.Messages = append(out.Messages, m)
			}
		}
		for _, e := range rawErrs {
			if match(e.Level) {
				out.Errors = append(out.Errors, e)
			}
		}
		out.Messages = trimTail(out.Messages, limit)
		out.Errors = trimTail(out.Errors, limit)
		if !s.opts.IncludeSecrets {
			for i := range out.Messages {
				out.Messages[i] = redactConsoleEntry(out.Messages[i])
			}
			for i := range out.Errors {
				out.Errors[i] = redactPageError(out.Errors[i])
			}
		}
		jb, mErr := json.Marshal(out)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		res := s.deliverTextOutput(args, fmt.Sprintf("console/console-%d.json", time.Now().UnixNano()), string(jb))
		if !res.IsError && res.StructuredContent == nil {
			res.StructuredContent = out
		}
		return res, true, nil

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
		bundle := b.ObserveWithContext(ctx, sinceSeq, clearLogs)
		if !s.opts.IncludeSecrets {
			redactObserveResult(&bundle)
		}
		jb, mErr := json.Marshal(bundle)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		res := s.deliverTextOutput(args, fmt.Sprintf("observe/observe-%d.json", time.Now().UnixNano()), string(jb))
		if !res.IsError && res.StructuredContent == nil {
			res.StructuredContent = bundle
		}
		return res, true, nil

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
		urlContains := stringArg(args, "url_contains")
		methodFilter := stringArg(args, "method")
		rtFilter := stringArg(args, "resource_type")
		statusFilter := 0
		if st, ok := numberArg(args, "status"); ok {
			statusFilter = int(st)
		}
		limit := 0
		if lim, ok := numberArg(args, "limit"); ok && lim > 0 {
			limit = int(lim)
		}
		clearFlag, _ := args["clear"].(bool)

		clearHTTP := clearFlag && (typ == "http" || typ == "all")
		clearWS := clearFlag && (typ == "websocket" || typ == "all")
		entries, allWS, seq := b.TakeNetwork(sinceSeq, clearHTTP, clearWS)
		if urlContains != "" || methodFilter != "" || rtFilter != "" || statusFilter != 0 {
			filtered := make([]kite.NetworkEntry, 0, len(entries))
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
		entries = trimTail(entries, limit)
		if !s.opts.IncludeSecrets {
			for i := range entries {
				entries[i] = redactNetworkEntry(entries[i])
			}
		}

		ws := make([]kite.WebSocketFrame, 0)
		if typ == "websocket" || typ == "all" {
			ws = filterWebSocketFrames(allWS, sinceSeq, urlContains)
			ws = trimTail(ws, limit)
			if !s.opts.IncludeSecrets {
				for i := range ws {
					ws[i] = redactWebSocketFrame(ws[i])
				}
			}
		}

		if typ == "websocket" {
			wrappedWS := wrapWebSocketFrames(b, ws)
			jb, mErr := json.Marshal(wrappedWS)
			if mErr != nil {
				return toolError(mErr), true, nil
			}
			res := s.deliverTextOutput(args, fmt.Sprintf("network/ws-%d.json", time.Now().UnixNano()), string(jb))
			if !res.IsError && res.StructuredContent == nil {
				res.StructuredContent = map[string]any{"entries": wrappedWS, "seq": seq}
			}
			return res, true, nil
		}
		wrappedEntries := wrapNetworkEntries(b, entries)
		if typ == "all" {
			enabled, dropped, maxBodyBytes := networkCaptureMeta(b)
			bodyCapture := "disabled"
			if enabled {
				bodyCapture = "enabled"
			}
			payload := map[string]any{
				"http":           wrappedEntries,
				"websocket":      wrapWebSocketFrames(b, ws),
				"enabled":        enabled,
				"dropped":        dropped,
				"body_capture":   bodyCapture,
				"max_body_bytes": maxBodyBytes,
				"seq":            seq,
			}
			jb, mErr := json.Marshal(payload)
			if mErr != nil {
				return toolError(mErr), true, nil
			}
			res := s.deliverTextOutput(args, fmt.Sprintf("network/all-%d.json", time.Now().UnixNano()), string(jb))
			if !res.IsError && res.StructuredContent == nil {
				res.StructuredContent = payload
			}
			return res, true, nil
		}
		jb, mErr := json.Marshal(wrappedEntries)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		res := s.deliverTextOutput(args, fmt.Sprintf("network/requests-%d.json", time.Now().UnixNano()), string(jb))
		if !res.IsError && res.StructuredContent == nil {
			res.StructuredContent = map[string]any{"entries": wrappedEntries, "seq": seq}
		}
		return res, true, nil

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
			rawBody := []byte(entry.Body)
			if entry.BodyBase64 {
				if decoded, dErr := base64.StdEncoding.DecodeString(entry.Body); dErr == nil {
					rawBody = decoded
				}
			}
			saved, err := s.pathPolicy().WriteFile(bodyPath, rawBody)
			if err != nil {
				return toolError(err), true, nil
			}
			return toolText(fmt.Sprintf("Saved response body (%d bytes) to %s", len(rawBody), saved)), true, nil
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

func parseExtractOptions(args map[string]any) (kite.ExtractOptions, error) {
	var opts kite.ExtractOptions
	if args == nil {
		return opts, nil
	}
	opts.Mode, _ = args["mode"].(string)
	opts.Selector, _ = args["selector"].(string)
	opts.IncludeHidden, _ = args["include_hidden"].(bool)
	opts.TableFormat, _ = args["table_format"].(string)
	opts.TextClean, _ = args["text_clean"].(string)
	opts.Frame, _ = args["frame"].(string)
	opts.ShadowDOM, _ = args["shadow_dom"].(string)
	opts.WithRefs, _ = args["with_refs"].(bool)
	opts.IncludePagination, _ = args["include_pagination"].(bool)
	opts.SameOriginOnly, _ = args["same_origin_only"].(bool)
	opts.IncludeNetworkJSON, _ = args["include_network_json"].(bool)
	opts.NetworkURLContains, _ = args["network_url_contains"].(string)
	opts.JSONPath, _ = args["json_path"].(string)
	opts.ValidationMode, _ = args["validation_mode"].(string)
	if n, ok := numberArg(args, "max_json_bytes"); ok {
		opts.MaxJSONBytes = int(n)
	}
	if n, ok := numberArg(args, "min_items"); ok {
		opts.MinItems = int(n)
	}
	if n, ok := numberArg(args, "max_items"); ok {
		opts.MaxItems = int(n)
	}
	if raw, ok := args["dedupe_by"]; ok && raw != nil {
		db, err := decodeArg[[]string](args, "dedupe_by")
		if err != nil {
			return opts, fmt.Errorf("extract: dedupe_by: %w", err)
		}
		opts.DedupeBy = db
	}
	if raw, ok := args["auto_fields"]; ok && raw != nil {
		af, err := decodeArg[[]string](args, "auto_fields")
		if err != nil {
			return opts, fmt.Errorf("extract: auto_fields: %w", err)
		}
		opts.AutoFields = af
	}
	if incDiag, ok := args["include_diagnostics"].(bool); ok {
		opts.IncludeDiagnostics = &incDiag
	}
	if n, ok := numberArg(args, "wait_ms"); ok {
		opts.WaitMs = int(n)
	}
	if n, ok := numberArg(args, "scroll_steps"); ok {
		opts.ScrollSteps = int(n)
	}
	if n, ok := numberArg(args, "limit"); ok {
		opts.Limit = int(n)
	}
	if n, ok := numberArg(args, "item_offset"); ok {
		opts.ItemOffset = int(n)
	}
	if raw, ok := args["fields"]; ok && raw != nil {
		fields, err := decodeArg[map[string]kite.ExtractField](args, "fields")
		if err != nil {
			return opts, fmt.Errorf("extract: fields: %w", err)
		}
		opts.Fields = fields
	}
	return opts, nil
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
}

func extractStructuredContent(res kite.ExtractResult, violations []SchemaViolation) any {
	if len(violations) == 0 {
		return res
	}
	rawSC, err := json.Marshal(res)
	if err != nil {
		return res
	}
	var scMap map[string]any
	if err := json.Unmarshal(rawSC, &scMap); err != nil {
		return res
	}
	scMap["schemaViolations"] = violations
	return scMap
}

func validateExtractOutputSchema(args map[string]any, items []map[string]any) ([]SchemaViolation, *ToolResult) {
	rawSchema, hasSchema := args["output_schema"]
	if !hasSchema || rawSchema == nil {
		return nil, nil
	}
	outSchema, err := decodeArg[map[string]any](args, "output_schema")
	if err != nil {
		res := toolError(fmt.Errorf("extract: output_schema: %w", err))
		return nil, &res
	}
	if len(outSchema) == 0 {
		return nil, nil
	}
	// Round-trip items through JSON so typed Go structs/numbers match JSON Schema primitives.
	var jsonItems []any
	if len(items) > 0 {
		if b, mErr := json.Marshal(items); mErr == nil {
			_ = json.Unmarshal(b, &jsonItems)
		}
	}
	var violations []SchemaViolation
	if outSchema["type"] == "array" {
		violations = validateJSONValue("items", outSchema, jsonItems)
	} else {
		for i, it := range jsonItems {
			violations = append(violations, validateJSONValue(fmt.Sprintf("items[%d]", i), outSchema, it)...)
			if len(violations) >= 50 {
				violations = violations[:50]
				break
			}
		}
	}
	strict, _ := args["strict_schema"].(bool)
	if strict && len(violations) > 0 {
		errRes := toolError(&kite.KiteError{
			Code:    kite.ErrCodeSchemaMismatch,
			Message: fmt.Sprintf("extract: output_schema validation failed with %d violation(s)", len(violations)),
		})
		errRes.StructuredContent = map[string]any{
			"code":       kite.ErrCodeSchemaMismatch,
			"retryable":  false,
			"violations": violations,
		}
		return violations, &errRes
	}
	return violations, nil
}
