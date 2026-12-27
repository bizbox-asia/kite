package main

import (
	"context"
	_ "embed"
	"net/url"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

//go:embed schemas/trending.json
var trendingTemplateJSON []byte

// GitHubRepo represents normalized metadata and stats for a GitHub repository.
type GitHubRepo struct {
	FullName    string         `json:"fullName,omitempty"`
	Description string         `json:"description,omitempty" kite:"auto:description,schema:description"`
	Language    string         `json:"language,omitempty"`
	Stars       int            `json:"stars,omitempty" kite:"type:int"`
	Forks       int            `json:"forks,omitempty" kite:"type:int"`
	URL         string         `json:"url,omitempty" kite:"auto:url,schema:url,resolveUrl"`
	Image       string         `json:"image,omitempty" kite:"auto:image,schema:image,resolveUrl"`
	Extra       map[string]any `json:"extra,omitempty" kite:"extra"`
}

// TrendingTemplateJSON returns the embedded MCP extract template for github.com/trending.
func TrendingTemplateJSON() ([]byte, error) {
	return trendingTemplateJSON, nil
}

// TrendingExtractOptions returns ExtractOptions for GitHub Trending (article.Box-row).
func TrendingExtractOptions(limit int) kite.ExtractOptions {
	if limit <= 0 {
		limit = 25
	}
	return kite.ExtractOptions{
		Mode:     "schema",
		Result:   "shape",
		Selector: "article.Box-row",
		Limit:    limit,
		Fields: map[string]kite.ExtractField{
			"repo":        {Selector: "h2 a", Attr: "href", Transforms: []string{"strip_prefix:/"}},
			"url":         {Selector: "h2 a", Attr: "href", Type: "url", ResolveURL: true},
			"description": {Selector: "p"},
			"language":    {Selector: "[itemprop='programmingLanguage']"},
			"stars":       {Selector: "a[href$='/stargazers']", Type: "int"},
			"forks":       {Selector: "a[href$='/forks']", Type: "int"},
			"stars_today": {Selectors: []string{"span.d-inline-block.float-sm-right", "span.float-sm-right"}},
		},
	}
}

// ExtractRepoFromMetadata normalizes OpenGraph / Meta / URL into GitHubRepo.
func ExtractRepoFromMetadata(meta kite.PageMetadata) (GitHubRepo, error) {
	base := meta.BaseURI
	if base == "" {
		base = meta.URL
	}
	src := map[string]any{}
	if meta.OpenGraph != nil {
		if d, ok := meta.OpenGraph["og:description"].(string); ok && d != "" {
			src["description"] = d
		}
		if u, ok := meta.OpenGraph["og:url"].(string); ok && u != "" {
			src["url"] = u
		}
		if img, ok := meta.OpenGraph["og:image"].(string); ok && img != "" {
			src["image"] = img
		}
	}
	if _, ok := src["description"]; !ok && meta.Description != "" {
		src["description"] = meta.Description
	}
	if _, ok := src["url"]; !ok && meta.URL != "" {
		src["url"] = meta.URL
	}
	repo, err := kite.BindMap[GitHubRepo](src, base)
	if err != nil {
		return GitHubRepo{}, err
	}
	if u, err := url.Parse(repo.URL); err == nil {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 {
			repo.FullName = parts[0] + "/" + parts[1]
		}
	}
	return repo, nil
}

// ExtractRepo reads repository metadata and enriches stars/forks/language from the page DOM.
func ExtractRepo(ctx context.Context, p *kite.Page) (GitHubRepo, error) {
	meta, err := p.Metadata(ctx)
	if err != nil {
		return GitHubRepo{}, err
	}
	repo, err := ExtractRepoFromMetadata(meta)
	if err != nil {
		return GitHubRepo{}, err
	}
	ex, exErr := p.Extract(ctx, kite.ExtractOptions{
		Mode:     "schema",
		Selector: "#repository-container-header, main, body",
		Limit:    1,
		Fields: map[string]kite.ExtractField{
			"stars":    {Selectors: []string{"#repo-stars-counter-star", "a[href$='/stargazers'] strong"}, Attr: "title", Type: "int"},
			"forks":    {Selectors: []string{"#repo-network-counter", "a[href$='/forks'] strong"}, Attr: "title", Type: "int"},
			"language": {Selectors: []string{"[itemprop='programmingLanguage']", ".BorderGrid-cell a[href*='search?l='] span"}},
		},
	})
	if exErr == nil && len(ex.Items) > 0 {
		if domRepo, bErr := kite.BindMap[GitHubRepo](ex.Items[0], meta.URL); bErr == nil {
			if domRepo.Stars > 0 {
				repo.Stars = domRepo.Stars
			}
			if domRepo.Forks > 0 {
				repo.Forks = domRepo.Forks
			}
			if domRepo.Language != "" {
				repo.Language = domRepo.Language
			}
		}
	}
	return repo, nil
}
