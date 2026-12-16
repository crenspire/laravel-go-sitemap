package sitemap_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/crenspire/laravel-go-sitemap"
)

// Post is the test application's blog post model.
type Post struct {
	ID          int64      `json:"id"`
	Slug        string     `json:"slug"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// SitemapURLs lists a published post's page.
func (p Post) SitemapURLs(_ context.Context) ([]*sitemap.URL, error) {
	if p.PublishedAt == nil {
		return nil, nil
	}

	return []*sitemap.URL{
		sitemap.NewURL("/posts/" + p.Slug).SetLastModified(p.UpdatedAt).SetChangeFrequency(sitemap.Weekly),
	}, nil
}

func createPostsTable(ctx context.Context) error {
	return schema.Create(ctx, "posts", func(table *schema.Blueprint) {
		table.ID()
		table.String("slug")
		table.Timestamp("published_at").Nullable()
		table.Timestamps()
	})
}

func newApp(t testing.TB, configure func(cfg *sitemap.Config), with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"DATABASE_URL": "sqlite::memory:",
			"APP_URL":      "https://example.com",
		}),
		laraveltest.RefreshDatabase,
		laraveltest.FakeDisk("public"),
	}, with...)

	var configures []func(cfg *sitemap.Config)
	if configure != nil {
		configures = append(configures, configure)
	}

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{sitemap.New(configures...)},
		Migrations: []db.Migration{
			{Name: "0001_01_01_000000_create_posts_table", Run: createPostsTable},
		},
	}, with...)
}

func createPosts(t testing.TB, ctx context.Context, count int, published bool) {
	t.Helper()

	for i := range count {
		post := Post{Slug: fmt.Sprintf("post-%d", i+1)}
		if published {
			now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
			post.PublishedAt = &now
		}
		if err := model.Create(ctx, &post); err != nil {
			t.Fatal(err)
		}
	}
}

func read(t testing.TB, client *laraveltest.Client, path string) string {
	t.Helper()

	contents, err := client.Disk("public").Get(client.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	return string(contents)
}

func assertContains(t testing.TB, haystack string, needles ...string) {
	t.Helper()

	for _, needle := range needles {
		if !strings.Contains(haystack, needle) {
			t.Fatalf("expected to find %q in:\n%s", needle, haystack)
		}
	}
}

func assertMissing(t testing.TB, haystack string, needles ...string) {
	t.Helper()

	for _, needle := range needles {
		if strings.Contains(haystack, needle) {
			t.Fatalf("expected not to find %q in:\n%s", needle, haystack)
		}
	}
}
