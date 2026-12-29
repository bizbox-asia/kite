package kite

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Selector states accepted by WaitForState/Wait.
const (
	StateAttached  = "attached"
	StateDetached  = "detached"
	StateVisible   = "visible"
	StateHidden    = "hidden"
	StateEnabled   = "enabled"
	StateEditable  = "editable"
	StateChecked   = "checked"
	StateUnchecked = "unchecked"
	StateStable    = "stable"
)

func validWaitState(state string) bool {
	switch state {
	case StateAttached, StateDetached, StateVisible, StateHidden,
		StateEnabled, StateEditable, StateChecked, StateUnchecked, StateStable:
		return true
	}
	return false
}

// WaitOptions describes one AND-combined wait predicate.
type WaitOptions struct {
	Selector   string
	State      string
	Text       string
	TextHidden bool
	URL        string
	Frame      string
	JS         string
	MinCount   int
	HasJSONLD  bool
	// FailOnChallenge aborts the wait immediately when a CAPTCHA/anti-bot
	// challenge is detected instead of waiting for the timeout.
	FailOnChallenge bool
	Timeout         time.Duration
}

// Wait polls until every provided condition holds at the same time, or the
// timeout elapses. Supported states: attached, detached, visible, hidden,
// enabled, editable, checked, unchecked, stable.
func (p *Page) Wait(ctx context.Context, opts WaitOptions) error {
	if opts.Selector == "" && opts.State == "" && opts.Text == "" && !opts.TextHidden &&
		opts.URL == "" && opts.JS == "" && opts.MinCount <= 0 && !opts.HasJSONLD {
		return fmt.Errorf("wait requires selector, text, state, js, network_idle or time")
	}
	if opts.State != "" && opts.Selector == "" {
		return fmt.Errorf("wait: state requires selector")
	}
	if opts.MinCount > 0 && opts.Selector == "" {
		return fmt.Errorf("wait: min_count requires selector")
	}
	if opts.State != "" && !validWaitState(opts.State) {
		return fmt.Errorf("wait: unknown state %q", opts.State)
	}
	if opts.TextHidden && opts.Text == "" {
		return fmt.Errorf("wait: text_hidden requires text")
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	frameWorld, err := p.oopifFrame(ctx, opts.Frame)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(timeout)
	var lastRect []float64
	var stableSince time.Time
	for {
		if opts.FailOnChallenge {
			rep, err := p.DetectChallenge(ctx)
			if err != nil {
				return err
			}
			if rep.Detected {
				return challengeWaitError(rep)
			}
		}
		if opts.Selector != "" || opts.State != "" || opts.Text != "" || opts.TextHidden || opts.URL != "" || opts.Frame != "" || opts.MinCount > 0 || opts.HasJSONLD {
			waitArgs := map[string]any{
				"selector":   opts.Selector,
				"state":      opts.State,
				"text":       opts.Text,
				"textHidden": opts.TextHidden,
				"url":        opts.URL,
				"frame":      opts.Frame,
				"minCount":   opts.MinCount,
				"hasJsonld":  opts.HasJSONLD,
			}
			if frameWorld != "" {
				waitArgs["frame"] = ""
			}
			v, err := p.evalInFrameWorld(ctx, frameWorld, waitScript, waitArgs)
			if err != nil {
				return err
			}
			var res struct {
				OK   bool      `json:"ok"`
				Rect []float64 `json:"rect"`
			}
			if err := v.Unmarshal(&res); err != nil {
				return err
			}
			if opts.State == StateStable {
				if res.OK && len(res.Rect) == 4 {
					if lastRect != nil && sameRect(lastRect, res.Rect) {
						if time.Since(stableSince) >= 100*time.Millisecond {
							if opts.JS == "" {
								return nil
							}
							goto checkJSNow
						}
					} else {
						lastRect = res.Rect
						stableSince = time.Now()
					}
				} else {
					lastRect = nil
				}
				goto checkJS
			} else if res.OK {
				if opts.JS == "" {
					return nil
				}
			} else {
				goto checkJS
			}
		}
	checkJSNow:
		if opts.JS != "" {
			v, err := p.evalMainReadOnly(ctx, opts.JS)
			if err != nil {
				return err
			}
			var out any
			if err := v.Unmarshal(&out); err == nil && truthy(out) {
				return nil
			}
		}
	checkJS:
		if time.Now().After(deadline) {
			if rep, err := p.DetectChallenge(ctx); err == nil && rep.Detected {
				return challengeWaitError(rep)
			}
			if opts.State != "" {
				return fmt.Errorf("wait %s %q timeout after %s", opts.State, opts.Selector, timeout)
			}
			return fmt.Errorf("wait timeout after %s", timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

const waitScript = `(cfg) => {
  let doc = document;
  if (cfg.frame && cfg.frame !== 'main') {
    const fe = window.__kite_frames && window.__kite_frames[cfg.frame];
    if (!fe) return { ok: false, rect: null };
    try { doc = fe.contentDocument; } catch (e) { return { ok: false, rect: null }; }
    if (!doc) return { ok: false, rect: null };
  }
  const styleOf = (el) => {
    const win = el.ownerDocument && el.ownerDocument.defaultView;
    return win ? win.getComputedStyle(el) : getComputedStyle(el);
  };
  const isVisible = (el) => {
    if (!el) return false;
    const cs = styleOf(el);
    if (cs.display === 'none' || cs.visibility === 'hidden' || cs.visibility === 'collapse' ||
        cs.contentVisibility === 'hidden') return false;
    const rects = el.getClientRects ? el.getClientRects() : null;
    if (rects && rects.length === 0) return false;
    const r = el.getBoundingClientRect();
    if (!(r.width > 0 && r.height > 0)) return false;
    let cur = el;
    while (cur) {
      if (cur.getAttribute && (cur.getAttribute('aria-hidden') === 'true' || cur.hasAttribute('inert'))) return false;
      if (cur.parentElement) cur = cur.parentElement;
      else if (cur.getRootNode && cur.getRootNode().host) cur = cur.getRootNode().host;
      else cur = null;
    }
    return true;
  };
  const queryDeep = (root, sel) => {
    if (!root) return null;
    try {
      const direct = root.querySelector(sel);
      if (direct) return direct;
    } catch (e) { return null; }
    let all;
    try { all = root.querySelectorAll('*'); } catch (e) { return null; }
    for (const node of all) {
      if (node.shadowRoot) {
        const hit = queryDeep(node.shadowRoot, sel);
        if (hit) return hit;
      }
    }
    return null;
  };
  const el = cfg.selector ? queryDeep(doc, cfg.selector) : null;
  if (cfg.state) {
    switch (cfg.state) {
      case 'attached': if (!el) return { ok: false, rect: null }; break;
      case 'detached': if (el) return { ok: false, rect: null }; break;
      case 'visible': if (!isVisible(el)) return { ok: false, rect: null }; break;
      case 'hidden': if (isVisible(el)) return { ok: false, rect: null }; break;
      case 'enabled':
        if (!el || el.disabled || (el.matches && el.matches(':disabled')) ||
            (el.closest && el.closest('fieldset[disabled]'))) return { ok: false, rect: null };
        break;
      case 'editable': {
        if (!el || !isVisible(el) || el.disabled || el.readOnly) return { ok: false, rect: null };
        const tag = el.tagName ? el.tagName.toUpperCase() : '';
        const editable = tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable;
        if (!editable) return { ok: false, rect: null };
        break;
      }
      case 'checked':
        if (!el || !(el.checked === true || el.getAttribute('aria-checked') === 'true')) return { ok: false, rect: null };
        break;
      case 'unchecked':
        if (!el || !(el.checked === false || el.getAttribute('aria-checked') === 'false')) return { ok: false, rect: null };
        break;
      case 'stable': if (!isVisible(el)) return { ok: false, rect: null }; break;
      default: return { ok: false, rect: null };
    }
  } else if (cfg.selector && !(cfg.minCount > 0)) {
    if (!el) return { ok: false, rect: null };
  }
  if (cfg.minCount > 0 && cfg.selector) {
    const all = [];
    const collectDeep = (root, sel) => {
      try { all.push(...root.querySelectorAll(sel)); } catch (_) {}
      const walk = root.querySelectorAll ? root.querySelectorAll('*') : [];
      for (const n of walk) {
        if (n.shadowRoot) collectDeep(n.shadowRoot, sel);
      }
    };
    collectDeep(doc, cfg.selector);
    if (all.filter(isVisible).length < cfg.minCount) return { ok: false, rect: null };
  }
  if (cfg.hasJsonld) {
    let foundLD = false;
    for (const s of doc.querySelectorAll('script[type="application/ld+json"]')) {
      try {
        const t = (s.textContent || '').trim();
        if (t && JSON.parse(t)) { foundLD = true; break; }
      } catch (_) {}
    }
    if (!foundLD) return { ok: false, rect: null };
  }
  const bodyText = doc.body ? doc.body.innerText : '';
  if (cfg.textHidden) {
    if (bodyText.includes(cfg.text)) return { ok: false, rect: null };
  } else if (cfg.text && !bodyText.includes(cfg.text)) {
    return { ok: false, rect: null };
  }
  if (cfg.url) {
    const loc = (doc.defaultView || window).location.href;
    const pat = cfg.url;
    if (pat.includes('*')) {
      const re = new RegExp('^' + pat.split('*').map(s => s.replace(/[.+?^${}()|[\]\\]/g, '\\$&')).join('.*') + '$');
      if (!re.test(loc)) return { ok: false, rect: null };
    } else if (!loc.includes(pat)) {
      return { ok: false, rect: null };
    }
  }
  let rect = null;
  if (el && el.getBoundingClientRect) {
    const r = el.getBoundingClientRect();
    rect = [r.x, r.y, r.width, r.height];
  }
  return { ok: true, rect };
}`

func sameRect(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// WaitForState waits until selector matches state (attached, detached, visible,
// hidden, enabled, editable, checked, unchecked or stable), or the timeout
// elapses. It polls cheaply (50 ms) and always returns.
func (p *Page) WaitForState(ctx context.Context, selector, state string, timeout time.Duration) error {
	if selector == "" {
		return fmt.Errorf("wait: state requires selector")
	}
	if state == "" {
		state = StateVisible
	}
	return p.Wait(ctx, WaitOptions{Selector: selector, State: state, Timeout: timeout})
}

// WaitForItems waits until at least minCount visible elements match selector.
func (p *Page) WaitForItems(ctx context.Context, selector string, minCount int, timeout time.Duration) error {
	if selector == "" || minCount <= 0 {
		return fmt.Errorf("wait: WaitForItems requires selector and minCount > 0")
	}
	return p.Wait(ctx, WaitOptions{Selector: selector, MinCount: minCount, Timeout: timeout})
}

// WaitForFunc waits until script evaluates to a truthy value.
func (p *Page) WaitForFunc(ctx context.Context, script string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		v, err := p.Eval(ctx, script)
		if err != nil {
			return err
		}
		var out any
		if err := v.Unmarshal(&out); err == nil && truthy(out) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("wait func timeout after %s", timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		return t != ""
	default:
		return true
	}
}

// WaitNetworkIdle waits until no network request has been in flight for idle.
// Requests still open after timeout are counted in the error.
func (b *Browser) WaitNetworkIdle(ctx context.Context, idle, timeout time.Duration) error {
	return b.waitNetworkIdleSession(ctx, "", idle, timeout)
}

// WaitNetworkIdle waits until no network request for this page's session has
// been in flight for idle.
func (p *Page) WaitNetworkIdle(ctx context.Context, idle, timeout time.Duration) error {
	return p.b.waitNetworkIdleSession(ctx, p.SessionID, idle, timeout)
}

func (b *Browser) waitNetworkIdleSession(ctx context.Context, sessionID string, idle, timeout time.Duration) error {
	if idle <= 0 {
		idle = 300 * time.Millisecond
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	quietSince := time.Now()
	for {
		now := time.Now()
		inflight := b.log.InflightForSession(sessionID)
		if inflight == 0 {
			if now.Sub(quietSince) >= idle {
				return nil
			}
		} else {
			quietSince = now
		}
		if now.After(deadline) {
			return fmt.Errorf("network idle timeout after %s (%d in flight)", timeout, inflight)
		}
		waitDur := time.Until(deadline)
		if inflight == 0 {
			if rem := idle - now.Sub(quietSince); rem < waitDur {
				waitDur = rem
			}
		}
		if waitDur <= 0 {
			continue
		}
		timer := time.NewTimer(waitDur)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-b.netNotifyCh():
			timer.Stop()
		case <-timer.C:
			timer.Stop()
		}
	}
}

// NetworkMatchOptions filters network requests for WaitForNetwork.
type NetworkMatchOptions struct {
	URLContains string
	Method      string
	Status      int
	SinceSeq    int64
}

func matchNetworkEntry(e NetworkEntry, sessionID string, opts NetworkMatchOptions) bool {
	if opts.SinceSeq > 0 && e.Seq <= opts.SinceSeq {
		return false
	}
	if sessionID != "" && e.SessionID != "" && e.SessionID != sessionID {
		return false
	}
	if opts.URLContains != "" && !strings.Contains(e.URL, opts.URLContains) {
		return false
	}
	if opts.Method != "" && !strings.EqualFold(e.Method, opts.Method) {
		return false
	}
	if opts.Status != 0 && e.Status != opts.Status {
		return false
	}
	return true
}

// WaitForNetwork waits until a captured network request on this page matches
// opts. It is woken by network events instead of polling.
func (p *Page) WaitForNetwork(ctx context.Context, opts NetworkMatchOptions, timeout time.Duration) (NetworkEntry, error) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		for _, e := range p.b.Network() {
			if matchNetworkEntry(e, p.SessionID, opts) {
				return e, nil
			}
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return NetworkEntry{}, fmt.Errorf("wait for network timed out after %s", timeout)
		}
		timer := time.NewTimer(remaining)
		select {
		case <-ctx.Done():
			timer.Stop()
			return NetworkEntry{}, ctx.Err()
		case <-p.b.netNotifyCh():
			timer.Stop()
		case <-timer.C:
			timer.Stop()
		}
	}
}

// ExpectOptions is one assertion checked against the page. Every field that
// is set must hold.
type ExpectOptions struct {
	// Selector must match at least one element (unless HasCount is true with Count == 0).
	Selector string
	// Count, with Selector, is the exact number of matching elements.
	Count int
	// HasCount distinguishes an explicit Count=0 from an omitted Count.
	HasCount bool
	// Text must appear in document.body.innerText.
	Text string
	// Ref must exist; Value, when non-empty or HasValue is true, must equal its value property.
	Ref      string
	Value    string
	HasValue bool
	// Visible, Enabled, and Checked assert element state on Ref or Selector.
	Visible *bool
	Enabled *bool
	Checked *bool
	// Timeout enables polling auto-retry until assertions pass or timeout expires.
	Timeout time.Duration
	// Frame optionally scopes selector/text checks to a frame ref (main, f1, ...).
	Frame string
}

// Expect checks assertions and returns a descriptive error when one fails.
func (p *Page) Expect(ctx context.Context, opts ExpectOptions) error {
	if opts.Selector == "" && opts.Text == "" && opts.Ref == "" {
		return errors.New("expect: nothing to check")
	}
	if opts.Timeout <= 0 {
		return p.expectOnce(ctx, opts)
	}
	deadline := time.Now().Add(opts.Timeout)
	var lastErr error
	for {
		lastErr = p.expectOnce(ctx, opts)
		if lastErr == nil {
			return nil
		}
		if errors.Is(lastErr, ErrStaleRef) {
			return lastErr
		}
		if time.Now().After(deadline) {
			return lastErr
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (p *Page) expectOnce(ctx context.Context, opts ExpectOptions) error {
	if opts.Ref != "" {
		if err := p.checkRefGen(opts.Ref); err != nil {
			return err
		}
	}
	if opts.Frame != "" && opts.Frame != "main" {
		if _, err := p.Frames(ctx); err != nil {
			return err
		}
	}
	v, err := p.evalInternal(ctx, `(o) => {
		const problems = [];
		let doc = document;
		if (o.Frame && o.Frame !== 'main') {
			const fe = window.__kite_frames && window.__kite_frames[o.Frame];
			if (!fe || !fe.contentDocument) return ['frame not found: ' + o.Frame];
			doc = fe.contentDocument;
		}
		const checkState = (el, label) => {
			if (!el) return;
			if (o.Visible !== null && o.Visible !== undefined) {
				const vis = Boolean(el.checkVisibility ? el.checkVisibility({ checkOpacity: false, checkVisibilityCSS: true }) : el.offsetParent !== null);
				if (vis !== o.Visible) problems.push(label + ' visible=' + vis + ' != ' + o.Visible);
			}
			if (o.Enabled !== null && o.Enabled !== undefined) {
				const en = !el.disabled && el.getAttribute('aria-disabled') !== 'true';
				if (en !== o.Enabled) problems.push(label + ' enabled=' + en + ' != ' + o.Enabled);
			}
			if (o.Checked !== null && o.Checked !== undefined) {
				const ch = Boolean(el.checked || el.getAttribute('aria-checked') === 'true');
				if (ch !== o.Checked) problems.push(label + ' checked=' + ch + ' != ' + o.Checked);
			}
		};
		if (o.Selector) {
			const list = doc.querySelectorAll(o.Selector);
			if (o.HasCount) {
				if (list.length !== o.Count) problems.push('count ' + list.length + ' != ' + o.Count + ' for ' + o.Selector);
			} else if (o.Count > 0) {
				if (list.length !== o.Count) problems.push('count ' + list.length + ' != ' + o.Count + ' for ' + o.Selector);
			} else if (list.length === 0) {
				problems.push('selector not found: ' + o.Selector);
			}
			if (list.length > 0) checkState(list[0], o.Selector);
		}
		if (o.Text && !(doc.body && doc.body.innerText.includes(o.Text))) problems.push('text not found: ' + o.Text);
		if (o.Ref) {
			const el = window.__kite_refs && window.__kite_refs[o.Ref];
			if (!el || !el.isConnected) problems.push('__stale_ref__:' + o.Ref);
			else {
				if ((o.HasValue || o.Value) && String(el.value) !== o.Value) problems.push('value ' + JSON.stringify(String(el.value)) + ' != ' + JSON.stringify(o.Value));
				checkState(el, o.Ref);
			}
		}
		return problems;
	}`, map[string]any{
		"Selector": opts.Selector,
		"Count":    opts.Count,
		"HasCount": opts.HasCount,
		"Text":     opts.Text,
		"Ref":      opts.Ref,
		"Value":    opts.Value,
		"HasValue": opts.HasValue,
		"Visible":  opts.Visible,
		"Enabled":  opts.Enabled,
		"Checked":  opts.Checked,
		"Frame":    opts.Frame,
	})
	if err != nil {
		return err
	}
	var problems []string
	if err := v.Unmarshal(&problems); err != nil {
		return err
	}
	for _, problem := range problems {
		if strings.HasPrefix(problem, "__stale_ref__:") {
			return fmt.Errorf("%w: ref %s is missing or disconnected", ErrStaleRef, opts.Ref)
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("expect failed: %s", strings.Join(problems, "; "))
	}
	return nil
}

// WaitFor waits until both selector matches and text appears in the body (when
// provided), or timeout. It returns an error on timeout so callers never
// proceed on an unready page.
func (p *Page) WaitFor(ctx context.Context, selector, text string, timeout time.Duration) error {
	return p.Wait(ctx, WaitOptions{Selector: selector, Text: text, Timeout: timeout})
}

// WaitIdleOptions configures Page.WaitIdle.
type WaitIdleOptions struct {
	// IdleMs is the quiet window in milliseconds (default 300).
	IdleMs int
	// Timeout bounds the wait (default 30s).
	Timeout time.Duration
	// MaxInflight allows up to this many active requests during the quiet window (default 0).
	MaxInflight int
}

// WaitIdle waits until both active network requests for this page's session are
// <= MaxInflight and the page DOM mutation counter (__kite_mut) has remained
// unchanged for IdleMs continuously.
func (p *Page) WaitIdle(ctx context.Context, opts WaitIdleOptions) error {
	if opts.IdleMs < 0 {
		return &KiteError{Code: ErrCodeInvalidArg, Message: "wait_idle: idle_ms must be >= 0"}
	}
	if opts.MaxInflight < 0 {
		return &KiteError{Code: ErrCodeInvalidArg, Message: "wait_idle: max_inflight must be >= 0"}
	}
	idle := time.Duration(opts.IdleMs) * time.Millisecond
	if idle == 0 {
		idle = 300 * time.Millisecond
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	var quietSince time.Time
	var lastMut int64 = -1
	var lastTime float64
	haveBaseline := false

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		inflight := 0
		if p.b != nil && p.b.log != nil {
			inflight = p.b.log.InflightForSession(p.SessionID)
		}
		st, ok := p.probeMutState(ctx, "")
		now := time.Now()
		if inflight <= opts.MaxInflight && ok {
			if !haveBaseline || st.N != lastMut || !sameTimeOrigin(st.T, lastTime) {
				haveBaseline = true
				lastMut = st.N
				lastTime = st.T
				quietSince = now
			} else if now.Sub(quietSince) >= idle {
				return nil
			}
		} else {
			haveBaseline = false
			quietSince = time.Time{}
		}
		if now.After(deadline) {
			return &KiteError{
				Code:      ErrCodeTimeout,
				Message:   fmt.Sprintf("wait_idle timed out after %s (inflight=%d, max_inflight=%d)", timeout, inflight, opts.MaxInflight),
				Retryable: true,
			}
		}
		if err := Sleep(ctx, 25*time.Millisecond); err != nil {
			return err
		}
	}
}

// Sleep pauses for d or until the context is done.
func Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
