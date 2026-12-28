package kite

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

func (b *Browser) Page(ctx context.Context, url string) (*Page, error) {
	return b.NewPage(ctx, url, false)
}

// NewPage opens a tab, optionally in a new OS window, and optionally
// navigates it.
func (b *Browser) NewPage(ctx context.Context, url string, newWindow bool) (*Page, error) {
	var created struct {
		TargetID string `json:"targetId"`
	}
	params := map[string]any{"url": "about:blank"}
	if newWindow {
		params["newWindow"] = true
	}
	if err := b.conn.Call(ctx, "", "Target.createTarget", params, &created); err != nil {
		return nil, err
	}
	p, err := b.attach(ctx, created.TargetID)
	if err != nil {
		_ = b.conn.Call(context.Background(), "", "Target.closeTarget", map[string]any{"targetId": created.TargetID}, nil)
		return nil, err
	}
	b.mu.Lock()
	b.ownedTargets[created.TargetID] = true
	b.mu.Unlock()
	if url != "" {
		if err := p.Navigate(ctx, url); err != nil {
			_ = p.Close(context.Background())
			return nil, err
		}
	}
	return p, nil
}

// TargetInfo is metadata about one browser target. Listing targets never
// attaches to them and never injects scripts.
type TargetInfo struct {
	TargetID string `json:"id"`
	Type     string `json:"type"`
	Title    string `json:"title,omitempty"`
	URL      string `json:"url,omitempty"`
	Owned    bool   `json:"owned"`
}

// ListTargets returns metadata for every page target of the browser without
// attaching to any of them. Owned is true only for tabs created by this Kite
// session (or every target in a browser launched by Kite).
func (b *Browser) ListTargets(ctx context.Context) ([]TargetInfo, error) {
	var res struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
			Title    string `json:"title"`
			URL      string `json:"url"`
		} `json:"targetInfos"`
	}
	if err := b.conn.Call(ctx, "", "Target.getTargets", nil, &res); err != nil {
		return nil, err
	}
	b.mu.Lock()
	owned := make(map[string]bool, len(b.ownedTargets))
	for id := range b.ownedTargets {
		owned[id] = true
	}
	managed := b.managed
	b.mu.Unlock()
	out := make([]TargetInfo, 0, len(res.TargetInfos))
	for _, t := range res.TargetInfos {
		if t.Type != "page" {
			continue
		}
		out = append(out, TargetInfo{
			TargetID: t.TargetID,
			Type:     t.Type,
			Title:    t.Title,
			URL:      t.URL,
			Owned:    managed || owned[t.TargetID],
		})
	}
	return out, nil
}

// Pages returns the pages owned by this Kite session. In attach mode it does
// not adopt tabs that existed before Connect, so it returns an empty slice
// until a page is created with NewPage/Page.
func (b *Browser) Pages(ctx context.Context) ([]*Page, error) {
	if _, err := b.ListTargets(ctx); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]*Page, 0, len(b.pages))
	for id, p := range b.pages {
		if b.ownedTargets[id] {
			out = append(out, p)
		}
	}
	return out, nil
}

// IsOwned reports whether targetID was created by this Kite session.
func (b *Browser) IsOwned(targetID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ownedTargets[targetID]
}

// Managed reports whether this process launched the browser (as opposed to
// attaching to an existing one).

func (b *Browser) PageForSession(ctx context.Context, ownerSession, url string) (*Page, error) {
	p, err := b.Page(ctx, url)
	if err != nil {
		return nil, err
	}
	p.ownerSession = ownerSession
	return p, nil
}

// PagesForSession returns all live owned pages belonging to ownerSession.
func (b *Browser) PagesForSession(ownerSession string) []*Page {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []*Page
	for id, p := range b.pages {
		if b.ownedTargets[id] && !p.closed.Load() && p.ownerSession == ownerSession {
			out = append(out, p)
		}
	}
	return out
}

type attachCall struct {
	done chan struct{}
	page *Page
	err  error
}

func (b *Browser) pruneTarget(targetID, sessionID string) {
	var prunedChildren []string
	b.mu.Lock()
	if p, ok := b.pages[targetID]; ok {
		p.setClosed()
		if sessionID == "" {
			sessionID = p.SessionID
		}
		delete(b.pages, targetID)
	}
	if sessionID != "" {
		delete(b.sessionTargets, sessionID)
	}
	for childID, parentTarget := range b.childSessions {
		if parentTarget == targetID || b.childTargets[childID] == targetID {
			delete(b.childSessions, childID)
			delete(b.childTargets, childID)
			prunedChildren = append(prunedChildren, childID)
		}
	}
	delete(b.ownedTargets, targetID)
	b.mu.Unlock()

	if sessionID != "" || len(prunedChildren) > 0 {
		b.fileChooserMu.Lock()
		if sessionID != "" && b.fileChoosers != nil {
			delete(b.fileChoosers, sessionID)
		}
		for _, cid := range prunedChildren {
			if b.fileChoosers != nil {
				delete(b.fileChoosers, cid)
			}
		}
		b.fileChooserMu.Unlock()

		b.policyMu.Lock()
		if sessionID != "" && b.policyErrs != nil {
			delete(b.policyErrs, sessionID)
		}
		for _, cid := range prunedChildren {
			if b.policyErrs != nil {
				delete(b.policyErrs, cid)
			}
		}
		b.policyMu.Unlock()
	}

	if sessionID != "" {
		b.log.ClearSessionInflight(sessionID)
	}
	for _, cid := range prunedChildren {
		b.log.ClearSessionInflight(cid)
	}
}

func (b *Browser) attach(ctx context.Context, targetID string) (*Page, error) {
	b.mu.Lock()
	if p, ok := b.pages[targetID]; ok && !p.closed.Load() {
		b.mu.Unlock()
		return p, nil
	}
	if b.attachInflight == nil {
		b.attachInflight = map[string]*attachCall{}
	}
	if inflight, ok := b.attachInflight[targetID]; ok {
		b.mu.Unlock()
		select {
		case <-inflight.done:
			return inflight.page, inflight.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &attachCall{done: make(chan struct{})}
	b.attachInflight[targetID] = call
	b.mu.Unlock()

	p, err := b.attachOnce(ctx, targetID)
	call.page, call.err = p, err
	close(call.done)
	b.mu.Lock()
	delete(b.attachInflight, targetID)
	b.mu.Unlock()
	return p, err
}

func (b *Browser) attachOnce(ctx context.Context, targetID string) (*Page, error) {

	var attached struct {
		SessionID string `json:"sessionId"`
	}
	params := map[string]any{"targetId": targetID, "flatten": true}
	if err := b.conn.Call(ctx, "", "Target.attachToTarget", params, &attached); err != nil {
		return nil, err
	}
	p := &Page{b: b, TargetID: targetID, SessionID: attached.SessionID}

	type attachCmd struct {
		method string
		params any
	}
	cmds := []attachCmd{
		{method: "Page.enable"},
		{method: "Network.enable"},
		{method: "Accessibility.enable"},
		{method: "Target.setAutoAttach", params: map[string]any{
			"autoAttach":             true,
			"waitForDebuggerOnStart": true,
			"flatten":                true,
		}},
		{method: "Emulation.setFocusEmulationEnabled", params: struct {
			Enabled bool `json:"enabled"`
		}{Enabled: true}},
	}
	if b.runtimeEvents {
		cmds = append(cmds,
			attachCmd{method: "Runtime.enable"},
			attachCmd{method: "Log.enable"},
		)
	} else {
		cmds = append(cmds,
			attachCmd{method: "Page.addScriptToEvaluateOnNewDocument", params: struct {
				Source string `json:"source"`
			}{Source: runtimeFreeCaptureScript}},
		)
	}
	if fpScript := b.fingerprintScript(); fpScript != "" {
		cmds = append(cmds, attachCmd{method: "Page.addScriptToEvaluateOnNewDocument", params: struct {
			Source string `json:"source"`
		}{Source: fpScript}})
	}
	cmds = append(cmds, attachCmd{method: "Page.addScriptToEvaluateOnNewDocument", params: struct {
		Source string `json:"source"`
	}{Source: behaviorRecorderScript}})
	if wsGuard := b.webSocketGuardScript(); wsGuard != "" {
		cmds = append(cmds, attachCmd{method: "Page.addScriptToEvaluateOnNewDocument", params: struct {
			Source string `json:"source"`
		}{Source: wsGuard}})
	}
	if b.timezone != "" {
		cmds = append(cmds, attachCmd{method: "Emulation.setTimezoneOverride", params: struct {
			TimezoneID string `json:"timezoneId"`
		}{TimezoneID: b.timezone}})
	}
	if loc := effectiveLocale(b.locale, b.acceptLanguage); loc != "" {
		cmds = append(cmds, attachCmd{method: "Emulation.setLocaleOverride", params: struct {
			Locale string `json:"locale"`
		}{Locale: loc}})
	}
	if b.hardwareConcurrency > 0 {
		cmds = append(cmds, attachCmd{method: "Emulation.setHardwareConcurrencyOverride", params: map[string]any{
			"hardwareConcurrency": b.hardwareConcurrency,
		}})
	}
	if len(b.profilePermissions) > 0 {
		cmds = append(cmds, attachCmd{method: "Browser.grantPermissions", params: map[string]any{
			"permissions": b.profilePermissions,
		}})
	}
	if b.geolocation != nil {
		acc := b.geolocation.Accuracy
		if acc <= 0 {
			acc = 1
		}
		cmds = append(cmds, attachCmd{method: "Emulation.setGeolocationOverride", params: map[string]any{
			"latitude":  b.geolocation.Latitude,
			"longitude": b.geolocation.Longitude,
			"accuracy":  acc,
		}})
	}
	if b.viewportW > 0 && b.viewportH > 0 {
		dpr := b.dpr
		if dpr <= 0 {
			dpr = 1
		}
		cmds = append(cmds, attachCmd{method: "Emulation.setDeviceMetricsOverride", params: struct {
			Width             int     `json:"width"`
			Height            int     `json:"height"`
			DeviceScaleFactor float64 `json:"deviceScaleFactor"`
			Mobile            bool    `json:"mobile"`
		}{Width: b.viewportW, Height: b.viewportH, DeviceScaleFactor: dpr, Mobile: false}})
	}

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)
	for _, c := range cmds {
		wg.Add(1)
		go func(c attachCmd) {
			defer wg.Done()
			if err := b.conn.Call(ctx, p.SessionID, c.method, c.params, nil); err != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: %w", c.method, err)
				}
				errMu.Unlock()
			}
		}(c)
	}
	wg.Wait()
	cleanupAttach := func() {
		b.mu.Lock()
		delete(b.pages, targetID)
		delete(b.sessionTargets, attached.SessionID)
		b.mu.Unlock()
		detachCtx, detachCancel := context.WithTimeout(context.Background(), time.Second)
		_ = b.conn.Call(detachCtx, "", "Target.detachFromTarget", map[string]any{"sessionId": attached.SessionID}, nil)
		detachCancel()
	}
	if firstErr != nil {
		cleanupAttach()
		return nil, firstErr
	}
	if b.dpr > 0 && !(b.viewportW > 0 && b.viewportH > 0) {
		if err := p.applyCurrentViewportDPR(ctx, b.dpr); err != nil {
			cleanupAttach()
			return nil, err
		}
	}
	if !b.runtimeEvents {
		if _, err := p.Eval(ctx, runtimeFreeCaptureScript); err != nil {
			cleanupAttach()
			return nil, err
		}
	}
	if wsGuard := b.webSocketGuardScript(); wsGuard != "" {
		if _, err := p.Eval(ctx, wsGuard); err != nil {
			cleanupAttach()
			return nil, err
		}
	}
	if fpScript := b.fingerprintScript(); fpScript != "" {
		if _, err := p.Eval(ctx, fpScript); err != nil {
			cleanupAttach()
			return nil, err
		}
	}
	if _, err := p.Eval(ctx, behaviorRecorderScript); err != nil {
		cleanupAttach()
		return nil, err
	}
	acceptLang := cdpAcceptLanguage(b.locale, b.acceptLanguage)
	ua := b.userAgent
	if ua == "" {
		ua = b.cachedDefaultUA(ctx)
	}
	if ua != "" || acceptLang != "" {
		if err := p.setUserAgentOverride(ctx, ua, acceptLang); err != nil {
			cleanupAttach()
			return nil, err
		}
	}
	if len(b.extraHeaders) > 0 {
		if err := p.SetExtraHeaders(ctx, b.extraHeaders); err != nil {
			cleanupAttach()
			return nil, err
		}
	}

	b.mu.Lock()
	b.pages[targetID] = p
	b.sessionTargets[attached.SessionID] = targetID
	b.mu.Unlock()
	if err := b.enableFetchForPage(ctx, p.SessionID); err != nil {
		cleanupAttach()
		return nil, err
	}
	b.ensureTargetDiscovery(ctx)
	return p, nil
}

func (b *Browser) ensureTargetDiscovery(ctx context.Context) {
	b.discoverOnce.Do(func() {
		_ = b.conn.Call(ctx, "", "Target.setDiscoverTargets", map[string]any{"discover": true}, nil)
	})
}

func (b *Browser) adoptPopupTarget(targetID string) {
	if targetID == "" || b == nil || b.conn == nil {
		return
	}
	if b.lifeContext().Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(b.lifeContext(), 10*time.Second)
	defer cancel()
	if _, err := b.attach(ctx, targetID); err != nil {
		return
	}
	b.mu.Lock()
	b.ownedTargets[targetID] = true
	b.mu.Unlock()
}

func (b *Browser) recordChildSession(parentSessionID, childSessionID, fallbackTargetID string) {
	if childSessionID == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.childSessions == nil {
		b.childSessions = map[string]string{}
	}
	if b.childTargets == nil {
		b.childTargets = map[string]string{}
	}
	parentTarget := b.sessionTargets[parentSessionID]
	if parentTarget == "" {
		parentTarget = b.childSessions[parentSessionID]
	}
	if parentTarget == "" {
		parentTarget = fallbackTargetID
	}
	if parentTarget != "" {
		b.childSessions[childSessionID] = parentTarget
	}
	b.childTargets[childSessionID] = fallbackTargetID
}

func userAgentOverrideParams(userAgent, acceptLanguage string) map[string]any {
	params := map[string]any{}
	if userAgent != "" {
		params["userAgent"] = userAgent
		if md := userAgentMetadata(userAgent); md != nil {
			params["userAgentMetadata"] = md
			if plat := platformForUA(userAgent); plat != "" {
				params["platform"] = plat
			}
		}
	}
	if acceptLanguage != "" {
		params["acceptLanguage"] = acceptLanguage
	}
	return params
}

func (b *Browser) effectiveUserAgent(ctx context.Context) string {
	if b.userAgent != "" {
		return b.userAgent
	}
	return b.cachedDefaultUA(ctx)
}

// cachedDefaultUA fetches Browser.getVersion once and caches the headless UA
// with "HeadlessChrome" replaced by "Chrome". A failed call is not cached so a
// later attach can retry.
func (b *Browser) cachedDefaultUA(ctx context.Context) string {
	b.uaMu.Lock()
	defer b.uaMu.Unlock()
	if b.uaCached {
		return b.defaultUA
	}
	var ver struct {
		UserAgent string `json:"userAgent"`
	}
	if err := b.conn.Call(ctx, "", "Browser.getVersion", nil, &ver); err != nil {
		return ""
	}
	b.uaCached = true
	if strings.Contains(ver.UserAgent, "HeadlessChrome") {
		b.defaultUA = strings.ReplaceAll(ver.UserAgent, "HeadlessChrome", "Chrome")
	}
	return b.defaultUA
}

// initializeChildSession enables domains and propagates stealth overrides to a
// target auto-attached by Target.setAutoAttach (worker, OOPIF, popup).
func (b *Browser) initializeChildSession(childSessionID, targetType string, waitingForDebugger bool) {
	if childSessionID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(b.lifeContext(), 5*time.Second)
	defer cancel()

	type childCmd struct {
		method string
		params any
	}
	cmds := []childCmd{
		{method: "Network.enable"},
	}
	if b.runtimeEvents {
		cmds = append(cmds,
			childCmd{method: "Runtime.enable"},
			childCmd{method: "Log.enable"},
		)
	}
	if targetType == "iframe" || targetType == "page" || targetType == "webview" {
		cmds = append(cmds, childCmd{method: "Page.enable"})
		if fpScript := b.fingerprintScript(); fpScript != "" {
			cmds = append(cmds, childCmd{method: "Page.addScriptToEvaluateOnNewDocument", params: struct {
				Source string `json:"source"`
			}{Source: fpScript}})
		}
		cmds = append(cmds, childCmd{method: "Page.addScriptToEvaluateOnNewDocument", params: struct {
			Source string `json:"source"`
		}{Source: behaviorRecorderScript}})
		if wsGuard := b.webSocketGuardScript(); wsGuard != "" {
			cmds = append(cmds, childCmd{method: "Page.addScriptToEvaluateOnNewDocument", params: struct {
				Source string `json:"source"`
			}{Source: wsGuard}})
		}
	}
	if b.timezone != "" {
		cmds = append(cmds, childCmd{method: "Emulation.setTimezoneOverride", params: map[string]any{"timezoneId": b.timezone}})
	}
	if loc := effectiveLocale(b.locale, b.acceptLanguage); loc != "" {
		cmds = append(cmds, childCmd{method: "Emulation.setLocaleOverride", params: map[string]any{"locale": loc}})
	}
	ua := b.effectiveUserAgent(ctx)
	acceptLang := cdpAcceptLanguage(b.locale, b.acceptLanguage)
	if ua != "" || acceptLang != "" {
		cmds = append(cmds, childCmd{
			method: "Network.setUserAgentOverride",
			params: userAgentOverrideParams(ua, acceptLang),
		})
	}
	if len(b.extraHeaders) > 0 {
		headers := make(map[string]string, len(b.extraHeaders))
		for k, v := range b.extraHeaders {
			headers[k] = v
		}
		cmds = append(cmds, childCmd{
			method: "Network.setExtraHTTPHeaders",
			params: map[string]any{"headers": headers},
		})
	}

	var wg sync.WaitGroup
	for _, c := range cmds {
		wg.Add(1)
		go func(c childCmd) {
			defer wg.Done()
			// Some domains are unavailable on workers; best effort so one
			// unsupported override cannot prevent the target from running.
			_ = b.conn.Call(ctx, childSessionID, c.method, c.params, nil)
		}(c)
	}
	wg.Wait()
	_ = b.enableFetchForPage(ctx, childSessionID)
	if waitingForDebugger {
		_ = b.conn.Call(ctx, childSessionID, "Runtime.runIfWaitingForDebugger", nil, nil)
	}
}

// targetForSession resolves the page target id for a CDP session.
func (b *Browser) targetForSession(sessionID string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if tid := b.sessionTargets[sessionID]; tid != "" {
		return tid
	}
	return b.childSessions[sessionID]
}

func (b *Browser) sessionForTarget(targetID string) string {
	if targetID == "" {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for childSess, tid := range b.childTargets {
		if tid == targetID {
			return childSess
		}
	}
	return ""
}

// pageForSession resolves the attached page for a CDP session.
func (b *Browser) pageForSession(sessionID string) *Page {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.pages[b.sessionTargets[sessionID]]
}
