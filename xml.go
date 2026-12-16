package sitemap

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Limits of the sitemap protocol for one sitemap file. A sitemap with more
// URLs, or a larger file, is split into several files under a sitemap index.
const (
	// MaxURLs is the most <url> entries one sitemap file may hold.
	MaxURLs = 50_000
	// MaxBytes is the largest one uncompressed sitemap file may be (50 MiB).
	MaxBytes = 50 << 20
)

// ErrTooLarge is returned by [Sitemap.Render] when the sitemap needs more than
// one file. Write it with [Sitemap.WriteToDisk] instead, which splits it.
var ErrTooLarge = errors.New("sitemap: the sitemap exceeds 50,000 URLs or 50 MiB, so it needs a sitemap index: write it with WriteToDisk")

const (
	xmlHeader  = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"
	urlsetOpen = `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"` +
		` xmlns:xhtml="http://www.w3.org/1999/xhtml"` +
		` xmlns:image="http://www.google.com/schemas/sitemap-image/1.1">` + "\n"
	urlsetClose = "</urlset>\n"
	indexOpen   = `<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n"
	indexClose  = "</sitemapindex>\n"
)

type xmlURL struct {
	XMLName    xml.Name   `xml:"url"`
	Loc        string     `xml:"loc"`
	LastMod    string     `xml:"lastmod,omitempty"`
	ChangeFreq string     `xml:"changefreq,omitempty"`
	Priority   string     `xml:"priority,omitempty"`
	Links      []xmlLink  `xml:"xhtml:link"`
	Images     []xmlImage `xml:"image:image"`
}

type xmlLink struct {
	Rel      string `xml:"rel,attr"`
	Hreflang string `xml:"hreflang,attr"`
	Href     string `xml:"href,attr"`
}

type xmlImage struct {
	Loc     string `xml:"image:loc"`
	Caption string `xml:"image:caption,omitempty"`
	Title   string `xml:"image:title,omitempty"`
}

type xmlSitemap struct {
	XMLName xml.Name `xml:"sitemap"`
	Loc     string   `xml:"loc"`
	LastMod string   `xml:"lastmod,omitempty"`
}

// absolute returns loc joined to base unless loc is already absolute.
func absolute(base, loc string) string {
	if link, err := url.Parse(loc); err == nil && link.Scheme != "" {
		return loc
	}

	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(loc, "/")
}

func lastmod(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.Format(time.RFC3339)
}

// encodeURL returns the <url> element for u, with relative URLs joined to
// base.
func encodeURL(base string, u *URL) ([]byte, error) {
	if strings.TrimSpace(u.Loc) == "" {
		return nil, errors.New("sitemap: a URL entry has an empty Loc")
	}
	entry := xmlURL{
		Loc:        absolute(base, u.Loc),
		LastMod:    lastmod(u.LastModified),
		ChangeFreq: string(u.ChangeFrequency),
	}
	if u.Priority > 0 {
		entry.Priority = strconv.FormatFloat(min(max(u.Priority, 0.0), 1.0), 'f', 1, 64)
	}
	for _, alternate := range u.Alternates {
		entry.Links = append(entry.Links, xmlLink{Rel: "alternate", Hreflang: alternate.Locale, Href: absolute(base, alternate.URL)})
	}
	for _, image := range u.Images {
		entry.Images = append(entry.Images, xmlImage{Loc: absolute(base, image.URL), Caption: image.Caption, Title: image.Title})
	}

	var buf bytes.Buffer
	if err := xml.NewEncoder(&buf).Encode(entry); err != nil {
		return nil, fmt.Errorf("sitemap: encoding %s: %w", u.Loc, err)
	}
	buf.WriteByte('\n')

	return buf.Bytes(), nil
}

// IndexEntry is one <sitemap> entry of a sitemap index.
type IndexEntry struct {
	// Loc is the sitemap file's URL, absolute or relative to the base URL.
	Loc string
	// LastModified is when the file last changed. The zero time omits it.
	LastModified time.Time
}

// renderIndex returns a <sitemapindex> document listing entries.
func renderIndex(base string, entries []IndexEntry) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(xmlHeader)
	buf.WriteString(indexOpen)
	for _, entry := range entries {
		element := xmlSitemap{Loc: absolute(base, entry.Loc), LastMod: lastmod(entry.LastModified)}
		if err := xml.NewEncoder(&buf).Encode(element); err != nil {
			return nil, fmt.Errorf("sitemap: encoding the index entry %s: %w", entry.Loc, err)
		}
		buf.WriteByte('\n')
	}
	buf.WriteString(indexClose)

	return buf.Bytes(), nil
}

// splitter streams URL entries into sitemap files of at most maxURLs entries
// and maxBytes bytes, handing each finished file to flush with its 1-based
// number.
type splitter struct {
	base     string
	maxURLs  int
	maxBytes int
	flush    func(part int, body []byte) error

	buf   bytes.Buffer
	count int
	parts int
	total int
}

// add appends u to the current file, finishing it first when u doesn't fit.
func (s *splitter) add(u *URL) error {
	entry, err := encodeURL(s.base, u)
	if err != nil {
		return err
	}
	overhead := len(xmlHeader) + len(urlsetOpen) + len(urlsetClose)
	if overhead+len(entry) > s.maxBytes {
		return fmt.Errorf("sitemap: the entry for %s alone is larger than a sitemap file may be", u.Loc)
	}
	if s.count > 0 && (s.count >= s.maxURLs || s.buf.Len()+len(entry)+len(urlsetClose) > s.maxBytes) {
		if err := s.finish(); err != nil {
			return err
		}
	}
	if s.count == 0 {
		s.buf.WriteString(xmlHeader)
		s.buf.WriteString(urlsetOpen)
	}
	s.buf.Write(entry)
	s.count++
	s.total++

	return nil
}

// finish closes the current file and hands it to flush.
func (s *splitter) finish() error {
	if s.count == 0 {
		s.buf.WriteString(xmlHeader)
		s.buf.WriteString(urlsetOpen)
	}
	s.buf.WriteString(urlsetClose)
	s.parts++
	body := bytes.Clone(s.buf.Bytes())
	s.buf.Reset()
	s.count = 0

	return s.flush(s.parts, body)
}

// close finishes the last file. A sitemap without URLs still gets one empty
// file.
func (s *splitter) close() error {
	if s.count > 0 || s.parts == 0 {
		return s.finish()
	}

	return nil
}
