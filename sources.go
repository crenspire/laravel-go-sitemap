package sitemap

import (
	"context"
	"fmt"
	"net/url"

	"go.laravel.com/model"
	"go.laravel.com/urls"
)

// Source produces URL entries for a sitemap by calling add for each one. A
// source that returns an error stops the sitemap from being written. Sources
// run in the context of the command, job, or request that builds the
// sitemap, so they may query the database:
//
//	func publishedPages(ctx context.Context, add func(*sitemap.URL) error) error {
//		pages, err := model.Query[models.Page]().WhereNotNull("published_at").Get(ctx)
//		if err != nil {
//			return err
//		}
//		for _, page := range pages {
//			if err := add(sitemap.NewURL("/pages/" + page.Slug)); err != nil {
//				return err
//			}
//		}
//
//		return nil
//	}
type Source func(ctx context.Context, add func(u *URL) error) error

// Entries returns a [Source] that adds each of urls.
func Entries(entries ...*URL) Source {
	return func(_ context.Context, add func(u *URL) error) error {
		for _, entry := range entries {
			if entry == nil {
				continue
			}
			if err := add(entry); err != nil {
				return err
			}
		}

		return nil
	}
}

// Paths returns a [Source] that adds an entry for each path, such as / or
// /about, relative to the sitemap's base URL.
func Paths(paths ...string) Source {
	entries := make([]*URL, 0, len(paths))
	for _, p := range paths {
		entries = append(entries, NewURL(p))
	}

	return Entries(entries...)
}

// Routes returns a [Source] that adds the URL of each named route. The
// routes may not have required parameters. The URL keeps the route's path
// and query, on the sitemap's base URL rather than the request's host:
//
//	sitemap.Routes("home", "pricing", "blog.index")
func Routes(names ...string) Source {
	return func(ctx context.Context, add func(u *URL) error) error {
		for _, name := range names {
			link, err := urls.Route(ctx, name)
			if err != nil {
				return fmt.Errorf("sitemap: the route %s: %w", name, err)
			}
			if err := add(NewURL(rebase(link))); err != nil {
				return err
			}
		}

		return nil
	}
}

// rebase returns the path, query, and fragment of link, so that the sitemap
// joins it to its own base URL.
func rebase(link string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return link
	}
	rest := parsed.EscapedPath()
	if rest == "" {
		rest = "/"
	}
	if parsed.RawQuery != "" {
		rest += "?" + parsed.RawQuery
	}

	return rest
}

// Sitemapable is a model that has entries in the sitemap, usually the URL of
// its own page. Return no entries to leave a row out:
//
//	func (p Post) SitemapURLs(ctx context.Context) ([]*sitemap.URL, error) {
//		if p.PublishedAt == nil {
//			return nil, nil
//		}
//
//		return []*sitemap.URL{
//			sitemap.NewURL("/posts/" + p.Slug).SetLastModified(p.UpdatedAt),
//		}, nil
//	}
type Sitemapable interface {
	SitemapURLs(ctx context.Context) ([]*URL, error)
}

// Models returns a [Source] that adds the entries of every row of the model
// M, reading the table in chunks of [Config.ChunkSize] rows ordered by
// primary key, so large tables never load into memory at once. Each scope
// narrows the query:
//
//	sitemap.Models[models.Post](func(q *model.Builder[models.Post]) *model.Builder[models.Post] {
//		return q.WhereNotNull("published_at")
//	})
func Models[M Sitemapable](scopes ...func(query *model.Builder[M]) *model.Builder[M]) Source {
	return func(ctx context.Context, add func(u *URL) error) error {
		query := model.Query[M]()
		for _, scope := range scopes {
			query = scope(query)
		}
		for rows, err := range query.ChunkByID(ctx, From(ctx).cfg.ChunkSize) {
			if err != nil {
				return err
			}
			for _, row := range rows {
				entries, err := row.SitemapURLs(ctx)
				if err != nil {
					return err
				}
				for _, entry := range entries {
					if entry == nil {
						continue
					}
					if err := add(entry); err != nil {
						return err
					}
				}
			}
		}

		return nil
	}
}
