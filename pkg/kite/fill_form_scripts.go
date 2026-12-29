package kite

import (
	"context"
)

const fillFormResolveControlScript = `(key) => {
  const norm = (s) => String(s == null ? '' : s).replace(/\u00a0/g, ' ').replace(/\s+/g, ' ').trim().toLowerCase();
  const refs = window.__kite_refs = (window.__kite_refs || {});
  let counter = window.__kite_tref || 0;
  const makeRef = (el) => {
    for (const [r, node] of Object.entries(refs)) { if (node === el) return r; }
    counter += 1;
    window.__kite_tref = counter;
    const ref = 't' + counter;
    refs[ref] = el;
    return ref;
  };
  const isVisible = (el) => {
    const r = el.getBoundingClientRect();
    const cs = getComputedStyle(el);
    return r.width > 0 && r.height > 0 && cs.visibility !== 'hidden' && cs.display !== 'none';
  };
  const labelTexts = (el) => {
    const out = [];
    if (el.labels && el.labels.length) for (const l of el.labels) out.push(l.innerText || l.textContent || '');
    const aria = el.getAttribute && el.getAttribute('aria-label');
    if (aria) out.push(aria);
    const ph = el.getAttribute && el.getAttribute('placeholder');
    if (ph) out.push(ph);
    const lb = el.getAttribute && el.getAttribute('aria-labelledby');
    if (lb) for (const id of lb.split(/\s+/)) { const n = document.getElementById(id); if (n) out.push(n.innerText || n.textContent || ''); }
    return out;
  };
  const tokens = (el) => {
    const out = [];
    const add = (v, w) => { const n = norm(v); if (n) out.push({ n, w }); };
    if (el.getAttribute && el.getAttribute('name')) add(el.getAttribute('name'), 120);
    if (el.id) add(el.id, 95);
    const aria = el.getAttribute && el.getAttribute('aria-label');
    if (aria) add(aria, 112);
    const ph = el.getAttribute && el.getAttribute('placeholder');
    if (ph) add(ph, 108);
    for (const t of labelTexts(el)) add(t, 110);
    if (el.tagName === 'INPUT' && (el.type === 'radio' || el.type === 'checkbox') && el.value) add(el.value, 88);
    return out;
  };
  const score = (el, needle) => {
    let best = 0;
    for (const tok of tokens(el)) {
      if (tok.n === needle) best = Math.max(best, tok.w);
      else if (needle.length >= 2 && (tok.n.includes(needle) || needle.includes(tok.n))) best = Math.max(best, tok.w - 45);
    }
    if (best > 0 && isVisible(el)) best += 3;
    return best;
  };
  const kindOf = (el) => {
    const tag = (el.tagName || '').toLowerCase();
    const type = (el.type || '').toLowerCase();
    if (tag === 'select') return 'select';
    if (tag === 'input' && (type === 'checkbox' || type === 'radio')) return type;
    const role = ((el.getAttribute && el.getAttribute('role')) || '').toLowerCase();
    if (role === 'combobox') return 'combobox';
    if (tag === 'input' && (el.getAttribute('aria-controls') || el.getAttribute('aria-expanded') !== null || ((el.getAttribute('aria-haspopup')) || '').toLowerCase() === 'listbox')) return 'combobox';
    return 'text';
  };
  const needle = norm(key);
  const radios = Array.from(document.querySelectorAll('input[type="radio"]')).filter(el => !el.disabled && norm(el.name) === needle);
  if (radios.length > 0) {
    return {
      kind: 'radio_group',
      ref: '',
      radios: radios.map(el => ({
        ref: makeRef(el),
        value: el.value || '',
        label: ((el.labels && el.labels[0] && (el.labels[0].innerText || el.labels[0].textContent)) || el.getAttribute('aria-label') || '').trim()
      }))
    };
  }
  const controls = Array.from(document.querySelectorAll('input,select,textarea,[role="combobox"],[contenteditable="true"]')).filter(el => {
    const tag = (el.tagName || '').toLowerCase();
    const type = (el.type || '').toLowerCase();
    if (el.disabled) return false;
    if (tag === 'input' && ['hidden', 'submit', 'button', 'reset', 'image', 'file'].includes(type)) return false;
    return true;
  });
  let bestEl = null, bestScore = 0;
  for (const el of controls) {
    const s = score(el, needle);
    if (s > bestScore) { bestScore = s; bestEl = el; }
  }
  if (!bestEl) return { kind: 'missing', ref: '', radios: [] };
  return { kind: kindOf(bestEl), ref: makeRef(bestEl), radios: [] };
}`

const fillFormValidationScript = `() => {
  const issues = [];
  const seen = new Set();
  const fieldName = (el) => {
    if (el.labels && el.labels.length) {
      for (const l of el.labels) {
        const t = (l.innerText || l.textContent || '').trim();
        if (t) return t;
      }
    }
    const al = ((el.getAttribute && el.getAttribute('aria-label')) || '').trim();
    if (al) return al;
    const ph = ((el.getAttribute && el.getAttribute('placeholder')) || '').trim();
    if (ph) return ph;
    const nm = ((el.getAttribute && el.getAttribute('name')) || '').trim();
    if (nm) return nm;
    return (el.id || '').trim();
  };
  const push = (el, msg) => {
    const nm = fieldName(el);
    const line = nm ? nm + ': ' + msg : msg;
    if (!seen.has(line)) { seen.add(line); issues.push(line); }
  };
  const ariaMessage = (el) => {
    let msg = '';
    const ids = (((el.getAttribute && el.getAttribute('aria-errormessage')) || '') + ' ' + ((el.getAttribute && el.getAttribute('aria-describedby')) || ''));
    for (const id of ids.split(/\s+/).filter(Boolean)) {
      const t = document.getElementById(id);
      if (t) {
        const txt = (t.innerText || t.textContent || '').trim();
        if (txt) { msg = txt; break; }
      }
    }
    return msg || 'aria-invalid';
  };
  const controls = Array.from(document.querySelectorAll('input,select,textarea,[role="combobox"]'));
  for (const el of controls) {
    const tag = (el.tagName || '').toLowerCase();
    const type = (el.type || '').toLowerCase();
    if (el.disabled) continue;
    if (tag === 'input' && ['hidden', 'submit', 'button', 'reset', 'image', 'file'].includes(type)) continue;
    if (typeof el.checkValidity === 'function' && el.willValidate !== false) {
      let ok = true;
      try { ok = el.checkValidity(); } catch (e) {}
      if (!ok) {
        let msg = String(el.validationMessage || '').trim();
        if (el.validity && el.validity.valueMissing && !/required/i.test(msg)) {
          msg = msg ? msg + ' (required)' : 'required';
        }
        if (!msg) msg = 'validation failed';
        push(el, msg);
      }
    }
    if (String((el.getAttribute && el.getAttribute('aria-invalid')) || '').toLowerCase() === 'true') {
      push(el, ariaMessage(el));
    }
  }
  for (const el of document.querySelectorAll('[aria-invalid="true"]')) {
    const tag = (el.tagName || '').toLowerCase();
    if (tag === 'input' || tag === 'select' || tag === 'textarea' || String((el.getAttribute('role')) || '').toLowerCase() === 'combobox') continue;
    push(el, ariaMessage(el));
  }
  return issues;
}`

const fillFormSetRadioScript = `(ref) => {
  const el = window.__kite_refs && window.__kite_refs[ref];
  if (!el) return false;
  const root = el.form || document;
  const name = el.name;
  for (const r of root.querySelectorAll('input[type="radio"]')) {
    if (r.name !== name) continue;
    const want = r === el;
    if (r.checked !== want) {
      r.checked = want;
      r.dispatchEvent(new Event('input', { bubbles: true }));
      r.dispatchEvent(new Event('change', { bubbles: true }));
    }
  }
  return true;
}`

type fillFormRadioOption struct {
	Ref   string `json:"ref"`
	Value string `json:"value"`
	Label string `json:"label"`
}

type fillFormControlInfo struct {
	Kind   string                `json:"kind"`
	Ref    string                `json:"ref"`
	Radios []fillFormRadioOption `json:"radios"`
}

func (p *Page) resolveFillFormControl(ctx context.Context, key string) (fillFormControlInfo, error) {
	v, err := p.evalInternal(ctx, fillFormResolveControlScript, key)
	if err != nil {
		return fillFormControlInfo{}, err
	}
	var info fillFormControlInfo
	if err := v.Unmarshal(&info); err != nil {
		return fillFormControlInfo{}, err
	}
	return info, nil
}

func (p *Page) fillFormControlKind(ctx context.Context, ref string) string {
	v, err := p.evalInternal(ctx, `(ref) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return 'missing';
		const tag = (el.tagName || '').toLowerCase();
		const type = (el.type || '').toLowerCase();
		if (tag === 'select') return 'select';
		if (tag === 'input' && (type === 'checkbox' || type === 'radio')) return type;
		const role = ((el.getAttribute && el.getAttribute('role')) || '').toLowerCase();
		if (role === 'combobox') return 'combobox';
		if (tag === 'input' && (el.getAttribute('aria-controls') || el.getAttribute('aria-expanded') !== null || ((el.getAttribute('aria-haspopup')) || '').toLowerCase() === 'listbox')) return 'combobox';
		return 'text';
	}`, ref)
	if err != nil {
		return "missing"
	}
	return v.String()
}

func (p *Page) fillFormValidationErrors(ctx context.Context) []string {
	v, err := p.evalInternal(ctx, fillFormValidationScript)
	if err != nil {
		return []string{}
	}
	var issues []string
	if err := v.Unmarshal(&issues); err != nil || issues == nil {
		return []string{}
	}
	return issues
}

func (p *Page) fillFormFieldValid(ctx context.Context, ref string) bool {
	v, err := p.evalInternal(ctx, `(ref) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return false;
		let ok = true;
		if (typeof el.checkValidity === 'function' && el.willValidate !== false) {
			try { ok = el.checkValidity(); } catch (e) { ok = true; }
		}
		if (String((el.getAttribute && el.getAttribute('aria-invalid')) || '').toLowerCase() === 'true') ok = false;
		return ok;
	}`, ref)
	if err != nil {
		return false
	}
	return v.String() == "true"
}

func (p *Page) setFillFormRadio(ctx context.Context, ref string) error {
	_, err := p.evalInternal(ctx, fillFormSetRadioScript, ref)
	if err == nil {
		p.invalidateCache()
	}
	return err
}
