package kite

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
    if (spec.map) {
      const itemSel = spec.itemSelector || spec.selector || '';
      let els;
      try { els = itemSel ? queryDeep(c, itemSel) : [c]; }
      catch (e) { throw new Error('invalid CSS selector ' + JSON.stringify(itemSel) + ': ' + e.message); }
      const attrOf = (el, name) => {
        if (!el || !name) return '';
        const v = el.getAttribute(name);
        return v !== null ? v : (el[name] !== undefined ? String(el[name]) : '');
      };
      const pairs = [];
      for (const el of els) {
        if (!includeHidden && el !== c && isHidden(el)) continue;
        let key = '';
        if (spec.keySelector) {
          let kels;
          try { kels = queryDeep(el, spec.keySelector); }
          catch (e) { throw new Error('invalid CSS selector ' + JSON.stringify(spec.keySelector) + ': ' + e.message); }
          const kel = kels.find(x => includeHidden || !isHidden(x));
          if (!kel) continue;
          key = spec.keyAttr ? attrOf(kel, spec.keyAttr) : txt(kel);
        } else if (spec.keyAttr) {
          key = attrOf(el, spec.keyAttr);
        } else {
          key = txt(el);
        }
        key = cleanTxt(key).replace(/:\s*$/, '').trim();
        if (!key) continue;
        let val = '';
        if (spec.valueSelector) {
          let vels;
          try { vels = queryDeep(el, spec.valueSelector); }
          catch (e) { throw new Error('invalid CSS selector ' + JSON.stringify(spec.valueSelector) + ': ' + e.message); }
          const vel = vels.find(x => includeHidden || !isHidden(x));
          if (vel) val = spec.valueAttr ? attrOf(vel, spec.valueAttr) : txt(vel);
        } else if (spec.valueAttr) {
          val = attrOf(el, spec.valueAttr);
        } else if (spec.keySelector) {
          const clone = el.cloneNode(true);
          for (const k of clone.querySelectorAll(spec.keySelector)) k.remove();
          val = cleanTxt(clone.textContent || '');
        } else {
          val = txt(el);
        }
        pairs.push([key, cleanTxt(val)]);
      }
      return { matched: pairs.length > 0, mapPairs: pairs };
    }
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
          obj[nk] = matchFieldWithWhen(sub, nspec, depth + 1);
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

  const matchFieldWithWhen = (c, spec, depth) => {
    const m = matchField(c, spec, depth) || {};
    const wsel = spec.when_selector || (spec.when && spec.when.when_selector) || '';
    if (wsel) {
      let wels;
      try { wels = queryDeep(c, wsel); }
      catch (e) { throw new Error('invalid CSS selector ' + JSON.stringify(wsel) + ': ' + e.message); }
      m.whenSelectorMatched = wels.some(el => includeHidden || !isHidden(el));
    }
    return m;
  };

  const rawItems = [];
  const fields = opts.fields || {};
  try {
    for (const c of containers) {
      const row = {};
      for (const [key, spec] of Object.entries(fields)) {
        row[key] = matchFieldWithWhen(c, spec, 0);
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
