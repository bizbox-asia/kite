package kite

import (
	"encoding/json"
	"testing"
)

func TestUnifiedEventSeqAndObserveBundle(t *testing.T) {
	log := NewEventLog()
	log.AddConsole(ConsoleEntry{Level: "log", Text: "c1"})
	log.AddError(PageError{Text: "e1"})
	wsRaw, _ := json.Marshal(map[string]any{
		"requestId": "r1",
		"timestamp": 1.0,
		"response":  map[string]any{"opcode": 1, "payloadData": "hi"},
	})
	log.RecordWSFrame("s1", "t1", "sent", wsRaw)
	log.AddError(PageError{Text: "e2"})

	errs := log.Errors()
	if len(errs) != 2 {
		t.Fatalf("Errors len = %d, want 2", len(errs))
	}
	if errs[0].Seq != 2 || errs[1].Seq != 4 {
		t.Fatalf("unified error seq = [%d, %d], want [2, 4]", errs[0].Seq, errs[1].Seq)
	}

	sinceErrs := log.ErrorsSince(2)
	if len(sinceErrs) != 1 || sinceErrs[0].Text != "e2" {
		t.Fatalf("ErrorsSince(2) = %+v, want [e2]", sinceErrs)
	}

	sinceWS := log.WebSocketsSince(2)
	if len(sinceWS) != 1 || sinceWS[0].Payload != "hi" {
		t.Fatalf("WebSocketsSince(2) = %+v, want [hi]", sinceWS)
	}

	b := &Browser{log: log}
	bundle := b.Observe(1, false)
	if bundle.Seq != 4 {
		t.Fatalf("Observe.Seq = %d, want 4", bundle.Seq)
	}
	if len(bundle.Console) != 0 || len(bundle.Errors) != 2 || len(bundle.WebSockets) != 1 {
		t.Fatalf("Observe(1) = %+v", bundle)
	}
}
