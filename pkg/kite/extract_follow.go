package kite

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

// FollowOptions enriches extracted list items by fetching each item's detail
// URL in bounded parallel temporary tabs and merging the extracted fields.
type FollowOptions struct {
	URLField        string                  `json:"url_field"`
	Fields          map[string]ExtractField `json:"fields"`
	Concurrency     int                     `json:"concurrency,omitempty"`
	PerURLTimeoutMs int                     `json:"per_url_timeout_ms,omitempty"`
	// OnError controls failure handling per item: "skip" or "record" (default).
	OnError   string             `json:"on_error,omitempty"`
	URLPolicy func(string) error `json:"-"`
}

func (p *Page) enrichItemsWithFollow(ctx context.Context, baseURL string, items []map[string]any, opts *FollowOptions) ([]map[string]any, error) {
	if opts == nil || len(items) == 0 {
		return items, nil
	}
	if opts.URLField == "" {
		return items, &KiteError{Code: ErrCodeInvalidArg, Message: "extract: follow.url_field is required"}
	}
	if len(opts.Fields) == 0 {
		return items, &KiteError{Code: ErrCodeInvalidArg, Message: "extract: follow.fields is required"}
	}
	onErr := strings.ToLower(strings.TrimSpace(opts.OnError))
	if onErr == "" {
		onErr = "record"
	}
	if onErr != "record" && onErr != "skip" {
		return items, &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: follow.on_error must be record or skip, got %q", opts.OnError)}
	}
	conc := opts.Concurrency
	if conc <= 0 {
		conc = 2
	}
	if conc > 8 {
		conc = 8
	}
	perTimeout := time.Duration(opts.PerURLTimeoutMs) * time.Millisecond
	if opts.PerURLTimeoutMs <= 0 {
		perTimeout = 15 * time.Second
	}

	var base *url.URL
	if baseURL != "" {
		base, _ = url.Parse(baseURL)
	}

	out := make([]map[string]any, len(items))
	copy(out, items)
	skip := make([]bool, len(items))

	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup
	var mu sync.Mutex

	recordErr := func(idx int, err error) {
		mu.Lock()
		defer mu.Unlock()
		if onErr == "skip" {
			skip[idx] = true
			return
		}
		cp := make(map[string]any, len(out[idx])+1)
		for k, v := range out[idx] {
			cp[k] = v
		}
		cp["follow_error"] = err.Error()
		out[idx] = cp
	}

	for i, it := range out {
		raw, _ := it[opts.URLField].(string)
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		resolved := raw
		if base != nil {
			if u, err := url.Parse(raw); err == nil {
				resolved = base.ResolveReference(u).String()
			}
		}
		wg.Add(1)
		go func(idx int, targetURL string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				recordErr(idx, ctx.Err())
				return
			}
			if opts.URLPolicy != nil {
				if err := opts.URLPolicy(targetURL); err != nil {
					recordErr(idx, err)
					return
				}
			}
			tctx, cancel := context.WithTimeout(ctx, perTimeout)
			defer cancel()
			dp, err := p.b.NewPage(tctx, "", false)
			if err != nil {
				recordErr(idx, err)
				return
			}
			defer func() { _ = dp.Close(context.Background()) }()
			if err := dp.Navigate(tctx, targetURL); err != nil {
				recordErr(idx, err)
				return
			}
			// Check HTTP status via network log if available to catch 404/5xx cleanly.
			for _, e := range p.b.Network() {
				if e.ResourceType == "Document" && e.URL == targetURL && e.Status >= 400 {
					recordErr(idx, fmt.Errorf("HTTP %d for %s", e.Status, targetURL))
					return
				}
			}
			detail, err := dp.Extract(tctx, ExtractOptions{
				Mode:   "schema",
				Fields: opts.Fields,
			})
			if err != nil {
				recordErr(idx, err)
				return
			}
			if len(detail.Items) == 0 {
				return
			}
			mu.Lock()
			cp := make(map[string]any, len(out[idx])+len(detail.Items[0]))
			for k, v := range out[idx] {
				cp[k] = v
			}
			for k, v := range detail.Items[0] {
				if v != nil {
					cp[k] = v
				}
			}
			out[idx] = cp
			mu.Unlock()
		}(i, resolved)
	}
	wg.Wait()

	if onErr == "skip" {
		filtered := make([]map[string]any, 0, len(out))
		for i, it := range out {
			if !skip[i] {
				filtered = append(filtered, it)
			}
		}
		return filtered, nil
	}
	return out, nil
}
