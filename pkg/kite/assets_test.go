package kite

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadAssetsDedupesAndIsolatesErrors(t *testing.T) {
	payloadA := []byte("hello-image-bytes")
	payloadB := []byte("second-pdf-bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a1.png", "/a2.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(payloadA)
		case "/b.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(payloadB)
		case "/big.bin":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(make([]byte, 2048))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	res, err := DownloadAssets(context.Background(), AssetDownloadOptions{
		URLs: []string{
			srv.URL + "/a1.png",
			srv.URL + "/a2.png", // duplicate payload -> skipped
			srv.URL + "/b.pdf",
			srv.URL + "/big.bin", // exceeds MaxBytes
			srv.URL + "/missing.png",
		},
		SaveDir:     dir,
		MaxBytes:    1024,
		Concurrency: 2,
		Dedupe:      true,
		URLPolicy:   func(string) error { return nil },
	})
	if err != nil {
		t.Fatalf("DownloadAssets: %v", err)
	}
	if len(res.Downloaded) != 2 {
		t.Fatalf("downloaded = %+v, want 2", res.Downloaded)
	}
	if len(res.Skipped) != 1 {
		t.Fatalf("skipped = %+v, want 1", res.Skipped)
	}
	if len(res.Errors) != 2 {
		t.Fatalf("errors = %+v, want 2", res.Errors)
	}
	for _, entry := range res.Downloaded {
		b, rErr := os.ReadFile(filepath.Join(dir, entry.File))
		if rErr != nil || len(b) == 0 {
			t.Fatalf("saved asset %q unreadable: err=%v len=%d", entry.File, rErr, len(b))
		}
	}
}

func TestDownloadAssetsEnforcesURLPolicy(t *testing.T) {
	dir := t.TempDir()
	blocked := errors.New("ssrf blocked")
	res, err := DownloadAssets(context.Background(), AssetDownloadOptions{
		URLs:      []string{"http://127.0.0.1/secret.png"},
		SaveDir:   dir,
		URLPolicy: func(string) error { return blocked },
	})
	if err != nil {
		t.Fatalf("DownloadAssets: %v", err)
	}
	if len(res.Downloaded) != 0 || len(res.Errors) != 1 {
		t.Fatalf("expected 0 downloaded and 1 error, got %+v", res)
	}
}
