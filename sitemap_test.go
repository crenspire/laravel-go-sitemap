package sitemap_test

import (
	"context"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/crenspire/laravel-go-sitemap"
)

func TestTheCommandWritesTheConfiguredSourcesToTheDisk(t *testing.T) {
	client := newApp(t, func(cfg *sitemap.Config) {
		cfg.Sources = []sitemap.Source{
			sitemap.Paths("/", "/about"),
			sitemap.Entries(sitemap.NewURL("https://example.com/pricing").SetPriority(0.8).SetChangeFrequency(sitemap.Monthly)),
		}
	})

	client.Command("sitemap:generate").AssertSuccessful().AssertErrorOutputContains("Wrote 3 URLs")

	xml := read(t, client, "sitemap.xml")
	assertContains(t, xml,
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"`,
		"<loc>https://example.com/</loc>",
		"<loc>https://example.com/about</loc>",
		"<loc>https://example.com/pricing</loc>",
		"<changefreq>monthly</changefreq>",
		"<priority>0.8</priority>",
	)
}

func TestModelsAreAddedInChunks(t *testing.T) {
	client := newApp(t, func(cfg *sitemap.Config) {
		cfg.Sources = []sitemap.Source{
			sitemap.Models[Post](func(q *model.Builder[Post]) *model.Builder[Post] {
				return q.WhereNotNull("published_at")
			}),
		}
	}, laraveltest.Env(map[string]string{"SITEMAP_CHUNK_SIZE": "2"}))
	createPosts(t, client.Context(), 5, true)

	result, err := sitemap.From(client.Context()).Generate(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if result.URLs != 5 {
		t.Fatalf("got %d URLs, want 5", result.URLs)
	}

	xml := read(t, client, "sitemap.xml")
	assertContains(t, xml, "<loc>https://example.com/posts/post-1</loc>", "<loc>https://example.com/posts/post-5</loc>", "<changefreq>weekly</changefreq>")
}

func TestUnpublishedModelsAreLeftOut(t *testing.T) {
	client := newApp(t, func(cfg *sitemap.Config) {
		cfg.Sources = []sitemap.Source{sitemap.Models[Post]()}
	})
	createPosts(t, client.Context(), 2, false)

	client.Command("sitemap:generate").AssertSuccessful()

	assertMissing(t, read(t, client, "sitemap.xml"), "/posts/")
}

func TestALargeSitemapIsSplitUnderAnIndex(t *testing.T) {
	client := newApp(t, func(cfg *sitemap.Config) {
		cfg.MaxURLs = 2
		cfg.Sources = []sitemap.Source{sitemap.Paths("/a", "/b", "/c", "/d", "/e")}
	})

	result, err := sitemap.From(client.Context()).Generate(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Files) != 4 {
		t.Fatalf("got files %v, want the index and 3 sitemaps", result.Files)
	}

	index := read(t, client, "sitemap.xml")
	assertContains(t, index, "<sitemapindex", "sitemap-1.xml</loc>", "sitemap-3.xml</loc>")
	assertContains(t, read(t, client, "sitemap-1.xml"), "https://example.com/a", "https://example.com/b")
	assertContains(t, read(t, client, "sitemap-3.xml"), "https://example.com/e")

	client.Disk("public").AssertExists("sitemap-2.xml")
}

func TestAShrunkenSitemapDeletesItsOldFiles(t *testing.T) {
	paths := []string{"/a", "/b", "/c"}
	client := newApp(t, func(cfg *sitemap.Config) {
		cfg.MaxURLs = 2
		cfg.Sources = []sitemap.Source{func(ctx context.Context, add func(u *sitemap.URL) error) error {
			return sitemap.Paths(paths...)(ctx, add)
		}}
	})

	client.Command("sitemap:generate").AssertSuccessful()
	client.Disk("public").AssertExists("sitemap-2.xml")

	paths = []string{"/a"}
	client.Command("sitemap:generate").AssertSuccessful()

	client.Disk("public").AssertMissing("sitemap-1.xml").AssertMissing("sitemap-2.xml")
	assertMissing(t, read(t, client, "sitemap.xml"), "<sitemapindex")
}

func TestASitemapBuiltInCodeHasAlternatesAndImages(t *testing.T) {
	client := newApp(t, nil)
	ctx := client.Context()

	xml, err := sitemap.Create().
		Add(sitemap.NewURL("/en/about").
			SetLastModified(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)).
			AddAlternate("/nl/over-ons", "nl").
			AddImage(sitemap.Image{URL: "/images/team.jpg", Title: "The team & friends"})).
		Render(ctx)
	if err != nil {
		t.Fatal(err)
	}

	assertContains(t, string(xml),
		"<loc>https://example.com/en/about</loc>",
		"<lastmod>2026-12-01T09:00:00Z</lastmod>",
		`<xhtml:link rel="alternate" hreflang="nl" href="https://example.com/nl/over-ons">`,
		"<image:loc>https://example.com/images/team.jpg</image:loc>",
		"<image:title>The team &amp; friends</image:title>",
	)
}

func TestRenderRefusesASitemapThatNeedsAnIndex(t *testing.T) {
	client := newApp(t, func(cfg *sitemap.Config) { cfg.MaxURLs = 1 })

	_, err := sitemap.Create().AddPaths("/a", "/b").Render(client.Context())
	if err != sitemap.ErrTooLarge {
		t.Fatalf("got %v, want ErrTooLarge", err)
	}
}

func TestASitemapCanBeWrittenToAnyDisk(t *testing.T) {
	client := newApp(t, nil)

	_, err := sitemap.Create().AddPaths("/").WriteToDisk(client.Context(), storage.Use("public"), "maps/pages.xml")
	if err != nil {
		t.Fatal(err)
	}

	assertContains(t, read(t, client, "maps/pages.xml"), "<loc>https://example.com/</loc>")
}

func TestAnIndexBuiltInCode(t *testing.T) {
	client := newApp(t, nil)

	xml, err := sitemap.CreateIndex().Add("/sitemaps/pages.xml", time.Time{}).Render(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	assertContains(t, string(xml), "<sitemap><loc>https://example.com/sitemaps/pages.xml</loc></sitemap>")
}

func TestSitemapURLOverridesAppURL(t *testing.T) {
	client := newApp(t, func(cfg *sitemap.Config) {
		cfg.Sources = []sitemap.Source{sitemap.Paths("/")}
	}, laraveltest.Env(map[string]string{"SITEMAP_URL": "https://www.example.org/"}))

	client.Command("sitemap:generate").AssertSuccessful()

	assertContains(t, read(t, client, "sitemap.xml"), "<loc>https://www.example.org/</loc>")
}

func TestTheRouteServesTheSitemapFromTheCache(t *testing.T) {
	calls := 0
	client := newApp(t, func(cfg *sitemap.Config) {
		cfg.Sources = []sitemap.Source{func(ctx context.Context, add func(u *sitemap.URL) error) error {
			calls++

			return add(sitemap.NewURL("/about"))
		}}
	}, laraveltest.Env(map[string]string{"SITEMAP_ROUTE": "true"}))

	client.Get("/sitemap.xml").
		AssertOK().
		AssertHeaderContains("Content-Type", "application/xml").
		AssertSee("<loc>https://example.com/about</loc>")
	client.Get("/sitemap.xml").AssertOK()

	if calls != 1 {
		t.Fatalf("the sitemap was built %d times, want once", calls)
	}
}

func TestTheRouteServesTheFilesOfASplitSitemap(t *testing.T) {
	client := newApp(t, func(cfg *sitemap.Config) {
		cfg.MaxURLs = 1
		cfg.Sources = []sitemap.Source{sitemap.Paths("/a", "/b")}
	}, laraveltest.Env(map[string]string{"SITEMAP_ROUTE": "true"}))

	client.Get("/sitemap.xml").AssertOK().AssertSee("<loc>https://example.com/sitemaps/sitemap-2.xml</loc>")
	client.Get("/sitemaps/sitemap-2.xml").AssertOK().AssertSee("<loc>https://example.com/b</loc>")
	client.Get("/sitemaps/sitemap-3.xml").AssertNotFound()
	client.Get("/sitemaps/other.xml").AssertNotFound()
}

func TestTheRouteIsOffUnlessEnabled(t *testing.T) {
	client := newApp(t, nil)

	client.Get("/sitemap.xml").AssertNotFound()
}

func TestTheDailyScheduleIsOptIn(t *testing.T) {
	client := newApp(t, nil, laraveltest.Env(map[string]string{"SITEMAP_SCHEDULE": "true"}))

	client.Command("schedule:list").AssertSuccessful().AssertOutputContains("sitemap:generate")
}

func TestAnInvalidBaseURLStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(map[string]string{"SITEMAP_URL": "example.com"}),
		Packages: []laravel.Package{sitemap.New()},
	})

	if err == nil || !strings.Contains(err.Error(), "isn't an absolute http(s) URL") {
		t.Fatalf("got %v, want an error about the base URL", err)
	}
}

func TestAMissingDiskStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(map[string]string{"SITEMAP_URL": "https://example.com", "SITEMAP_DISK": "nope"}),
		Packages: []laravel.Package{sitemap.New()},
	})

	if err == nil || !strings.Contains(err.Error(), `no disk named "nope"`) {
		t.Fatalf("got %v, want an error about the disk", err)
	}
}
