package application_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/leorolland/sortir.in/pkg/application"
	applicationmocks "github.com/leorolland/sortir.in/pkg/application/mocks"
	"github.com/stretchr/testify/require"
)

type programFixture struct {
	ctrl  *gomock.Controller
	repo  *applicationmocks.MockEventRepository
	service application.ProgramService
}

func newProgramFixture(t *testing.T) *programFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := applicationmocks.NewMockEventRepository(ctrl)
	return &programFixture{
		ctrl:    ctrl,
		repo:    repo,
		service: application.NewProgram(repo),
	}
}

func programRow(id string, kind application.Kind, begin time.Time) application.ProgramRow {
	return application.ProgramRow{
		ID:    id,
		Name:  "Event " + id,
		Kind:  kind,
		Begin: begin,
		End:   begin.Add(2 * time.Hour),
		Loc:   application.EventLocation{Lat: 48.85, Lon: 2.35},
		Place: "Place " + id,
	}
}

// programDay returns a UTC instant whose Paris-local date is day at some
// hour: 2026-12-08 is exercised at 10:00 Paris = 09:00 UTC in winter.
func programDay(day string, hourUTC int) time.Time {
	base, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return base.Add(time.Duration(hourUTC) * time.Hour)
}

func TestGetProgram(t *testing.T) {
	window := struct{ min, max time.Time }{
		min: time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC),
		max: time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC),
	}
	bounds := application.Bounds{North: 51.5, South: 41, East: 9.8, West: -5.5}

	t.Run("caps a volume kind at ten per day and reports the masked rest", func(t *testing.T) {
		f := newProgramFixture(t)
		var rows []application.ProgramRow
		for i := 0; i < 12; i++ {
			rows = append(rows, programRow(fmt.Sprintf("m%02d", i), application.KindMarket, programDay("2026-12-08", 9).Add(time.Duration(i)*10*time.Minute)))
		}
		f.repo.EXPECT().
			ByBoundsAndBeginRange(bounds, window.min, window.max, gomock.Nil()).
			Return(rows, nil)

		program, err := f.service.GetProgram(bounds, window.min, window.max, nil)
		require.NoError(t, err)
		require.Equal(t, 12, program.Total)
		require.Len(t, program.Rows, 10)
		// earliest begin first: the ten listed are the ten earliest
		for i, row := range program.Rows {
			require.Equal(t, fmt.Sprintf("m%02d", i), row.ID)
		}
		require.Equal(t, []application.ProgramHidden{
			{Kind: application.KindMarket, Day: "2026-12-08", Count: 2},
		}, program.Hidden)
	})

	t.Run("caps each day independently", func(t *testing.T) {
		f := newProgramFixture(t)
		day1 := programDay("2026-12-08", 9)  // 10:00 Paris
		day2 := programDay("2026-12-09", 9)  // 10:00 Paris
		rows := []application.ProgramRow{}
		for i := 0; i < 6; i++ {
			rows = append(rows, programRow(fmt.Sprintf("a%d", i), application.KindMarket, day1.Add(time.Duration(i)*time.Minute)))
			rows = append(rows, programRow(fmt.Sprintf("b%d", i), application.KindMarket, day2.Add(time.Duration(i)*time.Minute)))
		}
		f.repo.EXPECT().
			ByBoundsAndBeginRange(bounds, window.min, window.max, gomock.Nil()).
			Return(rows, nil)

		program, err := f.service.GetProgram(bounds, window.min, window.max, nil)
		require.NoError(t, err)
		require.Equal(t, 12, program.Total)
		require.Len(t, program.Rows, 12)
		require.Empty(t, program.Hidden)
	})

	t.Run("buckets days by Paris local time, not UTC", func(t *testing.T) {
		f := newProgramFixture(t)
		// 23:30 UTC on the 7th is 00:30 on the 8th in Paris — the night
		// market joins the 8th's group, which the ten daytime markets fill:
		// UTC bucketing would split them into two uncapped groups.
		rows := []application.ProgramRow{programRow("night", application.KindMarket, time.Date(2026, 12, 7, 23, 30, 0, 0, time.UTC))}
		for i := 0; i < 10; i++ {
			rows = append(rows, programRow(fmt.Sprintf("d%d", i), application.KindMarket, programDay("2026-12-08", 9).Add(time.Duration(i)*time.Minute)))
		}
		f.repo.EXPECT().
			ByBoundsAndBeginRange(bounds, window.min, window.max, gomock.Nil()).
			Return(rows, nil)

		program, err := f.service.GetProgram(bounds, window.min, window.max, nil)
		require.NoError(t, err)
		require.Len(t, program.Rows, 10) // night + the nine earliest daytime markets
		require.Equal(t, []application.ProgramHidden{
			{Kind: application.KindMarket, Day: "2026-12-08", Count: 1},
		}, program.Hidden)
	})

	t.Run("leaves unclassified events uncapped", func(t *testing.T) {
		f := newProgramFixture(t)
		var rows []application.ProgramRow
		for i := 0; i < 15; i++ {
			rows = append(rows, programRow(fmt.Sprintf("u%02d", i), application.KindUnknown, window.min.Add(time.Duration(i)*time.Hour)))
		}
		f.repo.EXPECT().
			ByBoundsAndBeginRange(bounds, window.min, window.max, gomock.Nil()).
			Return(rows, nil)

		program, err := f.service.GetProgram(bounds, window.min, window.max, nil)
		require.NoError(t, err)
		require.Len(t, program.Rows, 15)
		require.Empty(t, program.Hidden)
	})

	t.Run("sorts hidden groups by day then kind", func(t *testing.T) {
		f := newProgramFixture(t)
		day1 := programDay("2026-12-08", 9)
		day2 := programDay("2026-12-09", 9)
		rows := []application.ProgramRow{}
		for i := 0; i < 11; i++ {
			rows = append(rows, programRow(fmt.Sprintf("mk%d", i), application.KindMarket, day1.Add(time.Duration(i)*time.Minute)))
			rows = append(rows, programRow(fmt.Sprintf("cn%d", i), application.KindConcert, day2.Add(time.Duration(i)*time.Minute)))
		}
		f.repo.EXPECT().
			ByBoundsAndBeginRange(bounds, window.min, window.max, gomock.Nil()).
			Return(rows, nil)

		program, err := f.service.GetProgram(bounds, window.min, window.max, nil)
		require.NoError(t, err)
		require.Equal(t, []application.ProgramHidden{
			{Kind: application.KindMarket, Day: "2026-12-08", Count: 1},
			{Kind: application.KindConcert, Day: "2026-12-09", Count: 1},
		}, program.Hidden)
	})

	t.Run("empty window", func(t *testing.T) {
		f := newProgramFixture(t)
		f.repo.EXPECT().
			ByBoundsAndBeginRange(bounds, window.min, window.max, gomock.Nil()).
			Return([]application.ProgramRow{}, nil)

		program, err := f.service.GetProgram(bounds, window.min, window.max, nil)
		require.NoError(t, err)
		require.Equal(t, 0, program.Total)
		require.Equal(t, []application.ProgramRow{}, program.Rows)
		require.Equal(t, []application.ProgramHidden{}, program.Hidden)
	})

	t.Run("propagates repository errors", func(t *testing.T) {
		f := newProgramFixture(t)
		f.repo.EXPECT().
			ByBoundsAndBeginRange(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(nil, fmt.Errorf("db down"))

		_, err := f.service.GetProgram(bounds, window.min, window.max, nil)
		require.Error(t, err)
	})
}
