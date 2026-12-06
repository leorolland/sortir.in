package requests

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/leorolland/sortir.in/pkg/infrastructure/server/templates"
	"github.com/stretchr/testify/require"
)

func TestBuildEventPageData(t *testing.T) {
	price := 12.5
	currency := "EUR"

	event := application.Event{
		Name:          "Fête de la musique",
		Kind:          application.KindConcert,
		Begin:         time.Date(2026, 12, 5, 20, 30, 0, 0, time.UTC),
		End:           time.Date(2026, 12, 5, 23, 0, 0, 0, time.UTC),
		Loc:           application.EventLocation{Lat: 48.8566, Lon: 2.3522, City: "Paris"},
		Place:         "Le Tabou",
		Price:         &price,
		PriceCurrency: &currency,
		Img:           "https://example.com/image.jpg",
		Source:        "https://example.com/source",
	}

	data, err := buildEventPageData(event, false, "https://sortir.in", "evt123")
	require.NoError(t, err)

	require.Equal(t, "«Fête de la musique» — sortir.in", data.Title)
	require.Equal(t, "Concert", data.KindLabel)
	require.Equal(t, "/map/?pin=48.8566,2.3522&range=two_weeks", data.MapURL)
	// The nearby door opens the map on the event's city, this week, every
	// kind visible
	require.Equal(t,
		"/map/?lat=48.8566&lng=2.3522&z=12&ou=Paris@48.8566,2.3522&range=this_week&quoi=tout",
		data.NearbyURL)
	require.Equal(t, "https://example.com/source", data.SourceURL)
	require.Equal(t, "12,5 €", data.Price)
	require.NotEmpty(t, data.Description)
	require.NotEmpty(t, data.When)
	require.Equal(t, "https://sortir.in/e/evt123", data.OGURL)
	require.Equal(t, "https://example.com/image.jpg", data.OGImage)

	var ld map[string]any
	require.NoError(t, json.Unmarshal([]byte(data.JSONLD), &ld))
	require.Equal(t, "Event", ld["@type"])
	require.Equal(t, "Fête de la musique", ld["name"])
	require.Equal(t, "https://schema.org/EventScheduled", ld["eventStatus"])

	location := ld["location"].(map[string]any)
	require.Equal(t, "Le Tabou", location["name"])
	geo := location["geo"].(map[string]any)
	require.Equal(t, 48.8566, geo["latitude"])
	require.Equal(t, 2.3522, geo["longitude"])

	offers := ld["offers"].(map[string]any)
	require.Equal(t, 12.5, offers["price"])
	require.Equal(t, "EUR", offers["priceCurrency"])

	// startDate and endDate carry the Europe/Paris offset (UTC+1 in December).
	require.Equal(t, "2026-12-05T21:30:00+01:00", ld["startDate"])
	require.Equal(t, "2026-12-06T00:00:00+01:00", ld["endDate"])

	// The event has a city: Accueil → Villes → <Ville> → <Event>, with
	// absolute URLs and no URL on the current page (the last crumb).
	var crumbs map[string]any
	require.NoError(t, json.Unmarshal([]byte(data.BreadcrumbJSON), &crumbs))
	require.Equal(t, "BreadcrumbList", crumbs["@type"])

	items, ok := crumbs["itemListElement"].([]any)
	require.True(t, ok)
	require.Len(t, items, 4)

	first, ok := items[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Accueil", first["name"])
	require.Equal(t, "https://sortir.in/", first["item"])
	second, ok := items[1].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Villes", second["name"])
	require.Equal(t, "https://sortir.in/villes/", second["item"])
	third, ok := items[2].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Paris", third["name"])
	require.Equal(t, "https://sortir.in/villes/paris/", third["item"])
	last, ok := items[3].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Fête de la musique", last["name"])
	require.NotContains(t, last, "item")
}

// An event beginning beyond the two-weeks window opens the map on its own
// day via the `date` param — the deep link must never hide the event it
// advertises.
func TestBuildMapURLOpensFarEventsOnTheirDay(t *testing.T) {
	far := application.EventLocation{Lat: 48.8566, Lon: 2.3522}
	begin := time.Now().Add(20 * 24 * time.Hour)
	want := "/map/?pin=48.8566,2.3522&date=" + begin.In(parisLocation).Add(-3*time.Hour).Format("2006-01-02")
	require.Equal(t, want, buildMapURL(far, begin))

	// 23h30 UTC in January is 00h30 in Paris: the -3h fold puts a night
	// event on the previous Paris day (ADR 0001)
	night := time.Date(2027, 1, 20, 23, 30, 0, 0, time.UTC)
	require.Equal(t, "/map/?pin=48.8566,2.3522&date=2027-01-20", buildMapURL(far, night))
}

func TestBuildEventPageDataOptionals(t *testing.T) {
	event := application.Event{
		Name:  "Événement sans rien",
		Kind:  application.KindUnknown,
		Begin: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC),
	}

	data, err := buildEventPageData(event, false, "https://sortir.in", "abc")
	require.NoError(t, err)

	require.Equal(t, "Événement", data.KindLabel)
	require.Empty(t, data.MapURL)
	require.Empty(t, data.Price)
	require.Empty(t, data.Image)
	require.Equal(t, "https://sortir.in/e/abc", data.OGURL)
	// Without a source image the preview falls back to the site default.
	require.Equal(t, "https://sortir.in/og-default.png", data.OGImage)
	require.Contains(t, data.When, "du")
	require.Contains(t, data.When, "au")

	var ld map[string]any
	require.NoError(t, json.Unmarshal([]byte(data.JSONLD), &ld))
	require.NotContains(t, ld, "location")
	require.NotContains(t, ld, "offers")
	require.NotContains(t, ld, "image")

	// Without a city the breadcrumb is just Accueil → <Event>.
	var crumbs map[string]any
	require.NoError(t, json.Unmarshal([]byte(data.BreadcrumbJSON), &crumbs))
	items, ok := crumbs["itemListElement"].([]any)
	require.True(t, ok)
	require.Len(t, items, 2)

	first, ok := items[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Accueil", first["name"])
	last, ok := items[1].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Événement sans rien", last["name"])
	require.NotContains(t, last, "item")
}

// TestEventTemplateInjection renders the page with markup in the name: both
// JSON-LD payloads (Event and BreadcrumbList) must stay valid JSON with
// escaped markup, unable to break out of their <script> tags.
func TestEventTemplateInjection(t *testing.T) {
	name := `</script><script>alert(1)</script>`
	event := application.Event{
		Name:  name,
		Kind:  application.KindConcert,
		Begin: time.Date(2026, 12, 5, 20, 30, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 5, 23, 0, 0, 0, time.UTC),
	}

	data, err := buildEventPageData(event, true, "https://sortir.in", "abc")
	require.NoError(t, err)

	require.NotContains(t, string(data.JSONLD), "</script>")
	require.NotContains(t, string(data.BreadcrumbJSON), "</script>")

	var page strings.Builder
	require.NoError(t, templates.Event.Execute(&page, data))

	// One closing tag per ld+json script: the Event payload and the
	// BreadcrumbList.
	require.Equal(t, 2, strings.Count(page.String(), "</script>"))
	require.Contains(t, page.String(), `<meta name="robots" content="noindex">`)

	var ld map[string]any
	require.NoError(t, json.Unmarshal([]byte(data.JSONLD), &ld))
	require.Equal(t, name, ld["name"])

	var crumbs map[string]any
	require.NoError(t, json.Unmarshal([]byte(data.BreadcrumbJSON), &crumbs))
	items, ok := crumbs["itemListElement"].([]any)
	require.True(t, ok)
	last, ok := items[len(items)-1].(map[string]any)
	require.True(t, ok)
	require.Equal(t, name, last["name"])
}
