package kite

import (
	"context"
	"sort"
	"strings"
)

// FieldCandidate represents one candidate value for an auto-mapped field.
type FieldCandidate struct {
	Value      any     `json:"value"`
	Raw        string  `json:"raw,omitempty"`
	Source     string  `json:"source"`
	Path       string  `json:"path"`
	Confidence float64 `json:"confidence"`
}

// MappedField holds the highest-confidence resolved value plus fallback candidates.
type MappedField struct {
	Value      any              `json:"value"`
	Raw        string           `json:"raw,omitempty"`
	Source     string           `json:"source"`
	Path       string           `json:"path"`
	Confidence float64          `json:"confidence"`
	Candidates []FieldCandidate `json:"candidates,omitempty"`
}

var defaultAutoFields = []string{
	"title", "description", "price", "currency", "availability", "sku",
	"brand", "rating", "review_count", "author", "published_at", "modified_at",
	"image", "url", "canonical", "breadcrumbs",
}

// AutoExtract resolves canonical fields using JSON-LD -> Microdata -> OpenGraph/Meta -> Semantic DOM -> Heuristic cascade.
func (p *Page) AutoExtract(ctx context.Context, fields ...string) (map[string]MappedField, error) {
	if p.closed.Load() {
		return nil, ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()

	v, err := p.evalInternal(ctx, autoMapScript, nil)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Metadata rawMetadataPayload        `json:"metadata"`
		DOM      map[string]FieldCandidate `json:"dom"`
		KV       []KeyValueGroup           `json:"kv"`
	}
	if err := v.Unmarshal(&payload); err != nil {
		return nil, err
	}
	meta := buildPageMetadata(payload.Metadata)
	return resolveAutoMappedFields(meta, payload.DOM, payload.KV, fields), nil
}

func resolveAutoMappedFields(meta PageMetadata, dom map[string]FieldCandidate, kvs []KeyValueGroup, fields []string) map[string]MappedField {
	if len(fields) == 0 {
		fields = defaultAutoFields
	}
	cands := make(map[string][]FieldCandidate)
	add := func(field string, c FieldCandidate) {
		if c.Value == nil {
			return
		}
		if s, ok := c.Value.(string); ok && strings.TrimSpace(s) == "" {
			return
		}
		cands[field] = append(cands[field], c)
	}

	// 1. JSON-LD (0.90 - 0.98) via SchemaGraph (@graph / @id / @type normalized)
	graph := BuildSchemaGraph(meta)
	for _, n := range graph.Nodes {
		if n.Source != "jsonld" {
			continue
		}
		data := graph.ResolveNode(n)
		typeName := "JSONLD"
		if len(n.Types) > 0 {
			typeName = n.Types[0]
		}
		if v, ok := data["name"].(string); ok {
			add("title", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "jsonld", Path: typeName + ".name", Confidence: 0.95})
		} else if v, ok := data["headline"].(string); ok {
			add("title", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "jsonld", Path: typeName + ".headline", Confidence: 0.95})
		}
		if v, ok := data["description"].(string); ok {
			add("description", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "jsonld", Path: typeName + ".description", Confidence: 0.94})
		}
		if v, ok := data["sku"].(string); ok {
			add("sku", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "jsonld", Path: typeName + ".sku", Confidence: 0.96})
		}
		if br, ok := data["brand"].(map[string]any); ok {
			if bn, ok := br["name"].(string); ok {
				add("brand", FieldCandidate{Value: cleanExtractText(bn, false), Raw: bn, Source: "jsonld", Path: typeName + ".brand.name", Confidence: 0.95})
			}
		} else if bn, ok := data["brand"].(string); ok {
			add("brand", FieldCandidate{Value: cleanExtractText(bn, false), Raw: bn, Source: "jsonld", Path: typeName + ".brand", Confidence: 0.94})
		}
		if au, ok := data["author"].(map[string]any); ok {
			if an, ok := au["name"].(string); ok {
				add("author", FieldCandidate{Value: cleanExtractText(an, false), Raw: an, Source: "jsonld", Path: typeName + ".author.name", Confidence: 0.95})
			}
		} else if an, ok := data["author"].(string); ok {
			add("author", FieldCandidate{Value: cleanExtractText(an, false), Raw: an, Source: "jsonld", Path: typeName + ".author", Confidence: 0.93})
		}
		if v, ok := data["datePublished"].(string); ok {
			if iso, ok := ParseISODate(v); ok {
				add("published_at", FieldCandidate{Value: iso, Raw: v, Source: "jsonld", Path: typeName + ".datePublished", Confidence: 0.96})
			}
		}
		if v, ok := data["dateModified"].(string); ok {
			if iso, ok := ParseISODate(v); ok {
				add("modified_at", FieldCandidate{Value: iso, Raw: v, Source: "jsonld", Path: typeName + ".dateModified", Confidence: 0.96})
			}
		}
		if img, ok := data["image"].(string); ok {
			add("image", FieldCandidate{Value: ResolveExtractURL(img, meta.BaseURI), Raw: img, Source: "jsonld", Path: typeName + ".image", Confidence: 0.94})
		}
		if offers, ok := data["offers"].(map[string]any); ok {
			extractOfferCandidates(offers, typeName+".offers", add)
		} else if offersArr, ok := data["offers"].([]any); ok && len(offersArr) > 0 {
			if om, ok := offersArr[0].(map[string]any); ok {
				extractOfferCandidates(om, typeName+".offers[0]", add)
			}
		}
		if ar, ok := data["aggregateRating"].(map[string]any); ok {
			if rv, ok := parseAnyFloat(ar["ratingValue"]); ok {
				add("rating", FieldCandidate{Value: rv, Source: "jsonld", Path: typeName + ".aggregateRating.ratingValue", Confidence: 0.96})
			}
			if rc, ok := parseAnyFloat(ar["reviewCount"]); ok {
				add("review_count", FieldCandidate{Value: int(rc), Source: "jsonld", Path: typeName + ".aggregateRating.reviewCount", Confidence: 0.96})
			}
		}
		if items, ok := data["itemListElement"].([]any); ok && len(items) > 0 {
			var crumbs []string
			for _, it := range items {
				if im, ok := it.(map[string]any); ok {
					if nm, ok := im["name"].(string); ok && nm != "" {
						crumbs = append(crumbs, nm)
					}
				}
			}
			if len(crumbs) > 0 {
				add("breadcrumbs", FieldCandidate{Value: crumbs, Source: "jsonld", Path: typeName + ".itemListElement", Confidence: 0.95})
			}
		}
	}

	// 2. Microdata (0.82 - 0.89)
	for _, md := range meta.Microdata {
		if v, ok := md.Properties["name"].(string); ok {
			add("title", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "microdata", Path: "[itemprop=name]", Confidence: 0.86})
		} else if v, ok := md.Properties["headline"].(string); ok {
			add("title", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "microdata", Path: "[itemprop=headline]", Confidence: 0.86})
		}
		if v, ok := md.Properties["description"].(string); ok {
			add("description", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "microdata", Path: "[itemprop=description]", Confidence: 0.85})
		}
		if v, ok := md.Properties["price"].(string); ok {
			if mv, ok := ParseMoney(v); ok {
				add("price", FieldCandidate{Value: mv, Raw: v, Source: "microdata", Path: "[itemprop=price]", Confidence: 0.87})
			}
		}
		if v, ok := md.Properties["priceCurrency"].(string); ok {
			add("currency", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "microdata", Path: "[itemprop=priceCurrency]", Confidence: 0.86})
		}
		if v, ok := md.Properties["availability"].(string); ok {
			add("availability", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "microdata", Path: "[itemprop=availability]", Confidence: 0.85})
		}
		if v, ok := md.Properties["sku"].(string); ok {
			add("sku", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "microdata", Path: "[itemprop=sku]", Confidence: 0.87})
		}
		if v, ok := md.Properties["brand"].(string); ok {
			add("brand", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "microdata", Path: "[itemprop=brand]", Confidence: 0.86})
		}
		if v, ok := md.Properties["author"].(string); ok {
			add("author", FieldCandidate{Value: cleanExtractText(v, false), Raw: v, Source: "microdata", Path: "[itemprop=author]", Confidence: 0.85})
		}
		if v, ok := md.Properties["image"].(string); ok {
			add("image", FieldCandidate{Value: ResolveExtractURL(v, meta.BaseURI), Raw: v, Source: "microdata", Path: "[itemprop=image]", Confidence: 0.85})
		}
		if v, ok := md.Properties["datePublished"].(string); ok {
			if iso, ok := ParseISODate(v); ok {
				add("published_at", FieldCandidate{Value: iso, Raw: v, Source: "microdata", Path: "[itemprop=datePublished]", Confidence: 0.86})
			}
		}
		if v, ok := md.Properties["dateModified"].(string); ok {
			if iso, ok := ParseISODate(v); ok {
				add("modified_at", FieldCandidate{Value: iso, Raw: v, Source: "microdata", Path: "[itemprop=dateModified]", Confidence: 0.86})
			}
		}
		if rv, ok := parseAnyFloat(md.Properties["ratingValue"]); ok {
			add("rating", FieldCandidate{Value: rv, Source: "microdata", Path: "[itemprop=ratingValue]", Confidence: 0.87})
		}
		if rc, ok := parseAnyFloat(md.Properties["reviewCount"]); ok {
			add("review_count", FieldCandidate{Value: int(rc), Source: "microdata", Path: "[itemprop=reviewCount]", Confidence: 0.87})
		}
	}

	// 3. OpenGraph / Twitter / Meta (0.72 - 0.82)
	if meta.OpenGraph != nil {
		if v, ok := meta.OpenGraph["og:title"].(string); ok {
			add("title", FieldCandidate{Value: v, Raw: v, Source: "opengraph", Path: "meta[property='og:title']", Confidence: 0.80})
		}
		if v, ok := meta.OpenGraph["og:description"].(string); ok {
			add("description", FieldCandidate{Value: v, Raw: v, Source: "opengraph", Path: "meta[property='og:description']", Confidence: 0.79})
		}
		if v, ok := meta.OpenGraph["og:image"].(string); ok {
			add("image", FieldCandidate{Value: v, Raw: v, Source: "opengraph", Path: "meta[property='og:image']", Confidence: 0.79})
		} else if arr, ok := meta.OpenGraph["og:image"].([]any); ok && len(arr) > 0 {
			if v, ok := arr[0].(string); ok {
				add("image", FieldCandidate{Value: v, Raw: v, Source: "opengraph", Path: "meta[property='og:image']", Confidence: 0.79})
			}
		}
	}
	if meta.Title != "" {
		add("title", FieldCandidate{Value: meta.Title, Raw: meta.Title, Source: "meta", Path: "title", Confidence: 0.72})
	}
	if meta.Description != "" {
		add("description", FieldCandidate{Value: meta.Description, Raw: meta.Description, Source: "meta", Path: "meta[name=description]", Confidence: 0.75})
	}
	if meta.Author != "" {
		add("author", FieldCandidate{Value: meta.Author, Raw: meta.Author, Source: "meta", Path: "meta[name=author]", Confidence: 0.78})
	}
	if meta.Canonical != "" {
		add("canonical", FieldCandidate{Value: meta.Canonical, Raw: meta.Canonical, Source: "meta", Path: "link[rel=canonical]", Confidence: 0.90})
	}
	if meta.URL != "" {
		add("url", FieldCandidate{Value: meta.URL, Raw: meta.URL, Source: "meta", Path: "location.href", Confidence: 0.95})
	}
	if meta.PublishedAt != "" {
		if iso, ok := ParseISODate(meta.PublishedAt); ok {
			add("published_at", FieldCandidate{Value: iso, Raw: meta.PublishedAt, Source: "meta", Path: "meta[published_time]", Confidence: 0.78})
		}
	}

	// 4. Semantic DOM & KV candidates (0.50 - 0.72)
	for field, cand := range dom {
		if field == "price" {
			if s, ok := cand.Value.(string); ok {
				if mv, ok := ParseMoney(s); ok {
					cand.Value = mv
					add("price", cand)
					if mv.Currency != "" {
						add("currency", FieldCandidate{Value: mv.Currency, Source: cand.Source, Path: cand.Path, Confidence: cand.Confidence})
					}
					continue
				}
			}
		}
		if field == "published_at" {
			if s, ok := cand.Value.(string); ok {
				if iso, ok := ParseISODate(s); ok {
					cand.Value = iso
				}
			}
		}
		add(field, cand)
	}
	for _, kv := range kvs {
		for k, v := range kv.Pairs {
			kl := strings.ToLower(k)
			switch {
			case strings.Contains(kl, "sku") || strings.Contains(kl, "model"):
				add("sku", FieldCandidate{Value: v, Raw: v, Source: "kv", Path: kv.Selector + ":" + k, Confidence: 0.68})
			case strings.Contains(kl, "brand") || strings.Contains(kl, "manufacturer"):
				add("brand", FieldCandidate{Value: v, Raw: v, Source: "kv", Path: kv.Selector + ":" + k, Confidence: 0.68})
			}
		}
	}

	out := make(map[string]MappedField)
	for _, f := range fields {
		list := cands[f]
		if len(list) == 0 {
			continue
		}
		sort.SliceStable(list, func(i, j int) bool {
			return list[i].Confidence > list[j].Confidence
		})
		best := list[0]
		out[f] = MappedField{
			Value:      best.Value,
			Raw:        best.Raw,
			Source:     best.Source,
			Path:       best.Path,
			Confidence: best.Confidence,
			Candidates: list,
		}
	}
	return out
}

func extractOfferCandidates(offers map[string]any, prefix string, add func(string, FieldCandidate)) {
	curr, _ := offers["priceCurrency"].(string)
	if curr != "" {
		add("currency", FieldCandidate{Value: curr, Raw: curr, Source: "jsonld", Path: prefix + ".priceCurrency", Confidence: 0.96})
	}
	if p, ok := parseAnyFloat(offers["price"]); ok {
		raw := ""
		if s, ok := offers["price"].(string); ok {
			raw = s
		}
		add("price", FieldCandidate{Value: MoneyValue{Amount: p, Currency: curr, Raw: raw}, Raw: raw, Source: "jsonld", Path: prefix + ".price", Confidence: 0.97})
	}
	if avail, ok := offers["availability"].(string); ok && avail != "" {
		add("availability", FieldCandidate{Value: avail, Raw: avail, Source: "jsonld", Path: prefix + ".availability", Confidence: 0.95})
	}
}

func parseAnyFloat(v any) (float64, bool) {
	switch tv := v.(type) {
	case float64:
		return tv, true
	case int:
		return float64(tv), true
	case string:
		return ParseNumber(tv)
	default:
		return 0, false
	}
}

const autoMapScript = `() => {
  const metaFn = ` + metadataScript + `;
  const metadata = metaFn();
  const dom = {};
  const txt = (el) => ((el.innerText !== undefined ? el.innerText : el.textContent) || '').replace(/\s+/g, ' ').trim();
  const h1 = document.querySelector('h1');
  if (h1 && txt(h1)) dom.title = { value: txt(h1), raw: txt(h1), source: 'semantic_dom', path: 'h1', confidence: 0.68 };
  const tm = document.querySelector('time[datetime]');
  if (tm) {
    const dt = tm.getAttribute('datetime') || txt(tm);
    if (dt) dom.published_at = { value: dt, raw: dt, source: 'semantic_dom', path: 'time[datetime]', confidence: 0.70 };
  }
  const au = document.querySelector('a[rel="author"], [rel="author"]');
  if (au && txt(au)) dom.author = { value: txt(au), raw: txt(au), source: 'semantic_dom', path: '[rel=author]', confidence: 0.68 };
  const pr = document.querySelector('[data-testid*="price" i], [class*="price" i]');
  if (pr && txt(pr)) dom.price = { value: txt(pr), raw: txt(pr), source: 'semantic_dom', path: pr.tagName.toLowerCase(), confidence: 0.62 };
  const img = document.querySelector('main img[src], article img[src], img[src]');
  if (img && img.getAttribute('src')) {
    const s = img.src || img.getAttribute('src');
    dom.image = { value: s, raw: s, source: 'heuristic', path: 'img[src]', confidence: 0.45 };
  }
  const kv = [];
  for (const dl of document.querySelectorAll('dl')) {
    const pairs = {};
    let curKey = '';
    for (const child of dl.children) {
      const tag = child.tagName && child.tagName.toLowerCase();
      if (tag === 'dt') curKey = txt(child);
      else if (tag === 'dd' && curKey) {
        const val = txt(child);
        if (val && pairs[curKey] === undefined) pairs[curKey] = val;
        curKey = '';
      }
    }
    if (Object.keys(pairs).length) kv.push({ selector: 'dl', pairs });
    if (kv.length >= 20) break;
  }
  for (const tbl of document.querySelectorAll('table')) {
    const pairs = {};
    for (const tr of tbl.querySelectorAll('tr')) {
      const cells = Array.from(tr.children).filter(c => c.tagName && (c.tagName.toLowerCase() === 'th' || c.tagName.toLowerCase() === 'td'));
      if (cells.length === 2) {
        const k = txt(cells[0]);
        const v = txt(cells[1]);
        if (k && v && pairs[k] === undefined) pairs[k] = v;
      }
    }
    if (Object.keys(pairs).length >= 2) kv.push({ selector: 'table', pairs });
    if (kv.length >= 20) break;
  }
  return { metadata, dom, kv };
}`
