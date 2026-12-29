package kite

import (
	"context"
	"fmt"
	"time"
)

// ConsentOptions controls how Page.DismissConsentWith interacts with overlays.
type ConsentOptions struct {
	// AllowAccept permits clicking an "accept all" button only when no reject,
	// necessary-only, or close/dismiss button is present. Off by default.
	AllowAccept bool
}

// ConsentResult reports what DismissConsent detected and clicked.
type ConsentResult struct {
	Detected  bool   `json:"detected"`
	Dismissed bool   `json:"dismissed"`
	Action    string `json:"action,omitempty"`
	Label     string `json:"label,omitempty"`
	Container string `json:"container,omitempty"`
	Strategy  string `json:"strategy,omitempty"`
}

const dismissConsentScript = `(opts) => {
  const allowAccept = !!(opts && opts.allowAccept);
  const vis = (el) => {
    if (!el || !el.isConnected) return false;
    const st = getComputedStyle(el);
    if (st.display === 'none' || st.visibility === 'hidden' || parseFloat(st.opacity) === 0) return false;
    const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  };
  const labelOf = (el) => {
    const t = (el.innerText || el.textContent || el.value || el.getAttribute('aria-label') || el.getAttribute('title') || '').replace(/\s+/g, ' ').trim();
    return t;
  };

  const knownSelectors = [
    '#onetrust-banner-sdk',
    '#CybotCookiebotDialog',
    '.cc-window',
    '#cookie-banner',
    '.cookie-banner',
    '[id*="cookie-banner" i]',
    '[class*="cookie-banner" i]',
    '[id*="consent" i][role="dialog"]',
    '[class*="consent" i][role="dialog"]',
    '[aria-label*="cookie" i]',
    '[aria-label*="consent" i]',
    '[role="dialog"]',
    '[role="alertdialog"]'
  ];
  const consentTextRe = /(cookie|consent|privacy|gdpr|tracking|newsletter|subscribe|chấp nhận cookie|quyền riêng tư|sử dụng cookie)/i;

  let container = null;
  let containerDesc = '';
  for (const sel of knownSelectors) {
    const els = document.querySelectorAll(sel);
    for (const el of els) {
      if (!vis(el)) continue;
      const isGenericDialog = sel === '[role="dialog"]' || sel === '[role="alertdialog"]';
      const txt = (el.innerText || el.textContent || '').trim();
      if (isGenericDialog && !consentTextRe.test(txt)) continue;
      container = el;
      containerDesc = el.id ? ('#' + el.id) : (el.className && typeof el.className === 'string' ? ('.' + el.className.trim().split(/\s+/)[0]) : sel);
      break;
    }
    if (container) break;
  }

  if (!container) return { detected: false, dismissed: false };

  const controls = Array.from(container.querySelectorAll('button, a[role="button"], input[type="button"], input[type="submit"], [role="button"]')).filter(vis);
  const rejectRe = /\b(reject\s*all|reject|decline\s*all|decline|deny|refuse|disagree|do\s+not\s+accept)\b|từ\s*chối|không\s*đồng\s*ý/i;
  const necessaryRe = /\b(only\s+necessary|necessary\s+only|only\s+essential|essential\s+only|use\s+necessary|keep\s+necessary|save\s+preferences|continue\s+without)\b|chỉ\s*(dùng\s*)?(cookie\s*)?(thiết\s*yếu|cần\s*thiết)/i;
  const closeRe = /^(close|dismiss|no\s*thanks|not\s*now|maybe\s*later|skip|×|✕|✖|x|đóng|bỏ\s*qua|để\s*sau)$/i;
  const acceptRe = /\b(accept\s*all|accept\s*cookies|accept|allow\s*all|agree|i\s*agree|got\s*it|ok)\b|đồng\s*ý|chấp\s*nhận/i;

  const pick = (re, action) => {
    for (const el of controls) {
      const lbl = labelOf(el);
      const aria = (el.getAttribute('aria-label') || '').trim();
      if (re.test(lbl) || (aria && re.test(aria))) {
        return { el, action, label: lbl || aria };
      }
    }
    return null;
  };

  let chosen = pick(rejectRe, 'reject')
    || pick(necessaryRe, 'necessary')
    || pick(closeRe, 'close');
  if (!chosen && allowAccept) {
    chosen = pick(acceptRe, 'accept');
  }
  if (!chosen) {
    return { detected: true, dismissed: false, container: containerDesc, strategy: 'none' };
  }
  chosen.el.click();
  return {
    detected: true,
    dismissed: true,
    action: chosen.action,
    label: chosen.label.slice(0, 120),
    container: containerDesc,
    strategy: 'button_click'
  };
}`

// DismissConsent detects a visible cookie/consent/newsletter overlay and
// dismisses it, preferring reject, necessary-only, and close controls without
// accepting tracking cookies.
func (p *Page) DismissConsent(ctx context.Context) (ConsentResult, error) {
	return p.DismissConsentWith(ctx, ConsentOptions{})
}

// DismissConsentWith is DismissConsent with explicit ConsentOptions.
func (p *Page) DismissConsentWith(ctx context.Context, opts ConsentOptions) (ConsentResult, error) {
	v, err := p.evalInternal(ctx, dismissConsentScript, map[string]any{"allowAccept": opts.AllowAccept})
	if err != nil {
		return ConsentResult{}, fmt.Errorf("dismiss_consent: %w", err)
	}
	var res ConsentResult
	if err := v.Unmarshal(&res); err != nil {
		return ConsentResult{}, fmt.Errorf("dismiss_consent: decode: %w", err)
	}
	if res.Dismissed {
		p.invalidateCache()
		_ = Sleep(ctx, 80*time.Millisecond)
	}
	return res, nil
}
