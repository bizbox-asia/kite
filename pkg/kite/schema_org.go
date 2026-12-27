package kite

import (
	"context"
	"fmt"
	"maps"
	"strings"
)

// SchemaThing contains common properties defined by https://schema.org/Thing.
type SchemaThing struct {
	ID          string         `json:"id,omitempty" kite:"schema:@id"`
	Type        string         `json:"type" kite:"schema:@type"`
	Name        string         `json:"name,omitempty" kite:"auto:title,schema:name|headline"`
	Description string         `json:"description,omitempty" kite:"auto:description,schema:description"`
	URL         string         `json:"url,omitempty" kite:"auto:url,schema:url,resolveUrl"`
	Image       []string       `json:"image,omitempty" kite:"auto:image,schema:image,resolveUrl"`
	SameAs      []string       `json:"sameAs,omitempty" kite:"schema:sameAs"`
	Extra       map[string]any `json:"extra,omitempty" kite:"extra"`
}

// SchemaOffer represents https://schema.org/Offer.
type SchemaOffer struct {
	Price         *MoneyValue `json:"price,omitempty" kite:"schema:price,type:money"`
	Currency      string      `json:"currency,omitempty" kite:"schema:priceCurrency"`
	Availability  string      `json:"availability,omitempty" kite:"schema:availability"`
	ItemCondition string      `json:"itemCondition,omitempty" kite:"schema:itemCondition"`
	URL           string      `json:"url,omitempty" kite:"schema:url"`
	ValidThrough  string      `json:"validThrough,omitempty" kite:"schema:validThrough,type:date"`
	Seller        string      `json:"seller,omitempty" kite:"schema:seller.name|seller"`
}

// SchemaRating represents https://schema.org/AggregateRating.
type SchemaRating struct {
	RatingValue float64 `json:"ratingValue,omitempty" kite:"schema:ratingValue,type:number"`
	BestRating  float64 `json:"bestRating,omitempty" kite:"schema:bestRating,type:number"`
	WorstRating float64 `json:"worstRating,omitempty" kite:"schema:worstRating,type:number"`
	ReviewCount int     `json:"reviewCount,omitempty" kite:"schema:reviewCount|ratingCount,type:int"`
}

// SchemaProduct represents https://schema.org/Product.
type SchemaProduct struct {
	SchemaThing
	SKU             string            `json:"sku,omitempty" kite:"auto:sku,schema:sku,kv:sku|model"`
	GTIN            string            `json:"gtin,omitempty" kite:"schema:gtin|gtin13|gtin12|gtin8|isbn"`
	MPN             string            `json:"mpn,omitempty" kite:"schema:mpn"`
	Brand           string            `json:"brand,omitempty" kite:"auto:brand,schema:brand.name|brand,kv:brand|manufacturer"`
	Category        string            `json:"category,omitempty" kite:"schema:category"`
	Offers          []SchemaOffer     `json:"offers,omitempty" kite:"schema:offers"`
	AggregateRating *SchemaRating     `json:"aggregateRating,omitempty" kite:"schema:aggregateRating"`
	Specs           map[string]string `json:"specs,omitempty"`
}

// SchemaArticle represents https://schema.org/Article and subtypes.
type SchemaArticle struct {
	SchemaThing
	Headline      string   `json:"headline,omitempty" kite:"auto:title,schema:headline|name"`
	Author        []string `json:"author,omitempty" kite:"auto:author,schema:author.name|author"`
	Publisher     string   `json:"publisher,omitempty" kite:"schema:publisher.name|publisher"`
	DatePublished string   `json:"datePublished,omitempty" kite:"auto:published_at,schema:datePublished,type:date"`
	DateModified  string   `json:"dateModified,omitempty" kite:"auto:modified_at,schema:dateModified,type:date"`
	Section       string   `json:"section,omitempty" kite:"schema:articleSection"`
	Keywords      []string `json:"keywords,omitempty" kite:"schema:keywords"`
}

// SchemaEvent represents https://schema.org/Event.
type SchemaEvent struct {
	SchemaThing
	StartDate   string        `json:"startDate,omitempty" kite:"schema:startDate,type:date"`
	EndDate     string        `json:"endDate,omitempty" kite:"schema:endDate,type:date"`
	Location    string        `json:"location,omitempty" kite:"schema:location.name|location.address.streetAddress|location"`
	Organizer   string        `json:"organizer,omitempty" kite:"schema:organizer.name|organizer"`
	EventStatus string        `json:"eventStatus,omitempty" kite:"schema:eventStatus"`
	Offers      []SchemaOffer `json:"offers,omitempty" kite:"schema:offers"`
}

// SchemaJobPosting represents https://schema.org/JobPosting.
type SchemaJobPosting struct {
	SchemaThing
	Title              string      `json:"title,omitempty" kite:"auto:title,schema:title|name"`
	HiringOrganization string      `json:"hiringOrganization,omitempty" kite:"schema:hiringOrganization.name|hiringOrganization"`
	JobLocation        string      `json:"jobLocation,omitempty" kite:"schema:jobLocation.address.addressLocality|jobLocation.name|jobLocation"`
	EmploymentType     []string    `json:"employmentType,omitempty" kite:"schema:employmentType"`
	DatePosted         string      `json:"datePosted,omitempty" kite:"schema:datePosted,type:date"`
	ValidThrough       string      `json:"validThrough,omitempty" kite:"schema:validThrough,type:date"`
	BaseSalary         *MoneyValue `json:"baseSalary,omitempty" kite:"schema:baseSalary.value.value|baseSalary.value|baseSalary,type:money"`
}

// SchemaLocalBusiness represents https://schema.org/LocalBusiness.
type SchemaLocalBusiness struct {
	SchemaThing
	Telephone    string        `json:"telephone,omitempty" kite:"schema:telephone"`
	PriceRange   string        `json:"priceRange,omitempty" kite:"schema:priceRange"`
	Street       string        `json:"street,omitempty" kite:"schema:address.streetAddress"`
	Locality     string        `json:"locality,omitempty" kite:"schema:address.addressLocality"`
	Region       string        `json:"region,omitempty" kite:"schema:address.addressRegion"`
	PostalCode   string        `json:"postalCode,omitempty" kite:"schema:address.postalCode"`
	Country      string        `json:"country,omitempty" kite:"schema:address.addressCountry"`
	Latitude     *float64      `json:"latitude,omitempty" kite:"schema:geo.latitude,type:number"`
	Longitude    *float64      `json:"longitude,omitempty" kite:"schema:geo.longitude,type:number"`
	OpeningHours []string      `json:"openingHours,omitempty" kite:"schema:openingHours"`
	Rating       *SchemaRating `json:"aggregateRating,omitempty" kite:"schema:aggregateRating"`
}

// SchemaOrgResult holds the normalized primary entity, all entities, and provenance.
type SchemaOrgResult struct {
	PrimaryType string                 `json:"primaryType"`
	Entity      any                    `json:"entity,omitempty"`
	Entities    map[string][]any       `json:"entities,omitempty"`
	Breadcrumbs []string               `json:"breadcrumbs,omitempty"`
	Fields      map[string]MappedField `json:"fields,omitempty"`
	Mapped      map[string]any         `json:"mapped,omitempty"`
	Confidence  float64                `json:"confidence"`
	Missing     []string               `json:"missing,omitempty"`
}

// SchemaNode is one normalized JSON-LD or Microdata entity in a SchemaGraph.
type SchemaNode struct {
	ID     string
	Types  []string
	Source string // "jsonld" or "microdata"
	Data   map[string]any
}

// SchemaGraph holds all normalized Schema.org entities extracted from a page
// with @id reference resolution.
type SchemaGraph struct {
	BaseURI string
	Meta    PageMetadata
	Nodes   []SchemaNode
	byID    map[string]*SchemaNode
}

// normalizeSchemaType strips schema.org URL prefixes from an @type or itemtype.
func normalizeSchemaType(raw string) string {
	s := strings.TrimSpace(raw)
	for _, pfx := range []string{"https://schema.org/", "http://schema.org/", "https://www.schema.org/", "http://www.schema.org/", "schema:"} {
		if len(s) > len(pfx) && strings.EqualFold(s[:len(pfx)], pfx) {
			return strings.TrimSpace(s[len(pfx):])
		}
	}
	return s
}

// BuildSchemaGraph constructs a normalized Schema.org entity graph from meta.
func BuildSchemaGraph(meta PageMetadata) *SchemaGraph {
	base := meta.BaseURI
	if base == "" {
		base = meta.URL
	}
	g := &SchemaGraph{
		BaseURI: base,
		Meta:    meta,
		byID:    make(map[string]*SchemaNode),
	}

	addNode := func(id string, rawTypes []string, source string, data map[string]any) {
		if data == nil {
			return
		}
		var types []string
		for _, rt := range rawTypes {
			if nt := normalizeSchemaType(rt); nt != "" {
				types = append(types, nt)
			}
		}
		if len(types) == 0 {
			for _, rt := range extractJSONLDTypes(data["@type"]) {
				if nt := normalizeSchemaType(rt); nt != "" {
					types = append(types, nt)
				}
			}
		}
		if id == "" {
			id, _ = data["@id"].(string)
		}
		cp := maps.Clone(data)
		if len(types) > 0 {
			cp["@type"] = types[0]
		}
		node := SchemaNode{
			ID:     id,
			Types:  types,
			Source: source,
			Data:   cp,
		}
		g.Nodes = append(g.Nodes, node)
		if id != "" {
			g.byID[id] = &g.Nodes[len(g.Nodes)-1]
		}
	}

	for _, b := range meta.JSONLD {
		if b.Data == nil {
			continue
		}
		addNode("", b.Type, "jsonld", b.Data)
	}
	for _, md := range meta.Microdata {
		if len(md.Properties) == 0 {
			continue
		}
		addNode(md.ID, md.Type, "microdata", md.Properties)
	}
	return g
}

// ResolveRef dereferences {"@id": "..."} objects using the graph's @id index.
// Depth and visited tracking prevent cycles.
func (g *SchemaGraph) ResolveRef(val any, depth int, visited map[string]bool) any {
	if g == nil || depth > 6 || val == nil {
		return val
	}
	m, ok := val.(map[string]any)
	if !ok {
		return val
	}
	id, _ := m["@id"].(string)
	if id == "" {
		return val
	}
	if visited == nil {
		visited = make(map[string]bool)
	}
	if visited[id] {
		return val
	}
	target, ok := g.byID[id]
	if !ok || target == nil {
		return val
	}
	visited[id] = true
	return target.Data
}

// ResolveNode returns a shallow-expanded copy of node.Data with top-level and
// nested @id references resolved (cycle-safe, max depth 6).
func (g *SchemaGraph) ResolveNode(node SchemaNode) map[string]any {
	return g.resolveMap(node.Data, 0, make(map[string]bool))
}

func (g *SchemaGraph) resolveValue(v any, depth int, visited map[string]bool) any {
	if depth > 6 || v == nil {
		return v
	}
	switch tv := v.(type) {
	case map[string]any:
		if id, _ := tv["@id"].(string); id != "" && len(tv) <= 2 {
			if visited[id] {
				return tv
			}
			if target, ok := g.byID[id]; ok && target != nil {
				visited[id] = true
				res := g.resolveMap(target.Data, depth+1, visited)
				delete(visited, id)
				return res
			}
		}
		return g.resolveMap(tv, depth+1, visited)
	case []any:
		out := make([]any, len(tv))
		for i, el := range tv {
			out[i] = g.resolveValue(el, depth+1, visited)
		}
		return out
	default:
		return v
	}
}

func (g *SchemaGraph) resolveMap(m map[string]any, depth int, visited map[string]bool) map[string]any {
	if m == nil || depth > 6 {
		return m
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		if k == "@id" {
			out[k] = v
			continue
		}
		out[k] = g.resolveValue(v, depth+1, visited)
	}
	return out
}

var schemaTypePriority = map[string]int{
	"Product":        100,
	"JobPosting":     90,
	"Event":          80,
	"Recipe":         75,
	"LocalBusiness":  70,
	"NewsArticle":    65,
	"BlogPosting":    64,
	"Article":        60,
	"WebPage":        30,
	"Organization":   20,
	"BreadcrumbList": 10,
}

// ToResult converts the SchemaGraph into a SchemaOrgResult, optionally pinning
// wantType (e.g. "Product", "Article").
func (g *SchemaGraph) ToResult(wantType string) SchemaOrgResult {
	res := SchemaOrgResult{
		Entities: make(map[string][]any),
	}
	if g == nil {
		return res
	}
	wantNorm := normalizeSchemaType(wantType)
	bestIdx := -1
	bestScore := -1

	for i, n := range g.Nodes {
		if len(n.Types) == 0 {
			continue
		}
		typ := n.Types[0]
		if strings.EqualFold(typ, "BreadcrumbList") {
			if items, ok := n.Data["itemListElement"].([]any); ok {
				for _, it := range items {
					if im, ok := it.(map[string]any); ok {
						if nm, ok := im["name"].(string); ok && nm != "" {
							res.Breadcrumbs = append(res.Breadcrumbs, cleanExtractText(nm, false))
						}
					}
				}
			}
		}
		expanded := g.ResolveNode(n)
		ent := g.decodeTypedEntity(typ, expanded)
		res.Entities[typ] = append(res.Entities[typ], ent)

		score := schemaTypePriority[typ]
		if n.Source == "jsonld" {
			score += 5
		}
		if wantNorm != "" && !strings.EqualFold(wantNorm, "Auto") {
			if strings.EqualFold(typ, wantNorm) {
				score += 1000
			} else {
				score = -1
			}
		}
		if score > bestScore {
			bestScore = score
			bestIdx = i
			res.PrimaryType = typ
			res.Entity = ent
			if n.Source == "jsonld" {
				res.Confidence = 0.95
			} else {
				res.Confidence = 0.86
			}
		}
	}

	// OpenGraph fallback when no JSON-LD or Microdata primary entity matched
	// and caller did not pin an explicit Schema.org type.
	if bestIdx < 0 && (wantNorm == "" || strings.EqualFold(wantNorm, "Auto")) && g.Meta.OpenGraph != nil {
		ogType, _ := g.Meta.OpenGraph["og:type"].(string)
		m := map[string]any{
			"name":        g.Meta.OpenGraph["og:title"],
			"description": g.Meta.OpenGraph["og:description"],
			"image":       g.Meta.OpenGraph["og:image"],
			"url":         g.Meta.URL,
		}
		switch strings.ToLower(ogType) {
		case "product":
			res.PrimaryType = "Product"
			res.Entity = g.decodeTypedEntity("Product", m)
		case "article":
			res.PrimaryType = "Article"
			res.Entity = g.decodeTypedEntity("Article", m)
		default:
			res.PrimaryType = "Thing"
			res.Entity = g.decodeTypedEntity("Thing", m)
		}
		res.Confidence = 0.78
	}
	return res
}

func (g *SchemaGraph) decodeTypedEntity(typ string, expanded map[string]any) any {
	switch typ {
	case "Product":
		v, _ := BindMap[SchemaProduct](expanded, g.BaseURI)
		return v
	case "Article", "NewsArticle", "BlogPosting":
		v, _ := BindMap[SchemaArticle](expanded, g.BaseURI)
		return v
	case "Event":
		v, _ := BindMap[SchemaEvent](expanded, g.BaseURI)
		return v
	case "JobPosting":
		v, _ := BindMap[SchemaJobPosting](expanded, g.BaseURI)
		return v
	case "LocalBusiness":
		v, _ := BindMap[SchemaLocalBusiness](expanded, g.BaseURI)
		return v
	default:
		v, _ := BindMap[SchemaThing](expanded, g.BaseURI)
		return v
	}
}

// ExtractSchemaOrg extracts and normalizes Schema.org entities from the page.
func (p *Page) ExtractSchemaOrg(ctx context.Context, schemaType ...string) (SchemaOrgResult, error) {
	meta, err := p.Metadata(ctx)
	if err != nil {
		return SchemaOrgResult{}, err
	}
	want := ""
	if len(schemaType) > 0 {
		want = schemaType[0]
	}
	g := BuildSchemaGraph(meta)
	res := g.ToResult(want)
	if res.Entity == nil {
		res.Missing = append(res.Missing, fmt.Sprintf("schema_type:%s", want))
	}
	return res, nil
}

// ApplySchemaMap extracts Schema.org entities and resolves dynamic runtime
// field mapping rules (e.g. {"title": ["schema:name", "og:title"]}) into
// SchemaOrgResult.Mapped.
func (p *Page) ApplySchemaMap(ctx context.Context, schemaMap map[string]any, schemaType ...string) (SchemaOrgResult, error) {
	meta, err := p.Metadata(ctx)
	if err != nil {
		return SchemaOrgResult{}, err
	}
	want := ""
	if len(schemaType) > 0 {
		want = schemaType[0]
	}
	g := BuildSchemaGraph(meta)
	res := g.ToResult(want)
	if len(schemaMap) == 0 {
		return res, nil
	}

	var expanded map[string]any
	wantNorm := normalizeSchemaType(want)
	bestScore := -1
	for _, n := range g.Nodes {
		if len(n.Types) == 0 {
			continue
		}
		typ := n.Types[0]
		score := schemaTypePriority[typ]
		if n.Source == "jsonld" {
			score += 5
		}
		if wantNorm != "" && !strings.EqualFold(wantNorm, "Auto") {
			if strings.EqualFold(typ, wantNorm) {
				score += 1000
			} else {
				score = -1
			}
		}
		if score > bestScore {
			bestScore = score
			expanded = g.ResolveNode(n)
		}
	}
	autoFields := resolveAutoMappedFields(meta, nil, nil, nil)
	res.Mapped = resolveDynamicSchemaMap(meta, expanded, autoFields, schemaMap)
	return res, nil
}

func resolveDynamicSchemaMap(meta PageMetadata, expanded map[string]any, autoFields map[string]MappedField, schemaMap map[string]any) map[string]any {
	out := make(map[string]any, len(schemaMap))
	base := meta.BaseURI
	if base == "" {
		base = meta.URL
	}
	for outKey, rawRule := range schemaMap {
		var rules []string
		var wantType string
		switch tv := rawRule.(type) {
		case []string:
			rules = tv
		case []any:
			for _, el := range tv {
				if s, ok := el.(string); ok && s != "" {
					rules = append(rules, s)
				}
			}
		case string:
			if tv != "" {
				rules = []string{tv}
			}
		case map[string]any:
			wantType, _ = tv["type"].(string)
			switch sr := tv["schema"].(type) {
			case string:
				if sr != "" {
					rules = append(rules, "schema:"+sr)
				}
			case []any:
				for _, el := range sr {
					if s, ok := el.(string); ok && s != "" {
						rules = append(rules, "schema:"+s)
					}
				}
			}
			if af, _ := tv["auto"].(string); af != "" {
				rules = append(rules, "auto:"+af)
			}
			if og, _ := tv["og"].(string); og != "" {
				rules = append(rules, "og:"+og)
			}
		}

		var val any
		for _, rule := range rules {
			switch {
			case strings.HasPrefix(rule, "schema:"):
				path := strings.TrimPrefix(rule, "schema:")
				if v, ok := lookupDotPath(expanded, path); ok {
					val = v
				}
			case strings.HasPrefix(rule, "og:"):
				key := strings.TrimPrefix(rule, "og:")
				if meta.OpenGraph != nil {
					if v, ok := meta.OpenGraph["og:"+key]; ok {
						val = v
					} else if v, ok := meta.OpenGraph[key]; ok {
						val = v
					}
				}
			case strings.HasPrefix(rule, "auto:"):
				key := strings.TrimPrefix(rule, "auto:")
				if mf, ok := autoFields[key]; ok {
					val = mf.Value
				}
			default:
				if v, ok := lookupDotPath(expanded, rule); ok {
					val = v
				}
			}
			if val != nil {
				break
			}
		}
		if val == nil {
			continue
		}
		switch wantType {
		case "money":
			if mv, ok := coerceMoney(val); ok {
				val = mv
			}
		case "url":
			val = ResolveExtractURL(fmt.Sprint(val), base)
		case "int", "number", "bool", "date":
			if coerced, ok := coerceTypedValue(fmt.Sprint(val), wantType); ok {
				val = coerced
			}
		}
		out[outKey] = val
	}
	return out
}
