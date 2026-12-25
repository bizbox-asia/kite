// Command book-info extracts book metadata from a page using the Kite Go SDK.
package main

import (
	"context"
	"errors"
	"strings"

	"github.com/bizbox-asia/kite/examples/internal/demo"
)

type book struct {
	Title       string   `json:"title"`
	Authors     []string `json:"authors"`
	ISBN        string   `json:"isbn,omitempty"`
	Publisher   string   `json:"publisher,omitempty"`
	Published   string   `json:"published,omitempty"`
	Pages       int      `json:"pages,omitempty"`
	Language    string   `json:"language,omitempty"`
	Format      string   `json:"format,omitempty"`
	Price       string   `json:"price,omitempty"`
	Currency    string   `json:"currency,omitempty"`
	Rating      float64  `json:"rating,omitempty"`
	Reviews     int      `json:"reviews,omitempty"`
	Description string   `json:"description,omitempty"`
	URL         string   `json:"url"`
}

type result struct {
	Case       string        `json:"case"`
	Extraction string        `json:"extraction"`
	Page       demo.PageMeta `json:"page"`
	Book       book          `json:"book"`
}

func main() {
	demo.Main("book-info", run)
}

func run(ctx context.Context, opts demo.Options) error {
	p, cleanup, err := demo.Open(ctx, "book.html", opts)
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

	info := book{
		Title:       meta.Title,
		Authors:     []string{},
		Description: meta.Description,
		URL:         meta.URL,
	}
	extraction := "fallback"
	if item := demo.FindType(items, "Book"); item != nil {
		extraction = "json-ld"
		info.Title = demo.Text(item["name"])
		info.Authors = demo.Names(item["author"])
		info.ISBN = demo.Text(item["isbn"])
		if publishers := demo.Names(item["publisher"]); len(publishers) > 0 {
			info.Publisher = publishers[0]
		}
		info.Published = demo.Text(item["datePublished"])
		info.Pages = int(demo.Number(item["numberOfPages"]))
		info.Language = demo.Text(item["inLanguage"])
		info.Format = demo.Text(item["bookFormat"])
		info.Price = demo.Text(item["price"])
		info.Currency = demo.Text(item["priceCurrency"])
		if rating, ok := item["aggregateRating"].(map[string]any); ok {
			info.Rating = demo.Number(rating["ratingValue"])
			info.Reviews = int(demo.Number(rating["reviewCount"]))
		}
		info.Description = demo.Text(item["description"])
		if u := demo.ResolveHref(meta.URL, demo.Text(item["url"])); u != "" {
			info.URL = u
		}
	}

	// Fallback / fill missing fields from the visible DOM.
	if info.Title == "" {
		info.Title = meta.Heading
	}
	if info.Title == "" {
		info.Title = meta.Title
	}
	if info.Description == "" {
		info.Description = meta.Description
	}
	if info.Price == "" {
		if v, err := demo.DOMText(ctx, p, "[itemprop=price]", ".price", "[data-price]"); err == nil {
			info.Price = v
		}
	}
	if len(info.Authors) == 0 {
		if v, err := demo.DOMText(ctx, p, "[itemprop=author]", ".author", ".byline"); err == nil && v != "" {
			v = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(v, "by "), "By "))
			info.Authors = []string{v}
		}
	}
	if info.ISBN == "" {
		if v, err := demo.DOMText(ctx, p, "[itemprop=isbn]", ".isbn"); err == nil {
			info.ISBN = v
		}
	}
	if info.Title == "" && len(info.Authors) == 0 && info.Description == "" {
		return errors.New("no book information found on the page")
	}

	result := result{
		Case:       "book-info",
		Extraction: extraction,
		Page:       meta,
		Book:       info,
	}
	return demo.Emit(ctx, p, result, opts.Read)
}
