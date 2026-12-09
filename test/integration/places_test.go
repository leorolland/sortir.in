package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/pocketbase/pocketbase/core"
	"github.com/stretchr/testify/require"
)

func putPlaces(t *testing.T, places []application.Place) (*http.Response, error) {
	t.Helper()

	placesJSON, err := json.Marshal(places)
	require.NoError(t, err)

	req, err := http.NewRequest("PUT", fmt.Sprintf("http://127.0.0.1:%d/api/places", PORT), bytes.NewBuffer(placesJSON))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	return http.DefaultClient.Do(req)
}

func getPlaces(t *testing.T, bounds string) []application.PlacePin {
	t.Helper()

	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/places?%s", PORT, bounds))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var pins []application.PlacePin
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&pins))
	return pins
}

func TestPlacesPutAndGet(t *testing.T) {
	t.Run("insert 2 places, then update one of them", func(t *testing.T) {
		app := setupTestPocketBase(t)

		places := []application.Place{
			{
				Name:    "Centre Pompidou",
				Kind:    application.PlaceKindMuseum,
				Loc:     application.EventLocation{Lat: 48.860307, Lon: 2.351132, City: "Paris"},
				Address: "Place Georges Pompidou, 75004",
				URL:     "https://data.datatourisme.fr/31/6b0e7318",
				Website: "https://www.centrepompidou.fr/",
				Phone:   "+33 1 44 78 12 33",
				Source:  "datatourisme.fr",
			},
			{
				Name:    "Piscine Pontoise",
				Kind:    application.PlaceKindLeisure,
				Loc:     application.EventLocation{Lat: 48.845894, Lon: 2.346908, City: "Paris"},
				URL:     "https://data.datatourisme.fr/31/9f2c11ad",
				Source:  "datatourisme.fr",
			},
		}

		resp, err := putPlaces(t, places)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		records, err := app.FindAllRecords("places")
		require.NoError(t, err)
		require.Len(t, records, 2)

		byURL := make(map[string]*core.Record, len(records))
		for _, record := range records {
			byURL[record.GetString("url")] = record
		}

		pompidou := byURL["https://data.datatourisme.fr/31/6b0e7318"]
		require.NotNil(t, pompidou)
		require.Equal(t, "Centre Pompidou", pompidou.GetString("name"))
		require.Equal(t, "museum", pompidou.GetString("kind"))
		require.Equal(t, 48.860307, pompidou.GetGeoPoint("loc").Lat)
		require.Equal(t, 2.351132, pompidou.GetGeoPoint("loc").Lon)
		require.Equal(t, "https://www.centrepompidou.fr/", pompidou.GetString("website"))
		require.Equal(t, "+33 1 44 78 12 33", pompidou.GetString("phone"))

		// Update: same url, new name — no duplicate row
		updated := places[0]
		updated.Name = "Centre Pompidou (renommé)"
		updated.Address = "Nouvelle adresse"
		resp, err = putPlaces(t, []application.Place{updated, places[1]})
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		records, err = app.FindAllRecords("places")
		require.NoError(t, err)
		require.Len(t, records, 2)
		for _, record := range records {
			if record.GetString("url") == updated.URL {
				require.Equal(t, "Centre Pompidou (renommé)", record.GetString("name"))
				require.Equal(t, "Nouvelle adresse", record.GetString("address"))
			}
		}

		// Invalid places (no url or no location) are dropped
		resp, err = putPlaces(t, []application.Place{{Name: "sans url"}, {Name: "sans loc", URL: "https://data.datatourisme.fr/31/x"}})
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		records, err = app.FindAllRecords("places")
		require.NoError(t, err)
		require.Len(t, records, 2)
	})

	t.Run("GET /api/places filters by bounds", func(t *testing.T) {
		setupTestPocketBase(t)

		resp, err := putPlaces(t, []application.Place{
			{Name: "Paris", Kind: application.PlaceKindMuseum, Loc: application.EventLocation{Lat: 48.86, Lon: 2.35, City: "Paris"}, URL: "https://data.datatourisme.fr/31/a", Source: "datatourisme.fr"},
			{Name: "Lyon", Kind: application.PlaceKindLeisure, Loc: application.EventLocation{Lat: 45.76, Lon: 4.83}, URL: "https://data.datatourisme.fr/31/b", Source: "datatourisme.fr"},
		})
		require.NoError(t, err)
		resp.Body.Close()

		pins := getPlaces(t, "north=50&south=44&east=6&west=1")
		require.Len(t, pins, 2)
		// The city travels in the loc JSON, like the events' city (ADR 0013)
		for _, pin := range pins {
			if pin.Name == "Paris" {
				require.Equal(t, "Paris", pin.Loc.City)
			}
		}

		pins = getPlaces(t, "north=46&south=45&east=5&west=4")
		require.Len(t, pins, 1)
		require.Equal(t, "Lyon", pins[0].Name)
		require.Equal(t, application.PlaceKindLeisure, pins[0].Kind)
		require.Equal(t, 45.76, pins[0].Loc.Lat)
		require.Equal(t, 4.83, pins[0].Loc.Lon)
	})

	t.Run("GET /api/places orders by fame and clamps out-of-range values", func(t *testing.T) {
		setupTestPocketBase(t)

		resp, err := putPlaces(t, []application.Place{
			{Name: "anonyme", Loc: application.EventLocation{Lat: 48.86, Lon: 2.35}, URL: "https://data.datatourisme.fr/31/low", Fame: -3},
			{Name: "connu", Loc: application.EventLocation{Lat: 48.85, Lon: 2.34}, URL: "https://data.datatourisme.fr/31/mid", Fame: 3},
			{Name: "immanquable", Loc: application.EventLocation{Lat: 48.84, Lon: 2.33}, URL: "https://data.datatourisme.fr/31/top", Fame: 5},
		})
		require.NoError(t, err)
		resp.Body.Close()

		pins := getPlaces(t, "north=50&south=44&east=6&west=1")
		require.Len(t, pins, 3)
		require.Equal(t, []string{"immanquable", "connu", "anonyme"},
			[]string{pins[0].Name, pins[1].Name, pins[2].Name})
		require.Equal(t, 1, pins[2].Fame) // -3 clamped to the ladder floor
	})

	t.Run("invalid bounds are rejected", func(t *testing.T) {
		setupTestPocketBase(t)

		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/places?north=abc", PORT))
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})
}
