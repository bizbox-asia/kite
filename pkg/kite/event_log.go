package kite

import (
	"context"
	"encoding/json"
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

func mergeNetworkEntry(cur *NetworkEntry, e NetworkEntry) bool {
	changed := false
	if e.Method != "" && cur.Method != e.Method {
		cur.Method = e.Method
		changed = true
	}
	if e.URL != "" && cur.URL != e.URL {
		cur.URL = e.URL
		changed = true
	}
	if e.Status != 0 && cur.Status != e.Status {
		cur.Status = e.Status
		changed = true
	}
	if e.ResourceType != "" && cur.ResourceType != e.ResourceType {
		cur.ResourceType = e.ResourceType
		changed = true
	}
	if e.Failed != "" && cur.Failed != e.Failed {
		cur.Failed = e.Failed
		changed = true
	}
	if e.SessionID != "" && cur.SessionID != e.SessionID {
		cur.SessionID = e.SessionID
		changed = true
	}
	if e.TargetID != "" && cur.TargetID != e.TargetID {
		cur.TargetID = e.TargetID
		changed = true
	}
	if e.RequestHeaders != nil {
		cur.RequestHeaders = e.RequestHeaders
		changed = true
	}
	if e.ResponseHeaders != nil {
		cur.ResponseHeaders = e.ResponseHeaders
		changed = true
	}
	if e.MimeType != "" && cur.MimeType != e.MimeType {
		cur.MimeType = e.MimeType
		changed = true
	}
	if e.Body != "" && cur.Body != e.Body {
		cur.Body = e.Body
		changed = true
	}
	if e.BodyBase64 && !cur.BodyBase64 {
		cur.BodyBase64 = true
		changed = true
	}
	if e.BodySize != 0 && cur.BodySize != e.BodySize {
		cur.BodySize = e.BodySize
		changed = true
	}
	if e.BodyTruncated && !cur.BodyTruncated {
		cur.BodyTruncated = true
		changed = true
	}
	if e.BodyCaptureStatus != "" && cur.BodyCaptureStatus != e.BodyCaptureStatus {
		cur.BodyCaptureStatus = e.BodyCaptureStatus
		changed = true
	}
	if cur.StartedAt == 0 && e.StartedAt != 0 {
		cur.StartedAt = e.StartedAt
		changed = true
	}
	if cur.WallTime == 0 && e.WallTime != 0 {
		cur.WallTime = e.WallTime
		changed = true
	}
	if e.FinishedAt != 0 && cur.FinishedAt != e.FinishedAt {
		cur.FinishedAt = e.FinishedAt
		changed = true
	}
	if e.DurationMs != 0 && cur.DurationMs != e.DurationMs {
		cur.DurationMs = e.DurationMs
		changed = true
	}
	if e.StatusText != "" && cur.StatusText != e.StatusText {
		cur.StatusText = e.StatusText
		changed = true
	}
	if e.Protocol != "" && cur.Protocol != e.Protocol {
		cur.Protocol = e.Protocol
		changed = true
	}
	if e.RemoteIP != "" && cur.RemoteIP != e.RemoteIP {
		cur.RemoteIP = e.RemoteIP
		changed = true
	}
	if e.RemotePort != 0 && cur.RemotePort != e.RemotePort {
		cur.RemotePort = e.RemotePort
		changed = true
	}
	if e.PostData != "" && cur.PostData != e.PostData {
		cur.PostData = e.PostData
		changed = true
	}
	if e.PostDataMime != "" && cur.PostDataMime != e.PostDataMime {
		cur.PostDataMime = e.PostDataMime
		changed = true
	}
	if e.EncodedDataLength != 0 && cur.EncodedDataLength != e.EncodedDataLength {
		cur.EncodedDataLength = e.EncodedDataLength
		changed = true
	}
	if e.FromCache && !cur.FromCache {
		cur.FromCache = true
		changed = true
	}
	if e.BlockedReason != "" && cur.BlockedReason != e.BlockedReason {
		cur.BlockedReason = e.BlockedReason
		changed = true
	}
	if e.Canceled && !cur.Canceled {
		cur.Canceled = true
		changed = true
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
		changed = true
	}
	if e.Timings != nil {
		cur.Timings = e.Timings
		changed = true
	}
	if e.FrameID != "" && cur.FrameID != e.FrameID {
		cur.FrameID = e.FrameID
		changed = true
	}
	if e.LoaderID != "" && cur.LoaderID != e.LoaderID {
		cur.LoaderID = e.LoaderID
		changed = true
	}
	if cur.FinishedAt > 0 && cur.StartedAt > 0 {
		dur := (cur.FinishedAt - cur.StartedAt) * 1000
		if cur.DurationMs != dur {
			cur.DurationMs = dur
			changed = true
		}
	}
	return changed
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
		oldBody := len(cur.Body)
		changed := mergeNetworkEntry(cur, e)
		l.bodyBytes += len(cur.Body) - oldBody
		if changed {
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
	res := ObserveResult{
		Seq:        l.seqCounter,
		Console:    filterSince(l.console, l.consoleHead, eventCap, since, func(e ConsoleEntry) int64 { return e.Seq }),
		Errors:     filterSince(l.errors, l.errorHead, eventCap, since, func(e PageError) int64 { return e.Seq }),
		Network:    filterSince(l.network, l.head, eventCap, since, func(e NetworkEntry) int64 { return e.Seq }),
		WebSockets: filterSince(l.ws, l.wsHead, eventCap, since, func(e WebSocketFrame) int64 { return e.Seq }),
		Dialogs:    filterSince(l.dialogs, l.dialogHead, eventCap, since, func(e DialogEvent) int64 { return e.Seq }),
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
