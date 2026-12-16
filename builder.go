package sitemap

import (
	"context"
	"time"

	"go.laravel.com/storage"
)

// Sitemap is a sitemap built in code. Create one with [Create]:
//
//	result, err := sitemap.Create().
//		Add(sitemap.NewURL("/").SetPriority(1)).
//		Add(sitemap.NewURL("/contact")).
//		WriteToDisk(ctx, storage.Use("public"), "sitemap.xml")
//
// Its methods read the base URL and file limits from the installed package,
// so they need a ctx that carries the application.
type Sitemap struct {
	entries []*URL
}

// Create returns an empty sitemap.
func Create() *Sitemap {
	return &Sitemap{}
}

// Add adds entries to the sitemap, and returns s.
func (s *Sitemap) Add(entries ...*URL) *Sitemap {
	for _, entry := range entries {
		if entry != nil {
			s.entries = append(s.entries, entry)
		}
	}

	return s
}

// AddPaths adds an entry for each path, such as /about, and returns s.
func (s *Sitemap) AddPaths(paths ...string) *Sitemap {
	for _, p := range paths {
		s.entries = append(s.entries, NewURL(p))
	}

	return s
}

// URLs returns the sitemap's entries.
func (s *Sitemap) URLs() []*URL {
	return s.entries
}

// Source returns a [Source] that adds the sitemap's entries, to combine it
// with others in [Config.Sources].
func (s *Sitemap) Source() Source {
	return Entries(s.entries...)
}

// Render returns the sitemap as one XML document. It returns [ErrTooLarge]
// when the sitemap needs a sitemap index.
func (s *Sitemap) Render(ctx context.Context) ([]byte, error) {
	var parts [][]byte
	_, err := From(ctx).render(ctx, []Source{s.Source()}, func(_ int, body []byte) error {
		parts = append(parts, body)

		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(parts) > 1 {
		return nil, ErrTooLarge
	}

	return parts[0], nil
}

// WriteToDisk writes the sitemap to path on disk, such as
// storage.Use("public"). A sitemap past 50,000 URLs or 50 MiB is written as a
// sitemap index at path, with its files beside it (sitemap-1.xml, ...).
func (s *Sitemap) WriteToDisk(ctx context.Context, disk *storage.Disk, path string) (Result, error) {
	return From(ctx).write(ctx, disk, path, []Source{s.Source()})
}

// Index is a sitemap index built in code, listing sitemap files that you
// write yourself. Create one with [CreateIndex]:
//
//	index, err := sitemap.CreateIndex().
//		Add("/sitemaps/pages.xml", time.Time{}).
//		Add("/sitemaps/posts.xml", lastPost.UpdatedAt).
//		Render(ctx)
type Index struct {
	entries []IndexEntry
}

// CreateIndex returns an empty sitemap index.
func CreateIndex() *Index {
	return &Index{}
}

// Add adds the sitemap file at loc, absolute or relative to the base URL,
// last changed at lastModified (the zero time omits it), and returns i.
func (i *Index) Add(loc string, lastModified time.Time) *Index {
	i.entries = append(i.entries, IndexEntry{Loc: loc, LastModified: lastModified})

	return i
}

// Entries returns the index's entries.
func (i *Index) Entries() []IndexEntry {
	return i.entries
}

// Render returns the index as an XML document.
func (i *Index) Render(ctx context.Context) ([]byte, error) {
	return renderIndex(From(ctx).cfg.URL, i.entries)
}

// WriteToDisk writes the index to path on disk.
func (i *Index) WriteToDisk(ctx context.Context, disk *storage.Disk, path string) error {
	body, err := i.Render(ctx)
	if err != nil {
		return err
	}

	return disk.Put(ctx, path, body)
}
