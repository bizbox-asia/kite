package kite

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestDialogDenyByDefaultLoggedAndOneShot(t *testing.T) {
	b := newBrowser(nil)
	defer close(b.stopEvents)

	// Default policy must be Accept=false (deny-by-default).
	pol := b.resolveDialogPolicy("confirm")
	if pol.Accept {
		t.Fatalf("expected default DialogPolicy.Accept=false, got true")
	}

	// Set a one-shot accept for "prompt".
	b.SetDialogPolicy(DialogPolicy{
		Accept:     true,
		PromptText: "hello",
		DialogType: "prompt",
		OneShot:    true,
	})
	// Non-matching type ("alert") should still deny and NOT consume the prompt one-shot.
	if got := b.resolveDialogPolicy("alert"); got.Accept {
		t.Fatalf("alert should still be denied while prompt one-shot is armed")
	}
	// Matching type ("prompt") should accept once, then revert to deny-by-default.
	if got := b.resolveDialogPolicy("prompt"); !got.Accept || got.PromptText != "hello" {
		t.Fatalf("first prompt policy = %+v, want Accept=true PromptText=hello", got)
	}
	if got := b.resolveDialogPolicy("prompt"); got.Accept {
		t.Fatalf("second prompt after one-shot should revert to Accept=false")
	}

	// Dialog event logging
	b.recordDialogEvent("s1", "t1", json.RawMessage(`{"type":"confirm","message":"Delete?","url":"https://a.test"}`), DialogPolicy{Accept: false})
	dialogs := b.Dialogs()
	if len(dialogs) != 1 || dialogs[0].Type != "confirm" || dialogs[0].Action != "dismiss" || dialogs[0].Message != "Delete?" {
		t.Fatalf("Dialogs() = %+v", dialogs)
	}
}

func TestDialogDenyByDefaultLiveConfirm(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, `confirm('Proceed?')`)
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "false" {
		t.Fatalf("default confirm() = %q, want false (deny-by-default)", v.String())
	}
	if len(b.Dialogs()) == 0 {
		t.Fatal("expected dialog event to be logged in Browser.Dialogs()")
	}
}
