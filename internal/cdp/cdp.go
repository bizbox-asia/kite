// Package cdp implements the Chrome DevTools Protocol wire protocol over a
// WebSocket or a pair of OS pipes: request/response multiplexing, events and
// flattened session ids.
package cdp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Error is a protocol-level error returned by the browser.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data,omitempty"`
}

func (e *Error) Error() string {
	if e.Data != "" {
		return fmt.Sprintf("cdp %d: %s (%s)", e.Code, e.Message, e.Data)
	}
	return fmt.Sprintf("cdp %d: %s", e.Code, e.Message)
}

// Message is one JSON frame from the browser.
type Message struct {
	ID        int64           `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *Error          `json:"error,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

// Event is a protocol event (a message without an id).
type Event struct {
	Method    string
	Params    json.RawMessage
	SessionID string
}

type transport interface {
	Read() ([]byte, error)
	Write([]byte) error
	Close() error
}

// outMessage avoids double JSON marshaling on every CDP call.
type outMessage struct {
	ID        int64  `json:"id"`
	Method    string `json:"method"`
	Params    any    `json:"params,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
}

// Conn multiplexes CDP commands over one transport.
type Conn struct {
	t transport

	writeMu sync.Mutex

	mu           sync.Mutex
	nextID       int64
	pending      map[int64]chan *Message
	onEvent      atomic.Pointer[func(Event)]
	decodeErrors atomic.Uint64

	closeMu  sync.Mutex
	closeErr error
	closed   chan struct{}
}

const defaultMaxMessageBytes = 64 * 1024 * 1024

var msgChanPool = sync.Pool{
	New: func() any {
		return make(chan *Message, 1)
	},
}

func redactWSURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "[redacted]"
	}
	u.User = nil
	if u.RawQuery != "" {
		u.RawQuery = "redacted"
	}
	return u.String()
}

// Dial connects to a DevTools WebSocket (or http/https /json/version discovery) endpoint.
func Dial(ctx context.Context, wsURL string) (*Conn, error) {
	if u, err := url.Parse(wsURL); err == nil && (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) {
		resolved, rErr := resolveCDPWebSocketURL(ctx, wsURL)
		if rErr != nil {
			return nil, rErr
		}
		wsURL = resolved
	}
	d := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	ws, _, err := d.DialContext(ctx, wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", redactWSURL(wsURL), err)
	}
	ws.SetReadLimit(defaultMaxMessageBytes)
	return newConn(&wsTransport{ws: ws}), nil
}

func resolveCDPWebSocketURL(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	u.Path = "/json/version"
	u.RawQuery = ""
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	cli := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := cli.Do(req)
	if err != nil {
		return "", fmt.Errorf("cdp discovery %s: %w", redactWSURL(raw), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("cdp discovery %s: status %d", redactWSURL(raw), resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", err
	}
	var info struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return "", fmt.Errorf("cdp discovery parse: %w", err)
	}
	wu, err := url.Parse(info.WebSocketDebuggerURL)
	if err != nil || (!strings.EqualFold(wu.Scheme, "ws") && !strings.EqualFold(wu.Scheme, "wss")) {
		return "", fmt.Errorf("cdp discovery: invalid webSocketDebuggerUrl %q", info.WebSocketDebuggerURL)
	}
	return info.WebSocketDebuggerURL, nil
}

// NewPipe speaks CDP over a pair of pipes (NUL-delimited JSON), as used by
// Chrome's --remote-debugging-pipe / --remote-debugging-io-pipes.
func NewPipe(rw io.ReadWriteCloser) *Conn {
	return newConn(&pipeTransport{r: bufio.NewReader(rw), rw: rw, maxBytes: defaultMaxMessageBytes})
}

func newConn(t transport) *Conn {
	c := &Conn{
		t:       t,
		pending: map[int64]chan *Message{},
		closed:  make(chan struct{}),
	}
	go c.readLoop()
	return c
}

// OnEvent registers the event handler. It is called from the read loop, so it
// must not block and must not call back into Call.
func (c *Conn) OnEvent(fn func(Event)) {
	if fn == nil {
		c.onEvent.Store(nil)
		return
	}
	c.onEvent.Store(&fn)
}

// Call sends a command and decodes its result into result (when non-nil).
func (c *Conn) Call(ctx context.Context, sessionID, method string, params, result any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-c.closed:
		return c.err()
	default:
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
	}

	ch := msgChanPool.Get().(chan *Message)
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.pending[id] = ch
	c.mu.Unlock()

	b, err := json.Marshal(outMessage{ID: id, Method: method, Params: params, SessionID: sessionID})
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		msgChanPool.Put(ch)
		return err
	}

	if wt, ok := c.t.(interface{ SetWriteDeadline(time.Time) error }); ok {
		dl, has := ctx.Deadline()
		if !has {
			dl = time.Now().Add(30 * time.Second)
		}
		c.writeMu.Lock()
		if err = ctx.Err(); err == nil {
			_ = wt.SetWriteDeadline(dl)
			err = c.t.Write(b)
		}
		c.writeMu.Unlock()
	} else {
		writeDone := make(chan error, 1)
		go func() {
			c.writeMu.Lock()
			defer c.writeMu.Unlock()
			if err := ctx.Err(); err != nil {
				writeDone <- err
				return
			}
			writeDone <- c.t.Write(b)
		}()
		select {
		case err = <-writeDone:
		case <-ctx.Done():
			// Close the transport only when the write goroutine holds writeMu,
			// i.e. when it is inside (or committed to) t.Write and may be wedged.
			// If writeMu is free, the goroutine either finished or will observe
			// ctx.Err() before writing, so the connection can stay alive.
			select {
			case <-writeDone:
			default:
				if !c.writeMu.TryLock() {
					_ = c.Close()
				} else {
					c.writeMu.Unlock()
				}
			}
			c.mu.Lock()
			_, stillPending := c.pending[id]
			delete(c.pending, id)
			c.mu.Unlock()
			// Only recycle ch when readLoop can no longer pick it up; if it
			// already did, the channel may still receive a late message.
			if stillPending {
				msgChanPool.Put(ch)
			}
			return ctx.Err()
		case <-c.closed:
			c.mu.Lock()
			delete(c.pending, id)
			c.mu.Unlock()
			return c.err()
		}
	}
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		msgChanPool.Put(ch)
		return fmt.Errorf("write %s: %w", method, err)
	}

	select {
	case msg := <-ch:
		// readLoop already removed id from c.pending before sending.
		msgChanPool.Put(ch)
		if msg.Error != nil {
			return msg.Error
		}
		if result != nil && len(msg.Result) > 0 {
			if err := json.Unmarshal(msg.Result, result); err != nil {
				return fmt.Errorf("decode %s result: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return ctx.Err()
	case <-c.closed:
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return c.err()
	}
}

// Close closes the underlying transport.
func (c *Conn) Close() error {
	c.setErr(errors.New("connection closed"))
	return c.t.Close()
}

// Done returns a channel that is closed when the connection terminates.
func (c *Conn) Done() <-chan struct{} { return c.closed }

// Err returns the error that caused the connection to close, if any.
func (c *Conn) Err() error { return c.err() }

// DecodeErrors returns the number of malformed CDP frames ignored by readLoop.
func (c *Conn) DecodeErrors() uint64 { return c.decodeErrors.Load() }

func (c *Conn) readLoop() {
	defer close(c.closed)
	for {
		data, err := c.t.Read()
		if err != nil {
			c.setErr(err)
			return
		}
		var msg Message
		if err := json.Unmarshal(data, &msg); err != nil {
			c.decodeErrors.Add(1)
			continue
		}
		if msg.ID != 0 {
			c.mu.Lock()
			ch := c.pending[msg.ID]
			if ch != nil {
				delete(c.pending, msg.ID)
			}
			c.mu.Unlock()
			if ch != nil {
				ch <- &msg
			}
			continue
		}
		if fn := c.onEvent.Load(); fn != nil && msg.Method != "" {
			(*fn)(Event{Method: msg.Method, Params: msg.Params, SessionID: msg.SessionID})
		}
	}
}

func (c *Conn) setErr(err error) {
	c.closeMu.Lock()
	if c.closeErr == nil {
		c.closeErr = err
	}
	c.closeMu.Unlock()
}

func (c *Conn) err() error {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closeErr == nil {
		return errors.New("connection closed")
	}
	return c.closeErr
}

type wsTransport struct {
	ws *websocket.Conn
}

func (t *wsTransport) Read() ([]byte, error) {
	_, data, err := t.ws.ReadMessage()
	return data, err
}

func (t *wsTransport) Write(b []byte) error {
	return t.ws.WriteMessage(websocket.TextMessage, b)
}

func (t *wsTransport) SetWriteDeadline(d time.Time) error {
	return t.ws.SetWriteDeadline(d)
}

func (t *wsTransport) Close() error {
	_ = t.ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(200*time.Millisecond))
	return t.ws.Close()
}

// pipeTransport frames messages as JSON followed by one NUL byte, the format
// Chrome uses for --remote-debugging-pipe.
type pipeTransport struct {
	r        *bufio.Reader
	rw       io.ReadWriteCloser
	writeBuf []byte
	maxBytes int
}

func (t *pipeTransport) Read() ([]byte, error) {
	max := t.maxBytes
	if max <= 0 {
		max = defaultMaxMessageBytes
	}
	var out []byte
	for {
		chunk, err := t.r.ReadSlice(0)
		out = append(out, chunk...)
		if len(out) > max+1 {
			return nil, fmt.Errorf("cdp pipe frame exceeds %d bytes", max)
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			if len(out) > 0 && out[len(out)-1] == 0 {
				out = out[:len(out)-1]
			}
			return out, err
		}
	}
}

func (t *pipeTransport) Write(b []byte) error {
	// Caller holds Conn.writeMu.
	t.writeBuf = append(t.writeBuf[:0], b...)
	t.writeBuf = append(t.writeBuf, 0)
	_, err := t.rw.Write(t.writeBuf)
	return err
}

func (t *pipeTransport) Close() error { return t.rw.Close() }
