package kite

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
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
	// MetadataFormat controls YAML frontmatter richness: "" / "minimal" (default) or "rich".
	MetadataFormat string
	// WithRefs embeds inline [ref=eN] markers on interactive elements.
	WithRefs bool
	// Diff returns only lines changed since the previous Read on this page.
	Diff bool
	// WaitMs waits up to this many milliseconds before extracting.
	WaitMs int
	// ScrollSteps scrolls down N viewport heights before extracting so lazy
	// content loads.
	ScrollSteps int
}

func sameReadCacheKey(a, b ReadOptions) bool {
	a.Offset, b.Offset = 0, 0
	a.MaxChars, b.MaxChars = 0, 0
	a.SaveTo, b.SaveTo = "", ""
	a.MaxInline, b.MaxInline = 0, 0
	a.Diff, b.Diff = false, false
	a.WaitMs, b.WaitMs = 0, 0
	a.ScrollSteps, b.ScrollSteps = 0, 0
	return a == b
}

func (p *Page) tryReadCache(ctx context.Context, opt ReadOptions, frameWorld string) (string, bool) {
	if opt.Diff || opt.WithRefs || opt.ScrollSteps > 0 || opt.WaitMs > 0 {
		return "", false
	}
	p.mu.RLock()
	has := p.hasLastRead && sameReadCacheKey(p.lastReadOpts, opt)
	mut := p.lastReadMut
	lastTime := p.lastReadTime
	full := p.lastReadFull
	p.mu.RUnlock()
	if !has || mut < 0 {
		return "", false
	}
	var v Value
	var err error
	if frameWorld != "" {
		v, err = p.evalReadOnlyInFrame(ctx, frameWorld, mutTimeProbeScript)
	} else {
		v, err = p.evalInternal(ctx, mutTimeProbeScript)
	}
	if err != nil {
		return "", false
	}
	var cur struct {
		N int64   `json:"n"`
		T float64 `json:"t"`
	}
	if err := v.Unmarshal(&cur); err != nil || cur.N != mut || !sameTimeOrigin(cur.T, lastTime) {
		return "", false
	}
	return full, true
}

func diffReadLines(prev, curr string) string {
	if prev == "" {
		return curr
	}
	if prev == curr {
		return ""
	}
	prevLines := strings.Split(prev, "\n")
	currLines := strings.Split(curr, "\n")
	// Trim common prefix and suffix in O(N+M)
	start := 0
	for start < len(prevLines) && start < len(currLines) && prevLines[start] == currLines[start] {
		start++
	}
	endP, endC := len(prevLines), len(currLines)
	for endP > start && endC > start && prevLines[endP-1] == currLines[endC-1] {
		endP--
		endC--
	}
	a := prevLines[start:endP]
	b := currLines[start:endC]
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return ""
	}
	if n == 0 {
		out := make([]string, m)
		for i, l := range b {
			out[i] = "+ " + l
		}
		return strings.Join(out, "\n")
	}
	if m == 0 {
		out := make([]string, n)
		for i, l := range a {
			out[i] = "- " + l
		}
		return strings.Join(out, "\n")
	}
	// Myers O((N+M)D) diff. The trace keeps only the reachable window
	// (length 2d+1) of each step as int32 instead of copying the whole
	// 2*maxD+1 vector, bounding memory to the executed distance.
	maxD := n + m
	if maxD > 4096 {
		maxD = 4096
	}
	v := make([]int, 2*maxD+1)
	offset := maxD
	trace := make([][]int32, 0, 64)
	foundD := -1
	for d := 0; d <= maxD; d++ {
		snap := make([]int32, 2*d+1)
		for k := -d; k <= d; k++ {
			snap[k+d] = int32(v[k+offset])
		}
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[k-1+offset] < v[k+1+offset]) {
				x = v[k+1+offset]
			} else {
				x = v[k-1+offset] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[k+offset] = x
			if x >= n && y >= m {
				foundD = d
				break
			}
		}
		if foundD >= 0 {
			break
		}
	}
	if foundD < 0 {
		var out []string
		for _, l := range a {
			out = append(out, "- "+l)
		}
		for _, l := range b {
			out = append(out, "+ "+l)
		}
		return strings.Join(out, "\n")
	}
	// Backtrack edits
	type editOp struct {
		kind byte
		line string
	}
	var ops []editOp
	x, y := n, m
	for d := foundD; d > 0; d-- {
		vp := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && int(vp[k-1+d]) < int(vp[k+1+d])) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := int(vp[prevK+d])
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
		}
		if x == prevX {
			y--
			ops = append(ops, editOp{'+', b[y]})
		} else {
			x--
			ops = append(ops, editOp{'-', a[x]})
		}
	}
	out := make([]string, 0, len(ops))
	for i := len(ops) - 1; i >= 0; i-- {
		out = append(out, string(ops[i].kind)+" "+ops[i].line)
	}
	return strings.Join(out, "\n")
}

// Read extracts the visible page (or subtree) as compact markdown.
func (p *Page) Read(ctx context.Context, opts ...ReadOptions) (string, error) {
	if p.closed.Load() {
		return "", ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()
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
	if opt.WaitMs < 0 {
		return "", fmt.Errorf("read: wait_ms must be >= 0, got %d", opt.WaitMs)
	}
	if opt.WaitMs > 30000 {
		opt.WaitMs = 30000
	}
	if opt.ScrollSteps < 0 {
		return "", fmt.Errorf("read: scroll_steps must be >= 0, got %d", opt.ScrollSteps)
	}
	if opt.ScrollSteps > 50 {
		opt.ScrollSteps = 50
	}
	closed, err := normalizeClosedDetails(opt.ClosedDetails)
	if err != nil {
		return "", err
	}
	frameWorld, err := p.oopifFrame(ctx, opt.Frame)
	if err != nil {
		return "", err
	}
	for i := 0; i < opt.ScrollSteps; i++ {
		if _, err := p.evalInFrameWorld(ctx, frameWorld, "window.scrollBy(0, window.innerHeight || 800); window.dispatchEvent(new Event('scroll'))"); err != nil {
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if opt.WaitMs > 0 {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Duration(opt.WaitMs) * time.Millisecond):
		}
	}
	var full string
	if cached, ok := p.tryReadCache(ctx, opt, frameWorld); ok {
		full = cached
	} else {
		useFrameWorld := frameWorld != ""
		readArgs := map[string]any{
			"selector":       opt.Selector,
			"closedDetails":  closed,
			"includeHidden":  opt.IncludeHidden,
			"frame":          opt.Frame,
			"mode":           opt.Mode,
			"metadata":       opt.Metadata,
			"metadataFormat": opt.MetadataFormat,
			"withRefs":       opt.WithRefs,
			"refBase":        p.maxRefNumber(),
		}
		var v Value
		var err error
		if useFrameWorld {
			readArgs["frame"] = ""
			v, err = p.evalReadOnlyInFrame(ctx, opt.Frame, readScript, readArgs)
		} else {
			v, err = p.evalInternal(ctx, readScript, readArgs)
		}
		if err != nil {
			return "", err
		}
		var out *struct {
			Markdown   string  `json:"markdown"`
			Mut        int64   `json:"mut"`
			TimeOrigin float64 `json:"timeOrigin"`
			Refs       []Node  `json:"refs"`
		}
		if err := v.Unmarshal(&out); err != nil {
			return "", err
		}
		if out == nil {
			return "", fmt.Errorf("read: selector %q not found", opt.Selector)
		}
		full = out.Markdown
		mut := out.Mut
		if opt.WithRefs && len(out.Refs) > 0 {
			p.registerReadRefs(out.Refs, frameWorld)
		}
		p.mu.Lock()
		prev := p.lastReadFull
		p.lastReadFull = full
		p.lastReadMut = mut
		p.lastReadTime = out.TimeOrigin
		p.lastReadOpts = opt
		p.hasLastRead = !opt.WithRefs
		p.mu.Unlock()
		if opt.Diff {
			full = diffReadLines(prev, full)
		}
	}
	if opt.SaveTo != "" {
		if err := writeFileAtomic0600(opt.SaveTo, []byte(full)); err != nil {
			return "", err
		}
		return fmt.Sprintf("Saved read to %s (%d bytes)", opt.SaveTo, len(full)), nil
	}
	return paginateRead(full, opt.Offset, opt.MaxChars), nil
}

// registerReadRefs records the refs assigned by Read(WithRefs: true) in the
// page ref-generation map and merges their cached nodes so later actions and
// Find/GetAttribute resolve them like snapshot refs. frame is the frame ref
// whose execution world owns the refs ("" for the main world).
func (p *Page) registerReadRefs(nodes []Node, frame string) {
	cache := make(map[string]int, len(nodes))
	cachedNodes := make([]cachedNode, len(nodes))
	valid := make([]Node, 0, len(nodes))
	for i, n := range nodes {
		if n.Ref == "" {
			continue
		}
		cache[n.Ref] = i
		cachedNodes[i] = cachedNode{
			node:       n,
			nameLower:  strings.ToLower(n.Name),
			roleLower:  strings.ToLower(n.Role),
			valueLower: strings.ToLower(n.Value),
		}
		valid = append(valid, n)
	}
	if len(valid) == 0 {
		return
	}
	p.recordRefGens(valid, true)
	p.registerRefFrames(valid, frame)
	p.mu.RLock()
	includeSensitive := p.includeSensitive
	p.mu.RUnlock()
	p.mergeCache(cache, cachedNodes, includeSensitive)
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
    const mains = Array.from(doc.querySelectorAll('main, [role="main"]'));
    if (mains.length === 1 && ((mains[0].innerText || mains[0].textContent || '').trim().length >= 200)) {
      root = mains[0];
    } else {
      const bpRe = /\b(nav|aside|footer|comment|sidebar|related|cookie|banner)\b/i;
      let best = null, bestScore = -1;
      for (const el of doc.querySelectorAll('article, main, section, div')) {
        if (el.closest && el.closest('aside, nav, footer')) continue;
        const t = (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim();
        if (t.length < 100) continue;
        let linkChars = 0;
        for (const a of el.querySelectorAll('a')) {
          linkChars += ((a.innerText || a.textContent || '').trim()).length;
        }
        const linkDensity = Math.min(1, linkChars / Math.max(1, t.length));
        const sig = (el.id || '') + ' ' + (el.className || '') + ' ' + (el.getAttribute('role') || '');
        const penalty = bpRe.test(sig) ? 500 : 0;
        const score = t.length * (1 - linkDensity) - penalty;
        if (score > bestScore) { bestScore = score; best = el; }
      }
      root = best || doc.querySelector('article, main, [role="main"]') || doc.body;
    }
  } else {
    root = doc.body;
  }
  if (!root) return null;
  const includeHidden = !!opts.includeHidden;
  const closedMode = opts.closedDetails || 'expand';
  const withRefs = !!opts.withRefs;
  let refN = opts.refBase || 0;
  const refs = withRefs ? (window.__kite_refs || {}) : null;
  if (withRefs) {
    for (const k of Object.keys(refs)) {
      const num = parseInt(k.replace(/^e/, ''), 10);
      if (num > refN) refN = num;
    }
  }
  const refNodes = [];
  const notedRefs = new Set();
  const roleForRead = (el, tag) => {
    const explicit = el.getAttribute && el.getAttribute('role');
    if (explicit) return explicit;
    if (tag === 'a') return 'link';
    if (tag === 'button') return 'button';
    if (tag === 'input') {
      const t = (el.type || 'text').toLowerCase();
      if (t === 'checkbox') return 'checkbox';
      if (t === 'radio') return 'radio';
      if (t === 'submit' || t === 'button' || t === 'reset') return 'button';
      if (t === 'search') return 'searchbox';
      if (t === 'number') return 'spinbutton';
      if (t === 'range') return 'slider';
      return 'textbox';
    }
    if (tag === 'select') return 'combobox';
    if (tag === 'textarea') return 'textbox';
    if (el.isContentEditable || (el.getAttribute && el.getAttribute('contenteditable') === 'true')) return 'textbox';
    return tag;
  };
  const selectorForRead = (el) => {
    if (el.id) return '#' + CSS.escape(el.id);
    const parts = [];
    let cur = el;
    for (let i = 0; i < 4 && cur && cur.nodeType === 1 && cur.tagName !== 'BODY'; i++) {
      let part = cur.tagName.toLowerCase();
      if (cur.parentElement) {
        const sibs = Array.from(cur.parentElement.children).filter(c => c.tagName === cur.tagName);
        if (sibs.length > 1) part += ':nth-of-type(' + (sibs.indexOf(cur) + 1) + ')';
      }
      parts.unshift(part);
      cur = cur.parentElement;
    }
    return parts.join(' > ') || (el.tagName || '').toLowerCase();
  };
  const noteRef = (k, el) => {
    if (notedRefs.has(k) || !el) return;
    notedRefs.add(k);
    const tag = (el.tagName || '').toLowerCase();
    const node = { ref: k, role: roleForRead(el, tag), tag, selector: selectorForRead(el) };
    const isPassword = tag === 'input' && (el.type || '').toLowerCase() === 'password';
    if (el.getAttribute) {
      const attrs = {};
      for (let i = 0; i < el.attributes.length; i++) {
        const a = el.attributes[i];
        if (isPassword && a.name.toLowerCase() === 'value') {
          attrs[a.name] = '[redacted]';
        } else {
          attrs[a.name] = String(a.value).slice(0, 200);
        }
      }
      if (el.attributes.length > 0) node.attrs = attrs;
    }
    if (isPassword) {
      node.sensitive = true;
    } else if (el.value !== undefined && el.value !== '') {
      node.value = String(el.value).slice(0, 60);
    }
    const nm = (el.getAttribute && el.getAttribute('aria-label')) ||
      (tag === 'input' ? (el.getAttribute('placeholder') || '') : '') ||
      (el.textContent || '');
    const clean = String(nm).replace(/\s+/g, ' ').trim();
    if (clean) node.name = clean.slice(0, 80);
    refNodes.push(node);
  };
  const refFor = (el) => {
    if (!withRefs) return '';
    for (const [k, v] of Object.entries(refs)) {
      if (v === el) {
        noteRef(k, el);
        return ' [ref=' + k + ']';
      }
    }
    refN++;
    const k = 'e' + refN;
    refs[k] = el;
    noteRef(k, el);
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
    if (!includeHidden && el.getAttribute && (el.getAttribute('aria-hidden') === 'true' || el.hasAttribute('inert'))) {
      return true;
    }
    const cs = getComputedStyle(el);
    return cs.display === 'none' ||
      cs.visibility === 'hidden' || cs.visibility === 'collapse' ||
      cs.contentVisibility === 'hidden';
  };
  const renderTable = (table) => {
    const trs = Array.from(table.querySelectorAll('tr')).filter(tr => (!tr.closest || tr.closest('table') === table) && (includeHidden || !isHidden(tr)));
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
      const isPlaceholder = (u) => !u || /^data:image\/(?:gif|svg\+xml)/i.test(u);
      let src = el.getAttribute('src') || '';
      if (isPlaceholder(src)) {
        src = el.getAttribute('data-src') ||
          el.getAttribute('data-lazy-src') ||
          el.getAttribute('data-original') ||
          el.getAttribute('data-url') || '';
      }
      if (!src) {
        const ss = el.getAttribute('srcset') || el.getAttribute('data-srcset') || '';
        if (ss) src = ss.split(',')[0].trim().split(/\s+/)[0] || '';
      }
      if (!src) src = el.currentSrc || el.src || '';
      if (el.alt) out.push('![' + el.alt + '](' + src + ')');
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
    const title = JSON.stringify(String(doc.title || ''));
    const url = JSON.stringify(String(doc.location ? doc.location.href : ''));
    let hdr = '---\ntitle: ' + title + '\nurl: ' + url;
    if (opts.metadataFormat === 'rich') {
      const metaVal = (sel) => {
        const el = doc.querySelector(sel);
        return el ? String(el.getAttribute('content') || el.getAttribute('href') || '').trim() : '';
      };
      const addField = (k, v) => { if (v) hdr += '\n' + k + ': ' + JSON.stringify(v); };
      addField('description', metaVal('meta[name="description"], meta[property="og:description"]'));
      addField('author', metaVal('meta[name="author"], meta[name="article:author"]'));
      addField('canonical', metaVal('link[rel="canonical"]'));
      addField('lang', (doc.documentElement && doc.documentElement.lang) || '');
      addField('published_at', metaVal('meta[name="article:published_time"], meta[property="article:published_time"], meta[name="date"]'));
      addField('site_name', metaVal('meta[property="og:site_name"]'));
      addField('image', metaVal('meta[property="og:image"], meta[name="twitter:image"]'));
      const types = [];
      for (const s of doc.querySelectorAll('script[type="application/ld+json"]')) {
        try {
          const parsed = JSON.parse((s.textContent || '').trim());
          const nodes = Array.isArray(parsed) ? parsed : (Array.isArray(parsed['@graph']) ? parsed['@graph'] : [parsed]);
          for (const n of nodes) {
            if (n && n['@type']) {
              const ts = Array.isArray(n['@type']) ? n['@type'] : [n['@type']];
              for (const t of ts) if (t && !types.includes(t)) types.push(t);
            }
          }
        } catch (_) {}
      }
      if (types.length) hdr += '\nschema_types: ' + JSON.stringify(types);
    }
    hdr += '\n---\n\n';
    res = hdr + res;
  }
  if (withRefs) window.__kite_refs = refs;
  return { markdown: res, mut: window.__kite_mut ? window.__kite_mut.n : -1, timeOrigin: (typeof performance !== 'undefined' && performance.timeOrigin) || 0, refs: withRefs ? refNodes : [] };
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
// PaginateRead slices full markdown by rune offset and maxChars with rune-safe
// link/code-fence boundaries.
func PaginateRead(full string, offset, maxChars int) string {
	return paginateRead(full, offset, maxChars)
}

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

// GrepMatch is one matched line with its 1-based line number and 0-based byte
// offset in the searched text.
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
