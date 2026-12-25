package proxyfwd

import (
	"bufio"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestForwarderHTTPProxyAuthAndFailClosed(t *testing.T) {
	// Target HTTP server
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello-via-proxy"))
	}))
	defer target.Close()

	// Upstream HTTP proxy requiring Basic auth
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:secret"))
	sawAuth := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != wantAuth {
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		sawAuth = true
		resp, err := http.Get(r.RequestURI)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	u.User = url.UserPassword("alice", "secret")

	fwd, err := Start(Config{Upstream: u.String()})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() { _ = fwd.Close() }()

	if strings.Contains(fwd.ListenAddr(), "alice") || strings.Contains(fwd.ListenAddr(), "secret") {
		t.Fatalf("ListenAddr leaked credentials: %q", fwd.ListenAddr())
	}

	proxyURL, _ := url.Parse(fwd.ListenAddr())
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	resp, err := client.Get(target.URL)
	if err != nil {
		t.Fatalf("client.Get via forwarder failed: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "hello-via-proxy" || !sawAuth {
		t.Fatalf("body=%q sawAuth=%v", string(body), sawAuth)
	}
}

func TestForwarderSOCKS5RemoteDNSAuth(t *testing.T) {
	// Mock SOCKS5 server checking RFC 1929 auth and ATYP=0x03 (domain name)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	gotDomain := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		ver, _ := r.ReadByte()
		nMethods, _ := r.ReadByte()
		methods := make([]byte, nMethods)
		_, _ = io.ReadFull(r, methods)
		if ver != 5 {
			return
		}
		// Require username/password auth (0x02)
		_, _ = conn.Write([]byte{5, 2})
		// RFC 1929: 0x01 ulen user plen pass
		_, _ = r.ReadByte()
		ulen, _ := r.ReadByte()
		user := make([]byte, ulen)
		_, _ = io.ReadFull(r, user)
		plen, _ := r.ReadByte()
		pass := make([]byte, plen)
		_, _ = io.ReadFull(r, pass)
		if string(user) != "bob" || string(pass) != "pw" {
			_, _ = conn.Write([]byte{1, 1})
			return
		}
		_, _ = conn.Write([]byte{1, 0})
		// CONNECT request: VER CMD RSV ATYP ...
		hdr := make([]byte, 4)
		_, _ = io.ReadFull(r, hdr)
		if hdr[3] != 3 { // ATYP_DOMAIN
			return
		}
		dlen, _ := r.ReadByte()
		dom := make([]byte, dlen)
		_, _ = io.ReadFull(r, dom)
		_, _ = io.ReadFull(r, make([]byte, 2)) // port
		gotDomain <- string(dom)
		_, _ = conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
	}()

	fwd, err := Start(Config{Upstream: "socks5h://bob:pw@" + ln.Addr().String()})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fwd.Close() }()

	// Send HTTP CONNECT to forwarder
	c, err := net.Dial("tcp", strings.TrimPrefix(fwd.ListenAddr(), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, _ = c.Write([]byte("CONNECT example.internal:443 HTTP/1.1\r\nHost: example.internal:443\r\n\r\n"))
	br := bufio.NewReader(c)
	line, err := br.ReadString('\n')
	if err != nil || !strings.Contains(line, "200") {
		t.Fatalf("CONNECT response = %q err=%v", line, err)
	}
	if dom := <-gotDomain; dom != "example.internal" {
		t.Fatalf("expected remote DNS domain example.internal, got %q", dom)
	}
}
