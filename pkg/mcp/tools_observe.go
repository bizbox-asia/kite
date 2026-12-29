package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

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
		fb, mErr := json.Marshal(frames)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("frames/frames-%d.json", time.Now().UnixNano()), string(fb)), true, nil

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
		failOnChallenge, _ := args["fail_on_challenge"].(bool)
		minCount := 0
		if raw, ok := args["min_count"]; ok && raw != nil {
			v, isNum := numberArg(args, "min_count")
			if !isNum || v < 1 || v != float64(int(v)) {
				return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "wait: min_count must be an integer >= 1"}), true, nil
			}
			minCount = int(v)
		}
		hasJSONLD, _ := args["has_jsonld"].(bool)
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
			if selector != "" || text != "" || state != "" || textHidden || js != "" || urlArg != "" || frame != "" || networkIdle || hasNetworkMatch || failOnChallenge || minCount > 0 || hasJSONLD {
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
		if selector == "" && text == "" && state == "" && !textHidden && js == "" && urlArg == "" && frame == "" && !networkIdle && !hasNetworkMatch && minCount == 0 && !hasJSONLD {
			return toolError(errors.New("wait requires selector, text, state, js, network_idle, network_url, url, text_hidden, min_count or has_jsonld")), true, nil
		}
		if state != "" && selector == "" {
			return toolError(errors.New("wait: state requires selector")), true, nil
		}
		if minCount > 0 && selector == "" {
			return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "wait: min_count must be used with selector"}), true, nil
		}
		if textHidden && text == "" {
			return toolError(errors.New("wait: text_hidden requires text")), true, nil
		}
		if selector != "" || text != "" || state != "" || textHidden || js != "" || urlArg != "" || frame != "" || minCount > 0 || hasJSONLD {
			p, err := s.currentPage(ctx)
			if err != nil {
				return toolError(err), true, nil
			}
			if err := p.Wait(ctx, kite.WaitOptions{
				Selector:        selector,
				State:           state,
				Text:            text,
				TextHidden:      textHidden,
				URL:             urlArg,
				Frame:           frame,
				JS:              js,
				MinCount:        minCount,
				HasJSONLD:       hasJSONLD,
				FailOnChallenge: failOnChallenge,
				Timeout:         timeout,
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
			maxInflight := 0
			hasMaxInflight := false
			if n, ok := numberArg(args, "max_inflight"); ok {
				maxInflight = int(n)
				hasMaxInflight = true
			}
			b, err := s.ensureBrowser(ctx)
			if err != nil {
				return toolError(err), true, nil
			}
			cur := s.activePage()
			if cur != nil && hasMaxInflight {
				if err := cur.WaitIdle(ctx, kite.WaitIdleOptions{
					IdleMs:      int(idleDur / time.Millisecond),
					Timeout:     timeout,
					MaxInflight: maxInflight,
				}); err != nil {
					return toolError(err), true, nil
				}
			} else if cur != nil {
				if err := cur.WaitNetworkIdle(ctx, idleDur, timeout); err != nil {
					return toolError(err), true, nil
				}
			} else if err := b.WaitNetworkIdle(ctx, idleDur, timeout); err != nil {
				return toolError(err), true, nil
			}
		}
		return toolText("Wait succeeded"), true, nil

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
			if pg := s.activePage(); pg != nil {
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
		if !s.includeSecrets() {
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
		if !s.includeSecrets() {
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
		if !s.includeSecrets() {
			for i := range entries {
				entries[i] = redactNetworkEntry(entries[i])
			}
		}

		ws := make([]kite.WebSocketFrame, 0)
		if typ == "websocket" || typ == "all" {
			ws = filterWebSocketFrames(allWS, sinceSeq, urlContains)
			ws = trimTail(ws, limit)
			if !s.includeSecrets() {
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
		if !s.includeSecrets() {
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

	case "behavior_probe":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		reset, _ := args["reset"].(bool)
		rep, err := p.BehaviorProbe(ctx, kite.BehaviorProbeOptions{Reset: reset})
		if err != nil {
			return toolError(err), true, nil
		}
		jb, mErr := json.Marshal(rep)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		res := toolText(string(jb))
		res.StructuredContent = rep
		return res, true, nil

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

	case "handoff":
		if s.opts.Headless {
			return toolError(&kite.KiteError{
				Code:      kite.ErrCodeHeadfulRequired,
				Message:   "handoff requires a headful browser (--headless has no visible window for a human)",
				Retryable: false,
				Hint:      "Restart kite-mcp without --headless so a human can act in the visible browser.",
			}), true, nil
		}
		timeout := 10 * time.Minute
		if raw, ok := args["timeout_ms"]; ok && raw != nil {
			ms, isNum := numberArg(args, "timeout_ms")
			if !isNum || ms <= 0 {
				return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "handoff: timeout_ms must be > 0"}), true, nil
			}
			timeout = time.Duration(ms) * time.Millisecond
		}
		poll := 250 * time.Millisecond
		if raw, ok := args["poll_ms"]; ok && raw != nil {
			ms, isNum := numberArg(args, "poll_ms")
			if !isNum || ms <= 0 {
				return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "handoff: poll_ms must be > 0"}), true, nil
			}
			poll = time.Duration(ms) * time.Millisecond
		}
		var resumeOn kite.HandoffResumeOn
		if raw, ok := args["resume_on"]; ok && raw != nil {
			ro, decErr := decodeArg[kite.HandoffResumeOn](args, "resume_on")
			if decErr != nil {
				return toolError(decErr), true, nil
			}
			resumeOn = ro
		}
		autoDetect, _ := args["auto_detect_challenge"].(bool)
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		res, err := p.Handoff(ctx, kite.HandoffOptions{
			Timeout:             timeout,
			Poll:                poll,
			ResumeOn:            resumeOn,
			AutoDetectChallenge: autoDetect,
		})
		if err != nil {
			return toolError(err), true, nil
		}
		result := jsonText(res)
		result.StructuredContent = res
		return result, true, nil

	case "diagnose":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		d, err := p.Diagnose(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		sc := map[string]any{
			"state":      string(d.State),
			"confidence": d.Confidence,
			"evidence":   d.Evidence,
		}
		if shot, _ := args["include_screenshot"].(bool); shot {
			data, err := p.Screenshot(ctx, false)
			if err != nil {
				return toolError(err), true, nil
			}
			path, err := s.pathPolicy().WriteFile(fmt.Sprintf("diagnose/%d.png", time.Now().UnixNano()), data)
			if err != nil {
				return toolError(err), true, nil
			}
			sc["screenshot"] = path
		}
		result := jsonText(sc)
		result.StructuredContent = sc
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
