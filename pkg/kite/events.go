package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"
)

const (
	eventCap             = 200
	maxEventLogBodyBytes = 16 * 1024 * 1024
)

// ConsoleEntry is one captured console message.
type ConsoleEntry struct {
	Seq   int64  `json:"seq,omitempty"`
	Type  string `json:"type"`
	Level string `json:"level,omitempty"`
	Text  string `json:"text"`
	// SessionID is the CDP session that produced the message.
	SessionID string `json:"sessionId,omitempty"`
	// TargetID is the page target id when the session belongs to a page.
	TargetID string `json:"targetId,omitempty"`
	// Optional source metadata from Runtime.consoleAPICalled.
	Timestamp float64  `json:"timestamp,omitempty"`
	URL       string   `json:"url,omitempty"`
	Line      int      `json:"line,omitempty"`
	Column    int      `json:"column,omitempty"`
	Stack     string   `json:"stack,omitempty"`
	Args      []string `json:"args,omitempty"`
}

// RedirectHop describes one redirect that preceded the final request.
type RedirectHop struct {
	URL        string `json:"url"`
	Method     string `json:"method,omitempty"`
	Status     int    `json:"status,omitempty"`
	StatusText string `json:"statusText,omitempty"`
}

// ResourceTiming is the CDP ResourceTiming payload with a derived WaitMs.
type ResourceTiming struct {
	RequestTime       float64 `json:"requestTime"`
	ProxyStart        float64 `json:"proxyStart"`
	ProxyEnd          float64 `json:"proxyEnd"`
	DNSStart          float64 `json:"dnsStart"`
	DNSEnd            float64 `json:"dnsEnd"`
	ConnectStart      float64 `json:"connectStart"`
	ConnectEnd        float64 `json:"connectEnd"`
	SSLStart          float64 `json:"sslStart"`
	SSLEnd            float64 `json:"sslEnd"`
	SendStart         float64 `json:"sendStart"`
	SendEnd           float64 `json:"sendEnd"`
	ReceiveHeadersEnd float64 `json:"receiveHeadersEnd"`
	WaitMs            float64 `json:"waitMs"`
}

// NetworkEntry is one captured network request.
type NetworkEntry struct {
	Seq          int64  `json:"seq,omitempty"`
	ID           string `json:"id"`
	Method       string `json:"method,omitempty"`
	URL          string `json:"url,omitempty"`
	Status       int    `json:"status,omitempty"`
	ResourceType string `json:"resourceType,omitempty"`
	Failed       string `json:"failed,omitempty"`
	// SessionID is the CDP session that produced the event.
	SessionID string `json:"sessionId,omitempty"`
	// TargetID is the page target id when the session belongs to a page.
	TargetID string `json:"targetId,omitempty"`
	// RequestHeaders and ResponseHeaders are captured with every request.
	RequestHeaders  map[string]string `json:"requestHeaders,omitempty"`
	ResponseHeaders map[string]string `json:"responseHeaders,omitempty"`
	// MimeType is the response mime type.
	MimeType string `json:"mimeType,omitempty"`
	// Body is filled on demand by NetworkRequestBody or opt-in eager capture.
	Body              string `json:"body,omitempty"`
	BodyBase64        bool   `json:"bodyBase64,omitempty"`
	BodySize          int    `json:"bodySize,omitempty"`
	BodyTruncated     bool   `json:"bodyTruncated,omitempty"`
	BodyCaptureStatus string `json:"bodyCaptureStatus,omitempty"`

	StartedAt         float64         `json:"startedAt,omitempty"`
	WallTime          float64         `json:"wallTime,omitempty"`
	FinishedAt        float64         `json:"finishedAt,omitempty"`
	DurationMs        float64         `json:"durationMs,omitempty"`
	StatusText        string          `json:"statusText,omitempty"`
	Protocol          string          `json:"protocol,omitempty"`
	RemoteIP          string          `json:"remoteIP,omitempty"`
	RemotePort        int             `json:"remotePort,omitempty"`
	PostData          string          `json:"postData,omitempty"`
	PostDataMime      string          `json:"postDataMime,omitempty"`
	EncodedDataLength float64         `json:"encodedDataLength,omitempty"`
	FromCache         bool            `json:"fromCache,omitempty"`
	BlockedReason     string          `json:"blockedReason,omitempty"`
	Canceled          bool            `json:"canceled,omitempty"`
	Redirects         []RedirectHop   `json:"redirects,omitempty"`
	Timings           *ResourceTiming `json:"timings,omitempty"`
	FrameID           string          `json:"frameId,omitempty"`
	LoaderID          string          `json:"loaderId,omitempty"`
}

// WebSocketFrame is one captured WebSocket frame.
type WebSocketFrame struct {
	Seq       int64   `json:"seq,omitempty"`
	RequestID string  `json:"requestId"`
	URL       string  `json:"url,omitempty"`
	Direction string  `json:"direction"`
	Opcode    int     `json:"opcode,omitempty"`
	Payload   string  `json:"payload,omitempty"`
	Timestamp float64 `json:"timestamp,omitempty"`
	SessionID string  `json:"sessionId,omitempty"`
	TargetID  string  `json:"targetId,omitempty"`
}

// EventLog keeps the most recent console messages, page errors, network
// requests, and WebSocket frames. All live in fixed-capacity ring buffers, so
// inserting at capacity is O(1) with bounded memory.
type EventLog struct {
	mu          sync.Mutex
	seqCounter  int64
	console     []ConsoleEntry
	consoleHead int
	errors      []PageError
	errorHead   int
	network     []NetworkEntry
	head        int
	byID        map[string]int
	ws          []WebSocketFrame
	wsHead      int
	wsURLs      map[string]string
	wsURLOrder  []string
	dialogs     []DialogEvent
	dialogHead  int
	active      map[string]string // requestID -> sessionID
	inflight    int
	bodyBytes   int
}

// NewEventLog returns an empty log.
func NewEventLog() *EventLog {
	return &EventLog{
		console: make([]ConsoleEntry, 0, eventCap),
		errors:  make([]PageError, 0, eventCap),
		network: make([]NetworkEntry, 0, eventCap),
		byID:    make(map[string]int, eventCap),
	}
}

// AddConsole appends a console entry, keeping the last eventCap.
func (l *EventLog) AddConsole(e ConsoleEntry) {
	l.mu.Lock()
	l.seqCounter++
	e.Seq = l.seqCounter
	if len(l.console) < eventCap {
		l.console = append(l.console, e)
		l.mu.Unlock()
		return
	}
	l.console[l.consoleHead] = e
	l.consoleHead = (l.consoleHead + 1) % eventCap
	l.mu.Unlock()
}

// filterSince filters a ring buffer in chronological order under the caller's
// lock, keeping entries with Seq > seq (all entries when seq <= 0).
func filterSince[T any](items []T, head, capN int, seq int64, seqOf func(T) int64) []T {
	out := make([]T, 0, len(items))
	n := len(items)
	if n < capN {
		for _, it := range items {
			if seq <= 0 || seqOf(it) > seq {
				out = append(out, it)
			}
		}
		return out
	}
	for k := 0; k < n; k++ {
		it := items[(head+k)%n]
		if seq <= 0 || seqOf(it) > seq {
			out = append(out, it)
		}
	}
	return out
}

// ConsoleSince returns console entries with Seq > seq.
func (l *EventLog) ConsoleSince(seq int64) []ConsoleEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return filterSince(l.console, l.consoleHead, eventCap, seq, func(e ConsoleEntry) int64 { return e.Seq })
}

// Console returns a copy of the captured console entries in chronological order.
func (l *EventLog) Console() []ConsoleEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]ConsoleEntry, 0, len(l.console))
	if len(l.console) < eventCap {
		return append(out, l.console...)
	}
	out = append(out, l.console[l.consoleHead:]...)
	out = append(out, l.console[:l.consoleHead]...)
	return out
}

func mergeNetworkEntry(cur *NetworkEntry, e NetworkEntry) {
	if e.Method != "" {
		cur.Method = e.Method
	}
	if e.URL != "" {
		cur.URL = e.URL
	}
	if e.Status != 0 {
		cur.Status = e.Status
	}
	if e.ResourceType != "" {
		cur.ResourceType = e.ResourceType
	}
	if e.Failed != "" {
		cur.Failed = e.Failed
	}
	if e.SessionID != "" {
		cur.SessionID = e.SessionID
	}
	if e.TargetID != "" {
		cur.TargetID = e.TargetID
	}
	if e.RequestHeaders != nil {
		cur.RequestHeaders = e.RequestHeaders
	}
	if e.ResponseHeaders != nil {
		cur.ResponseHeaders = e.ResponseHeaders
	}
	if e.MimeType != "" {
		cur.MimeType = e.MimeType
	}
	if e.Body != "" {
		cur.Body = e.Body
	}
	if e.BodyBase64 {
		cur.BodyBase64 = true
	}
	if e.BodySize != 0 {
		cur.BodySize = e.BodySize
	}
	if e.BodyTruncated {
		cur.BodyTruncated = true
	}
	if e.BodyCaptureStatus != "" {
		cur.BodyCaptureStatus = e.BodyCaptureStatus
	}
	if cur.StartedAt == 0 && e.StartedAt != 0 {
		cur.StartedAt = e.StartedAt
	}
	if cur.WallTime == 0 && e.WallTime != 0 {
		cur.WallTime = e.WallTime
	}
	if e.FinishedAt != 0 {
		cur.FinishedAt = e.FinishedAt
	}
	if e.DurationMs != 0 {
		cur.DurationMs = e.DurationMs
	}
	if e.StatusText != "" {
		cur.StatusText = e.StatusText
	}
	if e.Protocol != "" {
		cur.Protocol = e.Protocol
	}
	if e.RemoteIP != "" {
		cur.RemoteIP = e.RemoteIP
	}
	if e.RemotePort != 0 {
		cur.RemotePort = e.RemotePort
	}
	if e.PostData != "" {
		cur.PostData = e.PostData
	}
	if e.PostDataMime != "" {
		cur.PostDataMime = e.PostDataMime
	}
	if e.EncodedDataLength != 0 {
		cur.EncodedDataLength = e.EncodedDataLength
	}
	if e.FromCache {
		cur.FromCache = true
	}
	if e.BlockedReason != "" {
		cur.BlockedReason = e.BlockedReason
	}
	if e.Canceled {
		cur.Canceled = true
	}
	if len(e.Redirects) > 0 {
		updated := make([]RedirectHop, len(cur.Redirects), len(cur.Redirects)+len(e.Redirects))
		copy(updated, cur.Redirects)
		for _, h := range e.Redirects {
			if h.Method == "" {
				h.Method = cur.Method
			}
			updated = append(updated, h)
		}
		cur.Redirects = updated
	}
	if e.Timings != nil {
		cur.Timings = e.Timings
	}
	if e.FrameID != "" {
		cur.FrameID = e.FrameID
	}
	if e.LoaderID != "" {
		cur.LoaderID = e.LoaderID
	}
	if cur.FinishedAt > 0 && cur.StartedAt > 0 {
		cur.DurationMs = (cur.FinishedAt - cur.StartedAt) * 1000
	}
}

// UpsertRequest inserts or merges a network entry by request id.
func (l *EventLog) UpsertRequest(e NetworkEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byID == nil {
		l.byID = make(map[string]int, eventCap)
	}
	if i, ok := l.byID[e.ID]; ok {
		cur := &l.network[i]
		before := *cur
		oldBody := len(cur.Body)
		mergeNetworkEntry(cur, e)
		l.bodyBytes += len(cur.Body) - oldBody
		if !reflect.DeepEqual(before, *cur) {
			l.seqCounter++
			cur.Seq = l.seqCounter
		}
		l.enforceBodyBudgetLocked()
		return
	}
	l.seqCounter++
	e.Seq = l.seqCounter
	if len(l.network) < eventCap {
		l.byID[e.ID] = len(l.network)
		l.network = append(l.network, e)
		l.bodyBytes += len(e.Body)
		l.enforceBodyBudgetLocked()
		return
	}
	oldID := l.network[l.head].ID
	l.bodyBytes -= len(l.network[l.head].Body)
	delete(l.byID, oldID)
	l.network[l.head] = e
	l.bodyBytes += len(e.Body)
	l.byID[e.ID] = l.head
	l.head++
	if l.head == eventCap {
		l.head = 0
	}
	l.enforceBodyBudgetLocked()
}

func (l *EventLog) enforceBodyBudgetLocked() {
	total := l.bodyBytes
	if total <= maxEventLogBodyBytes {
		return
	}
	n := len(l.network)
	start := 0
	if n == eventCap {
		start = l.head
	}
	for k := 0; k < n && total > maxEventLogBodyBytes; k++ {
		idx := (start + k) % n
		if len(l.network[idx].Body) > 0 {
			total -= len(l.network[idx].Body)
			l.network[idx].Body = ""
			l.network[idx].BodyBase64 = false
			l.network[idx].BodyCaptureStatus = "evicted"
			l.seqCounter++
			l.network[idx].Seq = l.seqCounter
		}
	}
	l.bodyBytes = total
}

// Network returns the captured requests in chronological order.
func (l *EventLog) Network() []NetworkEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]NetworkEntry, 0, len(l.network))
	if len(l.network) < eventCap {
		return append(out, l.network...)
	}
	out = append(out, l.network[l.head:]...)
	out = append(out, l.network[:l.head]...)
	return out
}

// NetworkByID returns one captured request.
func (l *EventLog) NetworkByID(id string) (NetworkEntry, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, ok := l.byID[id]
	if !ok {
		return NetworkEntry{}, false
	}
	return l.network[i], true
}

// NetworkSince returns network entries with Seq > seq.
func (l *EventLog) NetworkSince(seq int64) []NetworkEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return filterSince(l.network, l.head, eventCap, seq, func(e NetworkEntry) int64 { return e.Seq })
}

// Reset clears captured console, error, network, WebSocket, and dialog entries.
func (l *EventLog) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clearLocked()
}

// TakeConsole atomically returns console messages and page errors with Seq > sinceSeq, optionally clearing only console/error buffers.
func (l *EventLog) TakeConsole(sinceSeq int64, clear bool) ([]ConsoleEntry, []PageError, int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	msgs := filterSince(l.console, l.consoleHead, eventCap, sinceSeq, func(c ConsoleEntry) int64 { return c.Seq })
	errs := filterSince(l.errors, l.errorHead, eventCap, sinceSeq, func(e PageError) int64 { return e.Seq })
	seq := l.seqCounter
	if clear {
		l.console = l.console[:0]
		l.consoleHead = 0
		l.errors = l.errors[:0]
		l.errorHead = 0
	}
	return msgs, errs, seq
}

// TakeNetwork atomically returns HTTP and WebSocket entries with Seq > sinceSeq, optionally clearing only requested streams.
func (l *EventLog) TakeNetwork(sinceSeq int64, clearHTTP, clearWS bool) ([]NetworkEntry, []WebSocketFrame, int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	httpEntries := filterSince(l.network, l.head, eventCap, sinceSeq, func(e NetworkEntry) int64 { return e.Seq })
	wsFrames := filterSince(l.ws, l.wsHead, eventCap, sinceSeq, func(w WebSocketFrame) int64 { return w.Seq })
	seq := l.seqCounter
	if clearHTTP {
		l.network = l.network[:0]
		l.head = 0
		l.byID = make(map[string]int, eventCap)
		l.bodyBytes = 0
	}
	if clearWS {
		l.ws = l.ws[:0]
		l.wsHead = 0
		l.wsURLs = nil
		l.wsURLOrder = nil
	}
	return httpEntries, wsFrames, seq
}

func (l *EventLog) clearLocked() {
	l.console = l.console[:0]
	l.consoleHead = 0
	l.errors = l.errors[:0]
	l.errorHead = 0
	l.network = l.network[:0]
	l.head = 0
	l.byID = make(map[string]int, eventCap)
	l.ws = l.ws[:0]
	l.wsHead = 0
	l.wsURLs = nil
	l.wsURLOrder = nil
	l.dialogs = l.dialogs[:0]
	l.dialogHead = 0
	l.bodyBytes = 0
}

// AddDialog appends a JavaScript dialog event with a unified sequence number.
func (l *EventLog) AddDialog(e DialogEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seqCounter++
	e.Seq = l.seqCounter
	if l.dialogs == nil {
		l.dialogs = make([]DialogEvent, 0, eventCap)
	}
	if len(l.dialogs) < eventCap {
		l.dialogs = append(l.dialogs, e)
		return
	}
	l.dialogs[l.dialogHead] = e
	l.dialogHead = (l.dialogHead + 1) % eventCap
}

// Dialogs returns captured dialog events in chronological order.
func (l *EventLog) Dialogs() []DialogEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]DialogEvent, 0, len(l.dialogs))
	if len(l.dialogs) < eventCap {
		return append(out, l.dialogs...)
	}
	out = append(out, l.dialogs[l.dialogHead:]...)
	out = append(out, l.dialogs[:l.dialogHead]...)
	return out
}

// DialogsSince returns dialog events with Seq > seq.
func (l *EventLog) DialogsSince(seq int64) []DialogEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return filterSince(l.dialogs, l.dialogHead, eventCap, seq, func(e DialogEvent) int64 { return e.Seq })
}

// RecordWSCreated records a WebSocket URL for requestId.
func (l *EventLog) RecordWSCreated(sessionID, targetID string, raw json.RawMessage) {
	var e struct {
		RequestID string `json:"requestId"`
		URL       string `json:"url"`
	}
	if json.Unmarshal(raw, &e) != nil || e.RequestID == "" {
		return
	}
	l.mu.Lock()
	if l.wsURLs == nil {
		l.wsURLs = map[string]string{}
	}
	if _, exists := l.wsURLs[e.RequestID]; !exists {
		if len(l.wsURLOrder) >= eventCap*2 {
			oldest := l.wsURLOrder[0]
			l.wsURLOrder = l.wsURLOrder[1:]
			delete(l.wsURLs, oldest)
		}
		l.wsURLOrder = append(l.wsURLOrder, e.RequestID)
	}
	l.wsURLs[e.RequestID] = e.URL
	l.mu.Unlock()
}

// RecordWSFrame records a sent or received WebSocket frame.
func (l *EventLog) RecordWSFrame(sessionID, targetID, direction string, raw json.RawMessage) {
	var e struct {
		RequestID string  `json:"requestId"`
		Timestamp float64 `json:"timestamp"`
		Response  struct {
			Opcode      int    `json:"opcode"`
			PayloadData string `json:"payloadData"`
		} `json:"response"`
	}
	if json.Unmarshal(raw, &e) != nil || e.RequestID == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seqCounter++
	frame := WebSocketFrame{
		Seq:       l.seqCounter,
		RequestID: e.RequestID,
		URL:       l.wsURLs[e.RequestID],
		Direction: direction,
		Opcode:    e.Response.Opcode,
		Payload:   e.Response.PayloadData,
		Timestamp: e.Timestamp,
		SessionID: sessionID,
		TargetID:  targetID,
	}
	if len(l.ws) < eventCap {
		l.ws = append(l.ws, frame)
		return
	}
	l.ws[l.wsHead] = frame
	l.wsHead = (l.wsHead + 1) % eventCap
}

// WebSockets returns captured WebSocket frames in chronological order.
func (l *EventLog) WebSockets() []WebSocketFrame {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]WebSocketFrame, 0, len(l.ws))
	if len(l.ws) < eventCap {
		return append(out, l.ws...)
	}
	out = append(out, l.ws[l.wsHead:]...)
	out = append(out, l.ws[:l.wsHead]...)
	return out
}

// TrackRequest counts a request as in flight until FinishRequest.
func (l *EventLog) TrackRequest(id string) {
	l.TrackRequestSession(id, "")
}

// TrackRequestSession counts a request as in flight for sessionID until FinishRequest.
func (l *EventLog) TrackRequestSession(id, sessionID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active == nil {
		l.active = map[string]string{}
	}
	if _, exists := l.active[id]; !exists {
		l.active[id] = sessionID
		l.inflight++
	}
}

// FinishRequest marks a tracked request as no longer in flight.
func (l *EventLog) FinishRequest(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, exists := l.active[id]; exists {
		delete(l.active, id)
		l.inflight--
	}
}

// Inflight returns the number of requests currently in flight.
func (l *EventLog) Inflight() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inflight
}

// InflightForSession returns the number of requests in flight for sessionID
// (or all sessions if sessionID is empty).
func (l *EventLog) InflightForSession(sessionID string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if sessionID == "" {
		return l.inflight
	}
	n := 0
	for _, sid := range l.active {
		if sid == sessionID {
			n++
		}
	}
	return n
}

// ClearSessionInflight removes any in-flight requests associated with sessionID
// (for example when a target/tab closes or crashes).
func (l *EventLog) ClearSessionInflight(sessionID string) {
	if sessionID == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, sid := range l.active {
		if sid == sessionID {
			delete(l.active, id)
			l.inflight--
		}
	}
}

func parseConsole(raw json.RawMessage) ConsoleEntry {
	var e struct {
		Type       string  `json:"type"`
		Timestamp  float64 `json:"timestamp"`
		StackTrace *struct {
			CallFrames []struct {
				URL          string `json:"url"`
				LineNumber   int    `json:"lineNumber"`
				ColumnNumber int    `json:"columnNumber"`
				FunctionName string `json:"functionName"`
			} `json:"callFrames"`
		} `json:"stackTrace"`
		Args []struct {
			Value       json.RawMessage `json:"value"`
			Description string          `json:"description"`
		} `json:"args"`
	}
	_ = json.Unmarshal(raw, &e)
	parts := make([]string, 0, len(e.Args))
	for _, a := range e.Args {
		parts = append(parts, argText(a.Value, a.Description))
	}
	entry := ConsoleEntry{
		Type:      e.Type,
		Level:     normalizeConsoleLevel(e.Type),
		Text:      strings.Join(parts, " "),
		Timestamp: e.Timestamp,
		Args:      parts,
	}
	if e.StackTrace != nil && len(e.StackTrace.CallFrames) > 0 {
		f := e.StackTrace.CallFrames[0]
		entry.URL = f.URL
		entry.Line = f.LineNumber + 1
		entry.Column = f.ColumnNumber + 1
		var frames []string
		for _, cf := range e.StackTrace.CallFrames {
			name := cf.FunctionName
			if name == "" {
				name = "<anonymous>"
			}
			frames = append(frames, "    at "+name+" ("+cf.URL+")")
		}
		entry.Stack = strings.Join(frames, "\n")
	}
	return entry
}

func argText(value json.RawMessage, desc string) string {
	if len(value) == 0 || string(value) == "null" {
		return desc
	}
	var s string
	if err := json.Unmarshal(value, &s); err == nil {
		return s
	}
	return strings.TrimSpace(string(value))
}

func isTextLikeMIME(mime string) bool {
	m := strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	if m == "" {
		return false
	}
	if strings.HasPrefix(m, "text/") {
		return true
	}
	switch m {
	case "application/json", "application/javascript", "application/x-javascript",
		"application/xml", "application/xhtml+xml", "application/x-www-form-urlencoded",
		"image/svg+xml":
		return true
	}
	return strings.HasSuffix(m, "+json") || strings.HasSuffix(m, "+xml")
}

func normalizeConsoleLevel(t string) string {
	switch strings.ToLower(t) {
	case "error", "assert":
		return "error"
	case "warning", "warn":
		return "warn"
	case "info":
		return "info"
	case "debug":
		return "debug"
	default:
		return "log"
	}
}

func headerValue(headers map[string]string, name string) string {
	for k, v := range headers {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

func parseRequestWillBeSent(raw json.RawMessage) NetworkEntry {
	var e struct {
		RequestID string  `json:"requestId"`
		Type      string  `json:"type"`
		Timestamp float64 `json:"timestamp"`
		WallTime  float64 `json:"wallTime"`
		FrameID   string  `json:"frameId"`
		LoaderID  string  `json:"loaderId"`
		Request   struct {
			Method   string            `json:"method"`
			URL      string            `json:"url"`
			Headers  map[string]string `json:"headers"`
			PostData string            `json:"postData"`
		} `json:"request"`
		RedirectResponse *struct {
			URL        string `json:"url"`
			Status     int    `json:"status"`
			StatusText string `json:"statusText"`
		} `json:"redirectResponse"`
	}
	_ = json.Unmarshal(raw, &e)
	entry := NetworkEntry{
		ID:             e.RequestID,
		Method:         e.Request.Method,
		URL:            e.Request.URL,
		ResourceType:   e.Type,
		RequestHeaders: e.Request.Headers,
		StartedAt:      e.Timestamp,
		WallTime:       e.WallTime,
		PostData:       e.Request.PostData,
		PostDataMime:   headerValue(e.Request.Headers, "Content-Type"),
		FrameID:        e.FrameID,
		LoaderID:       e.LoaderID,
	}
	if e.RedirectResponse != nil {
		entry.Redirects = []RedirectHop{{
			URL:        e.RedirectResponse.URL,
			Status:     e.RedirectResponse.Status,
			StatusText: e.RedirectResponse.StatusText,
		}}
	}
	return entry
}

func parseResponseReceived(raw json.RawMessage) NetworkEntry {
	var e struct {
		RequestID string `json:"requestId"`
		Type      string `json:"type"`
		Response  struct {
			Status            int               `json:"status"`
			StatusText        string            `json:"statusText"`
			URL               string            `json:"url"`
			MimeType          string            `json:"mimeType"`
			Headers           map[string]string `json:"headers"`
			Protocol          string            `json:"protocol"`
			RemoteIPAddress   string            `json:"remoteIPAddress"`
			RemotePort        int               `json:"remotePort"`
			EncodedDataLength float64           `json:"encodedDataLength"`
			FromDiskCache     bool              `json:"fromDiskCache"`
			FromServiceWorker bool              `json:"fromServiceWorker"`
			Timing            *struct {
				RequestTime       float64 `json:"requestTime"`
				ProxyStart        float64 `json:"proxyStart"`
				ProxyEnd          float64 `json:"proxyEnd"`
				DNSStart          float64 `json:"dnsStart"`
				DNSEnd            float64 `json:"dnsEnd"`
				ConnectStart      float64 `json:"connectStart"`
				ConnectEnd        float64 `json:"connectEnd"`
				SSLStart          float64 `json:"sslStart"`
				SSLEnd            float64 `json:"sslEnd"`
				SendStart         float64 `json:"sendStart"`
				SendEnd           float64 `json:"sendEnd"`
				ReceiveHeadersEnd float64 `json:"receiveHeadersEnd"`
			} `json:"timing"`
		} `json:"response"`
	}
	_ = json.Unmarshal(raw, &e)
	r := e.Response
	entry := NetworkEntry{
		ID:                e.RequestID,
		Status:            r.Status,
		StatusText:        r.StatusText,
		URL:               r.URL,
		MimeType:          r.MimeType,
		ResponseHeaders:   r.Headers,
		Protocol:          r.Protocol,
		RemoteIP:          r.RemoteIPAddress,
		RemotePort:        r.RemotePort,
		EncodedDataLength: r.EncodedDataLength,
		FromCache:         r.FromDiskCache || r.FromServiceWorker,
	}
	if r.Timing != nil {
		wait := r.Timing.ReceiveHeadersEnd - r.Timing.SendEnd
		if wait < 0 {
			wait = 0
		}
		entry.Timings = &ResourceTiming{
			RequestTime:       r.Timing.RequestTime,
			ProxyStart:        r.Timing.ProxyStart,
			ProxyEnd:          r.Timing.ProxyEnd,
			DNSStart:          r.Timing.DNSStart,
			DNSEnd:            r.Timing.DNSEnd,
			ConnectStart:      r.Timing.ConnectStart,
			ConnectEnd:        r.Timing.ConnectEnd,
			SSLStart:          r.Timing.SSLStart,
			SSLEnd:            r.Timing.SSLEnd,
			SendStart:         r.Timing.SendStart,
			SendEnd:           r.Timing.SendEnd,
			ReceiveHeadersEnd: r.Timing.ReceiveHeadersEnd,
			WaitMs:            wait,
		}
	}
	return entry
}

func parseLoadingFailed(raw json.RawMessage) NetworkEntry {
	var e struct {
		RequestID     string  `json:"requestId"`
		ErrorText     string  `json:"errorText"`
		BlockedReason string  `json:"blockedReason"`
		Canceled      bool    `json:"canceled"`
		Timestamp     float64 `json:"timestamp"`
	}
	_ = json.Unmarshal(raw, &e)
	return NetworkEntry{
		ID:            e.RequestID,
		Failed:        e.ErrorText,
		BlockedReason: e.BlockedReason,
		Canceled:      e.Canceled,
		FinishedAt:    e.Timestamp,
	}
}

// PageError is one uncaught JavaScript exception or browser log entry.
type PageError struct {
	Kind      string  `json:"kind"`   // "exception" | "log"
	Source    string  `json:"source"` // "js", "network", "security", "deprecation", "violation", "other"
	Level     string  `json:"level"`  // "error", "warning", "info", "verbose"
	Text      string  `json:"text"`
	URL       string  `json:"url,omitempty"`
	Line      int     `json:"line,omitempty"`   // 1-based for exceptions; CDP value for log entries
	Column    int     `json:"column,omitempty"` // 1-based for exceptions; CDP value for log entries
	Stack     string  `json:"stack,omitempty"`
	Timestamp float64 `json:"timestamp"` // seconds since epoch
	Seq       int64   `json:"seq"`
	SessionID string  `json:"sessionId,omitempty"`
	TargetID  string  `json:"targetId,omitempty"`
}

// AddError appends an error entry to the bounded ring and assigns its sequence.
func (l *EventLog) AddError(e PageError) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seqCounter++
	e.Seq = l.seqCounter
	if l.errors == nil {
		l.errors = make([]PageError, 0, eventCap)
	}
	if len(l.errors) < eventCap {
		l.errors = append(l.errors, e)
		return
	}
	l.errors[l.errorHead] = e
	l.errorHead = (l.errorHead + 1) % eventCap
}

// LatestSeq returns the latest unified event sequence number.
func (l *EventLog) LatestSeq() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seqCounter
}

// ErrorsSince returns page errors with Seq > seq.
func (l *EventLog) ErrorsSince(seq int64) []PageError {
	l.mu.Lock()
	defer l.mu.Unlock()
	return filterSince(l.errors, l.errorHead, eventCap, seq, func(e PageError) int64 { return e.Seq })
}

// WebSocketsSince returns WebSocket frames with Seq > seq.
func (l *EventLog) WebSocketsSince(seq int64) []WebSocketFrame {
	l.mu.Lock()
	defer l.mu.Unlock()
	return filterSince(l.ws, l.wsHead, eventCap, seq, func(f WebSocketFrame) int64 { return f.Seq })
}

// ObserveResult bundles console, page errors, network, WebSocket frames, and
// dialogs observed since a sequence cursor.
type ObserveResult struct {
	Seq        int64            `json:"seq"`
	Console    []ConsoleEntry   `json:"console,omitempty"`
	Errors     []PageError      `json:"errors,omitempty"`
	Network    []NetworkEntry   `json:"network,omitempty"`
	WebSockets []WebSocketFrame `json:"websockets,omitempty"`
	Dialogs    []DialogEvent    `json:"dialogs,omitempty"`
}

// Clear resets captured console, error, network, WebSocket, and dialog rings.
func (l *EventLog) Clear() {
	l.Reset()
}

// Take snapshots all captured events with Seq > since while holding one lock.
// When clear is true the rings are cleared in the same critical section, so
// events cannot be lost or delivered twice between the snapshot and clear.
func (l *EventLog) Take(since int64, clear bool) ObserveResult {
	l.mu.Lock()
	defer l.mu.Unlock()
	res := ObserveResult{Seq: l.seqCounter}

	appendConsole := func(e ConsoleEntry) {
		if since <= 0 || e.Seq > since {
			res.Console = append(res.Console, e)
		}
	}
	if len(l.console) < eventCap {
		for _, e := range l.console {
			appendConsole(e)
		}
	} else {
		for _, e := range l.console[l.consoleHead:] {
			appendConsole(e)
		}
		for _, e := range l.console[:l.consoleHead] {
			appendConsole(e)
		}
	}

	appendError := func(e PageError) {
		if since <= 0 || e.Seq > since {
			res.Errors = append(res.Errors, e)
		}
	}
	if len(l.errors) < eventCap {
		for _, e := range l.errors {
			appendError(e)
		}
	} else {
		for _, e := range l.errors[l.errorHead:] {
			appendError(e)
		}
		for _, e := range l.errors[:l.errorHead] {
			appendError(e)
		}
	}

	appendNetwork := func(e NetworkEntry) {
		if since <= 0 || e.Seq > since {
			res.Network = append(res.Network, e)
		}
	}
	if len(l.network) < eventCap {
		for _, e := range l.network {
			appendNetwork(e)
		}
	} else {
		for _, e := range l.network[l.head:] {
			appendNetwork(e)
		}
		for _, e := range l.network[:l.head] {
			appendNetwork(e)
		}
	}

	appendWS := func(e WebSocketFrame) {
		if since <= 0 || e.Seq > since {
			res.WebSockets = append(res.WebSockets, e)
		}
	}
	if len(l.ws) < eventCap {
		for _, e := range l.ws {
			appendWS(e)
		}
	} else {
		for _, e := range l.ws[l.wsHead:] {
			appendWS(e)
		}
		for _, e := range l.ws[:l.wsHead] {
			appendWS(e)
		}
	}

	appendDialog := func(e DialogEvent) {
		if since <= 0 || e.Seq > since {
			res.Dialogs = append(res.Dialogs, e)
		}
	}
	if len(l.dialogs) < eventCap {
		for _, e := range l.dialogs {
			appendDialog(e)
		}
	} else {
		for _, e := range l.dialogs[l.dialogHead:] {
			appendDialog(e)
		}
		for _, e := range l.dialogs[:l.dialogHead] {
			appendDialog(e)
		}
	}

	if clear {
		l.clearLocked()
	}
	return res
}

// Observe returns all captured telemetry events with Seq > sinceSeq, along with
// the current unified sequence cursor. When clear is true, event buffers are
// cleared atomically after reading. In default runtime-free mode it also
// drains console messages and page errors from every live page first.
func (b *Browser) Observe(sinceSeq int64, clear bool) ObserveResult {
	return b.ObserveWithContext(context.Background(), sinceSeq, clear)
}

// ObserveWithContext is Observe with a context for draining runtime-free
// console/error buffers from live pages.
func (b *Browser) ObserveWithContext(ctx context.Context, sinceSeq int64, clear bool) ObserveResult {
	if b == nil || b.log == nil {
		return ObserveResult{}
	}
	if !b.runtimeEvents && b.conn != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		b.mu.Lock()
		pages := make([]*Page, 0, len(b.pages))
		for _, p := range b.pages {
			if p != nil && !p.closed.Load() {
				pages = append(pages, p)
			}
		}
		b.mu.Unlock()
		for _, p := range pages {
			drainCtx := ctx
			var cancel context.CancelFunc
			if _, ok := ctx.Deadline(); !ok {
				drainCtx, cancel = context.WithTimeout(ctx, 2*time.Second)
			}
			_ = p.CollectConsoleAndErrors(drainCtx)
			if cancel != nil {
				cancel()
			}
		}
	}
	return b.log.Take(sinceSeq, clear)
}

// Errors returns a copy of the captured page errors in chronological order.
func (l *EventLog) Errors() []PageError {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]PageError, 0, len(l.errors))
	if len(l.errors) < eventCap {
		return append(out, l.errors...)
	}
	out = append(out, l.errors[l.errorHead:]...)
	out = append(out, l.errors[:l.errorHead]...)
	return out
}

// parseExceptionThrown converts a CDP Runtime.exceptionThrown payload into a
// PageError. CDP line and column are zero-based; the public PageError values
// are one-based for exceptions.
func parseExceptionThrown(raw json.RawMessage) PageError {
	var e struct {
		Timestamp        float64 `json:"timestamp"`
		ExceptionDetails struct {
			Text         string `json:"text"`
			LineNumber   int    `json:"lineNumber"`
			ColumnNumber int    `json:"columnNumber"`
			URL          string `json:"url"`
			StackTrace   struct {
				CallFrames []struct {
					FunctionName string `json:"functionName"`
					URL          string `json:"url"`
					LineNumber   int    `json:"lineNumber"`
					ColumnNumber int    `json:"columnNumber"`
				} `json:"callFrames"`
			} `json:"stackTrace"`
			Exception *struct {
				Type        string `json:"type"`
				Subtype     string `json:"subtype"`
				ClassName   string `json:"className"`
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	_ = json.Unmarshal(raw, &e)
	d := e.ExceptionDetails
	desc := ""
	if d.Exception != nil {
		desc = d.Exception.Description
	}
	text := strings.TrimSpace(d.Text)
	if desc != "" {
		first := desc
		if i := strings.IndexByte(first, '\n'); i >= 0 {
			first = first[:i]
		}
		if text != "" && !strings.Contains(first, text) {
			text = text + " " + first
		} else {
			text = first
		}
	}
	if text == "" {
		text = "Uncaught exception"
	}
	url := d.URL
	if url == "" && len(d.StackTrace.CallFrames) > 0 {
		url = d.StackTrace.CallFrames[0].URL
	}
	stack := desc
	if stack == "" && len(d.StackTrace.CallFrames) > 0 {
		frames := make([]string, 0, len(d.StackTrace.CallFrames))
		for _, f := range d.StackTrace.CallFrames {
			name := f.FunctionName
			if name == "" {
				name = "<anonymous>"
			}
			frames = append(frames, fmt.Sprintf("    at %s (%s:%d:%d)", name, f.URL, f.LineNumber+1, f.ColumnNumber+1))
		}
		stack = strings.Join(frames, "\n")
	}
	return PageError{
		Kind:      "exception",
		Source:    "js",
		Level:     "error",
		Text:      text,
		URL:       url,
		Line:      d.LineNumber + 1,
		Column:    d.ColumnNumber + 1,
		Stack:     stack,
		Timestamp: e.Timestamp,
	}
}

// parseLogEntryAdded converts a CDP Log.entryAdded payload into a PageError.
// Log entries already carry their own coordinates (0 means unspecified).
func parseLogEntryAdded(raw json.RawMessage) PageError {
	var e struct {
		Entry struct {
			Source         string  `json:"source"`
			Level          string  `json:"level"`
			Text           string  `json:"text"`
			URL            string  `json:"url"`
			LineNumber     int     `json:"lineNumber"`
			ColumnNumber   int     `json:"columnNumber"`
			Timestamp      float64 `json:"timestamp"`
			NetworkRequest string  `json:"networkRequestId"`
		} `json:"entry"`
	}
	_ = json.Unmarshal(raw, &e)
	return PageError{
		Kind:      "log",
		Source:    e.Entry.Source,
		Level:     e.Entry.Level,
		Text:      e.Entry.Text,
		URL:       e.Entry.URL,
		Line:      e.Entry.LineNumber,
		Column:    e.Entry.ColumnNumber,
		Timestamp: e.Entry.Timestamp,
	}
}

// runtimeFreeCaptureScript captures console messages, uncaught errors, and
// unhandled promise rejections inside the page without enabling CDP Runtime.
const runtimeFreeCaptureScript = `(() => {
  if (window.__kite_rf_installed) return;
  Object.defineProperty(window, '__kite_rf_installed', { value: true, configurable: false });
  const buf = { console: [], errors: [] };
  Object.defineProperty(window, '__kite_rf_buf', { value: buf, configurable: false });
  const push = (arr, item) => {
    arr.push(item);
    if (arr.length > 200) arr.shift();
  };
  const fmt = (v) => {
    if (typeof v === 'string') return v;
    if (v instanceof Error) return v.message || String(v);
    try { return JSON.stringify(v); } catch (e) { return String(v); }
  };
  for (const [m, typ] of [['log','log'],['info','info'],['debug','debug'],['warn','warning'],['error','error']]) {
    const orig = console[m];
    if (typeof orig !== 'function') continue;
    console[m] = function(...args) {
      try {
        push(buf.console, { type: typ, text: args.map(fmt).join(' '), ts: Date.now() });
      } catch (e) {}
      return orig.apply(this, args);
    };
  }
  window.addEventListener('error', (e) => {
    try {
      push(buf.errors, {
        kind: 'exception',
        source: 'javascript',
        level: 'error',
        text: e.message || (e.error && e.error.message) || 'Uncaught error',
        url: e.filename || '',
        line: e.lineno || 0,
        column: e.colno || 0,
        ts: Date.now()
      });
    } catch (_) {}
  });
  window.addEventListener('unhandledrejection', (e) => {
    try {
      const r = e.reason;
      push(buf.errors, {
        kind: 'exception',
        source: 'javascript',
        level: 'error',
        text: (r && r.message) ? r.message : ('Unhandled rejection: ' + fmt(r)),
        ts: Date.now()
      });
    } catch (_) {}
  });
})();`

// CollectConsoleAndErrors drains console messages and page errors captured by
// the runtime-free init script into Browser's event log. It is a no-op when
// RuntimeEvents are enabled (since CDP delivers those events directly).
func (p *Page) CollectConsoleAndErrors(ctx context.Context) error {
	if p == nil || p.b == nil || p.b.runtimeEvents {
		return nil
	}
	v, err := p.Eval(ctx, `() => {
		const buf = window.__kite_rf_buf;
		if (!buf) return { console: [], errors: [] };
		const out = { console: buf.console.splice(0), errors: buf.errors.splice(0) };
		return out;
	}`)
	if err != nil {
		return err
	}
	var drained struct {
		Console []struct {
			Type string  `json:"type"`
			Text string  `json:"text"`
			TS   float64 `json:"ts"`
		} `json:"console"`
		Errors []struct {
			Kind   string  `json:"kind"`
			Source string  `json:"source"`
			Level  string  `json:"level"`
			Text   string  `json:"text"`
			URL    string  `json:"url"`
			Line   int     `json:"line"`
			Column int     `json:"column"`
			TS     float64 `json:"ts"`
		} `json:"errors"`
	}
	if err := v.Unmarshal(&drained); err != nil {
		return err
	}
	for _, c := range drained.Console {
		p.b.log.AddConsole(ConsoleEntry{
			Type:      c.Type,
			Text:      c.Text,
			Timestamp: c.TS,
			TargetID:  p.TargetID,
			SessionID: p.SessionID,
		})
	}
	for _, e := range drained.Errors {
		p.b.log.AddError(PageError{
			Kind:      e.Kind,
			Source:    e.Source,
			Level:     e.Level,
			Text:      e.Text,
			URL:       e.URL,
			Line:      e.Line,
			Column:    e.Column,
			Timestamp: e.TS,
			TargetID:  p.TargetID,
			SessionID: p.SessionID,
		})
	}
	return nil
}
