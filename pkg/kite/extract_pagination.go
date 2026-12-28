package kite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	NextSelector    string                  `json:"nextSelector,omitempty"`
	RelNext         bool                    `json:"relNext,omitempty"`
	MaxPages        int                     `json:"maxPages,omitempty"` // default 1, max 20
	WaitMs          int                     `json:"waitMs,omitempty"`
	ScrollSteps     int                     `json:"scrollSteps,omitempty"`
	StopWhenEmpty   *bool                   `json:"stopWhenEmpty,omitempty"`
	StopOnSameURL   *bool                   `json:"stopOnSameURL,omitempty"`
	StopOnNoNewItem *bool                   `json:"stopOnNoNewItems,omitempty"`
	OnPageError     string                  `json:"onPageError,omitempty"` // "" / "fail" or "continue"
	Checkpoint      *CrawlCheckpointOptions `json:"checkpoint,omitempty"`
	StreamTo        string                  `json:"streamTo,omitempty"`
	StreamLabel     string                  `json:"streamLabel,omitempty"`
}

// CrawlCheckpointOptions enables a resumable crawl checkpoint file.
type CrawlCheckpointOptions struct {
	Path   string `json:"path"`
	Resume bool   `json:"resume,omitempty"`
}

// CrawlCheckpoint is the persisted state of a resumable paginated crawl.
type CrawlCheckpoint struct {
	Cursor      string   `json:"cursor"`
	Page        int      `json:"page"`
	SeenHashes  []string `json:"seen_hashes"`
	WrittenPath string   `json:"written_path"`
	Lines       int      `json:"lines"`
}

// PageError records a per-page failure during a continue-on-error crawl.
type CrawlPageError struct {
	URL   string `json:"url"`
	Code  string `json:"code,omitempty"`
	Error string `json:"error"`
}

// ExtractPaginated runs Extract across up to MaxPages (capped at 20), deduplicating items and halting on loops or challenges.
type paginationTarget struct {
	url           string
	clickSelector string
	cursor        string
	reason        string
}

func (p *Page) nextPaginationTarget(ctx context.Context, pgOpts PaginationOptions) paginationTarget {
	if pgOpts.RelNext {
		if pgInfo, pgErr := p.Pagination(ctx); pgErr == nil && pgInfo.HasMore {
			if pgInfo.NextURL != "" {
				return paginationTarget{url: pgInfo.NextURL, cursor: pgInfo.NextURL}
			}
			if pgInfo.NextRef != "" {
				return paginationTarget{clickSelector: "ref:" + pgInfo.NextRef, cursor: "ref:" + pgInfo.NextRef}
			}
			if pgInfo.LoadMoreRef != "" {
				return paginationTarget{clickSelector: "ref:" + pgInfo.LoadMoreRef, cursor: "ref:" + pgInfo.LoadMoreRef}
			}
		}
	}
	if pgOpts.NextSelector != "" {
		return paginationTarget{clickSelector: "sel:" + pgOpts.NextSelector, cursor: "click:" + pgOpts.NextSelector}
	}
	return paginationTarget{reason: "no_next"}
}

func (p *Page) followPaginationTarget(ctx context.Context, t paginationTarget) error {
	if t.url != "" {
		return p.Navigate(ctx, t.url)
	}
	if strings.HasPrefix(t.clickSelector, "ref:") {
		ref := strings.TrimPrefix(t.clickSelector, "ref:")
		if err := p.Click(ctx, ref); err != nil {
			return err
		}
		_ = p.waitNavigationReady(ctx)
		return nil
	}
	if strings.HasPrefix(t.clickSelector, "sel:") {
		selector := strings.TrimPrefix(t.clickSelector, "sel:")
		ref, err := p.ResolveTargetRef(ctx, "", selector, "")
		if err != nil {
			return err
		}
		if err := p.Click(ctx, ref); err != nil {
			return err
		}
		_ = p.waitNavigationReady(ctx)
		return nil
	}
	return ErrNoNext
}

var ErrNoNext = fmt.Errorf("pagination: no next target")

func hashCrawlKey(k string) string {
	sum := sha256.Sum256([]byte(k))
	return hex.EncodeToString(sum[:])
}

const maxCheckpointSeenHashes = 50000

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
	continueOnErr := strings.EqualFold(strings.TrimSpace(pgOpts.OnPageError), "continue")

	var allItems []map[string]any
	var allTables []ExtractedTable
	seenURLs := make(map[string]bool)
	seenItemKeys := make(map[string]bool)
	seenHashes := make(map[string]bool)
	var seenHashList []string
	dedupedCount := 0
	pagesVisited := 0
	completedTotal := 0
	stoppedReason := "max_pages"
	var challenge *ChallengeReport
	var pageErrors []CrawlPageError
	nextURLResult := ""
	resumedFrom := ""
	checkpointCursor := ""

	var cpFile *CrawlCheckpoint
	if pgOpts.Checkpoint != nil && strings.TrimSpace(pgOpts.Checkpoint.Path) != "" && pgOpts.Checkpoint.Resume {
		if data, err := os.ReadFile(pgOpts.Checkpoint.Path); err == nil {
			var loaded CrawlCheckpoint
			if json.Unmarshal(data, &loaded) == nil {
				cpFile = &loaded
				resumedFrom = loaded.Cursor
				completedTotal = loaded.Page
				for _, h := range loaded.SeenHashes {
					if h == "" || seenHashes[h] {
						continue
					}
					seenHashes[h] = true
					seenHashList = append(seenHashList, h)
				}
			}
		}
	}
	lines := 0
	if cpFile != nil {
		lines = cpFile.Lines
	}

	var streamFile *os.File
	if streamPath := strings.TrimSpace(pgOpts.StreamTo); streamPath != "" {
		if err := os.MkdirAll(filepath.Dir(streamPath), 0o700); err != nil {
			return ExtractResult{}, fmt.Errorf("extract stream_to: %w", err)
		}
		flags := os.O_CREATE | os.O_WRONLY
		if cpFile != nil {
			flags |= os.O_APPEND
		} else {
			flags |= os.O_TRUNC
		}
		f, err := os.OpenFile(streamPath, flags, 0o600)
		if err != nil {
			return ExtractResult{}, fmt.Errorf("extract stream_to: %w", err)
		}
		streamFile = f
		defer func() {
			_ = f.Sync()
			_ = f.Close()
		}()
	}

	writeCheckpoint := func(cursor string) {
		if pgOpts.Checkpoint == nil || strings.TrimSpace(pgOpts.Checkpoint.Path) == "" {
			return
		}
		if cursor != "" {
			checkpointCursor = cursor
		}
		if len(seenHashList) > maxCheckpointSeenHashes {
			seenHashList = append([]string(nil), seenHashList[len(seenHashList)-maxCheckpointSeenHashes:]...)
		}
		writtenPath := pgOpts.StreamLabel
		if writtenPath == "" {
			writtenPath = pgOpts.StreamTo
		}
		cp := CrawlCheckpoint{
			Cursor:      checkpointCursor,
			Page:        completedTotal,
			SeenHashes:  append([]string(nil), seenHashList...),
			WrittenPath: writtenPath,
			Lines:       lines,
		}
		data, err := json.MarshalIndent(cp, "", "  ")
		if err != nil {
			return
		}
		cpPath := pgOpts.Checkpoint.Path
		if err := os.MkdirAll(filepath.Dir(cpPath), 0o700); err != nil {
			return
		}
		_ = os.WriteFile(cpPath, data, 0o600)
	}

	viaClick := false
	if resumedFrom != "" {
		if strings.HasPrefix(resumedFrom, "click:") {
			selector := strings.TrimPrefix(resumedFrom, "click:")
			if err := p.followPaginationTarget(ctx, paginationTarget{clickSelector: "sel:" + selector}); err != nil {
				return ExtractResult{}, fmt.Errorf("extract resume click %q: %w", selector, err)
			}
			viaClick = true
		} else if strings.HasPrefix(resumedFrom, "ref:") {
			if err := p.followPaginationTarget(ctx, paginationTarget{clickSelector: resumedFrom}); err != nil {
				return ExtractResult{}, fmt.Errorf("extract resume ref: %w", err)
			}
			viaClick = true
		} else {
			if err := p.Navigate(ctx, resumedFrom); err != nil {
				return ExtractResult{}, fmt.Errorf("extract resume navigate %q: %w", resumedFrom, err)
			}
		}
	}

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
		if stopSameURL && !viaClick && curURL != "" && seenURLs[curURL] {
			stoppedReason = "duplicate_url"
			break
		}
		if curURL != "" {
			seenURLs[curURL] = true
		}
		viaClick = false

		pageFailed := false
		if continueOnErr {
			if rep, dErr := p.DetectChallenge(ctx); dErr == nil && rep.StatusCode >= 400 && rep.StatusCode != 403 {
				code := "navigation_failed"
				if rep.StatusCode == 404 {
					code = string(ErrCodeNotFound)
				} else if rep.StatusCode == 429 {
					code = string(ErrCodeRateLimited)
				}
				pageErrors = append(pageErrors, CrawlPageError{
					URL:   curURL,
					Code:  code,
					Error: fmt.Sprintf("HTTP %d", rep.StatusCode),
				})
				pagesVisited++
				completedTotal++
				pageFailed = true
			}
		}

		var res ExtractResult
		if !pageFailed {
			stepOpts := opts
			if pgOpts.WaitMs > 0 {
				stepOpts.WaitMs = pgOpts.WaitMs
			}
			if pgOpts.ScrollSteps > 0 {
				stepOpts.ScrollSteps = pgOpts.ScrollSteps
			}
			var err error
			res, err = p.Extract(ctx, stepOpts)
			if err != nil {
				if !continueOnErr {
					return ExtractResult{}, err
				}
				code := ""
				if ke := ClassifyError(err); ke != nil {
					code = string(ke.Code)
				}
				pageErrors = append(pageErrors, CrawlPageError{URL: curURL, Code: code, Error: err.Error()})
				pagesVisited++
				completedTotal++
				pageFailed = true
			} else {
				pagesVisited++
				completedTotal++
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
					hk := hashCrawlKey(k)
					seen := seenItemKeys[k] || seenHashes[hk]
					if len(opts.DedupeBy) > 0 && seen {
						dedupedCount++
						continue
					}
					if !seen {
						newInPage++
						seenHashes[hk] = true
						seenHashList = append(seenHashList, hk)
					}
					seenItemKeys[k] = true
					allItems = append(allItems, it)
					if streamFile != nil {
						line, mErr := json.Marshal(it)
						if mErr != nil {
							return ExtractResult{}, fmt.Errorf("extract stream_to: %w", mErr)
						}
						if _, wErr := streamFile.Write(append(line, '\n')); wErr != nil {
							return ExtractResult{}, fmt.Errorf("extract stream_to: %w", wErr)
						}
						lines++
					}
				}
				if streamFile != nil {
					if sErr := streamFile.Sync(); sErr != nil {
						return ExtractResult{}, fmt.Errorf("extract stream_to: %w", sErr)
					}
				}
				if stopNoNew && (pageNum > 0 || completedTotal-pagesVisited > 0) && len(res.Items) > 0 && newInPage == 0 {
					stoppedReason = "no_new_items"
					break
				}
			}
		}

		target := p.nextPaginationTarget(ctx, pgOpts)
		if target.url != "" {
			nextURLResult = target.url
		}
		if pageNum == maxPages-1 {
			stoppedReason = "max_pages"
			writeCheckpoint(target.cursor)
			break
		}
		if target.reason != "" {
			stoppedReason = target.reason
			writeCheckpoint("")
			break
		}
		if target.url != "" {
			if stopSameURL && seenURLs[target.url] {
				stoppedReason = "duplicate_url"
				writeCheckpoint("")
				break
			}
			if pErr := p.Navigate(ctx, target.url); pErr != nil {
				if !continueOnErr {
					return ExtractResult{}, fmt.Errorf("extract pagination navigate %q: %w", target.url, pErr)
				}
				code := ""
				if ke := ClassifyError(pErr); ke != nil {
					code = string(ke.Code)
				}
				pageErrors = append(pageErrors, CrawlPageError{URL: target.url, Code: code, Error: pErr.Error()})
				stoppedReason = "page_error"
				writeCheckpoint("")
				break
			}
			viaClick = false
			continue
		}
		if target.clickSelector != "" {
			if pErr := p.followPaginationTarget(ctx, target); pErr != nil {
				if !continueOnErr {
					stoppedReason = "no_next"
					break
				}
				code := ""
				if ke := ClassifyError(pErr); ke != nil {
					code = string(ke.Code)
				}
				pageErrors = append(pageErrors, CrawlPageError{URL: curURL, Code: code, Error: pErr.Error()})
				stoppedReason = "no_next"
				writeCheckpoint("")
				break
			}
			viaClick = true
			continue
		}
		stoppedReason = "no_next"
		writeCheckpoint("")
		break
	}
	writeCheckpoint("")

	return ExtractResult{
		Tables:        allTables,
		Items:         allItems,
		PagesVisited:  pagesVisited,
		DedupedCount:  dedupedCount,
		StoppedReason: stoppedReason,
		Challenge:     challenge,
		NextURL:       nextURLResult,
		ResumedFrom:   resumedFrom,
		PageErrors:    pageErrors,
	}, nil
}
