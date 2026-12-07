package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/leorolland/sortir.in/pkg/application/applicationtest"
	"github.com/stretchr/testify/require"
)

func TestProgramEndpoint(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	require.NoError(t, err)

	// 10:00 Paris tomorrow: the fixture's staggered begins all stay inside
	// one Paris day, whatever time the suite runs at.
	now := time.Now().In(paris)
	day := time.Date(now.Year(), now.Month(), now.Day()+1, 10, 0, 0, 0, paris)

	t.Run("caps volume kinds per day and reports the masked counts", func(t *testing.T) {
		app := setupTestPocketBase(t)

		var events []application.Event
		for i := 0; i < 12; i++ {
			events = append(events, application.Event{
				Name:  fmt.Sprintf("Marché %02d", i),
				Kind:  "market",
				Begin: day.Add(time.Duration(i) * 10 * time.Minute),
				End:   day.Add(time.Duration(i)*10*time.Minute + 2*time.Hour),
				Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522},
				Place: fmt.Sprintf("Place %02d", i),
				Source: fmt.Sprintf("https://example.com/market/%d", i),
			})
		}
		for i := 0; i < 3; i++ {
			events = append(events, application.Event{
				Name:  fmt.Sprintf("Concert %d", i),
				Kind:  "concert",
				Begin: day.Add(time.Duration(i+1) * time.Hour),
				End:   day.Add(time.Duration(i+1)*time.Hour + 2*time.Hour),
				Loc:   application.EventLocation{Lat: 45.76, Lon: 4.83},
				Place: fmt.Sprintf("Salle %d", i),
				Source: fmt.Sprintf("https://example.com/concert/%d", i),
			})
		}
		events = append(events, application.Event{
			Name:  "Sans catégorie",
			Kind:  "unknown",
			Begin: day.Add(5 * time.Hour),
			End:   day.Add(7 * time.Hour),
			Loc:   application.EventLocation{Lat: 47.21, Lon: -1.55},
			Source: "https://example.com/unknown",
		})

		events = applicationtest.MustValidateEvents(t, events)
		resp, err := putEvents(t, events, "Paris")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		min := now.UTC().Format("2006-01-02T15:04:05Z")
		max := now.Add(7 * 24 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
		url := fmt.Sprintf(
			"http://127.0.0.1:%d/api/program?north=51.5&south=41&east=9.8&west=-5.5&min_time=%s&max_time=%s",
			PORT, min, max,
		)
		resp, err = http.Get(url)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var program application.Program
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&program))

		require.Equal(t, len(events), program.Total)
		// 10 markets listed (of 12), 3 concerts, 1 unclassified
		require.Len(t, program.Rows, 14)
		require.Equal(t, "Marché 00", program.Rows[0].Name)

		require.Equal(t, []application.ProgramHidden{
			{Kind: "market", Day: day.In(paris).Format("2006-01-02"), Count: 2},
		}, program.Hidden)

		records, err := app.FindAllRecords("events")
		require.NoError(t, err)
		require.Len(t, records, len(events))
	})

	t.Run("filters by kinds", func(t *testing.T) {
		setupTestPocketBase(t)

		events := applicationtest.MustValidateEvents(t, []application.Event{
			{Name: "A", Kind: "concert", Begin: day, End: day.Add(2 * time.Hour),
				Loc: application.EventLocation{Lat: 48.85, Lon: 2.35}, Source: "https://example.com/a"},
			{Name: "B", Kind: "market", Begin: day, End: day.Add(2 * time.Hour),
				Loc: application.EventLocation{Lat: 48.85, Lon: 2.35}, Source: "https://example.com/b"},
		})

		resp, err := putEvents(t, events, "Paris")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		min := now.UTC().Format("2006-01-02T15:04:05Z")
		max := now.Add(7 * 24 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
		url := fmt.Sprintf(
			"http://127.0.0.1:%d/api/program?north=51.5&south=41&east=9.8&west=-5.5&min_time=%s&max_time=%s&kinds=concert",
			PORT, min, max,
		)
		resp, err = http.Get(url)
		require.NoError(t, err)
		defer resp.Body.Close()

		var program application.Program
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&program))
		require.Equal(t, 1, program.Total)
		require.Len(t, program.Rows, 1)
		require.Equal(t, "A", program.Rows[0].Name)
		require.Empty(t, program.Hidden)
	})
}
