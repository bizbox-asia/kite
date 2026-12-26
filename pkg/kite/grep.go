package kite

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

type GrepMatch struct {
	Line   int    `json:"line"`
	Offset int    `json:"offset"`
	Text   string `json:"text"`
}

// GrepOptions tunes Grep.
type GrepOptions struct {
	// Over is "content" (default: visible page text), "read" (extracted
	// markdown), or "snapshot" (the cached snapshot nodes from the last
	// Snapshot call).
	Over string
	// Regex treats pattern as a regular expression.
	Regex bool
	// Limit caps the returned lines (default 50).
	Limit int
	// Context includes N lines before and after each match (default 0).
	Context int
	// CaseSensitive makes substring and regex matching case-sensitive.
	CaseSensitive bool
	// Frame scopes "content" or "read" grep to a frame ref from Frames.
	Frame string
	// Metadata prefixes each returned line with its 1-based line number.
	Metadata bool
	// WithLineNumbers is an alias for Metadata.
	WithLineNumbers bool
}

type grepHit struct {
	match     GrepMatch
	separator bool
}

func grepRecords(rawText string) []GrepMatch {
	records := make([]GrepMatch, 0)
	offset := 0
	for i, line := range strings.Split(rawText, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			records = append(records, GrepMatch{Line: i + 1, Offset: offset, Text: trimmed})
		}
		offset += len(line) + 1
	}
	return records
}

func (p *Page) grepScan(ctx context.Context, pattern string, opt GrepOptions) ([]grepHit, error) {
	if opt.Limit <= 0 {
		opt.Limit = 50
	}
	if opt.Context < 0 {
		return nil, fmt.Errorf("grep: context must be >= 0, got %d", opt.Context)
	}
	switch opt.Over {
	case "", "content", "read":
	case "snapshot":
		nodes, err := p.Find(pattern)
		if err != nil {
			return nil, err
		}
		out := make([]grepHit, 0, len(nodes))
		for i, n := range nodes {
			if len(out) >= opt.Limit {
				break
			}
			out = append(out, grepHit{match: GrepMatch{Line: i + 1, Text: n.render()}})
		}
		return out, nil
	default:
		return nil, fmt.Errorf("grep: unknown over %q", opt.Over)
	}
	var re *regexp.Regexp
	if opt.Regex {
		pat := pattern
		if !opt.CaseSensitive {
			pat = "(?i)" + pat
		}
		var err error
		re, err = regexp.Compile(pat)
		if err != nil {
			return nil, fmt.Errorf("grep: %w", err)
		}
	}
	var rawText string
	if opt.Over == "read" {
		md, err := p.Read(ctx, ReadOptions{Frame: opt.Frame})
		if err != nil {
			return nil, err
		}
		rawText = md
	} else {
		if opt.Frame != "" && opt.Frame != "main" {
			if _, err := p.Frames(ctx); err != nil {
				return nil, err
			}
		}
		v, err := p.evalInternal(ctx, `(frame) => {
			let doc = document;
			if (frame && frame !== 'main') {
				const f = window.__kite_frames && window.__kite_frames[frame];
				if (!f || !f.contentDocument) return '';
				doc = f.contentDocument;
			}
			const root = doc.body;
			if (!root) return '';
			const out = [];
			const block = new Set(['address','article','aside','blockquote','dd','div','dl','dt','fieldset','figcaption','figure','footer','form','h1','h2','h3','h4','h5','h6','header','hr','li','main','nav','ol','p','pre','section','table','tbody','td','tfoot','th','thead','tr','ul']);
			const newline = () => {
				if (out.length === 0) return;
				if (!out[out.length - 1].endsWith('\n')) out.push('\n');
			};
			const walk = (node) => {
				if (!node) return;
				if (node.nodeType === 3) {
					const t = node.nodeValue || '';
					if (t.trim() === '') {
						if (t.includes(' ') && out.length > 0 && !out[out.length - 1].endsWith('\n')) out.push(' ');
						return;
					}
					out.push(t);
					return;
				}
				if (node.nodeType !== 1 && node.nodeType !== 9 && node.nodeType !== 11) return;
				if (node.nodeType === 1) {
					const tag = (node.tagName || '').toLowerCase();
					if (tag === 'script' || tag === 'style' || tag === 'noscript' || tag === 'template') return;
					const win = node.ownerDocument && node.ownerDocument.defaultView ? node.ownerDocument.defaultView : window;
					let cs = null;
					try { cs = win.getComputedStyle(node); } catch (_) {}
					if (cs && (cs.display === 'none' || cs.visibility === 'hidden' || cs.visibility === 'collapse' || cs.contentVisibility === 'hidden')) return;
					if (tag === 'br') { out.push('\n'); return; }
					if (block.has(tag)) newline();
					if (node.shadowRoot) {
						for (const c of node.shadowRoot.childNodes) walk(c);
					}
					for (const c of node.childNodes) walk(c);
					if (block.has(tag)) newline();
					return;
				}
				for (const c of node.childNodes || []) walk(c);
			};
			walk(root);
			return out.join('').replace(/\n{3,}/g, '\n\n').trim();
		}`, opt.Frame)
		if err != nil {
			return nil, err
		}
		rawText = v.String()
	}
	needle := pattern
	if !opt.CaseSensitive {
		needle = strings.ToLower(pattern)
	}
	records := grepRecords(rawText)
	matchAt := make([]bool, len(records))
	for i, rec := range records {
		if re != nil {
			matchAt[i] = re.MatchString(rec.Text)
		} else if opt.CaseSensitive {
			matchAt[i] = strings.Contains(rec.Text, needle)
		} else {
			matchAt[i] = strings.Contains(strings.ToLower(rec.Text), needle)
		}
	}
	if opt.Context == 0 {
		out := make([]grepHit, 0)
		for i, rec := range records {
			if matchAt[i] {
				out = append(out, grepHit{match: rec})
				if len(out) >= opt.Limit {
					break
				}
			}
		}
		return out, nil
	}
	include := make([]bool, len(records))
	for i, ok := range matchAt {
		if !ok {
			continue
		}
		lo := i - opt.Context
		if lo < 0 {
			lo = 0
		}
		hi := i + opt.Context
		if hi >= len(records) {
			hi = len(records) - 1
		}
		for j := lo; j <= hi; j++ {
			include[j] = true
		}
	}
	out := make([]grepHit, 0)
	for i, ok := range include {
		if !ok {
			continue
		}
		if len(out) > 0 && i > 0 && !include[i-1] {
			out = append(out, grepHit{separator: true})
			if len(out) >= opt.Limit {
				break
			}
		}
		out = append(out, grepHit{match: records[i]})
		if len(out) >= opt.Limit {
			break
		}
	}
	return out, nil
}

// Grep returns the lines matching pattern in the page text, extracted markdown,
// or the cached snapshot. Snapshot mode is answered entirely from the local cache.
func (p *Page) Grep(ctx context.Context, pattern string, opts ...GrepOptions) ([]string, error) {
	opt := GrepOptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	hits, err := p.grepScan(ctx, pattern, opt)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(hits))
	for _, h := range hits {
		if h.separator {
			out = append(out, "---")
			continue
		}
		if opt.Metadata || opt.WithLineNumbers {
			out = append(out, fmt.Sprintf("%d: %s", h.match.Line, h.match.Text))
		} else {
			out = append(out, h.match.Text)
		}
	}
	return out, nil
}

// GrepMatches returns matching lines with line-number and byte-offset metadata.
func (p *Page) GrepMatches(ctx context.Context, pattern string, opts ...GrepOptions) ([]GrepMatch, error) {
	opt := GrepOptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	hits, err := p.grepScan(ctx, pattern, opt)
	if err != nil {
		return nil, err
	}
	out := make([]GrepMatch, 0, len(hits))
	for _, h := range hits {
		if !h.separator {
			out = append(out, h.match)
		}
	}
	return out, nil
}

// GrepWithMetadata is an alias for GrepMatches.
func (p *Page) GrepWithMetadata(ctx context.Context, pattern string, opts ...GrepOptions) ([]GrepMatch, error) {
	return p.GrepMatches(ctx, pattern, opts...)
}

// GetHTML returns the outer HTML of a ref, or of the whole document when ref
// is empty.
func (p *Page) GetHTML(ctx context.Context, ref string) (string, error) {
	if ref == "" {
		v, err := p.Eval(ctx, "document.documentElement.outerHTML")
		if err != nil {
			return "", err
		}
		return v.String(), nil
	}
	if err := p.checkRefGen(ref); err != nil {
		return "", err
	}
	v, err := p.evalInternal(ctx, `ref => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		return el ? el.outerHTML : null;
	}`, ref)
	if err != nil {
		return "", err
	}
	var html *string
	if err := v.Unmarshal(&html); err != nil {
		return "", err
	}
	if html == nil {
		return "", ErrUnknownRef
	}
	return *html, nil
}
