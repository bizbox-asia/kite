package kite

import (
	"context"
	"fmt"
)

// PaginationOptions configures multi-page crawling inside ExtractPaginated.
type PaginationOptions struct {
	NextSelector    string `json:"nextSelector,omitempty"`
	RelNext         bool   `json:"relNext,omitempty"`
	MaxPages        int    `json:"maxPages,omitempty"` // default 1, max 20
	WaitMs          int    `json:"waitMs,omitempty"`
	ScrollSteps     int    `json:"scrollSteps,omitempty"`
	StopWhenEmpty   *bool  `json:"stopWhenEmpty,omitempty"`
	StopOnSameURL   *bool  `json:"stopOnSameURL,omitempty"`
	StopOnNoNewItem *bool  `json:"stopOnNoNewItems,omitempty"`
}

// ExtractPaginated runs Extract across up to MaxPages (capped at 20), deduplicating items and halting on loops or challenges.
func (p *Page) ExtractPaginated(ctx context.Context, opts ExtractOptions, pgOpts PaginationOptions) (ExtractResult, error) {
	maxPages := pgOpts.MaxPages
	if maxPages <= 0 {
		maxPages = 1
	}
	if maxPages > 20 {
		maxPages = 20
	}
	stopEmpty := pgOpts.StopWhenEmpty == nil || *pgOpts.StopWhenEmpty
	stopSameURL := pgOpts.StopOnSameURL == nil || *pgOpts.StopOnSameURL
	stopNoNew := pgOpts.StopOnNoNewItem == nil || *pgOpts.StopOnNoNewItem

	var allItems []map[string]any
	var allTables []ExtractedTable
	seenURLs := make(map[string]bool)
	seenItemKeys := make(map[string]bool)
	dedupedCount := 0
	pagesVisited := 0
	stoppedReason := "max_pages"
	var challenge *ChallengeReport

	for pageNum := 0; pageNum < maxPages; pageNum++ {
		if ctx.Err() != nil {
			stoppedReason = "canceled"
			break
		}
		if ch, cErr := p.HandleChallenge(ctx); cErr == nil && ch.HumanHandoffRequired {
			stoppedReason = "challenge_required"
			challenge = &ch
			break
		}
		curURL := ""
		if uv, uErr := p.evalInternal(ctx, `() => location.href`); uErr == nil {
			_ = uv.Unmarshal(&curURL)
		}
		if stopSameURL && curURL != "" && seenURLs[curURL] {
			stoppedReason = "duplicate_url"
			break
		}
		if curURL != "" {
			seenURLs[curURL] = true
		}

		stepOpts := opts
		if pgOpts.WaitMs > 0 {
			stepOpts.WaitMs = pgOpts.WaitMs
		}
		if pgOpts.ScrollSteps > 0 {
			stepOpts.ScrollSteps = pgOpts.ScrollSteps
		}
		res, err := p.Extract(ctx, stepOpts)
		if err != nil {
			return ExtractResult{}, err
		}
		pagesVisited++
		allTables = append(allTables, res.Tables...)

		if stopEmpty && len(res.Items) == 0 && len(res.Tables) == 0 {
			stoppedReason = "empty_page"
			break
		}

		newInPage := 0
		dedupeKeys := opts.DedupeBy
		if len(dedupeKeys) == 0 {
			dedupeKeys = []string{"*"}
		}
		for _, it := range res.Items {
			k := buildDedupeKey(it, dedupeKeys)
			if len(opts.DedupeBy) > 0 && seenItemKeys[k] {
				dedupedCount++
				continue
			}
			if !seenItemKeys[k] {
				newInPage++
			}
			seenItemKeys[k] = true
			allItems = append(allItems, it)
		}
		if stopNoNew && pageNum > 0 && len(res.Items) > 0 && newInPage == 0 {
			stoppedReason = "no_new_items"
			break
		}
		if pageNum == maxPages-1 {
			stoppedReason = "max_pages"
			break
		}

		// Navigate to next page
		nextURL := ""
		if pgOpts.RelNext {
			if pgInfo, pgErr := p.Pagination(ctx); pgErr == nil && pgInfo.HasMore && pgInfo.NextURL != "" {
				nextURL = pgInfo.NextURL
			}
		}
		if nextURL != "" {
			if stopSameURL && seenURLs[nextURL] {
				stoppedReason = "duplicate_url"
				break
			}
			if err := p.Navigate(ctx, nextURL); err != nil {
				return ExtractResult{}, fmt.Errorf("extract pagination navigate %q: %w", nextURL, err)
			}
			continue
		}
		if pgOpts.NextSelector != "" {
			ref, rErr := p.ResolveTargetRef(ctx, "", pgOpts.NextSelector, "")
			if rErr != nil {
				stoppedReason = "no_next"
				break
			}
			if err := p.Click(ctx, ref); err != nil {
				stoppedReason = "no_next"
				break
			}
			_ = p.waitNavigationReady(ctx)
			continue
		}
		stoppedReason = "no_next"
		break
	}

	return ExtractResult{
		Tables:        allTables,
		Items:         allItems,
		PagesVisited:  pagesVisited,
		DedupedCount:  dedupedCount,
		StoppedReason: stoppedReason,
		Challenge:     challenge,
	}, nil
}
