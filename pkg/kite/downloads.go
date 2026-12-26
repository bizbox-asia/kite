package kite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

// DownloadEntry describes one browser download tracked via CDP
// Browser.downloadWillBegin / Browser.downloadProgress.
type DownloadEntry struct {
	GUID              string `json:"guid"`
	URL               string `json:"url,omitempty"`
	SuggestedFilename string `json:"suggestedFilename,omitempty"`
	State             string `json:"state"`
	Path              string `json:"path,omitempty"`
	ReceivedBytes     int64  `json:"receivedBytes,omitempty"`
	TotalBytes        int64  `json:"totalBytes,omitempty"`
	SessionID         string `json:"sessionId,omitempty"`
	// Seq is the terminal sequence assigned when the download completes,
	// cancels or fails. It is 0 while the download is still in progress.
	Seq int64 `json:"seq,omitempty"`
}

// SetDownloadDir enables browser downloads into dir (or denies downloads when
// dir is empty). Downloads are disabled by default until opted in.
func (b *Browser) SetDownloadDir(ctx context.Context, dir string) error {
	if dir == "" {
		b.downloadsMu.Lock()
		b.downloadDir = ""
		b.downloadsMu.Unlock()
		return b.conn.Call(ctx, "", "Browser.setDownloadBehavior", map[string]any{
			"behavior":      "deny",
			"eventsEnabled": false,
		}, nil)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	b.downloadsMu.Lock()
	b.downloadDir = abs
	b.downloadsMu.Unlock()
	return b.conn.Call(ctx, "", "Browser.setDownloadBehavior", map[string]any{
		"behavior":      "allow",
		"downloadPath":  abs,
		"eventsEnabled": true,
	}, nil)
}

// Downloads returns all tracked downloads in creation order.
func (b *Browser) Downloads() []DownloadEntry {
	b.downloadsMu.Lock()
	defer b.downloadsMu.Unlock()
	out := make([]DownloadEntry, 0, len(b.downloadOrder))
	for _, id := range b.downloadOrder {
		if d, ok := b.downloads[id]; ok {
			out = append(out, *d)
		}
	}
	return out
}

// DownloadByGUID returns one tracked download by GUID.
func (b *Browser) DownloadByGUID(guid string) (DownloadEntry, bool) {
	b.downloadsMu.Lock()
	defer b.downloadsMu.Unlock()
	d, ok := b.downloads[guid]
	if !ok {
		return DownloadEntry{}, false
	}
	return *d, true
}

// DownloadCursor returns the latest terminal download sequence. Pass it as
// afterSeq to WaitDownload to ignore downloads that completed before the call.
func (b *Browser) DownloadCursor() int64 {
	b.downloadsMu.Lock()
	defer b.downloadsMu.Unlock()
	return b.downloadSeq
}

// WaitDownload waits until at least one download completes (or fails/cancels).
// When afterSeq is provided, only downloads whose terminal Seq is greater than
// afterSeq are considered (use DownloadCursor to capture the baseline).
func (b *Browser) WaitDownload(ctx context.Context, timeout time.Duration, afterSeq ...int64) (DownloadEntry, error) {
	return b.waitDownload(ctx, "", timeout, afterSeq...)
}

// WaitDownloadForSession is WaitDownload scoped to downloads whose CDP session
// matches sessionID (empty matches any session).
func (b *Browser) WaitDownloadForSession(ctx context.Context, sessionID string, timeout time.Duration, afterSeq ...int64) (DownloadEntry, error) {
	return b.waitDownload(ctx, sessionID, timeout, afterSeq...)
}

func (b *Browser) waitDownload(ctx context.Context, sessionID string, timeout time.Duration, afterSeq ...int64) (DownloadEntry, error) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	var cursor int64
	hasCursor := len(afterSeq) > 0
	if hasCursor {
		cursor = afterSeq[0]
	}
	deadline := time.Now().Add(timeout)
	for {
		b.downloadsMu.Lock()
		for i := len(b.downloadOrder) - 1; i >= 0; i-- {
			d := b.downloads[b.downloadOrder[i]]
			if d == nil {
				continue
			}
			if hasCursor && d.Seq <= cursor {
				continue
			}
			if sessionID != "" && d.SessionID != "" && d.SessionID != sessionID {
				continue
			}
			if d.State == "completed" {
				cp := *d
				b.downloadsMu.Unlock()
				return cp, nil
			}
			if d.State == "canceled" {
				cp := *d
				b.downloadsMu.Unlock()
				return cp, fmt.Errorf("download %s canceled", cp.GUID)
			}
		}
		b.downloadsMu.Unlock()
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return DownloadEntry{}, errors.New("wait download timed out")
		}
		timer := time.NewTimer(remaining)
		select {
		case <-ctx.Done():
			timer.Stop()
			return DownloadEntry{}, ctx.Err()
		case <-b.dlNotifyCh():
			timer.Stop()
		case <-timer.C:
			timer.Stop()
		}
	}
}

// recordDownloadTerminalLocked assigns a monotonic sequence the first time a
// download reaches a terminal state.
func (b *Browser) recordDownloadTerminalLocked(d *DownloadEntry) {
	if d == nil || d.Seq != 0 {
		return
	}
	switch d.State {
	case "completed", "canceled":
		b.downloadSeq++
		d.Seq = b.downloadSeq
	}
}

const maxDownloads = 200

func (b *Browser) recordDownloadBegin(sessionID string, raw json.RawMessage) {
	var e struct {
		GUID              string `json:"guid"`
		URL               string `json:"url"`
		SuggestedFilename string `json:"suggestedFilename"`
	}
	if err := json.Unmarshal(raw, &e); err != nil || e.GUID == "" {
		return
	}
	b.downloadsMu.Lock()
	defer b.downloadsMu.Unlock()
	if b.downloads == nil {
		b.downloads = map[string]*DownloadEntry{}
	}
	path := ""
	if b.downloadDir != "" && e.SuggestedFilename != "" {
		base := filepath.Base(e.SuggestedFilename)
		if base != "." && base != ".." {
			path = filepath.Join(b.downloadDir, base)
		}
	}
	if _, exists := b.downloads[e.GUID]; !exists {
		if len(b.downloadOrder) >= maxDownloads {
			oldest := b.downloadOrder[0]
			b.downloadOrder = b.downloadOrder[1:]
			delete(b.downloads, oldest)
		}
		b.downloadOrder = append(b.downloadOrder, e.GUID)
	}
	b.downloads[e.GUID] = &DownloadEntry{
		GUID:              e.GUID,
		URL:               e.URL,
		SuggestedFilename: e.SuggestedFilename,
		State:             "inProgress",
		Path:              path,
		SessionID:         sessionID,
	}
}

func (b *Browser) recordDownloadProgress(raw json.RawMessage) {
	var e struct {
		GUID          string `json:"guid"`
		State         string `json:"state"`
		ReceivedBytes int64  `json:"receivedBytes"`
		TotalBytes    int64  `json:"totalBytes"`
		FilePath      string `json:"filePath"`
	}
	if err := json.Unmarshal(raw, &e); err != nil || e.GUID == "" {
		return
	}
	b.downloadsMu.Lock()
	if b.downloads == nil {
		b.downloads = map[string]*DownloadEntry{}
	}
	d, ok := b.downloads[e.GUID]
	if !ok {
		if len(b.downloadOrder) >= maxDownloads {
			oldest := b.downloadOrder[0]
			b.downloadOrder = b.downloadOrder[1:]
			delete(b.downloads, oldest)
		}
		d = &DownloadEntry{GUID: e.GUID}
		b.downloads[e.GUID] = d
		b.downloadOrder = append(b.downloadOrder, e.GUID)
	}
	if e.State != "" {
		d.State = e.State
	}
	d.ReceivedBytes = e.ReceivedBytes
	d.TotalBytes = e.TotalBytes
	if e.FilePath != "" {
		d.Path = e.FilePath
	}
	b.recordDownloadTerminalLocked(d)
	b.downloadsMu.Unlock()
	b.signalDownloadNotify()
}

type fileChooserEvent struct {
	SessionID     string `json:"-"`
	BackendNodeID int64  `json:"backendNodeId"`
	Mode          string `json:"mode"`
}
