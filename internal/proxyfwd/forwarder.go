// Package proxyfwd runs a local loopback HTTP/CONNECT and SOCKS5 proxy
// forwarder so Chromium never receives upstream proxy credentials in argv.
package proxyfwd

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// OriginRule maps a host glob pattern to a specific upstream proxy URL.
type OriginRule struct {
	Pattern  string
	Upstream string
}

// Config configures a loopback Forwarder.
type Config struct {
	Upstream          string
	Rules             []OriginRule
	Bypass            []string
	UpstreamTLSConfig *tls.Config
	// TunnelIdleTimeout closes CONNECT tunnels that have been idle in both
	// directions for this long (default 10 minutes). Active tunnels stay open.
	TunnelIdleTimeout time.Duration
}

const defaultTunnelIdleTimeout = 10 * time.Minute

// tunnelIdle refreshes the deadline of every tunnel conn after any I/O so the
// timeout is an idle timeout instead of a hard lifetime cap.
type tunnelIdle struct {
	conns   []net.Conn
	timeout time.Duration
}

func (t *tunnelIdle) touch() {
	dl := time.Now().Add(t.timeout)
	for _, c := range t.conns {
		_ = c.SetDeadline(dl)
	}
}

// idleConn refreshes the shared tunnel deadline on every read/write.
type idleConn struct {
	net.Conn
	idle *tunnelIdle
}

func (c idleConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.idle.touch()
	return n, err
}

func (c idleConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	c.idle.touch()
	return n, err
}

func (c idleConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return c.Conn.Close()
}

type cachedTransport struct {
	tr        *http.Transport
	proxyAuth string
}

// Forwarder listens on 127.0.0.1:0 and forwards HTTP and CONNECT traffic to
// the configured upstream proxy (HTTP or SOCKS5/SOCKS5H), failing closed on
// upstream errors.
type Forwarder struct {
	ln         net.Listener
	srv        *http.Server
	cfg        Config
	mu         sync.Mutex
	addr       string
	transports map[string]cachedTransport
	tunnels    map[net.Conn]struct{}
}

// NeedsForwarder reports whether rawProxy requires the local forwarder (i.e.
// it contains embedded credentials or uses socks5/socks5h).
func NeedsForwarder(rawProxy string) bool {
	if rawProxy == "" {
		return false
	}
	u, err := url.Parse(rawProxy)
	if err != nil {
		return false
	}
	if u.User != nil {
		return true
	}
	s := strings.ToLower(u.Scheme)
	return s == "socks5" || s == "socks5h"
}

// Start binds a loopback forwarder on 127.0.0.1:0.
func Start(cfg Config) (*Forwarder, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	f := &Forwarder{
		ln:         ln,
		cfg:        cfg,
		addr:       "http://" + ln.Addr().String(),
		transports: map[string]cachedTransport{},
		tunnels:    map[net.Conn]struct{}{},
	}
	f.srv = &http.Server{
		Handler:           f,
		ReadHeaderTimeout: 15 * time.Second,
	}
	go func() {
		_ = f.srv.Serve(ln)
	}()
	return f, nil
}

// ListenAddr returns the credential-free loopback proxy URL (http://127.0.0.1:<port>).
func (f *Forwarder) ListenAddr() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.addr
}

// Close shuts down the forwarder listener, pooled transports, and active tunnels.
func (f *Forwarder) Close() error {
	if f == nil || f.srv == nil {
		return nil
	}
	f.mu.Lock()
	for _, ct := range f.transports {
		ct.tr.CloseIdleConnections()
	}
	for c := range f.tunnels {
		_ = c.Close()
	}
	f.tunnels = map[net.Conn]struct{}{}
	f.mu.Unlock()
	return f.srv.Close()
}

func (f *Forwarder) trackTunnel(c net.Conn, add bool) {
	f.mu.Lock()
	if f.tunnels != nil {
		if add {
			f.tunnels[c] = struct{}{}
		} else {
			delete(f.tunnels, c)
		}
	}
	f.mu.Unlock()
}

func normalizeProxyHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.TrimPrefix(h, "[")
	h = strings.TrimSuffix(h, "]")
	return strings.TrimSuffix(h, ".")
}

func (f *Forwarder) upstreamFor(host string) (string, bool) {
	h := host
	if bare, _, err := net.SplitHostPort(host); err == nil {
		h = bare
	}
	h = normalizeProxyHost(h)
	for _, b := range f.cfg.Bypass {
		if matchHostGlob(b, h) {
			return "", true
		}
	}
	for _, r := range f.cfg.Rules {
		if matchHostGlob(r.Pattern, h) {
			return r.Upstream, false
		}
	}
	return f.cfg.Upstream, false
}

func matchHostGlob(pat, host string) bool {
	pat = normalizeProxyHost(pat)
	host = normalizeProxyHost(host)
	if pat == "" {
		return false
	}
	if pat == "*" || pat == host {
		return true
	}
	if strings.HasPrefix(pat, "*.") {
		suf := strings.TrimPrefix(pat, "*")
		return strings.HasSuffix(host, suf)
	}
	return false
}

func (f *Forwarder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		if ip := net.ParseIP(host); ip != nil && !ip.IsLoopback() {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}
	targetHost := r.Host
	if targetHost == "" && r.URL != nil {
		targetHost = r.URL.Host
	}
	upstreamRaw, bypass := f.upstreamFor(targetHost)
	if !bypass && upstreamRaw == "" {
		http.Error(w, "no upstream proxy configured", http.StatusBadGateway)
		return
	}

	if r.Method == http.MethodConnect {
		f.handleConnect(w, r, targetHost, upstreamRaw, bypass)
		return
	}
	f.handleHTTP(w, r, upstreamRaw, bypass)
}

func (f *Forwarder) handleConnect(w http.ResponseWriter, r *http.Request, targetHost, upstreamRaw string, bypass bool) {
	var upConn net.Conn
	var err error
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if bypass {
		upConn, err = (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, "tcp", targetHost)
	} else {
		upConn, err = f.dialViaUpstream(ctx, upstreamRaw, targetHost)
	}
	if err != nil {
		http.Error(w, "proxy upstream failed", http.StatusBadGateway)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = upConn.Close()
		http.Error(w, "hijack unsupported", http.StatusInternalServerError)
		return
	}
	clientConn, brw, err := hj.Hijack()
	if err != nil {
		_ = upConn.Close()
		return
	}
	idleTimeout := f.cfg.TunnelIdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = defaultTunnelIdleTimeout
	}
	idle := &tunnelIdle{conns: []net.Conn{clientConn, upConn}, timeout: idleTimeout}
	idle.touch()
	f.trackTunnel(clientConn, true)
	f.trackTunnel(upConn, true)
	_, _ = io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n")
	if brw != nil && brw.Reader.Buffered() > 0 {
		buffered := make([]byte, brw.Reader.Buffered())
		if n, rErr := brw.Reader.Read(buffered); rErr == nil && n > 0 {
			_, _ = upConn.Write(buffered[:n])
		}
	}
	clientIdle := idleConn{Conn: clientConn, idle: idle}
	upIdle := idleConn{Conn: upConn, idle: idle}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		relay(upIdle, clientIdle)
	}()
	go func() {
		defer wg.Done()
		relay(clientIdle, upIdle)
	}()
	go func() {
		wg.Wait()
		_ = upConn.Close()
		_ = clientConn.Close()
		f.trackTunnel(upConn, false)
		f.trackTunnel(clientConn, false)
	}()
}

var hopByHopHeaders = []string{
	"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
	"Proxy-Authorization", "TE", "Trailers", "Transfer-Encoding", "Upgrade",
}

func (f *Forwarder) getTransport(upstreamRaw string, bypass bool) (*http.Transport, string, error) {
	key := upstreamRaw
	if bypass {
		key = "__bypass__"
	}
	f.mu.Lock()
	if ct, ok := f.transports[key]; ok {
		f.mu.Unlock()
		return ct.tr, ct.proxyAuth, nil
	}
	f.mu.Unlock()

	var tlsCfg *tls.Config
	if f.cfg.UpstreamTLSConfig != nil {
		tlsCfg = f.cfg.UpstreamTLSConfig.Clone()
	}
	tr := &http.Transport{
		DialContext:     (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
		TLSClientConfig: tlsCfg,
	}
	var proxyAuth string
	if !bypass {
		u, err := url.Parse(upstreamRaw)
		if err != nil {
			return nil, "", err
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			clean := *u
			clean.User = nil
			tr.Proxy = http.ProxyURL(&clean)
			if u.User != nil {
				pass, _ := u.User.Password()
				proxyAuth = "Basic " + base64.StdEncoding.EncodeToString([]byte(u.User.Username()+":"+pass))
			}
		case "socks5", "socks5h":
			tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				return f.dialViaUpstream(ctx, upstreamRaw, addr)
			}
		default:
			return nil, "", fmt.Errorf("unsupported proxy scheme %q", u.Scheme)
		}
	}
	f.mu.Lock()
	if existing, ok := f.transports[key]; ok {
		f.mu.Unlock()
		tr.CloseIdleConnections()
		return existing.tr, existing.proxyAuth, nil
	}
	f.transports[key] = cachedTransport{tr: tr, proxyAuth: proxyAuth}
	f.mu.Unlock()
	return tr, proxyAuth, nil
}

func stripHopByHopHeaders(h http.Header) {
	for _, connVal := range h.Values("Connection") {
		for _, field := range strings.Split(connVal, ",") {
			if name := strings.TrimSpace(field); name != "" {
				h.Del(name)
			}
		}
	}
	for _, k := range hopByHopHeaders {
		h.Del(k)
	}
}

func (f *Forwarder) handleHTTP(w http.ResponseWriter, r *http.Request, upstreamRaw string, bypass bool) {
	tr, proxyAuth, err := f.getTransport(upstreamRaw, bypass)
	if err != nil {
		http.Error(w, "invalid upstream proxy", http.StatusBadGateway)
		return
	}
	outReq := r.Clone(r.Context())
	outReq.RequestURI = ""
	stripHopByHopHeaders(outReq.Header)
	if proxyAuth != "" {
		outReq.Header.Set("Proxy-Authorization", proxyAuth)
	}
	resp, err := tr.RoundTrip(outReq)
	if err != nil {
		http.Error(w, "upstream proxy error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	stripHopByHopHeaders(resp.Header)
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (f *Forwarder) dialViaUpstream(ctx context.Context, upstreamRaw, targetHost string) (net.Conn, error) {
	u, err := url.Parse(upstreamRaw)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		dialer := &net.Dialer{Timeout: 15 * time.Second}
		var c net.Conn
		if strings.EqualFold(u.Scheme, "https") {
			var tlsCfg *tls.Config
			if f.cfg.UpstreamTLSConfig != nil {
				tlsCfg = f.cfg.UpstreamTLSConfig.Clone()
			}
			c, err = (&tls.Dialer{NetDialer: dialer, Config: tlsCfg}).DialContext(ctx, "tcp", u.Host)
		} else {
			c, err = dialer.DialContext(ctx, "tcp", u.Host)
		}
		if err != nil {
			return nil, err
		}
		_ = c.SetDeadline(time.Now().Add(15 * time.Second))
		var b strings.Builder
		fmt.Fprintf(&b, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n", targetHost, targetHost)
		if u.User != nil {
			pass, _ := u.User.Password()
			tok := base64.StdEncoding.EncodeToString([]byte(u.User.Username() + ":" + pass))
			fmt.Fprintf(&b, "Proxy-Authorization: Basic %s\r\n", tok)
		}
		b.WriteString("\r\n")
		if _, err := io.WriteString(c, b.String()); err != nil {
			_ = c.Close()
			return nil, err
		}
		resp, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: http.MethodConnect})
		if err != nil {
			_ = c.Close()
			return nil, err
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			_ = c.Close()
			return nil, fmt.Errorf("upstream CONNECT status %d", resp.StatusCode)
		}
		_ = c.SetDeadline(time.Time{})
		return c, nil
	case "socks5", "socks5h":
		return dialSOCKS5(ctx, u, targetHost)
	default:
		return nil, fmt.Errorf("unsupported proxy scheme %q", u.Scheme)
	}
}

func dialSOCKS5(ctx context.Context, u *url.URL, targetHost string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(targetHost)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid port %q", portStr)
	}
	if len(host) > 255 {
		return nil, errors.New("hostname too long")
	}
	if u.User != nil {
		user := u.User.Username()
		pass, _ := u.User.Password()
		if len(user) > 255 || len(pass) > 255 {
			return nil, errors.New("socks5 username/password exceeds 255 bytes")
		}
	}
	c, err := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
	}
	stopCancel := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stopCancel()
	dl := time.Now().Add(15 * time.Second)
	if ctxDL, ok := ctx.Deadline(); ok && ctxDL.Before(dl) {
		dl = ctxDL
	}
	_ = c.SetDeadline(dl)
	var methods []byte
	if u.User != nil {
		methods = []byte{5, 1, 2} // username/password
	} else {
		methods = []byte{5, 1, 0} // no auth
	}
	if _, err := c.Write(methods); err != nil {
		_ = c.Close()
		return nil, err
	}
	reply := make([]byte, 2)
	if _, err := io.ReadFull(c, reply); err != nil {
		_ = c.Close()
		return nil, err
	}
	if reply[0] != 5 || reply[1] == 0xff {
		_ = c.Close()
		return nil, errors.New("socks5 auth negotiation failed")
	}
	if reply[1] == 2 {
		if u.User == nil {
			_ = c.Close()
			return nil, errors.New("socks5 requires credentials")
		}
		user := u.User.Username()
		pass, _ := u.User.Password()
		auth := make([]byte, 0, 3+len(user)+len(pass))
		auth = append(auth, 1, byte(len(user)))
		auth = append(auth, user...)
		auth = append(auth, byte(len(pass)))
		auth = append(auth, pass...)
		if _, err := c.Write(auth); err != nil {
			_ = c.Close()
			return nil, err
		}
		if _, err := io.ReadFull(c, reply); err != nil || reply[1] != 0 {
			_ = c.Close()
			return nil, errors.New("socks5 authentication failed")
		}
	}
	// Send CONNECT with ATYP=0x01/0x04 for IP literals, 0x03 for hostnames (remote DNS resolution)
	var req []byte
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			req = make([]byte, 0, 10)
			req = append(req, 5, 1, 0, 1)
			req = append(req, ip4...)
		} else {
			ip16 := ip.To16()
			req = make([]byte, 0, 22)
			req = append(req, 5, 1, 0, 4)
			req = append(req, ip16...)
		}
	} else {
		req = make([]byte, 0, 7+len(host))
		req = append(req, 5, 1, 0, 3, byte(len(host)))
		req = append(req, host...)
	}
	req = append(req, byte(port>>8), byte(port))
	if _, err := c.Write(req); err != nil {
		_ = c.Close()
		return nil, err
	}
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(c, hdr); err != nil {
		_ = c.Close()
		return nil, err
	}
	if hdr[1] != 0 {
		_ = c.Close()
		return nil, fmt.Errorf("socks5 connect failed (reply code %d)", hdr[1])
	}
	switch hdr[3] {
	case 1:
		if _, err := io.ReadFull(c, make([]byte, 6)); err != nil {
			_ = c.Close()
			return nil, err
		}
	case 3:
		lb := make([]byte, 1)
		if _, err := io.ReadFull(c, lb); err != nil {
			_ = c.Close()
			return nil, err
		}
		if _, err := io.ReadFull(c, make([]byte, int(lb[0])+2)); err != nil {
			_ = c.Close()
			return nil, err
		}
	case 4:
		if _, err := io.ReadFull(c, make([]byte, 18)); err != nil {
			_ = c.Close()
			return nil, err
		}
	default:
		_ = c.Close()
		return nil, fmt.Errorf("socks5 unsupported address type %d", hdr[3])
	}
	_ = c.SetDeadline(time.Time{})
	return c, nil
}

func relay(dst, src net.Conn) {
	_, _ = io.Copy(dst, src)
	if cw, ok := dst.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	} else {
		_ = dst.Close()
	}
}
