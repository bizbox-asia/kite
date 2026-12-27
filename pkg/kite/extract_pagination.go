package kite

import (
	"context"
	"fmt"
)

// PaginationInfo describes detected web pagination links, cursors, and actionable refs.
type PaginationInfo struct {
	HasMore      bool   `json:"hasMore"`
	NextURL      string `json:"nextUrl,omitempty"`
	PrevURL      string `json:"prevUrl,omitempty"`
	CanonicalURL string `json:"canonicalUrl,omitempty"`
	CurrentPage  int    `json:"currentPage,omitempty"`
	TotalPages   int    `json:"totalPages,omitempty"`
	TotalItems   int    `json:"totalItems,omitempty"`
	NextRef      string `json:"nextRef,omitempty"`
	LoadMoreRef  string `json:"loadMoreRef,omitempty"`
	LoadMoreText string `json:"loadMoreText,omitempty"`
	Pattern      string `json:"pattern,omitempty"`
}

// Pagination detects next/prev links, page numbers, and load-more controls on the page.
func (p *Page) Pagination(ctx context.Context) (PaginationInfo, error) {
	if p.closed.Load() {
		return PaginationInfo{}, ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()
	return p.paginationInFrame(ctx, "", true)
}

func (p *Page) paginationInFrame(ctx context.Context, frame string, bindRefs bool) (PaginationInfo, error) {
	v, err := p.evalReadOnlyInFrame(ctx, frame, paginationScript, map[string]any{"bindRefs": bindRefs})
	if err != nil {
		return PaginationInfo{}, err
	}
	var info PaginationInfo
	if err := v.Unmarshal(&info); err != nil {
		return PaginationInfo{}, err
	}
	return info, nil
}

const paginationScript = `(opts) => {
  const doc = document;
  const bindRefs = !!(opts && opts.bindRefs);
  const txt = (el) => ((el.innerText !== undefined ? el.innerText : el.textContent) || '').replace(/\s+/g, ' ').trim();
  const isDisabled = (el) => !el || el.disabled || el.getAttribute('aria-disabled') === 'true' || (el.classList && el.classList.contains('disabled'));

  const refs = (window.__kite_refs && typeof window.__kite_refs === 'object') ? Object.assign({}, window.__kite_refs) : {};
  let nextRefNum = 1;
  for (const k of Object.keys(refs)) {
    const m = /^e(\d+)$/.exec(k);
    if (m) nextRefNum = Math.max(nextRefNum, parseInt(m[1], 10) + 1);
  }
  const bind = (el) => {
    if (!bindRefs || !el) return '';
    const r = 'e' + (nextRefNum++);
    refs[r] = el;
    return r;
  };

  let nextUrl = '';
  let prevUrl = '';
  let canonicalUrl = '';
  let pattern = '';
  let nextRef = '';
  let loadMoreRef = '';
  let loadMoreText = '';
  let hasMore = false;

  const canEl = doc.querySelector('link[rel="canonical"][href]');
  if (canEl) canonicalUrl = canEl.href || canEl.getAttribute('href') || '';
  const prevEl = doc.querySelector('link[rel="prev"][href], a[rel="prev"][href]');
  if (prevEl) prevUrl = prevEl.href || prevEl.getAttribute('href') || '';

  const relNext = doc.querySelector('link[rel="next"][href], a[rel="next"][href]');
  if (relNext) {
    nextUrl = relNext.href || relNext.getAttribute('href') || '';
    if (relNext.tagName.toLowerCase() === 'a') nextRef = bind(relNext);
    pattern = 'rel_next';
    hasMore = !!nextUrl;
  }

  if (!hasMore) {
    const ariaNext = doc.querySelector('a[aria-label*="next" i], button[aria-label*="next" i]');
    if (ariaNext) {
      if (isDisabled(ariaNext)) {
        pattern = 'disabled_end';
      } else {
        if (ariaNext.href) nextUrl = ariaNext.href;
        nextRef = bind(ariaNext);
        pattern = 'aria';
        hasMore = true;
      }
    }
  }

  let currentPage = 0;
  let totalPages = 0;
  const curEl = doc.querySelector('[aria-current="page"], nav .active, .pagination .active, .pagination .current');
  if (curEl) {
    const cp = parseInt(txt(curEl), 10);
    if (cp > 0) currentPage = cp;
    if (!hasMore && currentPage > 0) {
      const sib = curEl.nextElementSibling;
      const a = sib ? (sib.tagName.toLowerCase() === 'a' ? sib : sib.querySelector('a[href]')) : null;
      if (a && parseInt(txt(a), 10) === currentPage + 1) {
        nextUrl = a.href || a.getAttribute('href') || '';
        nextRef = bind(a);
        pattern = 'numeric';
        hasMore = true;
      }
    }
  }

  const nextRe = /^(next|next\s*[›»→]|›|→|trang sau|tiếp theo|siguiente|suivant|次へ)$/i;
  const loadRe = /^(load more|show more|view more|xem thêm|tải thêm)$/i;
  for (const el of doc.querySelectorAll('a, button')) {
    const t = txt(el);
    if (!t) continue;
    if (!hasMore && nextRe.test(t)) {
      if (isDisabled(el)) {
        pattern = 'disabled_end';
      } else {
        if (el.href) nextUrl = el.href;
        nextRef = bind(el);
        pattern = pattern || 'aria';
        hasMore = true;
      }
    } else if (!loadMoreRef && loadRe.test(t) && !isDisabled(el)) {
      loadMoreRef = bind(el);
      loadMoreText = t;
      if (!pattern) pattern = 'load_more';
      hasMore = true;
    }
  }

  let totalItems = 0;
  const bodyTxt = (doc.body && (doc.body.innerText || doc.body.textContent)) || '';
  const mPages = bodyTxt.match(/page\s+(\d+)\s+of\s+(\d+)/i);
  if (mPages) {
    if (!currentPage) currentPage = parseInt(mPages[1], 10) || 0;
    totalPages = parseInt(mPages[2], 10) || 0;
  }
  // Remove "Page N of M" before matching item counts so the page count is not
  // reported as TotalItems.
  const itemsTxt = bodyTxt.replace(/page\s+\d+\s+of\s+\d+/gi, ' ');
  const mItems = itemsTxt.match(/(?:showing\s+\d+\s*[–-]\s*\d+\s+of\s+|of\s+)([\d,]+)(?:\s+results|\s+items)?/i);
  if (mItems) totalItems = parseInt(mItems[1].replace(/,/g, ''), 10) || 0;

  if (bindRefs) window.__kite_refs = refs;
  return {
    hasMore,
    nextUrl,
    prevUrl,
    canonicalUrl,
    currentPage,
    totalPages,
    totalItems,
    nextRef,
    loadMoreRef,
    loadMoreText,
    pattern
  };
}`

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
			k := buildDedupeKey(it, dedupeKeys, opts.Fields)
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
