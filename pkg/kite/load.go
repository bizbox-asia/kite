package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// LoadOptions configures single-roundtrip ReadStructured and NavigateAndExtract.
type LoadOptions struct {
	IncludeMarkdown   bool            `json:"includeMarkdown,omitempty"`
	IncludeMetadata   bool            `json:"includeMetadata,omitempty"`
	IncludeTables     bool            `json:"includeTables,omitempty"`
	IncludePagination bool            `json:"includePagination,omitempty"`
	Read              ReadOptions     `json:"read,omitempty"`
	Extract           *ExtractOptions `json:"extract,omitempty"`
}

// PageLoadResult holds combined read, metadata, extract, and pagination output.
type PageLoadResult struct {
	URL        string          `json:"url"`
	Title      string          `json:"title"`
	Markdown   string          `json:"markdown,omitempty"`
	Metadata   *PageMetadata   `json:"metadata,omitempty"`
	Extract    *ExtractResult  `json:"extract,omitempty"`
	Pagination *PaginationInfo `json:"pagination,omitempty"`
	MutSeq     int64           `json:"mutSeq"`
	CacheHit   bool            `json:"cacheHit,omitempty"`
}

// NavigateAndExtract navigates to url and returns structured page data.
func (p *Page) NavigateAndExtract(ctx context.Context, url string, opts LoadOptions) (PageLoadResult, error) {
	if err := p.Navigate(ctx, url); err != nil {
		return PageLoadResult{}, err
	}
	return p.ReadStructured(ctx, opts)
}

// ReadStructured collects markdown, metadata, tables/extract, and pagination in one pass with mutation-counter caching.
func (p *Page) ReadStructured(ctx context.Context, opts LoadOptions) (PageLoadResult, error) {
	if p.closed.Load() {
		return PageLoadResult{}, ErrPageClosed
	}

	keyBytes, _ := json.Marshal(opts)
	key := string(keyBytes)

	p.mu.RLock()
	hasCache := p.hasLastLoad && p.lastLoadKey == key
	lastMut := p.lastLoadMut
	lastTime := p.lastLoadTime
	cached := p.lastLoadRes
	p.mu.RUnlock()

	if hasCache && lastMut >= 0 {
		var cur struct {
			N int64   `json:"n"`
			U string  `json:"u"`
			T float64 `json:"t"`
		}
		if mv, err := p.evalInternal(ctx, "({n: window.__kite_mut ? window.__kite_mut.n : -1, u: location.href, t: (typeof performance !== 'undefined' && performance.timeOrigin) || 0})"); err == nil && mv.Unmarshal(&cur) == nil && cur.N >= 0 && cur.N == lastMut && cur.U == cached.URL && sameTimeOrigin(cur.T, lastTime) {
			cached.CacheHit = true
			return cached, nil
		}
	}

	var out PageLoadResult
	var err error
	if canSingleRoundtripLoad(opts) {
		var timeOrigin float64
		out, timeOrigin, err = p.readStructuredSingleRoundtrip(ctx, opts)
		if err != nil {
			return PageLoadResult{}, err
		}
		p.mu.Lock()
		p.hasLastLoad = true
		p.lastLoadKey = key
		p.lastLoadMut = out.MutSeq
		p.lastLoadTime = timeOrigin
		p.lastLoadRes = out
		p.mu.Unlock()
		return out, nil
	}
	var timeOrigin float64
	if opts.IncludeMarkdown {
		rOpts := opts.Read
		out.Markdown, err = p.Read(ctx, rOpts)
		if err != nil {
			return PageLoadResult{}, err
		}
	}
	if opts.IncludeMetadata {
		m, mErr := p.Metadata(ctx)
		if mErr != nil {
			return PageLoadResult{}, mErr
		}
		out.Metadata = &m
		out.URL = m.URL
		out.Title = m.Title
	}
	if opts.IncludeTables || opts.Extract != nil {
		eOpts := ExtractOptions{Mode: "tables"}
		if opts.Extract != nil {
			eOpts = *opts.Extract
		}
		ex, exErr := p.Extract(ctx, eOpts)
		if exErr != nil {
			return PageLoadResult{}, exErr
		}
		out.Extract = &ex
		if out.URL == "" && ex.Diagnostics != nil {
			out.URL = ex.Diagnostics.URL
		}
	}
	if opts.IncludePagination {
		pg, pgErr := p.Pagination(ctx)
		if pgErr != nil {
			return PageLoadResult{}, pgErr
		}
		out.Pagination = &pg
	}
	if out.URL == "" || out.Title == "" {
		if info, iErr := p.evalInternal(ctx, `() => ({ url: location.href, title: document.title || '', mut: window.__kite_mut ? window.__kite_mut.n : -1, timeOrigin: (typeof performance !== 'undefined' && performance.timeOrigin) || 0 })`); iErr == nil {
			var meta struct {
				URL        string  `json:"url"`
				Title      string  `json:"title"`
				Mut        int64   `json:"mut"`
				TimeOrigin float64 `json:"timeOrigin"`
			}
			if info.Unmarshal(&meta) == nil {
				if out.URL == "" {
					out.URL = meta.URL
				}
				if out.Title == "" {
					out.Title = meta.Title
				}
				out.MutSeq = meta.Mut
				timeOrigin = meta.TimeOrigin
			}
		}
	} else {
		var probe struct {
			N int64   `json:"n"`
			T float64 `json:"t"`
		}
		if mv, mErr := p.evalInternal(ctx, "({n: window.__kite_mut ? window.__kite_mut.n : -1, t: (typeof performance !== 'undefined' && performance.timeOrigin) || 0})"); mErr == nil {
			if mv.Unmarshal(&probe) == nil {
				out.MutSeq = probe.N
				timeOrigin = probe.T
			}
		}
	}

	p.mu.Lock()
	p.hasLastLoad = true
	p.lastLoadKey = key
	p.lastLoadMut = out.MutSeq
	p.lastLoadTime = timeOrigin
	p.lastLoadRes = out
	p.mu.Unlock()
	return out, nil
}

func canSingleRoundtripLoad(opts LoadOptions) bool {
	if opts.Read.ScrollSteps > 0 || opts.Read.WaitMs > 0 || opts.Read.Diff || opts.Read.WithRefs || opts.Read.SaveTo != "" {
		return false
	}
	if opts.Read.Frame != "" && opts.Read.Frame != "main" {
		return false
	}
	if opts.Extract != nil {
		ex := opts.Extract
		if ex.ScrollSteps > 0 || ex.WaitMs > 0 || ex.WithRefs || len(ex.AutoFields) > 0 || ex.IncludePagination {
			return false
		}
		if ex.Frame != "" && ex.Frame != "main" {
			return false
		}
		switch ex.Mode {
		case "", "tables", "schema", "kv", "cards":
		default:
			return false
		}
	}
	return true
}

func (p *Page) readStructuredSingleRoundtrip(ctx context.Context, opts LoadOptions) (PageLoadResult, float64, error) {
	p.opMu.Lock()
	defer p.opMu.Unlock()

	start := time.Now()
	if opts.Read.Offset < 0 {
		return PageLoadResult{}, 0, fmt.Errorf("read: offset must be >= 0, got %d", opts.Read.Offset)
	}
	if opts.Read.MaxChars < 0 {
		return PageLoadResult{}, 0, fmt.Errorf("read: max_chars must be >= 0, got %d", opts.Read.MaxChars)
	}
	if opts.Read.MaxInline < 0 {
		return PageLoadResult{}, 0, fmt.Errorf("read: max_inline must be >= 0, got %d", opts.Read.MaxInline)
	}
	if opts.Read.WaitMs < 0 {
		return PageLoadResult{}, 0, fmt.Errorf("read: wait_ms must be >= 0, got %d", opts.Read.WaitMs)
	}
	if opts.Read.ScrollSteps < 0 {
		return PageLoadResult{}, 0, fmt.Errorf("read: scroll_steps must be >= 0, got %d", opts.Read.ScrollSteps)
	}
	closed, err := normalizeClosedDetails(opts.Read.ClosedDetails)
	if err != nil {
		return PageLoadResult{}, 0, err
	}
	includeExtract := opts.IncludeTables || opts.Extract != nil
	var exOpts ExtractOptions
	exMode := "tables"
	if includeExtract {
		exOpts = ExtractOptions{Mode: "tables"}
		if opts.Extract != nil {
			exOpts = *opts.Extract
		}
		if exOpts.Mode == "schema" && len(exOpts.Fields) == 0 {
			return PageLoadResult{}, 0, &KiteError{Code: ErrCodeInvalidArg, Message: "extract: mode=\"schema\" requires fields"}
		}
		if err := validateExtractFields(exOpts.Fields, 0); err != nil {
			return PageLoadResult{}, 0, err
		}
		if exOpts.Mode != "" {
			exMode = exOpts.Mode
		} else if len(exOpts.Fields) > 0 {
			exMode = "schema"
		}
	}

	script := fmt.Sprintf(`(opts) => {
  const out = {
    url: location.href,
    title: document.title || '',
    mut: window.__kite_mut ? window.__kite_mut.n : -1,
    timeOrigin: (typeof performance !== 'undefined' && performance.timeOrigin) || 0,
  };
  if (opts.includeMarkdown) {
    const r = (%s)(opts.read || {});
    if (r === null) {
      out.readMissing = true;
    } else {
      out.markdown = r.markdown;
      if (typeof r.mut === 'number' && r.mut >= 0) out.mut = r.mut;
    }
  }
  if (opts.includeMetadata) {
    out.metadataRaw = (%s)();
  }
  if (opts.includeExtract) {
    out.extractRaw = (%s)(opts.extract || {});
  }
  if (opts.includePagination) {
    out.pagination = (%s)({ bindRefs: true });
  }
  return out;
}`, readScript, metadataScript, extractScript, paginationScript)

	arg := map[string]any{
		"includeMarkdown":   opts.IncludeMarkdown,
		"includeMetadata":   opts.IncludeMetadata,
		"includeExtract":    includeExtract,
		"includePagination": opts.IncludePagination,
		"read": map[string]any{
			"selector":       opts.Read.Selector,
			"closedDetails":  closed,
			"includeHidden":  opts.Read.IncludeHidden,
			"frame":          opts.Read.Frame,
			"mode":           opts.Read.Mode,
			"metadata":       opts.Read.Metadata,
			"metadataFormat": opts.Read.MetadataFormat,
			"withRefs":       false,
		},
		"extract": map[string]any{
			"mode":          exMode,
			"selector":      exOpts.Selector,
			"fields":        exOpts.Fields,
			"includeHidden": exOpts.IncludeHidden,
			"textClean":     exOpts.TextClean,
			"shadowDom":     exOpts.ShadowDOM,
			"withRefs":      false,
		},
	}

	v, err := p.evalInternal(ctx, script, arg)
	if err != nil {
		return PageLoadResult{}, 0, err
	}
	var raw struct {
		URL         string              `json:"url"`
		Title       string              `json:"title"`
		Mut         int64               `json:"mut"`
		TimeOrigin  float64             `json:"timeOrigin"`
		ReadMissing bool                `json:"readMissing"`
		Markdown    string              `json:"markdown"`
		MetadataRaw *rawMetadataPayload `json:"metadataRaw"`
		ExtractRaw  *rawExtractPayload  `json:"extractRaw"`
		Pagination  *PaginationInfo     `json:"pagination"`
	}
	if err := v.Unmarshal(&raw); err != nil {
		return PageLoadResult{}, 0, err
	}
	if raw.ReadMissing {
		return PageLoadResult{}, 0, fmt.Errorf("read: selector %q not found", opts.Read.Selector)
	}
	out := PageLoadResult{
		URL:        raw.URL,
		Title:      raw.Title,
		MutSeq:     raw.Mut,
		Pagination: raw.Pagination,
	}
	if opts.IncludeMarkdown {
		out.Markdown = paginateRead(raw.Markdown, opts.Read.Offset, opts.Read.MaxChars)
		p.mu.Lock()
		p.lastReadFull = raw.Markdown
		p.lastReadMut = raw.Mut
		p.lastReadTime = raw.TimeOrigin
		p.lastReadOpts = opts.Read
		p.hasLastRead = !opts.Read.WithRefs
		p.mu.Unlock()
	}
	if raw.MetadataRaw != nil {
		m := buildPageMetadata(*raw.MetadataRaw)
		out.Metadata = &m
		if m.URL != "" {
			out.URL = m.URL
		}
		if m.Title != "" {
			out.Title = m.Title
		}
	}
	if raw.ExtractRaw != nil {
		ex, exErr := buildExtractResult(*raw.ExtractRaw, exOpts, exMode, start)
		if exErr != nil {
			return PageLoadResult{}, 0, exErr
		}
		out.Extract = &ex
	}
	return out, raw.TimeOrigin, nil
}
