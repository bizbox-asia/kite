package kite

import (
	"context"
	"testing"
)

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
