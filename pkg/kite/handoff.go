package kite

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// HandoffStatus is the terminal state of Page.Handoff.
type HandoffStatus string

const (
	HandoffStatusResumed   HandoffStatus = "resumed"
	HandoffStatusTimeout   HandoffStatus = "timeout"
	HandoffStatusCancelled HandoffStatus = "cancelled"
)

// HandoffResumeOn describes the conditions that must all hold before a human
// handoff resumes.
type HandoffResumeOn struct {
	URLGlob      string `json:"url_glob,omitempty"`
	SelectorGone string `json:"selector_gone,omitempty"`
	Text         string `json:"text,omitempty"`
	JS           string `json:"js,omitempty"`
}

// HandoffOptions tunes Page.Handoff.
type HandoffOptions struct {
	Timeout             time.Duration
	Poll                time.Duration
	ResumeOn            HandoffResumeOn
	AutoDetectChallenge bool
}

// HandoffResult is the structured outcome of Page.Handoff.
type HandoffResult struct {
	Status          HandoffStatus    `json:"status"`
	Matched         bool             `json:"matched"`
	URL             string           `json:"url"`
	ElapsedMs       int64            `json:"elapsed_ms"`
	ChallengeBefore *ChallengeReport `json:"challenge_before"`
}

const handoffCheckScript = `(cfg) => {
  const url = location.href || '';
  const pathname = location.pathname || '';
  const out = { ok: true, url };
  const pat = cfg.urlGlob || '';
  if (pat) {
    if (pat.includes('*')) {
      const re = new RegExp('^' + pat.split('*').map(s => s.replace(/[.+?^${}()|[\]\\]/g, '\\$&')).join('.*') + '$');
      if (!re.test(url) && !re.test(pathname)) out.ok = false;
    } else if (!url.includes(pat) && !pathname.includes(pat)) {
      out.ok = false;
    }
  }
  const gone = cfg.selectorGone || '';
  if (gone) {
    let el = null;
    try { el = document.querySelector(gone); } catch (e) { el = null; }
    if (el) out.ok = false;
  }
  const text = cfg.text || '';
  if (text) {
    const body = (document.body && document.body.innerText) || '';
    if (!body.includes(text)) out.ok = false;
  }
  return out;
}`

func (p *Page) handoffDOMCheck(ctx context.Context, ro HandoffResumeOn) (bool, string, error) {
	v, err := p.evalMainReadOnly(ctx, handoffCheckScript, map[string]any{
		"urlGlob":      ro.URLGlob,
		"selectorGone": ro.SelectorGone,
		"text":         ro.Text,
	})
	if err != nil {
		return false, "", err
	}
	var out struct {
		OK  bool   `json:"ok"`
		URL string `json:"url"`
	}
	if err := v.Unmarshal(&out); err != nil {
		return false, "", err
	}
	return out.OK, out.URL, nil
}

func (p *Page) handoffJSMatched(ctx context.Context, script string) (bool, error) {
	v, err := p.evalMainReadOnly(ctx, script)
	if err != nil {
		return false, err
	}
	var out any
	if err := v.Unmarshal(&out); err != nil {
		return false, nil
	}
	return truthy(out), nil
}

// Handoff pauses until the resume_on conditions hold (and any detected
// challenge clears), a human acts in the visible browser, or the timeout or
// caller cancellation ends the wait. It returns a structured timeout/cancelled
// result rather than a generic error for those terminal states.
func (p *Page) Handoff(ctx context.Context, opts HandoffOptions) (HandoffResult, error) {
	start := time.Now()
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	poll := opts.Poll
	if poll <= 0 {
		poll = 250 * time.Millisecond
	}
	deadline := start.Add(timeout)
	res := HandoffResult{Status: HandoffStatusTimeout}
	var challengeBefore *ChallengeReport
	if opts.AutoDetectChallenge {
		rep, err := p.DetectChallenge(ctx)
		if err != nil {
			return HandoffResult{}, fmt.Errorf("handoff: detect challenge: %w", err)
		}
		challengeBefore = &rep
		res.ChallengeBefore = challengeBefore
		if rep.URL != "" {
			res.URL = rep.URL
		}
	}
	lastURL := res.URL
	finish := func(status HandoffStatus, matched bool) (HandoffResult, error) {
		res.Status = status
		res.Matched = matched
		res.URL = lastURL
		res.ElapsedMs = time.Since(start).Milliseconds()
		return res, nil
	}
	for {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return finish(HandoffStatusTimeout, false)
			}
			return finish(HandoffStatusCancelled, false)
		}
		domOK, url, err := p.handoffDOMCheck(ctx, opts.ResumeOn)
		if err != nil {
			if ctx.Err() != nil {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					return finish(HandoffStatusTimeout, false)
				}
				return finish(HandoffStatusCancelled, false)
			}
			return HandoffResult{}, fmt.Errorf("handoff: check condition: %w", err)
		}
		if url != "" {
			lastURL = url
		}
		matched := domOK
		if matched && opts.ResumeOn.JS != "" {
			jsOK, jsErr := p.handoffJSMatched(ctx, opts.ResumeOn.JS)
			if jsErr != nil {
				if ctx.Err() != nil {
					if errors.Is(ctx.Err(), context.DeadlineExceeded) {
						return finish(HandoffStatusTimeout, false)
					}
					return finish(HandoffStatusCancelled, false)
				}
				matched = false
			} else {
				matched = jsOK
			}
		}
		if matched && challengeBefore != nil && challengeBefore.Detected {
			rep, derr := p.DetectChallenge(ctx)
			if derr != nil || rep.Detected {
				matched = false
			}
		}
		if matched {
			return finish(HandoffStatusResumed, true)
		}
		now := time.Now()
		if !now.Before(deadline) {
			return finish(HandoffStatusTimeout, false)
		}
		waitDur := poll
		if rem := deadline.Sub(now); rem < waitDur {
			waitDur = rem
		}
		timer := time.NewTimer(waitDur)
		select {
		case <-ctx.Done():
			timer.Stop()
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return finish(HandoffStatusTimeout, false)
			}
			return finish(HandoffStatusCancelled, false)
		case <-timer.C:
		}
	}
}
