package kite

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// maxScreencastFrames and maxScreencastBytes bound recording memory.
const (
	maxScreencastFrames = 600
	maxScreencastBytes  = 64 * 1024 * 1024
)

// ScreencastOptions controls StartScreencast.
type ScreencastOptions struct {
	// Format is "png" (default) or "jpeg".
	Format string
	// Quality applies to jpeg (0-100).
	Quality int
	// MaxWidth and MaxHeight cap the frame size.
	MaxWidth, MaxHeight int
	// EveryNthFrame records every nth frame (1 = all).
	EveryNthFrame int
}

// StartScreencast starts recording frames of the page.
func (p *Page) StartScreencast(ctx context.Context, opts ...ScreencastOptions) error {
	opt := ScreencastOptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	if opt.Format == "" {
		opt.Format = "png"
	}
	if opt.Format != "png" && opt.Format != "jpeg" {
		return fmt.Errorf("screencast: unsupported format %q", opt.Format)
	}

	p.screencastMu.Lock()
	if p.screencastOn {
		p.screencastMu.Unlock()
		return errors.New("screencast already running")
	}
	p.screencastOn = true
	p.screencastFormat = opt.Format
	p.screencastFrames = nil
	p.screencastMu.Unlock()

	params := map[string]any{"format": opt.Format}
	if opt.Quality > 0 {
		params["quality"] = opt.Quality
	}
	if opt.MaxWidth > 0 {
		params["maxWidth"] = opt.MaxWidth
	}
	if opt.MaxHeight > 0 {
		params["maxHeight"] = opt.MaxHeight
	}
	if opt.EveryNthFrame > 0 {
		params["everyNthFrame"] = opt.EveryNthFrame
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.startScreencast", params, nil); err != nil {
		p.screencastMu.Lock()
		p.screencastOn = false
		p.screencastMu.Unlock()
		return err
	}
	return nil
}

// StopScreencast stops recording and writes the collected frames to dir as
// frame-NNNN.<format>. It returns the written paths.
func (p *Page) StopScreencast(ctx context.Context, dir string) ([]string, error) {
	p.screencastMu.Lock()
	if !p.screencastOn {
		p.screencastMu.Unlock()
		return nil, errors.New("screencast not running")
	}
	p.screencastOn = false
	frames := p.screencastFrames
	bytesCount := p.screencastBytes
	format := p.screencastFormat
	p.screencastFrames = nil
	p.screencastBytes = 0
	p.screencastMu.Unlock()

	if err := p.b.conn.Call(ctx, p.SessionID, "Page.stopScreencast", nil, nil); err != nil {
		p.screencastMu.Lock()
		if !p.screencastOn && len(p.screencastFrames) == 0 {
			p.screencastOn = true
			p.screencastFrames = frames
			p.screencastBytes = bytesCount
		}
		p.screencastMu.Unlock()
		return nil, err
	}
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(frames))
	for i, frame := range frames {
		data, err := base64.StdEncoding.DecodeString(frame)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(dir, fmt.Sprintf("frame-%04d.%s", i+1, format))
		if err := writeFileAtomic0600(path, data); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// collectScreencastFrame stores one frame and acknowledges it. It runs on the
// CDP read loop, so the ack is sent from a goroutine (Call cannot run there).
func (b *Browser) collectScreencastFrame(sessionID string, raw json.RawMessage) {
	var e struct {
		Data      string `json:"data"`
		SessionID int    `json:"sessionId"`
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return
	}
	if p := b.pageForSession(sessionID); p != nil {
		p.screencastMu.Lock()
		if p.screencastOn && len(p.screencastFrames) < maxScreencastFrames {
			if p.screencastBytes+len(e.Data) <= maxScreencastBytes {
				p.screencastFrames = append(p.screencastFrames, e.Data)
				p.screencastBytes += len(e.Data)
			}
		}
		p.screencastMu.Unlock()
	}
	b.workerWG.Add(1)
	go func(frameAck int) {
		defer b.workerWG.Done()
		ctx, cancel := context.WithTimeout(b.lifeContext(), 5*time.Second)
		defer cancel()
		_ = b.conn.Call(ctx, sessionID, "Page.screencastFrameAck", map[string]any{"sessionId": frameAck}, nil)
	}(e.SessionID)
}

// FramesToMP4 encodes screencast frame files (frame-NNNN.png|jpeg, as written
// by StopScreencast) into an MP4 using ffmpeg. It tries H.264 encoders in
// order and falls back to mpeg4. KITE_FFMPEG overrides the ffmpeg binary and
// KITE_FFMPEG_ENCODER pins a single encoder.
func FramesToMP4(ctx context.Context, frames []string, out string, fps int) error {
	if len(frames) == 0 {
		return errors.New("frames to mp4: no frames")
	}
	if strings.HasPrefix(filepath.Base(out), "-") || strings.HasPrefix(out, "-") {
		return fmt.Errorf("frames to mp4: invalid output path %q", out)
	}
	if fps <= 0 {
		fps = 10
	}
	bin := os.Getenv("KITE_FFMPEG")
	if bin == "" {
		var err error
		bin, err = exec.LookPath("ffmpeg")
		if err != nil {
			return fmt.Errorf("frames to mp4: ffmpeg not found: %w", err)
		}
	}
	ext := filepath.Ext(frames[0])
	if ext == "" {
		return errors.New("frames to mp4: frames have no extension")
	}
	pattern := filepath.Join(filepath.Dir(frames[0]), "frame-%04d"+ext)
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		return err
	}

	encoders := []string{"libx264", "libopenh264", "h264_mf", "mpeg4"}
	if pinned := os.Getenv("KITE_FFMPEG_ENCODER"); pinned != "" {
		if err := validateFFmpegEncoder(pinned); err != nil {
			return fmt.Errorf("frames to mp4: %w", err)
		}
		encoders = []string{pinned}
	}
	var lastErr error
	for _, enc := range encoders {
		err := runFFmpeg(ctx, bin, pattern, out, fps, enc)
		if err == nil {
			_ = os.Chmod(out, 0o600)
			return nil
		}
		lastErr = err
		_ = os.Remove(out)
	}
	return lastErr
}

type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if rem := b.max - b.buf.Len(); rem > 0 {
		if len(p) > rem {
			_, _ = b.buf.Write(p[:rem])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func runFFmpeg(ctx context.Context, bin, pattern, out string, fps int, encoder string) error {
	cmd := exec.CommandContext(ctx, bin, "-y", "-loglevel", "error",
		"-framerate", strconv.Itoa(fps),
		"-start_number", "1",
		"-i", pattern,
		"-c:v", encoder, "-pix_fmt", "yuv420p",
		out)
	cmd.Env = scrubChildEnv(os.Environ())
	stderr := &limitedBuffer{max: 64 * 1024}
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg (%s): %w: %s", encoder, err, RedactSecrets(strings.TrimSpace(stderr.buf.String())))
	}
	return nil
}
