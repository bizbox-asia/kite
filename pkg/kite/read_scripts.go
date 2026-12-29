package kite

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
