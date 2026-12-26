package kite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bizbox-asia/kite/internal/cdp"
	"github.com/bizbox-asia/kite/internal/launcher"
	"github.com/bizbox-asia/kite/internal/proxyfwd"
)

// Browser owns one DevTools connection and the pages attached to it.
type Browser struct {
	conn     *cdp.Conn
	proc     *launcher.Browser
	proxyFwd *proxyfwd.Forwarder
	// managed is true when this process started the browser.
	managed bool

	mu             sync.Mutex
	pages          map[string]*Page
	sessionTargets map[string]string
	childSessions  map[string]string
	childTargets   map[string]string
	ownedTargets   map[string]bool
	attachInflight map[string]*attachCall
	discoverOnce   sync.Once

	log          *EventLog
	routes       []routeRule
	routesSnap   atomic.Pointer[[]routeRule]
	routeMu      sync.RWMutex
	fetchEnabled bool
	urlPolicy    func(string) error

	policyMu   sync.Mutex
	policyErrs map[string]error

	events         chan cdp.Event
	priorityEvents chan cdp.Event
	droppedEvents  atomic.Uint64
	stopEvents     chan struct{}
	lifeCtx        context.Context
	lifeCancel     context.CancelFunc
	eventLoopWG    sync.WaitGroup
	workerWG       sync.WaitGroup
	routeJobs      chan routeJob
	closeOnce      sync.Once
	closeErr       error

	userAgent           string
	uaMu                sync.Mutex
	uaCached            bool
	defaultUA           string
	viewportW           int
	viewportH           int
	dpr                 float64
	hardwareConcurrency int
	geolocation         *Geolocation
	profilePermissions  []string
	runtimeEvents       bool
	humanInput          bool
	timezone            string
	locale              string
	acceptLanguage      string
	extraHeaders        map[string]string
	uploadRoots         []string
	navigateSettle      bool
	maxBodyBytes        int
	bodyCaptureDropped  atomic.Uint64
	bypass              atomic.Pointer[autoBypassSettings]

	dialog atomic.Pointer[DialogPolicy]

	traceMu       sync.Mutex
	traceChunks   []json.RawMessage
	traceState    string
	traceBytes    int
	traceOverflow bool
	traceDone     chan struct{}

	downloadsMu   sync.Mutex
	downloads     map[string]*DownloadEntry
	downloadOrder []string
	downloadDir   string
	downloadSeq   int64

	notifyMu  sync.Mutex
	netNotify chan struct{}
	dlNotify  chan struct{}

	fileChooserMu sync.Mutex
	fileChoosers  map[string]chan fileChooserEvent
	bodySem       chan struct{}
	routeDelaySem chan struct{}
}

// DialogPolicy controls how JavaScript dialogs are answered.
type DialogPolicy struct {
	Accept     bool
	PromptText string
	DialogType string
	OneShot    bool
}

// DialogEvent records one JavaScript dialog observed on a page.
type DialogEvent struct {
	Seq           int64   `json:"seq,omitempty"`
	Type          string  `json:"type"`
	Message       string  `json:"message"`
	URL           string  `json:"url,omitempty"`
	DefaultPrompt string  `json:"defaultPrompt,omitempty"`
	Action        string  `json:"action"`
	TargetID      string  `json:"targetId,omitempty"`
	SessionID     string  `json:"sessionId,omitempty"`
	Timestamp     float64 `json:"timestamp"`
}

// Launch starts a browser and connects to it.
func Launch(ctx context.Context, opts ...Option) (*Browser, error) {
	cfg := config{navigateSettle: true}
	for _, o := range opts {
		o(&cfg)
	}
	profile, err := resolveProfileForLaunch(&cfg)
	if err != nil {
		return nil, err
	}
	proxyArg := cfg.proxy
	var fwd *proxyfwd.Forwarder
	if proxyfwd.NeedsForwarder(cfg.proxy) || len(cfg.proxyRules) > 0 || len(cfg.proxyBypass) > 0 {
		fwd, err = proxyfwd.Start(proxyfwd.Config{
			Upstream: cfg.proxy,
			Rules:    cfg.proxyRules,
			Bypass:   cfg.proxyBypass,
		})
		if err != nil {
			return nil, err
		}
		proxyArg = fwd.ListenAddr()
	}
	windowSize := ""
	if profile != nil {
		if w, hgt, ok := parseWindowSize(profile.WindowSize); ok {
			windowSize = fmt.Sprintf("%d,%d", w, hgt)
		}
	}
	proc, err := launcher.Launch(ctx, launcher.Options{
		BinPath:         cfg.binPath,
		UserDataDir:     cfg.userDataDir,
		Headless:        cfg.headless,
		NoSandbox:       cfg.noSandbox,
		Proxy:           proxyArg,
		ExtraArgs:       cfg.extraArgs,
		AllowUnsafeArgs: cfg.allowUnsafeArgs,
		KeepProfile:     cfg.keepProfile,
		WindowSize:      windowSize,
		Pipe:            cfg.pipe,
		Locale:          cfg.locale,
	})
	if err != nil {
		if fwd != nil {
			_ = fwd.Close()
		}
		return nil, err
	}
	var b *Browser
	if proc.Pipe != nil {
		b = newBrowser(cdp.NewPipe(proc.Pipe))
		var version struct {
			Browser string `json:"browser"`
		}
		if err := b.conn.Call(ctx, "", "Browser.getVersion", nil, &version); err != nil {
			_ = proc.Close()
			if fwd != nil {
				_ = fwd.Close()
			}
			return nil, fmt.Errorf("pipe handshake: %w", err)
		}
	} else {
		b, err = Connect(ctx, proc.WSURL)
		if err != nil {
			_ = proc.Close()
			if fwd != nil {
				_ = fwd.Close()
			}
			return nil, err
		}
	}
	b.proc = proc
	b.proxyFwd = fwd
	b.managed = true
	b.userAgent = cfg.userAgent
	b.viewportW = cfg.viewportW
	b.viewportH = cfg.viewportH
	if profile != nil {
		b.dpr = profile.DPR
		b.hardwareConcurrency = profile.HardwareConcurrency
		b.geolocation = profile.Geolocation
		perms := make([]string, 0, len(profile.Permissions)+1)
		for _, perm := range profile.Permissions {
			if perm = strings.TrimSpace(perm); perm != "" {
				perms = append(perms, perm)
			}
		}
		if profile.Geolocation != nil && !hasString(perms, "geolocation") {
			perms = append(perms, "geolocation")
		}
		b.profilePermissions = perms
	}
	b.runtimeEvents = cfg.runtimeEvents
	b.humanInput = cfg.humanInput
	b.timezone = cfg.timezone
	b.locale = cfg.locale
	b.acceptLanguage = cfg.acceptLanguage
	var profHeaders map[string]string
	if profile != nil {
		profHeaders = profile.Headers
	}
	if len(profHeaders) > 0 || len(cfg.extraHeaders) > 0 {
		b.extraHeaders = make(map[string]string, len(profHeaders)+len(cfg.extraHeaders))
		for k, v := range profHeaders {
			b.extraHeaders[k] = v
		}
		for k, v := range cfg.extraHeaders {
			b.extraHeaders[k] = v
		}
	}
	b.uploadRoots = append([]string(nil), cfg.uploadRoots...)
	b.navigateSettle = cfg.navigateSettle
	b.maxBodyBytes = cfg.maxBodyBytes
	b.urlPolicy = cfg.urlPolicy
	b.ConfigureAutoBypass(AutoBypassConfig{
		Enabled:     cfg.autoBypass,
		Strategies:  append([]BypassStrategy(nil), cfg.bypassStrategies...),
		Timeout:     cfg.bypassTimeout,
		MaxAttempts: cfg.bypassMaxAttempts,
		Audit:       cfg.bypassAudit,
	})
	if profile != nil && cfg.userDataDir != "" {
		updated := *profile
		updated.LastUsed = time.Now().UTC().Format(time.RFC3339Nano)
		if err := WriteProfileIdentity(cfg.userDataDir, updated); err != nil {
			_ = b.Close()
			return nil, err
		}
	}
	if cfg.verifyExitIP && profile == nil {
		_ = b.Close()
		return nil, errors.New("verify exit IP requires a profile with expectedExitIP (use WithUserDataDir)")
	}
	if profile != nil {
		if err := b.runProfileOptIns(ctx, *profile, cfg); err != nil {
			_ = b.Close()
			return nil, err
		}
	}
	return b, nil
}

const defaultExitIPEndpoint = "https://api.ipify.org"

// runProfileOptIns executes the opt-in warmup and exit-IP verification steps
// configured on Launch. Pages opened here are closed before returning.
func (b *Browser) runProfileOptIns(ctx context.Context, profile ProfileIdentity, cfg config) error {
	if !cfg.verifyExitIP && !cfg.runWarmup {
		return nil
	}
	var page *Page
	getPage := func() (*Page, error) {
		if page != nil {
			return page, nil
		}
		p, err := b.NewPage(ctx, "", false)
		if err != nil {
			return nil, err
		}
		page = p
		return page, nil
	}
	defer func() {
		if page != nil {
			_ = page.Close(ctx)
		}
	}()

	if cfg.runWarmup {
		for _, raw := range profile.Warmup {
			target := strings.TrimSpace(raw)
			if target == "" {
				continue
			}
			p, err := getPage()
			if err != nil {
				return fmt.Errorf("profile warmup: %w", err)
			}
			if err := p.Navigate(ctx, target); err != nil {
				return fmt.Errorf("profile warmup %s: %w", target, err)
			}
		}
	}
	if cfg.verifyExitIP {
		want := strings.TrimSpace(profile.ExpectedExitIP)
		if want == "" {
			return errors.New("verify exit IP: profile has no expectedExitIP")
		}
		endpoint := cfg.exitIPEndpoint
		if endpoint == "" {
			endpoint = defaultExitIPEndpoint
		}
		p, err := getPage()
		if err != nil {
			return fmt.Errorf("verify exit IP: %w", err)
		}
		if err := p.Navigate(ctx, endpoint); err != nil {
			return fmt.Errorf("verify exit IP: %w", err)
		}
		v, err := p.Eval(ctx, "document.body ? document.body.innerText.trim() : ''")
		if err != nil {
			return fmt.Errorf("verify exit IP: %w", err)
		}
		got := strings.TrimSpace(v.String())
		if got != want {
			return fmt.Errorf("verify exit IP: got %q, want %q", got, want)
		}
	}
	return nil
}

// Connect attaches to an already running browser.
func Connect(ctx context.Context, wsURL string) (*Browser, error) {
	conn, err := cdp.Dial(ctx, wsURL)
	if err != nil {
		return nil, err
	}
	return newBrowser(conn), nil
}

func newBrowser(conn *cdp.Conn) *Browser {
	b := &Browser{
		conn:           conn,
		pages:          map[string]*Page{},
		sessionTargets: map[string]string{},
		ownedTargets:   map[string]bool{},
		events:         make(chan cdp.Event, 256),
		priorityEvents: make(chan cdp.Event, 256),
		fileChoosers:   make(map[string]chan fileChooserEvent),
		bodySem:        make(chan struct{}, 4),
		routeDelaySem:  make(chan struct{}, 64),
		routeJobs:      make(chan routeJob, 128),
		stopEvents:     make(chan struct{}),
		netNotify:      make(chan struct{}, 1),
		dlNotify:       make(chan struct{}, 1),
		log:            NewEventLog(),
		navigateSettle: true,
	}
	b.dialog.Store(&DialogPolicy{Accept: false})
	b.lifeCtx, b.lifeCancel = context.WithCancel(context.Background())
	if conn != nil {
		conn.OnEvent(b.dispatchEvent)
	}
	b.eventLoopWG.Add(1)
	go func() {
		defer b.eventLoopWG.Done()
		b.eventLoop()
	}()
	for i := 0; i < 4; i++ {
		b.workerWG.Add(1)
		go func() {
			defer b.workerWG.Done()
			b.routeWorker()
		}()
	}
	return b
}

// netNotifyCh returns the channel signaled whenever the captured network log
// changes, so waiters wake immediately instead of polling.
func (b *Browser) netNotifyCh() chan struct{} {
	b.notifyMu.Lock()
	defer b.notifyMu.Unlock()
	if b.netNotify == nil {
		b.netNotify = make(chan struct{}, 1)
	}
	return b.netNotify
}

// signalNetNotify wakes any waiter blocked on netNotifyCh.
func (b *Browser) signalNetNotify() {
	if b == nil {
		return
	}
	b.notifyMu.Lock()
	ch := b.netNotify
	b.notifyMu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

// dlNotifyCh returns the channel signaled whenever download state changes.
func (b *Browser) dlNotifyCh() chan struct{} {
	b.notifyMu.Lock()
	defer b.notifyMu.Unlock()
	if b.dlNotify == nil {
		b.dlNotify = make(chan struct{}, 1)
	}
	return b.dlNotify
}

// signalDownloadNotify wakes any waiter blocked on dlNotifyCh.
func (b *Browser) signalDownloadNotify() {
	if b == nil {
		return
	}
	b.notifyMu.Lock()
	ch := b.dlNotify
	b.notifyMu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

// DroppedEvents returns the number of non-critical CDP events dropped due to
// eventLoop backpressure.
func (b *Browser) DroppedEvents() uint64 {
	return b.droppedEvents.Load()
}

func isCriticalCDPEvent(method string) bool {
	switch method {
	case "Fetch.requestPaused",
		"Page.javascriptDialogOpening",
		"Target.attachedToTarget",
		"Target.targetDestroyed",
		"Target.detachedFromTarget",
		"Inspector.targetCrashed",
		"Page.fileChooserOpened":
		return true
	default:
		return false
	}
}

// dropStealthProbeConsole filters the synthetic console.debug emitted by
// Page.CheckStealth while a probe is in flight so it never reaches EventLog.
// dispatchEvent runs on the CDP read loop before the evaluate response wakes
// CheckStealth, so the page's probe counter is still set here.
func (b *Browser) dropStealthProbeConsole(e cdp.Event) bool {
	if e.Method != "Runtime.consoleAPICalled" {
		return false
	}
	p := b.pageForSession(e.SessionID)
	if p == nil || p.stealthProbe.Load() <= 0 {
		return false
	}
	entry := parseConsole(e.Params)
	return entry.Text == "Error: kite_stealth_probe" || entry.Text == "kite_stealth_probe"
}

func (b *Browser) dispatchEvent(e cdp.Event) {
	switch e.Method {
	case "Tracing.dataCollected":
		b.collectTrace(e.Params)
		return
	case "Tracing.tracingComplete":
		b.finishTrace()
		return
	case "Page.screencastFrame":
		b.collectScreencastFrame(e.SessionID, e.Params)
		return
	case "HeapProfiler.addHeapSnapshotChunk":
		b.collectHeapChunk(e.SessionID, e.Params)
		return
	case "HeapProfiler.reportHeapSnapshotProgress":
		b.heapSnapshotProgress(e.SessionID, e.Params)
		return
	}
	if b.dropStealthProbeConsole(e) {
		return
	}
	if isCriticalCDPEvent(e.Method) {
		// Never drop critical lifecycle/dialog/fetch/file-chooser events.
		select {
		case b.priorityEvents <- e:
		case <-b.stopEvents:
		}
		return
	}
	select {
	case b.events <- e:
	default:
		b.droppedEvents.Add(1)
	}
}

// Page opens a new tab and optionally navigates it.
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
func (b *Browser) Managed() bool { return b.managed }

// SetUploadRoots replaces the roots accepted by SetFiles and Drop. Empty
// restores the default <cwd>/uploads root.
func (b *Browser) SetUploadRoots(roots ...string) {
	b.mu.Lock()
	b.uploadRoots = append([]string(nil), roots...)
	b.mu.Unlock()
}

// PageForSession opens a new tab owned by ownerSession and optionally navigates it.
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

// lifeContext returns the browser lifetime context, canceled by Close. It
// falls back to Background for Browsers constructed directly in tests.
func (b *Browser) lifeContext() context.Context {
	if b.lifeCtx != nil {
		return b.lifeCtx
	}
	return context.Background()
}

// Close closes the browser (only when this process started it), cancels
// in-flight workers, waits for eventLoop and workers to drain, and returns any
// joined errors.
func (b *Browser) Close() error {
	b.closeOnce.Do(func() {
		close(b.stopEvents)
		var errs []error
		if b.managed {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			if err := b.conn.Call(ctx, "", "Browser.close", nil, nil); err != nil {
				errs = append(errs, err)
			}
			cancel()
		}
		if b.lifeCancel != nil {
			b.lifeCancel()
		}
		if err := b.conn.Close(); err != nil {
			errs = append(errs, err)
		}
		done := make(chan struct{})
		go func() {
			// Wait for eventLoop first so no new workerWG.Add can race with
			// the workerWG.Wait below.
			b.eventLoopWG.Wait()
			b.workerWG.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		if b.proc != nil {
			if err := b.proc.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		if b.proxyFwd != nil {
			if err := b.proxyFwd.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		b.closeErr = errors.Join(errs...)
	})
	return b.closeErr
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
	if b.timezone != "" {
		cmds = append(cmds, attachCmd{method: "Emulation.setTimezoneOverride", params: struct {
			TimezoneID string `json:"timezoneId"`
		}{TimezoneID: b.timezone}})
	}
	if b.locale != "" {
		cmds = append(cmds, attachCmd{method: "Emulation.setLocaleOverride", params: struct {
			Locale string `json:"locale"`
		}{Locale: b.locale}})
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
	acceptLang := b.acceptLanguage
	if acceptLang == "" && b.locale != "" {
		acceptLang = acceptLanguageForLocale(b.locale)
	}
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
	}
	if b.timezone != "" {
		cmds = append(cmds, childCmd{method: "Emulation.setTimezoneOverride", params: map[string]any{"timezoneId": b.timezone}})
	}
	if b.locale != "" {
		cmds = append(cmds, childCmd{method: "Emulation.setLocaleOverride", params: map[string]any{"locale": b.locale}})
	}
	ua := b.effectiveUserAgent(ctx)
	acceptLang := b.acceptLanguage
	if acceptLang == "" && b.locale != "" {
		acceptLang = acceptLanguageForLocale(b.locale)
	}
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

func (b *Browser) eventLoop() {
	for {
		var e cdp.Event
		select {
		case <-b.stopEvents:
			return
		case e = <-b.priorityEvents:
		default:
			select {
			case <-b.stopEvents:
				return
			case e = <-b.priorityEvents:
			case e = <-b.events:
			}
		}
		switch e.Method {
		case "Target.targetCreated":
			var created struct {
				TargetInfo struct {
					TargetID string `json:"targetId"`
					Type     string `json:"type"`
					OpenerID string `json:"openerId"`
				} `json:"targetInfo"`
			}
			if json.Unmarshal(e.Params, &created) == nil && created.TargetInfo.Type == "page" &&
				created.TargetInfo.TargetID != "" && created.TargetInfo.OpenerID != "" &&
				b.IsOwned(created.TargetInfo.OpenerID) {
				b.workerWG.Add(1)
				go func(targetID string) {
					defer b.workerWG.Done()
					b.adoptPopupTarget(targetID)
				}(created.TargetInfo.TargetID)
			}
		case "Target.attachedToTarget":
			var att struct {
				SessionID          string `json:"sessionId"`
				WaitingForDebugger bool   `json:"waitingForDebugger"`
				TargetInfo         struct {
					TargetID string `json:"targetId"`
					Type     string `json:"type"`
				} `json:"targetInfo"`
			}
			if json.Unmarshal(e.Params, &att) == nil {
				b.recordChildSession(e.SessionID, att.SessionID, att.TargetInfo.TargetID)
				b.workerWG.Add(1)
				go func(childSessionID, targetType string, waiting bool) {
					defer b.workerWG.Done()
					b.initializeChildSession(childSessionID, targetType, waiting)
				}(att.SessionID, att.TargetInfo.Type, att.WaitingForDebugger)
			}
		case "Page.javascriptDialogOpening":
			var d struct {
				Type string `json:"type"`
			}
			_ = json.Unmarshal(e.Params, &d)
			pol := b.resolveDialogPolicy(d.Type)
			b.recordDialogEvent(e.SessionID, b.targetForSession(e.SessionID), e.Params, pol)
			b.workerWG.Add(1)
			go func(sessID string, policy DialogPolicy) {
				defer b.workerWG.Done()
				ctx, cancel := context.WithTimeout(b.lifeContext(), 5*time.Second)
				defer cancel()
				params := map[string]any{"accept": policy.Accept}
				if policy.PromptText != "" {
					params["promptText"] = policy.PromptText
				}
				_ = b.conn.Call(ctx, sessID, "Page.handleJavaScriptDialog", params, nil)
			}(e.SessionID, pol)
		case "Runtime.consoleAPICalled":
			entry := parseConsole(e.Params)
			entry.SessionID = e.SessionID
			entry.TargetID = b.targetForSession(e.SessionID)
			b.log.AddConsole(entry)
		case "Runtime.exceptionThrown":
			pe := parseExceptionThrown(e.Params)
			pe.SessionID = e.SessionID
			pe.TargetID = b.targetForSession(e.SessionID)
			b.log.AddError(pe)
		case "Log.entryAdded":
			pe := parseLogEntryAdded(e.Params)
			pe.SessionID = e.SessionID
			pe.TargetID = b.targetForSession(e.SessionID)
			b.log.AddError(pe)
		case "Network.requestWillBeSent":
			req := parseRequestWillBeSent(e.Params)
			req.SessionID = e.SessionID
			req.TargetID = b.targetForSession(e.SessionID)
			b.log.UpsertRequest(req)
			b.log.TrackRequestSession(req.ID, e.SessionID)
			b.signalNetNotify()
		case "Network.responseReceived":
			resp := parseResponseReceived(e.Params)
			resp.SessionID = e.SessionID
			resp.TargetID = b.targetForSession(e.SessionID)
			b.log.UpsertRequest(resp)
			b.signalNetNotify()
		case "Network.loadingFailed":
			failed := parseLoadingFailed(e.Params)
			failed.SessionID = e.SessionID
			failed.TargetID = b.targetForSession(e.SessionID)
			b.log.UpsertRequest(failed)
			b.log.FinishRequest(failed.ID)
			b.signalNetNotify()
		case "Network.loadingFinished":
			var done struct {
				RequestID         string  `json:"requestId"`
				Timestamp         float64 `json:"timestamp"`
				EncodedDataLength float64 `json:"encodedDataLength"`
			}
			if err := json.Unmarshal(e.Params, &done); err == nil {
				b.log.UpsertRequest(NetworkEntry{
					ID:                done.RequestID,
					FinishedAt:        done.Timestamp,
					EncodedDataLength: done.EncodedDataLength,
				})
				b.log.FinishRequest(done.RequestID)
				b.signalNetNotify()
				if b.maxBodyBytes > 0 {
					if entry, ok := b.log.NetworkByID(done.RequestID); ok && entry.Body == "" {
						if isTextLikeMIME(entry.MimeType) {
							b.captureBodyAsync(e.SessionID, done.RequestID)
						} else {
							b.log.UpsertRequest(NetworkEntry{
								ID:                done.RequestID,
								BodyCaptureStatus: "skipped_mime",
							})
						}
					}
				}
			}
		case "Fetch.requestPaused":
			b.handleRequestPaused(e.SessionID, e.Params)
		case "Target.detachedFromTarget":
			var d struct {
				SessionID string `json:"sessionId"`
				TargetID  string `json:"targetId"`
			}
			if json.Unmarshal(e.Params, &d) == nil {
				b.mu.Lock()
				_, isChild := b.childSessions[d.SessionID]
				if isChild {
					delete(b.childSessions, d.SessionID)
					delete(b.childTargets, d.SessionID)
				}
				b.mu.Unlock()
				if isChild {
					continue
				}
				tid := d.TargetID
				if tid == "" && d.SessionID != "" {
					tid = b.targetForSession(d.SessionID)
				}
				b.pruneTarget(tid, d.SessionID)
			}
		case "Target.targetDestroyed":
			var d struct {
				TargetID string `json:"targetId"`
			}
			if json.Unmarshal(e.Params, &d) == nil && d.TargetID != "" {
				b.pruneTarget(d.TargetID, "")
			}
		case "Browser.downloadWillBegin":
			b.recordDownloadBegin(e.SessionID, e.Params)
		case "Browser.downloadProgress":
			b.recordDownloadProgress(e.Params)
		case "Page.fileChooserOpened":
			var fc fileChooserEvent
			if json.Unmarshal(e.Params, &fc) == nil {
				fc.SessionID = e.SessionID
				select {
				case b.fileChooserChan(e.SessionID) <- fc:
				default:
				}
			}
		case "Network.webSocketCreated":
			b.log.RecordWSCreated(e.SessionID, b.targetForSession(e.SessionID), e.Params)
		case "Network.webSocketFrameSent":
			b.log.RecordWSFrame(e.SessionID, b.targetForSession(e.SessionID), "sent", e.Params)
		case "Network.webSocketFrameReceived":
			b.log.RecordWSFrame(e.SessionID, b.targetForSession(e.SessionID), "received", e.Params)
		case "Page.frameNavigated":
			var fr struct {
				Frame struct {
					ID       string `json:"id"`
					ParentID string `json:"parentId"`
					URL      string `json:"url"`
				} `json:"frame"`
			}
			if json.Unmarshal(e.Params, &fr) == nil {
				p := b.pageForSession(e.SessionID)
				isChild := false
				if p == nil {
					b.mu.Lock()
					if parentTarget := b.childSessions[e.SessionID]; parentTarget != "" {
						p = b.pages[parentTarget]
						isChild = true
					}
					b.mu.Unlock()
				}
				if p != nil {
					if !isChild && fr.Frame.ParentID == "" {
						p.setMainFrameURL(fr.Frame.URL)
						p.invalidateFrameWorlds("")
					} else {
						p.invalidateFrameWorlds(fr.Frame.ID)
					}
				}
			}
		case "Page.loadEventFired":
			if p := b.pageForSession(e.SessionID); p != nil && p.hasStorageSeeds() {
				p.seedMu.Lock()
				rawURL := p.mainFrameURL
				p.seedMu.Unlock()
				p.flushStorageSeeds(rawURL)
			}
		}
	}
}

// Console returns the captured console entries.
func (b *Browser) Console() []ConsoleEntry { return b.log.Console() }

// Errors returns the captured uncaught exceptions and browser log entries.
func (b *Browser) Errors() []PageError { return b.log.Errors() }

// PageErrors is an alias for Errors.
func (b *Browser) PageErrors() []PageError { return b.log.Errors() }

// RuntimeEventsEnabled reports whether Runtime and Log domains were enabled.
func (b *Browser) RuntimeEventsEnabled() bool { return b.runtimeEvents }

// BrowserStatus summarizes liveness and active state of a Browser.
type BrowserStatus struct {
	Alive         bool   `json:"alive"`
	Managed       bool   `json:"managed"`
	Pages         int    `json:"pages"`
	Inflight      int    `json:"inflight"`
	RuntimeEvents bool   `json:"runtime_events"`
	DisconnectErr string `json:"disconnect_error,omitempty"`
}

// Done returns a channel closed when the underlying CDP connection drops.
func (b *Browser) Done() <-chan struct{} { return b.conn.Done() }

// DisconnectErr returns the transport disconnect error, or nil if still alive.
func (b *Browser) DisconnectErr() error {
	select {
	case <-b.conn.Done():
		return b.conn.Err()
	default:
		return nil
	}
}

// Alive reports whether the underlying CDP connection is still open.
func (b *Browser) Alive() bool {
	select {
	case <-b.conn.Done():
		return false
	default:
		return true
	}
}

// Status returns a snapshot of the browser's liveness and activity.
func (b *Browser) Status() BrowserStatus {
	b.mu.Lock()
	pageCount := len(b.pages)
	b.mu.Unlock()
	st := BrowserStatus{
		Alive:         b.Alive(),
		Managed:       b.managed,
		Pages:         pageCount,
		Inflight:      b.log.Inflight(),
		RuntimeEvents: b.runtimeEvents,
	}
	if err := b.DisconnectErr(); err != nil {
		st.DisconnectErr = err.Error()
	}
	return st
}

// Network returns the captured network requests in chronological order.
func (b *Browser) Network() []NetworkEntry { return b.log.Network() }

// NetworkSince returns network entries with Seq > seq.
func (b *Browser) NetworkSince(seq int64) []NetworkEntry { return b.log.NetworkSince(seq) }

// ConsoleSince returns console entries with Seq > seq.
func (b *Browser) ConsoleSince(seq int64) []ConsoleEntry { return b.log.ConsoleSince(seq) }

// WebSockets returns captured WebSocket frames.
func (b *Browser) WebSockets() []WebSocketFrame { return b.log.WebSockets() }

// ResetEvents clears captured console, error, network, and WebSocket logs.
func (b *Browser) ResetEvents() { b.log.Reset() }

// TakeConsole atomically returns console messages and errors since sinceSeq and optionally clears them.
func (b *Browser) TakeConsole(sinceSeq int64, clear bool) ([]ConsoleEntry, []PageError, int64) {
	return b.log.TakeConsole(sinceSeq, clear)
}

// TakeNetwork atomically returns network entries and WebSocket frames since sinceSeq and optionally clears requested streams.
func (b *Browser) TakeNetwork(sinceSeq int64, clearHTTP, clearWS bool) ([]NetworkEntry, []WebSocketFrame, int64) {
	return b.log.TakeNetwork(sinceSeq, clearHTTP, clearWS)
}

// NetworkRequest returns one captured request by id.
func (b *Browser) NetworkRequest(id string) (NetworkEntry, bool) { return b.log.NetworkByID(id) }

// NetworkRequestBody fetches the response body of a captured request on
// demand. base64Encoded reports whether the body is binary and base64-encoded.
func (b *Browser) NetworkRequestBody(ctx context.Context, id string) (body string, base64Encoded bool, err error) {
	e, ok := b.log.NetworkByID(id)
	if !ok {
		return "", false, fmt.Errorf("unknown request id %s", id)
	}
	var res struct {
		Body          string `json:"body"`
		Base64Encoded bool   `json:"base64Encoded"`
	}
	if err := b.conn.Call(ctx, e.SessionID, "Network.getResponseBody", map[string]any{"requestId": id}, &res); err != nil {
		return "", false, err
	}
	return res.Body, res.Base64Encoded, nil
}

// Inflight returns the number of network requests currently in flight.
func (b *Browser) Inflight() int { return b.log.Inflight() }

// SetDialogPolicy controls how the next JavaScript dialogs are answered. The
// default is deny (Accept: false).
func (b *Browser) SetDialogPolicy(p DialogPolicy) { b.dialog.Store(&p) }

// DialogPolicy returns the current dialog policy.
func (b *Browser) DialogPolicy() DialogPolicy {
	if p := b.dialog.Load(); p != nil {
		return *p
	}
	return DialogPolicy{Accept: false}
}

func (b *Browser) fileChooserChan(sessionID string) chan fileChooserEvent {
	b.fileChooserMu.Lock()
	defer b.fileChooserMu.Unlock()
	if b.fileChoosers == nil {
		b.fileChoosers = make(map[string]chan fileChooserEvent)
	}
	ch, ok := b.fileChoosers[sessionID]
	if !ok {
		ch = make(chan fileChooserEvent, 16)
		b.fileChoosers[sessionID] = ch
	}
	return ch
}

// MaxBodyBytes returns the configured eager response-body capture cap (0 when
// capture is disabled).
func (b *Browser) MaxBodyBytes() int {
	if b == nil {
		return 0
	}
	return b.maxBodyBytes
}

// BodyCaptureEnabled reports whether eager response-body capture is enabled.
func (b *Browser) BodyCaptureEnabled() bool { return b.MaxBodyBytes() > 0 }

// CaptureBodiesEnabled is an alias for BodyCaptureEnabled.
func (b *Browser) CaptureBodiesEnabled() bool { return b.BodyCaptureEnabled() }

// BodyCaptureDropped returns the number of eager body captures skipped
// because the capture concurrency limit was saturated.
func (b *Browser) BodyCaptureDropped() uint64 {
	if b == nil {
		return 0
	}
	return b.bodyCaptureDropped.Load()
}

// LatestSeq returns the latest unified event sequence number.
func (b *Browser) LatestSeq() int64 {
	if b == nil || b.log == nil {
		return 0
	}
	return b.log.LatestSeq()
}

func (b *Browser) captureBodyAsync(sessionID, requestID string) {
	if b.bodySem == nil {
		b.bodyCaptureDropped.Add(1)
		b.log.UpsertRequest(NetworkEntry{ID: requestID, BodyCaptureStatus: "dropped"})
		return
	}
	select {
	case b.bodySem <- struct{}{}:
	default:
		b.bodyCaptureDropped.Add(1)
		b.log.UpsertRequest(NetworkEntry{ID: requestID, BodyCaptureStatus: "dropped"})
		return
	}
	go func() {
		defer func() { <-b.bodySem }()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var res struct {
			Body          string `json:"body"`
			Base64Encoded bool   `json:"base64Encoded"`
		}
		if err := b.conn.Call(ctx, sessionID, "Network.getResponseBody", map[string]any{"requestId": requestID}, &res); err != nil {
			b.log.UpsertRequest(NetworkEntry{
				ID:                requestID,
				BodyCaptureStatus: "error",
			})
			return
		}
		body := res.Body
		status := "ok"
		truncated := false
		if b.maxBodyBytes > 0 && len(body) > b.maxBodyBytes {
			body = body[:b.maxBodyBytes]
			status = "truncated"
			truncated = true
		}
		b.log.UpsertRequest(NetworkEntry{
			ID:                requestID,
			Body:              body,
			BodyBase64:        res.Base64Encoded,
			BodySize:          len(body),
			BodyTruncated:     truncated,
			BodyCaptureStatus: status,
		})
	}()
}

// ResetAllEvents clears all captured console, error, network, WebSocket, and
// dialog events.
func (b *Browser) ResetAllEvents() {
	if b.log != nil {
		b.log.Reset()
	}
}

func (b *Browser) resolveDialogPolicy(dialogType string) DialogPolicy {
	for {
		stored := b.dialog.Load()
		if stored == nil {
			return DialogPolicy{Accept: false}
		}
		pol := *stored
		if pol.DialogType != "" && !strings.EqualFold(pol.DialogType, dialogType) {
			return DialogPolicy{Accept: false}
		}
		if pol.OneShot {
			if !b.dialog.CompareAndSwap(stored, &DialogPolicy{Accept: false}) {
				continue
			}
		}
		return pol
	}
}

func (b *Browser) recordDialogEvent(sessionID, targetID string, raw json.RawMessage, pol DialogPolicy) {
	var e struct {
		Type          string `json:"type"`
		Message       string `json:"message"`
		URL           string `json:"url"`
		DefaultPrompt string `json:"defaultPrompt"`
	}
	_ = json.Unmarshal(raw, &e)
	action := "dismiss"
	if pol.Accept {
		action = "accept"
	}
	ev := DialogEvent{
		Type:          e.Type,
		Message:       e.Message,
		URL:           e.URL,
		DefaultPrompt: e.DefaultPrompt,
		Action:        action,
		TargetID:      targetID,
		SessionID:     sessionID,
		Timestamp:     float64(time.Now().UnixMilli()) / 1000.0,
	}
	if b.log == nil {
		b.log = NewEventLog()
	}
	b.log.AddDialog(ev)
}

// Dialogs returns captured JavaScript dialog events in chronological order.
func (b *Browser) Dialogs() []DialogEvent {
	if b == nil || b.log == nil {
		return nil
	}
	return b.log.Dialogs()
}

// NavigateSettle reports whether navigations wait for adaptive DOM settle.
func (b *Browser) NavigateSettle() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.navigateSettle
}

// SetNavigateSettle changes whether navigations wait for adaptive DOM settle.
// It is useful for callers that attach with Connect or want to tune behavior
// per browser instance.
func (b *Browser) SetNavigateSettle(v bool) {
	b.mu.Lock()
	b.navigateSettle = v
	b.mu.Unlock()
}
