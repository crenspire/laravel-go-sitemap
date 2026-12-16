package sitemap

import (
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/web"
)

// Show answers GET /sitemap.xml with the sitemap, or with the sitemap index
// when the sitemap needs several files. SITEMAP_ROUTE registers it.
func (s *Sitemaps) Show(r *web.Request) *web.Response {
	documents, err := s.documents(r)
	if err != nil {
		return web.Fail(err)
	}

	return xmlResponse(documents[0])
}

// ShowFile answers GET /sitemaps/sitemap-N.xml with the Nth file of a
// sitemap that needs a sitemap index.
func (s *Sitemaps) ShowFile(r *web.Request) *web.Response {
	name := r.PathValue("file")
	number, ok := strings.CutPrefix(name, "sitemap-")
	number, xml := strings.CutSuffix(number, ".xml")
	n, err := strconv.Atoi(number)
	if !ok || !xml || err != nil || n < 1 {
		return web.Abort(http.StatusNotFound)
	}

	documents, err := s.documents(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(documents) == 1 || n >= len(documents) {
		return web.Abort(http.StatusNotFound)
	}

	return xmlResponse(documents[n])
}

func xmlResponse(document string) *web.Response {
	return web.Text(document).WithHeader("Content-Type", "application/xml; charset=utf-8")
}
