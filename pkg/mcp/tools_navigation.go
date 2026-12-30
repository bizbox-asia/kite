package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func (s *Server) handleNavigate(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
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
}

func (s *Server) handleSnapshot(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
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
}
