// Command movie-info extracts movie metadata from a page using the Kite Go SDK.
package main

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/bizbox-asia/kite/examples/internal/demo"
)

type movie struct {
	Title       string   `json:"title"`
	Year        int      `json:"year,omitempty"`
	Released    string   `json:"released,omitempty"`
	Directors   []string `json:"directors"`
	Genres      []string `json:"genres"`
	Actors      []string `json:"actors,omitempty"`
	DurationISO string   `json:"duration,omitempty"`
	RuntimeMin  int      `json:"runtimeMinutes,omitempty"`
	Rating      float64  `json:"rating,omitempty"`
	Votes       int      `json:"votes,omitempty"`
	Description string   `json:"description,omitempty"`
	URL         string   `json:"url"`
}

type result struct {
	Case       string        `json:"case"`
	Extraction string        `json:"extraction"`
	Page       demo.PageMeta `json:"page"`
	Movie      movie         `json:"movie"`
}

func main() {
	demo.Main("movie-info", run)
}

func run(ctx context.Context, opts demo.Options) error {
	p, cleanup, err := demo.Open(ctx, "movie.html", opts)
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

	info := movie{
		Title:       meta.Title,
		Directors:   []string{},
		Genres:      []string{},
		Description: meta.Description,
		URL:         meta.URL,
	}
	extraction := "fallback"
	if item := demo.FindType(items, "Movie"); item != nil {
		extraction = "json-ld"
		info.Title = demo.Text(item["name"])
		info.Released = demo.Text(item["datePublished"])
		info.Year = yearFromDate(info.Released)
		info.Directors = demo.Names(item["director"])
		info.Genres = demo.Names(item["genre"])
		info.Actors = demo.Names(item["actor"])
		info.DurationISO = demo.Text(item["duration"])
		info.RuntimeMin = demo.DurationMinutes(info.DurationISO)
		if rating, ok := item["aggregateRating"].(map[string]any); ok {
			info.Rating = demo.Number(rating["ratingValue"])
			info.Votes = int(demo.Number(rating["ratingCount"]))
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
	if info.Year == 0 {
		if v, err := demo.DOMText(ctx, p, "[itemprop=datePublished]", ".year", ".release-date"); err == nil {
			info.Year = yearFromDate(v)
		}
	}
	if len(info.Directors) == 0 {
		if v, err := demo.DOMText(ctx, p, "[itemprop=director]", ".director", ".director a"); err == nil && v != "" {
			v = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(v, "Director: "), "Directed by "))
			info.Directors = []string{v}
		}
	}
	if len(info.Genres) == 0 {
		if v, err := p.Eval(ctx, `() => Array.from(document.querySelectorAll('.genres li, .genre, [itemprop=genre]')).map((el) => (el.innerText || el.textContent || '').trim()).filter(Boolean)`); err == nil {
			var genres []string
			if err := v.Unmarshal(&genres); err == nil {
				info.Genres = genres
			}
		}
	}
	if info.Title == "" && len(info.Directors) == 0 && info.Description == "" {
		return errors.New("no movie information found on the page")
	}

	result := result{
		Case:       "movie-info",
		Extraction: extraction,
		Page:       meta,
		Movie:      info,
	}
	return demo.Emit(ctx, p, result, opts.Read)
}

func yearFromDate(s string) int {
	if len(s) < 4 {
		return 0
	}
	year, err := strconv.Atoi(s[:4])
	if err != nil {
		return 0
	}
	return year
}
