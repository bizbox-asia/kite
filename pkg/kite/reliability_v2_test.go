package kite

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDialogOneShotCASAndRouteListFields(t *testing.T) {
	b := &Browser{}
	b.SetDialogPolicy(DialogPolicy{Accept: true, DialogType: "alert", OneShot: true})

	var accepts atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.resolveDialogPolicy("alert").Accept {
				accepts.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := accepts.Load(); got != 1 {
		t.Fatalf("OneShot concurrent accepts = %d, want 1", got)
	}

	b.routes = []routeRule{{
		pattern: "https://example.com/*",
		resp:    RouteResponse{Action: "fulfill", Method: "POST", ResourceType: "Fetch", Status: 201},
	}}
	list := b.RouteList()
	if len(list) != 1 || list[0].Method != "POST" || list[0].ResourceType != "Fetch" {
		t.Fatalf("RouteList() = %+v, want Method=POST ResourceType=Fetch", list)
	}
}

func TestEventLogResetAllAndBodyBudget(t *testing.T) {
	log := NewEventLog()
	log.AddConsole(ConsoleEntry{Text: "hi"})
	log.AddError(PageError{Text: "err"})
	b := &Browser{log: log}
	b.recordDialogEvent("s1", "t1", json.RawMessage(`{"type":"alert","message":"yo"}`), DialogPolicy{})
	b.ResetAllEvents()
	if len(log.Console()) != 0 || len(log.Errors()) != 0 || len(b.Dialogs()) != 0 {
		t.Fatalf("ResetAllEvents did not clear all buffers")
	}

	// Body budget cap (16 MiB): inserting 20 x 1 MiB bodies should keep total <= 16 MiB
	big := strings.Repeat("a", 1024*1024)
	for i := 0; i < 20; i++ {
		id := string(rune('a'+i)) + "-req"
		log.UpsertRequest(NetworkEntry{
			ID:                id,
			URL:               "https://example.com/" + id,
			Method:            "GET",
			Body:              big,
			BodyCaptureStatus: "ok",
		})
	}
	totalBytes := 0
	for _, e := range log.Network() {
		totalBytes += len(e.Body)
	}
	if totalBytes > 16*1024*1024 {
		t.Fatalf("EventLog total body bytes = %d, want <= 16 MiB", totalBytes)
	}
}

func TestWithCaptureBodiesEagerCapture(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hello":"eager-body"}`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithCaptureBodies(4096))
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = p

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, e := range b.Network() {
			if strings.Contains(e.Body, "eager-body") {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("expected eager body capture for text/json response, got %+v", b.Network())
}
