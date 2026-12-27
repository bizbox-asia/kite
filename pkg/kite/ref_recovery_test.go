package kite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newRefRecoveryServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	page := func(title, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>%s</title></head><body>%s</body></html>", title, body)
		}
	}
	mux.HandleFunc("/mutate", page("Mutate", `<button id="save" onclick="window.__hit=(window.__hit||0)+1">Save Book</button><script>
window.replaceOne = () => {
  const old = document.getElementById('save');
  const stub = document.createElement('button'); stub.textContent = 'Stub';
  const btn = document.createElement('button'); btn.id = 'save'; btn.textContent = 'Save Book';
  btn.onclick = () => { window.__hit = (window.__hit||0) + 1; };
  old.parentNode.insertBefore(stub, old);
  old.parentNode.insertBefore(btn, old);
  old.remove();
};
window.replaceTwo = () => {
  document.body.innerHTML = '<button>Stub</button><button onclick="window.__hit=(window.__hit||0)+1">Save Book</button><button onclick="window.__hit=(window.__hit||0)+1">Save Book</button>';
};
window.removeAll = () => {
  document.body.innerHTML = '<button>Other</button>';
};
</script>`))
	mux.HandleFunc("/other", page("Other", `<button>Save Book</button>`))
	return httptest.NewServer(mux)
}

func TestRecoverRefAfterDOMReplacement(t *testing.T) {
	srv := newRefRecoveryServer(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/mutate")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	oldRef := refAfter(t, snap.Tree, `button "Save Book"`)

	if _, err := p.Eval(ctx, "window.replaceOne()"); err != nil {
		t.Fatal(err)
	}
	rec, err := p.RecoverRef(ctx, oldRef)
	if err != nil {
		t.Fatalf("RecoverRef: %v", err)
	}
	if rec.NewRef == "" || rec.NewRef == oldRef {
		t.Fatalf("recovery = %+v, want a different new_ref from %q", rec, oldRef)
	}
	if err := p.Click(ctx, rec.NewRef, 2*time.Second); err != nil {
		t.Fatalf("click recovered ref: %v", err)
	}
	v, err := p.Eval(ctx, "window.__hit || 0")
	if err != nil {
		t.Fatal(err)
	}
	var hit int
	if err := v.Unmarshal(&hit); err != nil {
		t.Fatal(err)
	}
	if hit != 1 {
		t.Fatalf("__hit = %d, want 1", hit)
	}
}

func TestRecoverRefFailsWhenTargetGoneOrAmbiguous(t *testing.T) {
	srv := newRefRecoveryServer(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/mutate")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	oldRef := refAfter(t, snap.Tree, `button "Save Book"`)

	if _, err := p.Eval(ctx, "window.replaceTwo()"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RecoverRef(ctx, oldRef); !errors.Is(err, ErrStaleRef) {
		t.Fatalf("ambiguous RecoverRef err = %v, want ErrStaleRef", err)
	}

	if err := p.Navigate(ctx, srv.URL+"/mutate"); err != nil {
		t.Fatal(err)
	}
	snap, err = p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	oldRef = refAfter(t, snap.Tree, `button "Save Book"`)
	if _, err := p.Eval(ctx, "window.removeAll()"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RecoverRef(ctx, oldRef); !errors.Is(err, ErrStaleRef) {
		t.Fatalf("gone RecoverRef err = %v, want ErrStaleRef", err)
	}
}

func TestRecoverRefRefusesAcrossNavigation(t *testing.T) {
	srv := newRefRecoveryServer(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/mutate")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	oldRef := refAfter(t, snap.Tree, `button "Save Book"`)

	if err := p.Navigate(ctx, srv.URL+"/other"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RecoverRef(ctx, oldRef); !errors.Is(err, ErrStaleRef) {
		t.Fatalf("cross-navigation RecoverRef err = %v, want ErrStaleRef", err)
	}
}
