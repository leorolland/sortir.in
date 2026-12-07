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
		// 10 markets listed (of 12), 3 concerts, 1 unclassified — one chunk,
		// the whole window fits under the chunk target
		require.Len(t, program.Rows, 14)
		require.Equal(t, "Marché 00", program.Rows[0].Name)
		require.Empty(t, program.NextDay)

		require.Equal(t, []application.ProgramHidden{
			{Kind: "market", Day: day.In(paris).Format("2006-01-02"), Count: 2},
		}, program.Hidden)

		records, err := app.FindAllRecords("events")
		require.NoError(t, err)
		require.Len(t, records, len(events))
	})

	t.Run("paginates by Paris day when the chunk target is reached", func(t *testing.T) {
		setupTestPocketBase(t)

		// 16 labeled kinds x 12 events on each of two Paris days: day one
		// lists 160 rows, past the 120-row chunk target, so the response
		// hands day two back as the resume cursor
		kinds := []string{
			"concert", "theater", "movie", "festival", "party", "karaoke",
			"business", "food-drinks", "sports", "exhibitions", "health-wellness",
			"circus", "workshop", "flea-market", "market", "solidarity",
		}
		var events []application.Event
		for _, dayOffset := range []int{1, 2} {
			chunkDay := time.Date(now.Year(), now.Month(), now.Day()+dayOffset, 10, 0, 0, 0, paris)
			for i := 0; i < 12; i++ {
				for _, kind := range kinds {
					events = append(events, application.Event{
						Name:  fmt.Sprintf("%s %d %d", kind, dayOffset, i),
						Kind:  application.Kind(kind),
						Begin: chunkDay.Add(time.Duration(i) * time.Minute),
						End:   chunkDay.Add(time.Duration(i)*time.Minute + time.Hour),
						Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522},
						Source: fmt.Sprintf("https://example.com/%s-%d-%d", kind, dayOffset, i),
					})
				}
			}
		}

		events = applicationtest.MustValidateEvents(t, events)
		resp, err := putEvents(t, events, "Paris")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		min := now.UTC().Format("2006-01-02T15:04:05Z")
		max := now.Add(7 * 24 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
		base := fmt.Sprintf(
			"http://127.0.0.1:%d/api/program?north=51.5&south=41&east=9.8&west=-5.5&min_time=%s&max_time=%s",
			PORT, min, max,
		)

		resp, err = http.Get(base)
		require.NoError(t, err)
		defer resp.Body.Close()

		var chunk1 application.Program
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&chunk1))
		require.Equal(t, len(events), chunk1.Total)
		require.Len(t, chunk1.Rows, 16*10)
		require.Len(t, chunk1.Hidden, 16) // two masked per kind, day one
		day1 := time.Date(now.Year(), now.Month(), now.Day()+1, 10, 0, 0, 0, paris).Format("2006-01-02")
		day2 := time.Date(now.Year(), now.Month(), now.Day()+2, 10, 0, 0, 0, paris).Format("2006-01-02")
		require.Equal(t, day2, chunk1.NextDay)
		for _, row := range chunk1.Rows {
			require.Equal(t, day1, row.Begin.In(paris).Format("2006-01-02"))
		}

		resp, err = http.Get(base + "&after_day=" + chunk1.NextDay)
		require.NoError(t, err)
		defer resp.Body.Close()

		var chunk2 application.Program
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&chunk2))
		require.Equal(t, 0, chunk2.Total) // chunks never recount
		require.Len(t, chunk2.Rows, 16*10)
		require.Len(t, chunk2.Hidden, 16)
		require.Empty(t, chunk2.NextDay)
		for _, row := range chunk2.Rows {
			require.Equal(t, day2, row.Begin.In(paris).Format("2006-01-02"))
		}

		// chunks partition the listed rows: no id appears twice, and the
		// caps masked the rest (16 kinds x 2 masked x 2 days)
		seen := make(map[string]bool, len(events))
		for _, row := range append(chunk1.Rows, chunk2.Rows...) {
			require.False(t, seen[row.ID], "duplicate row %s", row.ID)
			seen[row.ID] = true
		}
		require.Len(t, seen, 16*10*2)
	})

	t.Run("narrows by tight bounds through the lat/lon index", func(t *testing.T) {
		setupTestPocketBase(t)

		events := applicationtest.MustValidateEvents(t, []application.Event{
			{Name: "Paris", Kind: "concert", Begin: day, End: day.Add(2 * time.Hour),
				Loc: application.EventLocation{Lat: 48.8566, Lon: 2.3522}, Source: "https://example.com/paris"},
			{Name: "Lyon", Kind: "concert", Begin: day, End: day.Add(2 * time.Hour),
				Loc: application.EventLocation{Lat: 45.76, Lon: 4.83}, Source: "https://example.com/lyon"},
		})
		resp, err := putEvents(t, events, "France")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		// a ~0.2° city box takes the narrow index path
		min := now.UTC().Format("2006-01-02T15:04:05Z")
		max := now.Add(7 * 24 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
		url := fmt.Sprintf(
			"http://127.0.0.1:%d/api/program?north=48.95&south=48.75&east=2.45&west=2.25&min_time=%s&max_time=%s",
			PORT, min, max,
		)
		resp, err = http.Get(url)
		require.NoError(t, err)
		defer resp.Body.Close()

		var program application.Program
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&program))
		require.Equal(t, 1, program.Total)
		require.Len(t, program.Rows, 1)
		require.Equal(t, "Paris", program.Rows[0].Name)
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
