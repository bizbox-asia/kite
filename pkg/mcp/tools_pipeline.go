package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func (s *Server) callPipelineTool(ctx context.Context, name string, args map[string]any) (ToolResult, bool, *rpcError) {
	switch name {
	case "dismiss_consent":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		allowAccept, _ := args["allow_accept"].(bool)
		res, err := p.DismissConsentWith(ctx, kite.ConsentOptions{AllowAccept: allowAccept})
		if err != nil {
			return toolError(err), true, nil
		}
		out := jsonText(res)
		out.StructuredContent = res
		return out, true, nil

	case "wait_idle":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		idleMs := 300
		if n, ok := numberArg(args, "idle_ms"); ok {
			idleMs = int(n)
		}
		maxInflight := 0
		if n, ok := numberArg(args, "max_inflight"); ok {
			maxInflight = int(n)
		}
		timeout := 30 * time.Second
		if n, ok := numberArg(args, "timeout_ms"); ok && n > 0 {
			timeout = time.Duration(n) * time.Millisecond
		}
		if err := p.WaitIdle(ctx, kite.WaitIdleOptions{
			IdleMs:      idleMs,
			Timeout:     timeout,
			MaxInflight: maxInflight,
		}); err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Page idle (idle_ms=%d, max_inflight=%d)", idleMs, maxInflight)), true, nil

	case "parallel_tabs":
		return s.handleParallelTabs(ctx, args), true, nil

	case "scroll_collect":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		opts := kite.ScrollCollectOptions{
			Selector: stringOr(args, "selector", ""),
			Frame:    stringOr(args, "frame", ""),
		}
		if raw, ok := args["fields"]; ok && raw != nil {
			fields, err := decodeArg[map[string]kite.ExtractField](args, "fields")
			if err != nil {
				return toolError(fmt.Errorf("scroll_collect: fields: %w", err)), true, nil
			}
			opts.Fields = fields
		}
		if raw, ok := args["dedupe_by"]; ok && raw != nil {
			opts.DedupeBy = stringSliceFromSchema(raw)
		}
		if n, ok := numberArg(args, "max_scrolls"); ok {
			opts.MaxScrolls = int(n)
		}
		if n, ok := numberArg(args, "max_items"); ok {
			opts.MaxItems = int(n)
		}
		if n, ok := numberArg(args, "scroll_pause_ms"); ok {
			opts.ScrollPauseMs = int(n)
		}
		if hOpts, err := parseHumanArgs(args); err != nil {
			return toolError(err), true, nil
		} else if hOpts != nil {
			opts.Human = hOpts
		}
		res, err := p.ScrollCollect(ctx, opts)
		if err != nil {
			return toolError(err), true, nil
		}
		out := jsonText(res)
		out.StructuredContent = res
		return out, true, nil

	case "watch_extract":
		return s.handleWatchExtract(ctx, args), true, nil

	case "download_assets":
		return s.handleDownloadAssets(ctx, args), true, nil
	}
	return ToolResult{}, false, nil
}

type parallelTabTask struct {
	URL      string                       `json:"url"`
	Mode     string                       `json:"mode,omitempty"`
	Selector string                       `json:"selector,omitempty"`
	Fields   map[string]kite.ExtractField `json:"fields,omitempty"`
	ReadMode string                       `json:"read_mode,omitempty"`
}

type parallelTabResult struct {
	Index  int    `json:"index"`
	URL    string `json:"url"`
	OK     bool   `json:"ok"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

func (s *Server) handleParallelTabs(ctx context.Context, args map[string]any) ToolResult {
	tasks, err := decodeArg[[]parallelTabTask](args, "tasks")
	if err != nil {
		return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "parallel_tabs: " + err.Error()})
	}
	if len(tasks) == 0 {
		return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "parallel_tabs: tasks must be non-empty"})
	}
	if len(tasks) > 32 {
		return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "parallel_tabs: maximum 32 tasks"})
	}
	conc := 3
	if n, ok := numberArg(args, "concurrency"); ok && n > 0 {
		conc = int(n)
	}
	if conc > 8 {
		conc = 8
	}
	timeout := 20 * time.Second
	if n, ok := numberArg(args, "timeout_ms"); ok && n > 0 {
		timeout = time.Duration(n) * time.Millisecond
	}
	b, err := s.ensureBrowser(ctx)
	if err != nil {
		return toolError(err)
	}

	results := make([]parallelTabResult, len(tasks))
	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup
	for i, task := range tasks {
		results[i] = parallelTabResult{Index: i, URL: task.URL}
		wg.Add(1)
		go func(idx int, t parallelTabTask) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[idx].Error = ctx.Err().Error()
				return
			}
			if err := s.validateURLPolicy(t.URL); err != nil {
				results[idx].Error = err.Error()
				return
			}
			tctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			p, err := b.NewPage(tctx, "", false)
			if err != nil {
				results[idx].Error = err.Error()
				return
			}
			defer func() { _ = p.Close(context.Background()) }()
			if err := p.Navigate(tctx, t.URL); err != nil {
				results[idx].Error = err.Error()
				return
			}
			mode := strings.ToLower(strings.TrimSpace(t.Mode))
			if mode == "" {
				if len(t.Fields) > 0 || t.Selector != "" {
					mode = "extract"
				} else {
					mode = "read"
				}
			}
			switch mode {
			case "read":
				md, rErr := p.Read(tctx, kite.ReadOptions{Mode: t.ReadMode})
				if rErr != nil {
					results[idx].Error = rErr.Error()
					return
				}
				results[idx].OK = true
				results[idx].Result = md
			case "extract":
				ex, eErr := p.Extract(tctx, kite.ExtractOptions{Mode: "schema", Selector: t.Selector, Fields: t.Fields})
				if eErr != nil {
					results[idx].Error = eErr.Error()
					return
				}
				results[idx].OK = true
				results[idx].Result = ex
			case "diagnose":
				diag, dErr := p.Diagnose(tctx)
				if dErr != nil {
					results[idx].Error = dErr.Error()
					return
				}
				results[idx].OK = true
				results[idx].Result = diag
			case "metadata":
				meta, mErr := p.Metadata(tctx)
				if mErr != nil {
					results[idx].Error = mErr.Error()
					return
				}
				results[idx].OK = true
				results[idx].Result = meta
			default:
				results[idx].Error = fmt.Sprintf("unsupported task mode %q", t.Mode)
			}
		}(i, task)
	}
	wg.Wait()
	payload := map[string]any{"results": results, "count": len(results)}
	out := jsonText(payload)
	out.StructuredContent = payload
	return out
}

func (s *Server) handleWatchExtract(ctx context.Context, args map[string]any) ToolResult {
	baselinePath := strings.TrimSpace(stringOr(args, "baseline_path", ""))
	keyField := strings.TrimSpace(stringOr(args, "key_field", ""))
	if baselinePath == "" || keyField == "" {
		return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "watch_extract: baseline_path and key_field are required"})
	}
	updateBaseline, _ := args["update_baseline"].(bool)

	p, err := s.currentPage(ctx)
	if err != nil {
		return toolError(err)
	}
	exOpts, err := parseExtractOptions(args)
	if err != nil {
		return toolError(err)
	}
	if exOpts.Mode == "" {
		exOpts.Mode = "schema"
	}
	res, err := p.Extract(ctx, exOpts)
	if err != nil {
		return toolError(err)
	}

	pp := s.pathPolicy()
	var prev []map[string]any
	baselineExists := false
	if raw, _, rErr := pp.ReadFile(baselinePath); rErr == nil {
		baselineExists = true
		if uErr := json.Unmarshal(raw, &prev); uErr != nil {
			return toolError(fmt.Errorf("watch_extract: parse baseline %q: %w", baselinePath, uErr))
		}
	} else if !errors.Is(rErr, fs.ErrNotExist) {
		// Reject path traversal / policy errors strictly.
		if strings.Contains(rErr.Error(), "path") || strings.Contains(rErr.Error(), "outside") || strings.Contains(rErr.Error(), "symlink") || strings.Contains(rErr.Error(), "disabled") {
			return toolError(rErr)
		}
	}

	diff, err := kite.DiffExtractedItems(prev, res.Items, keyField)
	if err != nil {
		return toolError(err)
	}

	updated := false
	if updateBaseline {
		b, mErr := json.MarshalIndent(res.Items, "", "  ")
		if mErr != nil {
			return toolError(mErr)
		}
		writePolicy := pp
		writePolicy.AllowOverwrite = true
		if _, wErr := writePolicy.WriteFile(baselinePath, b); wErr != nil {
			return toolError(wErr)
		}
		updated = true
	}

	payload := map[string]any{
		"baseline_path":    baselinePath,
		"baseline_existed": baselineExists,
		"baseline_updated": updated,
		"key_field":        keyField,
		"total_items":      len(res.Items),
		"added":            diff.Added,
		"removed":          diff.Removed,
		"changed":          diff.Changed,
	}
	out := jsonText(payload)
	out.StructuredContent = payload
	return out
}

func (s *Server) handleDownloadAssets(ctx context.Context, args map[string]any) ToolResult {
	saveDir := strings.TrimSpace(stringOr(args, "save_dir", ""))
	if saveDir == "" {
		return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "download_assets: save_dir is required"})
	}
	pp := s.pathPolicy()
	resolvedDir, err := pp.EnsureDir(saveDir)
	if err != nil {
		return toolError(err)
	}

	var urls []string
	if raw, ok := args["urls"]; ok && raw != nil {
		urls = append(urls, stringSliceFromSchema(raw)...)
	}
	if raw, ok := args["from_extract"]; ok && raw != nil {
		src, err := decodeArg[struct {
			Selector string `json:"selector"`
			Field    string `json:"field"`
			Attr     string `json:"attr,omitempty"`
		}](args, "from_extract")
		if err != nil || src.Selector == "" || src.Field == "" {
			return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "download_assets: from_extract requires selector and field"})
		}
		attr := src.Attr
		if attr == "" {
			attr = "src"
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err)
		}
		ex, err := p.Extract(ctx, kite.ExtractOptions{
			Mode:     "schema",
			Selector: src.Selector,
			Fields:   map[string]kite.ExtractField{src.Field: {Attr: attr}},
		})
		if err != nil {
			return toolError(err)
		}
		pageURL, _, _ := pageInfo(ctx, p)
		baseU, _ := url.Parse(pageURL)
		for _, it := range ex.Items {
			u, _ := it[src.Field].(string)
			u = strings.TrimSpace(u)
			if u == "" {
				continue
			}
			if baseU != nil {
				if parsed, pErr := url.Parse(u); pErr == nil {
					u = baseU.ResolveReference(parsed).String()
				}
			}
			urls = append(urls, u)
		}
	}

	var maxBytes int64
	if n, ok := numberArg(args, "max_bytes"); ok && n > 0 {
		maxBytes = int64(n)
	}
	conc := 3
	if n, ok := numberArg(args, "concurrency"); ok && n > 0 {
		conc = int(n)
	}
	dedupe := true
	if d, ok := args["dedupe"].(bool); ok {
		dedupe = d
	}

	res, err := kite.DownloadAssets(ctx, kite.AssetDownloadOptions{
		URLs:        urls,
		SaveDir:     resolvedDir,
		MaxBytes:    maxBytes,
		Concurrency: conc,
		Dedupe:      dedupe,
		URLPolicy:   s.validateURLPolicy,
	})
	if err != nil {
		return toolError(err)
	}
	out := jsonText(res)
	out.StructuredContent = res
	return out
}
