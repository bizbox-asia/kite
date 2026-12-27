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

// ProductListing is the unified, typed e-commerce product record across Amazon,
// TikTok Shop, Shopee, and general marketplaces. Marketplace-specific dynamic
// attributes (e.g. flash_sale, shop_location, vouchers) are kept in Extra.
type ProductListing struct {
	Platform     string           `json:"platform"`
	Name         string           `json:"name,omitempty" kite:"auto:title,schema:name|headline"`
	Description  string           `json:"description,omitempty" kite:"auto:description,schema:description"`
	Brand        string           `json:"brand,omitempty" kite:"auto:brand,schema:brand.name|brand"`
	SKU          string           `json:"sku,omitempty" kite:"auto:sku,schema:sku|mpn"`
	GTIN         string           `json:"gtin,omitempty" kite:"schema:gtin13|gtin12|gtin8|gtin"`
	Price        *kite.MoneyValue `json:"price,omitempty" kite:"auto:price,schema:offers.lowPrice|offers.price|price,type:money"`
	Currency     string           `json:"currency,omitempty" kite:"auto:currency,schema:offers.priceCurrency|priceCurrency"`
	Availability string           `json:"availability,omitempty" kite:"auto:availability,schema:offers.availability|availability"`
	Seller       string           `json:"seller,omitempty" kite:"schema:offers.seller.name|seller.name|seller"`
	Rating       float64          `json:"rating,omitempty" kite:"auto:rating,schema:aggregateRating.ratingValue,type:number"`
	ReviewCount  int              `json:"reviewCount,omitempty" kite:"auto:review_count,schema:aggregateRating.reviewCount|aggregateRating.ratingCount,type:int"`
	SoldCount    int              `json:"soldCount,omitempty" kite:"schema:sold_count,type:int"`
	URL          string           `json:"url,omitempty" kite:"auto:url,schema:url,resolveUrl"`
	Image        string           `json:"image,omitempty" kite:"auto:image,schema:image,resolveUrl"`
	Extra        map[string]any   `json:"extra,omitempty" kite:"extra"`
}

// SchemaTemplateJSON returns the embedded MCP extract template JSON for platform.
func SchemaTemplateJSON(platform string) ([]byte, error) {
	p := strings.ToLower(strings.TrimSpace(platform))
	switch p {
	case "amazon", "tiktok_shop", "shopee", "marketplace", "lazada", "taobao", "1688", "rakuten":
		return schemaTemplatesFS.ReadFile("schemas/" + p + ".json")
	default:
		return nil, fmt.Errorf("unsupported ecommerce platform %q (want amazon, tiktok_shop, shopee, marketplace, lazada, taobao, 1688, or rakuten)", platform)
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

// PlatformSearchOptions returns a multi-item ExtractOptions configuration using
// dynamic shape output for marketplace search/category listing pages.
func PlatformSearchOptions(platform string, limit int) kite.ExtractOptions {
	if limit <= 0 {
		limit = 20
	}
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "amazon":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "[data-component-type='s-search-result'][data-asin]:not([data-asin='']), .s-result-item[data-asin]:not([data-asin=''])",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"asin":    {Attr: "data-asin"},
				"title":   {Selectors: []string{"h2 a span", "h2 span", "h2"}},
				"price":   {Selectors: []string{".a-price .a-offscreen", ".a-price-whole"}, Type: "money"},
				"rating":  {Selector: ".a-icon-alt", Regex: `([0-9]+(?:\.[0-9]+)?)`, Type: "number"},
				"reviews": {Selectors: []string{"[aria-label*='ratings']", "span.s-underline-text"}, Type: "int"},
				"url":     {Selectors: []string{"h2 a", "a.a-link-normal[href]"}, Attr: "href", Type: "url", ResolveURL: true},
				"image":   {Selector: "img.s-image, img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "tiktok_shop":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "[data-e2e='product-card'], [data-testid='product-card'], article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":  {Selectors: []string{"[data-e2e='product-title']", "h3", "a[title]"}},
				"price":  {Selectors: []string{"[data-e2e='product-price']", ".price"}, Type: "money"},
				"sold":   {Selectors: []string{"[data-e2e='product-sold']", ".sold"}},
				"rating": {Selectors: []string{"[data-e2e='product-rating']", ".rating"}, Type: "number"},
				"url":    {Selector: "a[href]", Attr: "href", Type: "url", ResolveURL: true},
				"image":  {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "shopee":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: ".shopee-search-item-result__item, [data-sqe='item'], article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":    {Selectors: []string{"[data-sqe='name']", "h3", ".line-clamp-2"}},
				"price":    {Selectors: []string{".price", "[data-sqe='price']"}, Type: "money"},
				"sold":     {Selectors: []string{".sold", "[data-sqe='sold']"}},
				"location": {Selectors: []string{".location", "[data-sqe='location']"}},
				"url":      {Selector: "a[href]", Attr: "href", Type: "url", ResolveURL: true},
				"image":    {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "lazada":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "[data-qa-locator='product-item'], .Bm3ON, article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":    {Selectors: []string{".RfADt a", "a[title]", "h3"}},
				"price":    {Selectors: []string{".ooOxS", ".price"}, Type: "money"},
				"sold":     {Selectors: []string{"._1cEkb span", ".sold"}},
				"location": {Selectors: []string{".oa6ri", ".location"}},
				"url":      {Selector: "a[href]", Attr: "href", Type: "url", ResolveURL: true},
				"image":    {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "taobao":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "[class*='Card--doubleCardWrapper'], .item.J_MouserOnverReq, article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title": {Selectors: []string{"[class*='Title--title']", ".title a", "h3"}},
				"price": {Selectors: []string{"[class*='Price--priceInt']", ".price strong", ".price"}, Type: "money"},
				"sold":  {Selectors: []string{"[class*='Price--realSales']", ".deal-cnt"}},
				"shop":  {Selectors: []string{"[class*='ShopInfo--shopName']", ".shop a"}},
				"url":   {Selector: "a[href]", Attr: "href", Type: "url", ResolveURL: true},
				"image": {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "1688":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: ".offer-list-row .sm-offer-item, [data-offer-id], article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":     {Selectors: []string{".title", ".offer-title", "h3"}},
				"price":     {Selectors: []string{".price", ".sm-offer-priceNum"}, Type: "money"},
				"min_order": {Selectors: []string{".moq", ".sale-qty"}},
				"supplier":  {Selectors: []string{".company-name", ".supplier"}},
				"url":       {Selector: "a[href]", Attr: "href", Type: "url", ResolveURL: true},
				"image":     {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	case "rakuten":
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: ".searchresultitem, [data-track-item], article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title":   {Selectors: []string{".title a", "h2 a", "h3"}},
				"price":   {Selectors: []string{".important", ".price--OX_YW", ".price"}, Type: "money"},
				"shop":    {Selectors: []string{".merchant a", ".shop"}},
				"reviews": {Selectors: []string{".score", ".review"}, Type: "number"},
				"url":     {Selector: "a[href]", Attr: "href", Type: "url", ResolveURL: true},
				"image":   {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	default: // marketplace generic
		return kite.ExtractOptions{
			Mode:     "schema",
			Result:   "shape",
			Selector: "[data-qa-locator='product-item'], .product-item, [itemtype*='Product'], article",
			Limit:    limit,
			Fields: map[string]kite.ExtractField{
				"title": {Selectors: []string{"[itemprop='name']", "h2", "h3", ".title"}},
				"price": {Selectors: []string{"[itemprop='price']", ".price"}, Type: "money"},
				"url":   {Selector: "a[href]", Attr: "href", Type: "url", ResolveURL: true},
				"image": {Selector: "img", TextMode: "src_lazy", ResolveURL: true},
			},
		}
	}
}

// ExtractProductFromMetadata normalizes JSON-LD (@graph/@id), OpenGraph, and
// Meta tags into a typed ProductListing struct with Extra fallback fields.
func ExtractProductFromMetadata(platform string, meta kite.PageMetadata) (ProductListing, error) {
	pNorm := strings.ToLower(strings.TrimSpace(platform))
	base := meta.BaseURI
	if base == "" {
		base = meta.URL
	}

	g := kite.BuildSchemaGraph(meta)
	merged := make(map[string]any)
	for _, n := range g.Nodes {
		if len(n.Types) > 0 && !strings.EqualFold(n.Types[0], "Product") {
			continue
		}
		expanded := g.ResolveNode(n)
		for k, v := range expanded {
			if _, exists := merged[k]; !exists {
				merged[k] = v
			}
		}
	}

	ogString := func(key string) string {
		if meta.OpenGraph != nil {
			if v, ok := meta.OpenGraph[key].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		if meta.Meta != nil {
			if v := strings.TrimSpace(meta.Meta[key]); v != "" {
				return v
			}
		}
		return ""
	}
	if _, hasName := merged["name"]; !hasName {
		if _, hasHeadline := merged["headline"]; !hasHeadline {
			if t := ogString("og:title"); t != "" {
				merged["name"] = t
			} else if meta.Title != "" {
				merged["name"] = meta.Title
			}
		}
	}
	if _, ok := merged["brand"]; !ok {
		if b := ogString("og:brand"); b != "" {
			merged["brand"] = b
		}
	}
	if _, ok := merged["offers"]; !ok {
		if amt := ogString("product:price:amount"); amt != "" {
			curr := ogString("product:price:currency")
			merged["offers"] = map[string]any{
				"price":         amt,
				"priceCurrency": curr,
			}
			if curr != "" {
				merged["currency"] = curr
			}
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

	prod, err := kite.BindMap[ProductListing](merged, base)
	if err != nil {
		return ProductListing{}, err
	}
	// If AggregateOffer / Offer had both lowPrice/price and priceCurrency, attach currency to MoneyValue when missing.
	if prod.Price != nil && prod.Price.Currency == "" && prod.Currency != "" {
		prod.Price.Currency = prod.Currency
	}
	prod.Platform = pNorm
	return prod, nil
}

// ExtractProduct reads page metadata in one roundtrip and falls back to
// platform DOM selectors when JSON-LD/OpenGraph lacks price or brand (e.g. Amazon).
func ExtractProduct(ctx context.Context, p *kite.Page, platform string) (ProductListing, error) {
	meta, err := p.Metadata(ctx)
	if err != nil {
		return ProductListing{}, err
	}
	prod, err := ExtractProductFromMetadata(platform, meta)
	if err != nil {
		return ProductListing{}, err
	}
	if prod.Price != nil && prod.Brand != "" {
		return prod, nil
	}
	if strings.EqualFold(strings.TrimSpace(platform), "amazon") {
		ex, exErr := p.Extract(ctx, kite.ExtractOptions{
			Mode:     "schema",
			Selector: "#dp, #ppd, body",
			Limit:    1,
			Fields: map[string]kite.ExtractField{
				"name":         {Selectors: []string{"#productTitle", "h1#title"}},
				"brand":        {Selectors: []string{"#bylineInfo", "a#brand"}},
				"price":        {Selectors: []string{".a-price .a-offscreen", "#corePrice_feature_div .a-offscreen", "#priceblock_ourprice"}, Type: "money"},
				"rating":       {Selector: "#acrPopover .a-icon-alt", Regex: `([0-9]+(?:\.[0-9]+)?)`, Type: "number"},
				"review_count": {Selector: "#acrCustomerReviewText", Type: "int"},
				"availability": {Selector: "#availability span"},
				"image":        {Selectors: []string{"#landingImage", "#imgTagWrapperId img"}, TextMode: "src_lazy", ResolveURL: true},
			},
		})
		if exErr == nil && len(ex.Items) > 0 {
			if domProd, bErr := kite.BindMap[ProductListing](ex.Items[0], meta.URL); bErr == nil {
				if domProd.Name != "" {
					prod.Name = domProd.Name
				}
				if prod.Brand == "" {
					prod.Brand = domProd.Brand
				}
				if prod.Price == nil {
					prod.Price = domProd.Price
				}
				if prod.Rating == 0 {
					prod.Rating = domProd.Rating
				}
				if prod.ReviewCount == 0 {
					prod.ReviewCount = domProd.ReviewCount
				}
				if prod.Availability == "" {
					prod.Availability = domProd.Availability
				}
				if prod.Image == "" {
					prod.Image = domProd.Image
				}
			}
		}
	}
	return prod, nil
}
