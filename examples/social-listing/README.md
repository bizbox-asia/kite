# Social Listing Example (`examples/social-listing`)

Extracts normalized social post and feed data across **TikTok, YouTube, Threads, Facebook, REDnote (Xiaohongshu), Douyin, X (Twitter), Instagram, Douyu, and Baidu (Tieba)** using Kite's metadata-first cascade (`JSON-LD @graph/@id` -> `OpenGraph` -> `Meta` -> `Semantic DOM`) and dynamic `Extra` field preservation.

## Run

```bash
# Offline built-in fixtures (no internet required)
go run ./examples/social-listing -platform tiktok
go run ./examples/social-listing -platform youtube
go run ./examples/social-listing -platform threads
go run ./examples/social-listing -platform facebook
go run ./examples/social-listing -platform red
go run ./examples/social-listing -platform douyin
go run ./examples/social-listing -platform x
go run ./examples/social-listing -platform instagram
go run ./examples/social-listing -platform douyu
go run ./examples/social-listing -platform baidu

# Live pages
go run ./examples/social-listing -platform tiktok -mode feed -url "https://www.tiktok.com/explore"
go run ./examples/social-listing -platform youtube -mode feed -url "https://www.youtube.com/results?search_query=trending+2026"
```

## Using with Kite MCP

Copy any template from [`schemas/`](schemas/) (`tiktok.json`, `youtube.json`, `threads.json`, `facebook.json`) into `<output-dir>/extract-schemas/`, or pass `schema_map` inline via `navigate`:

```json
{
  "name": "navigate",
  "arguments": {
    "url": "https://www.tiktok.com/@kitecreator/video/123",
    "extract": {
      "mode": "schema_org",
      "schema_type": "Auto",
      "schema_map": {
        "title": ["schema:name", "og:title", "auto:title"],
        "author": ["schema:creator.name", "schema:author.name", "auto:author"],
        "published_at": {"schema": ["uploadDate", "datePublished"], "type": "date"}
      }
    }
  }
}
```

## Verified Live Outputs

### TikTok Explore (`https://www.tiktok.com/explore`, `-mode feed`)
- `containerCount`: `22`, `matchedVisible`: `22`, `returned`: `20`, `durationMs`: `2523`

```json
{
  "items": [
    {
      "author": "",
      "thumbnail": "https://p16-common-sign.tiktokcdn.com/...",
      "title": "created by Atrass with Music For U’s 사랑을 했다 - Inst.",
      "url": "https://www.tiktok.com/@atrass_sekaiichi/video/7719181798227414290",
      "views": ""
    }
  ],
  "stats": { "totalMatched": 22, "returned": 20 }
}
```

### YouTube Search (`https://www.youtube.com/results?search_query=trending+2026`, `-mode feed`)
- `containerCount`: `4`, `matchedVisible`: `4`, `returned`: `4`, `durationMs`: `2624`

```json
{
  "items": [
    {
      "author": "Mộng Mơ Ballad",
      "thumbnail": "https://yt3.ggpht.com/...",
      "title": "Nhạc Trẻ Ballad Hot Trend 2026 ♫ Top 20 Ca Khúc Về Nỗi Đau Tình Yêu - Không Môn Đăng Hộ Đối",
      "url": "https://www.youtube.com/watch?v=IZT7fDdDyR4&list=RDIZT7fDdDyR4&start_radio=1&pp=ygUNdHJlbmRpbmcgMjAyNqAHAQ%3D%3D"
    }
  ],
  "stats": { "totalMatched": 4, "returned": 4 }
}
```

### Offline Fixtures & Live Notes (`threads`, `facebook`, `red`, `douyin`, `x`, `instagram`)
- `go run ./examples/social-listing -platform threads -mode post`:
  `{"platform":"threads","title":"Kite v0.1.3 released","author":"bizbox.asia","publishedAt":"2026-12-27T01:00:00Z"}`
- `go run ./examples/social-listing -platform facebook -mode post`:
  `{"platform":"facebook","title":"Kite Browser Automation","body":"Fast Go CDP automation","author":"Kite Page"}`
- `go run ./examples/social-listing -platform red -mode post`:
  `{"platform":"red","title":"春日露营风筝打卡","body":"周末草坪放风筝指南","author":"小红书玩家","publishedAt":"2026-12-26T08:00:00Z"}`
- `go run ./examples/social-listing -platform douyin -mode post`:
  `{"platform":"douyin","title":"碳纤维风筝实测","author":"抖音达人","publishedAt":"2026-12-26T14:00:00Z","duration":"PT45S"}`
- `go run ./examples/social-listing -platform x -mode post`:
  `{"platform":"x","title":"Kite v0.1.4 ships Schema.org mapping","body":"Kite v0.1.4 ships Schema.org mapping + 76 MCP tools","author":"@bizbox_asia"}`
- `go run ./examples/social-listing -platform instagram -mode post`:
  `{"platform":"instagram","title":"Sunset Kite Reel","body":"Golden hour flight","author":"@kite.studio"}`
- `go run ./examples/social-listing -platform douyu -mode post`:
  `{"platform":"douyu","title":"斗鱼户外风筝直播","body":"海边特技风筝实况","author":"斗鱼风筝主播"}`
- `go run ./examples/social-listing -platform baidu -mode post`:
  `{"platform":"baidu","title":"百度贴吧风筝技术讨论","body":"碳纤维骨架选型交流","author":"贴吧吧友"}`
- **Live anonymous note:** `https://www.threads.net/` redirects to `https://www.threads.com/` (`matched 0 elements` without an authenticated session). Xiaohongshu (`red`), Douyin (`douyin`), X (`x`), Instagram (`instagram`), Douyu (`douyu`), and Baidu Tieba (`baidu`) also typically require `--user-data-dir` or `load_state` for live feed scraping. Use `--user-data-dir` or `save_state`/`load_state` in Kite MCP for login-gated feeds.

## Tests

```bash
go test -race -v ./examples/social-listing -count=1
```
