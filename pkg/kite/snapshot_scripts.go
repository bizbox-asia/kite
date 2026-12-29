package kite

const snapshotScript = `(opts) => {
  const MAX = opts.maxNodes || 400;
  const maxDepth = opts.depth;
  const isScoped = Boolean(opts.selector || opts.ref || (opts.frame && opts.frame !== 'main'));
  const refs = isScoped && window.__kite_refs ? Object.assign({}, window.__kite_refs) : {};
  const nodes = [];
  let n = 0;
  if (isScoped) {
    for (const k of Object.keys(refs)) {
      const num = parseInt(k.replace(/^e/, ''), 10);
      if (num > n) n = num;
    }
  }
  if (isScoped && opts.refBase && opts.refBase > n) n = opts.refBase;
  const baseCount = n;
  let skippedHidden = 0;
  let truncated = false;
  const includeHidden = !!opts.includeHidden;
  const includeSensitive = !!opts.includeSensitiveValues;
  const includeAllAttrs = !!opts.includeAllAttrs;
  const closedMode = opts.closedDetails || 'expand';

  // Pre-index <label for> per document once instead of querying it for every
  // candidate element.
  const labelIndexByDoc = new WeakMap();
  const labelForText = (doc, id) => {
    if (!doc || !id) return '';
    let idx = labelIndexByDoc.get(doc);
    if (!idx) {
      idx = new Map();
      try {
        for (const lbl of doc.querySelectorAll('label[for]')) {
          const key = lbl.getAttribute('for');
          if (!key || idx.has(key)) continue;
          const t = (lbl.textContent || '').replace(/\s+/g, ' ').trim();
          if (t) idx.set(key, t.slice(0, 80));
        }
      } catch (e) {}
      labelIndexByDoc.set(doc, idx);
    }
    return idx.get(id) || '';
  };

  const semanticAttrs = new Set([
    'value', 'type', 'name', 'href', 'src', 'alt', 'title', 'placeholder', 'disabled',
    'readonly', 'required', 'checked', 'selected', 'multiple', 'min', 'max', 'step',
    'pattern', 'maxlength', 'minlength', 'for', 'role', 'accept', 'tabindex',
    'contenteditable', 'target', 'rel', 'data-testid', 'data-test', 'data-cy', 'data-qa'
  ]);
  const isSemanticAttr = (name) => {
    const lower = String(name).toLowerCase();
    if (semanticAttrs.has(lower)) return true;
    if (lower.startsWith('aria-')) return true;
    if (lower.startsWith('data-test') || lower === 'data-cy' || lower === 'data-qa') return true;
    return false;
  };

  const isHidden = (el) => {
    const cs = getComputedStyle(el);
    return cs.display === 'none' ||
      cs.visibility === 'hidden' || cs.visibility === 'collapse' ||
      cs.contentVisibility === 'hidden';
  };

  const roleOf = (el, tag) => {
    const explicit = el.getAttribute && el.getAttribute('role');
    if (explicit) return explicit;
    if (tag === 'a') return el.hasAttribute('href') ? 'link' : '';
    if (tag === 'button') return 'button';
    if (tag === 'input') {
      const t = (el.type || 'text').toLowerCase();
      if (t === 'hidden') return '';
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
    if (tag.length === 2 && tag[0] === 'h' && tag[1] >= '1' && tag[1] <= '6') return 'heading';
    if (tag === 'img') return 'img';
    if (tag === 'iframe') return 'iframe';
    if (tag === 'form') return 'form';
    if (tag === 'nav') return 'navigation';
    if (tag === 'main') return 'main';
    if (tag === 'header') return 'banner';
    if (tag === 'footer') return 'contentinfo';
    return '';
  };

  let sets = window.__kite_snap_sets;
  if (!sets) {
    const interactive = new Set([
      'link', 'button', 'textbox', 'searchbox', 'spinbutton', 'checkbox', 'radio', 'combobox',
      'menuitem', 'tab', 'option', 'switch', 'slider'
    ]);
    const full = new Set([...interactive,
      'heading', 'img', 'iframe', 'form', 'navigation', 'main', 'banner',
      'contentinfo', 'dialog']);
    const landmark = new Set(['form', 'navigation', 'main', 'banner', 'contentinfo']);
    sets = { interactive, full, landmark };
    window.__kite_snap_sets = sets;
  }
  const wanted = opts.mode === 'interactive' ? sets.interactive : sets.full;
  const landmark = sets.landmark;

  const labelText = (el) => {
    const lb = el.getAttribute && el.getAttribute('aria-labelledby');
    if (lb) {
      const parts = lb.trim().split(/\s+/).map(id => {
        const t = el.ownerDocument.getElementById(id);
        return t ? (t.textContent || '').replace(/\s+/g, ' ').trim() : '';
      }).filter(Boolean);
      if (parts.length > 0) return parts.join(' ').slice(0, 80);
    }
    const aria = el.getAttribute('aria-label');
    if (aria) return aria;
    if (el.id) {
      const t = labelForText(el.ownerDocument, el.id);
      if (t) return t;
    }
    const wrap = el.closest && el.closest('label');
    if (wrap) {
      let text = '';
      const gather = (node) => {
        for (const c of node.childNodes || []) {
          if (c.nodeType === 3) {
            text += c.nodeValue || '';
          } else if (c.nodeType === 1) {
            const tag = (c.tagName || '').toLowerCase();
            if (tag === 'input' || tag === 'select' || tag === 'textarea' || tag === 'script' || tag === 'style') continue;
            gather(c);
          }
        }
      };
      gather(wrap);
      const t = text.replace(/\s+/g, ' ').trim();
      if (t) return t.slice(0, 80);
    }
    return '';
  };

  const nameOf = (el, role) => {
    const lbl = labelText(el);
    if (lbl) return lbl;
    if (role === 'img') return el.getAttribute('alt') || el.getAttribute('title') || '';
    if (role === 'iframe') return el.getAttribute('title') || el.getAttribute('src') || '';
    if (role === 'textbox' || role === 'searchbox' || role === 'spinbutton' || role === 'slider' || role === 'combobox') {
      return el.getAttribute('placeholder') || el.getAttribute('title') || el.getAttribute('name') || '';
    }
    if (landmark.has(role)) return el.getAttribute('title') || '';
    return (el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 80);
  };

  const selectorOf = (el) => {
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
    return parts.join(' > ') || el.tagName.toLowerCase();
  };

  const walk = (el, depth) => {
    if (depth > maxDepth) return;
    if ((n - baseCount) >= MAX) { truncated = true; return; }
    if (!includeHidden && isHidden(el)) { skippedHidden++; return; }
    const tag = el.tagName.toLowerCase();
    const role = roleOf(el, tag);
    let next = depth;
    const isPassword = tag === 'input' && (el.type || '').toLowerCase() === 'password';
    const isClosedDetails = tag === 'details' && !el.hasAttribute('open');
    if (wanted.has(role)) {
      n++;
      const ref = 'e' + n;
      refs[ref] = el;
      const node = { ref, role, name: nameOf(el, role), tag, depth, selector: selectorOf(el) };
      if (isPassword) node.sensitive = true;
      if (el.value !== undefined && el.value !== '' && (role === 'textbox' || role === 'searchbox' || role === 'combobox')) {
        if (isPassword) {
          if (includeSensitive) node.value = String(el.value).slice(0, 60);
        } else {
          node.value = String(el.value).slice(0, 60);
        }
      } else if (el.isContentEditable && el.innerText) {
        node.value = String(el.innerText).trim().slice(0, 60);
      }
      if (el.type === 'checkbox' || el.type === 'radio' || role === 'checkbox' || role === 'radio' || role === 'switch') {
        node.hasChecked = true;
        node.checked = Boolean(el.checked || el.getAttribute('aria-checked') === 'true');
      } else if (el.checked) {
        node.hasChecked = true;
        node.checked = true;
      }
      if (el.disabled) node.disabled = true;
      const ariaBool = (attr) => {
        const v = el.getAttribute && el.getAttribute(attr);
        if (v === 'true') return true;
        if (v === 'false') return false;
        return null;
      };
      const exp = ariaBool('aria-expanded');
      if (exp !== null) node.expanded = exp;
      const sel = ariaBool('aria-selected');
      if (sel !== null) node.selected = sel;
      const prs = ariaBool('aria-pressed');
      if (prs !== null) node.pressed = prs;
      if (el.required || el.getAttribute('aria-required') === 'true') node.required = true;
      if (el.getAttribute('aria-invalid') === 'true') node.invalid = true;
      const elAttrs = el.attributes;
      if (elAttrs.length > 0) {
        const attrs = {};
        for (let i = 0; i < elAttrs.length; i++) {
          const a = elAttrs[i];
          if (!includeAllAttrs && !isSemanticAttr(a.name)) continue;
          if (isPassword && a.name.toLowerCase() === 'value') {
            attrs[a.name] = includeSensitive ? String(a.value).slice(0, 200) : '[redacted]';
          } else {
            attrs[a.name] = String(a.value).slice(0, 200);
          }
        }
        if (Object.keys(attrs).length > 0) node.attrs = attrs;
      }
      nodes.push(node);
      next = depth + 1;
    }
    if (isClosedDetails) {
      if (closedMode === 'omit') {
        for (const c of el.children) {
          if (c.tagName && c.tagName.toLowerCase() === 'summary') walk(c, next);
        }
        return;
      }
      if (closedMode === 'mark') {
        const sum = el.querySelector(':scope > summary');
        const st = sum ? (sum.textContent || '').replace(/\s+/g, ' ').trim() : '';
        nodes.push({ ref: '', role: 'note', name: '[collapsed details: ' + st + ']', tag: 'details', depth: depth });
      }
    }
    for (const c of el.children) walk(c, next);
    if (el.shadowRoot) {
      for (const c of el.shadowRoot.children) walk(c, next);
    }
    if (role === 'iframe') {
      try {
        const doc = el.contentDocument;
        if (doc && doc.body) walk(doc.body, next);
      } catch (e) {}
    }
  };

  let target;
  if (opts.frame && opts.frame !== 'main') {
    const fe = window.__kite_frames && window.__kite_frames[opts.frame];
    if (!fe) return { missing: true };
    let doc = null;
    try { doc = fe.contentDocument; } catch (e) { doc = null; }
    if (!doc) return { error: 'frame ' + opts.frame + ' is cross-origin' };
    if (!doc.body) return { error: 'frame ' + opts.frame + ' has no document body' };
    target = doc.body;
  } else {
    target = opts.selector
      ? document.querySelector(opts.selector)
      : opts.ref
        ? (window.__kite_refs && window.__kite_refs[opts.ref])
        : document.body;
  }
  if (!target) return { missing: true };

  walk(target, 0);
  window.__kite_refs = refs;
  return { url: location.href, title: document.title, nodes, refs: nodes.length, skippedHidden, truncated, mut: window.__kite_mut ? window.__kite_mut.n : -1, timeOrigin: (typeof performance !== 'undefined' && performance.timeOrigin) || 0 };
}`
