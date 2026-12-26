package kite

import (
	"context"
	"encoding/json"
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
	cached := p.lastLoadRes
	p.mu.RUnlock()

	if hasCache {
		var curMut int64 = -1
		if mv, err := p.evalInternal(ctx, "window.__kite_mut ? window.__kite_mut.n : -1"); err == nil && mv.Unmarshal(&curMut) == nil && curMut >= 0 && curMut == lastMut {
			cached.CacheHit = true
			return cached, nil
		}
	}

	var out PageLoadResult
	var err error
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
		if info, iErr := p.evalInternal(ctx, `() => ({ url: location.href, title: document.title || '', mut: window.__kite_mut ? window.__kite_mut.n : -1 })`); iErr == nil {
			var meta struct {
				URL   string `json:"url"`
				Title string `json:"title"`
				Mut   int64  `json:"mut"`
			}
			if info.Unmarshal(&meta) == nil {
				if out.URL == "" {
					out.URL = meta.URL
				}
				if out.Title == "" {
					out.Title = meta.Title
				}
				out.MutSeq = meta.Mut
			}
		}
	} else {
		var mut int64 = -1
		if mv, mErr := p.evalInternal(ctx, "window.__kite_mut ? window.__kite_mut.n : -1"); mErr == nil {
			_ = mv.Unmarshal(&mut)
		}
		out.MutSeq = mut
	}

	p.mu.Lock()
	p.hasLastLoad = true
	p.lastLoadKey = key
	p.lastLoadMut = out.MutSeq
	p.lastLoadRes = out
	p.mu.Unlock()
	return out, nil
}
