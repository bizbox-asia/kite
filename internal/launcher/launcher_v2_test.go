package launcher

import (
	"slices"
	"testing"
)

func TestValidateExtraArgsRejectsSplitProxyServerCredentials(t *testing.T) {
	if err := ValidateExtraArgs([]string{"--proxy-server", "http://user:pass@127.0.0.1:8080"}, false); err == nil {
		t.Fatalf("expected split --proxy-server with credentials to be rejected")
	}
	if err := ValidateExtraArgs([]string{"--proxy-server", "http://127.0.0.1:8080"}, false); err != nil {
		t.Fatalf("unexpected error for credential-free split --proxy-server: %v", err)
	}
	args := launchArgs(Options{ExtraArgs: []string{"--proxy-server", "http://127.0.0.1:8080"}}, t.TempDir(), 0)
	if !slices.Contains(args, "--webrtc-ip-handling-policy=disable_non_proxied_udp") {
		t.Fatalf("expected WebRTC policy flag for split --proxy-server, got %v", args)
	}
}
