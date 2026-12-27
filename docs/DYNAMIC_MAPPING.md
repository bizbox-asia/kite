# Dynamic Data Mapping for `extract`

Status: **implemented** (pkg/kite + pkg/mcp).
Scope: `pkg/kite/extract.go`,
`pkg/kite/extract_shape.go`, `pkg/kite/extract_scripts.go`,
`pkg/kite/extract_parse.go`, `pkg/mcp/tools.go`,
`pkg/mcp/tools_read_extract.go`, `pkg/mcp/extract_format.go`.

## 1.
Why

When crawling a real catalogue (the First News bookstore demo,
`https://firstnews.vn/san-pham`, 1421 products) the data per record is not a
flat map of CSS selectors:

- some values come from the DOM (`h2.title`, price text), some from embedded
  JSON or captured XHR JSON (`window.__INITIAL_STATE__`, `script#product-state`);
- label/value groups are dynamic and inconsistent (`Nhà xuất bản`,
  `Nhà Xuất Bản`, `Nhà xuát bản`, `Số trang` / `Số Trang`, `Khổ sách`);
- values are derived (`"168.000đ"` → `168000 VND`, `"Bìa mềm, tay gấp"` →
  `paperback`);
- arrays and arrays of objects are common (images, authors, categories);
- the caller often wants an arbitrary nested structure (a "shape"), not the
  fixed `ExtractResult` envelope with a flat `items[]`.

Before this change `extract` could:

- read DOM fields (`selector`/`selectors`/`xpath`/`attr`/`textMode`), scalars or
  `all: true` arrays;
- nest via `fields` + `itemSelector`;
- return the fixed `ExtractResult` envelope (`tables`, `items`, `metadata`,
  `keyValues`, ...) only;
- filter embedded/network JSON only as the whole-blob `mode=json` +
  `json_path` (returns `EmbeddedData[]`, no per-field mapping).

It could **not**:

- map a field from embedded/network JSON with its own JSONPath;
- build an object with dynamic keys from repeated label/value elements;
- derive a field from sibling fields (templates) or inject constants;
- mix DOM and JSON sources in one record;
- return an arbitrary nested object/array ("shape") and validate it with
  `output_schema`.

## 2.
New options

### 2.1 `ExtractField` additions (`pkg/kite/extract.go`)

| JSON option | Type | Meaning |
|---|---|---|
| `source` | `"dom"` (default), `"json"`, `"const"`, `"template"` | Where the value comes from.
`dom` keeps the existing selector/XPath behaviour.
| `jsonPath` | string | Dot/bracket path into a JSON source when `source: "json"`.
Supports `a.b[0].c` and `items[*].name`.
Empty = whole source.
| `jsonSource` | string | Case-insensitive substring filter over the embedded source `kind + id + source` (`application_json`, `next_data`, `nuxt_data`, `window_state`, `network_json`, or a specific script id like `product-state`).
Empty = try every source in order.
| `value` | any JSON | Literal returned when `source: "const"`.
| `template` | string | `{field}` interpolation over sibling fields when `source: "template"`.
Dotted paths are supported (`{specs.Publisher}`, `{authors.0.name}`).
| `map` | boolean | Turn repeating elements into an object with dynamic keys.
Requires `itemSelector` (or `selector`).
| `keySelector` | string | CSS selector for the key element inside each map element (default: element text).
| `keyAttr` | string | Attribute to read for map keys instead of text.
| `valueSelector` | string | CSS selector for the map value (default: element text minus the key element).
| `valueAttr` | string | Attribute to read for map values instead of text.

### 2.2 `ExtractOptions` / `ExtractResult`

| Option | Type | Meaning |
|---|---|---|
| `result` | `"items"` (default) or `"shape"` | With `"shape"`, `ExtractResult.Shape` holds the mapped structure.

`ExtractResult.Shape` (`json:"shape,omitempty"`):

- exactly **one** container matched → the mapped object (`map[string]any`);
- **zero or many** containers matched → the slice (`[]map[string]any`, possibly empty).

The existing `items` array is still populated, so `jsonl` / `compact` / `csv`
`format` values continue to work on the same data.
With `format: "json"` (default) and `result: "shape"`, the MCP text output is
the shape itself (no envelope):
`{"title":"...","specs":{...},"images":[...]}`.

## 3.
Semantics

### 3.1 `source: "json"`

- Sources are gathered in the page exactly like `mode=json`
  (`pkg/kite/extract_json.go`): `script[type="application/json"]`,
  `script#__NEXT_DATA__`, `script#__NUXT_DATA__`, `window.__INITIAL_STATE__`,
  `__PRELOADED_STATE__`, `__APOLLO_STATE__`, `__REMIX_CONTEXT__`.
- Captured network JSON is included when `include_network_json: true`
  (optional `network_url_contains`, `max_json_bytes`).
Keep the top-level `json_path` empty when using per-field `jsonPath`.
- `jsonPath` is evaluated by `extractJSONPath`: dot segments, `[n]` indexes and
  `[*]` wildcards.
`authors[*].name` returns an array of names.
- Nested `fields` under a `source: "json"` field are evaluated **relative to each
  resolved JSON value first**, falling back to the root sources:
  `authors` with `jsonPath: "authors"`, `all: true`, `fields: {"name": {"source": "json", "jsonPath": "name"}}`
  yields `[{"name": "..."}, ...]`.
- Coercion:
  - string values run the existing `regex` / `transforms` / `type` pipeline;
  - JSON numbers map directly for `type` `""`, `number`, `json`; `int` requires an
    integral number;
  - JSON booleans map directly for `""`, `bool`, `json`;
  - objects/arrays pass through unchanged for `type` `""` / `json` (use nested
    `fields` to reshape them);
  - missing paths honour `default` / `nullOnMiss` and count in diagnostics
    exactly like DOM misses.

### 3.2 `source: "const"`

Returns `value` verbatim.
When `value` is a string and `regex`,
`transforms` or `type` are set, the usual scalar pipeline runs on it.

### 3.3 `source: "template"`

Placeholders `{name}` are replaced with the sibling field value after all
non-template fields are resolved.
Dotted paths `{specs.Publisher}` and `{authors.0.name}` walk nested maps and
slices; missing or nil values expand to an empty string.
The expanded string then goes through `transforms` / `regex` / `type`.
Templates are evaluated in sorted key order in a second pass; a template cannot
reference another template's output.

### 3.4 `map: true` (dynamic keys)

For every visible element matched by `itemSelector` (fallback `selector`):

- key = text (or `keyAttr`) of the first element matching `keySelector`; trailing
  `:` is trimmed.
Without `keySelector`, the element's own text (or `keyAttr`) is the key.
- value = text (or `valueAttr`) of the first element matching `valueSelector`;
  when only `keySelector` is set, the key element is removed from a clone and
  the remaining text is the value.
- Optional `type` coerces every map value (`"int"`, `"number"`, ...).
- Empty keys are skipped; a map with no pairs yields `{}` (or `null` with
  `nullOnMiss: true`), and counts as a miss in diagnostics.

Example:

```json
{
  "specs": {
    "map": true,
    "itemSelector": ".preview-author-info ul li",
    "keySelector": "strong"
  }
}
```

```html
<li><strong>Nhà xuất bản:</strong> Dân Trí</li>
<li><strong>Số trang:&nbsp;</strong>488</li>
```

→ `{"specs": {"Nhà xuất bản": "Dân Trí", "Số trang": "488"}}`

### 3.5 Composite example (live firstnews product page)

```json
{
  "mode": "schema",
  "selector": ".product-detail-preview",
  "result": "shape",
  "fields": {
    "title": { "selector": ".preview-r .head-l h2.title" },
    "price": { "selector": ".variable-price .new-price", "type": "money" },
    "original_price": { "selector": ".variable-price .old-price", "type": "money" },
    "discount_percent": { "selector": ".variable-price .discount", "regex": "(\\d+)", "type": "int" },
    "specs": { "map": true, "itemSelector": ".preview-author-info ul li", "keySelector": "strong" },
    "images": { "selector": "#main-slider img", "all": true, "attr": "src" },
    "author_links": { "selector": ".preview-r .head-l ul li a", "all": true, "attr": "href", "type": "url" },
    "author_names": { "selector": ".preview-r .head-l ul li a", "all": true },
    "label": { "source": "template", "template": "{title} - {discount_percent}%" },
    "source": { "source": "const", "value": "firstnews.vn" }
  }
}
```

Verified result against `https://firstnews.vn/rung-xanh-nuoc-bac-p1549.html`:

```json
{
  "author_links": ["https://firstnews.vn/nguyen-phong-a27.html"],
  "author_names": ["Nguyên Phong"],
  "discount_percent": 10,
  "images": ["https://firstnews.vn/upload/products/original/-1791796796.jpg", "..."],
  "label": "Rừng Xanh Nước Bạc - 10%",
  "original_price": { "amount": 218000, "currency": "VND", "raw": "218.000đ" },
  "price": { "amount": 196200, "currency": "VND", "raw": "196.200đ" },
  "source": "firstnews.vn",
  "specs": {
    "Kích thước": "14,5 x 20,5 (cm)",
    "Nhà xuất bản": "Dân Trí",
    "Quy cách in": "Bìa mềm, tay gấp, có hiệu ứng",
    "Số trang": "488"
  },
  "title": "Rừng Xanh Nước Bạc"
}
```

### 3.6 `ParseMoney` Vietnamese "đ"

`ParseMoney` now recognises the Vietnamese letter `đ` (U+0111) in addition to
`₫`, so `"199.000đ"` → `{Amount: 199000, Currency: "VND", Raw: "199.000đ"}`
(previously the currency was empty).

### 3.7 Validation

`validateExtractFields` returns `invalid_arg` for:

- unknown `source` (allowed: `""`, `dom`, `json`, `const`, `template`);
- `source: "template"` without `template`;
- `map: true` without `itemSelector` or `selector`;
- `map: true` combined with `fields`.

`Page.Extract` returns `invalid_arg` for an unknown `result` (allowed: `""`,
`items`, `shape`).
Nested fields remain limited to depth 8.

### 3.8 `output_schema`

When `result: "shape"`, `output_schema` validates the shape itself (a single
object, or each element when the shape is an array and the schema is not
`type: "array"`).
Violations are reported as `schemaViolations`; `strict_schema: true` still fails
with `schema_mismatch`.
When `result` is not `shape`, validation is unchanged (per item).

### 3.9 Schema templates

`save_schema_as` now persists `result` alongside `mode`, `selector`, `fields`,
`output_schema` and `dedupe_by`; `schema_ref` reloads them.

## 4.
MCP surface changes

`extract` tool input (`pkg/mcp/tools.go`):

- new top-level `result` (`items` | `shape`);
- new per-field properties: `source`, `jsonPath`, `jsonSource`, `value`,
  `template`, `map`, `keySelector`, `keyAttr`, `valueSelector`, `valueAttr`.

`docs/TOOLS.md` was regenerated with `go run ./cmd/gendocs`.

## 5.
Implementation map

| File | Change |
|---|---|
| `pkg/kite/extract.go` | New `ExtractField` / `ExtractOptions` / `ExtractResult` fields, `rawFieldMatch.MapPairs`, `result` validation, embedded JSON gathering when fields need JSON, `buildExtractResultWithJSON`, `processRawItem` pass 1 (DOM/JSON/const/map) + pass 2 (templates), field validation |
| `pkg/kite/extract_shape.go` | New helpers: `sortedFieldKeys`, `fieldsNeedJSON`, `resolveJSONValue`, `evalJSONLeaf`, `extractJSONFieldValue`, `extractConstFieldValue`, `expandFieldTemplate`, `lookupTemplateValue` |
| `pkg/kite/extract_scripts.go` | `matchField` map mode (`mapPairs`) |
| `pkg/kite/extract_parse.go` | `ParseMoney` recognises `đ` (VND) |
| `pkg/mcp/tools.go` | `result` option + new field schema properties |
| `pkg/mcp/tools_read_extract.go` | `result` parsing, save_schema_as includes `result`, shape-aware `output_schema` validation |
| `pkg/mcp/extract_format.go` | `format: json` returns `res.Shape` directly when present |
| `pkg/kite/extract_shape_test.go` | Unit + browser tests for DOM+JSON+map+const+template, single-container object shape, validation errors, JSON-only field |
| `pkg/mcp/extract_shape_test.go` | `formatExtractOutput` shape test + MCP tool e2e (shape output, structuredContent, output_schema, strict_schema) |
| `pkg/mcp/fixtures_test.go` | `/shape` fixture page |

## 6.
Verification

```
go test ./pkg/kite -run "TestExtractDynamicShape|TestExtractShape|TestExtractJSONFieldWithoutFields" -count=1
  ok  github.com/bizbox-asia/kite/pkg/kite

go test ./pkg/mcp -run "TestFormatExtractOutputShapeJSON|TestExtractToolShapeResult" -count=1
  ok  github.com/bizbox-asia/kite/pkg/mcp
```

Live check with the rebuilt binary `D:\workspace\kite\bin\kite-mcp.exe`
(`go build ./cmd/kite-mcp`): `tools/list` exposes the new `extract` schema (75
tools), and the example in §3.5 returned exactly the JSON above against
`https://firstnews.vn/rung-xanh-nuoc-bac-p1549.html` with
`structuredContent` keys `[items, shape, stats, diagnostics]`.

## 7.
Known limits / next steps

- `D:\tools\kite-mcp\kite-mcp.exe` (the binary used by OpenCode) is an older
  v0.1.0-era build; rebuild/reinstall from this repo to get the feature in the
  live MCP server.
The new build is at `D:\workspace\kite\bin\kite-mcp.exe`.
- Network JSON mapping requires the response to be captured
  (`include_network_json: true`, optional `network_url_contains`).
Embedded JSON-LD metadata is not yet exposed as a JSON source.
- Templates are string interpolation only: no arbitrary expressions/arithmetic.
- `map` reads DOM elements only; JSON objects are already mapped by nested
  `fields`.
