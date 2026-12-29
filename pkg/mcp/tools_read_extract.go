package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func (s *Server) callExtraReadExtract(ctx context.Context, name string, args map[string]any) (ToolResult, bool, *rpcError) {
	switch name {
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
			res.StructuredContent = map[string]any{"ok": true, "data": "", "saved_to": path, "bytes": len(full)}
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
				"ok":        true,
				"data":      preview,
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
			for _, k := range []string{"mode", "selector", "fields", "items_from", "output_schema", "dedupe_by", "result"} {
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
		if modeStr, _ := args["mode"].(string); modeStr == "schema_org" {
			schemaType, _ := args["schema_type"].(string)
			var schemaMap map[string]any
			if rawMap, ok := args["schema_map"]; ok && rawMap != nil {
				var mapErr error
				schemaMap, mapErr = decodeArg[map[string]any](args, "schema_map")
				if mapErr != nil {
					return toolError(fmt.Errorf("extract: schema_map: %w", mapErr)), true, nil
				}
			}
			var sr kite.SchemaOrgResult
			if len(schemaMap) > 0 {
				sr, err = p.ApplySchemaMap(ctx, schemaMap, schemaType)
			} else {
				sr, err = p.ExtractSchemaOrg(ctx, schemaType)
			}
			if err != nil {
				return toolError(err), true, nil
			}
			scOut, b, mErr := redactSchemaOrgResult(&sr, s.includeSecrets())
			if mErr != nil {
				return toolError(mErr), true, nil
			}
			autoRel := fmt.Sprintf("extract/schema-%d.json", time.Now().UnixNano())
			outRes := s.deliverTextOutput(args, autoRel, string(b))
			if !outRes.IsError && outRes.StructuredContent == nil {
				outRes.StructuredContent = scOut
			}
			return outRes, true, nil
		}
		opts, err := parseExtractOptions(args)
		if err != nil {
			return toolError(err), true, nil
		}
		if rawURLs, ok := args["urls"]; ok && rawURLs != nil {
			urls, uErr := decodeArg[[]string](args, "urls")
			if uErr != nil {
				return toolError(fmt.Errorf("extract: urls: %w", uErr)), true, nil
			}
			if len(urls) == 0 {
				return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "extract: urls must not be empty"}), true, nil
			}
			for _, u := range urls {
				if vErr := s.validateURLPolicy(u); vErr != nil {
					return toolError(vErr), true, nil
				}
			}
			pgOptsPtr, pgErr := s.parsePaginationOptions(args)
			if pgErr != nil {
				return toolError(pgErr), true, nil
			}
			concurrency := 1
			if n, ok := numberArg(args, "url_concurrency"); ok {
				concurrency = int(n)
			}
			timeoutMs := 15000
			if n, ok := numberArg(args, "per_url_timeout_ms"); ok {
				if n <= 0 {
					return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "extract: per_url_timeout_ms must be > 0"}), true, nil
				}
				timeoutMs = int(n)
			}
			failFast, _ := args["fail_fast"].(bool)
			multiRes, mErr := p.ExtractURLs(ctx, urls, opts, pgOptsPtr, kite.ExtractURLOptions{
				Concurrency:   concurrency,
				PerURLTimeout: time.Duration(timeoutMs) * time.Millisecond,
				FailFast:      failFast,
			})
			if mErr != nil {
				return toolError(mErr), true, nil
			}
			mb, jErr := json.Marshal(multiRes)
			if jErr != nil {
				return toolError(jErr), true, nil
			}
			out := toolText(string(mb))
			out.StructuredContent = multiRes
			return out, true, nil
		}
		var res kite.ExtractResult
		if pgOptsPtr, pgErr := s.parsePaginationOptions(args); pgErr != nil {
			return toolError(pgErr), true, nil
		} else if pgOptsPtr != nil {
			res, err = p.ExtractPaginated(ctx, opts, *pgOptsPtr)
		} else {
			if opts.Follow != nil {
				opts.Follow.URLPolicy = s.validateURLPolicy
			}
			res, err = p.Extract(ctx, opts)
		}
		if err != nil {
			return toolError(err), true, nil
		}
		redactExtractResult(&res, s.includeSecrets())

		violations, schemaErrRes := validateExtractOutputSchema(args, res)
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

	}
	return ToolResult{}, false, nil
}

func (s *Server) parsePaginationOptions(args map[string]any) (*kite.PaginationOptions, error) {
	rawPg, ok := args["pagination"]
	if !ok || rawPg == nil {
		return nil, nil
	}
	pgMap, pgErr := decodeArg[map[string]any](args, "pagination")
	if pgErr != nil {
		return nil, fmt.Errorf("extract: pagination: %w", pgErr)
	}
	var pgOpts kite.PaginationOptions
	pgOpts.NextSelector, _ = pgMap["next_selector"].(string)
	pgOpts.RelNext, _ = pgMap["rel_next"].(bool)
	if mp, ok := numberArg(pgMap, "max_pages"); ok {
		pgOpts.MaxPages = int(mp)
	}
	if capped := s.effectiveMaxPages(); capped > 0 && (pgOpts.MaxPages <= 0 || pgOpts.MaxPages > capped) {
		pgOpts.MaxPages = capped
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
	pgOpts.OnPageError, _ = pgMap["on_page_error"].(string)
	if rawCp, ok := pgMap["checkpoint"]; ok && rawCp != nil {
		cpMap, cpErr := decodeArg[map[string]any](pgMap, "checkpoint")
		if cpErr != nil {
			return nil, fmt.Errorf("extract: pagination.checkpoint: %w", cpErr)
		}
		cpPath, _ := cpMap["path"].(string)
		if strings.TrimSpace(cpPath) == "" {
			return nil, errors.New("extract: pagination.checkpoint.path is required")
		}
		abs, pErr := s.pathPolicy().OutputPath(cpPath)
		if pErr != nil {
			return nil, pErr
		}
		resume, _ := cpMap["resume"].(bool)
		pgOpts.Checkpoint = &kite.CrawlCheckpointOptions{Path: abs, Resume: resume}
	}
	if streamTo, _ := args["stream_to"].(string); strings.TrimSpace(streamTo) != "" {
		abs, pErr := s.pathPolicy().OutputPath(streamTo)
		if pErr != nil {
			return nil, pErr
		}
		pgOpts.StreamTo = abs
		pgOpts.StreamLabel = streamTo
	}
	return &pgOpts, nil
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
	opts.Result, _ = args["result"].(string)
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
	if raw, ok := args["items_from"]; ok && raw != nil {
		itemSrc, err := decodeArg[kite.ExtractItemSource](args, "items_from")
		if err != nil {
			return opts, fmt.Errorf("extract: items_from: %w", err)
		}
		opts.ItemsFrom = &itemSrc
	}
	if raw, ok := args["follow"]; ok && raw != nil {
		followOpts, err := decodeArg[kite.FollowOptions](args, "follow")
		if err != nil {
			return opts, fmt.Errorf("extract: follow: %w", err)
		}
		opts.Follow = &followOpts
	}
	return opts, nil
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

func validateExtractOutputSchema(args map[string]any, res kite.ExtractResult) ([]SchemaViolation, *ToolResult) {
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
	var violations []SchemaViolation
	if resultArg, _ := args["result"].(string); resultArg == "shape" && res.Shape != nil {
		// Validate the dynamic shape itself (single object or array of objects).
		var shapeJSON any
		if b, mErr := json.Marshal(res.Shape); mErr == nil {
			_ = json.Unmarshal(b, &shapeJSON)
		}
		if arr, isArr := shapeJSON.([]any); isArr && outSchema["type"] != "array" {
			for i, it := range arr {
				violations = append(violations, validateJSONValue(fmt.Sprintf("shape[%d]", i), outSchema, it)...)
				if len(violations) >= 50 {
					violations = violations[:50]
					break
				}
			}
		} else {
			violations = validateJSONValue("shape", outSchema, shapeJSON)
		}
	} else {
		items := res.Items
		// Round-trip items through JSON so typed Go structs/numbers match JSON Schema primitives.
		var jsonItems []any
		if len(items) > 0 {
			if b, mErr := json.Marshal(items); mErr == nil {
				_ = json.Unmarshal(b, &jsonItems)
			}
		}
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
