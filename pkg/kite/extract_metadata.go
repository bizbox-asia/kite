package kite

import (
	"context"
	"encoding/json"
	"strings"
)

// PageMetadata holds standard structured metadata extracted from a web page.
type PageMetadata struct {
	URL         string            `json:"url"`
	BaseURI     string            `json:"baseUri,omitempty"`
	Title       string            `json:"title,omitempty"`
	Lang        string            `json:"lang,omitempty"`
	Description string            `json:"description,omitempty"`
	Author      string            `json:"author,omitempty"`
	Canonical   string            `json:"canonical,omitempty"`
	SiteName    string            `json:"siteName,omitempty"`
	Robots      string            `json:"robots,omitempty"`
	Image       string            `json:"image,omitempty"`
	PublishedAt string            `json:"publishedAt,omitempty"`
	ModifiedAt  string            `json:"modifiedAt,omitempty"`
	Meta        map[string]string `json:"meta,omitempty"`
	OpenGraph   map[string]any    `json:"openGraph,omitempty"`
	Twitter     map[string]string `json:"twitter,omitempty"`
	JSONLD      []JSONLDBlock     `json:"jsonld,omitempty"`
	Microdata   []MicrodataItem   `json:"microdata,omitempty"`
	Links       PageLinks         `json:"links,omitempty"`
}

// JSONLDBlock represents one parsed (or failed) <script type="application/ld+json"> block.
type JSONLDBlock struct {
	Type  []string       `json:"type,omitempty"`
	Data  map[string]any `json:"data,omitempty"`
	Raw   string         `json:"raw,omitempty"`
	Error string         `json:"error,omitempty"`
}

// MicrodataItem represents one itemscope/itemtype/itemprop entity.
type MicrodataItem struct {
	Type       []string       `json:"type,omitempty"`
	ID         string         `json:"id,omitempty"`
	Properties map[string]any `json:"properties"`
}

// PageLink represents a resolved <link> element.
type PageLink struct {
	Rel   string `json:"rel"`
	Href  string `json:"href"`
	Type  string `json:"type,omitempty"`
	Title string `json:"title,omitempty"`
	Lang  string `json:"hreflang,omitempty"`
}

// PageLinks groups canonical, pagination, feed, hreflang, and icon links.
type PageLinks struct {
	Canonical string     `json:"canonical,omitempty"`
	Prev      string     `json:"prev,omitempty"`
	Next      string     `json:"next,omitempty"`
	Feeds     []PageLink `json:"feeds,omitempty"`
	Hreflang  []PageLink `json:"hreflang,omitempty"`
	Icons     []PageLink `json:"icons,omitempty"`
}

type rawMetadataPayload struct {
	URL         string            `json:"url"`
	BaseURI     string            `json:"baseUri"`
	Title       string            `json:"title"`
	Lang        string            `json:"lang"`
	Description string            `json:"description"`
	Author      string            `json:"author"`
	Canonical   string            `json:"canonical"`
	SiteName    string            `json:"siteName"`
	Robots      string            `json:"robots"`
	Image       string            `json:"image"`
	PublishedAt string            `json:"publishedAt"`
	ModifiedAt  string            `json:"modifiedAt"`
	Meta        map[string]string `json:"meta"`
	OpenGraph   map[string]any    `json:"openGraph"`
	Twitter     map[string]string `json:"twitter"`
	JSONLDRaw   []string          `json:"jsonldRaw"`
	Microdata   []MicrodataItem   `json:"microdata"`
	Links       PageLinks         `json:"links"`
}

// Metadata extracts standard metadata (JSON-LD, OpenGraph, Twitter, Microdata, links) from the page.
func (p *Page) Metadata(ctx context.Context) (PageMetadata, error) {
	return p.metadataInFrame(ctx, "")
}

func (p *Page) metadataInFrame(ctx context.Context, frame string) (PageMetadata, error) {
	if p.closed.Load() {
		return PageMetadata{}, ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()

	v, err := p.evalReadOnlyInFrame(ctx, frame, metadataScript, nil)
	if err != nil {
		return PageMetadata{}, err
	}
	var raw rawMetadataPayload
	if err := v.Unmarshal(&raw); err != nil {
		return PageMetadata{}, err
	}
	return buildPageMetadata(raw), nil
}

func buildPageMetadata(raw rawMetadataPayload) PageMetadata {
	base := raw.BaseURI
	if base == "" {
		base = raw.URL
	}
	meta := PageMetadata{
		URL:         raw.URL,
		BaseURI:     raw.BaseURI,
		Title:       cleanExtractText(raw.Title, false),
		Lang:        strings.TrimSpace(raw.Lang),
		Description: cleanExtractText(raw.Description, false),
		Author:      cleanExtractText(raw.Author, false),
		Canonical:   ResolveExtractURL(raw.Canonical, base),
		SiteName:    cleanExtractText(raw.SiteName, false),
		Robots:      strings.TrimSpace(raw.Robots),
		Image:       ResolveExtractURL(raw.Image, base),
		PublishedAt: strings.TrimSpace(raw.PublishedAt),
		ModifiedAt:  strings.TrimSpace(raw.ModifiedAt),
		Meta:        raw.Meta,
		OpenGraph:   raw.OpenGraph,
		Twitter:     raw.Twitter,
		Microdata:   raw.Microdata,
		Links:       raw.Links,
	}
	if meta.Links.Canonical != "" {
		meta.Links.Canonical = ResolveExtractURL(meta.Links.Canonical, base)
	}
	if meta.Canonical == "" {
		meta.Canonical = meta.Links.Canonical
	}
	if meta.Links.Prev != "" {
		meta.Links.Prev = ResolveExtractURL(meta.Links.Prev, base)
	}
	if meta.Links.Next != "" {
		meta.Links.Next = ResolveExtractURL(meta.Links.Next, base)
	}
	for i := range meta.Links.Feeds {
		meta.Links.Feeds[i].Href = ResolveExtractURL(meta.Links.Feeds[i].Href, base)
	}
	for i := range meta.Links.Hreflang {
		meta.Links.Hreflang[i].Href = ResolveExtractURL(meta.Links.Hreflang[i].Href, base)
	}
	for i := range meta.Links.Icons {
		meta.Links.Icons[i].Href = ResolveExtractURL(meta.Links.Icons[i].Href, base)
	}
	if meta.OpenGraph != nil {
		if img, ok := meta.OpenGraph["og:image"]; ok {
			switch tv := img.(type) {
			case string:
				meta.OpenGraph["og:image"] = ResolveExtractURL(tv, base)
			case []any:
				for i, el := range tv {
					if s, ok := el.(string); ok {
						tv[i] = ResolveExtractURL(s, base)
					}
				}
			}
		}
	}
	if meta.Twitter != nil && meta.Twitter["twitter:image"] != "" {
		meta.Twitter["twitter:image"] = ResolveExtractURL(meta.Twitter["twitter:image"], base)
	}

	for _, txt := range raw.JSONLDRaw {
		cleaned := strings.TrimSpace(txt)
		cleaned = strings.TrimPrefix(cleaned, "<!--")
		cleaned = strings.TrimSuffix(cleaned, "-->")
		cleaned = strings.TrimPrefix(cleaned, "<![CDATA[")
		cleaned = strings.TrimSuffix(cleaned, "]]>")
		cleaned = strings.TrimSpace(cleaned)
		if cleaned == "" {
			continue
		}
		if len(cleaned) > 512*1024 {
			cleaned = cleaned[:512*1024]
		}
		var parsed any
		if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
			meta.JSONLD = append(meta.JSONLD, JSONLDBlock{
				Raw:   cleaned,
				Error: err.Error(),
			})
			continue
		}
		appendJSONLDNodes(&meta.JSONLD, parsed)
	}
	return meta
}

func appendJSONLDNodes(out *[]JSONLDBlock, v any) {
	switch tv := v.(type) {
	case []any:
		for _, item := range tv {
			appendJSONLDNodes(out, item)
		}
	case map[string]any:
		if g, ok := tv["@graph"].([]any); ok {
			for _, item := range g {
				appendJSONLDNodes(out, item)
			}
			return
		}
		*out = append(*out, JSONLDBlock{
			Type: extractJSONLDTypes(tv["@type"]),
			Data: tv,
		})
	}
}

func extractJSONLDTypes(v any) []string {
	switch tv := v.(type) {
	case string:
		if tv != "" {
			return []string{tv}
		}
	case []any:
		var out []string
		for _, el := range tv {
			if s, ok := el.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func (m PageMetadata) schemaTypes() []string {
	seen := map[string]bool{}
	var out []string
	for _, b := range m.JSONLD {
		for _, t := range b.Type {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

const metadataScript = `() => {
  const doc = document;
  const meta = {};
  const openGraph = {};
  const twitter = {};
  for (const el of doc.querySelectorAll('meta[name], meta[property]')) {
    const content = el.getAttribute('content');
    if (content === null) continue;
    const prop = (el.getAttribute('property') || '').trim();
    const name = (el.getAttribute('name') || '').trim();
    if (prop.startsWith('og:')) {
      if (openGraph[prop] === undefined) openGraph[prop] = content;
      else if (Array.isArray(openGraph[prop])) openGraph[prop].push(content);
      else openGraph[prop] = [openGraph[prop], content];
    } else if (name.startsWith('twitter:') || prop.startsWith('twitter:')) {
      const k = name || prop;
      if (!twitter[k]) twitter[k] = content;
    } else if (name || prop) {
      const k = (name || prop).toLowerCase();
      if (!meta[k]) meta[k] = content;
    }
  }

  const links = { feeds: [], hreflang: [], icons: [] };
  for (const el of doc.querySelectorAll('link[rel][href]')) {
    const rel = (el.getAttribute('rel') || '').toLowerCase().trim();
    const href = el.getAttribute('href') || '';
    const type = (el.getAttribute('type') || '').toLowerCase();
    const title = el.getAttribute('title') || '';
    const hreflang = el.getAttribute('hreflang') || '';
    if (rel === 'canonical' && !links.canonical) links.canonical = href;
    if (rel === 'prev' && !links.prev) links.prev = href;
    if (rel === 'next' && !links.next) links.next = href;
    if (rel.includes('alternate') && (type.includes('rss') || type.includes('atom') || type.includes('json'))) {
      links.feeds.push({ rel, href, type, title });
    } else if (rel.includes('alternate') && hreflang) {
      links.hreflang.push({ rel, href, hreflang });
    }
    if (rel.includes('icon')) {
      links.icons.push({ rel, href, type });
    }
  }

  const jsonldRaw = [];
  for (const s of doc.querySelectorAll('script[type="application/ld+json"]')) {
    jsonldRaw.push(s.textContent || '');
  }

  const readMicroVal = (el) => {
    const tag = el.tagName.toLowerCase();
    if (tag === 'meta') return el.getAttribute('content') || '';
    if (tag === 'a' || tag === 'area' || tag === 'link') return el.getAttribute('href') || '';
    if (tag === 'img' || tag === 'audio' || tag === 'video' || tag === 'source') return el.getAttribute('src') || '';
    if (tag === 'time') return el.getAttribute('datetime') || (el.textContent || '').trim();
    if (tag === 'data') return el.getAttribute('value') || (el.textContent || '').trim();
    return (el.innerText !== undefined ? el.innerText : el.textContent || '').replace(/\s+/g, ' ').trim();
  };
  const parseMicroItem = (root, depth) => {
    if (depth > 4) return null;
    const rawType = (root.getAttribute('itemtype') || '').trim();
    const item = {
      type: rawType ? rawType.split(/\s+/) : [],
      id: root.getAttribute('itemid') || '',
      properties: {}
    };
    const props = Array.from(root.querySelectorAll('[itemprop]')).filter(p => p.closest('[itemscope]') === root);
    for (const p of props) {
      const names = (p.getAttribute('itemprop') || '').trim().split(/\s+/).filter(Boolean);
      const val = p.hasAttribute('itemscope') ? parseMicroItem(p, depth + 1) : readMicroVal(p);
      for (const n of names) {
        if (item.properties[n] === undefined) item.properties[n] = val;
        else if (Array.isArray(item.properties[n])) item.properties[n].push(val);
        else item.properties[n] = [item.properties[n], val];
      }
    }
    return item;
  };
  const microdata = [];
  for (const el of doc.querySelectorAll('[itemscope]:not([itemprop])')) {
    const it = parseMicroItem(el, 0);
    if (it) microdata.push(it);
  }

  const firstOG = (k) => Array.isArray(openGraph[k]) ? openGraph[k][0] : (openGraph[k] || '');
  return {
    url: location.href,
    baseUri: doc.baseURI || location.href,
    title: doc.title || firstOG('og:title') || '',
    lang: (doc.documentElement && doc.documentElement.lang) || '',
    description: meta['description'] || firstOG('og:description') || twitter['twitter:description'] || '',
    author: meta['author'] || meta['article:author'] || '',
    canonical: links.canonical || firstOG('og:url') || '',
    siteName: firstOG('og:site_name') || meta['application-name'] || '',
    robots: meta['robots'] || '',
    image: firstOG('og:image') || twitter['twitter:image'] || '',
    publishedAt: meta['article:published_time'] || meta['date'] || '',
    modifiedAt: meta['article:modified_time'] || '',
    meta,
    openGraph,
    twitter,
    jsonldRaw,
    microdata,
    links
  };
}`
