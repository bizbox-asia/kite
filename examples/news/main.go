// Command news extracts a list of news articles from a page using the Kite Go SDK.
package main

import (
	"context"
	"errors"

	"github.com/bizbox-asia/kite/examples/internal/demo"
)

type article struct {
	Title     string `json:"title"`
	Summary   string `json:"summary,omitempty"`
	Published string `json:"published,omitempty"`
	Author    string `json:"author,omitempty"`
	Category  string `json:"category,omitempty"`
	URL       string `json:"url,omitempty"`
}

type result struct {
	Case       string        `json:"case"`
	Extraction string        `json:"extraction"`
	Page       demo.PageMeta `json:"page"`
	Count      int           `json:"count"`
	Articles   []article     `json:"articles"`
}

const domArticlesScript = `() => Array.from(document.querySelectorAll('article')).map((a) => {
  const h = a.querySelector('h1, h2, h3');
  const link = (h && h.querySelector('a')) || a.querySelector('a');
  const time = a.querySelector('time');
  const summary = a.querySelector('p');
  const author = a.querySelector('[rel="author"], .author, .byline');
  return {
    title: h ? (h.innerText || h.textContent || '').trim() : '',
    summary: summary ? (summary.innerText || summary.textContent || '').trim() : '',
    published: time ? (time.getAttribute('datetime') || time.innerText || '').trim() : '',
    author: author ? (author.innerText || author.textContent || '').trim() : '',
    category: a.getAttribute('data-category') || '',
    url: link ? link.href : ''
  };
}).filter((x) => x.title)`

func main() {
	demo.Main("news", run)
}

func run(ctx context.Context, opts demo.Options) error {
	p, cleanup, err := demo.Open(ctx, "news.html", opts)
	if err != nil {
		return err
	}
	defer cleanup()

	meta, err := demo.ReadMeta(ctx, p)
	if err != nil {
		return err
	}
	items, err := demo.JSONLD(ctx, p)
	if err != nil {
		return err
	}

	articles := make([]article, 0, 8)
	for _, item := range demo.FindAll(items, "NewsArticle", "ReportageNewsArticle", "Article") {
		a := article{
			Title:     firstNonEmpty(demo.Text(item["headline"]), demo.Text(item["name"])),
			Summary:   demo.Text(item["description"]),
			Published: firstNonEmpty(demo.Text(item["datePublished"]), demo.Text(item["dateModified"])),
			Category:  firstNonEmpty(demo.Text(item["articleSection"]), firstOf(demo.Names(item["genre"]))),
		}
		if authors := demo.Names(item["author"]); len(authors) > 0 {
			a.Author = authors[0]
		}
		rawURL := demo.Text(item["url"])
		if rawURL == "" {
			switch v := item["mainEntityOfPage"].(type) {
			case string:
				rawURL = v
			case map[string]any:
				rawURL = demo.Text(v["@id"])
			}
		}
		a.URL = demo.ResolveHref(meta.URL, rawURL)
		if a.Title != "" {
			articles = append(articles, a)
		}
	}
	extraction := "json-ld"
	if len(articles) == 0 {
		extraction = "dom"
		v, err := p.Eval(ctx, domArticlesScript)
		if err != nil {
			return err
		}
		if err := v.Unmarshal(&articles); err != nil {
			return err
		}
	}

	if len(articles) == 0 {
		return errors.New("no news articles found on the page")
	}
	if len(articles) > opts.Limit {
		articles = articles[:opts.Limit]
	}

	result := result{
		Case:       "news",
		Extraction: extraction,
		Page:       meta,
		Count:      len(articles),
		Articles:   articles,
	}
	return demo.Emit(ctx, p, result, opts.Read)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
