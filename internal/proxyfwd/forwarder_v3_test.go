package proxyfwd

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestProxyfwdSOCKS5CacheHitNoProxyAuthAndDynamicHopByHop(t *testing.T) {
	// Start a mock target HTTP server that fails if it ever receives Proxy-Authorization
	// or a dynamic Connection-named hop-by-hop header (X-Custom-Hop).
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Proxy-Authorization"); auth != "" {
			t.Errorf("origin received leaked Proxy-Authorization: %q", auth)
			http.Error(w, "leaked auth", http.StatusBadRequest)
			return
		}
		if hop := r.Header.Get("X-Custom-Hop"); hop != "" {
			t.Errorf("origin received dynamic Connection hop-by-hop header X-Custom-Hop: %q", hop)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer target.Close()

	// Start a minimal authenticated SOCKS5 server forwarding to target.
	s5Ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s5Ln.Close() }()

	go func() {
		for {
			c, err := s5Ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer func() { _ = conn.Close() }()
				r := bufio.NewReader(conn)
				hdr := make([]byte, 3)
				if _, err := io.ReadFull(r, hdr); err != nil {
					return
				}
				_, _ = conn.Write([]byte{5, 2}) // user/pass
				ver := make([]byte, 2)
				if _, err := io.ReadFull(r, ver); err != nil {
					return
				}
				ulen := int(ver[1])
				rest := make([]byte, ulen+1)
				if _, err := io.ReadFull(r, rest); err != nil {
					return
				}
				plen := int(rest[ulen])
				pw := make([]byte, plen)
				if _, err := io.ReadFull(r, pw); err != nil {
					return
				}
				_, _ = conn.Write([]byte{1, 0}) // auth ok

				reqHdr := make([]byte, 4)
				if _, err := io.ReadFull(r, reqHdr); err != nil {
					return
				}
				var host string
				var port uint16
				switch reqHdr[3] {
				case 1:
					addr := make([]byte, 6)
					if _, err := io.ReadFull(r, addr); err != nil {
						return
					}
					host = net.IP(addr[:4]).String()
					port = binary.BigEndian.Uint16(addr[4:])
				case 3:
					lb := make([]byte, 1)
					if _, err := io.ReadFull(r, lb); err != nil {
						return
					}
					domLen := int(lb[0])
					dom := make([]byte, domLen+2)
					if _, err := io.ReadFull(r, dom); err != nil {
						return
					}
					host = string(dom[:domLen])
					port = binary.BigEndian.Uint16(dom[domLen:])
				default:
					return
				}
				up, err := net.DialTimeout("tcp", net.JoinHostPort(host, itoa(int(port))), 2*time.Second)
				if err != nil {
					return
				}
				defer func() { _ = up.Close() }()
				_, _ = conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
				go func() { _, _ = io.Copy(up, r) }()
				_, _ = io.Copy(conn, up)
			}(c)
		}
	}()

	fwd, err := Start(Config{Upstream: "socks5://s5user:s5secret@" + s5Ln.Addr().String()})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fwd.Close() }()

	proxyURL, _ := url.Parse(fwd.ListenAddr())
	cli := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
	}
	// Make 2 requests: 1st = cache miss, 2nd = cache hit (which previously leaked Proxy-Authorization!)
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest("GET", target.URL, nil)
		req.Header.Set("Connection", "X-Custom-Hop")
		req.Header.Set("X-Custom-Hop", "secret-hop")
		resp, err := cli.Do(req)
		if err != nil {
			t.Fatalf("req %d: %v", i, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("req %d status = %d", i, resp.StatusCode)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
