package proxyfwd

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"testing"
	"time"
)

func TestUpstreamForNormalizesTrailingDotAndIPv6(t *testing.T) {
	f := &Forwarder{
		cfg: Config{
			Upstream: "http://default:8080",
			Bypass:   []string{"::1"},
			Rules: []OriginRule{
				{Pattern: "*.example.com", Upstream: "http://special:8080"},
			},
		},
	}
	if up, bypass := f.upstreamFor("api.example.com.:443"); bypass || up != "http://special:8080" {
		t.Fatalf("trailing dot mismatch: up=%q bypass=%v", up, bypass)
	}
	if _, bypass := f.upstreamFor("[::1]:8080"); !bypass {
		t.Fatalf("expected [::1]:8080 to match ::1 bypass")
	}
}

func TestDialSOCKS5IPLiteralsAndCtxCancel(t *testing.T) {
	// 1. Verify ATYP=0x01 for IPv4 and ATYP=0x04 for IPv6
	for _, tc := range []struct {
		target   string
		wantATYP byte
	}{
		{"127.0.0.1:8080", 0x01},
		{"[::1]:8080", 0x04},
		{"example.test:8080", 0x03},
	} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		gotATYP := make(chan byte, 1)
		go func() {
			defer func() { _ = ln.Close() }()
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer func() { _ = c.Close() }()
			buf := make([]byte, 3)
			_, _ = io.ReadFull(c, buf)
			_, _ = c.Write([]byte{5, 0})
			hdr := make([]byte, 4)
			_, _ = io.ReadFull(c, hdr)
			switch hdr[3] {
			case 1:
				_, _ = io.ReadFull(c, make([]byte, 6))
			case 4:
				_, _ = io.ReadFull(c, make([]byte, 18))
			case 3:
				lb := make([]byte, 1)
				_, _ = io.ReadFull(c, lb)
				_, _ = io.ReadFull(c, make([]byte, int(lb[0])+2))
			}
			gotATYP <- hdr[3]
			_, _ = c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
		}()
		u, _ := url.Parse("socks5://" + ln.Addr().String())
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		c, err := dialSOCKS5(ctx, u, tc.target)
		cancel()
		if err != nil {
			t.Fatalf("dialSOCKS5(%s) failed: %v", tc.target, err)
		}
		_ = c.Close()
		if got := <-gotATYP; got != tc.wantATYP {
			t.Fatalf("target %s ATYP=%d, want %d", tc.target, got, tc.wantATYP)
		}
	}

	// 2. Context cancellation during stalled SOCKS5 handshake returns promptly
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			time.Sleep(5 * time.Second)
			_ = c.Close()
		}
	}()
	u, _ := url.Parse("socks5://" + ln.Addr().String())
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = dialSOCKS5(ctx, u, "example.test:80")
	if err == nil || time.Since(start) > time.Second {
		t.Fatalf("expected prompt cancel error, got err=%v elapsed=%v", err, time.Since(start))
	}
}

func TestHandleConnectForwardsBufferedClientBytes(t *testing.T) {
	upLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = upLn.Close() }()
	gotPayload := make(chan string, 1)
	go func() {
		c, err := upLn.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		buf := make([]byte, 5)
		_, _ = io.ReadFull(c, buf)
		gotPayload <- string(buf)
	}()

	fwd, err := Start(Config{Bypass: []string{"127.0.0.1"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fwd.Close() }()

	u, _ := url.Parse(fwd.ListenAddr())
	conn, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	// Send CONNECT + pipelined payload in one write
	_, _ = fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\nHELLO", upLn.Addr().String(), upLn.Addr().String())
	br := bufio.NewReader(conn)
	line, err := br.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if line == "" {
		t.Fatal("empty CONNECT response")
	}
	select {
	case p := <-gotPayload:
		if p != "HELLO" {
			t.Fatalf("got %q, want HELLO", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for pipelined CONNECT bytes")
	}
}
