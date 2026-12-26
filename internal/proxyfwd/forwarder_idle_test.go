package proxyfwd

import (
	"bufio"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func startEchoServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				_, _ = io.Copy(c, c)
			}(c)
		}
	}()
	return ln.Addr().String()
}

func dialTunnel(t *testing.T, fwd *Forwarder, target string) (net.Conn, *bufio.Reader) {
	t.Helper()
	c, err := net.Dial("tcp", strings.TrimPrefix(fwd.ListenAddr(), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.Write([]byte("CONNECT " + target + " HTTP/1.1\r\nHost: " + target + "\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(c)
	line, err := br.ReadString('\n')
	if err != nil || !strings.Contains(line, "200") {
		t.Fatalf("CONNECT response = %q err=%v", line, err)
	}
	for {
		l, err := br.ReadString('\n')
		if err != nil || l == "\r\n" {
			break
		}
	}
	return c, br
}

func TestForwarderTunnelIdleTimeoutClosesIdle(t *testing.T) {
	echo := startEchoServer(t)
	fwd, err := Start(Config{Bypass: []string{"*"}, TunnelIdleTimeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fwd.Close() }()

	c, br := dialTunnel(t, fwd, echo)
	if _, err := c.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if _, err := io.ReadFull(br, buf); err != nil || string(buf) != "hello" {
		t.Fatalf("initial echo = %q err=%v", string(buf), err)
	}

	// Stay idle longer than TunnelIdleTimeout: the tunnel must close.
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	start := time.Now()
	_, err = br.ReadByte()
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected idle tunnel to be closed, got data")
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatalf("tunnel still open after %s idle (read only hit the test deadline)", elapsed)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("idle tunnel closed after %s, want ~200ms", elapsed)
	}
}

func TestHandleConnectIdleRefreshDoesNotKillActiveTunnel(t *testing.T) {
	echo := startEchoServer(t)
	const idle = 300 * time.Millisecond
	fwd, err := Start(Config{Bypass: []string{"*"}, TunnelIdleTimeout: idle})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fwd.Close() }()

	c, br := dialTunnel(t, fwd, echo)
	// Exchange data for ~2x the idle timeout; an active tunnel must stay open.
	for i := 0; i < 6; i++ {
		time.Sleep(100 * time.Millisecond)
		if _, err := c.Write([]byte("ping")); err != nil {
			t.Fatalf("write at iteration %d: %v", i, err)
		}
		buf := make([]byte, 4)
		if _, err := io.ReadFull(br, buf); err != nil || string(buf) != "ping" {
			t.Fatalf("echo at iteration %d = %q err=%v", i, string(buf), err)
		}
	}

	// Now go idle: the tunnel must close shortly after the idle timeout.
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	start := time.Now()
	_, err = br.ReadByte()
	if err == nil {
		t.Fatal("expected tunnel to close after becoming idle")
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatalf("tunnel still open %s after last activity", time.Since(start))
	}
}
