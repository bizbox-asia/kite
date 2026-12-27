package kite

import (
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
