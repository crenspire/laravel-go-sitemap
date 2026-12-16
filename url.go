package sitemap

import "time"

// ChangeFrequency is how often the page at a URL is likely to change, the
// <changefreq> element of the sitemap protocol.
type ChangeFrequency string

// The change frequencies the sitemap protocol defines.
const (
	Always  ChangeFrequency = "always"
	Hourly  ChangeFrequency = "hourly"
	Daily   ChangeFrequency = "daily"
	Weekly  ChangeFrequency = "weekly"
	Monthly ChangeFrequency = "monthly"
	Yearly  ChangeFrequency = "yearly"
	Never   ChangeFrequency = "never"
)

// Alternate is a translation of a page, written as an
// <xhtml:link rel="alternate" hreflang="..."> element.
type Alternate struct {
	// Locale is the hreflang value, such as en, nl-BE, or x-default.
	Locale string
	// URL is the translated page's URL, absolute or relative to the sitemap's
	// base URL.
	URL string
}

// Image is an image on a page, written as an <image:image> element.
type Image struct {
	// URL is the image's URL, absolute or relative to the sitemap's base URL.
	URL string
	// Caption is the image's caption. Search engines may ignore it.
	Caption string
	// Title is the image's title. Search engines may ignore it.
	Title string
}

// URL is one <url> entry of a sitemap. Build one with [NewURL] and chain its
// setters:
//
//	sitemap.NewURL("/blog").
//		SetLastModified(post.UpdatedAt).
//		SetChangeFrequency(sitemap.Daily).
//		SetPriority(0.8)
type URL struct {
	// Loc is the page's URL. A relative path such as /about is joined to the
	// sitemap's base URL (SITEMAP_URL).
	Loc string
	// LastModified is when the page last changed. The zero time omits it.
	LastModified time.Time
	// ChangeFrequency is how often the page changes. Empty omits it.
	ChangeFrequency ChangeFrequency
	// Priority is the page's priority relative to the site's other pages,
	// from 0.1 to 1.0. Zero omits it.
	Priority float64
	// Alternates are the page's translations.
	Alternates []Alternate
	// Images are the page's images.
	Images []Image
}

// NewURL returns a URL entry for loc, an absolute URL or a path relative to
// the sitemap's base URL.
func NewURL(loc string) *URL {
	return &URL{Loc: loc}
}

// SetLastModified sets when the page last changed, and returns u.
func (u *URL) SetLastModified(t time.Time) *URL {
	u.LastModified = t

	return u
}

// SetChangeFrequency sets how often the page changes, and returns u.
func (u *URL) SetChangeFrequency(frequency ChangeFrequency) *URL {
	u.ChangeFrequency = frequency

	return u
}

// SetPriority sets the page's priority, from 0.1 to 1.0, and returns u.
// Values outside that range are clamped when the sitemap is written.
func (u *URL) SetPriority(priority float64) *URL {
	u.Priority = priority

	return u
}

// AddAlternate adds a translation of the page at url for locale (an hreflang
// value such as en or nl-BE), and returns u.
func (u *URL) AddAlternate(url, locale string) *URL {
	u.Alternates = append(u.Alternates, Alternate{Locale: locale, URL: url})

	return u
}

// AddImage adds an image on the page, and returns u.
func (u *URL) AddImage(image Image) *URL {
	u.Images = append(u.Images, image)

	return u
}
