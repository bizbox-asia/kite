package kite

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type chooseState struct {
	Open         bool     `json:"open"`
	Clicked      string   `json:"clicked"`
	ClickedMatch bool     `json:"clickedMatch"`
	OptionsCount int      `json:"optionsCount"`
	Candidates   []string `json:"candidates"`
	Active       string   `json:"active"`
	ActiveMatch  bool     `json:"activeMatch"`
	InputValue   string   `json:"inputValue"`
	InputMatch   bool     `json:"inputMatch"`
}

const chooseStateScript = `(el, value, exact, doClick) => {
  if (!el || !el.isConnected) return { missing: true };
  const norm = (s) => String(s == null ? '' : s).replace(/\u00a0/g, ' ').replace(/\s+/g, ' ').trim().toLowerCase();
  const nv = norm(value);
  const vis = (n) => {
    if (!n) return false;
    const cs = getComputedStyle(n);
    if (cs.display === 'none' || cs.visibility === 'hidden' || parseFloat(cs.opacity) === 0) return false;
    const r = n.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  };
  const listboxes = Array.from(document.querySelectorAll('[role="listbox"]')).filter(vis);
  let opts = [];
  for (const lb of listboxes) {
    for (const o of lb.querySelectorAll('[role="option"]')) if (vis(o)) opts.push(o);
  }
  if (!opts.length) opts = Array.from(document.querySelectorAll('[role="option"]')).filter(vis);
  const raw = [];
  const norms = [];
  for (const o of opts) {
    const t = String(o.getAttribute('aria-label') || o.innerText || o.textContent || '').replace(/\s+/g, ' ').trim();
    raw.push(t);
    norms.push(norm(t));
  }
  const matchIdx = [];
  for (let i = 0; i < norms.length; i++) {
    const ok = exact ? norms[i] === nv : norms[i].includes(nv);
    if (ok) matchIdx.push(i);
  }
  let chosen = -1;
  if (matchIdx.length === 1) chosen = matchIdx[0];
  else if (matchIdx.length > 1) {
    const eq = matchIdx.find(i => norms[i] === nv);
    chosen = (eq !== undefined) ? eq : matchIdx[0];
  }
  let clicked = '';
  let clickedMatch = false;
  if (doClick && chosen >= 0) {
    clickedMatch = true;
    clicked = raw[chosen];
    const o = opts[chosen];
    try { o.scrollIntoView({ block: 'nearest' }); } catch (e) {}
    try {
      o.dispatchEvent(new MouseEvent('mouseover', { bubbles: true }));
      o.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
      o.dispatchEvent(new MouseEvent('mouseup', { bubbles: true }));
    } catch (e) {}
    if (typeof o.click === 'function') o.click(); else o.dispatchEvent(new MouseEvent('click', { bubbles: true }));
  }
  let active = '';
  const aid = el.getAttribute && el.getAttribute('aria-activedescendant');
  if (aid) {
    const ae = document.getElementById(aid);
    if (ae) active = norm(ae.getAttribute('aria-label') || ae.innerText || ae.textContent || '');
  }
  if (!active) {
    const cur = opts.find(o => o.getAttribute('aria-selected') === 'true' || o.getAttribute('data-active') === 'true' ||
      /(?:^|\s)(active|selected|focused|highlighted)(?:\s|$)/i.test(String(o.className || '')));
    if (cur) active = norm(cur.getAttribute('aria-label') || cur.innerText || cur.textContent || '');
  }
  if (!active && document.activeElement && document.activeElement.getAttribute && document.activeElement.getAttribute('role') === 'option') {
    active = norm(document.activeElement.getAttribute('aria-label') || document.activeElement.innerText || document.activeElement.textContent || '');
  }
  const inputVal = String((el && el.value !== undefined) ? el.value : (el ? (el.innerText || el.textContent || '') : ''));
  const niv = norm(inputVal);
  const open = opts.length > 0 || listboxes.length > 0 || (el.getAttribute && el.getAttribute('aria-expanded') === 'true');
  return {
    open: open,
    clicked: clicked,
    clickedMatch: clickedMatch,
    optionsCount: opts.length,
    candidates: raw.slice(0, 20),
    active: active,
    activeMatch: active !== '' && (exact ? active === nv : active.includes(nv)),
    inputValue: inputVal,
    inputMatch: niv !== '' && (exact ? niv === nv : niv.includes(nv))
  };
}`

func (p *Page) chooseEval(ctx context.Context, ref, value string, exact, doClick bool) (chooseState, error) {
	v, err := p.EvalWithRef(ctx, ref, chooseStateScript, value, exact, doClick)
	if err != nil {
		return chooseState{}, err
	}
	var st chooseState
	if err := v.Unmarshal(&st); err != nil {
		return chooseState{}, err
	}
	return st, nil
}

func (p *Page) verifyChooseValue(ctx context.Context, ref, want, label string, deadline time.Time) (string, bool) {
	for {
		v, err := p.EvalWithRef(ctx, ref, `(el, want, label) => {
			const norm = (s) => String(s == null ? '' : s).replace(/\u00a0/g, ' ').replace(/\s+/g, ' ').trim().toLowerCase();
			const v = String(el.value !== undefined ? el.value : (el.getAttribute('data-value') || el.innerText || el.textContent || ''));
			const nv = norm(v), nw = norm(want), nl = norm(label);
			const ok = nv !== '' && (exactMatch(nv, nw, nl));
			return { value: v.trim(), ok: ok };
			function exactMatch(v, w, l) {
				if (!w && !l) return false;
				return v === w || (l !== '' && v === l) || (w !== '' && v.includes(w)) || (l !== '' && v.includes(l));
			}
		}`, want, label)
		if err == nil {
			var res struct {
				Value string `json:"value"`
				OK    bool   `json:"ok"`
			}
			if err := v.Unmarshal(&res); err == nil && res.OK {
				return res.Value, true
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return "", false
		}
		select {
		case <-ctx.Done():
			return "", false
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// chooseOption drives an ARIA combobox: expand, wait for options, select the
// unique normalized match, verify the input value, and fall back to keyboard
// navigation (ArrowDown + Enter) for virtualized listboxes.
func (p *Page) chooseOption(ctx context.Context, opts ActOptions, timeout time.Duration) (string, error) {
	if strings.TrimSpace(opts.Ref) == "" {
		return "", fmt.Errorf("ref is required")
	}
	if strings.TrimSpace(opts.Value) == "" {
		return "", fmt.Errorf("value is required")
	}
	if err := p.ClickWith(ctx, opts.Ref, ClickOptions{Force: opts.Force, Human: opts.Human}, timeout); err != nil {
		return "", err
	}
	deadline := time.Now().Add(timeout)
	everOpen := false
	var last chooseState
	var lastErr error
	// Wait for the listbox to open (async comboboxes) and click a direct match.
	for time.Now().Before(deadline) {
		st, err := p.chooseEval(ctx, opts.Ref, opts.Value, opts.Exact, true)
		if err != nil {
			lastErr = err
			break
		}
		last = st
		if st.Open || st.OptionsCount > 0 {
			everOpen = true
		}
		if st.ClickedMatch {
			label := st.Clicked
			if label == "" {
				label = opts.Value
			}
			if val, ok := p.verifyChooseValue(ctx, opts.Ref, opts.Value, label, deadline); ok {
				if val == "" {
					val = label
				}
				return val, nil
			}
			return "", &KiteError{Code: ErrCodeElementNotActionable, Message: fmt.Sprintf("combobox %s value did not update to %q", opts.Ref, opts.Value), Retryable: true}
		}
		if everOpen {
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
	if !everOpen {
		if lastErr != nil {
			return "", lastErr
		}
		return "", &KiteError{
			Code:      ErrCodeElementNotActionable,
			Message:   fmt.Sprintf("combobox %s did not open a visible listbox", opts.Ref),
			Retryable: true,
			Hint:      "Expand the combobox or ensure its listbox/options become visible",
		}
	}

	// Keyboard fallback for virtualized lists: focus, ArrowDown until the
	// active option matches, then Enter.
	_, _ = p.EvalWithRef(ctx, opts.Ref, `(el) => { try { el.focus(); } catch (e) {} }`)
	for step := 0; step < 200 && time.Now().Before(deadline); step++ {
		st, err := p.chooseEval(ctx, opts.Ref, opts.Value, opts.Exact, true)
		if err != nil {
			lastErr = err
			break
		}
		last = st
		if st.ClickedMatch {
			label := st.Clicked
			if label == "" {
				label = opts.Value
			}
			if val, ok := p.verifyChooseValue(ctx, opts.Ref, opts.Value, label, time.Now().Add(time.Second)); ok {
				if val == "" {
					val = label
				}
				return val, nil
			}
		}
		if st.ActiveMatch || (step > 0 && st.InputMatch) {
			if err := p.Press(ctx, "Enter"); err == nil {
				label := st.Active
				if label == "" {
					label = opts.Value
				}
				if val, ok := p.verifyChooseValue(ctx, opts.Ref, opts.Value, label, time.Now().Add(time.Second)); ok {
					if val == "" {
						val = label
					}
					return val, nil
				}
			}
		}
		if err := p.Press(ctx, "ArrowDown"); err != nil {
			lastErr = err
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}

	// Refresh visible candidates for the error payload.
	if st, err := p.chooseEval(ctx, opts.Ref, opts.Value, opts.Exact, false); err == nil {
		last = st
	}
	if lastErr != nil && len(last.Candidates) == 0 {
		return "", lastErr
	}
	cands := append([]string(nil), last.Candidates...)
	msg := fmt.Sprintf("option_not_found: no option matching %q", opts.Value)
	if len(cands) > 0 {
		quoted := make([]string, 0, len(cands))
		for _, c := range cands {
			quoted = append(quoted, fmt.Sprintf("%q", c))
		}
		msg += " (visible: " + strings.Join(quoted, ", ") + ")"
	}
	return "", &KiteError{
		Code:       ErrCodeOptionNotFound,
		Message:    msg,
		Retryable:  false,
		Hint:       "Retry with one of the visible option labels, or set exact:true for an exact match",
		Candidates: cands,
	}
}
