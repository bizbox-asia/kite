package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func scrubErrorText(s string) string {
	return kite.RedactSecrets(s)
}

func toolText(text string) ToolResult {
	return ToolResult{Content: []Content{{Type: "text", Text: text}}}
}

func toolError(err error) ToolResult {
	if err == nil {
		return ToolResult{IsError: true}
	}
	ke := kite.ClassifyError(err)
	msg := scrubErrorText(err.Error())
	sc := map[string]any{
		"code":      string(ke.Code),
		"message":   msg,
		"retryable": ke.Retryable,
	}
	if ke.Hint != "" {
		sc["hint"] = ke.Hint
	}
	if ke.RetryAfterMs > 0 {
		sc["retry_after_ms"] = ke.RetryAfterMs
	}
	if ke.Provider != "" {
		sc["provider"] = ke.Provider
	}
	if len(ke.Candidates) > 0 {
		if len(ke.Candidates) > 20 {
			sc["candidates"] = ke.Candidates[:20]
		} else {
			sc["candidates"] = ke.Candidates
		}
	}
	if ke.Kind != "" {
		sc["kind"] = ke.Kind
	}
	if actions := recoveryFor(ke); len(actions) > 0 {
		sc["next_actions"] = actions
	}
	sc["docs_url"] = errorsDocsURL(ke.Code)
	var valErr *kite.ExtractValidationError
	if errors.As(err, &valErr) && len(valErr.Issues) > 0 {
		issues := valErr.Issues
		if len(issues) > 50 {
			issues = issues[:50]
		}
		sc["issues"] = issues
	}
	return ToolResult{
		Content:           []Content{{Type: "text", Text: msg}},
		IsError:           true,
		StructuredContent: sc,
	}
}

// navigateResult is the structuredContent of the navigate tool. Challenge is
// present only when a CAPTCHA/anti-bot challenge was detected. Bypass fields
// mirror the challenge outcome: without --auto-bypass they report
// bypass_attempted=false + bypass_status="not_attempted".
type navigateResult struct {
	URL                  string                `json:"url"`
	FinalURL             string                `json:"final_url,omitempty"`
	Title                string                `json:"title,omitempty"`
	Redirected           bool                  `json:"redirected,omitempty"`
	OnLoad               any                   `json:"on_load,omitempty"`
	OnLoadError          string                `json:"on_load_error,omitempty"`
	HumanHandoffRequired bool                  `json:"human_handoff_required"`
	BypassAttempted      bool                  `json:"bypass_attempted"`
	BypassStatus         string                `json:"bypass_status,omitempty"`
	BypassProvider       string                `json:"bypass_provider,omitempty"`
	BypassAttempts       int                   `json:"bypass_attempts,omitempty"`
	BypassLatencyMs      int64                 `json:"bypass_latency_ms,omitempty"`
	SavedTo              string                `json:"saved_to,omitempty"`
	Bytes                int                   `json:"bytes,omitempty"`
	Truncated            bool                  `json:"truncated,omitempty"`
	NextOffset           int                   `json:"next_offset,omitempty"`
	BypassError          string                `json:"bypass_error,omitempty"`
	Challenge            *kite.ChallengeReport `json:"challenge,omitempty"`
}

// challengeTextSuffix renders the human-facing hint appended to navigate and
// act text when a challenge was detected.
func challengeTextSuffix(ch kite.ChallengeReport) string {
	if !ch.Detected {
		return ""
	}
	if ch.BypassStatus == kite.BypassStatusSucceeded {
		return fmt.Sprintf(" [challenge bypassed: %s via %s]", ch.Provider, ch.BypassProvider)
	}
	suffix := fmt.Sprintf(" [human_handoff_required: %s (%s)]", ch.Provider, ch.Reason)
	if ch.BypassStatus == kite.BypassStatusFailed || ch.BypassStatus == kite.BypassStatusUnsupported {
		if ch.BypassError != "" {
			suffix += fmt.Sprintf(" [bypass_%s: %s]", ch.BypassStatus, ch.BypassError)
		}
	}
	return suffix
}

// isSessionManagementTool reports whether name mutates shared browser,
// session or tab state and must be serialized against other management tools.
func isSessionManagementTool(name string) bool {
	switch name {
	case "session", "tabs", "close_browser":
		return true
	}
	return false
}

// acquireSessionToolLock acquires the serialization lock for session/tabs/
// browser management tools. It is context-cancellable and returns the release
// function on success.
func (s *Server) acquireSessionToolLock(ctx context.Context) (func(), error) {
	s.mu.Lock()
	if s.sessionToolLock == nil {
		s.sessionToolLock = make(chan struct{}, 1)
	}
	ch := s.sessionToolLock
	s.mu.Unlock()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Server) callTool(ctx context.Context, name string, args map[string]any) (res ToolResult, rpcErr *rpcError) {
	name = canonicalToolName(name)
	defer func() {
		if rpcErr == nil && !res.IsError && res.StructuredContent == nil {
			res.StructuredContent = envelopeForResult(res)
		}
	}()
	if _, perr := s.reloadPolicy(); perr != nil {
		return toolError(policyDeniedError("operator policy could not be loaded: %s", scrubErrorText(perr.Error()))), nil
	}
	if perr := s.checkToolPolicy(name); perr != nil {
		return toolError(perr), nil
	}
	if berr := s.checkBudgetBefore(name); berr != nil {
		return toolError(berr), nil
	}
	defer func() {
		s.recordBudgetAfter(name, res)
	}()
	if isSessionManagementTool(name) {
		release, err := s.acquireSessionToolLock(ctx)
		if err != nil {
			return toolError(err), nil
		}
		defer release()
	}
	switch name {
	case "run_flow":
		return s.runFlowTool(ctx, args), nil
	case "kite_capabilities":
		return s.capabilitiesResult(), nil
	case "navigate":
		url, err := argString(args, "url")
		if err != nil {
			return toolError(err), nil
		}
		if err := s.validateURLPolicy(url); err != nil {
			return toolError(err), nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), nil
		}
		if err := p.Navigate(ctx, url); err != nil {
			return toolError(err), nil
		}
		if dc, _ := args["dismiss_consent"].(bool); dc {
			_, _ = p.DismissConsent(ctx)
		}
		msg := "Navigated to " + url
		res := ToolResult{Content: []Content{{Type: "text", Text: msg}}}
		var finalURL, pageTitle string
		if u, t, iErr := pageInfo(ctx, p); iErr == nil {
			finalURL, pageTitle = u, t
		}
		nav := navigateResult{
			URL:        url,
			FinalURL:   finalURL,
			Title:      pageTitle,
			Redirected: finalURL != "" && !sameNormalizedURL(url, finalURL),
		}
		if ch, cErr := p.HandleChallenge(ctx); cErr == nil {
			msg += challengeTextSuffix(ch)
			res.Content[0].Text = msg
			nav.HumanHandoffRequired = ch.HumanHandoffRequired
			nav.BypassAttempted = ch.BypassAttempted
			nav.BypassStatus = ch.BypassStatus
			nav.BypassProvider = ch.BypassProvider
			nav.BypassAttempts = ch.BypassAttempts
			nav.BypassLatencyMs = ch.BypassLatencyMs
			nav.BypassError = ch.BypassError
			if ch.Detected {
				nav.Challenge = &ch
			}
		}
		retMode, _ := args["return"].(string)
		if retMode == "" && args["extract"] != nil {
			retMode = "extract"
		}
		if !nav.HumanHandoffRequired && retMode != "" && retMode != "none" {
			maxChars := 0
			if n, ok := numberArg(args, "max_chars"); ok && n > 0 {
				maxChars = int(n)
			}
			offsetArg := 0
			if n, ok := numberArg(args, "offset"); ok && n > 0 {
				offsetArg = int(n)
			}
			switch retMode {
			case "metadata":
				m, mErr := p.Metadata(ctx)
				if mErr != nil {
					nav.OnLoadError = mErr.Error()
				} else {
					nav.OnLoad = m
				}
			case "read":
				readMode, _ := args["read_mode"].(string)
				md, rErr := p.Read(ctx, kite.ReadOptions{Mode: readMode, MaxChars: maxChars})
				if rErr != nil {
					nav.OnLoadError = rErr.Error()
				} else {
					if offsetArg > 0 || maxChars > 0 {
						chunk, _, _ := sliceRunes(md, offsetArg, maxChars)
						md = chunk
					}
					nav.OnLoad = md
				}
			case "snapshot":
				snap, sErr := p.Snapshot(ctx, kite.SnapshotOptions{IncludeSensitiveValues: s.includeSecrets()})
				if sErr != nil {
					nav.OnLoadError = sErr.Error()
				} else {
					txt, _, _ := sliceRunes(snap.String(), offsetArg, maxChars)
					nav.OnLoad = txt
				}
			case "extract":
				exArgs, dErr := decodeArg[map[string]any](args, "extract")
				if dErr != nil {
					nav.OnLoadError = dErr.Error()
				} else if exMode, _ := exArgs["mode"].(string); exMode == "schema_org" {
					schemaType, _ := exArgs["schema_type"].(string)
					var schemaMap map[string]any
					if rawMap, ok := exArgs["schema_map"]; ok && rawMap != nil {
						schemaMap, _ = rawMap.(map[string]any)
					}
					var sr kite.SchemaOrgResult
					var sErr error
					if len(schemaMap) > 0 {
						sr, sErr = p.ApplySchemaMap(ctx, schemaMap, schemaType)
					} else {
						sr, sErr = p.ExtractSchemaOrg(ctx, schemaType)
					}
					if sErr != nil {
						nav.OnLoadError = sErr.Error()
					} else {
						scOut, b, mErr := redactSchemaOrgResult(&sr, s.includeSecrets())
						if mErr != nil {
							nav.OnLoadError = mErr.Error()
						} else {
							nav.OnLoad = scOut
							res.Content[0].Text += "\n" + string(b)
						}
					}
				} else {
					exOpts, pErr := parseExtractOptions(exArgs)
					if pErr != nil {
						nav.OnLoadError = pErr.Error()
					} else {
						ex, exErr := p.Extract(ctx, exOpts)
						if exErr != nil {
							nav.OnLoadError = exErr.Error()
						} else {
							redactExtractResult(&ex, s.includeSecrets())
							nav.OnLoad = ex
						}
					}
				}
			case "auto":
				lr, lErr := p.ReadStructured(ctx, kite.LoadOptions{
					IncludeMetadata:   true,
					IncludeTables:     true,
					IncludePagination: true,
				})
				if lErr != nil {
					nav.OnLoadError = lErr.Error()
				} else {
					nav.OnLoad = lr
				}
			}
			if nav.OnLoadError != "" {
				res.Content[0].Text += fmt.Sprintf(" [on_load_error: %s]", scrubErrorText(nav.OnLoadError))
			}
			if nav.OnLoadError == "" && nav.OnLoad != nil {
				var payload []byte
				if s, ok := nav.OnLoad.(string); ok {
					payload = []byte(s)
				} else if b, mErr := json.Marshal(nav.OnLoad); mErr == nil {
					payload = b
				}
				saveTo := stringArg(args, "save_to")
				autoSave := false
				if saveTo == "" {
					if _, hasMaxInline := args["max_inline"]; hasMaxInline {
						if maxInline, miErr := parseMaxInlineArg(args); miErr == nil && len(payload) > maxInline {
							saveTo = fmt.Sprintf("nav/nav-onload-%d.json", time.Now().UnixNano())
							autoSave = true
						}
					}
				}
				if saveTo != "" {
					path, wErr := s.pathPolicy().WriteFile(saveTo, payload)
					if wErr != nil {
						nav.OnLoadError = wErr.Error()
						res.Content[0].Text += fmt.Sprintf(" [on_load_error: %s]", scrubErrorText(wErr.Error()))
					} else {
						nav.SavedTo = path
						nav.Bytes = len(payload)
						nav.Truncated = autoSave
						if autoSave {
							nav.OnLoad = string(payload)
						}
						res.Content[0].Text += fmt.Sprintf("\nSaved on_load to %s (%d bytes)", path, len(payload))
					}
				}
			}
		}
		res.StructuredContent = nav
		return res, nil

	case "snapshot":
		maxInline := 64 * 1024
		if raw, ok := args["max_inline"]; ok && raw != nil {
			mc, isNum := numberArg(args, "max_inline")
			if !isNum {
				return toolError(fmt.Errorf("max_inline must be a number between 1024 and 4194304")), nil
			}
			if mc < 1024 || mc > 4194304 {
				return toolError(fmt.Errorf("max_inline must be between 1024 and 4194304")), nil
			}
			maxInline = int(mc)
		}
		offset := 0
		if n, ok := numberArg(args, "offset"); ok && n > 0 {
			offset = int(n)
		}
		maxChars := 0
		if n, ok := numberArg(args, "max_chars"); ok && n > 0 {
			maxChars = int(n)
		}
		var opts kite.SnapshotOptions
		if mode, _ := args["mode"].(string); mode != "" {
			opts.Mode = mode
		}
		if depth, ok := numberArg(args, "depth"); ok {
			opts.Depth = int(depth)
		}
		if maxNodes, ok := numberArg(args, "max_nodes"); ok {
			opts.MaxNodes = int(maxNodes)
		}
		if compact, ok := args["compact"].(bool); ok {
			opts.Compact = compact
		}
		if diff, ok := args["diff"].(bool); ok {
			opts.Diff = diff
		}
		if ref, _ := args["ref"].(string); ref != "" {
			opts.Ref = ref
		}
		if sel, _ := args["selector"].(string); sel != "" {
			opts.Selector = sel
		}
		if frame, _ := args["frame"].(string); frame != "" {
			opts.Frame = frame
		}
		if raw, ok := args["closed_details"]; ok && raw != nil {
			mode, isString := raw.(string)
			if !isString {
				return toolError(fmt.Errorf("closed_details must be a string")), nil
			}
			opts.ClosedDetails = mode
		}
		if raw, ok := args["include_hidden"]; ok && raw != nil {
			v, isBool := raw.(bool)
			if !isBool {
				return toolError(fmt.Errorf("include_hidden must be a boolean")), nil
			}
			opts.IncludeHidden = v
		}
		opts.IncludeSensitiveValues = s.includeSecrets()
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), nil
		}
		snap, err := p.Snapshot(ctx, opts)
		if err != nil {
			return toolError(err), nil
		}
		rendered := snap.String()
		inlineRendered := rendered
		nextOffset := 0
		truncated := false
		if offset > 0 || maxChars > 0 {
			chunk, total, next := sliceRunes(rendered, offset, maxChars)
			inlineRendered = chunk
			nextOffset = next
			truncated = next < total
		}
		saveTo, _ := args["save_to"].(string)
		if saveTo == "" && len(rendered) > maxInline {
			saveTo = fmt.Sprintf("snapshots/snap-%d.txt", time.Now().UnixNano())
		}
		if saveTo != "" {
			path, err := s.pathPolicy().WriteFile(saveTo, []byte(rendered))
			if err != nil {
				return toolError(err), nil
			}
			res := toolText(fmt.Sprintf("- Page URL: %s\n- Page Title: %s\n- Refs: %d\n- Snapshot saved to %s (%d bytes)",
				snap.URL, snap.Title, snap.RefCount, path, len(rendered)))
			res.StructuredContent = map[string]any{
				"ok":        true,
				"data":      "",
				"url":       snap.URL,
				"title":     snap.Title,
				"ref_count": snap.RefCount,
				"saved_to":  path,
				"bytes":     len(rendered),
			}
			return res, nil
		}
		res := toolText(inlineRendered)
		sc := map[string]any{
			"ok":        true,
			"data":      inlineRendered,
			"url":       snap.URL,
			"title":     snap.Title,
			"ref_count": snap.RefCount,
			"tree":      inlineRendered,
		}
		if truncated || offset > 0 || maxChars > 0 {
			sc["truncated"] = truncated
			sc["next_offset"] = nextOffset
		}
		res.StructuredContent = sc
		return res, nil

	case "evaluate":
		script, err := argString(args, "script")
		if err != nil {
			return toolError(err), nil
		}
		var evalArgs []any
		if raw, ok := args["args"]; ok && raw != nil {
			evalArgs, err = decodeArg[[]any](args, "args")
			if err != nil {
				return toolError(fmt.Errorf("evaluate: args: %w", err)), nil
			}
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), nil
		}
		refArg, _ := args["ref"].(string)
		frameArg, _ := args["frame"].(string)
		var v kite.Value
		switch {
		case frameArg != "" && frameArg != "main":
			if refArg != "" {
				return toolError(fmt.Errorf("evaluate: frame and ref are mutually exclusive")), nil
			}
			v, err = p.EvalInFrame(ctx, frameArg, script, evalArgs...)
		case refArg != "":
			v, err = p.EvalWithRef(ctx, refArg, script, evalArgs...)
		default:
			v, err = p.Eval(ctx, script, evalArgs...)
		}
		if err != nil {
			return toolError(err), nil
		}
		out := v.String()
		if out == "" {
			// Keep the exact shape: "" for an empty string, null for null,
			// undefined when the expression produced no value. An empty text
			// block is rejected as an invalid MCP tool result by clients.
			if raw := v.Raw(); len(raw) > 0 {
				out = string(raw)
			} else {
				out = "undefined"
			}
		}
		res := s.deliverTextOutput(args, fmt.Sprintf("eval/eval-%d.txt", time.Now().UnixNano()), out)
		if !res.IsError && res.StructuredContent == nil {
			res.StructuredContent = map[string]any{"ok": true, "data": out, "value": out}
		}
		return res, nil

	case "evaluate_batch":
		scripts, err := decodeArg[[]string](args, "scripts")
		if err != nil {
			return toolError(err), nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), nil
		}
		tasks := make([]kite.EvalTask, len(scripts))
		for i, sc := range scripts {
			tasks[i] = kite.EvalTask{Script: sc}
		}
		vals, err := p.EvalBatch(ctx, tasks...)
		if err != nil {
			return toolError(err), nil
		}
		out := make([]any, len(vals))
		for i, r := range vals {
			if !r.OK {
				out[i] = map[string]any{"error": scrubErrorText(r.Error)}
				continue
			}
			if len(r.Value) > 0 {
				var parsed any
				if json.Unmarshal(r.Value, &parsed) == nil {
					out[i] = parsed
					continue
				}
			}
			out[i] = r.Result().String()
		}
		b, mErr := json.Marshal(out)
		if mErr != nil {
			return toolError(mErr), nil
		}
		res := s.deliverTextOutput(args, fmt.Sprintf("eval/batch-%d.json", time.Now().UnixNano()), string(b))
		if !res.IsError && res.StructuredContent == nil {
			res.StructuredContent = map[string]any{"ok": true, "data": out, "results": out}
		}
		return res, nil

	case "click":
		ref, _ := args["ref"].(string)
		selector, _ := args["selector"].(string)
		textArg, _ := args["text"].(string)
		if ref == "" && selector == "" && textArg == "" {
			return toolError(fmt.Errorf("missing ref, selector, or text")), nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), nil
		}
		if ref == "" {
			ref, err = p.ResolveTargetRef(ctx, "", selector, textArg)
			if err != nil {
				return toolError(err), nil
			}
		}
		var timeout []time.Duration
		if ms, ok := numberArg(args, "timeout_ms"); ok && ms > 0 {
			timeout = append(timeout, time.Duration(ms)*time.Millisecond)
		}
		opts := kite.ClickOptions{}
		if btn, _ := args["button"].(string); btn != "" {
			opts.Button = btn
		}
		if c, ok := numberArg(args, "click_count"); ok {
			opts.ClickCount = int(c)
		}
		if raw, ok := args["modifiers"]; ok && raw != nil {
			opts.Modifiers, err = decodeArg[[]string](args, "modifiers")
			if err != nil {
				return toolError(err), nil
			}
		}
		if raw, ok := args["force"]; ok && raw != nil {
			force, isBool := raw.(bool)
			if !isBool {
				return toolError(fmt.Errorf("force must be a boolean")), nil
			}
			opts.Force = force
		}
		if ox, ok := numberArg(args, "offset_x"); ok {
			opts.OffsetX = ox
		}
		if oy, ok := numberArg(args, "offset_y"); ok {
			opts.OffsetY = oy
		}
		human, hErr := parseHumanArgs(args)
		if hErr != nil {
			return toolError(hErr), nil
		}
		opts.Human = human
		usedRef, rec, err := runWithRefRecovery(ctx, p, ref, autoRecoverArg(args), func(r string) error {
			return p.ClickWith(ctx, r, opts, timeout...)
		})
		if err != nil {
			return toolError(err), nil
		}
		res := toolText("Clicked " + usedRef)
		if rec != nil {
			res.Content[0].Text += fmt.Sprintf(" (recovered from %s)", ref)
			res = applyRefRecovery(res, rec)
		}
		return res, nil

	case "fill":
		ref, _ := args["ref"].(string)
		selector, _ := args["selector"].(string)
		textArg, _ := args["text"].(string)
		if ref == "" && selector == "" && textArg == "" {
			return toolError(fmt.Errorf("missing ref, selector, or text")), nil
		}
		raw, ok := args["value"]
		value, isString := raw.(string)
		if !ok || !isString {
			return toolError(fmt.Errorf("missing value")), nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), nil
		}
		if ref == "" {
			ref, err = p.ResolveTargetRef(ctx, "", selector, textArg)
			if err != nil {
				return toolError(err), nil
			}
		}
		var timeout []time.Duration
		if ms, ok := numberArg(args, "timeout_ms"); ok && ms > 0 {
			timeout = append(timeout, time.Duration(ms)*time.Millisecond)
		}
		human, hErr := parseHumanArgs(args)
		if hErr != nil {
			return toolError(hErr), nil
		}
		usedRef, rec, err := runWithRefRecovery(ctx, p, ref, autoRecoverArg(args), func(r string) error {
			return p.FillWith(ctx, r, value, human, timeout...)
		})
		if err != nil {
			return toolError(err), nil
		}
		res := toolText("Filled " + usedRef)
		if rec != nil {
			res.Content[0].Text += fmt.Sprintf(" (recovered from %s)", ref)
			res = applyRefRecovery(res, rec)
		}
		return res, nil

	case "get_attribute":
		ref, err := argString(args, "ref")
		if err != nil {
			return toolError(err), nil
		}
		attr, err := argString(args, "name")
		if err != nil {
			return toolError(err), nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), nil
		}
		p.SetIncludeSensitiveValues(s.includeSecrets())
		v, err := p.GetAttribute(ctx, ref, attr)
		if err != nil {
			return toolError(err), nil
		}
		return toolText(v), nil

	case "get_css_styles":
		ref, err := argString(args, "ref")
		if err != nil {
			return toolError(err), nil
		}
		var props []string
		if raw, ok := args["properties"]; ok && raw != nil {
			props, err = decodeArg[[]string](args, "properties")
			if err != nil {
				return toolError(err), nil
			}
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), nil
		}
		styles, err := p.ComputedStyle(ctx, ref, props...)
		if err != nil {
			return toolError(err), nil
		}
		sb, mErr := json.Marshal(styles)
		if mErr != nil {
			return toolError(mErr), nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("styles/styles-%d.json", time.Now().UnixNano()), string(sb)), nil

	case "find":
		pattern, err := argString(args, "pattern")
		if err != nil {
			return toolError(err), nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), nil
		}
		nodes, err := p.Find(pattern)
		if err != nil {
			return toolError(err), nil
		}
		b, err := json.Marshal(nodes)
		if err != nil {
			return toolError(err), nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("find/find-%d.json", time.Now().UnixNano()), string(b)), nil

	case "expect":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), nil
		}
		opts := kite.ExpectOptions{Timeout: 2 * time.Second}
		opts.Selector, _ = args["selector"].(string)
		opts.Text, _ = args["text"].(string)
		opts.Ref, _ = args["ref"].(string)
		if v, ok := args["value"].(string); ok {
			opts.Value = v
			opts.HasValue = true
		}
		opts.Frame, _ = args["frame"].(string)
		if c, ok := numberArg(args, "count"); ok {
			opts.Count = int(c)
			opts.HasCount = true
		}
		if v, ok := args["visible"].(bool); ok {
			opts.Visible = &v
		}
		if v, ok := args["enabled"].(bool); ok {
			opts.Enabled = &v
		}
		if v, ok := args["checked"].(bool); ok {
			opts.Checked = &v
		}
		if ms, ok := numberArg(args, "timeout_ms"); ok && ms >= 0 {
			opts.Timeout = time.Duration(ms) * time.Millisecond
		}
		autoRecover := autoRecoverArg(args)
		oldRef := opts.Ref
		var rec *kite.RefRecovery
		if oldRef != "" {
			_, rec, err = runWithRefRecovery(ctx, p, oldRef, autoRecover, func(r string) error {
				o := opts
				o.Ref = r
				return p.Expect(ctx, o)
			})
		} else {
			err = p.Expect(ctx, opts)
		}
		if err != nil {
			return toolError(err), nil
		}
		res := toolText("Expectation satisfied")
		if rec != nil {
			res.Content[0].Text += fmt.Sprintf(" (recovered from %s)", oldRef)
			res = applyRefRecovery(res, rec)
		}
		return res, nil
	}
	if s.toolHandlers != nil {
		if fn, ok := s.toolHandlers[name]; ok {
			return fn(ctx, args)
		}
		return ToolResult{}, &rpcError{Code: codeInvalidParams, Message: "unknown tool: " + name}
	}
	return s.dispatchExtraTool(ctx, name, args)
}

func (s *Server) dispatchExtraTool(ctx context.Context, name string, args map[string]any) (ToolResult, *rpcError) {
	if res, handled, rpcErr := s.callExtraObserve(ctx, name, args); handled {
		return res, rpcErr
	}
	if res, handled, rpcErr := s.callExtraReadExtract(ctx, name, args); handled {
		return res, rpcErr
	}
	if res, handled, rpcErr := s.callExtraInteract(ctx, name, args); handled {
		return res, rpcErr
	}
	if res, handled, rpcErr := s.callExtraState(ctx, name, args); handled {
		return res, rpcErr
	}
	if res, handled, rpcErr := s.callExtraMedia(ctx, name, args); handled {
		return res, rpcErr
	}
	if res, handled, rpcErr := s.callPipelineTool(ctx, name, args); handled {
		return res, rpcErr
	}
	return ToolResult{}, &rpcError{Code: codeInvalidParams, Message: "unknown tool: " + name}
}

// buildToolHandlers indexes every non-core MCP tool name to its domain
// dispatcher for O(1) lookup, avoiding the 5-hop linear callExtra* scan.
func (s *Server) buildToolHandlers() map[string]serverToolHandler {
	wrap := func(fn func(context.Context, string, map[string]any) (ToolResult, bool, *rpcError), toolName string) serverToolHandler {
		return func(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
			res, _, rpcErr := fn(ctx, toolName, args)
			return res, rpcErr
		}
	}
	m := make(map[string]serverToolHandler, 69)
	register := func(fn func(context.Context, string, map[string]any) (ToolResult, bool, *rpcError), names ...string) {
		for _, n := range names {
			m[n] = wrap(fn, n)
		}
	}
	register(s.callExtraObserve,
		"list_frames", "wait", "list_console_messages", "observe",
		"list_network_requests", "get_network_request", "fingerprint_report",
		"behavior_probe", "check_challenge", "handoff", "diagnose", "web_vitals",
	)
	register(s.callExtraReadExtract, "read", "extract", "grep", "get_html")
	register(s.callExtraInteract,
		"go_back", "go_forward", "reload", "type", "press_key", "key_down", "key_up",
		"mouse", "human_pause", "hover", "drop", "select_option", "scroll", "drag",
		"handle_dialog", "upload_file", "fill_form", "act", "batch",
	)
	register(s.callExtraState,
		"resize", "emulate", "permissions", "clipboard", "tabs", "session",
		"get_cookies", "set_cookies", "clear_cookies", "local_storage", "session_storage",
		"save_state", "load_state", "route", "list_routes", "unroute",
		"profile_create", "profile_show", "profile_export", "profile_list", "close_browser",
	)
	register(s.callExtraMedia,
		"screenshot", "pdf", "trace_start", "trace_stop", "trace_analyze", "trace_export",
		"screencast_start", "screencast_stop", "heap_snapshot", "export_har",
		"performance_metrics", "downloads", "lighthouse_audit",
	)
	register(s.callPipelineTool,
		"dismiss_consent", "wait_idle", "parallel_tabs", "scroll_collect",
		"watch_extract", "download_assets",
	)
	return m
}

func sameNormalizedURL(a, b string) bool {
	if a == b {
		return true
	}
	ua, errA := url.Parse(strings.TrimSpace(a))
	ub, errB := url.Parse(strings.TrimSpace(b))
	if errA != nil || errB != nil {
		return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
	}
	if !strings.EqualFold(ua.Scheme, ub.Scheme) || normalizedURLHost(ua) != normalizedURLHost(ub) {
		return false
	}
	pa := ua.EscapedPath()
	pb := ub.EscapedPath()
	if pa == "" {
		pa = "/"
	}
	if pb == "" {
		pb = "/"
	}
	return pa == pb && ua.RawQuery == ub.RawQuery
}

// normalizedURLHost lowercases the host and drops the default port for the
// scheme so http://host:80/ and http://host/ compare equal.
func normalizedURLHost(u *url.URL) string {
	host := strings.ToLower(u.Host)
	switch {
	case strings.EqualFold(u.Scheme, "http") && strings.HasSuffix(host, ":80"):
		host = strings.TrimSuffix(host, ":80")
	case strings.EqualFold(u.Scheme, "https") && strings.HasSuffix(host, ":443"):
		host = strings.TrimSuffix(host, ":443")
	}
	return host
}
