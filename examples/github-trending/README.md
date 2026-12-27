# GitHub Trending & Repo Example (`examples/github-trending`)

Extracts **GitHub Trending** repositories (`article.Box-row`) and single-repository metadata/stats (`GitHubRepo`) using Kite.

## Run

```bash
# Offline built-in fixtures (no internet required)
go run ./examples/github-trending -mode trending
go run ./examples/github-trending -mode repo

# Live GitHub Trending & Repo
go run ./examples/github-trending -mode trending -limit 5 -url "https://github.com/trending"
go run ./examples/github-trending -mode trending -lang go -since weekly -url "https://github.com/trending"
go run ./examples/github-trending -mode repo -url "https://github.com/bizbox-asia/kite"
```

## Using with Kite MCP

Use [`schemas/trending.json`](schemas/trending.json) with `extract` (or inline via `navigate`):

```json
{
  "name": "navigate",
  "arguments": {
    "url": "https://github.com/trending?since=daily",
    "extract": {
      "mode": "schema",
      "result": "shape",
      "selector": "article.Box-row",
      "limit": 10,
      "fields": {
        "repo": {"selector": "h2 a", "attr": "href", "transforms": ["strip_prefix:/"]},
        "url": {"selector": "h2 a", "attr": "href", "type": "url", "resolveUrl": true},
        "description": {"selector": "p"},
        "language": {"selector": "[itemprop='programmingLanguage']"},
        "stars": {"selector": "a[href$='/stargazers']", "type": "int"},
        "forks": {"selector": "a[href$='/forks']", "type": "int"},
        "stars_today": {"selectors": ["span.d-inline-block.float-sm-right", "span.float-sm-right"]}
      }
    }
  }
}
```

## Verified Live Outputs

### GitHub Trending (`https://github.com/trending?since=daily`, `-limit 5`)
- `containerCount`: `15`, `matchedVisible`: `15`, `returned`: `5`, `durationMs`: `109`
- Field match rates: `repo` 15/15, `url` 15/15, `language` 15/15, `stars` 15/15, `forks` 15/15, `stars_today` 15/15, `description` 14/15.

```json
{
  "items": [
    {
      "repo": "Thysrael/Horizon",
      "language": "Python",
      "stars": 20147,
      "forks": 2764,
      "stars_today": "1,276 stars today",
      "url": "https://github.com/Thysrael/Horizon"
    },
    {
      "repo": "nextlevelbuilder/ui-ux-pro-max-skill",
      "language": "Python",
      "stars": 173439,
      "forks": 17988,
      "stars_today": "1,299 stars today",
      "url": "https://github.com/nextlevelbuilder/ui-ux-pro-max-skill"
    },
    {
      "repo": "google/or-tools",
      "language": "C++",
      "stars": 15586,
      "forks": 2707,
      "stars_today": "207 stars today",
      "url": "https://github.com/google/or-tools"
    }
  ],
  "stats": { "totalMatched": 15, "returned": 5 }
}
```

## Tests

```bash
go test -race -v ./examples/github-trending -count=1
```
