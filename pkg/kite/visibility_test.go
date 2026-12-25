package kite

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestReadVisibilityDefault(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/visibility")
	if err != nil {
		t.Fatal(err)
	}
	md, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"HiddenAnswer", "[Sign in](/signin)", "OpenAnswer", "Ghost link"} {
		if !strings.Contains(md, want) {
			t.Errorf("read missing %q:\n%s", want, md)
		}
	}
	for _, bad := range []string{"Secret", "HiddenByVisibility", "HiddenByContentVisibility"} {
		if strings.Contains(md, bad) {
			t.Errorf("read unexpectedly contains %q:\n%s", bad, md)
		}
	}
}

func TestReadClosedDetailsModes(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/visibility")
	if err != nil {
		t.Fatal(err)
	}
	mark, err := p.Read(ctx, ReadOptions{ClosedDetails: "mark"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mark, "[collapsed details: Question]") || !strings.Contains(mark, "HiddenAnswer") {
		t.Fatalf("mark read = %q", mark)
	}
	omit, err := p.Read(ctx, ReadOptions{ClosedDetails: "omit"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(omit, "HiddenAnswer") {
		t.Fatalf("omit read still contains answer: %q", omit)
	}
	if !strings.Contains(omit, "Question") || !strings.Contains(omit, "OpenAnswer") {
		t.Fatalf("omit read missing summary/open content: %q", omit)
	}
	expand, err := p.Read(ctx, ReadOptions{ClosedDetails: "expand"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(expand, "HiddenAnswer") || strings.Contains(expand, "[collapsed details:") {
		t.Fatalf("expand read = %q", expand)
	}
	if _, err := p.Read(ctx, ReadOptions{ClosedDetails: "bogus"}); err == nil || !strings.Contains(err.Error(), "closed_details") {
		t.Fatalf("bogus closed_details err = %v", err)
	}
}

func TestReadIncludeHidden(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/visibility")
	if err != nil {
		t.Fatal(err)
	}
	md, err := p.Read(ctx, ReadOptions{IncludeHidden: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Secret", "HiddenByVisibility", "HiddenByContentVisibility", "HiddenAnswer", "Sign in"} {
		if !strings.Contains(md, want) {
			t.Errorf("include_hidden read missing %q:\n%s", want, md)
		}
	}
	def, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"Secret", "HiddenByVisibility", "HiddenByContentVisibility"} {
		if strings.Contains(def, bad) {
			t.Errorf("default read contains hidden %q", bad)
		}
	}
}

func TestSnapshotVisibilityDefault(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/visibility")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`link "Sign in"`, `button "Answer button"`, `link "Ghost link"`} {
		if !strings.Contains(snap.Tree, want) {
			t.Errorf("snapshot missing %q:\n%s", want, snap.Tree)
		}
	}
	if strings.Contains(snap.Tree, "Secret button") {
		t.Errorf("snapshot contains hidden button:\n%s", snap.Tree)
	}
	if snap.RefCount != len(snap.Nodes) {
		t.Errorf("RefCount = %d, len(Nodes) = %d", snap.RefCount, len(snap.Nodes))
	}
}

func TestSnapshotClosedDetailsAndIncludeHidden(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/visibility")
	if err != nil {
		t.Fatal(err)
	}
	omit, err := p.Snapshot(ctx, SnapshotOptions{ClosedDetails: "omit"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(omit.Tree, `button "Answer button"`) {
		t.Fatalf("omit snapshot still has closed content:\n%s", omit.Tree)
	}
	if !strings.Contains(omit.Tree, `link "Sign in"`) {
		t.Fatalf("omit snapshot lost display:contents link:\n%s", omit.Tree)
	}
	hidden, err := p.Snapshot(ctx, SnapshotOptions{IncludeHidden: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(hidden.Tree, `button "Secret button"`) {
		t.Fatalf("include_hidden snapshot missing secret button:\n%s", hidden.Tree)
	}
	if _, err := p.Snapshot(ctx, SnapshotOptions{ClosedDetails: "bogus"}); err == nil || !strings.Contains(err.Error(), "closed_details") {
		t.Fatalf("bogus snapshot closed_details err = %v", err)
	}
	marked, err := p.Snapshot(ctx, SnapshotOptions{ClosedDetails: "mark"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(marked.Tree, "[collapsed details: Question]") {
		t.Fatalf("mark snapshot missing marker:\n%s", marked.Tree)
	}
}

func TestSnapshotMetadataCounts(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/visibility")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snap.SkippedHidden != 3 || snap.Truncated {
		t.Fatalf("visibility metadata skipped=%d truncated=%v", snap.SkippedHidden, snap.Truncated)
	}
	if err := p.Navigate(ctx, base+"/many"); err != nil {
		t.Fatal(err)
	}
	many, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !many.Truncated || many.RefCount != 400 || len(many.Nodes) != 400 {
		t.Fatalf("many metadata truncated=%v refs=%d nodes=%d", many.Truncated, many.RefCount, len(many.Nodes))
	}
}

func TestReadNestedDetailsAndTemplate(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '<details id="outer"><summary>Q1</summary><p>OuterAnswer</p><details id="inner"><summary>Q2</summary><p>DeepAnswer</p></details></details><template><p>TemplateText</p></template>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	md, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "OuterAnswer") || !strings.Contains(md, "DeepAnswer") {
		t.Fatalf("default nested read = %q", md)
	}
	if strings.Contains(md, "TemplateText") {
		t.Fatalf("read leaked template content: %q", md)
	}
	omit, err := p.Read(ctx, ReadOptions{ClosedDetails: "omit"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(omit, "OuterAnswer") || strings.Contains(omit, "DeepAnswer") {
		t.Fatalf("omit nested read = %q", omit)
	}
}

func TestSnapshotAccessibleNamesAndARIAStates(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '' +
			'<label for="u">Username</label><input id="u" required aria-invalid="true">' +
			'<label><input id="cb" type="checkbox"> Remember me</label>' +
			'<span id="lbl">Billing ZIP</span><input aria-labelledby="lbl">' +
			'<button aria-expanded="false" aria-pressed="true">Menu</button>' +
			'<input type="number" aria-label="Qty">';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`textbox "Username"`,
		`required`,
		`invalid`,
		`checkbox "Remember me"`,
		`checked=false`,
		`textbox "Billing ZIP"`,
		`button "Menu"`,
		`expanded=false`,
		`pressed=true`,
		`spinbutton "Qty"`,
	} {
		if !strings.Contains(snap.Tree, want) {
			t.Errorf("snapshot missing %q:\n%s", want, snap.Tree)
		}
	}
}

func TestSnapshotMaxNodesAndCompactMode(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/static500")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = Array.from({length: 10}, (_, i) => '<button>Btn' + i + '</button>').join('');
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	capped, err := p.Snapshot(ctx, SnapshotOptions{MaxNodes: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !capped.Truncated || capped.RefCount != 3 {
		t.Fatalf("expected Truncated=true and RefCount=3, got Truncated=%v RefCount=%d", capped.Truncated, capped.RefCount)
	}
	if !strings.Contains(capped.String(), "Truncated: true") {
		t.Fatalf("expected Truncated: true in Snapshot.String(): %s", capped.String())
	}
	full, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := p.Snapshot(ctx, SnapshotOptions{Compact: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(compact.Tree) >= len(full.Tree) {
		t.Fatalf("expected compact tree (%d bytes) < default tree (%d bytes)", len(compact.Tree), len(full.Tree))
	}
}

func TestSnapshotMutationCacheAndDiffMode(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => { document.body.innerHTML = '<button id="b1">One</button>'; return true; }`); err != nil {
		t.Fatal(err)
	}
	s1, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !s2.CacheHit || s2.Tree != s1.Tree {
		t.Fatalf("expected CacheHit=true on unchanged DOM, got CacheHit=%v", s2.CacheHit)
	}

	// Mutate DOM and take diff snapshot.
	if _, err := p.Eval(ctx, `() => { const b = document.createElement('button'); b.textContent = 'Two'; document.body.appendChild(b); return true; }`); err != nil {
		t.Fatal(err)
	}
	s3, err := p.Snapshot(ctx, SnapshotOptions{Diff: true})
	if err != nil {
		t.Fatal(err)
	}
	if s3.CacheHit {
		t.Fatal("expected CacheHit=false after DOM mutation")
	}
	if !strings.Contains(s3.Diff, "+") || !strings.Contains(s3.Diff, "Two") {
		t.Fatalf("expected diff with added button Two, got:\n%s", s3.Diff)
	}
}
