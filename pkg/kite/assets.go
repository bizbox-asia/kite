package kite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	defaultAssetMaxBytes    = 10 * 1024 * 1024 // 10 MiB per file
	defaultAssetConcurrency = 3
	maxAssetConcurrency     = 8
)

// AssetDownloadOptions configures DownloadAssets.
type AssetDownloadOptions struct {
	URLs        []string
	SaveDir     string
	MaxBytes    int64
	Concurrency int
	Dedupe      bool
	Timeout     time.Duration
	URLPolicy   func(string) error
	// CheckRedirect is optional; when nil, URLPolicy is applied to every redirect.
	Client *http.Client
}

// AssetEntry describes a downloaded or skipped asset.
type AssetEntry struct {
	URL         string `json:"url"`
	File        string `json:"file,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// AssetError describes a per-URL download failure.
type AssetError struct {
	URL   string `json:"url"`
	Error string `json:"error"`
}

// AssetDownloadResult summarizes a bulk DownloadAssets run.
type AssetDownloadResult struct {
	Downloaded []AssetEntry `json:"downloaded"`
	Skipped    []AssetEntry `json:"skipped"`
	Errors     []AssetError `json:"errors"`
}

// DownloadAssets fetches URLs with bounded concurrency, URL policy (SSRF)
// checks on initial URLs and redirects, os.Root-confined file writes, size
// limits, and optional SHA-256 payload deduplication.
func DownloadAssets(ctx context.Context, opts AssetDownloadOptions) (AssetDownloadResult, error) {
	res := AssetDownloadResult{
		Downloaded: []AssetEntry{},
		Skipped:    []AssetEntry{},
		Errors:     []AssetError{},
	}
	if opts.SaveDir == "" {
		return res, &KiteError{Code: ErrCodeInvalidArg, Message: "download_assets: save_dir is required"}
	}
	if err := os.MkdirAll(opts.SaveDir, 0o700); err != nil {
		return res, fmt.Errorf("download_assets: mkdir: %w", err)
	}
	root, err := os.OpenRoot(opts.SaveDir)
	if err != nil {
		return res, fmt.Errorf("download_assets: open root: %w", err)
	}
	defer func() { _ = root.Close() }()

	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultAssetMaxBytes
	}
	conc := opts.Concurrency
	if conc <= 0 {
		conc = defaultAssetConcurrency
	}
	if conc > maxAssetConcurrency {
		conc = maxAssetConcurrency
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}

	client := opts.Client
	if client == nil {
		client = &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return fmt.Errorf("stopped after 10 redirects")
				}
				if opts.URLPolicy != nil {
					return opts.URLPolicy(req.URL.String())
				}
				return nil
			},
		}
	}

	var mu sync.Mutex
	seenHashes := map[string]string{}
	usedNames := map[string]int{}
	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup

	for _, rawURL := range opts.URLs {
		rawURL := strings.TrimSpace(rawURL)
		if rawURL == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				res.Errors = append(res.Errors, AssetError{URL: rawURL, Error: ctx.Err().Error()})
				mu.Unlock()
				return
			}
			if opts.URLPolicy != nil {
				if err := opts.URLPolicy(rawURL); err != nil {
					mu.Lock()
					res.Errors = append(res.Errors, AssetError{URL: rawURL, Error: err.Error()})
					mu.Unlock()
					return
				}
			}
			reqCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
			if err != nil {
				mu.Lock()
				res.Errors = append(res.Errors, AssetError{URL: rawURL, Error: err.Error()})
				mu.Unlock()
				return
			}
			resp, err := client.Do(req)
			if err != nil {
				mu.Lock()
				res.Errors = append(res.Errors, AssetError{URL: rawURL, Error: err.Error()})
				mu.Unlock()
				return
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				mu.Lock()
				res.Errors = append(res.Errors, AssetError{URL: rawURL, Error: fmt.Sprintf("HTTP %d", resp.StatusCode)})
				mu.Unlock()
				return
			}
			data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
			if err != nil {
				mu.Lock()
				res.Errors = append(res.Errors, AssetError{URL: rawURL, Error: err.Error()})
				mu.Unlock()
				return
			}
			if int64(len(data)) > maxBytes {
				mu.Lock()
				res.Errors = append(res.Errors, AssetError{URL: rawURL, Error: fmt.Sprintf("asset exceeds max_bytes (%d)", maxBytes)})
				mu.Unlock()
				return
			}
			sum := sha256.Sum256(data)
			hashHex := hex.EncodeToString(sum[:])
			ct := resp.Header.Get("Content-Type")

			mu.Lock()
			if opts.Dedupe {
				if existing, ok := seenHashes[hashHex]; ok {
					res.Skipped = append(res.Skipped, AssetEntry{
						URL:    rawURL,
						File:   existing,
						Bytes:  int64(len(data)),
						SHA256: hashHex,
						Reason: "duplicate_sha256",
					})
					mu.Unlock()
					return
				}
			}
			name := safeAssetFilename(rawURL, ct, hashHex[:12])
			usedNames[name]++
			if n := usedNames[name]; n > 1 {
				ext := filepath.Ext(name)
				base := strings.TrimSuffix(name, ext)
				name = fmt.Sprintf("%s_%d%s", base, n, ext)
			}
			if opts.Dedupe {
				seenHashes[hashHex] = name
			}
			mu.Unlock()

			f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
			if err != nil {
				mu.Lock()
				res.Errors = append(res.Errors, AssetError{URL: rawURL, Error: err.Error()})
				mu.Unlock()
				return
			}
			_, wErr := f.Write(data)
			cErr := f.Close()
			if wErr != nil || cErr != nil {
				if wErr == nil {
					wErr = cErr
				}
				mu.Lock()
				res.Errors = append(res.Errors, AssetError{URL: rawURL, Error: wErr.Error()})
				mu.Unlock()
				return
			}
			mu.Lock()
			res.Downloaded = append(res.Downloaded, AssetEntry{
				URL:         rawURL,
				File:        name,
				Bytes:       int64(len(data)),
				SHA256:      hashHex,
				ContentType: ct,
			})
			mu.Unlock()
		}()
	}
	wg.Wait()
	return res, nil
}

func safeAssetFilename(rawURL, contentType, shortHash string) string {
	base := ""
	if u, err := url.Parse(rawURL); err == nil {
		base = path.Base(u.Path)
	}
	if base == "" || base == "/" || base == "." || base == ".." {
		base = "asset-" + shortHash
	}
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	clean := strings.Trim(b.String(), "._")
	if clean == "" {
		clean = "asset-" + shortHash
	}
	if len(clean) > 120 {
		ext := filepath.Ext(clean)
		clean = clean[:120-len(ext)] + ext
	}
	if filepath.Ext(clean) == "" && contentType != "" {
		if mt, _, err := mime.ParseMediaType(contentType); err == nil {
			if exts, err := mime.ExtensionsByType(mt); err == nil && len(exts) > 0 {
				clean += exts[0]
			}
		}
	}
	return clean
}
