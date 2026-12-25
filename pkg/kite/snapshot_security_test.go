package kite

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSnapshotMasksPasswordValue(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/password")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(snap.Tree, `textbox "Password"`) {
		t.Fatalf("snapshot missing password textbox:\n%s", snap.Tree)
	}
	nodesJSON, _ := json.Marshal(snap.Nodes)
	for _, blob := range []string{snap.Tree, snap.String(), string(nodesJSON)} {
		if strings.Contains(blob, "hunter2") {
			t.Fatalf("snapshot leaked hunter2: %s", blob)
		}
	}
	var pw, user, empty *Node
	for i := range snap.Nodes {
		n := &snap.Nodes[i]
		switch n.Name {
		case "Password":
			pw = n
		case "User":
			user = n
		case "Empty password":
			empty = n
		}
	}
	if pw == nil || user == nil || empty == nil {
		t.Fatalf("nodes = %+v", snap.Nodes)
	}
	if !pw.Sensitive || pw.Value != "" || pw.Attrs["value"] != "[redacted]" {
		t.Fatalf("password node = %+v", *pw)
	}
	if user.Sensitive || user.Value != "alice" || user.Attrs["value"] != "alice" {
		t.Fatalf("user node = %+v", *user)
	}
	if !empty.Sensitive || empty.Value != "" || (empty.Attrs["value"] != "" && empty.Attrs["value"] != "[redacted]") {
		t.Fatalf("empty password node = %+v", *empty)
	}
}

func TestFillThenSnapshotStillMasks(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/password")
	if err != nil {
		t.Fatal(err)
	}
	snap1, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap1.Tree, `textbox "Password"`)
	if err := p.Fill(ctx, ref, "s3cr3t!"); err != nil {
		t.Fatal(err)
	}
	dom, err := p.Eval(ctx, "document.getElementById('pw').value")
	if err != nil || dom.String() != "s3cr3t!" {
		t.Fatalf("DOM value = %q err=%v", dom.String(), err)
	}
	snap2, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(snap2.Nodes)
	for _, blob := range []string{snap2.Tree, snap2.String(), string(data)} {
		if strings.Contains(blob, "s3cr3t!") || strings.Contains(blob, "hunter2") {
			t.Fatalf("snapshot leaked password: %s", blob)
		}
	}
	ref2 := refAfter(t, snap2.Tree, `textbox "Password"`)
	got, err := p.GetAttribute(ctx, ref2, "value")
	if err != nil || got != "[redacted]" {
		t.Fatalf("GetAttribute value = %q err=%v", got, err)
	}
	found, err := p.Find("s3cr3t!")
	if err != nil || len(found) != 0 {
		t.Fatalf("Find secret = %+v err=%v", found, err)
	}
}

func TestGetAttributeMasksPasswordCachedAndLive(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/password")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `textbox "Password"`)
	if got, err := p.GetAttribute(ctx, ref, "value"); err != nil || got != "[redacted]" {
		t.Fatalf("cached value = %q err=%v", got, err)
	}
	p.invalidateCache()
	if got, err := p.GetAttribute(ctx, ref, "value"); err != nil || got != "[redacted]" {
		t.Fatalf("live value = %q err=%v", got, err)
	}
	if got, err := p.GetAttribute(ctx, ref, "type"); err != nil || got != "password" {
		t.Fatalf("type = %q err=%v", got, err)
	}
	if got, err := p.GetAttribute(ctx, ref, "disabled"); err != nil || got != "false" {
		t.Fatalf("disabled = %q err=%v", got, err)
	}
}

func TestIncludeSensitiveValuesOptIn(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/password")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx, SnapshotOptions{IncludeSensitiveValues: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(snap.Tree, "hunter2") {
		t.Fatalf("opt-in snapshot missing value:\n%s", snap.Tree)
	}
	ref := refAfter(t, snap.Tree, `textbox "Password"`)
	if got, err := p.GetAttribute(ctx, ref, "value"); err != nil || got != "hunter2" {
		t.Fatalf("opt-in GetAttribute = %q err=%v", got, err)
	}
	def, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(def.Tree, "hunter2") {
		t.Fatalf("default snapshot leaked after opt-in:\n%s", def.Tree)
	}
	if got, err := p.GetAttribute(ctx, ref, "value"); err != nil || got != "[redacted]" {
		t.Fatalf("GetAttribute after default snapshot = %q err=%v", got, err)
	}
}

func TestSnapshotMasksPasswordAfterJSChange(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, "document.getElementById('pw').value = 'changedByJS'"); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(snap.Tree, "changedByJS") || strings.Contains(snap.String(), "changedByJS") {
		t.Fatalf("snapshot leaked changedByJS:\n%s", snap.Tree)
	}
	ref := refAfter(t, snap.Tree, `textbox "Password"`)
	if got, err := p.GetAttribute(ctx, ref, "value"); err != nil || got != "[redacted]" {
		t.Fatalf("GetAttribute = %q err=%v", got, err)
	}
}
