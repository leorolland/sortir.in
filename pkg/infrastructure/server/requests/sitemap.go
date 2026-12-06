package requests

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/pocketbase/pocketbase/core"
)

// SitemapChunkSize caps the URLs per events-N.xml chunk, comfortably under
// the sitemap protocol's 50k-URL/50MB ceiling (ADR 0013).
const SitemapChunkSize = 40000

// GetSitemap serves GET /sitemap.xml as a sitemapindex: the hand-built pages
// (pages.xml) plus one chunk file per SitemapChunkSize event URLs
// (events-N.xml, ADR 0013).
func GetSitemap(e *core.RequestEvent) error {
	eventRepository, ok := e.App.Store().Get("eventRepository").(application.EventRepository)
	if !ok {
		return e.Error(http.StatusInternalServerError, "event repository not found", nil)
	}

	// The chunked files list only the indexable URLs: events whose end is in
	// the future. Expired pages render noindex (ADR 0012) and must not be
	// listed in a sitemap — contradictory signals waste crawl budget.
	events, err := eventRepository.IDsEndingAfter(time.Now().UTC())
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to list events: %v", err), nil)
	}

	base := baseURL(e.Request)
	sitemaps := []sitemapRef{{Loc: base + "/sitemaps/pages.xml"}}
	for chunk := 1; chunk <= chunkCount(len(events)); chunk++ {
		sitemaps = append(sitemaps, sitemapRef{Loc: fmt.Sprintf("%s/sitemaps/events-%d.xml", base, chunk)})
	}

	payload, err := xml.Marshal(sitemapIndex{
		XMLNS:    "http://www.sitemaps.org/schemas/sitemap/0.9",
		Sitemaps: sitemaps,
	})
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to build sitemap: %v", err), nil)
	}

	e.Response.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, err = e.Response.Write([]byte(xml.Header + string(payload)))
	return err
}

// GetSitemapFile serves GET /sitemaps/{file}: the static pages urlset
// (pages.xml) or one chunk of the /e/ URLs (events-N.xml). The chunk number
// is parsed from the filename because a wildcard route segment cannot embed
// it in "events-{n}.xml".
func GetSitemapFile(e *core.RequestEvent) error {
	file := e.Request.PathValue("file")

	switch {
	case file == "pages.xml":
		return serveSitemapPages(e)
	case strings.HasPrefix(file, "events-") && strings.HasSuffix(file, ".xml"):
		chunk, err := strconv.Atoi(file[len("events-") : len(file)-len(".xml")])
		if err == nil {
			return serveSitemapEvents(e, chunk)
		}
	}

	return e.Error(http.StatusNotFound, "sitemap not found", nil)
}

// serveSitemapPages lists the hand-built pages: the home, the cities index
// and every city page (ADR 0013).
func serveSitemapPages(e *core.RequestEvent) error {
	eventRepository, ok := e.App.Store().Get("eventRepository").(application.EventRepository)
	if !ok {
		return e.Error(http.StatusInternalServerError, "event repository not found", nil)
	}

	cities, err := eventRepository.CitiesWithActiveEvents(time.Now())
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to list cities: %v", err), nil)
	}

	base := baseURL(e.Request)
	urls := []sitemapURL{
		{Loc: base + "/"},
		{Loc: base + "/villes/"},
		{Loc: base + "/a-propos/"},
	}
	for _, city := range cities {
		urls = append(urls, sitemapURL{Loc: base + "/villes/" + slugify(city.Name) + "/"})
	}

	return writeSitemapURLSet(e, urls)
}

// serveSitemapEvents lists the chunk-th slice of the /e/ URLs. The set,
// ordering (by id) and lastmod semantics are those of the former single-file
// sitemap (ADR 0012), only split into chunks (ADR 0013).
func serveSitemapEvents(e *core.RequestEvent, chunk int) error {
	eventRepository, ok := e.App.Store().Get("eventRepository").(application.EventRepository)
	if !ok {
		return e.Error(http.StatusInternalServerError, "event repository not found", nil)
	}

	events, err := eventRepository.IDsEndingAfter(time.Now().UTC())
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to list events: %v", err), nil)
	}

	first := (chunk - 1) * SitemapChunkSize
	if chunk < 1 || first >= len(events) {
		return e.Error(http.StatusNotFound, "sitemap not found", nil)
	}
	last := first + SitemapChunkSize
	if last > len(events) {
		last = len(events)
	}

	base := baseURL(e.Request)
	urls := make([]sitemapURL, 0, last-first)
	for _, event := range events[first:last] {
		urls = append(urls, sitemapURL{
			Loc:     base + "/e/" + event.ID,
			Lastmod: event.End.UTC().Format(time.RFC3339),
		})
	}

	return writeSitemapURLSet(e, urls)
}

func writeSitemapURLSet(e *core.RequestEvent, urls []sitemapURL) error {
	payload, err := xml.Marshal(sitemapURLSet{
		XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs:  urls,
	})
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to build sitemap: %v", err), nil)
	}

	e.Response.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, err = e.Response.Write([]byte(xml.Header + string(payload)))
	return err
}

// chunkCount returns how many events-N.xml chunks n event URLs require.
func chunkCount(n int) int {
	if n <= 0 {
		return 0
	}
	return (n + SitemapChunkSize - 1) / SitemapChunkSize
}

// baseURL returns the absolute scheme://host prefix for sitemap URLs, which
// the sitemap protocol requires. The reverse proxy's X-Forwarded-Proto wins
// over the connection's own TLS state.
func baseURL(r *http.Request) string {
	scheme := "http"
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	} else if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	Lastmod string `xml:"lastmod,omitempty"`
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	XMLNS   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapRef struct {
	Loc string `xml:"loc"`
}

type sitemapIndex struct {
	XMLName  xml.Name     `xml:"sitemapindex"`
	XMLNS    string       `xml:"xmlns,attr"`
	Sitemaps []sitemapRef `xml:"sitemap"`
}
