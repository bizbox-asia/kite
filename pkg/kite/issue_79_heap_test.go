package kite

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestHeapSnapshotByteCapAndDisconnect(t *testing.T) {
	t.Run("byte cap", func(t *testing.T) {
		conn := newEventMockCDP(t, func(send func(any), method string, n int) map[string]any {
			if method == "HeapProfiler.takeHeapSnapshot" {
				send(map[string]any{
					"method":    "HeapProfiler.addHeapSnapshotChunk",
					"sessionId": "s1",
					"params":    map[string]any{"chunk": "0123456789abcdef0123456789"},
				})
				send(map[string]any{
					"method":    "HeapProfiler.reportHeapSnapshotProgress",
					"sessionId": "s1",
					"params":    map[string]any{"finished": true},
				})
			}
			return map[string]any{}
		})
		b := newBrowser(conn)
		p := &Page{b: b, SessionID: "s1", heapMaxBytes: 16}
		b.pages["t1"] = p
		b.sessionTargets["s1"] = "t1"
		if _, err := p.HeapSnapshot(context.Background()); err == nil || !strings.Contains(err.Error(), "exceeded 16 byte cap") {
			t.Fatalf("HeapSnapshot err = %v, want byte cap error", err)
		}
	})

	t.Run("conn done", func(t *testing.T) {
		called := make(chan struct{}, 1)
		conn := newEventMockCDP(t, func(send func(any), method string, n int) map[string]any {
			if method == "HeapProfiler.takeHeapSnapshot" {
				select {
				case called <- struct{}{}:
				default:
				}
			}
			return map[string]any{}
		})
		b := newBrowser(conn)
		p := &Page{b: b, SessionID: "s1"}
		b.pages["t1"] = p
		b.sessionTargets["s1"] = "t1"
		errCh := make(chan error, 1)
		go func() {
			_, err := p.HeapSnapshot(context.Background())
			errCh <- err
		}()
		select {
		case <-called:
		case <-time.After(3 * time.Second):
			t.Fatal("takeHeapSnapshot was not called")
		}
		if err := b.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		select {
		case err := <-errCh:
			if err == nil {
				t.Fatal("HeapSnapshot should fail when the connection closes")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("HeapSnapshot did not abort on conn.Done()")
		}
	})

	t.Run("page closed", func(t *testing.T) {
		called := make(chan struct{}, 1)
		conn := newEventMockCDP(t, func(send func(any), method string, n int) map[string]any {
			if method == "HeapProfiler.takeHeapSnapshot" {
				select {
				case called <- struct{}{}:
				default:
				}
			}
			return map[string]any{}
		})
		b := newBrowser(conn)
		p := &Page{b: b, SessionID: "s1"}
		b.pages["t1"] = p
		b.sessionTargets["s1"] = "t1"
		errCh := make(chan error, 1)
		go func() {
			_, err := p.HeapSnapshot(context.Background())
			errCh <- err
		}()
		select {
		case <-called:
		case <-time.After(3 * time.Second):
			t.Fatal("takeHeapSnapshot was not called")
		}
		p.setClosed()
		select {
		case err := <-errCh:
			if !errors.Is(err, ErrPageClosed) {
				t.Fatalf("HeapSnapshot err = %v, want ErrPageClosed", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("HeapSnapshot did not abort on page close")
		}
	})
}
