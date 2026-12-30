package kite

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ReadOptions tunes Read.
type ReadOptions struct {
	// Selector restricts the read to a subtree (default: whole body).
	Selector string
	// Offset is the zero-based rune offset into the extracted markdown.
	Offset int
	// MaxChars caps the returned chunk body in runes (0 = no limit).
	MaxChars int
	// SaveTo writes the full markdown to this path (core writes mode 0600).
	SaveTo string
	// MaxInline is used by the MCP read tool for auto-save (0 = disabled).
	MaxInline int
	// ClosedDetails controls closed <details> content: "expand" (default),
	// "mark" or "omit".
	ClosedDetails string
	// IncludeHidden includes elements hidden by display/visibility/
	// content-visibility.
	IncludeHidden bool
	// Frame scopes the read to a frame ref from Frames ("main", "f1", ...).
	Frame string
	// Mode controls extraction scope: "full" (default), "main", or "article".
	Mode string
	// Metadata prepends a YAML frontmatter header with title and url.
	Metadata bool
	// MetadataFormat controls YAML frontmatter richness: "" / "minimal" (default) or "rich".
	MetadataFormat string
	// WithRefs embeds inline [ref=eN] markers on interactive elements.
	WithRefs bool
	// Diff returns only lines changed since the previous Read on this page.
	Diff bool
	// WaitMs waits up to this many milliseconds before extracting.
	WaitMs int
	// ScrollSteps scrolls down N viewport heights before extracting so lazy
	// content loads.
	ScrollSteps int
}

func sameReadCacheKey(a, b ReadOptions) bool {
	a.Offset, b.Offset = 0, 0
	a.MaxChars, b.MaxChars = 0, 0
	a.SaveTo, b.SaveTo = "", ""
	a.MaxInline, b.MaxInline = 0, 0
	a.Diff, b.Diff = false, false
	a.WaitMs, b.WaitMs = 0, 0
	a.ScrollSteps, b.ScrollSteps = 0, 0
	return a == b
}

func (p *Page) probeMutationCache(ctx context.Context, frameWorld string, mut int64, lastTime float64) bool {
	if mut < 0 {
		return false
	}
	st, ok := p.probeMutState(ctx, frameWorld)
	return ok && st.matches(mut, lastTime)
}

func (p *Page) scrollAndWait(ctx context.Context, frameWorld string, steps, waitMs int) error {
	if steps > 50 {
		steps = 50
	}
	for i := 0; i < steps; i++ {
		if _, err := p.evalInFrameWorld(ctx, frameWorld, "window.scrollBy(0, window.innerHeight || 800); window.dispatchEvent(new Event('scroll'))"); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if waitMs > 0 {
		if waitMs > 30000 {
			waitMs = 30000
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(waitMs) * time.Millisecond):
		}
	}
	return nil
}

func (p *Page) tryReadCache(ctx context.Context, opt ReadOptions, frameWorld string) (string, bool) {
	if opt.Diff || opt.WithRefs || opt.ScrollSteps > 0 || opt.WaitMs > 0 {
		return "", false
	}
	p.mu.RLock()
	has := p.hasLastRead && sameReadCacheKey(p.lastReadOpts, opt)
	mut := p.lastReadMut
	lastTime := p.lastReadTime
	full := p.lastReadFull
	p.mu.RUnlock()
	if !has || !p.probeMutationCache(ctx, frameWorld, mut, lastTime) {
		return "", false
	}
	return full, true
}

func diffReadLines(prev, curr string) string {
	if prev == "" {
		return curr
	}
	if prev == curr {
		return ""
	}
	// Trim identical prefix and suffix at line boundaries before splitting to
	// avoid allocating line slices for unchanged regions of large documents.
	minLen := len(prev)
	if len(curr) < minLen {
		minLen = len(curr)
	}
	i := 0
	lastNL := -1
	for i < minLen && prev[i] == curr[i] {
		if prev[i] == '\n' {
			lastNL = i
		}
		i++
	}
	switch {
	case i == len(prev) && i < len(curr) && curr[i] == '\n':
		prev = ""
		curr = curr[i+1:]
	case i == len(curr) && i < len(prev) && prev[i] == '\n':
		prev = prev[i+1:]
		curr = ""
	default:
		prev = prev[lastNL+1:]
		curr = curr[lastNL+1:]
	}

	pi, ci := len(prev), len(curr)
	firstNLOffset := 0
	for pi > 0 && ci > 0 && prev[pi-1] == curr[ci-1] {
		pi--
		ci--
		if prev[pi] == '\n' {
			firstNLOffset = len(prev) - pi
		}
	}
	switch {
	case pi == 0 && ci > 0 && curr[ci-1] == '\n':
		prev = ""
		curr = curr[:ci-1]
	case ci == 0 && pi > 0 && prev[pi-1] == '\n':
		prev = prev[:pi-1]
		curr = ""
	case firstNLOffset > 0:
		prev = prev[:len(prev)-firstNLOffset]
		curr = curr[:len(curr)-firstNLOffset]
	}

	var a, b []string
	if prev != "" {
		a = strings.Split(prev, "\n")
	}
	if curr != "" {
		b = strings.Split(curr, "\n")
	}
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return ""
	}
	if n == 0 {
		out := make([]string, m)
		for i, l := range b {
			out[i] = "+ " + l
		}
		return strings.Join(out, "\n")
	}
	if m == 0 {
		out := make([]string, n)
		for i, l := range a {
			out[i] = "- " + l
		}
		return strings.Join(out, "\n")
	}
	// Myers O((N+M)D) diff. The trace keeps only the reachable window
	// (length 2d+1) of each step as int32 instead of copying the whole
	// 2*maxD+1 vector, bounding memory to the executed distance.
	maxD := n + m
	if maxD > 4096 {
		maxD = 4096
	}
	v := make([]int, 2*maxD+1)
	offset := maxD
	trace := make([][]int32, 0, 64)
	foundD := -1
	for d := 0; d <= maxD; d++ {
		snap := make([]int32, 2*d+1)
		for k := -d; k <= d; k++ {
			snap[k+d] = int32(v[k+offset])
		}
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[k-1+offset] < v[k+1+offset]) {
				x = v[k+1+offset]
			} else {
				x = v[k-1+offset] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[k+offset] = x
			if x >= n && y >= m {
				foundD = d
				break
			}
		}
		if foundD >= 0 {
			break
		}
	}
	if foundD < 0 {
		out := make([]string, 0, len(a)+len(b))
		for _, l := range a {
			out = append(out, "- "+l)
		}
		for _, l := range b {
			out = append(out, "+ "+l)
		}
		return strings.Join(out, "\n")
	}
	// Backtrack edits
	type editOp struct {
		kind byte
		line string
	}
	var ops []editOp
	x, y := n, m
	for d := foundD; d > 0; d-- {
		vp := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && int(vp[k-1+d]) < int(vp[k+1+d])) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := int(vp[prevK+d])
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
		}
		if x == prevX {
			y--
			ops = append(ops, editOp{'+', b[y]})
		} else {
			x--
			ops = append(ops, editOp{'-', a[x]})
		}
	}
	out := make([]string, 0, len(ops))
	for i := len(ops) - 1; i >= 0; i-- {
		out = append(out, string(ops[i].kind)+" "+ops[i].line)
	}
	return strings.Join(out, "\n")
}

// Read extracts the visible page (or subtree) as compact markdown.
func (p *Page) Read(ctx context.Context, opts ...ReadOptions) (string, error) {
	if p.closed.Load() {
		return "", ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()
	opt := ReadOptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	if opt.Offset < 0 {
		return "", fmt.Errorf("read: offset must be >= 0, got %d", opt.Offset)
	}
	if opt.MaxChars < 0 {
		return "", fmt.Errorf("read: max_chars must be >= 0, got %d", opt.MaxChars)
	}
	if opt.MaxInline < 0 {
		return "", fmt.Errorf("read: max_inline must be >= 0, got %d", opt.MaxInline)
	}
	if opt.WaitMs < 0 {
		return "", fmt.Errorf("read: wait_ms must be >= 0, got %d", opt.WaitMs)
	}
	if opt.WaitMs > 30000 {
		opt.WaitMs = 30000
	}
	if opt.ScrollSteps < 0 {
		return "", fmt.Errorf("read: scroll_steps must be >= 0, got %d", opt.ScrollSteps)
	}
	if opt.ScrollSteps > 50 {
		opt.ScrollSteps = 50
	}
	closed, err := normalizeClosedDetails(opt.ClosedDetails)
	if err != nil {
		return "", err
	}
	frameWorld, err := p.oopifFrame(ctx, opt.Frame)
	if err != nil {
		return "", err
	}
	if err := p.scrollAndWait(ctx, frameWorld, opt.ScrollSteps, opt.WaitMs); err != nil {
		return "", err
	}
	var full string
	if cached, ok := p.tryReadCache(ctx, opt, frameWorld); ok {
		full = cached
	} else {
		useFrameWorld := frameWorld != ""
		readArgs := map[string]any{
			"selector":       opt.Selector,
			"closedDetails":  closed,
			"includeHidden":  opt.IncludeHidden,
			"frame":          opt.Frame,
			"mode":           opt.Mode,
			"metadata":       opt.Metadata,
			"metadataFormat": opt.MetadataFormat,
			"withRefs":       opt.WithRefs,
			"refBase":        p.maxRefNumber(),
		}
		var v Value
		var err error
		if useFrameWorld {
			readArgs["frame"] = ""
			v, err = p.evalReadOnlyInFrame(ctx, opt.Frame, readScript, readArgs)
		} else {
			v, err = p.evalRuntimeHelper(ctx, "", "read", readScript, readArgs)
		}
		if err != nil {
			return "", err
		}
		var out *struct {
			Markdown   string  `json:"markdown"`
			Mut        int64   `json:"mut"`
			TimeOrigin float64 `json:"timeOrigin"`
			Refs       []Node  `json:"refs"`
		}
		if err := v.Unmarshal(&out); err != nil {
			return "", err
		}
		if out == nil {
			return "", fmt.Errorf("read: selector %q not found", opt.Selector)
		}
		full = out.Markdown
		mut := out.Mut
		if opt.WithRefs && len(out.Refs) > 0 {
			p.registerReadRefs(out.Refs, frameWorld)
		}
		p.mu.Lock()
		prev := p.lastReadFull
		p.lastReadFull = full
		p.lastReadMut = mut
		p.lastReadTime = out.TimeOrigin
		p.lastReadOpts = opt
		p.hasLastRead = !opt.WithRefs
		p.mu.Unlock()
		if opt.Diff {
			full = diffReadLines(prev, full)
		}
	}
	if opt.SaveTo != "" {
		if err := writeFileAtomic0600(opt.SaveTo, []byte(full)); err != nil {
			return "", err
		}
		return fmt.Sprintf("Saved read to %s (%d bytes)", opt.SaveTo, len(full)), nil
	}
	return paginateRead(full, opt.Offset, opt.MaxChars), nil
}

// registerReadRefs records the refs assigned by Read(WithRefs: true) in the
// page ref-generation map and merges their cached nodes so later actions and
// Find/GetAttribute resolve them like snapshot refs. frame is the frame ref
// whose execution world owns the refs ("" for the main world).
func (p *Page) registerReadRefs(nodes []Node, frame string) {
	cache := make(map[string]int, len(nodes))
	cachedNodes := make([]cachedNode, len(nodes))
	valid := make([]Node, 0, len(nodes))
	for i, n := range nodes {
		if n.Ref == "" {
			continue
		}
		cache[n.Ref] = i
		cachedNodes[i] = cachedNode{
			node:       n,
			nameLower:  strings.ToLower(n.Name),
			roleLower:  strings.ToLower(n.Role),
			valueLower: strings.ToLower(n.Value),
		}
		valid = append(valid, n)
	}
	if len(valid) == 0 {
		return
	}
	p.recordRefGens("", valid, true)
	p.registerRefFrames(valid, frame)
	p.mu.RLock()
	includeSensitive := p.includeSensitive
	p.mu.RUnlock()
	p.mergeCache(cache, cachedNodes, includeSensitive)
}

func readFooter(start, end, total int, hasMore bool) string {
	if !hasMore {
		return fmt.Sprintf(".[read %d..%d of %d chars; end]", start, end, total)
	}
	return fmt.Sprintf(".[read %d..%d of %d chars; call read with offset=%d]", start, end, total, end)
}

// paginateRead slices full by rune offset and rune count, adjusting the end
// so links and fenced code blocks are not split, and appends a footer when
// pagination is in effect.
// PaginateRead slices full markdown by rune offset and maxChars with rune-safe
// link/code-fence boundaries.
func PaginateRead(full string, offset, maxChars int) string {
	return paginateRead(full, offset, maxChars)
}

func paginateRead(full string, offset, maxChars int) string {
	runes := []rune(full)
	total := len(runes)
	start := offset
	if start < 0 {
		start = 0
	}
	if start > total {
		start = total
	}
	end := total
	if maxChars > 0 {
		end = start + maxChars
		if end > total {
			end = total
		}
		if end < total {
			end = adjustReadEnd(runes, start, end)
		}
	}
	body := string(runes[start:end])
	paginated := maxChars > 0 || offset > 0
	if !paginated {
		return body
	}
	hasMore := end < total
	footer := readFooter(start, end, total, hasMore)
	if body == "" {
		return footer
	}
	return body + "\n" + footer
}

// adjustReadEnd moves end past a markdown link or fenced code block that would
// otherwise be cut in half.
func adjustReadEnd(runes []rune, start, end int) int {
	end = adjustForLinks(runes, end)
	end = adjustForFence(runes, end)
	return end
}

func adjustForLinks(runes []rune, end int) int {
	for i := 0; i < len(runes) && i < end; i++ {
		if runes[i] != '[' {
			continue
		}
		// Find ]( then the closing ).
		j := i + 1
		for j < len(runes) && !(runes[j] == ']' && j+1 < len(runes) && runes[j+1] == '(') {
			if runes[j] == '\n' && j-i > 500 {
				break
			}
			j++
		}
		if j >= len(runes) || !(runes[j] == ']' && j+1 < len(runes) && runes[j+1] == '(') {
			continue
		}
		k := j + 2
		depth := 1
		for k < len(runes) && depth > 0 {
			switch runes[k] {
			case '(':
				depth++
			case ')':
				depth--
			}
			k++
		}
		if depth != 0 {
			continue
		}
		linkEnd := k
		if i < end && end < linkEnd {
			end = linkEnd
		}
		i = linkEnd - 1
	}
	return end
}

func fencePrefix(line string) (byte, int) {
	if len(line) < 3 || (line[0] != '`' && line[0] != '~') {
		return 0, 0
	}
	ch := line[0]
	n := 0
	for n < len(line) && line[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0
	}
	return ch, n
}

func adjustForFence(runes []rune, end int) int {
	total := len(runes)
	lineStart := 0
	var fenceCh byte
	fenceLen := 0
	openEnd := 0
	for i := 0; i <= total; i++ {
		if i != total && runes[i] != '\n' {
			continue
		}
		line := strings.TrimSpace(string(runes[lineStart:i]))
		ch, n := fencePrefix(line)
		if fenceLen == 0 {
			if n >= 3 {
				fenceCh = ch
				fenceLen = n
				openEnd = i
			}
		} else if ch == fenceCh && n >= fenceLen && strings.TrimLeft(line, string(fenceCh)) == "" {
			if end > openEnd && end <= i {
				end = i
			}
			fenceCh = 0
			fenceLen = 0
			openEnd = 0
		}
		lineStart = i + 1
	}
	if fenceLen > 0 && end > openEnd {
		end = total
	}
	return end
}

// GrepMatch is one matched line with its 1-based line number and 0-based byte
// offset in the searched text.
