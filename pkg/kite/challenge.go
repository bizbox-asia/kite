package kite

import (
	"context"
)

// ChallengeReport describes a detected anti-bot or CAPTCHA challenge on a page.
// Kite never solves or bypasses challenges; HumanHandoffRequired signals that
// the caller should stop and ask a human to complete the check.
type ChallengeReport struct {
	Detected             bool   `json:"detected"`
	Kind                 string `json:"kind,omitempty"`
	Provider             string `json:"provider,omitempty"`
	Reason               string `json:"reason,omitempty"`
	StatusCode           int    `json:"status_code,omitempty"`
	HumanHandoffRequired bool   `json:"human_handoff_required"`
	URL                  string `json:"url,omitempty"`
}

// Challenge kinds reported by DetectChallenge.
const (
	// ChallengeKindCaptcha is a CAPTCHA widget or interstitial
	// (Cloudflare Turnstile, reCAPTCHA, hCaptcha, DataDome, PerimeterX).
	ChallengeKindCaptcha = "captcha"
	// ChallengeKindChallenge is a WAF/bot challenge or block page.
	ChallengeKindChallenge = "challenge"
	// ChallengeKindAccessDenied is an HTTP 403 access-denied page.
	ChallengeKindAccessDenied = "access_denied"
)

const detectChallengeScript = `() => {
  const url = location.href || '';
  const title = (document.title || '').toLowerCase();
  const q = (sel) => document.querySelector(sel) !== null;
  let status = 0;
  try {
    const nav = performance.getEntriesByType('navigation')[0];
    if (nav && typeof nav.responseStatus === 'number') status = nav.responseStatus;
  } catch (e) {}
  if (q('.cf-turnstile, #challenge-running, #cf-challenge-running, iframe[src*="challenges.cloudflare.com"]') || title.includes('just a moment')) {
    return { detected: true, kind: 'captcha', provider: 'cloudflare-turnstile', reason: 'Cloudflare Turnstile/interstitial detected', status_code: status, url };
  }
  if (q('.g-recaptcha, iframe[src*="google.com/recaptcha"], iframe[src*="recaptcha.net"]')) {
    return { detected: true, kind: 'captcha', provider: 'recaptcha', reason: 'reCAPTCHA widget detected', status_code: status, url };
  }
  if (q('.h-captcha, iframe[src*="hcaptcha.com"]')) {
    return { detected: true, kind: 'captcha', provider: 'hcaptcha', reason: 'hCaptcha widget detected', status_code: status, url };
  }
  if (q('iframe[src*="captcha-delivery.com"], #ddv1-captcha-container')) {
    return { detected: true, kind: 'captcha', provider: 'datadome', reason: 'DataDome challenge detected', status_code: status, url };
  }
  if (q('#px-captcha')) {
    return { detected: true, kind: 'captcha', provider: 'perimeterx', reason: 'PerimeterX challenge detected', status_code: status, url };
  }
  const blockTitle = title.includes('attention required') || title.includes('access denied') ||
    title.includes('403 forbidden') || title.includes('sorry, you have been blocked');
  let body = '';
  if (status === 403 || blockTitle) {
    body = ((document.body && document.body.innerText) || '').slice(0, 20000).toLowerCase();
  }
  const cfBlock = q('#cf-wrapper, #cf-error-details, .cf-browser-verification') ||
    title.includes('attention required') ||
    body.includes('sorry, you have been blocked') ||
    body.includes('why have i been blocked') ||
    body.includes('cloudflare ray id');
  if (cfBlock) {
    return { detected: true, kind: 'challenge', provider: 'cloudflare', reason: 'Cloudflare challenge/block page', status_code: status, url };
  }
  if (status === 403) {
    return { detected: true, kind: 'access_denied', provider: 'http-403', reason: 'HTTP 403 challenge/access denied page', status_code: 403, url };
  }
  if (blockTitle) {
    return { detected: true, kind: 'access_denied', provider: 'http-403', reason: '403 access denied page markers detected', status_code: status, url };
  }
  return { detected: false, status_code: status, url };
}`

// DetectChallenge inspects the current page for known CAPTCHA or bot-challenge
// interstitials (Cloudflare Turnstile, reCAPTCHA, hCaptcha, DataDome,
// PerimeterX) and for HTTP 403 challenge/access-denied pages. It only
// reports; it never interacts with, solves or bypasses a challenge.
func (p *Page) DetectChallenge(ctx context.Context) (ChallengeReport, error) {
	v, err := p.Eval(ctx, detectChallengeScript)
	if err != nil {
		return ChallengeReport{}, err
	}
	var rep ChallengeReport
	if err := v.Unmarshal(&rep); err != nil {
		return ChallengeReport{}, err
	}
	// Fallback for browsers that do not expose navigation responseStatus:
	// look up the logged Document response for the same URL.
	if rep.StatusCode == 0 && rep.URL != "" {
		for _, e := range p.b.Network() {
			if e.ResourceType == "Document" && e.Status > 0 && e.URL == rep.URL {
				rep.StatusCode = e.Status
			}
		}
	}
	if !rep.Detected && rep.StatusCode == 403 {
		rep.Detected = true
		rep.Kind = ChallengeKindAccessDenied
		rep.Provider = "http-403"
		rep.Reason = "HTTP 403 challenge/access denied page"
	}
	if rep.Detected && rep.Kind == "" {
		rep.Kind = ChallengeKindCaptcha
	}
	rep.HumanHandoffRequired = rep.Detected
	return rep, nil
}
