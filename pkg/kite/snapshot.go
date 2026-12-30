package kite

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrNoSnapshot means no snapshot cache exists yet.
var ErrNoSnapshot = errors.New("no snapshot cache: call Snapshot first")

// Node is one element captured by a snapshot.
type Node struct {
	Ref        string            `json:"ref"`
	Role       string            `json:"role"`
	Name       string            `json:"name"`
	Tag        string            `json:"tag"`
	Depth      int               `json:"depth"`
	Value      string            `json:"value,omitempty"`
	Checked    bool              `json:"checked,omitempty"`
	HasChecked bool              `json:"hasChecked,omitempty"`
	Disabled   bool              `json:"disabled,omitempty"`
	Sensitive  bool              `json:"sensitive,omitempty"`
	Expanded   *bool             `json:"expanded,omitempty"`
	Selected   *bool             `json:"selected,omitempty"`
	Pressed    *bool             `json:"pressed,omitempty"`
	Required   bool              `json:"required,omitempty"`
	Invalid    bool              `json:"invalid,omitempty"`
	Selector   string            `json:"selector,omitempty"`
	Attrs      map[string]string `json:"attrs,omitempty"`
}

// cachedNode stores pre-lowercased searchable fields for zero-alloc Find.
type cachedNode struct {
	node       Node
	nameLower  string
	roleLower  string
	valueLower string
}

func writeQuoted(b *strings.Builder, s string) {
	var buf [128]byte
	b.Write(strconv.AppendQuote(buf[:0], s))
}

func writeBoolAttr(b *strings.Builder, prefix string, v bool) {
	b.WriteString(prefix)
	if v {
		b.WriteString("true")
	} else {
		b.WriteString("false")
	}
}

func (n Node) writeTo(b *strings.Builder) {
	b.WriteString("- ")
	b.WriteString(n.Role)
	if n.Name != "" {
		b.WriteByte(' ')
		writeQuoted(b, n.Name)
	}
	if n.Ref != "" {
		b.WriteString(" [ref=")
		b.WriteString(n.Ref)
		b.WriteByte(']')
	}
	if n.Value != "" {
		b.WriteString(" value=")
		writeQuoted(b, n.Value)
	}
	if n.Checked {
		b.WriteString(" checked")
	} else if n.HasChecked {
		b.WriteString(" checked=false")
	}
	if n.Disabled {
		b.WriteString(" disabled")
	}
	if n.Expanded != nil {
		writeBoolAttr(b, " expanded=", *n.Expanded)
	}
	if n.Selected != nil {
		writeBoolAttr(b, " selected=", *n.Selected)
	}
	if n.Pressed != nil {
		writeBoolAttr(b, " pressed=", *n.Pressed)
	}
	if n.Required {
		b.WriteString(" required")
	}
	if n.Invalid {
		b.WriteString(" invalid")
	}
}

func (n Node) writeCompactTo(b *strings.Builder) {
	b.WriteString(n.Ref)
	b.WriteByte(' ')
	b.WriteString(n.Role)
	if n.Name != "" {
		b.WriteByte(' ')
		writeQuoted(b, n.Name)
	}
	if n.Value != "" {
		b.WriteString(" =")
		writeQuoted(b, n.Value)
	}
	if n.Checked {
		b.WriteString(" checked")
	}
	if n.Disabled {
		b.WriteString(" disabled")
	}
}

func (n Node) render() string {
	var b strings.Builder
	b.Grow(len(n.Role) + len(n.Name) + len(n.Ref) + len(n.Value) + 24)
	n.writeTo(&b)
	return b.String()
}

// Snapshot is a compact accessibility view of a page plus the refs that input
// actions can address.
type Snapshot struct {
	URL           string
	Title         string
	Tree          string
	RefCount      int
	Nodes         []Node
	SkippedHidden int
	Truncated     bool
	CacheHit      bool
	Diff          string
	Generation    uint64
}

// String renders the snapshot in the same shape agents already expect.
func (s Snapshot) String() string {
	var b strings.Builder
	b.Grow(len(s.URL) + len(s.Title) + len(s.Tree) + len(s.Diff) + 96)
	b.WriteString("- Page URL: ")
	b.WriteString(s.URL)
	b.WriteString("\n- Page Title: ")
	b.WriteString(s.Title)
	b.WriteString("\n- Refs: ")
	b.WriteString(strconv.Itoa(s.RefCount))
	if s.Truncated {
		b.WriteString("\n- Truncated: true")
	}
	if s.Diff != "" {
		b.WriteString("\n- Diff\n```diff\n")
		b.WriteString(s.Diff)
		b.WriteString("\n```\n")
		return b.String()
	}
	b.WriteString("\n- Page Snapshot\n```yaml\n")
	b.WriteString(s.Tree)
	b.WriteString("\n```\n")
	return b.String()
}

// SnapshotOptions tunes what Snapshot captures.
type SnapshotOptions struct {
	// Mode selects the node set: "full" (default) keeps landmarks, headings,
	// images and iframes; "interactive" keeps only nodes actions can address.
	Mode string
	// Depth caps the rendered tree depth (default 14).
	Depth int
	// Ref scopes the snapshot to one element from the previous snapshot.
	Ref string
	// Selector scopes the snapshot to the first element matching it.
	Selector string
	// Frame scopes the snapshot to one frame from Frames ("main", "f1", ...).
	Frame string
	// ClosedDetails controls content of closed <details>: "expand" (default),
	// "mark" or "omit".
	ClosedDetails string
	// IncludeHidden includes elements with display:none, visibility:hidden or
	// content-visibility:hidden.
	IncludeHidden bool
	// IncludeSensitiveValues opts into returning password input values.
	IncludeSensitiveValues bool
	// MaxNodes caps the number of refs/nodes captured (default 400, max 2000).
	MaxNodes int
	// Compact emits a denser line format without YAML list/bracket framing.
	Compact bool
	// Diff compares the new snapshot against the previous cached snapshot.
	Diff bool
	// IncludeAllAttrs keeps every DOM attribute in Node.Attrs. By default only
	// semantic attributes (value, type, href, aria-*, data-test*, ...) are kept.
	IncludeAllAttrs bool
	// forceFresh bypasses the snapshot cache (used by ref recovery).
	forceFresh bool
}

// Snapshot walks the DOM, records refs in the page, caches the nodes in Go and
// returns the compact tree. Later queries (GetAttribute, Find) are answered
// from the cache without a protocol roundtrip.
func (p *Page) Snapshot(ctx context.Context, opts ...SnapshotOptions) (Snapshot, error) {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	opt := SnapshotOptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	if opt.Mode == "" {
		opt.Mode = "full"
	}
	if opt.Depth <= 0 {
		opt.Depth = 14
	}
	if opt.MaxNodes <= 0 {
		opt.MaxNodes = 400
	} else if opt.MaxNodes > 2000 {
		opt.MaxNodes = 2000
	}
	if opt.Ref != "" && opt.Selector != "" {
		return Snapshot{}, errors.New("snapshot: ref and selector are mutually exclusive")
	}
	if opt.Frame != "" && (opt.Ref != "" || opt.Selector != "") {
		return Snapshot{}, errors.New("snapshot: frame and ref/selector are mutually exclusive")
	}
	var closedErr error
	opt.ClosedDetails, closedErr = normalizeClosedDetails(opt.ClosedDetails)
	if closedErr != nil {
		return Snapshot{}, closedErr
	}
	frameWorld, frameErr := p.oopifFrame(ctx, opt.Frame)
	if frameErr != nil {
		return Snapshot{}, frameErr
	}

	forceFresh := opt.forceFresh
	opt.forceFresh = false
	if !forceFresh {
		if cached, mut, ok := p.trySnapshotCache(ctx, opt, frameWorld); ok {
			return cached, nil
		} else {
			_ = mut
		}
	}
	prevNodes, hasPrev := p.lastNodesForDiff()
	useFrameWorld := frameWorld != ""
	evalOpts := map[string]any{
		"includeAllAttrs":        opt.IncludeAllAttrs,
		"refBase":                p.maxRefNumber(),
		"mode":                   opt.Mode,
		"depth":                  opt.Depth,
		"maxNodes":               opt.MaxNodes,
		"ref":                    opt.Ref,
		"selector":               opt.Selector,
		"frame":                  opt.Frame,
		"closedDetails":          opt.ClosedDetails,
		"includeHidden":          opt.IncludeHidden,
		"includeSensitiveValues": opt.IncludeSensitiveValues,
	}
	var v Value
	var err error
	if useFrameWorld {
		// Evaluate inside the frame's own execution world so cross-origin
		// (OOPIF) frames are readable. The script then treats that document as
		// its main document.
		evalOpts["frame"] = ""
		v, err = p.evalReadOnlyInFrame(ctx, opt.Frame, snapshotScript, evalOpts)
	} else {
		v, err = p.evalInternal(ctx, snapshotScript, evalOpts)
	}
	if err != nil {
		return Snapshot{}, err
	}
	var raw struct {
		URL           string  `json:"url"`
		Title         string  `json:"title"`
		Nodes         []Node  `json:"nodes"`
		Refs          int     `json:"refs"`
		Missing       bool    `json:"missing"`
		Error         string  `json:"error"`
		SkippedHidden int     `json:"skippedHidden"`
		Truncated     bool    `json:"truncated"`
		Mut           int64   `json:"mut"`
		TimeOrigin    float64 `json:"timeOrigin"`
	}
	if err := v.Unmarshal(&raw); err != nil {
		return Snapshot{}, err
	}
	if raw.Error != "" {
		return Snapshot{}, fmt.Errorf("snapshot: %s", raw.Error)
	}
	if raw.Missing {
		return Snapshot{}, fmt.Errorf("snapshot: target not found (frame=%q ref=%q selector=%q)", opt.Frame, opt.Ref, opt.Selector)
	}

	cache := make(map[string]int, len(raw.Nodes))
	cachedNodes := make([]cachedNode, len(raw.Nodes))
	var b strings.Builder
	b.Grow(len(raw.Nodes) * 48)
	for i, n := range raw.Nodes {
		cache[n.Ref] = i
		cachedNodes[i] = cachedNode{
			node:       n,
			nameLower:  strings.ToLower(n.Name),
			roleLower:  strings.ToLower(n.Role),
			valueLower: strings.ToLower(n.Value),
		}
		if opt.Compact {
			n.writeCompactTo(&b)
		} else {
			for d := 0; d < n.Depth; d++ {
				b.WriteString("  ")
			}
			n.writeTo(&b)
		}
		b.WriteByte('\n')
	}
	isScoped := opt.Selector != "" || opt.Ref != "" || useFrameWorld
	gen := p.recordRefGens(raw.URL, raw.Nodes, isScoped)
	p.registerRefFrames(raw.Nodes, frameWorld)
	if isScoped {
		p.mergeCache(cache, cachedNodes, opt.IncludeSensitiveValues)
	} else {
		p.setCache(cache, cachedNodes, opt.IncludeSensitiveValues)
	}
	snap := Snapshot{
		URL:           raw.URL,
		Title:         raw.Title,
		Tree:          strings.TrimRight(b.String(), "\n"),
		RefCount:      raw.Refs,
		Nodes:         raw.Nodes,
		SkippedHidden: raw.SkippedHidden,
		Truncated:     raw.Truncated,
		Generation:    gen,
	}
	if opt.Diff {
		snap.Diff = diffSnapshots(prevNodes, hasPrev, raw.Nodes)
		if snap.Diff == "" {
			snap.Diff = "No changes"
		}
	}
	p.saveSnapshotCacheWithMut(opt, snap, raw.Mut, raw.TimeOrigin)
	return snap, nil
}

// Find searches the cached snapshot nodes by name, role or value (case
// insensitive substring). It never touches the browser.
func (p *Page) Find(pattern string) ([]Node, error) {
	p.mu.RLock()
	nodes := p.cacheNodes
	hasCache := p.cache != nil
	p.mu.RUnlock()
	if !hasCache {
		return nil, ErrNoSnapshot
	}
	pat := pattern
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if (c >= 'A' && c <= 'Z') || c >= 0x80 {
			pat = strings.ToLower(pattern)
			break
		}
	}
	patLen := len(pat)
	out := make([]Node, 0, 8)
	for i := range nodes {
		cn := &nodes[i]
		if (len(cn.nameLower) >= patLen && strings.Contains(cn.nameLower, pat)) ||
			(len(cn.roleLower) >= patLen && strings.Contains(cn.roleLower, pat)) ||
			(len(cn.valueLower) >= patLen && strings.Contains(cn.valueLower, pat)) {
			out = append(out, cn.node)
		}
	}
	return out, nil
}

// GetAttribute answers from the snapshot cache when possible, falling back to
// a live CDP read for refs the cache does not know.
func (p *Page) GetAttribute(ctx context.Context, ref, name string) (string, error) {
	if v, ok := p.cachedAttribute(ref, name); ok {
		return v, nil
	}
	return p.liveGetAttribute(ctx, ref, name)
}

func (p *Page) cachedAttribute(ref, name string) (string, bool) {
	p.mu.RLock()
	idx, ok := p.cache[ref]
	if !ok {
		p.mu.RUnlock()
		return "", false
	}
	n := p.cacheNodes[idx].node
	includeSensitive := p.includeSensitive
	p.mu.RUnlock()
	if name == "value" {
		if n.Sensitive && !includeSensitive {
			return "[redacted]", true
		}
		return n.Value, true
	}
	switch name {
	case "checked":
		return strconv.FormatBool(n.Checked), true
	case "disabled":
		return strconv.FormatBool(n.Disabled), true
	}
	if v, ok := n.Attrs[name]; ok {
		return v, true
	}
	// Not captured in the snapshot cache (default snapshots keep only semantic
	// attributes): fall back to a live CDP read.
	return "", false
}

func (p *Page) liveGetAttribute(ctx context.Context, ref, name string) (string, error) {
	p.mu.RLock()
	includeSensitive := p.includeSensitive
	p.mu.RUnlock()
	v, err := p.evalInternal(ctx, `(ref, name, includeSensitive) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return { found: false };
		if (name === 'value' && el.tagName.toLowerCase() === 'input' &&
			(el.type || '').toLowerCase() === 'password' && !includeSensitive) {
			return { found: true, value: '[redacted]' };
		}
		if (name === 'checked' || name === 'value' || name === 'disabled') {
			return { found: true, value: String(el[name]) };
		}
		const attr = el.getAttribute(name);
		return { found: true, value: attr === null ? 'null' : attr };
	}`, ref, name, includeSensitive)
	if err != nil {
		return "", err
	}
	var res struct {
		Found bool   `json:"found"`
		Value string `json:"value"`
	}
	if err := v.Unmarshal(&res); err != nil {
		return "", err
	}
	if !res.Found {
		return "", ErrUnknownRef
	}
	return res.Value, nil
}

// SetIncludeSensitiveValues controls whether password input values are
// returned by live GetAttribute calls. SnapshotOptions.IncludeSensitiveValues
// controls this for a single snapshot and updates the same flag.
func (p *Page) SetIncludeSensitiveValues(v bool) {
	p.mu.Lock()
	p.includeSensitive = v
	p.mu.Unlock()
}

func (p *Page) setCache(cache map[string]int, nodes []cachedNode, includeSensitive bool) {
	p.mu.Lock()
	p.cache = cache
	p.cacheNodes = nodes
	p.includeSensitive = includeSensitive
	p.mu.Unlock()
}

func (p *Page) mergeCache(cache map[string]int, nodes []cachedNode, includeSensitive bool) {
	p.mu.Lock()
	if p.cache == nil {
		p.cache = cache
		p.cacheNodes = nodes
		p.includeSensitive = includeSensitive
		p.mu.Unlock()
		return
	}
	for ref, idx := range cache {
		cn := nodes[idx]
		if oldIdx, exists := p.cache[ref]; exists {
			p.cacheNodes[oldIdx] = cn
		} else {
			p.cache[ref] = len(p.cacheNodes)
			p.cacheNodes = append(p.cacheNodes, cn)
		}
	}
	p.includeSensitive = includeSensitive
	p.mu.Unlock()
}

func (p *Page) setCachedValue(ref, value string) {
	p.mu.Lock()
	if idx, ok := p.cache[ref]; ok {
		if p.cacheNodes[idx].node.Sensitive && !p.includeSensitive {
			p.cacheNodes[idx].node.Value = ""
			p.cacheNodes[idx].valueLower = ""
			p.mu.Unlock()
			return
		}
		p.cacheNodes[idx].node.Value = value
		p.cacheNodes[idx].valueLower = strings.ToLower(value)
	}
	p.mu.Unlock()
}

func (p *Page) lastNodesForDiff() ([]Node, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.lastSnap.Nodes) == 0 {
		return nil, false
	}
	out := make([]Node, len(p.lastSnap.Nodes))
	copy(out, p.lastSnap.Nodes)
	return out, true
}

func (p *Page) invalidateCache() {
	p.mu.Lock()
	p.cache = nil
	p.cacheNodes = nil
	p.hasLastSnap = false
	p.hasLastRead = false
	p.hasLastLoad = false
	p.hasLastExtract = false
	p.mu.Unlock()
}

func sameSnapshotCacheKey(a, b SnapshotOptions) bool {
	a.Diff = false
	b.Diff = false
	return a == b
}

func (p *Page) trySnapshotCache(ctx context.Context, opt SnapshotOptions, frameWorld string) (Snapshot, int64, bool) {
	if opt.Diff {
		return Snapshot{}, 0, false
	}
	p.mu.RLock()
	has := p.hasLastSnap && sameSnapshotCacheKey(p.lastSnapOpts, opt)
	mut := p.lastSnapMut
	lastTime := p.lastSnapTime
	snap := p.lastSnap
	p.mu.RUnlock()
	if !has || mut < 0 {
		return Snapshot{}, 0, false
	}
	st, ok := p.probeMutState(ctx, frameWorld)
	if !ok || !st.R || !st.matches(mut, lastTime) {
		return Snapshot{}, 0, false
	}
	snap.CacheHit = true
	if len(snap.Nodes) > 0 {
		nodes := make([]Node, len(snap.Nodes))
		copy(nodes, snap.Nodes)
		snap.Nodes = nodes
	}
	return snap, st.N, true
}

func (p *Page) saveSnapshotCacheWithMut(opt SnapshotOptions, snap Snapshot, mut int64, timeOrigin float64) {
	if mut < 0 {
		return
	}
	p.mu.Lock()
	p.hasLastSnap = true
	p.lastSnapMut = mut
	p.lastSnapTime = timeOrigin
	p.lastSnapOpts = opt
	p.lastSnap = snap
	p.mu.Unlock()
}

func (p *Page) bumpSnapGen() {
	p.mu.Lock()
	p.snapGen++
	p.mu.Unlock()
}

func (p *Page) recordRefGens(url string, nodes []Node, scoped bool) uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !scoped {
		p.snapGen++
	} else if p.snapGen == 0 {
		p.snapGen = 1
	}
	if p.refGen == nil {
		p.refGen = map[string]uint64{}
	}
	if p.refIdentities == nil {
		p.refIdentities = map[uint64]map[string]Node{}
	}
	if p.refSnapURL == nil {
		p.refSnapURL = map[uint64]string{}
	}
	if !scoped {
		p.refIdentities[p.snapGen] = map[string]Node{}
		p.refSnapURL[p.snapGen] = url
	}
	if p.refIdentities[p.snapGen] == nil {
		p.refIdentities[p.snapGen] = map[string]Node{}
	}
	if p.refSnapURL[p.snapGen] == "" {
		p.refSnapURL[p.snapGen] = url
	}
	for _, n := range nodes {
		if n.Ref != "" {
			p.refGen[n.Ref] = p.snapGen
			p.refIdentities[p.snapGen][n.Ref] = n
		}
	}
	if !scoped {
		for k, g := range p.refGen {
			if g+1 < p.snapGen {
				delete(p.refGen, k)
				delete(p.refFrames, k)
			}
		}
		for g := range p.refIdentities {
			if g+1 < p.snapGen {
				delete(p.refIdentities, g)
				delete(p.refSnapURL, g)
			}
		}
	}
	return p.snapGen
}

func (p *Page) checkRefGen(ref string) error {
	p.mu.RLock()
	gen, seen := p.refGen[ref]
	cur := p.snapGen
	p.mu.RUnlock()
	if seen && gen < cur {
		return ErrStaleRef
	}
	return nil
}

func refNum(ref string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(ref, "e"))
	return n
}

// snapshotScript builds a bounded tree and stores element handles in
// window.__kite_refs. Refs are only valid until the next snapshot/navigation.

const (
	ClosedDetailsExpand = "expand"
	ClosedDetailsMark   = "mark"
	ClosedDetailsOmit   = "omit"
)

func normalizeClosedDetails(v string) (string, error) {
	switch v {
	case "", ClosedDetailsExpand:
		return ClosedDetailsExpand, nil
	case ClosedDetailsMark:
		return ClosedDetailsMark, nil
	case ClosedDetailsOmit:
		return ClosedDetailsOmit, nil
	default:
		return "", fmt.Errorf("invalid closed_details %q: must be expand, mark or omit", v)
	}
}

// ComputedStyle returns the computed CSS properties of ref. When properties
// is non-empty only those are returned.
func (p *Page) ComputedStyle(ctx context.Context, ref string, properties ...string) (map[string]string, error) {
	v, err := p.evalInternal(ctx, `(ref, props) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return null;
		const cs = getComputedStyle(el);
		const out = {};
		if (props && props.length) {
			for (const k of props) out[k] = cs.getPropertyValue(k);
		} else {
			for (const k of cs) out[k] = cs.getPropertyValue(k);
		}
		return out;
	}`, ref, properties)
	if err != nil {
		return nil, err
	}
	var out map[string]string
	if err := v.Unmarshal(&out); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, ErrUnknownRef
	}
	return out, nil
}
