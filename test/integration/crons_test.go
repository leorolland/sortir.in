package integration

import (
	"testing"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/leorolland/sortir.in/pkg/application/applicationtest"
	"github.com/leorolland/sortir.in/pkg/infrastructure/server"
	"github.com/pocketbase/pocketbase/tools/types"
	"github.com/stretchr/testify/require"
)

func TestDeleteExpiredEvents(t *testing.T) {
	app := setupTestPocketBase(t)

	now := time.Now()
	events := applicationtest.MustValidateEvents(t, []application.Event{
		{
			Name:  "Event terminated 91 days ago",
			Begin: now.Add(-2 * time.Hour),
			End:   now.Add(1 * time.Hour),
			Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522},
			Kind:  application.KindConcert,
		},
		{
			Name:  "Event ended yesterday",
			Begin: now.Add(-1 * time.Hour),
			End:   now.Add(1 * time.Hour),
			Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522},
			Kind:  application.KindConcert,
		},
		{
			Name:  "Event running right now",
			Begin: now.Add(-1 * time.Hour),
			End:   now.Add(1 * time.Hour),
			Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522},
			Kind:  application.KindConcert,
		},
		{
			Name:  "Event starting later today",
			Begin: now.Add(30 * time.Minute),
			End:   now.Add(23 * time.Hour),
			Loc:   application.EventLocation{Lat: 48.8566, Lon: 2.3522},
			Kind:  application.KindConcert,
		},
	})

	// Bypass IsValid (which rejects terminated events) by rewriting the end
	// dates in the database once the events are stored: the retention window
	// (90 days, ADR 0012) keeps recently-ended events alive and purges only
	// the old ones.
	resp, err := putEvents(t, events)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode)

	records, err := app.FindAllRecords("events")
	require.NoError(t, err)
	require.Len(t, records, 4)

	for _, record := range records {
		switch record.GetString("name") {
		case "Event terminated 91 days ago":
			record.Set("begin", types.NowDateTime().Add(-92*24*time.Hour))
			record.Set("end", types.NowDateTime().Add(-91*24*time.Hour))
			require.NoError(t, app.Save(record))
		case "Event ended yesterday":
			record.Set("begin", types.NowDateTime().Add(-25*time.Hour))
			record.Set("end", types.NowDateTime().Add(-24*time.Hour))
			require.NoError(t, app.Save(record))
		}
	}

	require.NoError(t, server.DeleteExpiredEvents(app))

	records, err = app.FindAllRecords("events")
	require.NoError(t, err)
	require.Len(t, records, 3)
	for _, record := range records {
		require.NotEqual(t, "Event terminated 91 days ago", record.GetString("name"))
	}
}
