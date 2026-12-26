package cdp

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type closableBlockingTransport struct {
	closed chan struct{}
	exited atomic.Bool
}

func (t *closableBlockingTransport) Read() ([]byte, error) {
	<-t.closed
	return nil, context.Canceled
}

func (t *closableBlockingTransport) Write([]byte) error {
	<-t.closed
	t.exited.Store(true)
	return context.Canceled
}

func (t *closableBlockingTransport) Close() error {
	select {
	case <-t.closed:
	default:
		close(t.closed)
	}
	return nil
}

func TestPipeWriteTimeoutClosesTransport(t *testing.T) {
	tr := &closableBlockingTransport{closed: make(chan struct{})}
	c := newConn(tr)

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	err := c.Call(ctx, "", "Browser.getVersion", nil, nil)
	if err == nil {
		t.Fatal("expected timeout error")
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for !tr.exited.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !tr.exited.Load() {
		t.Fatal("expected Conn.Call timeout to close transport and unblock Write")
	}
}
