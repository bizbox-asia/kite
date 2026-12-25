package kite

import (
	"context"
	"testing"
	"time"
)

func TestWebRTCLeakSelfTestWithEnforcedPolicy(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Launch with --webrtc-ip-handling-policy=disable_non_proxied_udp via ExtraArgs
	// (same flag added automatically when WithProxy is set).
	b, err := Launch(ctx,
		WithHeadless(true),
		WithNoSandbox(true),
		WithExtraArgs([]string{"--webrtc-ip-handling-policy=disable_non_proxied_udp"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, "about:blank")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.CheckWebRTCLeak(ctx)
	if err != nil {
		t.Fatalf("CheckWebRTCLeak failed: %v", err)
	}
	if rep.Status == "fail" {
		t.Fatalf("unexpected WebRTC leak: %+v", rep)
	}
}
