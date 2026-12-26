package kite

// LinkItem represents a resolved link discovered on a page.
type LinkItem struct {
	Text     string `json:"text"`
	URL      string `json:"url"`
	Rel      string `json:"rel,omitempty"`
	External bool   `json:"external,omitempty"`
}

// FormFieldInfo describes one control inside a discovered <form>.
type FormFieldInfo struct {
	Name        string   `json:"name,omitempty"`
	Type        string   `json:"type,omitempty"`
	Label       string   `json:"label,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Value       string   `json:"value,omitempty"`
	Options     []string `json:"options,omitempty"`
}

// FormInfo describes a discovered HTML <form>.
type FormInfo struct {
	Selector string          `json:"selector"`
	ID       string          `json:"id,omitempty"`
	Action   string          `json:"action,omitempty"`
	Method   string          `json:"method,omitempty"`
	Fields   []FormFieldInfo `json:"fields,omitempty"`
}

// SuggestedSchema is a synthesized ExtractOptions template for repeating card containers.
type SuggestedSchema struct {
	Selector   string                  `json:"selector"`
	Count      int                     `json:"count"`
	Confidence float64                 `json:"confidence"`
	SampleText string                  `json:"sampleText,omitempty"`
	Fields     map[string]ExtractField `json:"fields"`
}

const discoverScript = `(opts) => {
  const doc = document;
  const includeHidden = !!opts.includeHidden;
  const sameOriginOnly = !!opts.sameOriginOnly;
  const origin = location.origin || '';
  const txt = (el) => ((el.innerText !== undefined ? el.innerText : el.textContent) || '').replace(/\s+/g, ' ').trim();

  const links = [];
  const seenLinks = new Set();
  for (const a of doc.querySelectorAll('a[href]')) {
    const href = a.href || a.getAttribute('href') || '';
    if (!href || href.startsWith('javascript:')) continue;
    let external = false;
    if (origin) {
      try {
        const u = new URL(href, location.href);
        external = u.origin !== origin;
      } catch (_) {}
    }
    if (sameOriginOnly && external) continue;
    if (seenLinks.has(href)) continue;
    seenLinks.add(href);
    links.push({
      text: txt(a).slice(0, 200),
      url: href,
      rel: a.getAttribute('rel') || '',
      external: !!external
    });
    if (links.length >= 500) break;
  }

  const labelMap = new Map();
  for (const lb of doc.querySelectorAll('label[for]')) {
    labelMap.set(lb.getAttribute('for'), txt(lb));
  }
  const forms = [];
  let fIdx = 0;
  for (const f of doc.querySelectorAll('form')) {
    fIdx++;
    const flds = [];
    for (const ctrl of f.querySelectorAll('input, select, textarea')) {
      const tag = ctrl.tagName.toLowerCase();
      const typ = (ctrl.getAttribute('type') || (tag === 'select' ? 'select' : (tag === 'textarea' ? 'textarea' : 'text'))).toLowerCase();
      const id = ctrl.getAttribute('id') || '';
      const lb = (id && labelMap.get(id)) || (ctrl.closest('label') ? txt(ctrl.closest('label')) : '');
      const fi = {
        name: ctrl.getAttribute('name') || id || '',
        type: typ,
        label: lb,
        required: ctrl.hasAttribute('required'),
        placeholder: ctrl.getAttribute('placeholder') || '',
        value: ctrl.value !== undefined ? String(ctrl.value) : ''
      };
      if (tag === 'select') {
        fi.options = Array.from(ctrl.options || []).slice(0, 50).map(o => o.value || txt(o));
      }
      flds.push(fi);
    }
    forms.push({
      selector: f.id ? '#' + f.id : ('form:nth-of-type(' + fIdx + ')'),
      id: f.id || '',
      action: f.action || f.getAttribute('action') || '',
      method: (f.method || f.getAttribute('method') || 'get').toUpperCase(),
      fields: flds
    });
  }

  const groups = new Map();
  for (const el of doc.body ? doc.body.querySelectorAll('*') : []) {
    const tag = el.tagName.toLowerCase();
    if (tag === 'script' || tag === 'style' || tag === 'tr' || tag === 'td' || tag === 'th') continue;
    const cls = Array.from(el.classList || []).sort().join('.');
    if (!cls) continue;
    const sig = tag + '.' + cls;
    if (!groups.has(sig)) groups.set(sig, []);
    groups.get(sig).push(el);
  }
  const suggestedSchemas = [];
  for (const [sig, els] of groups.entries()) {
    if (els.length < 3 || els.length > 200) continue;
    const sample = els[0];
    const fields = {};
    let hits = 0;
    const h = sample.querySelector('h1,h2,h3,h4,h5,h6');
    if (h) { fields.title = { selector: h.tagName.toLowerCase() }; hits++; }
    const a = sample.querySelector('a[href]');
    if (a) { fields.url = { selector: 'a[href]', attr: 'href', type: 'url' }; hits++; }
    const img = sample.querySelector('img');
    if (img) { fields.image = { selector: 'img', textMode: 'src_lazy', resolveUrl: true }; hits++; }
    if (hits === 0) continue;
    suggestedSchemas.push({
      selector: sig,
      count: els.length,
      confidence: Math.min(0.95, 0.5 + hits * 0.15),
      sampleText: txt(sample).slice(0, 120),
      fields
    });
  }
  suggestedSchemas.sort((a, b) => (b.confidence * b.count) - (a.confidence * a.count));
  return { links, forms, suggestedSchemas: suggestedSchemas.slice(0, 5) };
}`
