# Sitemap

<!-- crenspire:header -->
[![Go Reference](https://pkg.go.dev/badge/github.com/crenspire/laravel-go-sitemap.svg)](https://pkg.go.dev/github.com/crenspire/laravel-go-sitemap) ![Laravel Go 0.3](https://img.shields.io/badge/Laravel%20Go-0.3-ff2d20) ![Go 1.27+](https://img.shields.io/badge/go-1.27%2B-00add8) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Also available for Laravel Rust: [crenspire/laravel-rust-sitemap](https://github.com/crenspire/laravel-rust-sitemap).

<!-- crenspire:docs -->
**Documentation:** [crenspire.github.io/laravel-go-sitemap](https://crenspire.github.io/laravel-go-sitemap/)

Generate XML sitemaps for your [Laravel Go](https://laravel.com/go) application, in the spirit of `spatie/laravel-sitemap`.

> [!NOTE]
> Laravel Go is in beta (0.x). This package targets `go.laravel.com` v0.3 and may need changes when the framework releases breaking changes.

- [Installation](#installation)
- [Configuration](#configuration)
- [Building a sitemap in code](#building-a-sitemap-in-code)
- [Sources](#sources)
    - [Models](#models)
- [Generating the sitemap](#generating-the-sitemap)
    - [Large sitemaps](#large-sitemaps)
    - [Scheduling](#scheduling)
- [Serving the sitemap from a route](#serving-the-sitemap-from-a-route)
- [Crawling your site](#crawling-your-site)
- [Testing](#testing)
- [Roadmap](#roadmap)

## Installation

```shell
go get github.com/crenspire/laravel-go-sitemap
```

The crawler parses HTML with `golang.org/x/net/html`, which Laravel already depends on; `go mod tidy` resolves it.

List the package in `bootstrap/app.go`, with the sources of your sitemap's URLs:

```go
import "github.com/crenspire/laravel-go-sitemap"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			sitemap.New(func(cfg *sitemap.Config) {
				cfg.Sources = []sitemap.Source{
					sitemap.Routes("home", "pricing"),
					sitemap.Paths("/about", "/contact"),
					sitemap.Models[models.Post](),
				}
			}),
		},
		// ...
	}
}
```

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `SITEMAP_URL` | `APP_URL` | The base URL that relative entries are joined to. |
| `SITEMAP_DISK` | `public` | The storage disk `sitemap:generate` writes to. Empty means `FILESYSTEM_DISK`. |
| `SITEMAP_PATH` | `sitemap.xml` | Where on the disk the sitemap (or its index) goes. |
| `SITEMAP_ROUTE` | `false` | Serve the sitemap at `GET /sitemap.xml`. |
| `SITEMAP_CACHE_TTL` | `1h` | How long the route keeps a built sitemap in the cache. `0s` builds it on every request. |
| `SITEMAP_SCHEDULE` | `false` | Run `sitemap:generate` every day. |
| `SITEMAP_SCHEDULE_AT` | `03:00` | The time of day of the scheduled run. |
| `SITEMAP_CHUNK_SIZE` | `1000` | How many rows `sitemap.Models` reads per query. |
| `SITEMAP_CRAWL` | `false` | Add the pages the crawler finds from the homepage. |
| `SITEMAP_CRAWL_DEPTH` | `3` | How many links deep the crawler follows. |
| `SITEMAP_CRAWL_LIMIT` | `500` | The most pages the crawler adds. |
| `SITEMAP_CRAWL_ROBOTS` | `true` | Obey `robots.txt`, robots meta tags, and `rel="nofollow"`. |
| `SITEMAP_CRAWL_USER_AGENT` | `crenspire-sitemap` | The crawler's `User-Agent`. |

Settings that only make sense in code, like `Sources`, `MaxURLs`, `MaxBytes`, and `PartURL`, are fields of `sitemap.Config`. An invalid setting (such as a `SITEMAP_DISK` that doesn't exist) stops the application from starting.

## Building a sitemap in code

```go
result, err := sitemap.Create().
	Add(sitemap.NewURL("/").SetPriority(1).SetChangeFrequency(sitemap.Daily)).
	Add(sitemap.NewURL("/en/about").
		SetLastModified(page.UpdatedAt).
		AddAlternate("/nl/over-ons", "nl").
		AddImage(sitemap.Image{URL: "/images/team.jpg", Title: "Our team"})).
	WriteToDisk(ctx, storage.Use("public"), "sitemap.xml")
```

Relative locations are joined to `SITEMAP_URL`. `Render(ctx)` returns the XML instead of writing it (and `sitemap.ErrTooLarge` when it needs an index). To list sitemap files of your own, build an index with `sitemap.CreateIndex().Add("/sitemaps/posts.xml", lastModified)`.

## Sources

A `sitemap.Source` is a function that adds entries: `func(ctx context.Context, add func(*sitemap.URL) error) error`. The package provides:

- `sitemap.Paths("/", "/about")` — paths on the base URL.
- `sitemap.Routes("home", "pricing")` — named routes without required parameters.
- `sitemap.Entries(urls...)` — entries you built.
- `sitemap.Models[M]()` — every row of a model.
- `sitemap.Crawl()` — the pages the crawler finds.

### Models

Implement `sitemap.Sitemapable` on a model (with a value receiver) and add `sitemap.Models[M]()`. Rows are read in chunks of `SITEMAP_CHUNK_SIZE`, ordered by primary key, so large tables never load at once. Return no entries to leave a row out, and pass scopes to narrow the query:

```go
func (p Post) SitemapURLs(ctx context.Context) ([]*sitemap.URL, error) {
	return []*sitemap.URL{
		sitemap.NewURL("/posts/" + p.Slug).SetLastModified(p.UpdatedAt),
	}, nil
}

sitemap.Models[models.Post](func(q *model.Builder[models.Post]) *model.Builder[models.Post] {
	return q.WhereNotNull("published_at")
})
```

## Generating the sitemap

```shell
laravel sitemap:generate
laravel sitemap:generate --crawl
```

The command writes the sitemap to `SITEMAP_DISK` at `SITEMAP_PATH`. On the default `public` disk, it's then served at `/storage/sitemap.xml`. In code, call `sitemap.From(ctx).Generate(ctx)`.

### Large sitemaps

A sitemap file may hold 50,000 URLs and 50 MiB. Past either limit, the package writes a sitemap index at `SITEMAP_PATH` and the files beside it (`sitemap-1.xml`, `sitemap-2.xml`, ...), streaming entries so the whole sitemap never sits in memory. Files left over from an earlier, larger sitemap are deleted. The index links each file with the disk's public URL; set `Config.PartURL` to link them elsewhere.

### Scheduling

Set `SITEMAP_SCHEDULE=true` to run `sitemap:generate` daily at `SITEMAP_SCHEDULE_AT`, whenever your application runs its scheduler.

## Serving the sitemap from a route

Set `SITEMAP_ROUTE=true` to serve the sitemap at `GET /sitemap.xml`, outside the web middleware group. The route builds the sitemap on demand and keeps it in your application's cache for `SITEMAP_CACHE_TTL`; `sitemap:generate` forgets the cached copy. A sitemap that needs an index serves its files at `/sitemaps/sitemap-N.xml`. Because the route keeps the whole sitemap in the cache, prefer `sitemap:generate` for very large sitemaps.

## Crawling your site

Set `SITEMAP_CRAWL=true` (or pass `--crawl`) to add the pages a crawler finds, starting at the homepage of `SITEMAP_URL`. It follows links on the same host up to `SITEMAP_CRAWL_DEPTH` deep, adds at most `SITEMAP_CRAWL_LIMIT` pages, skips non-HTML responses and asset links, and with `SITEMAP_CRAWL_ROBOTS` obeys `robots.txt` (`Allow`/`Disallow`, `*` and `$`), `noindex`/`nofollow` meta tags, `X-Robots-Tag: noindex`, and `rel="nofollow"` links. It uses Laravel's HTTP client, so `httpclienttest` fakes its requests.

## Testing

```go
client := laraveltest.New(t, options, laraveltest.FakeDisk("public"))

client.Command("sitemap:generate").AssertSuccessful()
client.Disk("public").AssertExists("sitemap.xml")
```

Run the package's own tests with `go mod tidy && go test ./...`.

## Roadmap

- Gzip-compressed sitemap files.
- News and video sitemap extensions.
- Pinging search engines (deprecated by Google, so not planned for now).

## More packages

This package is one of crenspire's community packages for Laravel Go. See them all at [github.com/crenspire](https://github.com/crenspire).

## License

MIT. See [LICENSE](LICENSE).
