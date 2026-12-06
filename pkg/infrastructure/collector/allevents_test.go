package collector

import (
	"encoding/json"
	"testing"
	"time"
)

func unmarshalAllEventsCategoryQueryResponse(t *testing.T, payload string) allEventsCategoryQueryResponse {
	t.Helper()

	var response allEventsCategoryQueryResponse
	if err := json.Unmarshal([]byte(payload), &response); err != nil {
		t.Fatalf("failed to unmarshal payload: %v", err)
	}
	return response
}

func unmarshalAllEventsMobileQueryResponse(t *testing.T, payload string) allEventsMobileQueryResponse {
	t.Helper()

	var response allEventsMobileQueryResponse
	if err := json.Unmarshal([]byte(payload), &response); err != nil {
		t.Fatalf("failed to unmarshal payload: %v", err)
	}
	return response
}

func TestCategoryQueryToEventsCity(t *testing.T) {
	response := unmarshalAllEventsCategoryQueryResponse(t, `{
		"data": [
			{
				"eventname": "Velvet Bar Comedy",
				"start_time": "1765393200",
				"end_time": "1765400400",
				"location": "Velvet Bar Paris",
				"venue": {
					"street": "43 Rue Saint-Honoré",
					"city": "Paris",
					"latitude": "48.860775",
					"longitude": "2.345421"
				},
				"share_url": "https://allevents.in/paris/1"
			},
			{
				"eventname": "Event without a city",
				"start_time": "1765393200",
				"venue": {
					"street": "1 Rue Inconnue",
					"latitude": "48.1",
					"longitude": "2.1"
				},
				"share_url": "https://allevents.in/paris/2"
			}
		]
	}`)

	events, err := categoryQueryToEvents(response)
	if err != nil {
		t.Fatalf("categoryQueryToEvents failed: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}

	if events[0].Loc.City != "Paris" {
		t.Errorf("unexpected city: got %q, want %q", events[0].Loc.City, "Paris")
	}
	if events[0].Loc.Lat != 48.860775 || events[0].Loc.Lon != 2.345421 {
		t.Errorf("unexpected location: %v", events[0].Loc)
	}
	if events[1].Loc.City != "" {
		t.Errorf("expected an empty city for a venue without one, got %q", events[1].Loc.City)
	}
}

func TestMobileQueryToEventsCity(t *testing.T) {
	response := unmarshalAllEventsMobileQueryResponse(t, `{
		"search_result": [
			{
				"eventname": "Maison de l'Océan",
				"start_time": "1765393200",
				"venue": {
					"street": "195 Rue Saint-Jacques",
					"city": "Paris",
					"latitude": "48.8566",
					"longitude": "2.3522"
				},
				"share_url": "https://allevents.in/paris/3"
			}
		]
	}`)

	events, err := mobileQueryToEvents(response)
	if err != nil {
		t.Fatalf("mobileQueryToEvents failed: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Loc.City != "Paris" {
		t.Errorf("unexpected city: got %q, want %q", events[0].Loc.City, "Paris")
	}
	if events[0].Begin != time.Unix(1765393200, 0) {
		t.Errorf("unexpected begin: %v", events[0].Begin)
	}
}
