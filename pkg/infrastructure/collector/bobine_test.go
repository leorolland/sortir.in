package collector

import (
	"testing"
	"time"
)

func TestToBobineEventsCity(t *testing.T) {
	showtime := time.Date(2026, 12, 10, 20, 0, 0, 0, time.UTC)
	resp := []bobineResponse{{
		Movie: bobineMovie{ID: 42, TitleVF: "Jupiter", Duration: 87, Genres: nil},
		Theaters: []bobineTheater{
			{
				ID:        1,
				Name:      "UGC Ciné Cité Les Halles",
				Address:   "7 Place de la Rotonde 75001 Paris",
				Latitude:  48.8629,
				Longitude: 2.3431,
				FullPrice: 15.9,
				Showtimes: []bobineShowtime{{ID: 1, Showtime: showtime}},
			},
			{
				ID:        2,
				Name:      "Cinéma sans ville",
				Address:   "12 Rue de la Paix",
				Latitude:  47.2,
				Longitude: -1.5,
				Showtimes: []bobineShowtime{{ID: 2, Showtime: showtime}},
			},
		},
	}}

	events, err := toBobineEvents(resp)
	if err != nil {
		t.Fatalf("toBobineEvents failed: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}

	if events[0].Loc.City != "Paris" {
		t.Errorf("unexpected city: got %q, want %q", events[0].Loc.City, "Paris")
	}
	if events[0].Loc.Lat != 48.8629 || events[0].Loc.Lon != 2.3431 {
		t.Errorf("unexpected location: %v", events[0].Loc)
	}
	if events[0].Place != "UGC Ciné Cité Les Halles" || events[0].Kind != "movie" {
		t.Errorf("unexpected event: %+v", events[0])
	}

	if events[1].Loc.City != "" {
		t.Errorf("expected an empty city for an address without a postal code, got %q", events[1].Loc.City)
	}
}
