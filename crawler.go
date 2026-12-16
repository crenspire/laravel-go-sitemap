package sitemap

import (
	"bytes"
	"context"
	"log/slog"
	"mime"
	"net/url"
	"path"
	"strings"
	"time"

	"go.laravel.com/httpclient"
	"golang.org/x/net/html"
)

// skippedExtensions are file types the crawler doesn't fetch, since they
// aren't pages.
var skippedExtensions = map[string]bool{
	".css": true, ".js": true, ".json": true, ".xml": true, ".txt": true,
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true, ".ico": true, ".avif": true,
	".pdf": true, ".zip": true, ".gz": true, ".mp3": true, ".mp4": true, ".webm": true, ".woff": true, ".woff2": true,
}

// Crawl returns a [Source] that crawls the site from the homepage of the
// sitemap's base URL and adds every page it reaches, following links on the
// same host up to CrawlDepth links deep and adding at most CrawlLimit pages.
// With CrawlRobots on, it skips paths that robots.txt disallows, pages with a
// noindex robots meta tag, and links marked rel="nofollow". SITEMAP_CRAWL
// adds it to the configured sources.
//
// The crawler sends its requests with Laravel's HTTP client, so tests fake
// them with httpclienttest. A page that fails to load is skipped and logged.
func Crawl() Source {
	return func(ctx context.Context, add func(u *URL) error) error {
		return newCrawler(From(ctx).cfg).run(ctx, add)
	}
}

type crawler struct {
	cfg    Config
	client *httpclient.Client
	host   string
	robots *robots
}

type crawlItem struct {
	link  string
	depth int
}

func newCrawler(cfg Config) *crawler {
	return &crawler{
		cfg:    cfg,
		client: httpclient.Timeout(15 * time.Second).UserAgent(cfg.UserAgent),
	}
}

func (c *crawler) run(ctx context.Context, add func(u *URL) error) error {
	start, err := url.Parse(c.cfg.URL + "/")
	if err != nil {
		return err
	}
	c.host = start.Host
	if c.cfg.CrawlRobots {
		c.robots = c.loadRobots(ctx, start)
	}

	queue := []crawlItem{{link: start.String()}}
	seen := map[string]bool{start.String(): true}
	added := 0
	for len(queue) > 0 && added < c.cfg.CrawlLimit {
		item := queue[0]
		queue = queue[1:]

		page, ok := c.fetch(ctx, item.link)
		if !ok {
			continue
		}
		if !page.noindex {
			if err := add(NewURL(item.link)); err != nil {
				return err
			}
			added++
		}
		if page.nofollow || item.depth >= c.cfg.CrawlDepth {
			continue
		}
		for _, link := range page.links {
			if !seen[link] {
				seen[link] = true
				queue = append(queue, crawlItem{link: link, depth: item.depth + 1})
			}
		}
	}

	return nil
}

// loadRobots fetches and parses the site's robots.txt. A missing or failing
// robots.txt allows everything.
func (c *crawler) loadRobots(ctx context.Context, start *url.URL) *robots {
	link := url.URL{Scheme: start.Scheme, Host: start.Host, Path: "/robots.txt"}
	res, err := c.client.Get(ctx, link.String())
	if err != nil || !res.Successful() {
		return nil
	}

	return parseRobots(res.Text(), c.cfg.UserAgent)
}

// crawledPage is what the crawler learned from one page.
type crawledPage struct {
	links    []string
	noindex  bool
	nofollow bool
}

// fetch loads the page at link, and reports whether it is an HTML page on
// the crawled host that robots.txt allows.
func (c *crawler) fetch(ctx context.Context, link string) (crawledPage, bool) {
	parsed, err := url.Parse(link)
	if err != nil || !c.robots.allowed(parsed.RequestURI()) {
		return crawledPage{}, false
	}
	res, err := c.client.Get(ctx, link)
	if err != nil {
		slog.WarnContext(ctx, "The sitemap crawler couldn't load a page.", "url", link, "error", err)

		return crawledPage{}, false
	}
	if !res.Successful() {
		return crawledPage{}, false
	}
	if res.URL != nil && res.URL.Host != c.host {
		return crawledPage{}, false
	}
	if mediaType, _, err := mime.ParseMediaType(res.Header.Get("Content-Type")); err == nil && mediaType != "text/html" {
		return crawledPage{}, false
	}
	if c.cfg.CrawlRobots && strings.Contains(strings.ToLower(res.Header.Get("X-Robots-Tag")), "noindex") {
		return crawledPage{noindex: true}, true
	}

	base := parsed
	if res.URL != nil {
		base = res.URL
	}

	return c.parse(res.Body, base), true
}

// parse reads a page's links and robots meta tag.
func (c *crawler) parse(body []byte, base *url.URL) crawledPage {
	var page crawledPage
	var hrefs []string
	tokens := html.NewTokenizer(bytes.NewReader(body))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		token := tokens.Token()
		attrs := map[string]string{}
		for _, attr := range token.Attr {
			attrs[strings.ToLower(attr.Key)] = attr.Val
		}
		switch token.Data {
		case "base":
			if href, err := base.Parse(attrs["href"]); err == nil && attrs["href"] != "" {
				base = href
			}
		case "meta":
			if c.cfg.CrawlRobots && strings.EqualFold(attrs["name"], "robots") {
				content := strings.ToLower(attrs["content"])
				page.noindex = page.noindex || strings.Contains(content, "noindex") || strings.Contains(content, "none")
				page.nofollow = page.nofollow || strings.Contains(content, "nofollow") || strings.Contains(content, "none")
			}
		case "a":
			if c.cfg.CrawlRobots && strings.Contains(strings.ToLower(attrs["rel"]), "nofollow") {
				continue
			}
			if href, ok := attrs["href"]; ok {
				hrefs = append(hrefs, href)
			}
		}
	}

	for _, href := range hrefs {
		if link, ok := c.normalize(base, href); ok {
			page.links = append(page.links, link)
		}
	}

	return page
}

// normalize resolves href against base and reports whether it is a page on
// the crawled host, without its fragment.
func (c *crawler) normalize(base *url.URL, href string) (string, bool) {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") {
		return "", false
	}
	link, err := base.Parse(href)
	if err != nil || (link.Scheme != "http" && link.Scheme != "https") || link.Host != c.host {
		return "", false
	}
	if skippedExtensions[strings.ToLower(path.Ext(link.Path))] {
		return "", false
	}
	link.Fragment, link.RawFragment = "", ""
	if link.Path == "" {
		link.Path = "/"
	}

	return link.String(), true
}
