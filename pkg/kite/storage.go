package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Cookie is a browser cookie. The JSON shape matches CDP Network.CookieParam.
type Cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain,omitempty"`
	Path     string  `json:"path,omitempty"`
	URL      string  `json:"url,omitempty"`
	Secure   bool    `json:"secure,omitempty"`
	HTTPOnly bool    `json:"httpOnly,omitempty"`
	SameSite string  `json:"sameSite,omitempty"`
	Expires  float64 `json:"expires,omitempty"`
}

// CookieFilter narrows get_cookies / clear_cookies by domain, URL, or name.
type CookieFilter struct {
	Domain string
	URL    string
	Name   string
}

func (f CookieFilter) isEmpty() bool {
	return f.Domain == "" && f.URL == "" && f.Name == ""
}

func matchCookieFilter(c Cookie, f CookieFilter) bool {
	if f.Name != "" && c.Name != f.Name {
		return false
	}
	if f.Domain != "" && !cookieDomainMatches(c.Domain, f.Domain) {
		return false
	}
	if f.URL != "" {
		u, err := url.Parse(f.URL)
		if err != nil || u.Hostname() == "" {
			return false
		}
		if !cookieDomainMatches(c.Domain, u.Hostname()) {
			return false
		}
		if u.Path != "" && c.Path != "" && !cookiePathMatches(u.Path, c.Path) {
			return false
		}
	}
	return true
}

func cookiePathMatches(reqPath, cookiePath string) bool {
	if reqPath == cookiePath {
		return true
	}
	if !strings.HasPrefix(reqPath, cookiePath) {
		return false
	}
	if strings.HasSuffix(cookiePath, "/") {
		return true
	}
	return len(reqPath) > len(cookiePath) && reqPath[len(cookiePath)] == '/'
}

func cookieDomainMatches(cookieDomain, target string) bool {
	cd := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(cookieDomain), "."))
	td := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(target), "."))
	if cd == "" || td == "" {
		return false
	}
	return cd == td || strings.HasSuffix(cd, "."+td)
}

func validateSetCookies(cookies []Cookie) error {
	for i, c := range cookies {
		if strings.TrimSpace(c.Name) == "" {
			return fmt.Errorf("cookie[%d]: name is required", i)
		}
		if strings.TrimSpace(c.URL) == "" && strings.TrimSpace(c.Domain) == "" {
			return fmt.Errorf("cookie[%d] (%s): url or domain is required", i, c.Name)
		}
	}
	return nil
}

// Cookies lists the cookies visible to the page.
func (p *Page) Cookies(ctx context.Context) ([]Cookie, error) {
	return p.CookiesFiltered(ctx, CookieFilter{})
}

// CookiesFiltered lists cookies matching filter.
func (p *Page) CookiesFiltered(ctx context.Context, filter CookieFilter) ([]Cookie, error) {
	params := map[string]any{}
	if filter.URL != "" {
		params["urls"] = []string{filter.URL}
	}
	var res struct {
		Cookies []Cookie `json:"cookies"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Network.getCookies", params, &res); err != nil {
		return nil, err
	}
	if filter.isEmpty() {
		return res.Cookies, nil
	}
	out := make([]Cookie, 0, len(res.Cookies))
	for _, c := range res.Cookies {
		if matchCookieFilter(c, filter) {
			out = append(out, c)
		}
	}
	return out, nil
}

// SetCookies sets cookies for the current page.
func (p *Page) SetCookies(ctx context.Context, cookies ...Cookie) error {
	if err := validateSetCookies(cookies); err != nil {
		return err
	}
	return p.b.conn.Call(ctx, p.SessionID, "Network.setCookies", map[string]any{"cookies": cookies}, nil)
}

// ClearCookies removes every cookie in the browser.
func (p *Page) ClearCookies(ctx context.Context) error {
	return p.b.conn.Call(ctx, p.SessionID, "Network.clearBrowserCookies", nil, nil)
}

// ClearCookiesFiltered removes cookies matching filter. When filter is empty,
// all browser cookies are cleared.
func (p *Page) ClearCookiesFiltered(ctx context.Context, filter CookieFilter) error {
	if filter.isEmpty() {
		return p.ClearCookies(ctx)
	}
	cks, err := p.CookiesFiltered(ctx, filter)
	if err != nil {
		return err
	}
	for _, c := range cks {
		params := map[string]any{"name": c.Name}
		if c.Domain != "" {
			params["domain"] = c.Domain
		}
		if c.Path != "" {
			params["path"] = c.Path
		}
		if err := p.b.conn.Call(ctx, p.SessionID, "Network.deleteCookies", params, nil); err != nil {
			return err
		}
	}
	return nil
}

// LocalStorage returns all localStorage entries of the current origin.
func (p *Page) LocalStorage(ctx context.Context) (map[string]string, error) {
	return p.storageMap(ctx, "localStorage")
}

// SessionStorage returns all sessionStorage entries of the current origin.
func (p *Page) SessionStorage(ctx context.Context) (map[string]string, error) {
	return p.storageMap(ctx, "sessionStorage")
}

func (p *Page) storageMap(ctx context.Context, store string) (map[string]string, error) {
	v, err := p.Eval(ctx, `(store) => JSON.stringify(Object.fromEntries(Object.entries(window[store])))`, store)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	if s := v.String(); s != "" {
		if err := json.Unmarshal([]byte(s), &out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SetLocalStorage writes one localStorage entry.
func (p *Page) SetLocalStorage(ctx context.Context, key, value string) error {
	_, err := p.Eval(ctx, `(k, v) => localStorage.setItem(k, v)`, key, value)
	return err
}

// ClearLocalStorage removes every localStorage entry of the current origin.
func (p *Page) ClearLocalStorage(ctx context.Context) error {
	_, err := p.Eval(ctx, "() => localStorage.clear()")
	return err
}

// SetSessionStorage writes one sessionStorage entry.
func (p *Page) SetSessionStorage(ctx context.Context, key, value string) error {
	_, err := p.Eval(ctx, `(k, v) => sessionStorage.setItem(k, v)`, key, value)
	return err
}

// ClearSessionStorage removes every sessionStorage entry of the current origin.
func (p *Page) ClearSessionStorage(ctx context.Context) error {
	_, err := p.Eval(ctx, "() => sessionStorage.clear()")
	return err
}

// OriginStorage is the web storage of one origin.
type OriginStorage struct {
	Origin         string            `json:"origin"`
	LocalStorage   map[string]string `json:"localStorage,omitempty"`
	SessionStorage map[string]string `json:"sessionStorage,omitempty"`
}

// StorageState is the persisted cookies + per-origin web storage.
type StorageState struct {
	Version int             `json:"version,omitempty"`
	Cookies []Cookie        `json:"cookies"`
	Origins []OriginStorage `json:"origins"`
	// Legacy single-origin fields, still read from older state files.
	LocalStorage   map[string]string `json:"localStorage,omitempty"`
	SessionStorage map[string]string `json:"sessionStorage,omitempty"`
}

// Origin returns the current page origin.
func (p *Page) Origin(ctx context.Context) (string, error) {
	v, err := p.evalInternal(ctx, "location.origin")
	if err != nil {
		return "", err
	}
	return v.String(), nil
}

// SaveState writes cookies and the web storage of the current origin.
func (p *Page) SaveState(ctx context.Context, path string) error {
	return p.SaveStateFor(ctx, path)
}

// StateFor returns the cookies and web storage of the given origins (empty
// list = current origin) as pretty-printed JSON. Storage of each origin is
// read through the DOMStorage domain, so no navigation is needed.
func (p *Page) StateFor(ctx context.Context, origins ...string) ([]byte, error) {
	cookies, err := p.Cookies(ctx)
	if err != nil {
		return nil, err
	}
	if len(origins) == 0 {
		cur, err := p.Origin(ctx)
		if err != nil {
			return nil, err
		}
		origins = []string{cur}
	}
	state := StorageState{Version: 1, Cookies: cookies}
	for _, origin := range origins {
		if origin == "" {
			continue
		}
		pg, ok := p.b.PageForOrigin(ctx, origin)
		if !ok {
			return nil, fmt.Errorf("save state: no attached page at origin %s", origin)
		}
		st, err := pg.originStorage(ctx, origin)
		if err != nil {
			return nil, err
		}
		state.Origins = append(state.Origins, st)
	}
	return json.MarshalIndent(state, "", "  ")
}

// SaveStateFor writes cookies and the web storage of the given origins (empty
// list = current origin) to path with mode 0600.
func (p *Page) SaveStateFor(ctx context.Context, path string, origins ...string) error {
	b, err := p.StateFor(ctx, origins...)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return writeFileAtomic0600(path, b)
}

// originStorage reads one origin's localStorage and sessionStorage.
func (p *Page) originStorage(ctx context.Context, origin string) (OriginStorage, error) {
	if err := p.b.conn.Call(ctx, p.SessionID, "DOMStorage.enable", nil, nil); err != nil {
		return OriginStorage{}, err
	}
	out := OriginStorage{Origin: origin}
	var err error
	if out.LocalStorage, err = p.readDOMStorage(ctx, origin, true); err != nil {
		return OriginStorage{}, fmt.Errorf("read %s localStorage: %w", origin, err)
	}
	// sessionStorage is per tab, so it only makes sense for the origin this
	// page is currently on.
	cur, err := p.Origin(ctx)
	if err != nil {
		return OriginStorage{}, err
	}
	if origin == cur {
		if out.SessionStorage, err = p.readDOMStorage(ctx, origin, false); err != nil {
			return OriginStorage{}, fmt.Errorf("read %s sessionStorage: %w", origin, err)
		}
	}
	return out, nil
}

func (p *Page) readDOMStorage(ctx context.Context, origin string, local bool) (map[string]string, error) {
	var res struct {
		Entries [][2]string `json:"entries"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "DOMStorage.getDOMStorageItems", map[string]any{
		"storageId": map[string]any{"securityOrigin": origin, "isLocalStorage": local},
	}, &res); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(res.Entries))
	for _, e := range res.Entries {
		if len(e) == 2 {
			out[e[0]] = e[1]
		}
	}
	return out, nil
}

func (p *Page) writeDOMStorage(ctx context.Context, origin string, local bool, key, value string) error {
	return p.b.conn.Call(ctx, p.SessionID, "DOMStorage.setDOMStorageItem", map[string]any{
		"storageId": map[string]any{"securityOrigin": origin, "isLocalStorage": local},
		"key":       key,
		"value":     value,
	}, nil)
}

// LoadState restores cookies and per-origin web storage from a file written by
// SaveState/SaveStateFor.
func (p *Page) LoadState(ctx context.Context, path string) error {
	const maxStateBytes = 10 * 1024 * 1024
	if st, err := os.Stat(path); err == nil && st.Size() > maxStateBytes {
		return fmt.Errorf("load state: file exceeds %d bytes", maxStateBytes)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(f, maxStateBytes+1))
	_ = f.Close()
	if err != nil {
		return err
	}
	return p.LoadStateBytes(ctx, b)
}

// LoadStateBytes restores cookies and per-origin web storage from raw JSON bytes.
func (p *Page) LoadStateBytes(ctx context.Context, b []byte) error {
	const maxStateBytes = 10 * 1024 * 1024
	if len(b) > maxStateBytes {
		return fmt.Errorf("load state: file exceeds %d bytes", maxStateBytes)
	}
	var state StorageState
	if err := json.Unmarshal(b, &state); err != nil {
		return err
	}
	if state.Version != 0 && state.Version != 1 {
		return fmt.Errorf("load state: unsupported state version %d", state.Version)
	}
	if len(state.Origins) > 100 {
		return fmt.Errorf("load state: too many origins (%d > 100)", len(state.Origins))
	}
	for _, st := range state.Origins {
		u, err := url.Parse(st.Origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("load state: invalid origin %q", st.Origin)
		}
	}
	if len(state.Cookies) > 0 {
		if err := p.SetCookies(ctx, state.Cookies...); err != nil {
			return err
		}
	}
	if len(state.Origins) == 0 && (state.LocalStorage != nil || state.SessionStorage != nil) {
		// Legacy single-origin file: apply it to the current origin.
		cur, err := p.Origin(ctx)
		if err != nil {
			return err
		}
		state.Origins = []OriginStorage{{Origin: cur, LocalStorage: state.LocalStorage, SessionStorage: state.SessionStorage}}
	}
	for _, st := range state.Origins {
		target, ok := p.b.PageForOrigin(ctx, st.Origin)
		if !ok {
			if cur, err := p.Origin(ctx); err == nil && cur == st.Origin {
				target, ok = p, true
			}
		}
		if !ok {
			// No page at this origin: seed the storage on the next visit.
			if err := p.seedStorage(ctx, st); err != nil {
				return err
			}
			continue
		}
		_ = p.b.conn.Call(ctx, target.SessionID, "DOMStorage.enable", nil, nil)
		for k, v := range st.LocalStorage {
			if err := target.writeDOMStorage(ctx, st.Origin, true, k, v); err != nil {
				return err
			}
		}
		for k, v := range st.SessionStorage {
			if err := target.writeDOMStorage(ctx, st.Origin, false, k, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// PageForOrigin returns an attached page currently at origin.
func (b *Browser) PageForOrigin(ctx context.Context, origin string) (*Page, bool) {
	b.mu.Lock()
	pages := make([]*Page, 0, len(b.pages))
	for _, p := range b.pages {
		pages = append(pages, p)
	}
	b.mu.Unlock()
	for _, p := range pages {
		if cur, err := p.Origin(ctx); err == nil && cur == origin {
			return p, true
		}
	}
	return nil, false
}

// storageSeed is one Page.addScriptToEvaluateOnNewDocument script that seeds
// web storage once on the first document load at origin.
type storageSeed struct {
	identifier string
	origin     string
}

// normalizeOrigin returns "scheme://host" for http(s) origins, or "".
func normalizeOrigin(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

// seedStorage installs an init script that writes origin's storage the next
// time a document of that origin loads in this page. The script is removed via
// flushStorageSeeds once it has run, so later navigations never overwrite the
// page's own storage changes.
func (p *Page) seedStorage(ctx context.Context, st OriginStorage) error {
	origin := normalizeOrigin(st.Origin)
	if origin == "" {
		return fmt.Errorf("seed storage: invalid origin %q", st.Origin)
	}
	payload, err := json.Marshal(map[string]any{
		"origin":  origin,
		"local":   st.LocalStorage,
		"session": st.SessionStorage,
	})
	if err != nil {
		return err
	}
	source := `(() => {
  const data = ` + string(payload) + `;
  if (window.top !== window || location.origin !== data.origin) return;
  try {
    for (const [k, v] of Object.entries(data.local || {})) localStorage.setItem(k, v);
  } catch (e) {}
  try {
    for (const [k, v] of Object.entries(data.session || {})) sessionStorage.setItem(k, v);
  } catch (e) {}
})();`
	var res struct {
		Identifier string `json:"identifier"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": source}, &res); err != nil {
		return err
	}
	if res.Identifier != "" {
		p.seedMu.Lock()
		p.storageSeeds = append(p.storageSeeds, storageSeed{identifier: res.Identifier, origin: origin})
		p.seedMu.Unlock()
	}
	return nil
}

func (p *Page) hasStorageSeeds() bool {
	if p == nil {
		return false
	}
	p.seedMu.Lock()
	defer p.seedMu.Unlock()
	return len(p.storageSeeds) > 0
}

// flushStorageSeedsForCurrentOrigin removes seed scripts that match the
// current document origin. It is a no-op when no seeds are pending.
func (p *Page) flushStorageSeedsForCurrentOrigin(ctx context.Context) {
	if !p.hasStorageSeeds() {
		return
	}
	origin, err := p.Origin(ctx)
	if err != nil {
		return
	}
	p.flushStorageSeeds(origin)
}

// setMainFrameURL records the latest main-frame URL from Page.frameNavigated.
func (p *Page) setMainFrameURL(raw string) {
	if p == nil {
		return
	}
	p.seedMu.Lock()
	p.mainFrameURL = raw
	p.seedMu.Unlock()
}

// flushStorageSeeds removes every seed script whose origin matches origin, so
// it runs for exactly one document load.
func (p *Page) flushStorageSeeds(origin string) {
	if p == nil || p.b == nil || p.b.conn == nil {
		return
	}
	norm := normalizeOrigin(origin)
	if norm == "" {
		return
	}
	p.seedMu.Lock()
	var remove []string
	kept := p.storageSeeds[:0]
	for _, seed := range p.storageSeeds {
		if seed.origin == norm {
			remove = append(remove, seed.identifier)
		} else {
			kept = append(kept, seed)
		}
	}
	p.storageSeeds = kept
	p.seedMu.Unlock()
	for _, identifier := range remove {
		go func(identifier string) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = p.b.conn.Call(ctx, p.SessionID, "Page.removeScriptToEvaluateOnNewDocument", map[string]any{"identifier": identifier}, nil)
		}(identifier)
	}
}
