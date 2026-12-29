package kite

import (
	"context"
	"time"
)

// ScrollCollectOptions configures Page.ScrollCollect.
type ScrollCollectOptions struct {
	Selector      string                  `json:"selector,omitempty"`
	Fields        map[string]ExtractField `json:"fields,omitempty"`
	DedupeBy      []string                `json:"dedupe_by,omitempty"`
	MaxScrolls    int                     `json:"max_scrolls,omitempty"`
	MaxItems      int                     `json:"max_items,omitempty"`
	ScrollPauseMs int                     `json:"scroll_pause_ms,omitempty"`
	Human         *HumanOptions           `json:"human,omitempty"`
	Frame         string                  `json:"frame,omitempty"`
}

// ScrollCollectResult summarizes an incremental scroll-and-extract collection.
type ScrollCollectResult struct {
	Items      []map[string]any `json:"items"`
	Scrolls    int              `json:"scrolls"`
	StopReason string           `json:"stop_reason"`
}

// ScrollCollect incrementally scrolls the page, extracts matching items,
// deduplicates them across scroll cycles (handling both appending and
// virtualized lists), and stops on max_items, max_scrolls, or no-new-items
// end-of-feed.
func (p *Page) ScrollCollect(ctx context.Context, opts ScrollCollectOptions) (ScrollCollectResult, error) {
	maxScrolls := opts.MaxScrolls
	if maxScrolls <= 0 {
		maxScrolls = 10
	}
	if maxScrolls > 100 {
		maxScrolls = 100
	}
	pause := time.Duration(opts.ScrollPauseMs) * time.Millisecond
	if opts.ScrollPauseMs <= 0 {
		pause = 200 * time.Millisecond
	}
	dedupeBy := opts.DedupeBy
	if len(dedupeBy) == 0 {
		dedupeBy = []string{"*"}
	}

	seen := map[string]bool{}
	var items []map[string]any
	res := ScrollCollectResult{Items: []map[string]any{}, StopReason: "max_scrolls"}

	collect := func() (int, error) {
		ex, err := p.Extract(ctx, ExtractOptions{
			Mode:     "schema",
			Selector: opts.Selector,
			Fields:   opts.Fields,
			Frame:    opts.Frame,
		})
		if err != nil {
			return 0, err
		}
		added := 0
		for _, it := range ex.Items {
			key := buildDedupeKey(it, dedupeBy, opts.Fields)
			if seen[key] {
				continue
			}
			seen[key] = true
			items = append(items, it)
			added++
			if opts.MaxItems > 0 && len(items) >= opts.MaxItems {
				break
			}
		}
		return added, nil
	}

	if _, err := collect(); err != nil {
		return res, err
	}
	if opts.MaxItems > 0 && len(items) >= opts.MaxItems {
		res.Items = items
		res.StopReason = "max_items"
		return res, nil
	}

	staleCycles := 0
	for i := 0; i < maxScrolls; i++ {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if opts.Human != nil {
			if err := p.ScrollByWith(ctx, 0, 800, opts.Human); err != nil {
				return res, err
			}
		} else {
			if _, err := p.evalInternal(ctx, `window.scrollBy(0, window.innerHeight || 800); window.dispatchEvent(new Event('scroll'));`); err != nil {
				return res, err
			}
		}
		res.Scrolls++
		if err := Sleep(ctx, pause); err != nil {
			return res, err
		}
		added, err := collect()
		if err != nil {
			return res, err
		}
		if opts.MaxItems > 0 && len(items) >= opts.MaxItems {
			res.Items = items
			res.StopReason = "max_items"
			return res, nil
		}
		if added == 0 {
			staleCycles++
			if staleCycles >= 2 {
				res.Items = items
				res.StopReason = "end_of_feed"
				return res, nil
			}
		} else {
			staleCycles = 0
		}
	}
	res.Items = items
	return res, nil
}
