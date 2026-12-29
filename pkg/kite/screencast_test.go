package kite

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestScreencast(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.StopScreencast(ctx, ""); err == nil {
		t.Fatal("stop without start should fail")
	}
	if err := p.StartScreencast(ctx, ScreencastOptions{Format: "png", MaxWidth: 320, MaxHeight: 200}); err != nil {
		t.Fatal(err)
	}
	if err := p.StartScreencast(ctx); err == nil {
		t.Fatal("double start should fail")
	}
	for i := 0; i < 5; i++ {
		if _, err := p.Eval(ctx, `() => {
			document.body.style.background = document.body.style.background === 'red' ? 'blue' : 'red';
			return true;
		}`); err != nil {
			t.Fatal(err)
		}
		time.Sleep(150 * time.Millisecond)
	}
	dir := t.TempDir()
	paths, err := p.StopScreencast(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no frames recorded")
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 8 || data[1] != 'P' || data[2] != 'N' || data[3] != 'G' {
		t.Fatalf("frame is not a PNG: % x", data[:8])
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Log("ffmpeg not installed: skipping mp4 check")
		return
	}
	video := filepath.Join(dir, "video.mp4")
	if err := FramesToMP4(ctx, paths, video, 10); err != nil {
		t.Fatal(err)
	}
	vb, err := os.ReadFile(video)
	if err != nil {
		t.Fatal(err)
	}
	if len(vb) < 32 || string(vb[4:8]) != "ftyp" {
		t.Fatalf("not an MP4 (%d bytes)", len(vb))
	}
}

func TestStopScreencastErrorPreservesState(t *testing.T) {
	conn := newMockCDP(t, func(method string, n int) mockCDPResponse {
		if method == "Page.stopScreencast" {
			return mockCDPResponse{errMsg: "stop failed"}
		}
		return mockCDPResponse{result: map[string]any{}}
	})
	p := &Page{
		b:                &Browser{conn: conn},
		SessionID:        "s1",
		screencastOn:     true,
		screencastFormat: "png",
		screencastFrames: []string{"AAAA", "BBBB"},
		screencastBytes:  8,
	}
	if _, err := p.StopScreencast(context.Background(), t.TempDir()); err == nil {
		t.Fatal("expected StopScreencast error")
	}
	if !p.screencastOn || len(p.screencastFrames) != 2 || p.screencastBytes != 8 {
		t.Fatalf("state not preserved after stop failure: on=%v frames=%d bytes=%d",
			p.screencastOn, len(p.screencastFrames), p.screencastBytes)
	}
}
