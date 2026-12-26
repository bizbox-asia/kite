package kite

import (
	"testing"
)

func TestCriticalAttachedToTargetAndRouteDefaults(t *testing.T) {
	if !isCriticalCDPEvent("Target.attachedToTarget") {
		t.Fatal("Target.attachedToTarget must be classified as critical CDP event")
	}

	b := newBrowser(nil)
	if b.routeDelaySem == nil {
		t.Fatal("expected per-Browser routeDelaySem to be initialized")
	}
}
