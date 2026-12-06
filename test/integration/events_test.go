package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/leorolland/sortir.in/pkg/application/applicationtest"
	"github.com/stretchr/testify/require"
)

func TestEventsPutSuccess(t *testing.T) {
	t.Run("insert 2 events and then update one of them", func(t *testing.T) {
		app := setupTestPocketBase(t)

		price := 10.0
		priceCurrency := "EUR"
		now := time.Now()
		begin := now.Add(24 * time.Hour)
		end := now.Add(25 * time.Hour)

		events := applicationtest.MustValidateEvents(t, []application.Event{
			{
				Name:  "Test Event",
				Begin: begin,
				End:   end,
				Loc: application.EventLocation{
					Lat: 48.8566,
					Lon: 2.3522,
				},
				Place:         "Test Place",
				Address:       "Test Address",
				Price:         &price,
				PriceCurrency: &priceCurrency,
				Source:        "https://example.com",
				Img:           "https://example.com/image.jpg",
				Genres:        []string{"Test Genre"},
				Kind:          "movie",
			},
			{
				Name:  "Test Event 2",
				Begin: begin.Add(24 * time.Hour),
				End:   end.Add(25 * time.Hour),
				Loc: application.EventLocation{
					Lat: 48.8566,
					Lon: 2.3522,
				},
				Place:         "Test Place 2",
				Address:       "Test Address 2",
				Price:         &price,
				PriceCurrency: &priceCurrency,
				Source:        "https://example.com",
				Img:           "https://example.com/image.jpg",
				Genres:        []string{"Test Genre 2"},
				Kind:          "movie",
			},
		})

		resp, err := putEvents(t, events)
		require.NoError(t, err)
		defer resp.Body.Close()

		require.Equal(t, http.StatusOK, resp.StatusCode)

		records, err := app.FindAllRecords("events")
		require.NoError(t, err)

		assertEqualEvents(t, events, records)

		// Update the first event
		updatedEvent := application.Event{
			Name:  events[0].Name,
			Begin: events[0].Begin,
			End:   events[0].End,
			Loc: application.EventLocation{
				Lat: events[0].Loc.Lat + 0.0100,
				Lon: events[0].Loc.Lon + 0.0100,
			},
			Place:         "updated place",
			Address:       "updated address",
			Price:         nil,
			PriceCurrency: nil,
			Source:        "updated source",
			Img:           "updated img",
			Genres:        []string{"updated genre"},
			Kind:          "updated kind",
		}

		resp, err = putEvents(t, []application.Event{updatedEvent})
		require.NoError(t, err)
		defer resp.Body.Close()

		require.Equal(t, http.StatusOK, resp.StatusCode)

		records, err = app.FindAllRecords("events")
		require.NoError(t, err)

		assertEqualEvents(t, []application.Event{updatedEvent, events[1]}, records)
	})
}

func putEvents(t *testing.T, events []application.Event, city ...string) (*http.Response, error) {
	eventsJSON, err := json.Marshal(events)
	require.NoError(t, err)

	endpoint := fmt.Sprintf("http://127.0.0.1:%d/api/events", PORT)
	if len(city) > 0 && city[0] != "" {
		endpoint += "?city=" + url.QueryEscape(city[0])
	}
	req, err := http.NewRequest("PUT", endpoint, bytes.NewBuffer(eventsJSON))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	return client.Do(req)
}

func TestEventsPutJournalsRun(t *testing.T) {
	t.Run("one PUT batch lands one collect_runs row", func(t *testing.T) {
		app := setupTestPocketBase(t)

		events := applicationtest.MustValidateEvents(t, []application.Event{
			{Name: "A", Kind: "concert", Begin: time.Now().Add(24 * time.Hour), End: time.Now().Add(26 * time.Hour),
				Loc:  application.EventLocation{Lat: 45.76, Lon: 4.83},
				Source: "https://www.jds.fr/event/a"},
			{Name: "B", Kind: "market", Begin: time.Now().Add(24 * time.Hour), End: time.Now().Add(30 * time.Hour),
				Loc:  application.EventLocation{Lat: 45.76, Lon: 4.83},
				Source: "https://www.jds.fr/event/b"},
			{Name: "C", Kind: "theater", Begin: time.Now().Add(24 * time.Hour), End: time.Now().Add(28 * time.Hour),
				Loc:  application.EventLocation{Lat: 45.76, Lon: 4.83},
				Source: "https://openagenda.com/event/c"},
		})

		resp, err := putEvents(t, events, "Lyon")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		runs, err := app.FindAllRecords("collect_runs")
		require.NoError(t, err)
		require.Len(t, runs, 1)

		run := runs[0]
		require.Equal(t, "Lyon", run.GetString("city"))
		require.Equal(t, float64(3), run.GetFloat("events"))
		require.JSONEq(t, `{"jds.fr":2,"openagenda.com":1}`, run.GetString("sources"))

		// The read rules are public: the /stats poster reads them unauthenticated
		list, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/collections/collect_runs/records", PORT))
		require.NoError(t, err)
		defer list.Body.Close()
		require.Equal(t, http.StatusOK, list.StatusCode)
	})
}
