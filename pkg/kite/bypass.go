package kite

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sync"
	"time"
)

// Bypass status values reported in ChallengeReport.BypassStatus.
const (
	// BypassStatusNotAttempted means no bypass was tried (auto-bypass off, or
	// no challenge was detected).
	BypassStatusNotAttempted = "not_attempted"
	// BypassStatusSucceeded means a strategy resolved the challenge and
	// re-detection confirmed it is gone.
	BypassStatusSucceeded = "succeeded"
	// BypassStatusFailed means a strategy ran but errored, timed out, or the
	// challenge was still present after it returned.
	BypassStatusFailed = "failed"
	// BypassStatusUnsupported means auto-bypass was enabled but no registered
	// strategy supports the detected provider.
	BypassStatusUnsupported = "unsupported"
)

// Auto-bypass limits.
const (
	// DefaultBypassTimeout is the strict per-attempt timeout (strategy run plus
	// verification) when no timeout is configured.
	DefaultBypassTimeout = 5 * time.Second
	// DefaultBypassMaxAttempts is the default attempts per challenge.
	DefaultBypassMaxAttempts = 1
	// MaxBypassAttempts is the hard cap on attempts per challenge.
	MaxBypassAttempts = 3
)

// BypassStrategy is a pluggable handler for a detected CAPTCHA/anti-bot
// challenge. Kite only invokes a strategy when auto-bypass was explicitly
// enabled (WithAutoBypass / --auto-bypass) and the strategy reports support
// for the detected provider. Strategies must respect ctx; Kite also enforces a
// hard timeout around each attempt and verifies the result by re-detecting.
type BypassStrategy interface {
	// Name identifies the strategy in ChallengeReport.BypassProvider and in
	// audit log entries.
	Name() string
	// Supports reports whether this strategy handles the detected challenge
	// provider (for example "cloudflare-turnstile", "hcaptcha", "recaptcha",
	// "cloudflare", or "http-403").
	Supports(provider string) bool
	// Bypass attempts to resolve the challenge on page. Returning nil signals
	// the strategy believes the challenge is solved; Kite re-detects the page
	// before marking the attempt as succeeded.
	Bypass(ctx context.Context, page *Page, report ChallengeReport) error
}

// BypassRegistry holds bypass strategies. When several strategies support the
// same provider, the last registered one wins, so callers can override a
// previously registered handler.
type BypassRegistry struct {
	mu         sync.RWMutex
	strategies []BypassStrategy
}

// NewBypassRegistry creates a registry with the given strategies in order.
// Nil strategies are ignored.
func NewBypassRegistry(strategies ...BypassStrategy) *BypassRegistry {
	r := &BypassRegistry{}
	for _, s := range strategies {
		r.Register(s)
	}
	return r
}

// Register appends a strategy to the registry. Nil registrations are ignored.
func (r *BypassRegistry) Register(strategy BypassStrategy) {
	if r == nil || strategy == nil {
		return
	}
	r.mu.Lock()
	r.strategies = append(r.strategies, strategy)
	r.mu.Unlock()
}

// StrategyFor returns the last registered strategy that supports provider, or
// nil when no strategy supports it. Unknown providers must never be bypassed.
func (r *BypassRegistry) StrategyFor(provider string) BypassStrategy {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := len(r.strategies) - 1; i >= 0; i-- {
		s := r.strategies[i]
		if s != nil && s.Supports(provider) {
			return s
		}
	}
	return nil
}

// Strategies returns a copy of the registered strategies in registration order.
func (r *BypassRegistry) Strategies() []BypassStrategy {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]BypassStrategy, len(r.strategies))
	copy(out, r.strategies)
	return out
}

// BypassAuditEvent describes one auto-bypass attempt (or an unsupported-provider
// decision when auto-bypass is enabled). URL and Error are redacted with
// RedactCredentials and never contain raw page content.
type BypassAuditEvent struct {
	Timestamp string `json:"timestamp"`
	Provider  string `json:"provider"`
	Kind      string `json:"kind,omitempty"`
	URL       string `json:"url,omitempty"`
	Strategy  string `json:"strategy,omitempty"`
	Status    string `json:"status"`
	Attempt   int    `json:"attempt,omitempty"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

// AutoBypassConfig configures opt-in automatic challenge handling on a
// Browser.
type AutoBypassConfig struct {
	// Enabled must be true before any strategy runs. False is the default and
	// keeps S19 behavior: detect + human handoff only, with zero clicks,
	// navigation, or solver calls.
	Enabled bool
	// Strategies are consulted in order; the last one that Supports the
	// detected provider is used. When Enabled is true and Strategies is empty,
	// the built-in ClickCheckboxBypass strategy is used.
	Strategies []BypassStrategy
	// Timeout bounds each attempt (strategy execution plus verification).
	// Zero uses DefaultBypassTimeout.
	Timeout time.Duration
	// MaxAttempts bounds attempts per challenge. Zero uses
	// DefaultBypassMaxAttempts; values above MaxBypassAttempts are capped.
	MaxAttempts int
	// Audit is called for every bypass attempt and for unsupported providers
	// when Enabled is true. It is never called when auto-bypass is off.
	Audit func(BypassAuditEvent)
}

type autoBypassSettings struct {
	enabled     bool
	registry    *BypassRegistry
	timeout     time.Duration
	maxAttempts int
	audit       func(BypassAuditEvent)
}

func (c AutoBypassConfig) normalized() *autoBypassSettings {
	strategies := append([]BypassStrategy(nil), c.Strategies...)
	if c.Enabled && len(strategies) == 0 {
		strategies = []BypassStrategy{ClickCheckboxBypass{}}
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultBypassTimeout
	}
	attempts := c.MaxAttempts
	if attempts <= 0 {
		attempts = DefaultBypassMaxAttempts
	}
	if attempts > MaxBypassAttempts {
		attempts = MaxBypassAttempts
	}
	return &autoBypassSettings{
		enabled:     c.Enabled,
		registry:    NewBypassRegistry(strategies...),
		timeout:     timeout,
		maxAttempts: attempts,
		audit:       c.Audit,
	}
}

// ConfigureAutoBypass installs the opt-in auto-bypass configuration on the
// browser. It replaces any previous configuration. With Enabled=false no
// strategy ever runs.
func (b *Browser) ConfigureAutoBypass(cfg AutoBypassConfig) {
	b.bypass.Store(cfg.normalized())
}

// SetBypassAudit replaces only the audit callback, preserving the enabled flag,
// strategies, timeout, and attempt limit.
func (b *Browser) SetBypassAudit(fn func(BypassAuditEvent)) {
	cur := b.bypass.Load()
	var cfg AutoBypassConfig
	if cur != nil {
		cfg = AutoBypassConfig{
			Enabled:     cur.enabled,
			Strategies:  cur.registry.Strategies(),
			Timeout:     cur.timeout,
			MaxAttempts: cur.maxAttempts,
		}
	}
	cfg.Audit = fn
	b.ConfigureAutoBypass(cfg)
}

func (b *Browser) autoBypass() *autoBypassSettings {
	if b == nil {
		return nil
	}
	return b.bypass.Load()
}

// HandleChallenge detects a challenge and, only when auto-bypass was
// explicitly enabled on the Browser, runs a supporting BypassStrategy with a
// strict timeout and bounded attempts.
//
// Without opt-in it behaves exactly like DetectChallenge: no click, no
// navigation, no solver call, HumanHandoffRequired=true and BypassStatus
// "not_attempted". With opt-in, a successful bypass (verified by re-detecting
// the page) sets BypassStatus "succeeded" and HumanHandoffRequired=false. A
// failed, timed-out, or unsupported bypass keeps HumanHandoffRequired=true and
// records the redacted reason in BypassError.
func (p *Page) HandleChallenge(ctx context.Context) (ChallengeReport, error) {
	rep, err := p.DetectChallenge(ctx)
	if err != nil || !rep.Detected {
		return rep, err
	}
	settings := p.b.autoBypass()
	if settings == nil || !settings.enabled {
		return rep, nil
	}

	strategy := settings.registry.StrategyFor(rep.Provider)
	if strategy == nil {
		rep.BypassStatus = BypassStatusUnsupported
		rep.BypassError = RedactCredentials(fmt.Sprintf("no bypass strategy supports provider %q", rep.Provider))
		rep.HumanHandoffRequired = true
		p.emitBypassAudit(settings, BypassAuditEvent{
			Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
			Provider:  rep.Provider,
			Kind:      rep.Kind,
			URL:       RedactCredentials(rep.URL),
			Status:    BypassStatusUnsupported,
			Error:     rep.BypassError,
		})
		return rep, nil
	}

	name := strategy.Name()
	if name == "" {
		name = fmt.Sprintf("%T", strategy)
	}
	rep.BypassProvider = name
	rep.BypassStatus = BypassStatusFailed
	rep.BypassError = ""
	rep.HumanHandoffRequired = true

	totalStart := time.Now()
	var lastErr error
	for attempt := 1; attempt <= settings.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			lastErr = err
			break
		}
		rep.BypassAttempted = true
		rep.BypassAttempts = attempt
		attemptStart := time.Now()
		err := p.runBypassAttempt(ctx, strategy, rep, settings.timeout)
		latency := time.Since(attemptStart).Milliseconds()
		if err == nil {
			rep.BypassStatus = BypassStatusSucceeded
			rep.BypassError = ""
			rep.HumanHandoffRequired = false
			rep.BypassLatencyMs = time.Since(totalStart).Milliseconds()
			p.emitBypassAudit(settings, BypassAuditEvent{
				Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
				Provider:  rep.Provider,
				Kind:      rep.Kind,
				URL:       RedactCredentials(rep.URL),
				Strategy:  name,
				Status:    BypassStatusSucceeded,
				Attempt:   attempt,
				LatencyMs: latency,
			})
			return rep, nil
		}
		lastErr = err
		redacted := RedactCredentials(err.Error())
		rep.BypassError = redacted
		p.emitBypassAudit(settings, BypassAuditEvent{
			Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
			Provider:  rep.Provider,
			Kind:      rep.Kind,
			URL:       RedactCredentials(rep.URL),
			Strategy:  name,
			Status:    BypassStatusFailed,
			Attempt:   attempt,
			LatencyMs: latency,
			Error:     redacted,
		})
	}

	rep.BypassLatencyMs = time.Since(totalStart).Milliseconds()
	rep.BypassStatus = BypassStatusFailed
	rep.HumanHandoffRequired = true
	if lastErr != nil {
		rep.BypassError = RedactCredentials(lastErr.Error())
	}
	return rep, nil
}

// runBypassAttempt runs one strategy attempt under a strict timeout and, when
// the strategy claims success, verifies that the challenge is gone.
func (p *Page) runBypassAttempt(parent context.Context, strategy BypassStrategy, rep ChallengeReport, timeout time.Duration) error {
	attemptCtx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	// Run the strategy in its own goroutine so a strategy that ignores ctx
	// cannot hang the caller past the configured timeout.
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("bypass strategy %q panicked: %v", strategy.Name(), r)
			}
		}()
		done <- strategy.Bypass(attemptCtx, p, rep)
	}()

	select {
	case err := <-done:
		if err != nil {
			return err
		}
	case <-attemptCtx.Done():
		return bypassTimeoutError(timeout, attemptCtx.Err())
	}

	// A nil error is only a claim: confirm the challenge is gone before
	// reporting success.
	for {
		after, err := p.DetectChallenge(attemptCtx)
		if err == nil && !after.Detected {
			return nil
		}
		if err != nil && attemptCtx.Err() == nil {
			return fmt.Errorf("verify challenge after bypass: %w", err)
		}
		select {
		case <-attemptCtx.Done():
			return bypassVerifyTimeoutError(timeout, attemptCtx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func bypassTimeoutError(timeout time.Duration, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || err == nil {
		if err == nil {
			err = context.DeadlineExceeded
		}
		return fmt.Errorf("bypass timed out after %s: %w", timeout, err)
	}
	return fmt.Errorf("bypass canceled: %w", err)
}

func bypassVerifyTimeoutError(timeout time.Duration, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || err == nil {
		if err == nil {
			err = context.DeadlineExceeded
		}
		return fmt.Errorf("bypass timed out after %s with challenge still present: %w", timeout, err)
	}
	return fmt.Errorf("bypass canceled with challenge still present: %w", err)
}

func (p *Page) emitBypassAudit(settings *autoBypassSettings, ev BypassAuditEvent) {
	if settings == nil || settings.audit == nil {
		return
	}
	defer func() { _ = recover() }()
	settings.audit(ev)
}

// ClickCheckboxBypass is the built-in BypassStrategy. It clicks the checkbox
// area of interactive CAPTCHA widgets for cloudflare-turnstile, hcaptcha, and
// recaptcha. It does not support WAF block or access-denied pages (cloudflare,
// http-403, datadome, perimeterx); those remain human handoff unless a caller
// registers a strategy that supports them.
type ClickCheckboxBypass struct{}

// Name implements BypassStrategy.
func (ClickCheckboxBypass) Name() string { return "click-checkbox" }

// Supports implements BypassStrategy.
func (ClickCheckboxBypass) Supports(provider string) bool {
	_, ok := checkboxBypassSelectors[provider]
	return ok
}

var checkboxBypassSelectors = map[string][]string{
	"cloudflare-turnstile": {
		`iframe[src*="challenges.cloudflare.com"]`,
		`.cf-turnstile iframe`,
		`.cf-turnstile`,
	},
	"hcaptcha": {
		`iframe[src*="hcaptcha.com"]`,
		`.h-captcha iframe`,
		`.h-captcha`,
	},
	"recaptcha": {
		`iframe[title*="reCAPTCHA"]`,
		`.g-recaptcha iframe`,
		`iframe[src*="google.com/recaptcha"]`,
		`iframe[src*="recaptcha.net"]`,
		`.g-recaptcha`,
	},
}

// Bypass implements BypassStrategy by clicking the visible checkbox area of
// the widget.
func (c ClickCheckboxBypass) Bypass(ctx context.Context, page *Page, report ChallengeReport) error {
	if page == nil {
		return errors.New("click-checkbox: page is nil")
	}
	selectors, ok := checkboxBypassSelectors[report.Provider]
	if !ok {
		return fmt.Errorf("click-checkbox: unsupported provider %q", report.Provider)
	}
	const locateScript = `(selectors) => {
		for (const sel of selectors) {
			const el = document.querySelector(sel);
			if (!el) continue;
			try { el.scrollIntoView({ block: 'center', inline: 'center' }); } catch (e) {}
			const r = el.getBoundingClientRect();
			if (r.width <= 0 || r.height <= 0) continue;
			return { found: true, x: r.left, y: r.top, width: r.width, height: r.height, selector: sel };
		}
		return { found: false };
	}`
	var rect struct {
		Found    bool    `json:"found"`
		X        float64 `json:"x"`
		Y        float64 `json:"y"`
		Width    float64 `json:"width"`
		Height   float64 `json:"height"`
		Selector string  `json:"selector"`
	}
	// Dynamic widgets may appear or get their final size a moment after
	// navigate completes; poll until visible or the attempt timeout expires.
	for {
		v, err := page.Eval(ctx, locateScript, selectors)
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("click-checkbox: no %s widget found before timeout: %w", report.Provider, ctx.Err())
			}
			return fmt.Errorf("click-checkbox: locate widget: %w", err)
		}
		if err := v.Unmarshal(&rect); err != nil {
			return fmt.Errorf("click-checkbox: decode widget rect: %w", err)
		}
		if rect.Found {
			break
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("click-checkbox: no %s widget found before timeout: %w", report.Provider, ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
	// Click where the CAPTCHA checkbox sits: near the left edge, clamped inside
	// the widget box. Turnstile's checkbox sits slightly above vertical center;
	// clicking the exact center can land just below the checkbox.
	x := rect.X + math.Min(30, rect.Width/2)
	y := rect.Y + rect.Height/2
	if report.Provider == "cloudflare-turnstile" {
		y = rect.Y + math.Min(30, rect.Height/2)
	}
	if err := page.MouseMove(ctx, x, y); err != nil {
		return fmt.Errorf("click-checkbox: move: %w", err)
	}
	if err := page.MouseClick(ctx, x, y); err != nil {
		return fmt.Errorf("click-checkbox: click: %w", err)
	}
	return nil
}

var (
	credentialURLRE   = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/@\s:]+):([^/@\s]+)@`)
	credentialParamRE = regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|token|api[_-]?key|authorization|cookie)=([^&\s"'<>]+)`)
	bearerTokenRE     = regexp.MustCompile(`(?i)\b(bearer)\s+([A-Za-z0-9._~+/=-]{8,})`)
)

// RedactCredentials masks URL userinfo and common secret parameter values
// before text is stored in reports, errors, or audit logs.
func RedactCredentials(s string) string {
	s = credentialURLRE.ReplaceAllString(s, "${1}[redacted]:[redacted]@")
	s = credentialParamRE.ReplaceAllString(s, "${1}=[redacted]")
	s = bearerTokenRE.ReplaceAllString(s, "${1} [redacted]")
	return s
}
