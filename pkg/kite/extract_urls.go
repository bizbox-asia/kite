package kite

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const MaxURLExtractConcurrency = 8

// ExtractURLOptions configures multi-URL extraction.
type ExtractURLOptions struct {
	Concurrency   int
	PerURLTimeout time.Duration
	FailFast      bool
}

// URLExtractError is one per-URL failure in a multi-URL extraction.
type URLExtractError struct {
	URL     string `json:"url"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// MultiExtractResult is the result of extracting over multiple URLs.
type MultiExtractResult struct {
	Items        []map[string]any  `json:"items"`
	Errors       []URLExtractError `json:"errors"`
	PagesFetched int               `json:"pages_fetched"`
}

type urlJobResult struct {
	items  []map[string]any
	errors []URLExtractError
	pages  int
	fatal  error
}

func (o ExtractURLOptions) concurrency() int {
	c := o.Concurrency
	if c <= 0 {
		return 1
	}
	if c > MaxURLExtractConcurrency {
		return MaxURLExtractConcurrency
	}
	return c
}

func (o ExtractURLOptions) timeout() time.Duration {
	if o.PerURLTimeout <= 0 {
		return 30 * time.Second
	}
	return o.PerURLTimeout
}

func classifyURLExtractError(url string, err error, timedOut bool) URLExtractError {
	if timedOut || errors.Is(err, context.DeadlineExceeded) || strings.Contains(strings.ToLower(err.Error()), "deadline exceeded") {
		return URLExtractError{
			URL:     url,
			Code:    string(ErrCodeTimeout),
			Message: fmt.Sprintf("extract %s: timeout", url),
		}
	}
	ke := ClassifyError(err)
	code := ErrCodeInternal
	if ke != nil && ke.Code != "" {
		code = ke.Code
	}
	msg := err.Error()
	return URLExtractError{URL: url, Code: string(code), Message: msg}
}

func statusExtractError(url string, status int) *KiteError {
	code := ErrCodeNavigationFailed
	retryable := status >= 500 || status == 429
	switch status {
	case 404:
		code = ErrCodeNotFound
	case 429:
		code = ErrCodeRateLimited
	}
	return &KiteError{
		Code:      code,
		Message:   fmt.Sprintf("extract %s: HTTP %d", url, status),
		Retryable: retryable,
	}
}

func (p *Page) extractOneURL(ctx context.Context, url string, opts ExtractOptions, pgOpts *PaginationOptions, useMain bool, timeout time.Duration, mo ExtractURLOptions) urlJobResult {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	target := p
	if !useMain {
		pg, err := p.b.NewPage(runCtx, "", false)
		if err != nil {
			errRes := classifyURLExtractError(url, err, runCtx.Err() == context.DeadlineExceeded)
			return urlJobResult{errors: []URLExtractError{errRes}}
		}
		target = pg
		defer func() {
			closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = pg.Close(closeCtx)
			closeCancel()
		}()
	}
	if err := target.Navigate(runCtx, url); err != nil {
		errRes := classifyURLExtractError(url, err, runCtx.Err() == context.DeadlineExceeded)
		if mo.FailFast {
			return urlJobResult{errors: []URLExtractError{errRes}, fatal: &KiteError{Code: ErrorCode(errRes.Code), Message: errRes.Message}}
		}
		return urlJobResult{errors: []URLExtractError{errRes}}
	}
	if rep, dErr := target.DetectChallenge(runCtx); dErr == nil && rep.StatusCode >= 400 && rep.StatusCode != 403 {
		ke := statusExtractError(url, rep.StatusCode)
		errRes := URLExtractError{URL: url, Code: string(ke.Code), Message: ke.Message}
		if mo.FailFast {
			return urlJobResult{errors: []URLExtractError{errRes}, fatal: ke}
		}
		return urlJobResult{errors: []URLExtractError{errRes}}
	}
	var res ExtractResult
	var err error
	pages := 0
	if pgOpts != nil {
		res, err = target.ExtractPaginated(runCtx, opts, *pgOpts)
		if err == nil {
			pages = res.PagesVisited
		}
	} else {
		res, err = target.Extract(runCtx, opts)
		if err == nil {
			pages = 1
		}
	}
	if err != nil {
		errRes := classifyURLExtractError(url, err, runCtx.Err() == context.DeadlineExceeded)
		if mo.FailFast {
			return urlJobResult{errors: []URLExtractError{errRes}, fatal: &KiteError{Code: ErrorCode(errRes.Code), Message: errRes.Message}}
		}
		return urlJobResult{errors: []URLExtractError{errRes}}
	}
	items := make([]map[string]any, 0, len(res.Items))
	for _, it := range res.Items {
		cp := make(map[string]any, len(it)+1)
		for k, v := range it {
			cp[k] = v
		}
		cp["_url"] = url
		items = append(items, cp)
	}
	var errs []URLExtractError
	for _, pe := range res.PageErrors {
		errs = append(errs, URLExtractError{URL: pe.URL, Code: pe.Code, Message: pe.Error})
	}
	return urlJobResult{items: items, errors: errs, pages: pages}
}

// ExtractURLs extracts over multiple known URLs with per-URL error isolation.
// The single-URL Extract path is untouched; this method is used only when urls
// are supplied.
func (p *Page) ExtractURLs(ctx context.Context, urls []string, opts ExtractOptions, pgOpts *PaginationOptions, mo ExtractURLOptions) (MultiExtractResult, error) {
	result := MultiExtractResult{Items: []map[string]any{}, Errors: []URLExtractError{}}
	if len(urls) == 0 {
		return result, fmt.Errorf("extract urls: at least one URL is required")
	}
	timeout := mo.timeout()
	conc := mo.concurrency()
	if mo.FailFast {
		conc = 1
	}
	jobs := make([]urlJobResult, len(urls))
	if conc == 1 {
		for i, u := range urls {
			j := p.extractOneURL(ctx, u, opts, pgOpts, true, timeout, mo)
			jobs[i] = j
			if j.fatal != nil {
				return MultiExtractResult{}, j.fatal
			}
		}
	} else {
		sem := make(chan struct{}, conc)
		var wg sync.WaitGroup
		for i, u := range urls {
			i, u := i, u
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				jobs[i] = p.extractOneURL(ctx, u, opts, pgOpts, false, timeout, mo)
			}()
		}
		wg.Wait()
	}
	for _, j := range jobs {
		result.Items = append(result.Items, j.items...)
		result.Errors = append(result.Errors, j.errors...)
		result.PagesFetched += j.pages
	}
	return result, nil
}
