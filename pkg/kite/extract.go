package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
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
	// Range selects which bound of a numeric/money range ("100-200k", "1.200.000₫ - 1.500.000₫") to return: "min", "max", or "" (lower bound).
	Range string `json:"range,omitempty"`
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
	// Source selects where the value comes from: "" / "dom" (default, DOM query),
	// "json" (embedded or captured network JSON via JSONPath), "const" (literal
	// Value), "template" ("{field}" interpolation over sibling fields) or "expr"
	// (safe arithmetic/string expression over sibling fields).
	Source string `json:"source,omitempty"`
	// JSONPath is the dot/bracket path into the JSON source when Source == "json"
	// (supports a.b[0].c and items[*].name). Empty = the whole source.
	JSONPath string `json:"jsonPath,omitempty"`
	// JSONSource narrows which embedded JSON source to read (case-insensitive
	// substring match against kind, id or source). Empty = try every source in order.
	JSONSource string `json:"jsonSource,omitempty"`
	// Value is the literal returned when Source == "const".
	Value any `json:"value,omitempty"`
	// Template is a "{field}" interpolation over sibling fields when Source == "template".
	Template string `json:"template,omitempty"`
	// Expr is a side-effect-free expression over sibling fields when Source == "expr"
	// (arithmetic, string concatenation, comparisons, &&/||/!, ternary, pure functions).
	Expr string `json:"expr,omitempty"`
	// Map turns repeating sub-elements (ItemSelector, default: the field Selector)
	// into an object with dynamic keys instead of a fixed set of field names.
	Map bool `json:"map,omitempty"`
	// KeySelector / KeyAttr read the dynamic key of each map element (default: the element text).
	KeySelector string `json:"keySelector,omitempty"`
	KeyAttr     string `json:"keyAttr,omitempty"`
	// ValueSelector / ValueAttr read the map value (default: element text with the key removed).
	ValueSelector string `json:"valueSelector,omitempty"`
	ValueAttr     string `json:"valueAttr,omitempty"`
	// KeyNormalize normalizes dynamic map keys (and dedupe_by values when set on the field): "case_ascii" folds case, strips Vietnamese diacritics and replaces separators with "_".
	KeyNormalize string `json:"keyNormalize,omitempty"`
	// When makes this field conditional on sibling fields or a container selector.
	When *FieldCondition `json:"when,omitempty"`
	// WhenSelector (direct alias for when.when_selector) matches a visible element in the container.
	WhenSelector string `json:"when_selector,omitempty"`
	// Else is emitted when the condition is false (instead of omitting the key).
	Else    any  `json:"else,omitempty"`
	ElseSet bool `json:"-"`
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
	// Result selects the top-level result shape: "items" (default) or "shape".
	// With "shape", ExtractResult.Shape is the single mapped object when one
	// container was matched, or the []map[string]any slice otherwise.
	Result string `json:"result,omitempty"`
	// ItemsFrom makes a JSON array (embedded state, captured network JSON or
	// JSON-LD @graph) the record source instead of DOM containers.
	ItemsFrom *ExtractItemSource `json:"itemsFrom,omitempty"`
	// Follow enriches each extracted item by fetching a detail URL from
	// Follow.URLField and merging extracted Follow.Fields.
	Follow *FollowOptions `json:"follow,omitempty"`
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
	Tables []ExtractedTable `json:"tables,omitempty"`
	Items  []map[string]any `json:"items,omitempty"`
	// Shape holds the dynamic mapped structure when ExtractOptions.Result == "shape".
	Shape            any                    `json:"shape,omitempty"`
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
	NextURL          string                 `json:"next_url,omitempty"`
	ResumedFrom      string                 `json:"resumed_from,omitempty"`
	PageErrors       []CrawlPageError       `json:"page_errors,omitempty"`
}

type rawFieldMatch struct {
	Matched     bool                       `json:"matched"`
	UsedSel     string                     `json:"usedSel,omitempty"`
	Scalar      string                     `json:"scalar,omitempty"`
	Values      []string                   `json:"values,omitempty"`
	MapPairs    [][2]string                `json:"mapPairs,omitempty"`
	NestedItems []map[string]rawFieldMatch `json:"nestedItems,omitempty"`
	Error       string                     `json:"error,omitempty"`
	// WhenSelectorMatched reports whether the field's when_selector found a
	// visible element in the container.
	WhenSelectorMatched bool `json:"whenSelectorMatched,omitempty"`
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
	switch opts.Result {
	case "", "items", "shape":
	default:
		return ExtractResult{}, &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: unknown result %q", opts.Result)}
	}
	if opts.WithRefs && opts.Frame != "" && opts.Frame != "main" {
		return ExtractResult{}, &KiteError{Code: ErrCodeInvalidArg, Message: "extract: with_refs is not supported with non-main frame"}
	}
	if opts.Mode == "schema" && len(opts.Fields) == 0 {
		return ExtractResult{}, &KiteError{Code: ErrCodeInvalidArg, Message: "extract: mode=\"schema\" requires fields"}
	}
	if err := validateItemsFrom(opts.ItemsFrom); err != nil {
		return ExtractResult{}, err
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
				if st, ok := p.probeMutState(ctx, ""); ok && st.matchesURL(lastMut, lastTime, lastURL) {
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
	if err := p.scrollAndWait(ctx, "", opts.ScrollSteps, opts.WaitMs); err != nil {
		return ExtractResult{}, err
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
		v, err = p.evalRuntimeHelper(ctx, "", "extract", extractScript, scriptArgs)
	}
	if err != nil {
		return ExtractResult{}, err
	}

	var out rawExtractPayload
	if err := v.Unmarshal(&out); err != nil {
		return ExtractResult{}, err
	}
	// Dynamic mapping fields may read embedded / captured network JSON instead of the DOM.
	var embedded []EmbeddedData
	if fieldsNeedJSON(opts.Fields) || opts.ItemsFrom != nil {
		jsonOpts := opts
		if opts.ItemsFrom != nil {
			if strings.EqualFold(strings.TrimSpace(opts.ItemsFrom.Kind), "network_json") {
				jsonOpts.IncludeNetworkJSON = true
			}
			jsonOpts.JSONPath = ""
		}
		emb, jWarns, jErr := p.extractEmbeddedJSON(ctx, jsonOpts)
		if jErr != nil {
			return ExtractResult{}, jErr
		}
		embedded = emb
		if len(jWarns) > 0 {
			out.Warnings = append(out.Warnings, jWarns...)
		}
	}
	res, err := buildExtractResultWithJSON(out, opts, mode, start, embedded)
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
	if opts.Follow != nil && len(res.Items) > 0 {
		enriched, fErr := p.enrichItemsWithFollow(ctx, out.URL, res.Items, opts.Follow)
		if fErr != nil {
			return ExtractResult{}, fErr
		}
		res.Items = enriched
	}
	if cacheable && extractKey != "" && out.Mut >= 0 && opts.Follow == nil {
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
	return buildExtractResultWithJSON(out, opts, mode, start, nil)
}

func buildExtractResultWithJSON(out rawExtractPayload, opts ExtractOptions, mode string, start time.Time, embedded []EmbeddedData) (ExtractResult, error) {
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
		var items []map[string]any
		if opts.ItemsFrom != nil {
			elements, warning, iErr := resolveItemsFrom(embedded, opts.ItemsFrom)
			if iErr != nil {
				return res, iErr
			}
			if warning != "" {
				warnList = append(warnList, warning)
			}
			domRaw := map[string]rawFieldMatch{}
			if len(out.RawItems) > 0 {
				domRaw = out.RawItems[0]
			}
			items = make([]map[string]any, 0, len(elements))
			for _, el := range elements {
				items = append(items, processRawItem(domRaw, opts.Fields, baseURI, rawClean, fieldDiags, embedded, el))
			}
		} else {
			items = make([]map[string]any, 0, len(out.RawItems))
			for _, rawRow := range out.RawItems {
				item := processRawItem(rawRow, opts.Fields, baseURI, rawClean, fieldDiags, embedded, nil)
				items = append(items, item)
			}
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
		if opts.Result == "shape" {
			if len(res.Items) == 1 {
				res.Shape = res.Items[0]
			} else {
				res.Shape = res.Items
			}
		}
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

var extractRegexCache = struct {
	mu sync.RWMutex
	m  map[string]*regexp.Regexp
}{m: make(map[string]*regexp.Regexp, 64)}

func compileExtractRegex(pattern string) (*regexp.Regexp, error) {
	extractRegexCache.mu.RLock()
	re, ok := extractRegexCache.m[pattern]
	extractRegexCache.mu.RUnlock()
	if ok {
		return re, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	extractRegexCache.mu.Lock()
	if len(extractRegexCache.m) >= 512 {
		clear(extractRegexCache.m)
	}
	extractRegexCache.m[pattern] = re
	extractRegexCache.mu.Unlock()
	return re, nil
}

func validateExtractFields(fields map[string]ExtractField, depth int) error {
	if depth > 8 {
		return &KiteError{Code: ErrCodeInvalidArg, Message: "extract: nested fields exceed max depth 8"}
	}
	for k, f := range fields {
		switch f.Source {
		case "", "dom", "json", "const", "template", "expr":
		default:
			return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q unknown source %q", k, f.Source)}
		}
		if f.Source == "template" && strings.TrimSpace(f.Template) == "" {
			return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q source \"template\" requires template", k)}
		}
		if f.Source == "expr" {
			if strings.TrimSpace(f.Expr) == "" {
				return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q source \"expr\" requires expr", k)}
			}
			if err := validateExtractExpression(f.Expr); err != nil {
				return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q invalid expr: %v", k, err)}
			}
		}
		if f.Map {
			if strings.TrimSpace(f.ItemSelector) == "" && strings.TrimSpace(f.Selector) == "" {
				return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q map requires itemSelector or selector", k)}
			}
			if len(f.Fields) > 0 {
				return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q cannot combine map with fields", k)}
			}
		}
		if f.Regex != "" {
			if _, err := compileExtractRegex(f.Regex); err != nil {
				return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q invalid regex: %v", k, err)}
			}
		}
		if f.Pattern != "" {
			if _, err := compileExtractRegex(f.Pattern); err != nil {
				return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q invalid pattern: %v", k, err)}
			}
		}
		if f.Range != "" {
			if f.Range != "min" && f.Range != "max" {
				return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q unknown range %q (want min or max)", k, f.Range)}
			}
			switch f.Type {
			case "int", "number", "money":
			default:
				return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q range requires type number, int or money", k)}
			}
		}
		if f.KeyNormalize != "" && f.KeyNormalize != "case_ascii" {
			return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q unknown keyNormalize %q (want case_ascii)", k, f.KeyNormalize)}
		}
		if cond, hasCond := conditionForField(f); hasCond {
			if err := validateFieldCondition(k, cond); err != nil {
				return err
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

func processRawItem(raw map[string]rawFieldMatch, fields map[string]ExtractField, baseURI string, rawClean bool, diags map[string]FieldDiagnostics, embedded []EmbeddedData, jsonParent any) map[string]any {
	item := make(map[string]any, len(fields))
	keys := sortedFieldKeys(fields)

	// Pass 1: DOM / JSON / const / map fields.
	for _, key := range keys {
		spec := fields[key]
		if spec.Source == "template" || spec.Source == "expr" {
			continue // pass 2: templates/expressions may reference any sibling field
		}
		m := raw[key]
		fd := diags[key]

		if spec.Source == "json" {
			item[key] = extractJSONFieldValue(spec, embedded, jsonParent, baseURI, rawClean, &fd)
			diags[key] = fd
			continue
		}
		if spec.Source == "const" {
			item[key] = extractConstFieldValue(spec, baseURI, rawClean, &fd)
			diags[key] = fd
			continue
		}
		if spec.Map {
			vals := make(map[string]any, len(m.MapPairs))
			for _, pair := range m.MapPairs {
				k := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(pair[0]), ":"))
				if k == "" {
					continue
				}
				if spec.KeyNormalize == "case_ascii" {
					k = normalizeKeyCaseASCII(k)
					if k == "" {
						continue
					}
				}
				v := strings.TrimSpace(pair[1])
				if spec.Type != "" {
					if cv, ok := coerceTypedValueWithRange(v, spec.Type, spec.Range); ok {
						vals[k] = cv
						continue
					}
				}
				vals[k] = v
			}
			if len(vals) > 0 {
				fd.MatchedCount++
				item[key] = vals
			} else {
				fd.MissedCount++
				if spec.Required {
					fd.RequiredMisses++
				}
				if spec.NullOnMiss {
					item[key] = nil
				} else {
					item[key] = vals
				}
			}
			diags[key] = fd
			continue
		}

		if len(spec.Fields) > 0 {
			if spec.All {
				sub := make([]map[string]any, 0, len(m.NestedItems))
				for _, nr := range m.NestedItems {
					sub = append(sub, processRawItem(nr, spec.Fields, baseURI, rawClean, map[string]FieldDiagnostics{}, embedded, nil))
				}
				item[key] = sub
				if len(sub) > 0 {
					fd.MatchedCount++
				} else {
					fd.MissedCount++
				}
			} else if len(m.NestedItems) > 0 {
				item[key] = processRawItem(m.NestedItems[0], spec.Fields, baseURI, rawClean, map[string]FieldDiagnostics{}, embedded, nil)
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

	// Pass 1.5: conditional fields are applied after pass-1 values are resolved
	// so conditions can reference any sibling field regardless of key order.
	whenFalse := make(map[string]bool, len(keys))
	for _, key := range keys {
		spec := fields[key]
		cond, hasCond := conditionForField(spec)
		if !hasCond {
			continue
		}
		if evalFieldCondition(cond, key, item, raw[key].WhenSelectorMatched) {
			continue
		}
		whenFalse[key] = true
		if cond.ElseSet || cond.Else != nil {
			item[key] = cond.Else
		} else {
			delete(item, key)
		}
	}

	// Pass 2a: expr fields, retried in rounds so one derived field can depend
	// on another derived field.
	var exprKeys []string
	for _, key := range keys {
		spec := fields[key]
		if spec.Source == "expr" && !whenFalse[key] {
			exprKeys = append(exprKeys, key)
		}
	}
	exprDone := make(map[string]bool, len(exprKeys))
	for round := 0; round < len(exprKeys); round++ {
		progress := false
		for _, key := range exprKeys {
			if exprDone[key] {
				continue
			}
			spec := fields[key]
			fd := diags[key]
			val, ok := evalExtractExpression(spec.Expr, item)
			if !ok {
				continue
			}
			if spec.Type != "" || len(spec.Transforms) > 0 || spec.Regex != "" {
				val, ok = evalScalarSpec(exprString(val), spec, baseURI, rawClean, &fd)
			}
			exprDone[key] = true
			progress = true
			if ok {
				fd.MatchedCount++
				item[key] = val
			} else {
				fd.MissedCount++
				if spec.Required {
					fd.RequiredMisses++
				}
				switch {
				case spec.Default != nil:
					item[key] = spec.Default
				case spec.NullOnMiss || spec.Type != "":
					item[key] = nil
				default:
					item[key] = ""
				}
			}
			diags[key] = fd
		}
		if !progress {
			break
		}
	}
	for _, key := range exprKeys {
		if exprDone[key] {
			continue
		}
		spec := fields[key]
		fd := diags[key]
		fd.MissedCount++
		if spec.Required {
			fd.RequiredMisses++
		}
		switch {
		case spec.Default != nil:
			item[key] = spec.Default
		case spec.NullOnMiss || spec.Type != "":
			item[key] = nil
		default:
			item[key] = ""
		}
		diags[key] = fd
	}

	// Pass 2b: template fields over pass 1 and expr values.
	for _, key := range keys {
		spec := fields[key]
		if spec.Source != "template" || whenFalse[key] {
			continue
		}
		fd := diags[key]
		expanded := expandFieldTemplate(spec.Template, item)
		if expanded == "" {
			fd.MissedCount++
			if spec.Required {
				fd.RequiredMisses++
			}
			switch {
			case spec.Default != nil:
				item[key] = spec.Default
			case spec.NullOnMiss || spec.Type != "":
				item[key] = nil
			default:
				item[key] = ""
			}
			diags[key] = fd
			continue
		}
		v, ok := evalScalarSpec(expanded, spec, baseURI, rawClean, &fd)
		if ok {
			fd.MatchedCount++
			item[key] = v
		} else if spec.Default != nil {
			item[key] = spec.Default
		} else if spec.NullOnMiss || spec.Type != "" {
			item[key] = nil
		} else {
			item[key] = ""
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
		re, err := compileExtractRegex(spec.Regex)
		if err != nil {
			fd.RegexMisses++
			return nil, false
		}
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
	val, ok := coerceTypedValueWithRange(s, spec.Type, spec.Range)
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
