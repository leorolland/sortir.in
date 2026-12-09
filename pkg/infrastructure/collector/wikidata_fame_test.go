package collector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func loadWikidataFameSource(t *testing.T) *wikidataFameSource {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := loadDATATourismeFixture(t, "wikidata_france_pois.json")
		w.Header().Set("Content-Type", "application/sparql-results+json")
		_, _ = w.Write(raw)
	}))
	t.Cleanup(server.Close)

	source, err := fetchWikidataFame(context.Background(), server.URL, server.Client())
	if err != nil {
		t.Fatalf("fetchWikidataFame() error = %v", err)
	}
	return source
}

func TestWikidataFameTiers(t *testing.T) {
	source := loadWikidataFameSource(t)

	cases := map[string]struct {
		lat, lon float64
		name     string
		want     int
	}{
		"eiffel tower is fame 5": {
			lat: 48.85831, lon: 2.29448, name: "La tour Eiffel", want: 5,
		},
		"louvre is fame 5": {
			lat: 48.86062, lon: 2.33762, name: "Musée du Louvre", want: 5,
		},
		"chambord hits the 55 boundary": {
			lat: 47.61607, lon: 1.51704, name: "Château de Chambord", want: 5,
		},
		"disneyland hits the 55 boundary": {
			lat: 48.86871, lon: 2.78180, name: "Disneyland Paris", want: 5,
		},
		"parc disneyland sits in tier 4": {
			lat: 48.87261, lon: 2.77675, name: "Parc Disneyland", want: 4,
		},
		"accents and case fold away": {
			lat: 47.61610, lon: 1.51700, name: "CHÂTEAU DE CHAMBORD", want: 5,
		},
		"unknown name nearby has no signal": {
			lat: 48.85831, lon: 2.29448, name: "Kebab de Passy", want: 0,
		},
		"same name, wrong city": {
			lat: 45.75, lon: 4.85, name: "Musée du Louvre", want: 0,
		},
	}
	for name, tc := range cases {
		if got := source.fameAt(tc.lat, tc.lon, tc.name); got != tc.want {
			t.Errorf("%s: fameAt() = %d, want %d", name, got, tc.want)
		}
	}
}

func TestWikidataFameMaxTierWins(t *testing.T) {
	source := loadWikidataFameSource(t)

	// Both the museum (171) and its 2025 burglary article (39) sit on the
	// same block; the lookup must keep the stronger tier.
	if got := source.fameAt(48.86070, 2.33600, "Musée du Louvre"); got != 5 {
		t.Errorf("fameAt() = %d, want 5", got)
	}
}

func TestWikidataFameGridEdge(t *testing.T) {
	// The Eiffel Tower sits near a cell boundary; the 3x3 neighborhood must
	// still find it from the far side.
	source := loadWikidataFameSource(t)
	if got := source.fameAt(48.85831+0.001, 2.29448+0.001, "tour Eiffel"); got != 5 {
		t.Errorf("fameAt() = %d, want 5", got)
	}
}

func TestFoldFameName(t *testing.T) {
	cases := map[string]string{
		"Château de Chambord":  "chateaudechambord",
		"LA TOUR Eiffel":       "latoureiffel",
		"Musée d'Orsay":        "museedorsay",
		"Cœur — Paris œcumène": "coeurparisoecumene",
		"Numéro 42 !":          "numero42",
	}
	for input, want := range cases {
		if got := foldFameName(input); got != want {
			t.Errorf("foldFameName(%q) = %q, want %q", input, got, want)
		}
	}
}
