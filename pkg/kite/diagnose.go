package kite

import (
	"context"
	"fmt"
	"strings"
)

// PageState classifies what kind of page the agent is looking at before it
// acts. It is intentionally coarse: each state implies a different next move.
type PageState string

const (
	// PageStateOK is a normal page with content and no blocking markers.
	PageStateOK PageState = "ok"
	// PageStateLoginRequired is a login wall (password form or login page).
	PageStateLoginRequired PageState = "login_required"
	// PageStateMFARequired asks for a one-time code or second factor.
	PageStateMFARequired PageState = "mfa_required"
	// PageStateConsentRequired shows a cookie/consent banner.
	PageStateConsentRequired PageState = "consent_required"
	// PageStatePaywall gates content behind a subscription.
	PageStatePaywall PageState = "paywall"
	// PageStateChallenge is a CAPTCHA/anti-bot interstitial.
	PageStateChallenge PageState = "challenge"
	// PageStateRateLimited is an HTTP 429 page.
	PageStateRateLimited PageState = "rate_limited"
	// PageStateNotFound is an HTTP 404 page.
	PageStateNotFound PageState = "not_found"
	// PageStateServerError is an HTTP 5xx page.
	PageStateServerError PageState = "server_error"
	// PageStateEmpty rendered but has no meaningful content.
	PageStateEmpty PageState = "empty"
	// PageStateFormErrors shows validation errors after a submit.
	PageStateFormErrors PageState = "form_errors"
	// PageStateSuccess shows a success confirmation.
	PageStateSuccess PageState = "success"
	// PageStateUnknown means no signal was recognizable; never guess.
	PageStateUnknown PageState = "unknown"
)

// AllPageStates returns every PageState in declaration order.
func AllPageStates() []PageState {
	return []PageState{
		PageStateOK,
		PageStateLoginRequired,
		PageStateMFARequired,
		PageStateConsentRequired,
		PageStatePaywall,
		PageStateChallenge,
		PageStateRateLimited,
		PageStateNotFound,
		PageStateServerError,
		PageStateEmpty,
		PageStateFormErrors,
		PageStateSuccess,
		PageStateUnknown,
	}
}

// Diagnosis is the read-only result of Page.Diagnose: a state, a confidence in
// [0,1] and the concrete evidence that produced them.
type Diagnosis struct {
	State      PageState `json:"state"`
	Confidence float64   `json:"confidence"`
	Evidence   []string  `json:"evidence"`
}

// pageSignals is the raw, unclassified DOM evidence gathered by diagnoseScript.
type pageSignals struct {
	URL           string   `json:"url"`
	Title         string   `json:"title"`
	Status        int      `json:"status"`
	Text          string   `json:"text"`
	PasswordInput bool     `json:"password_input"`
	EmailInput    bool     `json:"email_input"`
	OTPInput      bool     `json:"otp_input"`
	LoginForm     bool     `json:"login_form"`
	ConsentBanner bool     `json:"consent_banner"`
	Paywall       bool     `json:"paywall"`
	FormErrors    []string `json:"form_errors"`
	BodyLen       int      `json:"body_len"`
	MainTextLen   int      `json:"main_text_len"`
	Interactive   int      `json:"interactive"`
	SuccessMarker bool     `json:"success_marker"`
}

func newDiagnosis(state PageState, confidence float64, evidence ...string) Diagnosis {
	return Diagnosis{State: state, Confidence: confidence, Evidence: evidence}
}

// classifyPageSignals turns raw DOM evidence into a PageState. Transport-level
// states (429/404/5xx) win over body markers because they explain the page.
func classifyPageSignals(sig pageSignals) Diagnosis {
	text := strings.ToLower(sig.Text)
	switch {
	case sig.Status == 429:
		return newDiagnosis(PageStateRateLimited, 0.95, "HTTP status 429")
	case sig.Status == 404:
		return newDiagnosis(PageStateNotFound, 0.95, "HTTP status 404")
	case sig.Status >= 500:
		return newDiagnosis(PageStateServerError, 0.9, fmt.Sprintf("HTTP status %d", sig.Status))
	case sig.OTPInput:
		return newDiagnosis(PageStateMFARequired, 0.85, "one-time-code input")
	case sig.PasswordInput:
		return newDiagnosis(PageStateLoginRequired, 0.85, "password input")
	case sig.LoginForm && sig.EmailInput:
		return newDiagnosis(PageStateLoginRequired, 0.75, "login form with email input")
	case sig.ConsentBanner:
		return newDiagnosis(PageStateConsentRequired, 0.75, "cookie consent banner")
	case sig.Paywall:
		return newDiagnosis(PageStatePaywall, 0.7, "paywall markers")
	case len(sig.FormErrors) > 0:
		return newDiagnosis(PageStateFormErrors, 0.75,
			fmt.Sprintf("%d form error(s): %s", len(sig.FormErrors), sig.FormErrors[0]))
	case sig.SuccessMarker:
		return newDiagnosis(PageStateSuccess, 0.7, "success marker")
	case sig.BodyLen < 80 && sig.Interactive == 0 && (sig.Title != "" || sig.URL != ""):
		return newDiagnosis(PageStateEmpty, 0.6, "no meaningful content or interactive elements")
	case sig.BodyLen == 0 && sig.Title == "" && sig.URL == "":
		return newDiagnosis(PageStateUnknown, 0, "no readable page signals")
	case sig.BodyLen > 0 || text != "":
		return newDiagnosis(PageStateOK, 0.5, "page has content and no blocking markers")
	default:
		return newDiagnosis(PageStateUnknown, 0.2, "no recognizable page state")
	}
}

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
