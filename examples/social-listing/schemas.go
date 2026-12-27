package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

//go:embed schemas/*.json
var schemaTemplatesFS embed.FS

// SocialListing is the unified, typed social post/video record across
// TikTok, YouTube, Threads, and Facebook. Dynamic platform-specific fields
// (e.g. engagement counters, hashtags, embeds) are preserved in Extra.
type SocialListing struct {
	Platform    string         `json:"platform"`
	Title       string         `json:"title,omitempty" kite:"auto:title,schema:headline|name"`
	Body        string         `json:"body,omitempty" kite:"auto:description,schema:articleBody|text|description"`
	Author      string         `json:"author,omitempty" kite:"auto:author,schema:creator.name|author.name|author"`
	AuthorURL   string         `json:"authorUrl,omitempty" kite:"schema:creator.url|author.url,resolveUrl"`
	PublishedAt string         `json:"publishedAt,omitempty" kite:"auto:published_at,schema:uploadDate|datePublished,type:date"`
	Duration    string         `json:"duration,omitempty" kite:"schema:duration"`
	URL         string         `json:"url,omitempty" kite:"auto:url,schema:url,resolveUrl"`
	EmbedURL    string         `json:"embedUrl,omitempty" kite:"schema:embedUrl|contentUrl,resolveUrl"`
	Thumbnail   string         `json:"thumbnail,omitempty" kite:"auto:image,schema:thumbnailUrl|image,resolveUrl"`
	Views       int            `json:"views,omitempty" kite:"type:int"`
	Likes       int            `json:"likes,omitempty" kite:"type:int"`
	Comments    int            `json:"comments,omitempty" kite:"type:int"`
	Shares      int            `json:"shares,omitempty" kite:"type:int"`
	Extra       map[string]any `json:"extra,omitempty" kite:"extra"`
}

// SchemaTemplateJSON returns the embedded MCP extract template JSON for platform.
func SchemaTemplateJSON(platform string) ([]byte, error) {
	p := strings.ToLower(strings.TrimSpace(platform))
	switch p {
	case "xiaohongshu", "xhs":
		p = "red"
	case "twitter":
		p = "x"
	case "ig":
		p = "instagram"
	case "doudu":
		p = "douyu"
	case "tieba":
		p = "baidu"
	}
	switch p {
	case "tiktok", "youtube", "threads", "facebook", "red", "douyin", "x", "instagram", "douyu", "baidu":
		return schemaTemplatesFS.ReadFile("schemas/" + p + ".json")
	default:
		return nil, fmt.Errorf("unsupported social platform %q (want tiktok, youtube, threads, facebook, red, douyin, x, instagram, douyu, or baidu)", platform)
	}
}

// PlatformSchemaMap returns the dynamic runtime schema_map for platform.
func PlatformSchemaMap(platform string) (map[string]any, error) {
	raw, err := SchemaTemplateJSON(platform)
	if err != nil {
		return nil, err
	}
	var tpl struct {
		SchemaMap map[string]any `json:"schema_map"`
	}
	if err := json.Unmarshal(raw, &tpl); err != nil {
		return nil, err
	}
	return tpl.SchemaMap, nil
}

// PlatformFeedOptions returns a multi-item ExtractOptions configuration using
// dynamic shape output for feed/search listing pages.
func PlatformFeedOptions(platform string, limit int) kite.ExtractOptions {
	if limit <= 0 {
		limit = 20
	}
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "youtube":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "ytd-video-renderer, ytd-rich-item-renderer, ytd-rich-grid-media, article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":     {Selectors: []string{"#video-title", "h3", "a[title]"}},
				"url":       {Selectors: []string{"a#video-title", "a#thumbnail", "a[href]"}, Attr: "href", Type: "url", ResolveURL: true},
				"author":    {Selectors: []string{"#channel-name a", "ytd-channel-name a", "[rel=author]"}},
				"views":     {Selectors: []string{"#metadata-line span:first-child", ".views"}},
				"published": {Selectors: []string{"#metadata-line span:nth-child(2)", "time"}},
				"thumbnail": {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "tiktok", "douyin":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "[data-e2e='explore-item'], [data-e2e='search_top-item'], [data-e2e='user-post-item'], [data-e2e='scroll-list'] li, article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":     {Selectors: []string{"[data-e2e='search-card-desc']", "[data-e2e='video-desc']", "img[alt]"}, Attr: "alt"},
				"url":       {Selector: "a[href]", Attr: "href", Type: "url", ResolveURL: true},
				"author":    {Selectors: []string{"[data-e2e='search-card-user-unique-id']", "[data-e2e='video-author-uniqueid']", "a[href*='/@']", "a[href*='/user/']"}},
				"views":     {Selectors: []string{"[data-e2e='video-views']", "strong"}},
				"thumbnail": {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "red", "xiaohongshu", "xhs":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "section.note-item, .feeds-container .note-item, article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":     {Selectors: []string{".title span", "a.title", ".note-content"}},
				"url":       {Selectors: []string{"a.cover", "a[href*='/explore/']", "a[href]"}, Attr: "href", Type: "url", ResolveURL: true},
				"author":    {Selectors: []string{".author .name", ".author-wrapper .name"}},
				"likes":     {Selectors: []string{".like-wrapper .count", ".count"}},
				"thumbnail": {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "x", "twitter":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "article[data-testid='tweet'], article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"author":    {Selectors: []string{"[data-testid='User-Name'] a", "[rel=author]"}},
				"body":      {Selectors: []string{"[data-testid='tweetText']", "div[lang]", "p"}},
				"url":       {Selectors: []string{"a[href*='/status/']", "a[href]"}, Attr: "href", Type: "url", ResolveURL: true},
				"published": {Selector: "time[datetime]", Attr: "datetime"},
				"thumbnail": {Selector: "[data-testid='tweetPhoto'] img, img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "instagram", "ig":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "article, main a[href*='/p/'], main a[href*='/reel/']",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":     {Selectors: []string{"h1", "img[alt]"}, Attr: "alt"},
				"url":       {Selectors: []string{"a[href*='/p/']", "a[href*='/reel/']", "a[href]"}, Attr: "href", Type: "url", ResolveURL: true},
				"author":    {Selectors: []string{"header a", "[rel=author]"}},
				"published": {Selector: "time[datetime]", Attr: "datetime"},
				"thumbnail": {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "douyu", "doudu":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "li.layout-Cover-item, a[href*='/']",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":     {Selectors: []string{".DyListCover-intro", "h3", "a[title]"}},
				"url":       {Selectors: []string{"a.DyListCover-wrap", "a[href]"}, Attr: "href", Type: "url", ResolveURL: true},
				"author":    {Selectors: []string{".DyListCover-userName", ".DyListCover-user"}},
				"views":     {Selectors: []string{".DyListCover-hot", ".hot"}},
				"thumbnail": {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "baidu", "tieba":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "li.j_thread_list, div.threadlist_lz, article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":     {Selectors: []string{"a.j_th_tit", "h2", "h3", "a[title]"}},
				"url":       {Selectors: []string{"a.j_th_tit", "a[href*='/p/']", "a[href]"}, Attr: "href", Type: "url", ResolveURL: true},
				"author":    {Selectors: []string{".tb_icon_author", "[data-field]", ".author"}},
				"replies":   {Selectors: []string{".threadlist_rep_num", ".reply-count"}},
				"thumbnail": {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	default: // threads, facebook
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "[role='article'], article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"author":    {Selectors: []string{"h2 a", "h3 a", "a[role='link'] strong", "[rel=author]"}},
				"body":      {Selectors: []string{"[data-ad-preview='message']", "div[dir='auto']", "p"}},
				"url":       {Selectors: []string{"a[href*='/post/']", "a[href*='/posts/']", "a[href]"}, Attr: "href", Type: "url", ResolveURL: true},
				"published": {Selectors: []string{"time[datetime]", "abbr[data-utime]"}},
				"thumbnail": {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	}
}

// ExtractSocialFromMetadata normalizes JSON-LD (@graph/@id), OpenGraph, and
// Meta tags into a typed SocialListing struct with Extra fallback fields.
func ExtractSocialFromMetadata(platform string, meta kite.PageMetadata) (SocialListing, error) {
	pNorm := strings.ToLower(strings.TrimSpace(platform))
	base := meta.BaseURI
	if base == "" {
		base = meta.URL
	}

	g := kite.BuildSchemaGraph(meta)
	merged := make(map[string]any)
	for _, n := range g.Nodes {
		expanded := g.ResolveNode(n)
		for k, v := range expanded {
			if _, exists := merged[k]; !exists {
				merged[k] = v
			}
		}
	}

	// OpenGraph + Meta cascade fill for missing keys.
	ogString := func(key string) string {
		if meta.OpenGraph == nil {
			return ""
		}
		v, _ := meta.OpenGraph[key].(string)
		return strings.TrimSpace(v)
	}
	if _, hasHeadline := merged["headline"]; !hasHeadline {
		if _, hasName := merged["name"]; !hasName {
			if t := ogString("og:title"); t != "" {
				merged["headline"] = t
			} else if meta.Title != "" {
				merged["headline"] = meta.Title
			}
		}
	}
	if _, ok := merged["description"]; !ok {
		if d := ogString("og:description"); d != "" {
			merged["description"] = d
		} else if meta.Description != "" {
			merged["description"] = meta.Description
		}
	}
	if _, ok := merged["url"]; !ok {
		if u := ogString("og:url"); u != "" {
			merged["url"] = u
		} else if meta.Canonical != "" {
			merged["url"] = meta.Canonical
		} else if meta.URL != "" {
			merged["url"] = meta.URL
		}
	}
	if _, ok := merged["image"]; !ok {
		if img := ogString("og:image"); img != "" {
			merged["image"] = img
		} else if meta.Image != "" {
			merged["image"] = meta.Image
		}
	}
	if _, ok := merged["author"]; !ok && meta.Author != "" {
		merged["author"] = meta.Author
	}
	if _, ok := merged["datePublished"]; !ok && meta.PublishedAt != "" {
		merged["datePublished"] = meta.PublishedAt
	}

	// Extract interactionStatistic counters if present in JSON-LD.
	if stats, ok := merged["interactionStatistic"].([]any); ok {
		for _, raw := range stats {
			sm, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			it, _ := sm["interactionType"].(string)
			itl := strings.ToLower(it)
			cnt := sm["userInteractionCount"]
			switch {
			case strings.Contains(itl, "watch") || strings.Contains(itl, "view"):
				merged["views"] = cnt
			case strings.Contains(itl, "like"):
				merged["likes"] = cnt
			case strings.Contains(itl, "comment"):
				merged["comments"] = cnt
			case strings.Contains(itl, "share"):
				merged["shares"] = cnt
			}
		}
	}

	post, err := kite.BindMap[SocialListing](merged, base)
	if err != nil {
		return SocialListing{}, err
	}
	post.Platform = pNorm
	if post.Title == "" {
		post.Title = post.Body
	}
	return post, nil
}

// ExtractSocialPost reads page metadata in one roundtrip and returns SocialListing.
func ExtractSocialPost(ctx context.Context, p *kite.Page, platform string) (SocialListing, error) {
	meta, err := p.Metadata(ctx)
	if err != nil {
		return SocialListing{}, err
	}
	return ExtractSocialFromMetadata(platform, meta)
}
