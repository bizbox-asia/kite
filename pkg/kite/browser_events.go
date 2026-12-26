package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/internal/cdp"
)

type DialogPolicy struct {
	Accept     bool
	PromptText string
	DialogType string
	OneShot    bool
}

// DialogEvent records one JavaScript dialog observed on a page.
type DialogEvent struct {
	Seq           int64   `json:"seq,omitempty"`
	Type          string  `json:"type"`
	Message       string  `json:"message"`
	URL           string  `json:"url,omitempty"`
	DefaultPrompt string  `json:"defaultPrompt,omitempty"`
	Action        string  `json:"action"`
	TargetID      string  `json:"targetId,omitempty"`
	SessionID     string  `json:"sessionId,omitempty"`
	Timestamp     float64 `json:"timestamp"`
}

// Launch starts a browser and connects to it.

func (b *Browser) netNotifyCh() chan struct{} {
	b.notifyMu.Lock()
	defer b.notifyMu.Unlock()
	if b.netNotify == nil {
		b.netNotify = make(chan struct{}, 1)
	}
	return b.netNotify
}

// signalNetNotify wakes any waiter blocked on netNotifyCh.
func (b *Browser) signalNetNotify() {
	if b == nil {
		return
	}
	b.notifyMu.Lock()
	ch := b.netNotify
	b.notifyMu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

// dlNotifyCh returns the channel signaled whenever download state changes.
func (b *Browser) dlNotifyCh() chan struct{} {
	b.notifyMu.Lock()
	defer b.notifyMu.Unlock()
	if b.dlNotify == nil {
		b.dlNotify = make(chan struct{}, 1)
	}
	return b.dlNotify
}

// signalDownloadNotify wakes any waiter blocked on dlNotifyCh.
func (b *Browser) signalDownloadNotify() {
	if b == nil {
		return
	}
	b.notifyMu.Lock()
	ch := b.dlNotify
	b.notifyMu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

// DroppedEvents returns the number of non-critical CDP events dropped due to
// eventLoop backpressure.
func (b *Browser) DroppedEvents() uint64 {
	return b.droppedEvents.Load()
}

func isCriticalCDPEvent(method string) bool {
	switch method {
	case "Fetch.requestPaused",
		"Page.javascriptDialogOpening",
		"Target.attachedToTarget",
		"Target.targetDestroyed",
		"Target.detachedFromTarget",
		"Inspector.targetCrashed",
		"Page.fileChooserOpened":
		return true
	default:
		return false
	}
}

// dropStealthProbeConsole filters the synthetic console.debug emitted by
// Page.CheckStealth while a probe is in flight so it never reaches EventLog.
// dispatchEvent runs on the CDP read loop before the evaluate response wakes
// CheckStealth, so the page's probe counter is still set here.
func (b *Browser) dropStealthProbeConsole(e cdp.Event) bool {
	if e.Method != "Runtime.consoleAPICalled" {
		return false
	}
	p := b.pageForSession(e.SessionID)
	if p == nil || p.stealthProbe.Load() <= 0 {
		return false
	}
	entry := parseConsole(e.Params)
	return entry.Text == "Error: kite_stealth_probe" || entry.Text == "kite_stealth_probe"
}

func (b *Browser) dispatchEvent(e cdp.Event) {
	switch e.Method {
	case "Tracing.dataCollected":
		b.collectTrace(e.Params)
		return
	case "Tracing.tracingComplete":
		b.finishTrace()
		return
	case "Page.screencastFrame":
		b.collectScreencastFrame(e.SessionID, e.Params)
		return
	case "HeapProfiler.addHeapSnapshotChunk":
		b.collectHeapChunk(e.SessionID, e.Params)
		return
	case "HeapProfiler.reportHeapSnapshotProgress":
		b.heapSnapshotProgress(e.SessionID, e.Params)
		return
	}
	if b.dropStealthProbeConsole(e) {
		return
	}
	if isCriticalCDPEvent(e.Method) {
		// Never drop critical lifecycle/dialog/fetch/file-chooser events.
		select {
		case b.priorityEvents <- e:
		case <-b.stopEvents:
		}
		return
	}
	select {
	case b.events <- e:
	default:
		b.droppedEvents.Add(1)
	}
}

// Page opens a new tab and optionally navigates it.

func (b *Browser) eventLoop() {
	for {
		var e cdp.Event
		select {
		case <-b.stopEvents:
			return
		case e = <-b.priorityEvents:
		default:
			select {
			case <-b.stopEvents:
				return
			case e = <-b.priorityEvents:
			case e = <-b.events:
			}
		}
		switch e.Method {
		case "Target.targetCreated":
			var created struct {
				TargetInfo struct {
					TargetID string `json:"targetId"`
					Type     string `json:"type"`
					OpenerID string `json:"openerId"`
				} `json:"targetInfo"`
			}
			if json.Unmarshal(e.Params, &created) == nil && created.TargetInfo.Type == "page" &&
				created.TargetInfo.TargetID != "" && created.TargetInfo.OpenerID != "" &&
				b.IsOwned(created.TargetInfo.OpenerID) {
				b.workerWG.Add(1)
				go func(targetID string) {
					defer b.workerWG.Done()
					b.adoptPopupTarget(targetID)
				}(created.TargetInfo.TargetID)
			}
		case "Target.attachedToTarget":
			var att struct {
				SessionID          string `json:"sessionId"`
				WaitingForDebugger bool   `json:"waitingForDebugger"`
				TargetInfo         struct {
					TargetID string `json:"targetId"`
					Type     string `json:"type"`
				} `json:"targetInfo"`
			}
			if json.Unmarshal(e.Params, &att) == nil {
				b.recordChildSession(e.SessionID, att.SessionID, att.TargetInfo.TargetID)
				b.workerWG.Add(1)
				go func(childSessionID, targetType string, waiting bool) {
					defer b.workerWG.Done()
					b.initializeChildSession(childSessionID, targetType, waiting)
				}(att.SessionID, att.TargetInfo.Type, att.WaitingForDebugger)
			}
		case "Page.javascriptDialogOpening":
			var d struct {
				Type string `json:"type"`
			}
			_ = json.Unmarshal(e.Params, &d)
			pol := b.resolveDialogPolicy(d.Type)
			b.recordDialogEvent(e.SessionID, b.targetForSession(e.SessionID), e.Params, pol)
			b.workerWG.Add(1)
			go func(sessID string, policy DialogPolicy) {
				defer b.workerWG.Done()
				ctx, cancel := context.WithTimeout(b.lifeContext(), 5*time.Second)
				defer cancel()
				params := map[string]any{"accept": policy.Accept}
				if policy.PromptText != "" {
					params["promptText"] = policy.PromptText
				}
				_ = b.conn.Call(ctx, sessID, "Page.handleJavaScriptDialog", params, nil)
			}(e.SessionID, pol)
		case "Runtime.consoleAPICalled":
			entry := parseConsole(e.Params)
			entry.SessionID = e.SessionID
			entry.TargetID = b.targetForSession(e.SessionID)
			b.log.AddConsole(entry)
		case "Runtime.exceptionThrown":
			pe := parseExceptionThrown(e.Params)
			pe.SessionID = e.SessionID
			pe.TargetID = b.targetForSession(e.SessionID)
			b.log.AddError(pe)
		case "Log.entryAdded":
			pe := parseLogEntryAdded(e.Params)
			pe.SessionID = e.SessionID
			pe.TargetID = b.targetForSession(e.SessionID)
			b.log.AddError(pe)
		case "Network.requestWillBeSent":
			req := parseRequestWillBeSent(e.Params)
			req.SessionID = e.SessionID
			req.TargetID = b.targetForSession(e.SessionID)
			b.log.UpsertRequest(req)
			b.log.TrackRequestSession(req.ID, e.SessionID)
			b.signalNetNotify()
		case "Network.responseReceived":
			resp := parseResponseReceived(e.Params)
			resp.SessionID = e.SessionID
			resp.TargetID = b.targetForSession(e.SessionID)
			b.log.UpsertRequest(resp)
			b.signalNetNotify()
		case "Network.loadingFailed":
			failed := parseLoadingFailed(e.Params)
			failed.SessionID = e.SessionID
			failed.TargetID = b.targetForSession(e.SessionID)
			b.log.UpsertRequest(failed)
			b.log.FinishRequest(failed.ID)
			b.signalNetNotify()
		case "Network.loadingFinished":
			var done struct {
				RequestID         string  `json:"requestId"`
				Timestamp         float64 `json:"timestamp"`
				EncodedDataLength float64 `json:"encodedDataLength"`
			}
			if err := json.Unmarshal(e.Params, &done); err == nil {
				b.log.UpsertRequest(NetworkEntry{
					ID:                done.RequestID,
					FinishedAt:        done.Timestamp,
					EncodedDataLength: done.EncodedDataLength,
				})
				b.log.FinishRequest(done.RequestID)
				b.signalNetNotify()
				if b.maxBodyBytes > 0 {
					if entry, ok := b.log.NetworkByID(done.RequestID); ok && entry.Body == "" {
						if isTextLikeMIME(entry.MimeType) {
							b.captureBodyAsync(e.SessionID, done.RequestID)
						} else {
							b.log.UpsertRequest(NetworkEntry{
								ID:                done.RequestID,
								BodyCaptureStatus: "skipped_mime",
							})
						}
					}
				}
			}
		case "Fetch.requestPaused":
			b.handleRequestPaused(e.SessionID, e.Params)
		case "Target.detachedFromTarget":
			var d struct {
				SessionID string `json:"sessionId"`
				TargetID  string `json:"targetId"`
			}
			if json.Unmarshal(e.Params, &d) == nil {
				b.mu.Lock()
				_, isChild := b.childSessions[d.SessionID]
				if isChild {
					delete(b.childSessions, d.SessionID)
					delete(b.childTargets, d.SessionID)
				}
				b.mu.Unlock()
				if isChild {
					continue
				}
				tid := d.TargetID
				if tid == "" && d.SessionID != "" {
					tid = b.targetForSession(d.SessionID)
				}
				b.pruneTarget(tid, d.SessionID)
			}
		case "Target.targetDestroyed":
			var d struct {
				TargetID string `json:"targetId"`
			}
			if json.Unmarshal(e.Params, &d) == nil && d.TargetID != "" {
				b.pruneTarget(d.TargetID, "")
			}
		case "Browser.downloadWillBegin":
			b.recordDownloadBegin(e.SessionID, e.Params)
		case "Browser.downloadProgress":
			b.recordDownloadProgress(e.Params)
		case "Page.fileChooserOpened":
			var fc fileChooserEvent
			if json.Unmarshal(e.Params, &fc) == nil {
				fc.SessionID = e.SessionID
				select {
				case b.fileChooserChan(e.SessionID) <- fc:
				default:
				}
			}
		case "Network.webSocketCreated":
			b.log.RecordWSCreated(e.SessionID, b.targetForSession(e.SessionID), e.Params)
		case "Network.webSocketFrameSent":
			b.log.RecordWSFrame(e.SessionID, b.targetForSession(e.SessionID), "sent", e.Params)
		case "Network.webSocketFrameReceived":
			b.log.RecordWSFrame(e.SessionID, b.targetForSession(e.SessionID), "received", e.Params)
		case "Page.frameNavigated":
			var fr struct {
				Frame struct {
					ID       string `json:"id"`
					ParentID string `json:"parentId"`
					URL      string `json:"url"`
				} `json:"frame"`
			}
			if json.Unmarshal(e.Params, &fr) == nil {
				p := b.pageForSession(e.SessionID)
				isChild := false
				if p == nil {
					b.mu.Lock()
					if parentTarget := b.childSessions[e.SessionID]; parentTarget != "" {
						p = b.pages[parentTarget]
						isChild = true
					}
					b.mu.Unlock()
				}
				if p != nil {
					if !isChild && fr.Frame.ParentID == "" {
						p.setMainFrameURL(fr.Frame.URL)
						p.invalidateFrameWorlds("")
					} else {
						p.invalidateFrameWorlds(fr.Frame.ID)
					}
				}
			}
		case "Page.loadEventFired":
			if p := b.pageForSession(e.SessionID); p != nil && p.hasStorageSeeds() {
				p.seedMu.Lock()
				rawURL := p.mainFrameURL
				p.seedMu.Unlock()
				p.flushStorageSeeds(rawURL)
			}
		}
	}
}

// Console returns the captured console entries.
func (b *Browser) Console() []ConsoleEntry { return b.log.Console() }

// Errors returns the captured uncaught exceptions and browser log entries.
func (b *Browser) Errors() []PageError { return b.log.Errors() }

// PageErrors is an alias for Errors.
func (b *Browser) PageErrors() []PageError { return b.log.Errors() }

// RuntimeEventsEnabled reports whether Runtime and Log domains were enabled.

func (b *Browser) Network() []NetworkEntry { return b.log.Network() }

// NetworkSince returns network entries with Seq > seq.
func (b *Browser) NetworkSince(seq int64) []NetworkEntry { return b.log.NetworkSince(seq) }

// ConsoleSince returns console entries with Seq > seq.
func (b *Browser) ConsoleSince(seq int64) []ConsoleEntry { return b.log.ConsoleSince(seq) }

// WebSockets returns captured WebSocket frames.
func (b *Browser) WebSockets() []WebSocketFrame { return b.log.WebSockets() }

// ResetEvents clears captured console, error, network, and WebSocket logs.
func (b *Browser) ResetEvents() { b.log.Reset() }

// TakeConsole atomically returns console messages and errors since sinceSeq and optionally clears them.
func (b *Browser) TakeConsole(sinceSeq int64, clear bool) ([]ConsoleEntry, []PageError, int64) {
	return b.log.TakeConsole(sinceSeq, clear)
}

// TakeNetwork atomically returns network entries and WebSocket frames since sinceSeq and optionally clears requested streams.
func (b *Browser) TakeNetwork(sinceSeq int64, clearHTTP, clearWS bool) ([]NetworkEntry, []WebSocketFrame, int64) {
	return b.log.TakeNetwork(sinceSeq, clearHTTP, clearWS)
}

// NetworkRequest returns one captured request by id.
func (b *Browser) NetworkRequest(id string) (NetworkEntry, bool) { return b.log.NetworkByID(id) }

// NetworkRequestBody fetches the response body of a captured request on
// demand. base64Encoded reports whether the body is binary and base64-encoded.
func (b *Browser) NetworkRequestBody(ctx context.Context, id string) (body string, base64Encoded bool, err error) {
	e, ok := b.log.NetworkByID(id)
	if !ok {
		return "", false, fmt.Errorf("unknown request id %s", id)
	}
	var res struct {
		Body          string `json:"body"`
		Base64Encoded bool   `json:"base64Encoded"`
	}
	if err := b.conn.Call(ctx, e.SessionID, "Network.getResponseBody", map[string]any{"requestId": id}, &res); err != nil {
		return "", false, err
	}
	return res.Body, res.Base64Encoded, nil
}

// Inflight returns the number of network requests currently in flight.
func (b *Browser) Inflight() int { return b.log.Inflight() }

// SetDialogPolicy controls how the next JavaScript dialogs are answered. The
// default is deny (Accept: false).
func (b *Browser) SetDialogPolicy(p DialogPolicy) { b.dialog.Store(&p) }

// DialogPolicy returns the current dialog policy.
func (b *Browser) DialogPolicy() DialogPolicy {
	if p := b.dialog.Load(); p != nil {
		return *p
	}
	return DialogPolicy{Accept: false}
}

func (b *Browser) fileChooserChan(sessionID string) chan fileChooserEvent {
	b.fileChooserMu.Lock()
	defer b.fileChooserMu.Unlock()
	if b.fileChoosers == nil {
		b.fileChoosers = make(map[string]chan fileChooserEvent)
	}
	ch, ok := b.fileChoosers[sessionID]
	if !ok {
		ch = make(chan fileChooserEvent, 16)
		b.fileChoosers[sessionID] = ch
	}
	return ch
}

// MaxBodyBytes returns the configured eager response-body capture cap (0 when
// capture is disabled).

func (b *Browser) LatestSeq() int64 {
	if b == nil || b.log == nil {
		return 0
	}
	return b.log.LatestSeq()
}

func (b *Browser) captureBodyAsync(sessionID, requestID string) {
	if b.bodySem == nil {
		b.bodyCaptureDropped.Add(1)
		b.log.UpsertRequest(NetworkEntry{ID: requestID, BodyCaptureStatus: "dropped"})
		return
	}
	select {
	case b.bodySem <- struct{}{}:
	default:
		b.bodyCaptureDropped.Add(1)
		b.log.UpsertRequest(NetworkEntry{ID: requestID, BodyCaptureStatus: "dropped"})
		return
	}
	b.workerWG.Add(1)
	go func() {
		defer b.workerWG.Done()
		defer func() { <-b.bodySem }()
		ctx, cancel := context.WithTimeout(b.lifeContext(), 5*time.Second)
		defer cancel()
		var res struct {
			Body          string `json:"body"`
			Base64Encoded bool   `json:"base64Encoded"`
		}
		if err := b.conn.Call(ctx, sessionID, "Network.getResponseBody", map[string]any{"requestId": requestID}, &res); err != nil {
			b.log.UpsertRequest(NetworkEntry{
				ID:                requestID,
				BodyCaptureStatus: "error",
			})
			return
		}
		body := res.Body
		status := "ok"
		truncated := false
		if b.maxBodyBytes > 0 && len(body) > b.maxBodyBytes {
			body = body[:b.maxBodyBytes]
			status = "truncated"
			truncated = true
		}
		b.log.UpsertRequest(NetworkEntry{
			ID:                requestID,
			Body:              body,
			BodyBase64:        res.Base64Encoded,
			BodySize:          len(body),
			BodyTruncated:     truncated,
			BodyCaptureStatus: status,
		})
	}()
}

// ResetAllEvents clears all captured console, error, network, WebSocket, and
// dialog events.
func (b *Browser) ResetAllEvents() {
	if b.log != nil {
		b.log.Reset()
	}
}

func (b *Browser) resolveDialogPolicy(dialogType string) DialogPolicy {
	for {
		stored := b.dialog.Load()
		if stored == nil {
			return DialogPolicy{Accept: false}
		}
		pol := *stored
		if pol.DialogType != "" && !strings.EqualFold(pol.DialogType, dialogType) {
			return DialogPolicy{Accept: false}
		}
		if pol.OneShot {
			if !b.dialog.CompareAndSwap(stored, &DialogPolicy{Accept: false}) {
				continue
			}
		}
		return pol
	}
}

func (b *Browser) recordDialogEvent(sessionID, targetID string, raw json.RawMessage, pol DialogPolicy) {
	var e struct {
		Type          string `json:"type"`
		Message       string `json:"message"`
		URL           string `json:"url"`
		DefaultPrompt string `json:"defaultPrompt"`
	}
	_ = json.Unmarshal(raw, &e)
	action := "dismiss"
	if pol.Accept {
		action = "accept"
	}
	ev := DialogEvent{
		Type:          e.Type,
		Message:       e.Message,
		URL:           e.URL,
		DefaultPrompt: e.DefaultPrompt,
		Action:        action,
		TargetID:      targetID,
		SessionID:     sessionID,
		Timestamp:     float64(time.Now().UnixMilli()) / 1000.0,
	}
	log := b.log
	if log == nil {
		b.mu.Lock()
		if b.log == nil {
			b.log = NewEventLog()
		}
		log = b.log
		b.mu.Unlock()
	}
	log.AddDialog(ev)
}

// Dialogs returns captured JavaScript dialog events in chronological order.
func (b *Browser) Dialogs() []DialogEvent {
	if b == nil || b.log == nil {
		return nil
	}
	return b.log.Dialogs()
}

// NavigateSettle reports whether navigations wait for adaptive DOM settle.
