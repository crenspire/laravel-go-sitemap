// Package sitemap generates XML sitemaps for a Laravel Go application, in
// the spirit of spatie/laravel-sitemap.
//
// Build a sitemap in code and write it to a storage disk:
//
//	sitemap.Create().
//		Add(sitemap.NewURL("/").SetPriority(1)).
//		Add(sitemap.NewURL("/about").SetChangeFrequency(sitemap.Monthly)).
//		WriteToDisk(ctx, storage.Use("public"), "sitemap.xml")
//
// Or list where the sitemap's URLs come from once, in the package's
// settings, and let the sitemap:generate command (or the GET /sitemap.xml
// route) build it, splitting it into a sitemap index past 50,000 URLs or
// 50 MiB:
//
//	Packages: []laravel.Package{
//		sitemap.New(func(cfg *sitemap.Config) {
//			cfg.Sources = []sitemap.Source{
//				sitemap.Paths("/", "/about", "/pricing"),
//				sitemap.Models[models.Post](),
//			}
//		}),
//	},
package sitemap

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"
	"go.laravel.com/storage"
)

// CacheKey is the cache key under which the sitemap route keeps the
// generated documents.
const CacheKey = "sitemap:documents"

// Config is the package's settings.
type Config struct {
	// URL is the base URL that relative entries are joined to, such as
	// https://example.com. SITEMAP_URL sets it, and it is APP_URL unless set.
	URL string
	// Disk names the storage disk that sitemap:generate writes to.
	// SITEMAP_DISK sets it, and it is public unless set. Empty means the
	// default disk (FILESYSTEM_DISK).
	Disk string
	// Path is where sitemap:generate writes the sitemap on Disk. When the
	// sitemap needs several files, the index is written here and the files
	// beside it as sitemap-1.xml, sitemap-2.xml, and so on. SITEMAP_PATH sets
	// it, and it is sitemap.xml unless set.
	Path string
	// Route serves the sitemap at GET /sitemap.xml (and its files at
	// GET /sitemaps/sitemap-N.xml), built on demand and kept in the cache.
	// SITEMAP_ROUTE sets it, and it is off unless set.
	Route bool
	// CacheFor is how long the route keeps a generated sitemap in the
	// cache. Zero builds it on every request. SITEMAP_CACHE_TTL sets it as a
	// duration such as 1h or 30m, and it is 1h unless set.
	CacheFor time.Duration
	// Schedule runs sitemap:generate every day at ScheduleAt.
	// SITEMAP_SCHEDULE sets it, and it is off unless set.
	Schedule bool
	// ScheduleAt is the time of day, such as 03:00, at which the scheduled
	// sitemap:generate runs. SITEMAP_SCHEDULE_AT sets it, and it is 03:00
	// unless set.
	ScheduleAt string
	// Sources produce the sitemap's URLs, in order. Set them in code, with
	// [Paths], [Routes], [Models], [Crawl], or a function of your own.
	Sources []Source
	// ChunkSize is how many rows [Models] reads per query.
	// SITEMAP_CHUNK_SIZE sets it, and it is 1000 unless set.
	ChunkSize int
	// MaxURLs is the most entries per sitemap file. It is [MaxURLs] unless
	// changed in code, and may not exceed it.
	MaxURLs int
	// MaxBytes is the largest a sitemap file may be. It is [MaxBytes] unless
	// changed in code, and may not exceed it.
	MaxBytes int
	// Crawl adds the pages that the crawler finds, starting at URL's
	// homepage, to the sitemap. SITEMAP_CRAWL sets it, and it is off unless
	// set.
	Crawl bool
	// CrawlDepth is how many links deep the crawler follows from the
	// homepage. SITEMAP_CRAWL_DEPTH sets it, and it is 3 unless set.
	CrawlDepth int
	// CrawlLimit is the most pages the crawler adds. SITEMAP_CRAWL_LIMIT
	// sets it, and it is 500 unless set.
	CrawlLimit int
	// CrawlRobots makes the crawler obey robots.txt, robots meta tags, and
	// rel="nofollow" links. SITEMAP_CRAWL_ROBOTS sets it, and it is on unless
	// set.
	CrawlRobots bool
	// UserAgent is the crawler's User-Agent, which robots.txt groups match.
	// SITEMAP_CRAWL_USER_AGENT sets it, and it is crenspire-sitemap unless
	// set.
	UserAgent string
	// PartURL returns the public URL of a sitemap file that sitemap:generate
	// wrote to Disk at path, for the sitemap index. When nil, the disk's own
	// URL is used, or URL joined with path when the disk has no public URLs.
	PartURL func(ctx context.Context, path string) (string, error)
}

// Sitemaps is the package. Install it with laravel.Options.Packages.
type Sitemaps struct {
	configure []func(cfg *Config)
	cfg       Config
	sources   []Source
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment:
//
//	sitemap.New(func(cfg *sitemap.Config) {
//		cfg.Sources = []sitemap.Source{sitemap.Paths("/", "/about")}
//	})
func New(configure ...func(cfg *Config)) *Sitemaps {
	return &Sitemaps{configure: configure}
}

// Register installs the package in an application.
func (s *Sitemaps) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		URL:         env.String("SITEMAP_URL", app.Config().App.URL),
		Disk:        env.String("SITEMAP_DISK", "public"),
		Path:        env.String("SITEMAP_PATH", "sitemap.xml"),
		Route:       env.Bool("SITEMAP_ROUTE", false),
		CacheFor:    env.Value("SITEMAP_CACHE_TTL", time.Hour, parseDuration),
		Schedule:    env.Bool("SITEMAP_SCHEDULE", false),
		ScheduleAt:  env.String("SITEMAP_SCHEDULE_AT", "03:00"),
		ChunkSize:   env.Int("SITEMAP_CHUNK_SIZE", 1000),
		MaxURLs:     MaxURLs,
		MaxBytes:    MaxBytes,
		Crawl:       env.Bool("SITEMAP_CRAWL", false),
		CrawlDepth:  env.Int("SITEMAP_CRAWL_DEPTH", 3),
		CrawlLimit:  env.Int("SITEMAP_CRAWL_LIMIT", 500),
		CrawlRobots: env.Bool("SITEMAP_CRAWL_ROBOTS", true),
		UserAgent:   env.String("SITEMAP_CRAWL_USER_AGENT", "crenspire-sitemap"),
	}
	for _, change := range s.configure {
		change(&cfg)
	}
	cfg.URL = strings.TrimRight(cfg.URL, "/")
	if err := check(cfg, app.Config()); err != nil {
		return err
	}
	s.cfg = cfg
	s.sources = slices.Clone(cfg.Sources)
	if cfg.Crawl {
		s.sources = append(s.sources, Crawl())
	}

	app.Services(s)
	app.Commands(&GenerateCommand{sitemaps: s})
	if cfg.Route {
		app.Bare(func(route *routing.Router, _ *config.Config) {
			route.Get("/sitemap.xml", s.Show).Name("sitemap")
			route.Get("/sitemaps/{file}", s.ShowFile).Name("sitemap.file")
		})
	}
	if cfg.Schedule {
		app.Schedule(func(_ context.Context, sch *schedule.Schedule) {
			sch.Command("sitemap:generate").DailyAt(cfg.ScheduleAt)
		})
	}

	return nil
}

// parseDuration parses a setting such as 1h or 30m.
func parseDuration(value string) (time.Duration, error) {
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, errors.New("isn't a duration such as 1h or 30m")
	}

	return d, nil
}

// check returns an error describing the first invalid setting.
func check(cfg Config, appConfig *config.Config) error {
	base, err := url.Parse(cfg.URL)
	switch {
	case err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "":
		return fmt.Errorf("sitemap: the base URL %q isn't an absolute http(s) URL: set SITEMAP_URL or APP_URL, such as https://example.com", cfg.URL)
	case cfg.Disk != "" && appConfig.Filesystems.Disks[cfg.Disk] == nil:
		return fmt.Errorf("sitemap: there's no disk named %q: set SITEMAP_DISK to one of config.Filesystems.Disks", cfg.Disk)
	case cfg.Path == "" || strings.HasPrefix(cfg.Path, "/") || path.Ext(cfg.Path) != ".xml":
		return fmt.Errorf("sitemap: the path %q must be relative to the disk and end in .xml: set SITEMAP_PATH, such as sitemap.xml", cfg.Path)
	case cfg.MaxURLs < 1 || cfg.MaxURLs > MaxURLs:
		return fmt.Errorf("sitemap: MaxURLs is %d, but must be between 1 and %d", cfg.MaxURLs, MaxURLs)
	case cfg.MaxBytes < 1024 || cfg.MaxBytes > MaxBytes:
		return fmt.Errorf("sitemap: MaxBytes is %d, but must be between 1024 and %d", cfg.MaxBytes, MaxBytes)
	case cfg.ChunkSize < 1:
		return fmt.Errorf("sitemap: SITEMAP_CHUNK_SIZE is %d, but must be at least 1", cfg.ChunkSize)
	case cfg.CacheFor < 0:
		return fmt.Errorf("sitemap: SITEMAP_CACHE_TTL is %s, but may not be negative", cfg.CacheFor)
	case cfg.CrawlDepth < 0 || cfg.CrawlLimit < 1:
		return fmt.Errorf("sitemap: SITEMAP_CRAWL_DEPTH must be 0 or more and SITEMAP_CRAWL_LIMIT at least 1, not %d and %d", cfg.CrawlDepth, cfg.CrawlLimit)
	}

	return nil
}

// Config returns the settings the package registered with.
func (s *Sitemaps) Config() Config {
	return s.cfg
}

// disk returns the disk that sitemap:generate writes to.
func (s *Sitemaps) disk(ctx context.Context) *storage.Disk {
	if s.cfg.Disk == "" {
		return storage.From(ctx)
	}

	return storage.Use(s.cfg.Disk)
}

// From returns the Sitemaps that ctx's application installed. It panics if
// the application didn't list the package in laravel.Options.Packages.
func From(ctx context.Context) *Sitemaps {
	return laravel.ServicesOf[*Sitemaps](ctx)
}
