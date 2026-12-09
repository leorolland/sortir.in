package collector

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/leorolland/sortir.in/pkg/application"
)

// fakePlaceFameSource stands in for the Wikidata dataset in tests.
type fakePlaceFameSource struct {
	tier      int
	nameMatch string
}

func (f fakePlaceFameSource) fameAt(lat, lon float64, name string) int {
	if strings.Contains(strings.ToLower(name), f.nameMatch) {
		return f.tier
	}
	return 0
}

func loadDATATourismeFixture(t *testing.T, filename string) []byte {
	t.Helper()

	raw, err := os.ReadFile("testdata/" + filename)
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	return raw
}

func TestDataTourismePlacesCollectAll(t *testing.T) {
	var searchAfters [][]any
	pages := [][]byte{
		loadDATATourismeFixture(t, "datatourisme_places_page1.json"),
		loadDATATourismeFixture(t, "datatourisme_places_page2.json"),
		// Third page: empty hits ends the crawl.
		[]byte(`{"hits": {"total": {"value": 4, "relation": "eq"}, "hits": []}}`),
	}
	requests := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			SearchAfter []any `json:"search_after"`
		}
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("bad request body: %v", err)
		}
		searchAfters = append(searchAfters, body.SearchAfter)

		if requests >= len(pages) {
			t.Errorf("unexpected request #%d", requests+1)
		} else {
			_, _ = w.Write(pages[requests])
		}
		requests++
	}))
	t.Cleanup(server.Close)

	collector := newDataTourismePlacesCollector(server.URL)
	// Injected fame source: no network, deterministic tiers ("forge" → 5).
	collector.fame = fakePlaceFameSource{tier: 5, nameMatch: "forge"}
	places, err := collector.CollectAll()
	if err != nil {
		t.Fatalf("CollectAll() error = %v", err)
	}

	// 4 docs on page 1: the event-tagged doc and the no-geo doc are skipped.
	if len(places) != 3 {
		t.Fatalf("expected 3 places, got %d: %+v", len(places), places)
	}

	byURI := make(map[string]application.Place, len(places))
	for _, place := range places {
		byURI[place.URL] = place
	}

	museum := byURI["https://data.datatourisme.fr/31/6b0e7318-9405-3965-8e97-c9517c6e3436"]
	if museum.Name != "Musée de la forge et des anciens métiers" || museum.Kind != application.PlaceKindMuseum {
		t.Errorf("unexpected museum place: %+v", museum)
	}
	if museum.Loc.Lat != 44.38801566 || museum.Loc.Lon != 2.33531184 || museum.Loc.City != "Belcastel" {
		t.Errorf("unexpected museum loc: %+v", museum.Loc)
	}
	if museum.Address != "60, Rue du Riu, 12390, Belcastel" {
		t.Errorf("unexpected museum address: %q", museum.Address)
	}
	if museum.Phone != "+33 5 65 29 89 72" || museum.Website != "https://maisondelaforge.example.fr/" {
		t.Errorf("unexpected museum contact: %q %q", museum.Phone, museum.Website)
	}
	if museum.Description != "Un musée consacré à la forge et aux anciens métiers." {
		t.Errorf("unexpected museum description: %q", museum.Description)
	}
	// Wikidata bump wins over the 49-char description tier (2).
	if museum.Fame != 5 {
		t.Errorf("unexpected museum fame: %d", museum.Fame)
	}
	if museum.Source != "datatourisme.fr" {
		t.Errorf("unexpected museum source: %q", museum.Source)
	}

	pool := byURI["https://data.datatourisme.fr/31/9f2c11ad-2b0e-4a41-9e31-0f5f4b9dc9a1"]
	if pool.Kind != application.PlaceKindLeisure || pool.Phone != "+33 1 55 42 77 88" {
		t.Errorf("unexpected pool place: %+v", pool)
	}
	// Description tiers cap at 3: only Wikidata grants 4-5.
	if pool.Fame != 3 {
		t.Errorf("unexpected pool fame: %d", pool.Fame)
	}

	park := byURI["https://data.datatourisme.fr/31/cccc3333-park"]
	if park.Kind != application.PlaceKindNature || park.Phone != "" || park.Website != "" {
		t.Errorf("unexpected park place: %+v", park)
	}
	if park.Fame != 1 {
		t.Errorf("unexpected park fame: %d", park.Fame)
	}

	// Paging: first request has no search_after, the second continues from
	// page 1's last sort value, the third is empty and stops the crawl.
	if requests != 3 {
		t.Fatalf("expected 3 requests, got %d", requests)
	}
	if searchAfters[0] != nil {
		t.Errorf("first request must not carry search_after, got %v", searchAfters[0])
	}
	lastSort := searchAfters[1]
	if len(lastSort) != 2 || lastSort[1] != "https://data.datatourisme.fr/31/bbb22222-no-geo" {
		t.Errorf("second request search_after = %v, want page 1 last sort", lastSort)
	}
	if searchAfters[2] == nil {
		t.Error("third request must carry search_after")
	}
}

func TestDataTourismePlaceFame(t *testing.T) {
	blank := fakePlaceFameSource{}

	cases := map[string]struct {
		description string
		fame        placeFameSource
		want        int
	}{
		"no description, no signal": {description: "", fame: blank, want: 1},
		"short description":         {description: "une phrase courte", fame: blank, want: 2},
		"substantial description":   {description: strings.Repeat("x", 300), fame: blank, want: 3},
		"rich description caps at 3": {
			description: strings.Repeat("x", 900), fame: blank, want: 3,
		},
		"wikidata owns tier 5":  {description: strings.Repeat("x", 900), fame: fakePlaceFameSource{tier: 5}, want: 5},
		"wikidata owns tier 4":  {description: "", fame: fakePlaceFameSource{tier: 4}, want: 4},
		"wikidata beats text":   {description: strings.Repeat("x", 300), fame: fakePlaceFameSource{tier: 4}, want: 4},
	}
	for name, tc := range cases {
		got := dataTourismePlaceFame(tc.description, tc.fame, 48.85, 2.29, "Somewhere")
		if got != tc.want {
			t.Errorf("%s: fame = %d, want %d", name, got, tc.want)
		}
	}
}

func TestDataTourismePlaceFameRunes(t *testing.T) {
	// Accents count as one character, not bytes: 250 'é' stay tier 2.
	description := strings.Repeat("é", 250)
	if got := dataTourismePlaceFame(description, fakePlaceFameSource{}, 0, 0, "x"); got != 2 {
		t.Errorf("fame = %d, want 2", got)
	}
}

func TestDataTourismePlaceKind(t *testing.T) {
	uri := "https://www.datatourisme.fr/ontology/core#"

	cases := map[string]struct {
		types []string
		want  application.PlaceKind
	}{
		"museum beats branch": {
			types: []string{uri + "PointOfInterest", uri + "CulturalSite", uri + "Museum"},
			want:  application.PlaceKindMuseum,
		},
		"cultural site without subtype": {
			types: []string{uri + "PlaceOfInterest", uri + "CulturalSite"},
			want:  application.PlaceKindCulture,
		},
		"cinema": {
			types: []string{uri + "CulturalSite", uri + "MovieTheater"},
			want:  application.PlaceKindCulture,
		},
		"swimming pool": {
			types: []string{uri + "SportsAndLeisurePlace", uri + "SwimmingPool"},
			want:  application.PlaceKindLeisure,
		},
		"leisure branch fallback": {
			types: []string{uri + "SportsAndLeisurePlace"},
			want:  application.PlaceKindLeisure,
		},
		"park": {
			types: []string{uri + "NaturalHeritage", uri + "ParkAndGarden"},
			want:  application.PlaceKindNature,
		},
		"religious site": {
			types: []string{uri + "PlaceOfInterest", uri + "ReligiousSite"},
			want:  application.PlaceKindHeritage,
		},
		"unknown type": {
			types: []string{uri + "Accommodation", uri + "Hotel"},
			want:  application.PlaceKindUnknown,
		},
	}

	for name, tc := range cases {
		if got := dataTourismePlaceKind(tc.types); got != tc.want {
			t.Errorf("%s: dataTourismePlaceKind() = %q, want %q", name, got, tc.want)
		}
	}
}

func TestDataTourismePlacesQuery(t *testing.T) {
	query := dataTourismePlacesQuery([]any{float64(1796601600000), "https://data.datatourisme.fr/x"})

	raw, err := json.Marshal(query)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"search_after"`)) {
		t.Error("query must carry search_after")
	}
	if !bytes.Contains(raw, []byte("CulturalSite")) || !bytes.Contains(raw, []byte("ReligiousSite")) {
		t.Error("query must filter on the place branches")
	}
	if !bytes.Contains(raw, []byte("EntertainmentAndEvent")) {
		t.Error("query must exclude events")
	}
}
