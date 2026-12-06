package integration

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/leorolland/sortir.in/pkg/application/applicationtest"
	"github.com/pocketbase/pocketbase"
	"github.com/stretchr/testify/require"
)

// seedCityEvents seeds two Paris events, one Lyon event and one event without
// a city — pushed through PUT /api/events — and returns the record ids keyed
// by name.
func seedCityEvents(t *testing.T) (*pocketbase.PocketBase, map[string]string) {
	t.Helper()

	app := setupTestPocketBase(t)
	now := time.Now()

	events := applicationtest.MustValidateEvents(t, []application.Event{
		{
			Name:  "Paris concert",
			Begin: now.Add(24 * time.Hour),
			End:   now.Add(25 * time.Hour),
			Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522, City: "Paris"},
			Kind:  application.KindConcert,
		},
		{
			Name:  "Paris théâtre",
			Begin: now.Add(48 * time.Hour),
			End:   now.Add(49 * time.Hour),
			Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522, City: "Paris"},
			Kind:  application.KindTheater,
		},
		{
			Name:  "Lyon marché",
			Begin: now.Add(24 * time.Hour),
			End:   now.Add(30 * time.Hour),
			Loc:   application.EventLocation{Lat: 45.764, Lon: 4.8357, City: "Lyon"},
			Kind:  application.KindMarket,
		},
		{
			Name:  "Sans ville",
			Begin: now.Add(24 * time.Hour),
			End:   now.Add(25 * time.Hour),
			Loc:   application.EventLocation{Lat: 43.6047, Lon: 1.4442},
			Kind:  application.KindParty,
		},
	})

	return app, seedEvents(t, app, events)
}

func TestCitiesIndex(t *testing.T) {
	_, _ = seedCityEvents(t)

	resp := getWithoutRedirect(t, "/villes/")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Content-Type"), "text/html")

	body := readAllBody(t, resp)
	require.Contains(t, body, `<link rel="canonical" href="https://sortir.in/villes/">`)
	require.Contains(t, body, `<meta property="og:image" content="http://127.0.0.1:8035/og-default.png">`)
	require.Contains(t, body, `<meta property="og:url" content="http://127.0.0.1:8035/villes/">`)
	require.Contains(t, body, `<meta name="twitter:card" content="summary_large_image">`)
	// The index breadcrumb is Accueil → Villes, the current page unnamed URL.
	require.Contains(t, body, `"@type":"BreadcrumbList"`)
	require.Contains(t, body, `"name":"Accueil"`)
	require.Contains(t, body, `"name":"Villes"`)
	require.Contains(t, body, `/villes/paris/`)
	require.Contains(t, body, `/villes/lyon/`)
	require.Contains(t, body, "2 événements")
	require.Contains(t, body, "— 1 événement<")
	// Events without a city never surface on the index.
	require.NotContains(t, body, "Sans ville")
	require.NotContains(t, body, "/villes//")
}

func TestCitiesIndexEmpty(t *testing.T) {
	setupTestPocketBase(t)

	resp := getWithoutRedirect(t, "/villes/")
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body := readAllBody(t, resp)
	require.Contains(t, body, "Aucune ville avec des événements pour le moment.")
}

func TestCityPage(t *testing.T) {
	_, ids := seedCityEvents(t)

	resp := getWithoutRedirect(t, "/villes/paris/")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Content-Type"), "text/html")

	body := readAllBody(t, resp)
	require.Contains(t, body, "<title>Événements à Paris — sortir.in</title>")
	require.Contains(t, body, `<link rel="canonical" href="https://sortir.in/villes/paris/">`)
	require.Contains(t, body, `<meta property="og:title" content="Événements à Paris — sortir.in">`)
	require.Contains(t, body, `<meta property="og:type" content="website">`)
	// No seeded event carries an image: the preview falls back to the site
	// default, resolved against the request's base URL.
	require.Contains(t, body, `<meta property="og:image" content="http://127.0.0.1:8035/og-default.png">`)
	require.Contains(t, body, `<meta property="og:url" content="http://127.0.0.1:8035/villes/paris/">`)
	require.Contains(t, body, `<script type="application/ld+json">`)
	require.Contains(t, body, `"@type":"ItemList"`)
	require.Contains(t, body, `"@type":"BreadcrumbList"`)
	// The hub breadcrumb: Accueil → Villes → <Ville>.
	require.Contains(t, body, `"item":"http://127.0.0.1:8035/villes/"`)
	require.Contains(t, body, `"name":"Paris"`)
	require.Contains(t, body, `"name":"Paris concert"`)
	// Every listed event links to its /e/<id> page.
	require.Contains(t, body, "https://sortir.in/e/"+ids["Paris concert"])
	require.Contains(t, body, "/e/"+ids["Paris théâtre"])
	// Other cities' and cityless events stay off the page.
	require.NotContains(t, body, "Lyon marché")
	require.NotContains(t, body, "Sans ville")
	// The map link centers on the first event's pin.
	require.Contains(t, body, "/map/?pin=48.8566,2.3522&amp;range=two_weeks")
	require.Contains(t, body, "Voir sur la carte")
	require.Contains(t, body, `/villes/`)
}

func TestCityPageMissingTrailingSlashRedirects(t *testing.T) {
	_, _ = seedCityEvents(t)

	resp := getWithoutRedirect(t, "/villes/paris")
	require.Equal(t, http.StatusMovedPermanently, resp.StatusCode)
	require.Equal(t, "/villes/paris/", resp.Header.Get("Location"))
}

func TestCityPageUnknownSlugRedirectsToIndex(t *testing.T) {
	_, _ = seedCityEvents(t)

	resp := getWithoutRedirect(t, "/villes/unknown-city/")
	require.Equal(t, http.StatusMovedPermanently, resp.StatusCode)
	require.Equal(t, "/villes/", resp.Header.Get("Location"))
}

func TestEventPageLinksToCityPage(t *testing.T) {
	_, ids := seedCityEvents(t)

	resp := getWithoutRedirect(t, "/e/"+ids["Paris concert"])
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body := readAllBody(t, resp)
	require.Contains(t, body, `href="/villes/paris/"`)
	require.Contains(t, body, "Tous les événements à Paris")

	// An event without a city keeps the plain footer.
	resp = getWithoutRedirect(t, "/e/"+ids["Sans ville"])
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body = readAllBody(t, resp)
	require.NotContains(t, body, "/villes/")
}

func TestSitemapListsCityPages(t *testing.T) {
	_, _ = seedCityEvents(t)

	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/sitemaps/pages.xml", PORT))
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Content-Type"), "application/xml")

	body := readAllBody(t, resp)
	require.Contains(t, body, "<loc>http://127.0.0.1:8035/</loc>")
	require.Contains(t, body, "<loc>http://127.0.0.1:8035/villes/</loc>")
	require.Contains(t, body, "<loc>http://127.0.0.1:8035/villes/paris/</loc>")
	require.Contains(t, body, "<loc>http://127.0.0.1:8035/villes/lyon/</loc>")
}
