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
	HumanHandoffRequired bool   `json:"human_handoff_required"`
	URL                  string `json:"url,omitempty"`
}

// DetectChallenge inspects the current page for known CAPTCHA or bot-challenge
// interstitials (Cloudflare Turnstile, reCAPTCHA, hCaptcha, DataDome, PerimeterX).
func (p *Page) DetectChallenge(ctx context.Context) (ChallengeReport, error) {
	v, err := p.Eval(ctx, `() => {
		const url = location.href || '';
		const title = (document.title || '').toLowerCase();
		const q = (sel) => document.querySelector(sel) !== null;
		if (q('.cf-turnstile, #challenge-running, iframe[src*="challenges.cloudflare.com"]') || title.includes('just a moment')) {
			return { detected: true, kind: 'captcha', provider: 'cloudflare-turnstile', reason: 'Cloudflare Turnstile/interstitial detected', url };
		}
		if (q('.g-recaptcha, iframe[src*="google.com/recaptcha"], iframe[src*="recaptcha.net"]')) {
			return { detected: true, kind: 'captcha', provider: 'recaptcha', reason: 'reCAPTCHA widget detected', url };
		}
		if (q('.h-captcha, iframe[src*="hcaptcha.com"]')) {
			return { detected: true, kind: 'captcha', provider: 'hcaptcha', reason: 'hCaptcha widget detected', url };
		}
		if (q('iframe[src*="captcha-delivery.com"], #ddv1-captcha-container')) {
			return { detected: true, kind: 'captcha', provider: 'datadome', reason: 'DataDome challenge detected', url };
		}
		if (q('#px-captcha')) {
			return { detected: true, kind: 'captcha', provider: 'perimeterx', reason: 'PerimeterX challenge detected', url };
		}
		return { detected: false, url };
	}`)
	if err != nil {
		return ChallengeReport{}, err
	}
	var rep ChallengeReport
	if err := v.Unmarshal(&rep); err != nil {
		return ChallengeReport{}, err
	}
	rep.HumanHandoffRequired = rep.Detected
	return rep, nil
}
