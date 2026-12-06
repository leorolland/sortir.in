package integration

import (
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/leorolland/sortir.in/pkg/application/applicationtest"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/tools/types"
	"github.com/stretchr/testify/require"
)

// getWithoutRedirect performs a GET and returns the raw response, without
// following redirects.
func getWithoutRedirect(t *testing.T, path string) *http.Response {
	t.Helper()

	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d%s", PORT, path))
	require.NoError(t, err)
	return resp
}

func readAllBody(t *testing.T, resp *http.Response) string {
	t.Helper()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	return string(body)
}

// seedEvents pushes the events through PUT /api/events and returns their
// record ids, keyed by name.
func seedEvents(t *testing.T, app *pocketbase.PocketBase, events []application.Event) map[string]string {
	t.Helper()

	resp, err := putEvents(t, events)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	records, err := app.FindAllRecords("events")
	require.NoError(t, err)
	require.Len(t, records, len(events))

	ids := make(map[string]string, len(records))
	for _, record := range records {
		ids[record.GetString("name")] = record.Id
	}
	require.Len(t, ids, len(events))

	return ids
}

func TestEventPage(t *testing.T) {
	price := 12.5
	currency := "EUR"
	now := time.Now()

	newEvent := func() application.Event {
		return application.Event{
			Name:  "Fête de la musique",
			Begin: now.Add(24 * time.Hour),
			End:   now.Add(27 * time.Hour),
			Loc: application.EventLocation{
				Lat: 48.8566,
				Lon: 2.3522,
			},
			Place:         "Place de la République",
			Address:       "Place de la République, 75011 Paris",
			Price:         &price,
			PriceCurrency: &currency,
			Source:        "https://example.com",
			Img:           "https://example.com/image.jpg",
			Kind:          application.KindConcert,
		}
	}

	t.Run("known event renders name, JSON-LD and map link", func(t *testing.T) {
		app := setupTestPocketBase(t)
		ids := seedEvents(t, app, applicationtest.MustValidateEvents(t, []application.Event{newEvent()}))

		resp := getWithoutRedirect(t, "/e/"+ids["Fête de la musique"])
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Header.Get("Content-Type"), "text/html")

		body := readAllBody(t, resp)
		require.Contains(t, body, "«Fête de la musique» — sortir.in")
		require.Contains(t, body, "Fête de la musique")
		require.Contains(t, body, "Place de la République")
		require.Contains(t, body, `<script type="application/ld+json">`)
		require.Contains(t, body, `"@type":"Event"`)
		require.Contains(t, body, "GeoCoordinates")
		require.Contains(t, body, `"price":12.5`)
		require.Contains(t, body, `"priceCurrency":"EUR"`)
		require.Contains(t, body, `"startDate":"`)
		require.Contains(t, body, `"endDate":"`)
		require.Contains(t, body, "/map/?pin=48.8566,2.3522&amp;range=two_weeks")
		require.Contains(t, body, "Trouver d'autres sorties à proximité")
		require.Contains(t, body, "range=this_week&amp;quoi=tout")
		require.Contains(t, body, "Voir sur la carte")
		require.Contains(t, body, "Prix&nbsp;: 12,5 €")
		require.NotContains(t, body, "noindex")
		require.NotContains(t, body, "Cet événement est terminé")
	})

	t.Run("event with an image previews with it and carries a breadcrumb", func(t *testing.T) {
		app := setupTestPocketBase(t)
		ids := seedEvents(t, app, applicationtest.MustValidateEvents(t, []application.Event{newEvent()}))

		resp := getWithoutRedirect(t, "/e/"+ids["Fête de la musique"])
		require.Equal(t, http.StatusOK, resp.StatusCode)

		body := readAllBody(t, resp)
		// The source image is absolute: it is used as the preview as-is.
		require.Contains(t, body, `<meta property="og:image" content="https://example.com/image.jpg">`)
		require.Contains(t, body, `<meta property="og:type" content="article">`)
		require.Contains(t, body, `<meta property="og:site_name" content="sortir.in">`)
		require.Contains(t, body, `<meta property="og:title" content="«Fête de la musique» — sortir.in">`)
		require.Contains(t, body, `<meta property="og:locale" content="fr_FR">`)
		require.Contains(t, body, `<meta property="og:url" content="http://127.0.0.1:8035/e/`+ids["Fête de la musique"]+`">`)
		require.Contains(t, body, `<meta name="twitter:card" content="summary_large_image">`)
		// The event has no city: Accueil → <Event>.
		require.Contains(t, body, `"@type":"BreadcrumbList"`)
		require.Contains(t, body, `"name":"Accueil"`)
		require.Contains(t, body, `"name":"Fête de la musique"`)
	})

	t.Run("event without image falls back to og-default and cities breadcrumb", func(t *testing.T) {
		app := setupTestPocketBase(t)
		event := application.Event{
			Name:  "Soirée sans visuel",
			Begin: time.Now().Add(24 * time.Hour),
			End:   time.Now().Add(26 * time.Hour),
			Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522, City: "Paris"},
			Kind:  application.KindParty,
		}
		ids := seedEvents(t, app, applicationtest.MustValidateEvents(t, []application.Event{event}))

		resp := getWithoutRedirect(t, "/e/"+ids["Soirée sans visuel"])
		require.Equal(t, http.StatusOK, resp.StatusCode)

		body := readAllBody(t, resp)
		require.Contains(t, body, `<meta property="og:image" content="http://127.0.0.1:8035/og-default.png">`)
		// With a city: Accueil → Villes → <Ville> → <Event>.
		require.Contains(t, body, `"name":"Villes"`)
		require.Contains(t, body, `"name":"Paris"`)
		require.Contains(t, body, `"item":"http://127.0.0.1:8035/villes/paris/"`)
	})

	t.Run("unknown id serves a 410 gone page", func(t *testing.T) {
		setupTestPocketBase(t)

		resp := getWithoutRedirect(t, "/e/doesnotexist")
		require.Equal(t, http.StatusGone, resp.StatusCode)
		require.Contains(t, readAllBody(t, resp), "Cet événement n'est plus disponible")
	})

	t.Run("expired event renders a noindex terminated banner", func(t *testing.T) {
		app := setupTestPocketBase(t)
		ids := seedEvents(t, app, applicationtest.MustValidateEvents(t, []application.Event{newEvent()}))

		// Bypass IsValid by rewriting the end date once the event is stored.
		records, err := app.FindAllRecords("events")
		require.NoError(t, err)
		for _, record := range records {
			record.Set("end", types.NowDateTime().Add(-24*time.Hour))
			require.NoError(t, app.Save(record))
		}

		resp := getWithoutRedirect(t, "/e/"+ids["Fête de la musique"])
		require.Equal(t, http.StatusOK, resp.StatusCode)

		body := readAllBody(t, resp)
		require.Contains(t, body, `<meta name="robots" content="noindex">`)
		require.Contains(t, body, "Cet événement est terminé")
	})
}

func TestSitemap(t *testing.T) {
	app := setupTestPocketBase(t)

	now := time.Now()
	events := applicationtest.MustValidateEvents(t, []application.Event{
		{
			Name:  "Event in sitemap",
			Begin: now.Add(24 * time.Hour),
			End:   now.Add(25 * time.Hour),
			Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522},
			Kind:  application.KindConcert,
		},
		{
			Name:  "Event expired since yesterday",
			Begin: now.Add(-1 * time.Hour),
			End:   now.Add(1 * time.Hour),
			Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522},
			Kind:  application.KindConcert,
		},
	})

	ids := seedEvents(t, app, events)

	// Bypass IsValid for the second event by rewriting its end date once
	// stored: it stays reachable (retention window) and must still be listed.
	records, err := app.FindAllRecords("events")
	require.NoError(t, err)
	for _, record := range records {
		if record.GetString("name") != "Event expired since yesterday" {
			continue
		}
		record.Set("end", types.NowDateTime().Add(-24*time.Hour))
		require.NoError(t, app.Save(record))
	}

	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/sitemap.xml", PORT))
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Content-Type"), "application/xml")

	// /sitemap.xml is a sitemapindex pointing at the pages urlset and the
	// event chunks (ADR 0013) — it no longer lists the /e/ URLs itself.
	body := readAllBody(t, resp)
	require.Contains(t, body, `<?xml version="1.0" encoding="UTF-8"?>`)
	require.Contains(t, body, `xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"`)
	require.Contains(t, body, "<sitemapindex")
	require.Contains(t, body, "<loc>http://127.0.0.1:8035/sitemaps/pages.xml</loc>")
	require.Contains(t, body, "<loc>http://127.0.0.1:8035/sitemaps/events-1.xml</loc>")
	require.NotContains(t, body, "<urlset")
	require.NotContains(t, body, "<loc>http://127.0.0.1:8035/e/")

	resp, err = http.Get(fmt.Sprintf("http://127.0.0.1:%d/sitemaps/pages.xml", PORT))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	pagesBody := readAllBody(t, resp)
	require.Contains(t, pagesBody, "<urlset")
	require.Contains(t, pagesBody, "<loc>http://127.0.0.1:8035/</loc>")
	require.Contains(t, pagesBody, "<loc>http://127.0.0.1:8035/villes/</loc>")

	resp, err = http.Get(fmt.Sprintf("http://127.0.0.1:%d/sitemaps/events-1.xml", PORT))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	eventsBody := readAllBody(t, resp)
	require.Contains(t, eventsBody, "<urlset")
	require.Contains(t, eventsBody, "<loc>http://127.0.0.1:8035/e/"+ids["Event in sitemap"]+"</loc>")
	// Expired-but-retained events are noindex (ADR 0012): they must not be
	// listed in the sitemap, only indexable (live) event URLs belong there.
	require.NotContains(t, eventsBody, "<loc>http://127.0.0.1:8035/e/"+ids["Event expired since yesterday"]+"</loc>")
	require.Contains(t, eventsBody, "<lastmod>")

	// A chunk beyond the data range is a 404, not an empty urlset.
	resp, err = http.Get(fmt.Sprintf("http://127.0.0.1:%d/sitemaps/events-2.xml", PORT))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}
