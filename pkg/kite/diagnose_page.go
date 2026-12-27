package kite

import (
	"context"
	"fmt"
)

const diagnoseScript = `() => {
  const doc = document;
  const body = (doc.body && doc.body.innerText) || '';
  const text = body.replace(/\s+/g, ' ').trim();
  const lower = text.toLowerCase();
  const title = doc.title || '';
  const q = (sel) => doc.querySelector(sel);
  const qa = (sel) => doc.querySelectorAll(sel).length;
  const vis = (el) => !!el && (el.offsetWidth > 0 || el.offsetHeight > 0 || el.getClientRects().length > 0);
  let status = 0;
  try {
    const nav = performance.getEntriesByType('navigation')[0];
    if (nav && typeof nav.responseStatus === 'number') status = nav.responseStatus;
  } catch (e) {}
  const forms = Array.from(doc.querySelectorAll('form'));
  const loginForm = forms.some((f) => {
    const action = (f.getAttribute('action') || '').toLowerCase();
    return /login|signin|sign-in|auth/.test(action) || f.querySelector('input[type=password]') !== null;
  });
  const main = q('main, article, [role=main]');
  const mainText = main ? ((main.innerText || '').trim()) : '';
  return {
    url: location.href || '',
    title,
    status,
    text: text.slice(0, 4000),
    password_input: vis(q('input[type=password]')),
    email_input: vis(q('input[type=email], input[name*=email i], input[autocomplete*=email i], input[name*=user i]')),
    otp_input: vis(q('input[autocomplete=one-time-code], input[name*=otp i], input[name*=code i]')),
    login_form: loginForm,
    consent_banner: q('#onetrust-banner-sdk, .onetrust-pc-dark-filter, [class*=cookie-banner i], [id*=cookie-banner i], [aria-label*=cookie i], [class*=consent i][role=dialog]') !== null ||
      (/(accept all|accept cookies|we value your privacy|chấp nhận|đồng ý)/).test(lower) && qa('button') > 0 && text.length < 3000,
    paywall: /(subscribe to continue|subscription required|paywall|premium content|for subscribers|đăng ký để đọc)/.test(lower),
    form_errors: Array.from(doc.querySelectorAll('[aria-invalid=true], [role=alert], .error, .field-error, .invalid-feedback, .error-message'))
      .map((e) => ((e.innerText || '').trim())).filter((s) => s.length > 0).slice(0, 5),
    body_len: text.length,
    main_text_len: mainText.length,
    interactive: qa('a,button,input,select,textarea,[role=button]'),
    success_marker: /(thank you|success|đặt hàng thành công|cảm ơn|saved successfully)/.test(lower) ||
      q('[role=status], .alert-success, .success') !== null
  };
}`

// Diagnose classifies the current page (normal, login wall, MFA, consent,
// paywall, challenge, HTTP error, empty, form errors, success) with evidence.
// It is read-only: it never clicks, fills or changes the page.
func (p *Page) Diagnose(ctx context.Context) (Diagnosis, error) {
	challenge, err := p.DetectChallenge(ctx)
	if err != nil {
		return Diagnosis{}, fmt.Errorf("diagnose: challenge probe: %w", err)
	}
	if challenge.Detected {
		evidence := make([]string, 0, 3)
		if challenge.Reason != "" {
			evidence = append(evidence, challenge.Reason)
		}
		if challenge.Provider != "" {
			evidence = append(evidence, "provider: "+challenge.Provider)
		}
		if challenge.StatusCode > 0 {
			evidence = append(evidence, fmt.Sprintf("HTTP status %d", challenge.StatusCode))
		}
		return newDiagnosis(PageStateChallenge, 0.9, evidence...), nil
	}

	v, err := p.evalInternal(ctx, diagnoseScript)
	if err != nil {
		return Diagnosis{}, fmt.Errorf("diagnose: gather signals: %w", err)
	}
	var sig pageSignals
	if err := v.Unmarshal(&sig); err != nil {
		return Diagnosis{}, fmt.Errorf("diagnose: decode signals: %w", err)
	}
	// Fallback for browsers that do not expose navigation responseStatus.
	if sig.Status == 0 && sig.URL != "" {
		for _, e := range p.b.Network() {
			if e.ResourceType == "Document" && e.Status > 0 && e.URL == sig.URL {
				sig.Status = e.Status
			}
		}
	}
	return classifyPageSignals(sig), nil
}
