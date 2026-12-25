package cdp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type fakeTransport struct {
	mu       sync.Mutex
	written  [][]byte
	reqCh    chan []byte
	replyCh  chan []byte
	writeErr error
	closed   chan struct{}
	once     sync.Once
}

func newFakeTransport() *fakeTransport {
	return &fakeTransport{
		reqCh:   make(chan []byte, 256),
		replyCh: make(chan []byte, 256),
		closed:  make(chan struct{}),
	}
}

func (f *fakeTransport) Read() ([]byte, error) {
	select {
	case b := <-f.replyCh:
		return b, nil
	case <-f.closed:
		return nil, io.EOF
	}
}

func (f *fakeTransport) Write(b []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writeErr != nil {
		return f.writeErr
	}
	cp := append([]byte(nil), b...)
	f.written = append(f.written, cp)
	select {
	case f.reqCh <- cp:
	default:
	}
	return nil
}

func (f *fakeTransport) Close() error {
	f.once.Do(func() { close(f.closed) })
	return nil
}

func (f *fakeTransport) setWriteErr(err error) {
	f.mu.Lock()
	f.writeErr = err
	f.mu.Unlock()
}

func (f *fakeTransport) writeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.written)
}

func nextRequest(t *testing.T, f *fakeTransport) []byte {
	t.Helper()
	select {
	case b := <-f.reqCh:
		return b
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for request")
		return nil
	}
}

func TestCallMultiplex100(t *testing.T) {
	f := newFakeTransport()
	conn := newConn(f)
	defer conn.Close()

	go func() {
		var reqs []struct {
			ID     int64 `json:"id"`
			Params struct {
				I int `json:"i"`
			} `json:"params"`
		}
		for i := 0; i < 100; i++ {
			raw := <-f.reqCh
			var req struct {
				ID     int64 `json:"id"`
				Params struct {
					I int `json:"i"`
				} `json:"params"`
			}
			_ = json.Unmarshal(raw, &req)
			reqs = append(reqs, struct {
				ID     int64 `json:"id"`
				Params struct {
					I int `json:"i"`
				} `json:"params"`
			}{ID: req.ID, Params: req.Params})
		}
		for i := len(reqs) - 1; i >= 0; i-- {
			resp := fmt.Sprintf(`{"id":%d,"result":{"n":%d}}`, reqs[i].ID, reqs[i].Params.I)
			f.replyCh <- []byte(resp)
		}
	}()

	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var res struct {
				N int `json:"n"`
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err := conn.Call(ctx, "", "M", map[string]any{"i": i}, &res)
			if err != nil {
				errs <- fmt.Errorf("i=%d: %w", i, err)
				return
			}
			if res.N != i {
				errs <- fmt.Errorf("i=%d got n=%d", i, res.N)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestCallProtocolError(t *testing.T) {
	f := newFakeTransport()
	conn := newConn(f)
	defer conn.Close()

	cases := []struct {
		payload string
		want    string
	}{
		{`{"id":%d,"error":{"code":-32000,"message":"boom","data":"extra"}}`, "cdp -32000: boom (extra)"},
		{`{"id":%d,"error":{"code":-32000,"message":"boom"}}`, "cdp -32000: boom"},
	}
	for _, tc := range cases {
		done := make(chan error, 1)
		go func() {
			done <- conn.Call(context.Background(), "", "M", nil, nil)
		}()
		req := nextRequest(t, f)
		var m struct {
			ID int64 `json:"id"`
		}
		_ = json.Unmarshal(req, &m)
		f.replyCh <- []byte(fmt.Sprintf(tc.payload, m.ID))
		err := <-done
		var cdpErr *Error
		if !errors.As(err, &cdpErr) {
			t.Fatalf("err = %T %v, want *Error", err, err)
		}
		if cdpErr.Code != -32000 || cdpErr.Message != "boom" {
			t.Fatalf("err = %+v", cdpErr)
		}
		if err.Error() != tc.want {
			t.Fatalf("err.Error() = %q, want %q", err.Error(), tc.want)
		}
	}
}

func callWithResponse(t *testing.T, conn *Conn, f *fakeTransport, result any, resultJSON string) error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		done <- conn.Call(context.Background(), "", "M", nil, result)
	}()
	req := nextRequest(t, f)
	var m struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(req, &m)
	f.replyCh <- []byte(strings.Replace(resultJSON, "{ID}", fmt.Sprint(m.ID), 1))
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("Call did not return")
		return nil
	}
}

func TestCallDecode(t *testing.T) {
	f := newFakeTransport()
	conn := newConn(f)
	defer conn.Close()

	var bad struct {
		X int `json:"x"`
	}
	err := callWithResponse(t, conn, f, &bad, `{"id":{ID},"result":{"x":"not-a-number"}}`)
	if err == nil || !strings.Contains(err.Error(), "decode M result") {
		t.Fatalf("decode error = %v", err)
	}
	if err := callWithResponse(t, conn, f, nil, `{"id":{ID},"result":{"ok":true}}`); err != nil {
		t.Fatalf("nil result error = %v", err)
	}
	var empty struct {
		X int `json:"x"`
	}
	if err := callWithResponse(t, conn, f, &empty, `{"id":{ID}}`); err != nil || empty.X != 0 {
		t.Fatalf("missing result = %+v err=%v", empty, err)
	}
}

func TestEventDispatchAndMalformedFrames(t *testing.T) {
	f := newFakeTransport()
	conn := newConn(f)
	defer conn.Close()
	got := make(chan Event, 10)
	conn.OnEvent(func(e Event) { got <- e })

	f.replyCh <- []byte(`{"method":"Page.loadEventFired","params":{"timestamp":1.5},"sessionId":"S1"}`)
	select {
	case e := <-got:
		if e.Method != "Page.loadEventFired" || e.SessionID != "S1" || !strings.Contains(string(e.Params), "1.5") {
			t.Fatalf("event1 = %+v (%s)", e, e.Params)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("event1 timeout")
	}
	f.replyCh <- []byte(`{"method":"Runtime.consoleAPICalled","params":{"type":"log"}}`)
	select {
	case e := <-got:
		if e.Method != "Runtime.consoleAPICalled" || e.SessionID != "" {
			t.Fatalf("event2 = %+v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("event2 timeout")
	}
	f.replyCh <- []byte("not-json")
	f.replyCh <- []byte(`{"id":999,"result":{}}`)
	time.Sleep(50 * time.Millisecond)
	var res struct {
		OK bool `json:"ok"`
	}
	if err := callWithResponse(t, conn, f, &res, `{"id":{ID},"result":{"ok":true}}`); err != nil || !res.OK {
		t.Fatalf("call after malformed frames = %+v err=%v", res, err)
	}
	conn.OnEvent(nil)
	f.replyCh <- []byte(`{"method":"Page.afterNil"}`)
	select {
	case e := <-got:
		t.Fatalf("event delivered after OnEvent(nil): %+v", e)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestCloseUnblocksPending(t *testing.T) {
	f := newFakeTransport()
	conn := newConn(f)
	done := make(chan error, 1)
	go func() {
		done <- conn.Call(context.Background(), "", "M", nil, nil)
	}()
	nextRequest(t, f)
	start := time.Now()
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "connection closed") {
			t.Fatalf("pending call error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending call did not unblock")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("close took too long")
	}
	conn.mu.Lock()
	pending := len(conn.pending)
	conn.mu.Unlock()
	if pending != 0 {
		t.Fatalf("pending = %d, want 0", pending)
	}
	again := make(chan error, 1)
	go func() { again <- conn.Call(context.Background(), "", "M", nil, nil) }()
	select {
	case err := <-again:
		if err == nil || !strings.Contains(err.Error(), "connection closed") {
			t.Fatalf("call after close = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("call after close hung")
	}
}

func TestContextCancelCleanup(t *testing.T) {
	f := newFakeTransport()
	conn := newConn(f)
	defer conn.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- conn.Call(ctx, "", "M", nil, nil)
	}()
	nextRequest(t, f)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled call did not return")
	}
	conn.mu.Lock()
	pending := len(conn.pending)
	conn.mu.Unlock()
	if pending != 0 {
		t.Fatalf("pending = %d, want 0", pending)
	}
	var res struct {
		OK bool `json:"ok"`
	}
	if err := callWithResponse(t, conn, f, &res, `{"id":{ID},"result":{"ok":true}}`); err != nil || !res.OK {
		t.Fatalf("call after cancel = %+v err=%v", res, err)
	}
}

func TestWriteErrorCleanup(t *testing.T) {
	f := newFakeTransport()
	conn := newConn(f)
	defer conn.Close()
	f.setWriteErr(errors.New("write failed"))
	err := conn.Call(context.Background(), "", "M", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "write M") || !strings.Contains(err.Error(), "write failed") {
		t.Fatalf("write error = %v", err)
	}
	conn.mu.Lock()
	pending := len(conn.pending)
	conn.mu.Unlock()
	if pending != 0 {
		t.Fatalf("pending = %d, want 0", pending)
	}
	f.setWriteErr(nil)
	var res struct {
		OK bool `json:"ok"`
	}
	if err := callWithResponse(t, conn, f, &res, `{"id":{ID},"result":{"ok":true}}`); err != nil || !res.OK {
		t.Fatalf("call after write error = %+v err=%v", res, err)
	}
}

func TestMarshalErrorCleanup(t *testing.T) {
	f := newFakeTransport()
	conn := newConn(f)
	defer conn.Close()
	err := conn.Call(context.Background(), "", "M", make(chan int), nil)
	if err == nil {
		t.Fatal("marshal error expected")
	}
	conn.mu.Lock()
	pending := len(conn.pending)
	conn.mu.Unlock()
	if pending != 0 {
		t.Fatalf("pending = %d, want 0", pending)
	}
	if n := f.writeCount(); n != 0 {
		t.Fatalf("writes = %d, want 0", n)
	}
}

func TestPipeFraming(t *testing.T) {
	connSide, remote := net.Pipe()
	conn := NewPipe(connSide)
	remoteR := bufio.NewReader(remote)

	readReq := func() (id int64, raw []byte) {
		t.Helper()
		b, err := remoteR.ReadBytes(0)
		if err != nil {
			t.Fatalf("read request: %v", err)
		}
		if len(b) == 0 || b[len(b)-1] != 0 {
			t.Fatalf("request not NUL-terminated: %q", b)
		}
		if !json.Valid(b[:len(b)-1]) {
			t.Fatalf("request not valid JSON: %q", b[:len(b)-1])
		}
		var m struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(b[:len(b)-1], &m); err != nil {
			t.Fatal(err)
		}
		return m.ID, b[:len(b)-1]
	}

	// (a) Two replies written as one NUL-separated chunk (and split arbitrarily).
	done1 := make(chan error, 1)
	done2 := make(chan error, 1)
	go func() {
		var res struct {
			N int `json:"n"`
		}
		err := conn.Call(context.Background(), "", "A", nil, &res)
		if err == nil && res.N != 1 {
			err = fmt.Errorf("n=%d", res.N)
		}
		done1 <- err
	}()
	id1, _ := readReq()
	go func() {
		var res struct {
			N int `json:"n"`
		}
		err := conn.Call(context.Background(), "", "B", nil, &res)
		if err == nil && res.N != 2 {
			err = fmt.Errorf("n=%d", res.N)
		}
		done2 <- err
	}()
	id2, _ := readReq()
	chunk := []byte(fmt.Sprintf(`{"id":%d,"result":{"n":1}}`+"\x00"+`{"id":%d,"result":{"n":2}}`+"\x00", id1, id2))
	if _, err := remote.Write(chunk[:17]); err != nil {
		t.Fatal(err)
	}
	if _, err := remote.Write(chunk[17:]); err != nil {
		t.Fatal(err)
	}
	if err := <-done1; err != nil {
		t.Fatal(err)
	}
	if err := <-done2; err != nil {
		t.Fatal(err)
	}

	// (b) Request bytes end with NUL and decode as JSON with method/id.
	done3 := make(chan error, 1)
	go func() {
		done3 <- conn.Call(context.Background(), "S1", "Ping", map[string]any{"x": 1}, nil)
	}()
	id3, raw3 := readReq()
	var req3 struct {
		ID        int64          `json:"id"`
		Method    string         `json:"method"`
		SessionID string         `json:"sessionId"`
		Params    map[string]any `json:"params"`
	}
	if err := json.Unmarshal(raw3, &req3); err != nil {
		t.Fatal(err)
	}
	if req3.ID == 0 || req3.Method != "Ping" || req3.SessionID != "S1" || req3.Params["x"] != float64(1) {
		t.Fatalf("request3 = %+v", req3)
	}
	if _, err := remote.Write([]byte(fmt.Sprintf(`{"id":%d,"result":{}}`+"\x00", id3))); err != nil {
		t.Fatal(err)
	}
	if err := <-done3; err != nil {
		t.Fatal(err)
	}

	// (c) 4 MiB frame survives read/write.
	const bigSize = 4 * 1024 * 1024
	done4 := make(chan error, 1)
	var bigGot string
	go func() {
		var res struct {
			S string `json:"s"`
		}
		err := conn.Call(context.Background(), "", "Big", nil, &res)
		bigGot = res.S
		done4 <- err
	}()
	id4, _ := readReq()
	go func() {
		reply := []byte(fmt.Sprintf(`{"id":%d,"result":{"s":"%s"}}`+"\x00", id4, strings.Repeat("a", bigSize)))
		_, _ = remote.Write(reply)
	}()
	if err := <-done4; err != nil {
		t.Fatal(err)
	}
	if len(bigGot) != bigSize {
		t.Fatalf("big frame len = %d, want %d", len(bigGot), bigSize)
	}

	// (d) Close closes the underlying pipe.
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := connSide.Write([]byte("x")); err == nil {
		t.Fatal("write after Close should fail")
	}
	_ = remote.Close()
}

func TestDialAndWebSocketTransport(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			_, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			var m struct {
				ID int64 `json:"id"`
			}
			if json.Unmarshal(data, &m) != nil {
				continue
			}
			_ = ws.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf(`{"id":%d,"result":{"ok":true}}`, m.ID)))
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/devtools/browser/x"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := Dial(ctx, wsURL)
	if err != nil {
		t.Fatal(err)
	}
	var res struct {
		OK bool `json:"ok"`
	}
	if err := conn.Call(ctx, "", "Test", nil, &res); err != nil || !res.OK {
		t.Fatalf("call over websocket = %+v err=%v", res, err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Dial(ctx, "not-a-url"); err == nil || !strings.Contains(err.Error(), "dial") {
		t.Fatalf("bad url dial err = %v", err)
	}
	if _, err := Dial(ctx, "ws://127.0.0.1:1/devtools/browser/x"); err == nil || !strings.Contains(err.Error(), "dial") {
		t.Fatalf("refused dial err = %v", err)
	}
	canceled, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if _, err := Dial(canceled, wsURL); err == nil {
		t.Fatal("canceled dial should fail")
	}
}

type memRW struct {
	r io.Reader
	w bytes.Buffer
}

func (m *memRW) Read(b []byte) (int, error)  { return m.r.Read(b) }
func (m *memRW) Write(b []byte) (int, error) { return m.w.Write(b) }
func (m *memRW) Close() error                { return nil }

func FuzzPipeRead(f *testing.F) {
	f.Add([]byte("\x00"))
	f.Add([]byte("{}"))
	f.Add([]byte("{\"id\":1}\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		c := NewPipe(&memRW{r: bytes.NewReader(data)})
		select {
		case <-c.closed:
		case <-time.After(2 * time.Second):
			t.Fatal("read loop did not finish")
		}
		_ = c.Close()
	})
}

type blockingWriteTransport struct {
	block   chan struct{}
	written atomic.Int32
	closed  chan struct{}
}

func (b *blockingWriteTransport) Read() ([]byte, error) {
	<-b.closed
	return nil, errors.New("closed")
}

func (b *blockingWriteTransport) Write([]byte) error {
	b.written.Add(1)
	<-b.block
	return nil
}

func (b *blockingWriteTransport) Close() error {
	select {
	case <-b.closed:
	default:
		close(b.closed)
	}
	return nil
}

func TestCallPreCancelledContext(t *testing.T) {
	tr := &blockingWriteTransport{block: make(chan struct{}), closed: make(chan struct{})}
	defer close(tr.block)
	c := newConn(tr)
	defer func() { _ = c.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Call(ctx, "", "Page.navigate", nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("Call(cancelled) = %v, want context.Canceled", err)
	}
	if tr.written.Load() != 0 {
		t.Fatalf("expected 0 writes on pre-cancelled context, got %d", tr.written.Load())
	}
}

func TestCallContextAwareBlockedWrite(t *testing.T) {
	tr := &blockingWriteTransport{block: make(chan struct{}), closed: make(chan struct{})}
	defer close(tr.block)
	c := newConn(tr)
	defer func() { _ = c.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := c.Call(ctx, "", "Page.navigate", nil, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Call(blocked write) = %v, want context.DeadlineExceeded", err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("Call(blocked write) took too long: %v", time.Since(start))
	}
}
