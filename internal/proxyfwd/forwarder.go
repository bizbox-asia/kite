// Package proxyfwd runs a local loopback HTTP/CONNECT and SOCKS5 proxy
// forwarder so Chromium never receives upstream proxy credentials in argv.
package proxyfwd

import (
	"bufio"
	"context"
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
	Upstream string
	Rules    []OriginRule
	Bypass   []string
}

// Forwarder listens on 127.0.0.1:0 and forwards HTTP and CONNECT traffic to
// the configured upstream proxy (HTTP or SOCKS5/SOCKS5H), failing closed on
// upstream errors.
type Forwarder struct {
	ln   net.Listener
	srv  *http.Server
	cfg  Config
	mu   sync.Mutex
	addr string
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
		ln:   ln,
		cfg:  cfg,
		addr: "http://" + ln.Addr().String(),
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

// Close shuts down the forwarder listener.
func (f *Forwarder) Close() error {
	if f == nil || f.srv == nil {
		return nil
	}
	return f.srv.Close()
}

func (f *Forwarder) upstreamFor(host string) (string, bool) {
	h := host
	if bare, _, err := net.SplitHostPort(host); err == nil {
		h = bare
	}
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
	pat = strings.ToLower(strings.TrimSpace(pat))
	host = strings.ToLower(strings.TrimSpace(host))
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
	if bypass {
		upConn, err = net.DialTimeout("tcp", targetHost, 15*time.Second)
	} else {
		upConn, err = dialViaUpstream(upstreamRaw, targetHost)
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
	clientConn, _, err := hj.Hijack()
	if err != nil {
		_ = upConn.Close()
		return
	}
	_, _ = io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n")
	go relay(upConn, clientConn)
	go relay(clientConn, upConn)
}

func (f *Forwarder) handleHTTP(w http.ResponseWriter, r *http.Request, upstreamRaw string, bypass bool) {
	tr := &http.Transport{
		DialContext: (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
	}
	if !bypass {
		u, err := url.Parse(upstreamRaw)
		if err != nil {
			http.Error(w, "invalid upstream proxy", http.StatusBadGateway)
			return
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			clean := *u
			clean.User = nil
			tr.Proxy = http.ProxyURL(&clean)
			if u.User != nil {
				pass, _ := u.User.Password()
				tok := "Basic " + base64.StdEncoding.EncodeToString([]byte(u.User.Username()+":"+pass))
				r.Header.Set("Proxy-Authorization", tok)
			}
		case "socks5", "socks5h":
			tr.DialContext = func(_ context.Context, network, addr string) (net.Conn, error) {
				return dialViaUpstream(upstreamRaw, addr)
			}
		default:
			http.Error(w, "unsupported proxy scheme", http.StatusBadGateway)
			return
		}
	}
	defer tr.CloseIdleConnections()
	outReq := r.Clone(r.Context())
	outReq.RequestURI = ""
	resp, err := tr.RoundTrip(outReq)
	if err != nil {
		http.Error(w, "upstream proxy error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func dialViaUpstream(upstreamRaw, targetHost string) (net.Conn, error) {
	u, err := url.Parse(upstreamRaw)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		c, err := net.DialTimeout("tcp", u.Host, 15*time.Second)
		if err != nil {
			return nil, err
		}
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
		return c, nil
	case "socks5", "socks5h":
		return dialSOCKS5(u, targetHost)
	default:
		return nil, fmt.Errorf("unsupported proxy scheme %q", u.Scheme)
	}
}

func dialSOCKS5(u *url.URL, targetHost string) (net.Conn, error) {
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
	c, err := net.DialTimeout("tcp", u.Host, 15*time.Second)
	if err != nil {
		return nil, err
	}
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
	// Send CONNECT with ATYP=0x03 (domain name -> remote DNS resolution)
	req := make([]byte, 0, 7+len(host))
	req = append(req, 5, 1, 0, 3, byte(len(host)))
	req = append(req, host...)
	req = append(req, byte(port>>8), byte(port))
	if _, err := c.Write(req); err != nil {
		_ = c.Close()
		return nil, err
	}
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(c, hdr); err != nil || hdr[1] != 0 {
		_ = c.Close()
		return nil, errors.New("socks5 connect failed")
	}
	switch hdr[3] {
	case 1:
		_, _ = io.ReadFull(c, make([]byte, 6))
	case 3:
		lb := make([]byte, 1)
		if _, err := io.ReadFull(c, lb); err == nil {
			_, _ = io.ReadFull(c, make([]byte, int(lb[0])+2))
		}
	case 4:
		_, _ = io.ReadFull(c, make([]byte, 18))
	}
	return c, nil
}

func relay(dst, src net.Conn) {
	_, _ = io.Copy(dst, src)
	_ = dst.Close()
	_ = src.Close()
}
