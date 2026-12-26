package kite

import (
	"context"
	"errors"
	"fmt"
)

// ExtractField describes one field to extract from each matched container.
type ExtractField struct {
	// Selector is a CSS selector relative to the container (empty = container itself).
	Selector string `json:"selector,omitempty"`
	// Attr extracts this attribute instead of textContent/innerText.
	Attr string `json:"attr,omitempty"`
	// All returns all matching values as a []string instead of the first match.
	All bool `json:"all,omitempty"`
}

// ExtractOptions configures Page.Extract.
type ExtractOptions struct {
	// Mode is "tables", "schema", or "" (auto-detected from Fields/Selector).
	Mode string `json:"mode,omitempty"`
	// Selector scopes container elements (for schema) or table elements (for tables).
	Selector string `json:"selector,omitempty"`
	// Fields maps output keys to field extraction rules.
	Fields map[string]ExtractField `json:"fields,omitempty"`
	// IncludeHidden includes hidden elements when true.
	IncludeHidden bool `json:"includeHidden,omitempty"`
}

// ExtractedTable is one HTML table parsed into headers and rows.
type ExtractedTable struct {
	Headers []string   `json:"headers,omitempty"`
	Rows    [][]string `json:"rows"`
}

// ExtractResult holds structured data returned by Page.Extract.
type ExtractResult struct {
	Tables []ExtractedTable `json:"tables,omitempty"`
	Items  []map[string]any `json:"items,omitempty"`
}

// Extract extracts structured tables and/or schema-matched items from the page.
func (p *Page) Extract(ctx context.Context, opts ExtractOptions) (ExtractResult, error) {
	if opts.Mode == "" && len(opts.Fields) == 0 && opts.Selector == "" {
		return ExtractResult{}, errors.New("extract requires mode=\"tables\", selector, or fields")
	}
	switch opts.Mode {
	case "", "tables", "schema":
	default:
		return ExtractResult{}, fmt.Errorf("extract: unknown mode %q", opts.Mode)
	}
	if opts.Mode == "schema" && len(opts.Fields) == 0 {
		return ExtractResult{}, errors.New("extract: mode=\"schema\" requires fields")
	}

	v, err := p.evalInternal(ctx, extractScript, opts)
	if err != nil {
		return ExtractResult{}, err
	}
	var out struct {
		Error  string           `json:"error"`
		Tables []ExtractedTable `json:"tables"`
		Items  []map[string]any `json:"items"`
	}
	if err := v.Unmarshal(&out); err != nil {
		return ExtractResult{}, err
	}
	if out.Error != "" {
		return ExtractResult{}, errors.New(out.Error)
	}
	return ExtractResult{Tables: out.Tables, Items: out.Items}, nil
}

const extractScript = `(opts) => {
  const includeHidden = !!opts.includeHidden;
  const isHidden = (el) => {
    const cs = getComputedStyle(el);
    return cs.display === 'none' ||
      cs.visibility === 'hidden' || cs.visibility === 'collapse' ||
      cs.contentVisibility === 'hidden';
  };
  const txt = (el) => ((el.innerText !== undefined ? el.innerText : el.textContent) || '').replace(/\s+/g, ' ').trim();
  const readVal = (el, attr) => {
    if (!el) return '';
    if (attr) {
      const v = el.getAttribute(attr);
      return v !== null ? v : (el[attr] !== undefined ? String(el[attr]) : '');
    }
    return txt(el);
  };

  const mode = opts.mode || (opts.fields && Object.keys(opts.fields).length ? 'schema' : 'tables');

  if (mode === 'tables') {
    const rootSel = opts.selector || 'table';
    const candidates = Array.from(document.querySelectorAll(rootSel));
    const tables = [];
    for (const node of candidates) {
      const tbl = node.tagName && node.tagName.toLowerCase() === 'table' ? node : node.querySelector('table');
      if (!tbl || (!includeHidden && isHidden(tbl))) continue;
      const trs = Array.from(tbl.querySelectorAll('tr')).filter(tr => includeHidden || !isHidden(tr));
      let headers = [];
      const rows = [];
      for (const tr of trs) {
        const cells = Array.from(tr.children).filter(c => {
          const t = c.tagName && c.tagName.toLowerCase();
          return (t === 'th' || t === 'td') && (includeHidden || !isHidden(c));
        });
        if (!cells.length) continue;
        const isHeaderRow = tr.parentElement && tr.parentElement.tagName && tr.parentElement.tagName.toLowerCase() === 'thead' ||
          cells.every(c => c.tagName.toLowerCase() === 'th');
        const vals = cells.map(txt);
        if (isHeaderRow && headers.length === 0 && rows.length === 0) {
          headers = vals;
        } else {
          rows.push(vals);
        }
      }
      tables.push({ headers, rows });
    }
    return { tables };
  }

  const containers = opts.selector ? Array.from(document.querySelectorAll(opts.selector)) : [document.body];
  const fields = opts.fields || {};
  const items = [];
  for (const c of containers) {
    if (!c || (!includeHidden && c !== document.body && isHidden(c))) continue;
    const item = {};
    for (const [key, spec] of Object.entries(fields)) {
      if (spec.all) {
        const els = spec.selector ? Array.from(c.querySelectorAll(spec.selector)) : [c];
        item[key] = els
          .filter(el => includeHidden || !isHidden(el))
          .map(el => readVal(el, spec.attr));
      } else {
        const el = spec.selector ? c.querySelector(spec.selector) : c;
        item[key] = (el && (includeHidden || !isHidden(el))) ? readVal(el, spec.attr) : '';
      }
    }
    items.push(item);
  }
  return { items };
}`
