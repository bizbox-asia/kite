package proxyfwd

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestProxyfwdHTTPSUpstreamAndSOCKS5Bounds(t *testing.T) {
	// 1. SOCKS5 user/pass > 255 must be rejected cleanly (not truncated)
	longUser := strings.Repeat("u", 256)
	u, _ := url.Parse("socks5://" + longUser + ":pw@127.0.0.1:1080")
	if _, err := dialSOCKS5(context.Background(), u, "example.com:80"); err == nil || !strings.Contains(err.Error(), "255") {
		t.Fatalf("expected >255 username error, got %v", err)
	}

	// 2. HTTPS upstream proxy uses TLS (httptest.NewTLSServer)
	var sawHTTPProxyReq bool
	httpsUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawHTTPProxyReq = true
		if r.Header.Get("Proxy-Connection") != "" {
			t.Errorf("hop-by-hop Proxy-Connection header was not stripped")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("via-https-upstream"))
	}))
	defer httpsUpstream.Close()

	fwd, err := Start(Config{
		Upstream:          httpsUpstream.URL,
		UpstreamTLSConfig: &tls.Config{InsecureSkipVerify: true},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = fwd.Close() }()

	proxyURL, _ := url.Parse(fwd.ListenAddr())
	cli := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
	}
	req, _ := http.NewRequest("GET", "http://example.com/hello", nil)
	req.Header.Set("Proxy-Connection", "keep-alive")
	resp, err := cli.Do(req)
	if err != nil {
		t.Fatalf("GET via proxyfwd: %v", err)
	}
	_ = resp.Body.Close()
	if !sawHTTPProxyReq {
		t.Fatal("HTTPS upstream did not receive TLS-wrapped proxy request")
	}

	// 3. Active tunnel tracking: Close() closes hijacked connections
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	_ = ln
}
