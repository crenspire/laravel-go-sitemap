package sitemap_test

import (
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"github.com/crenspire/laravel-go-sitemap"
)

func page(body string) httpclienttest.Response {
	return httpclienttest.Text("<!DOCTYPE html><html><head></head><body>"+body+"</body></html>").
		WithHeader("Content-Type", "text/html; charset=utf-8")
}

func TestTheCrawlerAddsThePagesItFinds(t *testing.T) {
	client := newApp(t, nil, laraveltest.Env(map[string]string{"SITEMAP_CRAWL": "true"}))
	httpclienttest.New(client).
		Respond("example.com/robots.txt", httpclienttest.Text("User-agent: *\nDisallow: /admin\n")).
		Respond("example.com/about", page(`<a href="/team#people">Team</a> <a href="/about">Self</a>`)).
		Respond("example.com/team", page(`<a href="/deep">Deep</a>`)).
		Respond("example.com/deep", page(`Deep`)).
		Respond("example.com/secret", page(`<meta name="robots" content="noindex">`)).
		Respond("example.com/admin", page(`Admin`)).
		Respond("example.com/logo.png", httpclienttest.Text("png")).
		Respond("example.com", page(`
			<a href="/about">About</a>
			<a href="https://example.com/secret">Secret</a>
			<a href="/admin/users">Admin</a>
			<a href="/sponsored" rel="nofollow sponsored">Sponsor</a>
			<a href="https://other.example.org/">Elsewhere</a>
			<a href="mailto:hi@example.com">Mail</a>
			<img src="/logo.png"><a href="/logo.png">Logo</a>
		`)).
		PreventStrayRequests()

	client.Command("sitemap:generate").AssertSuccessful()

	xml := read(t, client, "sitemap.xml")
	assertContains(t, xml,
		"<loc>https://example.com/</loc>",
		"<loc>https://example.com/about</loc>",
		"<loc>https://example.com/team</loc>",
		"<loc>https://example.com/deep</loc>",
	)
	assertMissing(t, xml, "/secret", "/admin", "/sponsored", "other.example.org", "mailto:", "logo.png", "#people")
}

func TestTheCrawlerStopsAtItsDepthAndLimit(t *testing.T) {
	client := newApp(t, nil, laraveltest.Env(map[string]string{
		"SITEMAP_CRAWL":       "true",
		"SITEMAP_CRAWL_DEPTH": "1",
	}))
	httpclienttest.New(client).
		Respond("example.com/robots.txt", httpclienttest.Status(404)).
		Respond("example.com/one", page(`<a href="/two">Two</a>`)).
		Respond("example.com", page(`<a href="/one">One</a>`)).
		PreventStrayRequests()

	client.Command("sitemap:generate").AssertSuccessful()

	xml := read(t, client, "sitemap.xml")
	assertContains(t, xml, "<loc>https://example.com/one</loc>")
	assertMissing(t, xml, "/two")
}

func TestTheCrawlFlagCrawlsWhenTheSettingIsOff(t *testing.T) {
	client := newApp(t, func(cfg *sitemap.Config) {
		cfg.CrawlLimit = 1
	})
	fake := httpclienttest.New(client).
		Respond("example.com/robots.txt", httpclienttest.Status(404)).
		Respond("example.com", page(`<a href="/one">One</a>`))

	client.Command("sitemap:generate --crawl").AssertSuccessful().AssertErrorOutputContains("Wrote 1 URLs")

	fake.AssertSent(func(req *httpclienttest.Request) bool { return req.URL == "https://example.com/" })
	fake.AssertNotSent(func(req *httpclienttest.Request) bool { return req.URL == "https://example.com/one" })
}
