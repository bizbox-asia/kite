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

	log           *EventLog
	routes        []routeRule
	routesSnap    atomic.Pointer[[]routeRule]
	routeMu       sync.RWMutex
	fetchEnabled  bool
	routeSeq      int
	urlPolicy     func(string) error
	wsGuardSource string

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
	humanProfile        string
	timezone            string
	locale              string
	acceptLanguage      string
	fingerprintSeed     string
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

// FingerprintSeed returns the effective deterministic per-session/profile
// fingerprint seed used by injected Canvas/WebGL/Audio/ClientRects noise.
func (b *Browser) FingerprintSeed() string {
	return b.fingerprintSeed
}

// DialogPolicy controls how JavaScript dialogs are answered.

// InstalledBrowserProfile describes an existing Chromium-family profile on this host.
type InstalledBrowserProfile = launcher.InstalledBrowserProfile

// DiscoverInstalledProfiles scans standard browser user-data directories on this host.
func DiscoverInstalledProfiles() ([]InstalledBrowserProfile, error) {
	return launcher.DiscoverInstalledProfiles()
}

// ResolveInstalledProfile finds an installed browser profile by browser name and profile directory or display name.
func ResolveInstalledProfile(browser, profileDir string) (InstalledBrowserProfile, error) {
	return launcher.ResolveInstalledProfile(browser, profileDir)
}

func Launch(ctx context.Context, opts ...Option) (*Browser, error) {
	cfg := config{navigateSettle: true}
	for _, o := range opts {
		o(&cfg)
	}
	if _, err := HumanProfileSpecFor(cfg.humanProfile); err != nil {
		return nil, err
	}
	if cfg.useInstalledProfile {
		prof, err := launcher.ResolveInstalledProfile(cfg.installedBrowser, cfg.profileDir)
		if err != nil {
			return nil, err
		}
		cfg.userDataDir = prof.UserDataDir
		cfg.profileDir = prof.ProfileDir
		if cfg.binPath == "" && prof.BinPath != "" {
			cfg.binPath = prof.BinPath
		}
	}
	var err error
	var profile *ProfileIdentity
	if !cfg.cloneProfile {
		profile, err = resolveProfileForLaunch(&cfg)
		if err != nil {
			return nil, err
		}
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
		ProfileDir:      cfg.profileDir,
		CloneProfile:    cfg.cloneProfile,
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
	b.humanProfile = cfg.humanProfile
	b.timezone = cfg.timezone
	b.locale = cfg.locale
	b.acceptLanguage = cfg.acceptLanguage
	b.fingerprintSeed = resolveFingerprintSeed(cfg.fingerprintSeed, profile)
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
	b.wsGuardSource = buildWebSocketGuardScript(cfg.urlPolicy)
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

func (b *Browser) Managed() bool { return b.managed }

// SetUploadRoots replaces the roots accepted by SetFiles and Drop. Empty
// restores the default <cwd>/uploads root.
func (b *Browser) SetUploadRoots(roots ...string) {
	b.mu.Lock()
	b.uploadRoots = append([]string(nil), roots...)
	b.mu.Unlock()
}

// PageForSession opens a new tab owned by ownerSession and optionally navigates it.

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
