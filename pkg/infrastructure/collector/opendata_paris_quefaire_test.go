package collector

import (
	"encoding/json"
	"testing"
	"time"
)

func parisEventsResponseWithFields(t *testing.T, fields ...string) parisEventsResponse {
	t.Helper()

	response := parisEventsResponse{}
	for i, field := range fields {
		response.Records = append(response.Records, struct {
			RecordID string          `json:"recordid"`
			Fields   json.RawMessage `json:"fields"`
		}{RecordID: string(rune('0' + i)), Fields: json.RawMessage(field)})
	}
	return response
}

func TestToParisEventsCity(t *testing.T) {
	response := parisEventsResponseWithFields(t,
		`{
			"id": "1",
			"title": "Bal à Paris",
			"date_start": "2026-12-10T19:00:00+01:00",
			"date_end": "2026-12-10T23:00:00+01:00",
			"address_name": "Le Tabou",
			"address_street": "32 Rue Fontaine",
			"address_zipcode": "75009",
			"address_city": "Paris",
			"lat_lon": "48.88,2.33"
		}`,
		`{
			"id": "2",
			"title": "Événement sans ville",
			"date_start": "2026-12-11T19:00:00+01:00",
			"date_end": "2026-12-11T23:00:00+01:00",
			"address_name": "Nulle part",
			"lat_lon": "48.88,2.33"
		}`,
	)

	events, err := toParisEvents(response)
	if err != nil {
		t.Fatalf("toParisEvents failed: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}

	if events[0].Loc.City != "Paris" {
		t.Errorf("unexpected city: got %q, want %q", events[0].Loc.City, "Paris")
	}
	if events[0].Loc.Lat != 48.88 || events[0].Loc.Lon != 2.33 {
		t.Errorf("unexpected location: %v", events[0].Loc)
	}
	if events[0].Address != "32 Rue Fontaine, 75009 Paris" {
		t.Errorf("unexpected address: %q", events[0].Address)
	}

	if events[1].Loc.City != "" {
		t.Errorf("expected an empty city for a record without address_city, got %q", events[1].Loc.City)
	}
}

func TestToParisEventsOccurrencesCity(t *testing.T) {
	response := parisEventsResponseWithFields(t, `{
		"id": "3",
		"title": "Visite guidée",
		"date_start": "2026-12-10T14:00:00+01:00",
		"date_end": "2026-12-10T15:00:00+01:00",
		"address_city": "Paris",
		"occurrences": "2026-12-10T14:00:00+01:00_2026-12-10T15:00:00+01:00;2026-12-17T14:00:00+01:00_2026-12-17T15:00:00+01:00"
	}`)

	events, err := toParisEvents(response)
	if err != nil {
		t.Fatalf("toParisEvents failed: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 occurrence events, got %d", len(events))
	}
	for _, event := range events {
		if event.Loc.City != "Paris" {
			t.Errorf("unexpected city for occurrence at %v: got %q, want %q", event.Begin, event.Loc.City, "Paris")
		}
	}
	if !events[0].Begin.Equal(time.Date(2026, 12, 10, 14, 0, 0, 0, time.FixedZone("CET", 3600))) {
		t.Errorf("unexpected begin: %v", events[0].Begin)
	}
}
