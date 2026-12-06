package requests

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/stretchr/testify/require"
)

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Paris":                     "paris",
		"Châteauroux":               "chateauroux",
		"Nîmes":                     "nimes",
		"Val-d'Oise":                "val-d-oise",
		"Saint-Denis":               "saint-denis",
		"Aix-en-Provence":           "aix-en-provence",
		"Œuilly":                    "oeuilly",
		"Alpes-Maritimes (06)":      "alpes-maritimes-06",
		"  Boulogne-Billancourt  ":  "boulogne-billancourt",
		"--Double--  dash--":        "double-dash",
		"Ça sent le 🎉 rolling rock": "ca-sent-le-rolling-rock",
		"":                          "",
	}

	for input, want := range cases {
		require.Equal(t, want, slugify(input), "slugify(%q)", input)
	}
}

func TestBuildCitiesPageData(t *testing.T) {
	data, err := buildCitiesPageData([]application.CityEventCount{
		{Name: "Paris", Count: 12},
		{Name: "Côtes-d'Armor", Count: 3},
	}, "https://sortir.in")
	require.NoError(t, err)

	require.Equal(t, "Événements par ville — sortir.in", data.Title)
	require.Equal(t, "https://sortir.in/villes/", data.Canonical)
	require.Equal(t, "https://sortir.in/villes/", data.OGURL)
	require.Equal(t, "https://sortir.in/og-default.png", data.OGImage)
	require.NotEmpty(t, data.Description)
	require.Len(t, data.Cities, 2)
	require.Equal(t, "Paris", data.Cities[0].Name)
	require.Equal(t, "/villes/paris/", data.Cities[0].URL)
	require.Equal(t, 12, data.Cities[0].Count)
	require.Equal(t, "/villes/cotes-d-armor/", data.Cities[1].URL)

	// The index sits directly under the home page: Accueil → Villes.
	var crumbs map[string]any
	require.NoError(t, json.Unmarshal([]byte(data.BreadcrumbJSON), &crumbs))
	require.Equal(t, "BreadcrumbList", crumbs["@type"])
	items, ok := crumbs["itemListElement"].([]any)
	require.True(t, ok)
	require.Len(t, items, 2)
	first, ok := items[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Accueil", first["name"])
	require.Equal(t, "https://sortir.in/", first["item"])
	last, ok := items[1].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Villes", last["name"])
	require.NotContains(t, last, "item")
}

func TestBuildCityPageData(t *testing.T) {
	events := []application.CityEvent{
		{
			ID:    "abc123",
			Name:  "Fête de la musique",
			Begin: time.Date(2026, 12, 5, 20, 30, 0, 0, time.UTC),
			End:   time.Date(2026, 12, 5, 23, 0, 0, 0, time.UTC),
			Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522, City: "Paris"},
			Place: "Place de la République",
		},
		{
			ID:    "def456",
			Name:  "Concert sans coordonnées",
			Begin: time.Date(2026, 12, 6, 19, 0, 0, 0, time.UTC),
			End:   time.Date(2026, 12, 6, 21, 0, 0, 0, time.UTC),
			Img:   "https://example.com/city-event.jpg",
		},
	}

	data, err := buildCityPageData("Paris", events, "https://sortir.in")
	require.NoError(t, err)

	require.Equal(t, "Événements à Paris — sortir.in", data.Title)
	require.Equal(t, "https://sortir.in/villes/paris/", data.Canonical)
	require.Equal(t, "https://sortir.in/villes/paris/", data.OGURL)
	// The preview uses the first event that carries an image — here the
	// second listed event, since the first has none.
	require.Equal(t, "https://example.com/city-event.jpg", data.OGImage)
	require.Equal(t, "Paris", data.CityName)
	// The map centers on the first (earliest) event's pin.
	require.Equal(t, "/map/?pin=48.8566,2.3522&range=two_weeks", data.MapURL)
	require.NotEmpty(t, data.Description)

	require.Len(t, data.Events, 2)
	require.Equal(t, "/e/abc123", data.Events[0].URL)
	require.Equal(t, "Fête de la musique", data.Events[0].Name)
	require.Equal(t, "Place de la République", data.Events[0].Place)
	require.Equal(t, "/e/def456", data.Events[1].URL)

	var ld map[string]any
	require.NoError(t, json.Unmarshal([]byte(data.JSONLD), &ld))
	require.Equal(t, "https://schema.org", ld["@context"])
	require.Equal(t, "ItemList", ld["@type"])

	items, ok := ld["itemListElement"].([]any)
	require.True(t, ok)
	require.Len(t, items, 2)

	first, ok := items[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "ListItem", first["@type"])
	require.Equal(t, float64(1), first["position"])
	item, ok := first["item"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Event", item["@type"])
	require.Equal(t, "Fête de la musique", item["name"])
	require.Equal(t, "https://sortir.in/e/abc123", item["url"])

	// The hub breadcrumb: Accueil → Villes → <Ville>, no URL on the city.
	var crumbs map[string]any
	require.NoError(t, json.Unmarshal([]byte(data.BreadcrumbJSON), &crumbs))
	require.Equal(t, "BreadcrumbList", crumbs["@type"])
	crumbItems, ok := crumbs["itemListElement"].([]any)
	require.True(t, ok)
	require.Len(t, crumbItems, 3)
	crumbFirst, ok := crumbItems[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Accueil", crumbFirst["name"])
	require.Equal(t, "https://sortir.in/", crumbFirst["item"])
	crumbSecond, ok := crumbItems[1].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Villes", crumbSecond["name"])
	require.Equal(t, "https://sortir.in/villes/", crumbSecond["item"])
	crumbLast, ok := crumbItems[2].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Paris", crumbLast["name"])
	require.NotContains(t, crumbLast, "item")
}

func TestBuildCityPageDataWithoutCoordsFallsBackToPlainMap(t *testing.T) {
	data, err := buildCityPageData("Paris", []application.CityEvent{
		{ID: "abc123", Name: "Sans coordonnées"},
	}, "https://sortir.in")
	require.NoError(t, err)

	require.Equal(t, "/map/", data.MapURL)
	// No event carries an image: the preview falls back to the site default.
	require.Equal(t, "https://sortir.in/og-default.png", data.OGImage)

	var ld map[string]any
	require.NoError(t, json.Unmarshal([]byte(data.JSONLD), &ld))
	require.Equal(t, "ItemList", ld["@type"])
	require.Contains(t, string(data.JSONLD), "https://sortir.in/e/abc123")
}
