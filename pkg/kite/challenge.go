package kite

import (
	"context"
	"fmt"
)

// ChallengeReport describes a detected anti-bot or CAPTCHA challenge on a page
// and, when auto-bypass was explicitly enabled, the outcome of the bypass
// attempt. By default Kite never interacts with a challenge: HumanHandoffRequired
// is true and BypassStatus is BypassStatusNotAttempted.
type ChallengeReport struct {
	Detected             bool   `json:"detected"`
	Kind                 string `json:"kind,omitempty"`
	Provider             string `json:"provider,omitempty"`
	Reason               string `json:"reason,omitempty"`
	StatusCode           int    `json:"status_code,omitempty"`
	HumanHandoffRequired bool   `json:"human_handoff_required"`
	URL                  string `json:"url,omitempty"`

	// BypassAttempted is true only when a BypassStrategy actually ran
	// (auto-bypass opted in and a strategy supported the provider).
	BypassAttempted bool `json:"bypass_attempted"`
	// BypassStatus is one of not_attempted, succeeded, failed, unsupported.
	BypassStatus string `json:"bypass_status"`
	// BypassProvider is the Name of the strategy that handled the challenge.
	BypassProvider string `json:"bypass_provider,omitempty"`
	// BypassAttempts is the number of attempts made (bounded by
	// MaxBypassAttempts).
	BypassAttempts int `json:"bypass_attempts,omitempty"`
	// BypassLatencyMs is the total time spent across bypass attempts.
	BypassLatencyMs int64 `json:"bypass_latency_ms,omitempty"`
	// BypassError is the redacted failure reason when BypassStatus is failed
	// or unsupported.
	BypassError string `json:"bypass_error,omitempty"`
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

// ChallengeProviderGenericVerification is the provider reported for a
// human-verification page that matched generic/Vietnamese text or a slider or
// puzzle widget instead of a known CAPTCHA vendor.
const ChallengeProviderGenericVerification = "generic-verification"

const detectChallengeScript = `() => {
  const url = location.href || '';
  const title = (document.title || '').toLowerCase();
  const q = (sel) => document.querySelector(sel) !== null;
  // A CAPTCHA widget whose response token is already populated is solved, not
  // an active challenge.
  const tokenPresent = (names, idPrefix) => {
    for (const name of names) {
      const els = document.querySelectorAll('[name="' + name + '"]');
      for (const el of els) {
        if (el && typeof el.value === 'string' && el.value.trim().length > 0) return true;
      }
    }
    if (idPrefix) {
      const els = document.querySelectorAll('[id^="' + idPrefix + '"]');
      for (const el of els) {
        if (el && typeof el.value === 'string' && el.value.trim().length > 0) return true;
      }
    }
    return false;
  };
  const turnstileSolved = tokenPresent(['cf-turnstile-response'], 'cf-chl-widget-');
  const recaptchaSolved = tokenPresent(['g-recaptcha-response']);
  const hcaptchaSolved = tokenPresent(['h-captcha-response']);
  let status = 0;
  try {
    const nav = performance.getEntriesByType('navigation')[0];
    if (nav && typeof nav.responseStatus === 'number') status = nav.responseStatus;
  } catch (e) {}
  if (title.includes('just a moment')) {
    return { detected: true, kind: 'captcha', provider: 'cloudflare-turnstile', reason: 'Cloudflare Turnstile/interstitial detected', status_code: status, url };
  }
  if (!turnstileSolved && q('.cf-turnstile, #challenge-running, #cf-challenge-running, iframe[src*="challenges.cloudflare.com"]')) {
    return { detected: true, kind: 'captcha', provider: 'cloudflare-turnstile', reason: 'Cloudflare Turnstile/interstitial detected', status_code: status, url };
  }
  const hcaptchaFrame = q('iframe[src*="hcaptcha.com"]');
  if (q('.h-captcha') || hcaptchaFrame) {
    if (!hcaptchaSolved) {
      return { detected: true, kind: 'captcha', provider: 'hcaptcha', reason: 'hCaptcha widget detected', status_code: status, url };
    }
  }
  if (!recaptchaSolved && (q('iframe[src*="google.com/recaptcha"], iframe[src*="recaptcha.net"], iframe[title*="reCAPTCHA"]') ||
      (q('.g-recaptcha') && !hcaptchaFrame))) {
    return { detected: true, kind: 'captcha', provider: 'recaptcha', reason: 'reCAPTCHA widget detected', status_code: status, url };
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
  const rawText = ((document.body && document.body.textContent) || '').slice(0, 20000).toLowerCase();
  const verifyText = /(xác minh|xác thực|người dùng thật|verify you are human|are you a robot|checking your browser|human verification)/.test(rawText);
  const verifyWidget = q('[class*=slider i][class*=verify i], [id*=slider i][id*=verify i], [class*=verify-slider i], .geetest_holder, #aliyunCaptcha, [class*=puzzle i][class*=captcha i], iframe[src*="captcha"], iframe[src*="challenge"]');
  if (verifyText && (verifyWidget || rawText.length < 800)) {
    return { detected: true, kind: 'captcha', provider: 'generic-verification', reason: 'Human-verification text or widget detected', status_code: status, url };
  }
  return { detected: false, status_code: status, url };
}`

// DetectChallenge inspects the current page for known CAPTCHA or bot-challenge
// interstitials (Cloudflare Turnstile, reCAPTCHA, hCaptcha, DataDome,
// PerimeterX) and for HTTP 403 challenge/access-denied pages. It only
// reports; it never interacts with, solves or bypasses a challenge, even when
// auto-bypass is enabled. Use HandleChallenge to run opt-in auto-bypass.
func (p *Page) DetectChallenge(ctx context.Context) (ChallengeReport, error) {
	v, err := p.evalInternal(ctx, detectChallengeScript)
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
	rep.BypassStatus = BypassStatusNotAttempted
	return rep, nil
}

// challengeWaitError builds the typed challenge_required error returned by
// wait when a challenge blocks progress. Provider and Kind are carried as
// structured fields so clients do not need to re-detect.
func challengeWaitError(rep ChallengeReport) *KiteError {
	provider := rep.Provider
	if provider == "" {
		provider = "unknown"
	}
	kind := rep.Kind
	if kind == "" {
		kind = ChallengeKindCaptcha
	}
	reason := rep.Reason
	if reason == "" {
		reason = "challenge page detected"
	}
	return &KiteError{
		Code:      ErrCodeChallengeRequired,
		Message:   fmt.Sprintf("human_handoff_required: %s (%s): %s", provider, kind, reason),
		Retryable: false,
		Hint:      "Hand off to a human to complete the challenge in the browser",
		Provider:  provider,
		Kind:      kind,
	}
}
