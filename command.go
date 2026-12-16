package sitemap

import (
	"context"
	"flag"
	"strings"

	"go.laravel.com/console"
)

// GenerateCommand is sitemap:generate, which writes the sitemap to
// SITEMAP_DISK at SITEMAP_PATH:
//
//	laravel sitemap:generate
//	laravel sitemap:generate --crawl
type GenerateCommand struct {
	sitemaps *Sitemaps
	crawl    bool
}

// Name returns sitemap:generate.
func (*GenerateCommand) Name() string { return "sitemap:generate" }

// Description describes the command.
func (*GenerateCommand) Description() string {
	return "Write the sitemap to its storage disk"
}

// Flags adds --crawl, which crawls the site even when SITEMAP_CRAWL is off.
func (g *GenerateCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&g.crawl, "crawl", false, "Also add the pages the crawler finds from the homepage")
}

// Run writes the sitemap.
func (g *GenerateCommand) Run(ctx context.Context, c *console.Console) error {
	var extra []Source
	if g.crawl && !g.sitemaps.cfg.Crawl {
		extra = append(extra, Crawl())
	}
	result, err := g.sitemaps.Generate(ctx, extra...)
	if err != nil {
		return err
	}

	c.Successf("Wrote %d URLs to %s.", result.URLs, strings.Join(result.Files, ", "))

	return nil
}
