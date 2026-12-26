package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ExtractField describes one field to extract from each matched container.
type ExtractField struct {
	// Selector is a CSS selector relative to the container (empty = container itself).
	Selector string `json:"selector,omitempty"`
	// Selectors is an ordered fallback chain of CSS selectors; first match wins.
	Selectors []string `json:"selectors,omitempty"`
	// XPath is a relative XPath expression evaluated against the container.
	XPath string `json:"xpath,omitempty"`
	// Attr extracts this attribute instead of textContent/innerText.
	Attr string `json:"attr,omitempty"`
	// TextMode controls how text/HTML is read: "inner_text" (default), "text_content",
	// "inner_html", "outer_html", or "src_lazy".
	TextMode string `json:"textMode,omitempty"`
	// All returns all matching values as a slice instead of the first match.
	All bool `json:"all,omitempty"`
	// Type coerces extracted text: "string", "int", "number", "bool", "money", "date", "url", "html", "json".
	Type string `json:"type,omitempty"`
	// Regex extracts group 1 (or group 0 if no submatch) before type coercion.
	Regex string `json:"regex,omitempty"`
	// RegexGroup selects the regexp capture group (default 1 when a group exists, else 0).
	RegexGroup int `json:"regexGroup,omitempty"`
	// Transforms applies ordered string transforms ("trim", "collapse_ws", "lower", "upper",
	// "digits", "split:<sep>", "strip_prefix:<s>", "strip_suffix:<s>").
	Transforms []string `json:"transforms,omitempty"`
	// Default is used when the element is missing or empty.
	Default any `json:"default,omitempty"`
	// NullOnMiss returns nil instead of "" when no element matches.
	NullOnMiss bool `json:"nullOnMiss,omitempty"`
	// ResolveURL resolves relative URLs against document.baseURI (auto-true for Type=="url" or href/src/action/poster).
	ResolveURL bool `json:"resolveUrl,omitempty"`
	// ItemSelector scopes repeating nested sub-items when Fields is set.
	ItemSelector string `json:"itemSelector,omitempty"`
	// Fields extracts nested sub-objects (or []map[string]any when All is true).
	Fields map[string]ExtractField `json:"fields,omitempty"`
	// Required marks a field as required for validation.
	Required bool `json:"required,omitempty"`
	// Pattern validates string values against a Go regexp.
	Pattern string `json:"pattern,omitempty"`
	// Enum restricts values to the listed strings.
	Enum []string `json:"enum,omitempty"`
	// Min and Max validate numeric bounds.
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
	// Trim controls whitespace trimming (default true).
	Trim *bool `json:"trim,omitempty"`
	// Ref registers the matched element in window.__kite_refs and returns its "eN" ref string.
	Ref bool `json:"ref,omitempty"`
}

// ExtractOptions configures Page.Extract.
type ExtractOptions struct {
	// Mode is "tables", "schema", "metadata", "kv", "cards", "auto", or "" (auto-detected from Fields/Selector).
	Mode string `json:"mode,omitempty"`
	// Selector scopes container elements (for schema) or table elements (for tables).
	Selector string `json:"selector,omitempty"`
	// Fields maps output keys to field extraction rules.
	Fields map[string]ExtractField `json:"fields,omitempty"`
	// IncludeHidden includes hidden elements when true.
	IncludeHidden bool `json:"includeHidden,omitempty"`
	// TableFormat controls table output: "rows" (default), "records", or "both".
	TableFormat string `json:"tableFormat,omitempty"`
	// TextClean controls cell/text cleaning: "" / "default" or "raw".
	TextClean string `json:"textClean,omitempty"`
	// IncludeDiagnostics populates ExtractResult.Diagnostics (default true when nil).
	IncludeDiagnostics *bool `json:"includeDiagnostics,omitempty"`
	// Frame scopes extraction to a frame ref ("main", "f1", ...).
	Frame string `json:"frame,omitempty"`
	// WaitMs waits up to this many ms before extracting.
	WaitMs int `json:"waitMs,omitempty"`
	// ScrollSteps scrolls down N viewport heights before extracting.
	ScrollSteps int `json:"scrollSteps,omitempty"`
	// Limit caps returned items (0 = unlimited).
	Limit int `json:"limit,omitempty"`
	// ItemOffset skips the first N extracted items.
	ItemOffset int `json:"itemOffset,omitempty"`
	// AutoFields resolves canonical fields via AutoExtract (used when AutoFields is non-empty or mode=="auto").
	AutoFields []string `json:"autoFields,omitempty"`
	// IncludePagination detects pagination links/cursors and attaches ExtractResult.Pagination.
	IncludePagination bool `json:"includePagination,omitempty"`
	// SameOriginOnly filters discovered links to same-origin URLs in mode=="links"|"auto".
	SameOriginOnly bool `json:"sameOriginOnly,omitempty"`
	// ShadowDOM controls open shadow traversal: "" / "open" (default) or "none".
	ShadowDOM string `json:"shadowDom,omitempty"`
	// IncludeNetworkJSON correlates captured XHR JSON bodies in mode=="json".
	IncludeNetworkJSON bool `json:"includeNetworkJson,omitempty"`
	// NetworkURLContains filters correlated network JSON responses by URL substring.
	NetworkURLContains string `json:"networkUrlContains,omitempty"`
	// JSONPath filters embedded/network JSON in mode=="json".
	JSONPath string `json:"jsonPath,omitempty"`
	// MaxJSONBytes caps each embedded/network JSON payload (default 1 MiB, max 4 MiB).
	MaxJSONBytes int `json:"maxJsonBytes,omitempty"`
	// DedupeBy deduplicates extracted items by field keys (or ["*"] for full item hash).
	DedupeBy []string `json:"dedupeBy,omitempty"`
	// ValidationMode controls field validation: "" / "partial" (default) or "strict".
	ValidationMode string `json:"validationMode,omitempty"`
	// MinItems and MaxItems validate extracted item count.
	MinItems int `json:"minItems,omitempty"`
	MaxItems int `json:"maxItems,omitempty"`
	// WithRefs enables binding matched elements for fields with Ref: true into window.__kite_refs.
	WithRefs bool `json:"withRefs,omitempty"`
}

// ExtractedTable is one HTML table parsed into headers, rows, and optional records.
type ExtractedTable struct {
	Index      int                 `json:"index,omitempty"`
	ID         string              `json:"id,omitempty"`
	Caption    string              `json:"caption,omitempty"`
	Selector   string              `json:"selector,omitempty"`
	Headers    []string            `json:"headers,omitempty"`
	HeaderKeys []string            `json:"headerKeys,omitempty"`
	Rows       [][]string          `json:"rows"`
	Records    []map[string]string `json:"records,omitempty"`
	ColCount   int                 `json:"colCount,omitempty"`
	RowCount   int                 `json:"rowCount,omitempty"`
	IsKeyValue bool                `json:"isKeyValue,omitempty"`
}

// KeyValueGroup represents a detected <dl> or 2-column key-value table.
type KeyValueGroup struct {
	Kind     string            `json:"kind"` // "dl" | "table"
	Selector string            `json:"selector,omitempty"`
	Title    string            `json:"title,omitempty"`
	Pairs    map[string]string `json:"pairs"`
	Order    []string          `json:"order,omitempty"`
}

// DetectedList represents a repeating card/list container auto-detected on the page.
type DetectedList struct {
	Selector string           `json:"selector"`
	Count    int              `json:"count"`
	Score    float64          `json:"score"`
	Items    []map[string]any `json:"items"`
}

// FieldDiagnostics reports per-field match, fallback, regex, and coercion stats.
type FieldDiagnostics struct {
	MatchedCount   int            `json:"matchedCount"`
	MissedCount    int            `json:"missedCount"`
	EmptyCount     int            `json:"emptyCount"`
	RegexMisses    int            `json:"regexMisses,omitempty"`
	CoercionErrors int            `json:"coercionErrors,omitempty"`
	RequiredMisses int            `json:"requiredMisses,omitempty"`
	FallbackUsed   map[string]int `json:"fallbackUsed,omitempty"`
}

// ExtractDiagnostics summarizes extraction coverage and actionable warnings.
type ExtractDiagnostics struct {
	Mode           string                      `json:"mode"`
	Frame          string                      `json:"frame,omitempty"`
	URL            string                      `json:"url,omitempty"`
	ContainerCount int                         `json:"containerCount,omitempty"`
	MatchedVisible int                         `json:"matchedVisible,omitempty"`
	SkippedHidden  int                         `json:"skippedHidden,omitempty"`
	ItemCount      int                         `json:"itemCount,omitempty"`
	TableCount     int                         `json:"tableCount,omitempty"`
	Fields         map[string]FieldDiagnostics `json:"fields,omitempty"`
	Warnings       []string                    `json:"warnings,omitempty"`
	DurationMs     int64                       `json:"durationMs,omitempty"`
}

// ExtractResult holds structured data returned by Page.Extract.
type ExtractResult struct {
	Tables           []ExtractedTable       `json:"tables,omitempty"`
	Items            []map[string]any       `json:"items,omitempty"`
	Metadata         *PageMetadata          `json:"metadata,omitempty"`
	KeyValues        []KeyValueGroup        `json:"keyValues,omitempty"`
	DetectedLists    []DetectedList         `json:"detectedLists,omitempty"`
	Mapped           map[string]MappedField `json:"mapped,omitempty"`
	Links            []LinkItem             `json:"links,omitempty"`
	Forms            []FormInfo             `json:"forms,omitempty"`
	SuggestedSchemas []SuggestedSchema      `json:"suggestedSchemas,omitempty"`
	Pagination       *PaginationInfo        `json:"pagination,omitempty"`
	Embedded         []EmbeddedData         `json:"embedded,omitempty"`
	Issues           []ExtractIssue         `json:"issues,omitempty"`
	Stats            *ExtractStats          `json:"stats,omitempty"`
	PagesVisited     int                    `json:"pagesVisited,omitempty"`
	DedupedCount     int                    `json:"dedupedCount,omitempty"`
	StoppedReason    string                 `json:"stoppedReason,omitempty"`
	Challenge        *ChallengeReport       `json:"challenge,omitempty"`
	CacheHit         bool                   `json:"cacheHit,omitempty"`
	Diagnostics      *ExtractDiagnostics    `json:"diagnostics,omitempty"`
}

type rawFieldMatch struct {
	Matched     bool                       `json:"matched"`
	UsedSel     string                     `json:"usedSel,omitempty"`
	Scalar      string                     `json:"scalar,omitempty"`
	Values      []string                   `json:"values,omitempty"`
	NestedItems []map[string]rawFieldMatch `json:"nestedItems,omitempty"`
	Error       string                     `json:"error,omitempty"`
}

// Extract extracts structured tables, metadata, KV groups, cards, or schema-mapped items from the page.
func (p *Page) Extract(ctx context.Context, opts ExtractOptions) (ExtractResult, error) {
	if p.closed.Load() {
		return ExtractResult{}, ErrPageClosed
	}
	if opts.Mode == "" && len(opts.Fields) == 0 && opts.Selector == "" && len(opts.AutoFields) == 0 {
		return ExtractResult{}, &KiteError{Code: ErrCodeInvalidArg, Message: "extract requires mode=\"tables\", selector, or fields"}
	}
	switch opts.Mode {
	case "", "tables", "schema", "metadata", "kv", "cards", "links", "forms", "json", "state", "auto":
	default:
		return ExtractResult{}, &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: unknown mode %q", opts.Mode)}
	}
	if opts.WithRefs && opts.Frame != "" && opts.Frame != "main" {
		return ExtractResult{}, &KiteError{Code: ErrCodeInvalidArg, Message: "extract: with_refs is not supported with non-main frame"}
	}
	if opts.Mode == "schema" && len(opts.Fields) == 0 {
		return ExtractResult{}, &KiteError{Code: ErrCodeInvalidArg, Message: "extract: mode=\"schema\" requires fields"}
	}
	if err := validateExtractFields(opts.Fields, 0); err != nil {
		return ExtractResult{}, err
	}

	cacheable := !opts.WithRefs && opts.ScrollSteps == 0 && opts.WaitMs == 0 && (opts.Frame == "" || opts.Frame == "main")
	var extractKey string
	if cacheable {
		if kb, mErr := json.Marshal(opts); mErr == nil {
			extractKey = string(kb)
			p.mu.RLock()
			hasCache := p.hasLastExtract && p.lastExtractKey == extractKey
			lastMut := p.lastExtractMut
			lastTime := p.lastExtractTime
			lastURL := p.lastExtractURL
			cached := p.lastExtractRes
			p.mu.RUnlock()
			if hasCache && lastMut >= 0 {
				var cur struct {
					N int64   `json:"n"`
					U string  `json:"u"`
					T float64 `json:"t"`
				}
				if mv, mErr := p.evalInternal(ctx, "({n: window.__kite_mut ? window.__kite_mut.n : -1, u: location.href, t: (typeof performance !== 'undefined' && performance.timeOrigin) || 0})"); mErr == nil && mv.Unmarshal(&cur) == nil && cur.N >= 0 && cur.N == lastMut && cur.U == lastURL && sameTimeOrigin(cur.T, lastTime) {
					cached.CacheHit = true
					return cached, nil
				}
			}
		}
	}

	if opts.Mode == "json" || opts.Mode == "state" {
		emb, warns, err := p.extractEmbeddedJSON(ctx, opts)
		if err != nil {
			return ExtractResult{}, err
		}
		res := ExtractResult{Embedded: emb}
		if opts.IncludeDiagnostics == nil || *opts.IncludeDiagnostics {
			res.Diagnostics = &ExtractDiagnostics{Mode: "json", Frame: opts.Frame, Warnings: warns}
		}
		return res, nil
	}
	if opts.Mode == "metadata" {
		meta, err := p.metadataInFrame(ctx, opts.Frame)
		if err != nil {
			return ExtractResult{}, err
		}
		res := ExtractResult{Metadata: &meta}
		if opts.IncludePagination {
			p.opMu.Lock()
			pg, pErr := p.paginationInFrame(ctx, opts.Frame, opts.Frame == "" || opts.Frame == "main")
			p.opMu.Unlock()
			if pErr == nil {
				res.Pagination = &pg
			}
		}
		if opts.IncludeDiagnostics == nil || *opts.IncludeDiagnostics {
			res.Diagnostics = &ExtractDiagnostics{Mode: "metadata", Frame: opts.Frame, URL: meta.URL}
		}
		return res, nil
	}
	if opts.Mode == "links" || opts.Mode == "forms" {
		v, err := p.evalReadOnlyInFrame(ctx, opts.Frame, discoverScript, map[string]any{
			"includeHidden":  opts.IncludeHidden,
			"sameOriginOnly": opts.SameOriginOnly,
		})
		if err != nil {
			return ExtractResult{}, err
		}
		var disc struct {
			Links []LinkItem `json:"links"`
			Forms []FormInfo `json:"forms"`
		}
		if err := v.Unmarshal(&disc); err != nil {
			return ExtractResult{}, err
		}
		res := ExtractResult{}
		if opts.Mode == "links" {
			res.Links = disc.Links
		} else {
			res.Forms = disc.Forms
		}
		if opts.IncludeDiagnostics == nil || *opts.IncludeDiagnostics {
			res.Diagnostics = &ExtractDiagnostics{Mode: opts.Mode, Frame: opts.Frame}
		}
		return res, nil
	}

	p.opMu.Lock()
	defer p.opMu.Unlock()

	start := time.Now()
	if opts.ScrollSteps > 0 {
		steps := opts.ScrollSteps
		if steps > 50 {
			steps = 50
		}
		for i := 0; i < steps; i++ {
			if _, err := p.evalInternal(ctx, `() => window.scrollBy(0, window.innerHeight || 800)`); err != nil {
				return ExtractResult{}, err
			}
			select {
			case <-ctx.Done():
				return ExtractResult{}, ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	if opts.WaitMs > 0 {
		w := opts.WaitMs
		if w > 30000 {
			w = 30000
		}
		select {
		case <-ctx.Done():
			return ExtractResult{}, ctx.Err()
		case <-time.After(time.Duration(w) * time.Millisecond):
		}
	}

	mode := opts.Mode
	if mode == "" {
		if len(opts.Fields) > 0 {
			mode = "schema"
		} else {
			mode = "tables"
		}
	}

	var v Value
	var err error
	scriptArgs := map[string]any{
		"mode":          mode,
		"selector":      opts.Selector,
		"fields":        opts.Fields,
		"includeHidden": opts.IncludeHidden,
		"textClean":     opts.TextClean,
		"shadowDom":     opts.ShadowDOM,
		"withRefs":      opts.WithRefs,
	}
	if opts.Frame != "" && opts.Frame != "main" {
		v, err = p.evalReadOnlyInFrame(ctx, opts.Frame, extractScript, scriptArgs)
	} else {
		v, err = p.evalInternal(ctx, extractScript, scriptArgs)
	}
	if err != nil {
		return ExtractResult{}, err
	}

	var out rawExtractPayload
	if err := v.Unmarshal(&out); err != nil {
		return ExtractResult{}, err
	}
	res, err := buildExtractResult(out, opts, mode, start)
	if err != nil {
		return res, err
	}
	if mode == "auto" {
		if dv, dErr := p.evalReadOnlyInFrame(ctx, opts.Frame, discoverScript, map[string]any{
			"includeHidden":  opts.IncludeHidden,
			"sameOriginOnly": opts.SameOriginOnly,
		}); dErr == nil {
			var disc struct {
				Links            []LinkItem        `json:"links"`
				Forms            []FormInfo        `json:"forms"`
				SuggestedSchemas []SuggestedSchema `json:"suggestedSchemas"`
			}
			if dv.Unmarshal(&disc) == nil {
				res.Links = disc.Links
				res.Forms = disc.Forms
				res.SuggestedSchemas = disc.SuggestedSchemas
			}
		}
		if mv, mErr := p.evalReadOnlyInFrame(ctx, opts.Frame, metadataScript, nil); mErr == nil {
			var rawMeta rawMetadataPayload
			if mv.Unmarshal(&rawMeta) == nil {
				m := buildPageMetadata(rawMeta)
				res.Metadata = &m
			}
		}
	}
	if opts.IncludePagination || mode == "auto" {
		if pg, pErr := p.paginationInFrame(ctx, opts.Frame, opts.Frame == "" || opts.Frame == "main"); pErr == nil {
			res.Pagination = &pg
		}
	}
	if len(opts.AutoFields) > 0 || mode == "auto" {
		if av, aErr := p.evalReadOnlyInFrame(ctx, opts.Frame, autoMapScript, nil); aErr == nil {
			var payload struct {
				Metadata rawMetadataPayload        `json:"metadata"`
				DOM      map[string]FieldCandidate `json:"dom"`
				KV       []KeyValueGroup           `json:"kv"`
			}
			if av.Unmarshal(&payload) == nil {
				res.Mapped = resolveAutoMappedFields(buildPageMetadata(payload.Metadata), payload.DOM, res.KeyValues, opts.AutoFields)
			}
		}
	}
	if cacheable && extractKey != "" && out.Mut >= 0 {
		p.mu.Lock()
		p.hasLastExtract = true
		p.lastExtractKey = extractKey
		p.lastExtractMut = out.Mut
		p.lastExtractTime = out.TimeOrigin
		p.lastExtractURL = out.URL
		p.lastExtractRes = res
		p.mu.Unlock()
	}
	return res, nil
}

type rawExtractPayload struct {
	Error          string                     `json:"error"`
	URL            string                     `json:"url"`
	BaseURI        string                     `json:"baseUri"`
	Tables         []ExtractedTable           `json:"tables"`
	RawItems       []map[string]rawFieldMatch `json:"rawItems"`
	KeyValues      []KeyValueGroup            `json:"keyValues"`
	DetectedLists  []DetectedList             `json:"detectedLists"`
	MetadataRaw    *rawMetadataPayload        `json:"metadataRaw"`
	ContainerCount int                        `json:"containerCount"`
	MatchedVisible int                        `json:"matchedVisible"`
	SkippedHidden  int                        `json:"skippedHidden"`
	Warnings       []string                   `json:"warnings"`
	Mut            int64                      `json:"mut"`
	TimeOrigin     float64                    `json:"timeOrigin"`
}

func buildExtractResult(out rawExtractPayload, opts ExtractOptions, mode string, start time.Time) (ExtractResult, error) {
	if out.Error != "" {
		return ExtractResult{}, &KiteError{Code: ErrCodeInvalidArg, Message: out.Error}
	}
	rawClean := opts.TextClean == "raw"
	baseURI := out.BaseURI
	if baseURI == "" {
		baseURI = out.URL
	}
	res := ExtractResult{
		KeyValues:     out.KeyValues,
		DetectedLists: out.DetectedLists,
	}
	if out.MetadataRaw != nil {
		m := buildPageMetadata(*out.MetadataRaw)
		res.Metadata = &m
	}
	for i := range out.Tables {
		tbl := &out.Tables[i]
		tbl.Index = i
		for j := range tbl.Headers {
			tbl.Headers[j] = cleanExtractText(tbl.Headers[j], rawClean)
		}
		for r := range tbl.Rows {
			for c := range tbl.Rows[r] {
				tbl.Rows[r][c] = cleanExtractText(tbl.Rows[r][c], rawClean)
			}
		}
		if tbl.ColCount == 0 && len(tbl.Rows) > 0 {
			tbl.ColCount = len(tbl.Rows[0])
		}
		if tbl.ColCount < len(tbl.Headers) {
			tbl.ColCount = len(tbl.Headers)
		}
		tbl.RowCount = len(tbl.Rows)
		if tbl.ColCount > 0 {
			tbl.HeaderKeys = dedupeHeaderKeys(tbl.Headers, tbl.ColCount)
		}
		if (opts.TableFormat == "records" || opts.TableFormat == "both") && len(tbl.HeaderKeys) > 0 {
			recs := make([]map[string]string, 0, len(tbl.Rows))
			for _, row := range tbl.Rows {
				rec := make(map[string]string, len(tbl.HeaderKeys))
				for ci, k := range tbl.HeaderKeys {
					if ci < len(row) {
						rec[k] = row[ci]
					} else {
						rec[k] = ""
					}
				}
				recs = append(recs, rec)
			}
			tbl.Records = recs
			if opts.TableFormat == "records" {
				tbl.Rows = nil
			}
		}
	}
	res.Tables = out.Tables

	fieldDiags := make(map[string]FieldDiagnostics, len(opts.Fields))
	var warnList []string
	warnList = append(warnList, out.Warnings...)
	if mode == "schema" {
		if out.MatchedVisible == 0 && opts.Selector != "" {
			if out.SkippedHidden > 0 {
				warnList = append(warnList, fmt.Sprintf("selector %q matched 0 visible elements (%d hidden skipped; try include_hidden: true)", opts.Selector, out.SkippedHidden))
			} else {
				warnList = append(warnList, fmt.Sprintf("selector %q matched 0 elements", opts.Selector))
			}
		}
		items := make([]map[string]any, 0, len(out.RawItems))
		for _, rawRow := range out.RawItems {
			item := processRawItem(rawRow, opts.Fields, baseURI, rawClean, fieldDiags)
			items = append(items, item)
		}
		if len(opts.DedupeBy) > 0 || opts.ValidationMode != "" || opts.MinItems > 0 || opts.MaxItems > 0 || opts.TextClean != "raw" {
			processed, issues, stats, vErr := postProcessExtractItems(items, opts.Fields, opts)
			stats.DroppedHidden = out.SkippedHidden
			res.Issues = issues
			res.Stats = &stats
			if vErr != nil {
				res.Items = processed
				return res, vErr
			}
			items = processed
		}
		if opts.ItemOffset > 0 {
			if opts.ItemOffset >= len(items) {
				items = nil
			} else {
				items = items[opts.ItemOffset:]
			}
		}
		if opts.Limit > 0 && len(items) > opts.Limit {
			items = items[:opts.Limit]
		}
		res.Items = items
		if res.Stats != nil {
			res.Stats.Returned = len(res.Items)
		}
		for k, fd := range fieldDiags {
			if fd.CoercionErrors > 0 {
				warnList = append(warnList, fmt.Sprintf("field %q: %d value(s) failed type=%q coercion", k, fd.CoercionErrors, opts.Fields[k].Type))
			}
			if fd.RegexMisses > 0 {
				warnList = append(warnList, fmt.Sprintf("field %q: regex matched 0 times in %d item(s)", k, fd.RegexMisses))
			}
		}
	}

	if opts.IncludeDiagnostics == nil || *opts.IncludeDiagnostics {
		res.Diagnostics = &ExtractDiagnostics{
			Mode:           mode,
			Frame:          opts.Frame,
			URL:            out.URL,
			ContainerCount: out.ContainerCount,
			MatchedVisible: out.MatchedVisible,
			SkippedHidden:  out.SkippedHidden,
			ItemCount:      len(res.Items),
			TableCount:     len(res.Tables),
			Fields:         fieldDiags,
			Warnings:       warnList,
			DurationMs:     time.Since(start).Milliseconds(),
		}
	}
	return res, nil
}

func validateExtractFields(fields map[string]ExtractField, depth int) error {
	if depth > 8 {
		return &KiteError{Code: ErrCodeInvalidArg, Message: "extract: nested fields exceed max depth 8"}
	}
	for k, f := range fields {
		if f.Regex != "" {
			if _, err := regexp.Compile(f.Regex); err != nil {
				return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q invalid regex: %v", k, err)}
			}
		}
		if f.Pattern != "" {
			if _, err := regexp.Compile(f.Pattern); err != nil {
				return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q invalid pattern: %v", k, err)}
			}
		}
		if len(f.Fields) > 0 {
			if err := validateExtractFields(f.Fields, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func processRawItem(raw map[string]rawFieldMatch, fields map[string]ExtractField, baseURI string, rawClean bool, diags map[string]FieldDiagnostics) map[string]any {
	item := make(map[string]any, len(fields))
	for key, spec := range fields {
		m := raw[key]
		fd := diags[key]
		if len(spec.Fields) > 0 {
			if spec.All {
				sub := make([]map[string]any, 0, len(m.NestedItems))
				for _, nr := range m.NestedItems {
					sub = append(sub, processRawItem(nr, spec.Fields, baseURI, rawClean, map[string]FieldDiagnostics{}))
				}
				item[key] = sub
				if len(sub) > 0 {
					fd.MatchedCount++
				} else {
					fd.MissedCount++
				}
			} else if len(m.NestedItems) > 0 {
				item[key] = processRawItem(m.NestedItems[0], spec.Fields, baseURI, rawClean, map[string]FieldDiagnostics{})
				fd.MatchedCount++
			} else if spec.NullOnMiss {
				item[key] = nil
				fd.MissedCount++
			} else {
				item[key] = map[string]any{}
				fd.MissedCount++
			}
			diags[key] = fd
			continue
		}

		if m.Matched {
			fd.MatchedCount++
			if m.UsedSel != "" && spec.Selector != "" && m.UsedSel != spec.Selector {
				if fd.FallbackUsed == nil {
					fd.FallbackUsed = map[string]int{}
				}
				fd.FallbackUsed[m.UsedSel]++
			} else if m.UsedSel != "" && len(spec.Selectors) > 0 && m.UsedSel != spec.Selectors[0] {
				if fd.FallbackUsed == nil {
					fd.FallbackUsed = map[string]int{}
				}
				fd.FallbackUsed[m.UsedSel]++
			}
		} else {
			fd.MissedCount++
			if spec.Required {
				fd.RequiredMisses++
			}
		}

		if spec.All {
			vals := make([]any, 0, len(m.Values))
			for _, rawVal := range m.Values {
				v, ok := evalScalarSpec(rawVal, spec, baseURI, rawClean, &fd)
				if ok {
					vals = append(vals, v)
				}
			}
			item[key] = vals
		} else {
			if !m.Matched {
				if spec.Default != nil {
					item[key] = spec.Default
				} else if spec.NullOnMiss {
					item[key] = nil
				} else {
					item[key] = ""
				}
			} else {
				if m.Scalar == "" {
					fd.EmptyCount++
				}
				v, ok := evalScalarSpec(m.Scalar, spec, baseURI, rawClean, &fd)
				if !ok {
					if spec.Default != nil {
						item[key] = spec.Default
					} else if spec.NullOnMiss || spec.Type != "" {
						item[key] = nil
					} else {
						item[key] = ""
					}
				} else {
					item[key] = v
				}
			}
		}
		diags[key] = fd
	}
	return item
}

func evalScalarSpec(s string, spec ExtractField, baseURI string, rawClean bool, fd *FieldDiagnostics) (any, bool) {
	trim := true
	if spec.Trim != nil {
		trim = *spec.Trim
	}
	if !rawClean && trim && spec.Type != "html" && spec.TextMode != "inner_html" && spec.TextMode != "outer_html" {
		s = cleanExtractText(s, false)
	}
	if len(spec.Transforms) > 0 {
		s = applyTransforms(s, spec.Transforms)
	}
	if spec.Regex != "" {
		re := regexp.MustCompile(spec.Regex)
		sub := re.FindStringSubmatch(s)
		if len(sub) == 0 {
			fd.RegexMisses++
			return nil, false
		}
		grp := spec.RegexGroup
		if grp == 0 && len(sub) > 1 {
			grp = 1
		}
		if grp < len(sub) {
			s = sub[grp]
		} else {
			s = sub[0]
		}
	}
	if spec.ResolveURL || spec.Type == "url" || spec.TextMode == "src_lazy" {
		s = ResolveExtractURL(s, baseURI)
	}
	if s == "" && spec.Default != nil {
		return spec.Default, true
	}
	if spec.Type == "" {
		return s, true
	}
	val, ok := coerceTypedValue(s, spec.Type)
	if !ok {
		fd.CoercionErrors++
		return nil, false
	}
	return val, true
}

func isURLAttr(attr string) bool {
	switch strings.ToLower(strings.TrimSpace(attr)) {
	case "href", "src", "action", "poster", "data-src":
		return true
	}
	return false
}

const extractScript = `(opts) => {
  const doc = document;
  const mutNow = () => window.__kite_mut ? window.__kite_mut.n : -1;
  const timeOriginNow = () => (typeof performance !== 'undefined' && performance.timeOrigin) || 0;
  const includeHidden = !!opts.includeHidden;
  const rawClean = opts.textClean === 'raw';
  const pierceShadow = opts.shadowDom !== 'none';
  const withRefs = !!opts.withRefs;
  const baseURI = doc.baseURI || location.href;
  const refs = withRefs ? ((window.__kite_refs && typeof window.__kite_refs === 'object') ? Object.assign({}, window.__kite_refs) : {}) : null;
  let nextRefNum = 1;
  if (withRefs) {
    for (const k of Object.keys(refs)) {
      const m = /^e(\d+)$/.exec(k);
      if (m) nextRefNum = Math.max(nextRefNum, parseInt(m[1], 10) + 1);
    }
  }
  const bindRef = (el) => {
    if (!withRefs || !el) return '';
    for (const [k, v] of Object.entries(refs)) {
      if (v === el) return k;
    }
    const r = 'e' + (nextRefNum++);
    refs[r] = el;
    return r;
  };

  const isHidden = (el) => {
    let cur = el;
    while (cur && cur.nodeType === 1) {
      const win = (cur.ownerDocument && cur.ownerDocument.defaultView) || window;
      const cs = win.getComputedStyle(cur);
      if (cs.display === 'none' || cs.visibility === 'hidden' || cs.visibility === 'collapse' || cs.contentVisibility === 'hidden') {
        return true;
      }
      if (cur.parentElement) cur = cur.parentElement;
      else {
        const rn = cur.getRootNode && cur.getRootNode();
        cur = (rn && rn.host) ? rn.host : null;
      }
    }
    return false;
  };
  const queryDeep = (root, sel) => {
    if (!root || !sel) return [];
    if (sel.includes('>>>')) {
      const parts = sel.split('>>>').map(s => s.trim()).filter(Boolean);
      let roots = [root];
      for (let i = 0; i < parts.length; i++) {
        const next = [];
        for (const r of roots) {
          const scope = (i > 0 && r.shadowRoot) ? r.shadowRoot : r;
          try { next.push(...scope.querySelectorAll(parts[i])); } catch (e) { if (i === 0) throw e; }
        }
        roots = next;
      }
      return roots;
    }
    const out = [];
    const seen = new Set();
    const walk = (r) => {
      try {
        for (const el of r.querySelectorAll(sel)) {
          if (!seen.has(el)) { seen.add(el); out.push(el); }
        }
      } catch (e) {
        if (r === root) throw e;
      }
      if (!pierceShadow) return;
      for (const el of r.querySelectorAll('*')) {
        if (el.shadowRoot) walk(el.shadowRoot);
      }
    };
    walk(root);
    return out;
  };
  const cleanTxt = (s) => {
    if (rawClean) return String(s || '');
    return String(s || '').replace(/[\u200b\u200c\u200d\ufeff\u00ad]/g, '').replace(/\u00a0/g, ' ').replace(/\s+/g, ' ').trim();
  };
  const txt = (el) => cleanTxt(el ? (el.innerText !== undefined ? el.innerText : el.textContent) : '');
  const srcLazy = (el) => {
    if (!el) return '';
    for (const a of ['src', 'data-src', 'data-lazy-src', 'data-original', 'data-url']) {
      const v = el.getAttribute(a);
      if (v && v.trim() && !v.trim().startsWith('data:image/gif')) return v.trim();
    }
    const ss = el.getAttribute('srcset') || el.getAttribute('data-srcset') || '';
    if (ss) {
      const first = ss.split(',')[0].trim().split(/\s+/)[0];
      if (first) return first;
    }
    return '';
  };
  const readVal = (el, spec) => {
    if (!el) return '';
    if (spec.ref && withRefs) return bindRef(el);
    const tm = spec.textMode || '';
    if (tm === 'src_lazy') return srcLazy(el);
    if (tm === 'inner_html') return el.innerHTML || '';
    if (tm === 'outer_html') return el.outerHTML || '';
    if (tm === 'text_content') return spec.trim === false ? String(el.textContent || '') : cleanTxt(el.textContent || '');
    if (spec.attr) {
      const v = el.getAttribute(spec.attr);
      return v !== null ? v : (el[spec.attr] !== undefined ? String(el[spec.attr]) : '');
    }
    if (spec.trim === false) return String(el.textContent !== undefined ? el.textContent : (el.innerText || ''));
    return txt(el);
  };

  const warnings = [];
  const parseTable = (tbl) => {
    const trs = Array.from(tbl.querySelectorAll('tr')).filter(tr => (!tr.closest || tr.closest('table') === tbl) && (includeHidden || !isHidden(tr)));
    const grid = [];
    const headerRowFlags = [];
    let maxCols = 0;
    const MAX_COLS = 200, MAX_ROWS = 5000;
    let clamped = false;
    for (let r = 0; r < trs.length && r < MAX_ROWS; r++) {
      const tr = trs[r];
      if (!grid[r]) grid[r] = [];
      const cells = Array.from(tr.children).filter(c => {
        const t = c.tagName && c.tagName.toLowerCase();
        return (t === 'th' || t === 'td') && (includeHidden || !isHidden(c));
      });
      if (!cells.length) continue;
      const isHdr = (tr.parentElement && tr.parentElement.tagName && tr.parentElement.tagName.toLowerCase() === 'thead') ||
        cells.every(c => c.tagName.toLowerCase() === 'th');
      headerRowFlags[r] = isHdr;
      let cIdx = 0;
      for (const cell of cells) {
        while (grid[r][cIdx] !== undefined) cIdx++;
        if (cIdx >= MAX_COLS) { clamped = true; break; }
        let cs = parseInt(cell.getAttribute('colspan') || '1', 10) || 1;
        let rs = parseInt(cell.getAttribute('rowspan') || '1', 10) || 1;
        if (cs < 1) cs = 1;
        if (rs < 1) rs = 1;
        if (cIdx + cs > MAX_COLS) { cs = MAX_COLS - cIdx; clamped = true; }
        if (r + rs > MAX_ROWS) { rs = MAX_ROWS - r; clamped = true; }
        // Clone cell without nested tables for clean text
        let val = '';
        if (cell.querySelector('table')) {
          const clone = cell.cloneNode(true);
          for (const nt of clone.querySelectorAll('table')) nt.remove();
          val = cleanTxt(clone.textContent || '');
        } else {
          val = txt(cell);
        }
        for (let rr = 0; rr < rs; rr++) {
          if (!grid[r + rr]) grid[r + rr] = [];
          for (let cc = 0; cc < cs; cc++) {
            grid[r + rr][cIdx + cc] = val;
          }
        }
        if (cIdx + cs > maxCols) maxCols = cIdx + cs;
        cIdx += cs;
      }
    }
    if (clamped) warnings.push('table grid clamped to max 200x5000');
    const cleanGrid = [];
    const cleanFlags = [];
    for (let i = 0; i < grid.length; i++) {
      if (!grid[i] || !grid[i].length) continue;
      const row = [];
      for (let c = 0; c < maxCols; c++) row.push(grid[i][c] !== undefined ? grid[i][c] : '');
      cleanGrid.push(row);
      cleanFlags.push(!!headerRowFlags[i]);
    }
    let headerEnd = 0;
    while (headerEnd < cleanFlags.length && cleanFlags[headerEnd]) headerEnd++;
    let headers = [];
    if (headerEnd > 0) {
      for (let c = 0; c < maxCols; c++) {
        const parts = [];
        for (let r = 0; r < headerEnd; r++) {
          const p = cleanGrid[r][c];
          if (p && parts[parts.length - 1] !== p) parts.push(p);
        }
        headers.push(parts.join(' / '));
      }
    }
    const rows = cleanGrid.slice(headerEnd);
    const capEl = tbl.querySelector('caption');
    const isKV = maxCols === 2 && rows.length > 0 && trs.some(tr => {
      const ch = Array.from(tr.children);
      return ch.length === 2 && ch[0].tagName.toLowerCase() === 'th';
    });
    return {
      id: tbl.id || '',
      caption: capEl ? txt(capEl) : '',
      headers,
      rows,
      colCount: maxCols,
      isKeyValue: isKV
    };
  };

  const collectTables = () => {
    const rootSel = opts.selector || 'table';
    let candidates;
    try { candidates = Array.from(doc.querySelectorAll(rootSel)); }
    catch (e) { return { error: 'invalid CSS selector ' + JSON.stringify(rootSel) + ': ' + e.message }; }
    const seen = new Set();
    const tables = [];
    for (const node of candidates) {
      const list = (node.tagName && node.tagName.toLowerCase() === 'table') ? [node] : Array.from(node.querySelectorAll('table'));
      for (const tbl of list) {
        if (seen.has(tbl)) continue;
        seen.add(tbl);
        if (!includeHidden && isHidden(tbl)) continue;
        tables.push(parseTable(tbl));
      }
    }
    return { tables };
  };

  const collectKV = () => {
    const groups = [];
    for (const dl of doc.querySelectorAll('dl')) {
      if (!includeHidden && isHidden(dl)) continue;
      const pairs = {};
      const order = [];
      let curKey = '';
      for (const ch of dl.children) {
        const tag = ch.tagName.toLowerCase();
        if (tag === 'dt') curKey = txt(ch);
        else if (tag === 'dd' && curKey) {
          pairs[curKey] = txt(ch);
          order.push(curKey);
        }
      }
      if (order.length) groups.push({ kind: 'dl', selector: dl.id ? '#' + dl.id : 'dl', pairs, order });
    }
    for (const tbl of doc.querySelectorAll('table')) {
      if (!includeHidden && isHidden(tbl)) continue;
      const trs = Array.from(tbl.querySelectorAll('tr')).filter(tr => (!tr.closest || tr.closest('table') === tbl) && (includeHidden || !isHidden(tr)));
      const pairs = {};
      const order = [];
      let kvLike = trs.length > 0;
      for (const tr of trs) {
        const cells = Array.from(tr.children).filter(c => c.tagName.toLowerCase() === 'th' || c.tagName.toLowerCase() === 'td');
        if (cells.length !== 2 || cells[0].tagName.toLowerCase() !== 'th') { kvLike = false; break; }
        const k = txt(cells[0]), v = txt(cells[1]);
        if (k) { pairs[k] = v; order.push(k); }
      }
      if (kvLike && order.length) groups.push({ kind: 'table', selector: tbl.id ? '#' + tbl.id : 'table', pairs, order });
    }
    return groups;
  };

  const collectCards = () => {
    const groups = new Map();
    for (const el of doc.body ? doc.body.querySelectorAll('*') : []) {
      const tag = el.tagName.toLowerCase();
      if (tag === 'script' || tag === 'style' || tag === 'option' || tag === 'tr' || tag === 'td' || tag === 'th') continue;
      if (!includeHidden && isHidden(el)) continue;
      const parent = el.parentElement;
      if (!parent) continue;
      const cls = Array.from(el.classList || []).sort().join('.');
      if (!cls) continue;
      const sig = tag + '.' + cls;
      if (!groups.has(sig)) groups.set(sig, []);
      groups.get(sig).push(el);
    }
    const lists = [];
    for (const [sig, els] of groups.entries()) {
      if (els.length < 3 || els.length > 200) continue;
      let score = 0;
      const items = [];
      for (const el of els.slice(0, 20)) {
        const h = el.querySelector('h1,h2,h3,h4,h5,h6');
        const a = el.querySelector('a[href]');
        const img = el.querySelector('img');
        const t = txt(el);
        if (h) score += 2;
        if (a) score += 1.5;
        if (img) score += 1.5;
        if (t.length > 15) score += 1;
        const item = { text: t.slice(0, 200) };
        if (h) item.title = txt(h);
        if (a) item.link = a.getAttribute('href') || '';
        if (img) item.image = srcLazy(img);
        items.push(item);
      }
      if (score >= els.slice(0, 20).length * 2) {
        lists.push({ selector: sig, count: els.length, score, items });
      }
    }
    lists.sort((a, b) => b.score - a.score);
    return lists.slice(0, 5);
  };

  if (opts.mode === 'tables') {
    const r = collectTables();
    if (r.error) return r;
    return { url: location.href, baseUri: baseURI, tables: r.tables, warnings, mut: mutNow(), timeOrigin: timeOriginNow() };
  }
  if (opts.mode === 'kv') {
    return { url: location.href, baseUri: baseURI, keyValues: collectKV(), warnings, mut: mutNow(), timeOrigin: timeOriginNow() };
  }
  if (opts.mode === 'cards') {
    return { url: location.href, baseUri: baseURI, detectedLists: collectCards(), warnings, mut: mutNow(), timeOrigin: timeOriginNow() };
  }
  if (opts.mode === 'auto') {
    const r = collectTables();
    if (r.error) return r;
    return {
      url: location.href,
      baseUri: baseURI,
      tables: r.tables,
      keyValues: collectKV(),
      detectedLists: collectCards(),
      warnings,
      mut: mutNow(),
      timeOrigin: timeOriginNow()
    };
  }

  // Schema mode
  let allContainers = [doc.body];
  if (opts.selector) {
    try { allContainers = queryDeep(doc, opts.selector); }
    catch (e) { return { error: 'invalid CSS selector ' + JSON.stringify(opts.selector) + ': ' + e.message }; }
  }
  let skippedHidden = 0;
  const containers = [];
  for (const c of allContainers) {
    if (!c) continue;
    if (!includeHidden && c !== doc.body && isHidden(c)) {
      skippedHidden++;
      continue;
    }
    containers.push(c);
  }

  const evalXPath = (ctxNode, xp, all) => {
    try {
      const res = doc.evaluate(xp, ctxNode, null, all ? XPathResult.ORDERED_NODE_SNAPSHOT_TYPE : XPathResult.FIRST_ORDERED_NODE_TYPE, null);
      if (all) {
        const out = [];
        for (let i = 0; i < res.snapshotLength; i++) out.push(res.snapshotItem(i));
        return out;
      }
      return res.singleNodeValue ? [res.singleNodeValue] : [];
    } catch (e) {
      throw new Error('invalid XPath ' + JSON.stringify(xp) + ': ' + e.message);
    }
  };

  const matchField = (c, spec, depth) => {
    if (depth > 8) return { matched: false };
    if (spec.fields && Object.keys(spec.fields).length > 0) {
      let subEls = [c];
      if (spec.itemSelector) {
        try { subEls = Array.from(c.querySelectorAll(spec.itemSelector)); }
        catch (e) { throw new Error('invalid CSS selector ' + JSON.stringify(spec.itemSelector) + ': ' + e.message); }
      }
      const nestedItems = [];
      for (const sub of subEls) {
        if (!includeHidden && sub !== c && isHidden(sub)) continue;
        const obj = {};
        for (const [nk, nspec] of Object.entries(spec.fields)) {
          obj[nk] = matchField(sub, nspec, depth + 1);
        }
        nestedItems.push(obj);
        if (!spec.all) break;
      }
      return { matched: nestedItems.length > 0, nestedItems };
    }

    if (spec.xpath) {
      const nodes = evalXPath(c, spec.xpath, !!spec.all).filter(n => includeHidden || n.nodeType !== 1 || !isHidden(n));
      if (spec.all) return { matched: nodes.length > 0, values: nodes.map(n => n.nodeType === 1 ? readVal(n, spec) : cleanTxt(n.nodeValue || '')) };
      if (!nodes.length) return { matched: false };
      const n = nodes[0];
      return { matched: true, scalar: n.nodeType === 1 ? readVal(n, spec) : cleanTxt(n.nodeValue || '') };
    }

    const sels = (spec.selectors && spec.selectors.length) ? spec.selectors : (spec.selector ? [spec.selector] : []);
    if (!sels.length) {
      if (spec.all) return { matched: true, values: [readVal(c, spec)] };
      return { matched: true, scalar: readVal(c, spec) };
    }

    for (const sel of sels) {
      let found;
      try { found = queryDeep(c, sel); }
      catch (e) { throw new Error('invalid CSS selector ' + JSON.stringify(sel) + ': ' + e.message); }
      const vis = found.filter(el => includeHidden || !isHidden(el));
      if (vis.length > 0) {
        if (spec.all) return { matched: true, usedSel: sel, values: vis.map(el => readVal(el, spec)) };
        return { matched: true, usedSel: sel, scalar: readVal(vis[0], spec) };
      }
    }
    return { matched: false, values: [] };
  };

  const rawItems = [];
  const fields = opts.fields || {};
  try {
    for (const c of containers) {
      const row = {};
      for (const [key, spec] of Object.entries(fields)) {
        row[key] = matchField(c, spec, 0);
      }
      rawItems.push(row);
    }
  } catch (e) {
    return { error: e.message };
  }

  if (withRefs) window.__kite_refs = refs;
  return {
    url: location.href,
    baseUri: baseURI,
    rawItems,
    containerCount: allContainers.length,
    matchedVisible: containers.length,
    skippedHidden,
    warnings,
    mut: mutNow(),
    timeOrigin: timeOriginNow()
  };
}`
