package sitemap

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"go.laravel.com/cache"
	"go.laravel.com/storage"
)

// Result describes a sitemap that was written.
type Result struct {
	// URLs is how many entries the sitemap holds.
	URLs int
	// Files are the paths written, the sitemap (or the index) first.
	Files []string
}

// Generate builds the sitemap from the configured sources (and any extra
// ones) and writes it to the configured disk and path, as sitemap:generate
// does. A sitemap too large for one file is written as a sitemap index at
// the path, with its files beside it. Generate also forgets the copy the
// sitemap route keeps in the cache.
func (s *Sitemaps) Generate(ctx context.Context, extra ...Source) (Result, error) {
	result, err := s.write(ctx, s.disk(ctx), s.cfg.Path, slices.Concat(s.sources, extra))
	if err != nil {
		return result, err
	}
	if err := cache.Forget(ctx, CacheKey); err != nil {
		return result, err
	}

	return result, nil
}

// render runs sources and streams their entries into sitemap files, handing
// each one to flush. It returns how many entries it wrote.
func (s *Sitemaps) render(ctx context.Context, sources []Source, flush func(part int, body []byte) error) (int, error) {
	split := &splitter{base: s.cfg.URL, maxURLs: s.cfg.MaxURLs, maxBytes: s.cfg.MaxBytes, flush: flush}
	for _, source := range sources {
		if source == nil {
			continue
		}
		if err := source(ctx, split.add); err != nil {
			return split.total, err
		}
	}
	if err := split.close(); err != nil {
		return split.total, err
	}

	return split.total, nil
}

// partPath returns where the nth file of a split sitemap at p goes:
// sitemap.xml becomes sitemap-1.xml beside it.
func partPath(p string, n int) string {
	ext := path.Ext(p)

	return fmt.Sprintf("%s-%d%s", strings.TrimSuffix(p, ext), n, ext)
}

// write writes the sitemap of sources to disk at p.
func (s *Sitemaps) write(ctx context.Context, disk *storage.Disk, p string, sources []Source) (Result, error) {
	var result Result
	var first []byte
	parts := 0
	put := func(n int, body []byte) error {
		parts = n
		if n == 1 {
			first = body

			return nil
		}
		if n == 2 {
			if err := disk.Put(ctx, partPath(p, 1), first); err != nil {
				return err
			}
			result.Files = append(result.Files, partPath(p, 1))
			first = nil
		}
		result.Files = append(result.Files, partPath(p, n))

		return disk.Put(ctx, partPath(p, n), body)
	}

	count, err := s.render(ctx, sources, put)
	result.URLs = count
	if err != nil {
		return result, err
	}

	keep := 0
	if parts == 1 {
		if err := disk.Put(ctx, p, first); err != nil {
			return result, err
		}
		result.Files = []string{p}
	} else {
		entries := make([]IndexEntry, 0, parts)
		for n := 1; n <= parts; n++ {
			link, err := s.partURL(ctx, disk, partPath(p, n))
			if err != nil {
				return result, err
			}
			entries = append(entries, IndexEntry{Loc: link})
		}
		index, err := renderIndex(s.cfg.URL, entries)
		if err != nil {
			return result, err
		}
		if err := disk.Put(ctx, p, index); err != nil {
			return result, err
		}
		result.Files = append([]string{p}, result.Files...)
		keep = parts
	}

	return result, deleteStale(ctx, disk, p, keep)
}

// deleteStale deletes the files of an earlier, larger split of p, past the
// first keep files.
func deleteStale(ctx context.Context, disk *storage.Disk, p string, keep int) error {
	for n := keep + 1; ; n++ {
		exists, err := disk.Exists(ctx, partPath(p, n))
		if err != nil || !exists {
			return err
		}
		if err := disk.Delete(ctx, partPath(p, n)); err != nil {
			return err
		}
	}
}

// partURL returns the public URL of the sitemap file at p on disk.
func (s *Sitemaps) partURL(ctx context.Context, disk *storage.Disk, p string) (string, error) {
	if s.cfg.PartURL != nil {
		return s.cfg.PartURL(ctx, p)
	}
	if link, err := disk.URL(ctx, p); err == nil {
		return link, nil
	}

	return absolute(s.cfg.URL, p), nil
}

// documents returns the sitemap served by the route: the sitemap (or the
// index) first, then each file of a split sitemap. It keeps them in the
// cache for CacheFor.
func (s *Sitemaps) documents(ctx context.Context) ([]string, error) {
	if s.cfg.CacheFor <= 0 {
		return s.build(ctx)
	}

	return cache.Remember(ctx, CacheKey, s.cfg.CacheFor, s.build)
}

// build renders the sitemap into memory for the route.
func (s *Sitemaps) build(ctx context.Context) ([]string, error) {
	var parts []string
	_, err := s.render(ctx, s.sources, func(_ int, body []byte) error {
		parts = append(parts, string(body))

		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(parts) == 1 {
		return parts, nil
	}

	entries := make([]IndexEntry, 0, len(parts))
	for n := range parts {
		entries = append(entries, IndexEntry{Loc: fmt.Sprintf("/sitemaps/sitemap-%d.xml", n+1)})
	}
	index, err := renderIndex(s.cfg.URL, entries)
	if err != nil {
		return nil, err
	}

	return append([]string{string(index)}, parts...), nil
}
