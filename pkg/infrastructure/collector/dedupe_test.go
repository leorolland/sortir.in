package collector

import (
	"testing"

	"github.com/leorolland/sortir.in/pkg/application"
)

func placeForDedup(name, url string, lat, lon float64, fame int, description string) application.Place {
	return application.Place{
		Name:        name,
		URL:         url,
		Loc:         application.EventLocation{Lat: lat, Lon: lon, City: "Paris"},
		Fame:        fame,
		Description: description,
	}
}

func TestDedupePlaces(t *testing.T) {
	places := []application.Place{
		// Arc de Triomphe: same folded name, the richer text is the venue
		placeForDedup("Arc de Triomphe", "https://data.datatourisme.fr/31/arc-poi",
			48.87379, 2.2950275, 5, "Dominant les Champs-Élysées, l'Arc de Triomphe est un symbole."),
		placeForDedup("Arc de triomphe", "https://data.datatourisme.fr/31/arc-visit",
			48.873757, 2.295909, 5, "Visitez l'Arc de triomphe, véritable trait d'union."),
		// Palais Garnier: four entries; the canonical name wins over tours
		placeForDedup("Palais Garnier", "https://data.datatourisme.fr/31/garnier",
			48.871249, 2.332012, 5, "Le palais."),
		placeForDedup("Opéra national de Paris - Palais Garnier", "https://data.datatourisme.fr/31/garnier-opera",
			48.87197, 2.3316014, 5, "L'opéra national."),
		placeForDedup("Dans les pas d'une Étoile – Les coulisses du Palais Garnier", "https://data.datatourisme.fr/31/garnier-coulisses",
			48.872286, 2.3319, 5, ""),
		placeForDedup("Visite en famille du Palais Garnier", "https://data.datatourisme.fr/31/garnier-famille",
			48.871831, 2.331916, 5, "Une visite guidée."),
		// Panthéon: same folded name 90m apart, richest text wins
		placeForDedup("Panthéon", "https://data.datatourisme.fr/31/pantheon-poi",
			48.846222, 2.3464139, 5, "Le panthéon, nécropole."),
		placeForDedup("Panthéon", "https://data.datatourisme.fr/31/pantheon-visit",
			48.846397, 2.345197, 5, "Visitez le Panthéon."),
		// Same folded name, another city: must survive (geo guard)
		placeForDedup("Arc de Triomphe", "https://data.datatourisme.fr/31/arc-montpellier",
			43.6111652, 3.872432, 3, "L'arc de triomphe de Montpellier."),
		// Different venue 300m away sharing the name: must survive
		placeForDedup("Cinéma du Panthéon", "https://data.datatourisme.fr/31/cinema-pantheon",
			48.84743, 2.342269, 3, "Le cinéma du Panthéon."),
	}

	deduped := dedupePlaces(places)
	if len(deduped) != 5 {
		t.Fatalf("expected 5 places, got %d: %+v", len(deduped), deduped)
	}

	byURL := make(map[string]application.Place, len(deduped))
	for _, place := range deduped {
		byURL[place.URL] = place
	}

	if _, ok := byURL["https://data.datatourisme.fr/31/arc-visit"]; ok {
		t.Error("the visit product must lose to the venue entry")
	}
	if _, ok := byURL["https://data.datatourisme.fr/31/garnier-opera"]; ok {
		t.Error("the suffixed opera entry must lose to the canonical name")
	}
	if _, ok := byURL["https://data.datatourisme.fr/31/pantheon-visit"]; ok {
		t.Error("the poorer pantheon entry must lose")
	}
	for _, want := range []string{
		"https://data.datatourisme.fr/31/arc-poi",
		"https://data.datatourisme.fr/31/garnier",
		"https://data.datatourisme.fr/31/pantheon-poi",
		"https://data.datatourisme.fr/31/arc-montpellier",
		"https://data.datatourisme.fr/31/cinema-pantheon",
	} {
		if _, ok := byURL[want]; !ok {
			t.Errorf("expected %s to survive dedup", want)
		}
	}
}

func TestDedupePlacesFameBeatsNameLength(t *testing.T) {
	// The canonical short name has no Wikidata match; a longer labeled
	// sibling is the Wikidata landmark: fame wins over name length.
	places := []application.Place{
		placeForDedup("Parlement de Bretagne", "https://data.datatourisme.fr/31/parlement",
			48.1126, -1.6778, 3, "Le parlement."),
		placeForDedup("Palais du Parlement de Bretagne", "https://data.datatourisme.fr/31/palais-parlement",
			48.1127, -1.6778, 4, "Le palais du parlement."),
	}

	deduped := dedupePlaces(places)
	if len(deduped) != 1 || deduped[0].URL != "https://data.datatourisme.fr/31/palais-parlement" {
		t.Fatalf("expected the fame-4 entry to win, got %+v", deduped)
	}
}
