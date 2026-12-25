package kite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ReadOptions tunes Read.
type ReadOptions struct {
	// Selector restricts the read to a subtree (default: whole body).
	Selector string
	// Offset is the zero-based rune offset into the extracted markdown.
	Offset int
	// MaxChars caps the returned chunk body in runes (0 = no limit).
	MaxChars int
	// SaveTo writes the full markdown to this path (core writes mode 0600).
	SaveTo string
	// MaxInline is used by the MCP read tool for auto-save (0 = disabled).
	MaxInline int
	// ClosedDetails controls closed <details> content: "expand" (default),
	// "mark" or "omit".
	ClosedDetails string
	// IncludeHidden includes elements hidden by display/visibility/
	// content-visibility.
	IncludeHidden bool
	// Frame scopes the read to a frame ref from Frames ("main", "f1", ...).
	Frame string
	// Mode controls extraction scope: "full" (default), "main", or "article".
	Mode string
	// Metadata prepends a YAML frontmatter header with title and url.
	Metadata bool
	// WithRefs embeds inline [ref=eN] markers on interactive elements.
	WithRefs bool
}

// Read extracts the visible page (or subtree) as compact markdown.
func (p *Page) Read(ctx context.Context, opts ...ReadOptions) (string, error) {
	opt := ReadOptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	if opt.Offset < 0 {
		return "", fmt.Errorf("read: offset must be >= 0, got %d", opt.Offset)
	}
	if opt.MaxChars < 0 {
		return "", fmt.Errorf("read: max_chars must be >= 0, got %d", opt.MaxChars)
	}
	if opt.MaxInline < 0 {
		return "", fmt.Errorf("read: max_inline must be >= 0, got %d", opt.MaxInline)
	}
	closed, err := normalizeClosedDetails(opt.ClosedDetails)
	if err != nil {
		return "", err
	}
	if opt.Frame != "" && opt.Frame != "main" {
		if _, err := p.Frames(ctx); err != nil {
			return "", err
		}
	}
	v, err := p.Eval(ctx, readScript, map[string]any{
		"selector":      opt.Selector,
		"closedDetails": closed,
		"includeHidden": opt.IncludeHidden,
		"frame":         opt.Frame,
		"mode":          opt.Mode,
		"metadata":      opt.Metadata,
		"withRefs":      opt.WithRefs,
	})
	if err != nil {
		return "", err
	}
	var md *string
	if err := v.Unmarshal(&md); err != nil {
		return "", err
	}
	if md == nil {
		return "", fmt.Errorf("read: selector %q not found", opt.Selector)
	}
	full := *md
	if opt.SaveTo != "" {
		if dir := filepath.Dir(opt.SaveTo); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return "", err
			}
		}
		if err := os.WriteFile(opt.SaveTo, []byte(full), 0o600); err != nil {
			return "", err
		}
		return fmt.Sprintf("Saved read to %s (%d bytes)", opt.SaveTo, len(full)), nil
	}
	return paginateRead(full, opt.Offset, opt.MaxChars), nil
}

const readScript = `(opts) => {
  let doc = document;
  if (opts.frame && opts.frame !== 'main') {
    const f = window.__kite_frames && window.__kite_frames[opts.frame];
    if (!f || !f.contentDocument) return null;
    doc = f.contentDocument;
  }
  const articleMode = opts.mode === 'main' || opts.mode === 'article';
  let root = null;
  if (opts.selector) {
    root = doc.querySelector(opts.selector);
  } else if (articleMode) {
    root = doc.querySelector('article, main, [role="main"]') || doc.body;
  } else {
    root = doc.body;
  }
  if (!root) return null;
  const includeHidden = !!opts.includeHidden;
  const closedMode = opts.closedDetails || 'expand';
  const withRefs = !!opts.withRefs;
  let refN = 0;
  const refs = withRefs ? (window.__kite_refs || {}) : null;
  if (withRefs) {
    for (const k of Object.keys(refs)) {
      const num = parseInt(k.replace(/^e/, ''), 10);
      if (num > refN) refN = num;
    }
  }
  const refFor = (el) => {
    if (!withRefs) return '';
    for (const [k, v] of Object.entries(refs)) {
      if (v === el) return ' [ref=' + k + ']';
    }
    refN++;
    const k = 'e' + refN;
    refs[k] = el;
    return ' [ref=' + k + ']';
  };
  const out = [];
  const codeBlocks = [];
  const txt = (el) => (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim();
  const cellTxt = (el) => txt(el).replace(/\|/g, '\\|');
  const block = new Set(['p','div','section','article','ul','ol','li','pre','blockquote','form','nav','main','header','footer','aside','figure','figcaption','dl','dt','dd','details','summary']);
  const skip = new Set(['script','style','noscript','template','svg','canvas','head']);
  const boilerplateTags = new Set(['nav','header','footer','aside']);
  const boilerplateRoles = new Set(['navigation','banner','contentinfo','complementary']);
  const isBoilerplate = (el) => {
    if (!articleMode) return false;
    const t = el.tagName ? el.tagName.toLowerCase() : '';
    if (boilerplateTags.has(t)) return true;
    const r = el.getAttribute ? el.getAttribute('role') : '';
    return r ? boilerplateRoles.has(r) : false;
  };
  const isHidden = (el) => {
    const cs = getComputedStyle(el);
    return cs.display === 'none' ||
      cs.visibility === 'hidden' || cs.visibility === 'collapse' ||
      cs.contentVisibility === 'hidden';
  };
  const renderTable = (table) => {
    const trs = Array.from(table.querySelectorAll('tr')).filter(tr => includeHidden || !isHidden(tr));
    if (!trs.length) return;
    const rows = [];
    for (const tr of trs) {
      const cells = Array.from(tr.children).filter(c => {
        const t = c.tagName && c.tagName.toLowerCase();
        return (t === 'th' || t === 'td') && (includeHidden || !isHidden(c));
      });
      if (cells.length) rows.push(cells.map(cellTxt));
    }
    if (!rows.length) return;
    const cols = Math.max(...rows.map(r => r.length));
    const pad = (r) => {
      const copy = r.slice();
      while (copy.length < cols) copy.push('');
      return '| ' + copy.join(' | ') + ' |';
    };
    const sep = '| ' + Array(cols).fill('---').join(' | ') + ' |';
    out.push('\n\n' + pad(rows[0]) + '\n' + sep);
    for (let i = 1; i < rows.length; i++) {
      out.push('\n' + pad(rows[i]));
    }
    out.push('\n\n');
  };
  const renderPre = (el) => {
    const codeEl = el.querySelector('code');
    const cls = ((codeEl && codeEl.className) || el.className || '');
    const m = cls.match(/(?:language|lang)-([A-Za-z0-9_+-]+)/);
    const lang = m ? m[1] : '';
    let body = (codeEl ? codeEl.textContent : el.innerText) || '';
    body = body.replace(/^\n+|\n+$/g, '');
    let maxTicks = 0;
    const tickRuns = body.match(/\x60+/g);
    if (tickRuns) {
      for (const run of tickRuns) {
        if (run.length > maxTicks) maxTicks = run.length;
      }
    }
    const fence = String.fromCharCode(96).repeat(Math.max(3, maxTicks + 1));
    const token = '\u0000KITE_CODE_' + codeBlocks.length + '\u0000';
    codeBlocks.push(fence + lang + '\n' + body + '\n' + fence);
    out.push('\n\n' + token + '\n\n');
  };
  const walkChildren = (parent) => {
    for (const c of parent.childNodes) walk(c);
  };
  const walk = (node) => {
    if (node.nodeType === 3) {
      const t = node.textContent.replace(/\s+/g, ' ');
      if (t.trim()) out.push(t);
      else if (/\s/.test(node.textContent) && out.length > 0) out.push(' ');
      return;
    }
    if (node.nodeType !== 1) return;
    const el = node;
    const tag = el.tagName.toLowerCase();
    if (skip.has(tag) || isBoilerplate(el)) return;
    if (!includeHidden && isHidden(el)) return;
    if (/^h[1-6]$/.test(tag)) {
      out.push('\n\n' + '#'.repeat(Number(tag[1])) + ' ' + txt(el) + '\n');
      return;
    }
    if (tag === 'a') {
      let href = el.getAttribute('href');
      if (href === null) href = el.href || '';
      if (/^\s*javascript:/i.test(href)) href = '#';
      let label = txt(el);
      if (!label) {
        const img = el.querySelector('img[alt]');
        if (img && img.alt) label = img.alt.trim();
      }
      if (!label) label = (el.getAttribute('aria-label') || el.getAttribute('title') || href || 'link').trim();
      const title = (el.getAttribute('title') || '').replace(/"/g, '\\"').trim();
      const dest = title ? href + ' "' + title + '"' : href;
      out.push('[' + label + '](' + dest + ')' + refFor(el));
      return;
    }
    if (tag === 'button' || (el.getAttribute && el.getAttribute('role') === 'button')) {
      const lbl = (txt(el) || el.getAttribute('aria-label') || 'button').trim();
      out.push('[' + lbl + ']' + refFor(el));
      return;
    }
    if (tag === 'input' || tag === 'select' || tag === 'textarea') {
      const r = refFor(el);
      if (r) out.push(r.trim());
      return;
    }
    if (tag === 'strong' || tag === 'b') {
      const s = txt(el);
      if (s) out.push('**' + s + '**');
      return;
    }
    if (tag === 'em' || tag === 'i') {
      const s = txt(el);
      if (s) out.push('*' + s + '*');
      return;
    }
    if (tag === 'code') {
      const s = txt(el);
      const tick = String.fromCharCode(96);
      if (s) out.push(tick + s + tick);
      return;
    }
    if (tag === 'img') {
      if (el.alt) out.push('![' + el.alt + '](' + (el.src || '') + ')');
      return;
    }
    if (tag === 'table') {
      renderTable(el);
      return;
    }
    if (tag === 'pre') {
      renderPre(el);
      return;
    }
    const closed = tag === 'details' && !el.hasAttribute('open');
    if (closed && closedMode === 'mark') {
      const sum = el.querySelector(':scope > summary');
      const st = sum ? (sum.textContent || '').replace(/\s+/g, ' ').trim() : '';
      out.push('\n[collapsed details: ' + st + ']\n');
    }
    if (tag === 'li') out.push('\n- ');
    else if (block.has(tag)) out.push('\n');
    if (closed && closedMode === 'omit') {
      for (const c of el.childNodes) {
        if (c.nodeType === 1 && c.tagName.toLowerCase() === 'summary') walk(c);
      }
    } else if (el.shadowRoot) {
      walkChildren(el.shadowRoot);
      walkChildren(el);
    } else {
      walkChildren(el);
    }
    if (block.has(tag)) out.push('\n');
  };
  walk(root);
  let res = out.join('')
    .replace(/[ \t]+\n/g, '\n')
    .replace(/\n{3,}/g, '\n\n')
    .replace(/[ \t]{2,}/g, ' ')
    .trim();
  for (let i = 0; i < codeBlocks.length; i++) {
    res = res.replace('\u0000KITE_CODE_' + i + '\u0000', () => codeBlocks[i]);
  }
  if (opts.metadata) {
    const hdr = '---\ntitle: ' + (doc.title || '') + '\nurl: ' + (doc.location ? doc.location.href : '') + '\n---\n\n';
    res = hdr + res;
  }
  if (withRefs) window.__kite_refs = refs;
  return res;
}`

func readFooter(start, end, total int, hasMore bool) string {
	if !hasMore {
		return fmt.Sprintf(".[read %d..%d of %d chars; end]", start, end, total)
	}
	return fmt.Sprintf(".[read %d..%d of %d chars; call read with offset=%d]", start, end, total, end)
}

// paginateRead slices full by rune offset and rune count, adjusting the end
// so links and fenced code blocks are not split, and appends a footer when
// pagination is in effect.
func paginateRead(full string, offset, maxChars int) string {
	runes := []rune(full)
	total := len(runes)
	start := offset
	if start < 0 {
		start = 0
	}
	if start > total {
		start = total
	}
	end := total
	if maxChars > 0 {
		end = start + maxChars
		if end > total {
			end = total
		}
		if end < total {
			end = adjustReadEnd(runes, start, end)
		}
	}
	body := string(runes[start:end])
	paginated := maxChars > 0 || offset > 0
	if !paginated {
		return body
	}
	hasMore := end < total
	footer := readFooter(start, end, total, hasMore)
	if body == "" {
		return footer
	}
	return body + "\n" + footer
}

// adjustReadEnd moves end past a markdown link or fenced code block that would
// otherwise be cut in half.
func adjustReadEnd(runes []rune, start, end int) int {
	end = adjustForLinks(runes, end)
	end = adjustForFence(runes, end)
	return end
}

func adjustForLinks(runes []rune, end int) int {
	for i := 0; i < len(runes) && i < end; i++ {
		if runes[i] != '[' {
			continue
		}
		// Find ]( then the closing ).
		j := i + 1
		for j < len(runes) && !(runes[j] == ']' && j+1 < len(runes) && runes[j+1] == '(') {
			if runes[j] == '\n' && j-i > 500 {
				break
			}
			j++
		}
		if j >= len(runes) || !(runes[j] == ']' && j+1 < len(runes) && runes[j+1] == '(') {
			continue
		}
		k := j + 2
		depth := 1
		for k < len(runes) && depth > 0 {
			switch runes[k] {
			case '(':
				depth++
			case ')':
				depth--
			}
			k++
		}
		if depth != 0 {
			continue
		}
		linkEnd := k
		if i < end && end < linkEnd {
			end = linkEnd
		}
		i = linkEnd - 1
	}
	return end
}

func fencePrefix(line string) (byte, int) {
	if len(line) < 3 || (line[0] != '`' && line[0] != '~') {
		return 0, 0
	}
	ch := line[0]
	n := 0
	for n < len(line) && line[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0
	}
	return ch, n
}

func adjustForFence(runes []rune, end int) int {
	total := len(runes)
	lineStart := 0
	var fenceCh byte
	fenceLen := 0
	openEnd := 0
	for i := 0; i <= total; i++ {
		if i != total && runes[i] != '\n' {
			continue
		}
		line := strings.TrimSpace(string(runes[lineStart:i]))
		ch, n := fencePrefix(line)
		if fenceLen == 0 {
			if n >= 3 {
				fenceCh = ch
				fenceLen = n
				openEnd = i
			}
		} else if ch == fenceCh && n >= fenceLen && strings.TrimLeft(line, string(fenceCh)) == "" {
			if end > openEnd && end <= i {
				end = i
			}
			fenceCh = 0
			fenceLen = 0
			openEnd = 0
		}
		lineStart = i + 1
	}
	if fenceLen > 0 && end > openEnd {
		end = total
	}
	return end
}

// GrepOptions tunes Grep.
type GrepOptions struct {
	// Over is "content" (default: visible page text) or "snapshot" (the
	// cached snapshot nodes from the last Snapshot call).
	Over string
	// Regex treats pattern as a case-insensitive regular expression.
	Regex bool
	// Limit caps the returned lines (default 50).
	Limit int
}

// Grep returns the lines matching pattern in the page text or the cached
// snapshot. Snapshot mode is answered entirely from the local cache.
func (p *Page) Grep(ctx context.Context, pattern string, opts ...GrepOptions) ([]string, error) {
	opt := GrepOptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	if opt.Limit <= 0 {
		opt.Limit = 50
	}
	switch opt.Over {
	case "", "content":
	case "snapshot":
		nodes, err := p.Find(pattern)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(nodes))
		for _, n := range nodes {
			if len(out) >= opt.Limit {
				break
			}
			out = append(out, n.render())
		}
		return out, nil
	default:
		return nil, fmt.Errorf("grep: unknown over %q", opt.Over)
	}
	var re *regexp.Regexp
	if opt.Regex {
		var err error
		re, err = regexp.Compile("(?i)" + pattern)
		if err != nil {
			return nil, fmt.Errorf("grep: %w", err)
		}
	}
	v, err := p.Eval(ctx, "document.body ? document.body.innerText : ''")
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(pattern)
	out := make([]string, 0)
	for _, line := range strings.Split(v.String(), "\n") {
		if len(out) >= opt.Limit {
			break
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		hit := false
		if re != nil {
			hit = re.MatchString(trimmed)
		} else {
			hit = strings.Contains(strings.ToLower(trimmed), needle)
		}
		if hit {
			out = append(out, trimmed)
		}
	}
	return out, nil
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
	v, err := p.Eval(ctx, `ref => {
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
