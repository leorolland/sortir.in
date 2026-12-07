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
	ctrl    *gomock.Controller
	repo    *applicationmocks.MockEventRepository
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

func cappedRow(row application.ProgramRow, raw int) application.CappedProgramRow {
	return application.CappedProgramRow{ProgramRow: row, RawCount: raw}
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

func parisDayStart(day string) time.Time {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		panic(err)
	}
	parsed, err := time.ParseInLocation(time.DateOnly, day, loc)
	if err != nil {
		panic(err)
	}
	return parsed
}

func programParis(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Paris")
	require.NoError(t, err)
	return loc
}

// fullDayRows returns the capped rows of one fat day: kindsPerDay labeled
// kinds each capped at ten listed rows, the repository reporting twelve raw
// events behind each group.
func fullDayRows(day string, minuteUTC int, kinds []application.Kind, prefix string) []application.CappedProgramRow {
	var rows []application.CappedProgramRow
	begin := programDay(day, minuteUTC)
	for i, kind := range kinds {
		for j := 0; j < 10; j++ {
			row := programRow(fmt.Sprintf("%s-%s-%02d", prefix, kind, j), kind, begin.Add(time.Duration(10*i+j)*time.Minute))
			rows = append(rows, cappedRow(row, 12))
		}
	}
	return rows
}

func TestGetProgram(t *testing.T) {
	bounds := application.Bounds{North: 51.5, South: 41, East: 9.8, West: -5.5}

	t.Run("walks Paris day by day and sums the raw counts for the total", func(t *testing.T) {
		f := newProgramFixture(t)
		min := time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC) // 21:00 Paris
		max := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)  // 03:00 Paris
		kinds := []application.Kind{application.KindMarket}

		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, min, parisDayStart("2026-12-08").Add(-time.Millisecond), kinds).
			Return([]application.CappedProgramRow{
				cappedRow(programRow("a1", application.KindMarket, time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)), 3),
			}, nil)
		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, parisDayStart("2026-12-08"), parisDayStart("2026-12-09").Add(-time.Millisecond), kinds).
			Return([]application.CappedProgramRow{}, nil)
		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, parisDayStart("2026-12-09"), max, kinds).
			Return([]application.CappedProgramRow{
				cappedRow(programRow("c1", application.KindMarket, time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC)), 5),
			}, nil)

		program, err := f.service.GetProgram(bounds, min, max, kinds, "")
		require.NoError(t, err)
		require.Equal(t, 8, program.Total) // 3 + 0 + 5, no COUNT query
		require.Len(t, program.Rows, 2)
		require.Equal(t, []application.ProgramHidden{
			{Kind: application.KindMarket, Day: "2026-12-07", Count: 2},
			{Kind: application.KindMarket, Day: "2026-12-09", Count: 4},
		}, program.Hidden)
		require.Empty(t, program.NextDay)
	})

	t.Run("stops after a day that reaches the chunk target and counts the window", func(t *testing.T) {
		f := newProgramFixture(t)
		min := time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)
		max := time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC)

		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, min, parisDayStart("2026-12-08").Add(-time.Millisecond), gomock.Nil()).
			Return([]application.CappedProgramRow{}, nil)
		// sixteen labeled kinds, ten listed each: 160 rows, past the 120
		// target — day two stays behind the cursor and the total needs a
		// COUNT query
		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, parisDayStart("2026-12-08"), parisDayStart("2026-12-09").Add(-time.Millisecond), gomock.Nil()).
			Return(fullDayRows("2026-12-08", 9, application.ProgramLabeledKinds(), "d1"), nil)
		f.repo.EXPECT().
			CountByBoundsAndBeginRange(bounds, min, max, gomock.Nil()).
			Return(16*12+40, nil)
		f.repo.EXPECT().
			ExistsByBoundsAndBeginRange(bounds, parisDayStart("2026-12-09"), max, gomock.Nil()).
			Return(true, nil)

		program, err := f.service.GetProgram(bounds, min, max, nil, "")
		require.NoError(t, err)
		require.Equal(t, 16*12+40, program.Total)
		require.Len(t, program.Rows, 16*10)
		require.Equal(t, "2026-12-08", program.Rows[0].Begin.In(programParis(t)).Format("2006-01-02"))
		require.Len(t, program.Hidden, 16) // twelve raw minus ten listed per kind
		require.Equal(t, "2026-12-09", program.NextDay)
	})

	t.Run("keeps walking when the threshold is only reached on the last day", func(t *testing.T) {
		f := newProgramFixture(t)
		min := time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)
		max := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)

		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, min, parisDayStart("2026-12-08").Add(-time.Millisecond), gomock.Nil()).
			Return([]application.CappedProgramRow{}, nil)
		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, parisDayStart("2026-12-08"), parisDayStart("2026-12-09").Add(-time.Millisecond), gomock.Nil()).
			Return([]application.CappedProgramRow{
				cappedRow(programRow("sparse", application.KindMarket, time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)), 1),
			}, nil)
		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, parisDayStart("2026-12-09"), max, gomock.Nil()).
			Return(fullDayRows("2026-12-09", 23, application.ProgramLabeledKinds(), "d2"), nil)

		program, err := f.service.GetProgram(bounds, min, max, nil, "")
		require.NoError(t, err)
		require.Len(t, program.Rows, 1+16*10)
		require.Empty(t, program.NextDay)
		require.Len(t, program.Hidden, 16) // the last day's masks, not the sparse one's
	})

	t.Run("resumes from after_day at its Paris midnight without recounting", func(t *testing.T) {
		f := newProgramFixture(t)
		min := time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)
		max := time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC)

		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, parisDayStart("2026-12-09"), parisDayStart("2026-12-10").Add(-time.Millisecond), gomock.Nil()).
			Return(fullDayRows("2026-12-09", 9, application.ProgramLabeledKinds(), "d2"), nil)
		f.repo.EXPECT().
			ExistsByBoundsAndBeginRange(bounds, parisDayStart("2026-12-10"), max, gomock.Nil()).
			Return(true, nil)

		program, err := f.service.GetProgram(bounds, min, max, nil, "2026-12-09")
		require.NoError(t, err)
		require.Equal(t, 0, program.Total) // chunks never recount
		require.Len(t, program.Rows, 16*10)
		require.Equal(t, "2026-12-10", program.NextDay)
	})

	t.Run("closes the walk when nothing follows the fat day", func(t *testing.T) {
		f := newProgramFixture(t)
		min := time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)
		max := time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC)

		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, min, parisDayStart("2026-12-08").Add(-time.Millisecond), gomock.Nil()).
			Return([]application.CappedProgramRow{}, nil)
		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, parisDayStart("2026-12-08"), parisDayStart("2026-12-09").Add(-time.Millisecond), gomock.Nil()).
			Return(fullDayRows("2026-12-08", 9, application.ProgramLabeledKinds(), "only"), nil)
		// a festival's last day: past the target, but the indexed probe
		// finds nothing after it — no cursor, no COUNT query, the raw
		// counts already sum to the window total
		f.repo.EXPECT().
			ExistsByBoundsAndBeginRange(bounds, parisDayStart("2026-12-09"), max, gomock.Nil()).
			Return(false, nil)

		program, err := f.service.GetProgram(bounds, min, max, nil, "")
		require.NoError(t, err)
		require.Equal(t, 16*12, program.Total)
		require.Len(t, program.Rows, 16*10)
		require.Empty(t, program.NextDay)
	})

	t.Run("keeps listing when sparse days stay under the chunk target", func(t *testing.T) {
		f := newProgramFixture(t)
		min := time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC) // 21:00 Paris
		max := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)

		for i, day := range []string{"2026-12-07", "2026-12-08"} {
			var rows []application.CappedProgramRow
			for j := 0; j < 3; j++ {
				rows = append(rows, cappedRow(
					programRow(fmt.Sprintf("%s-%d", day, j), application.KindMarket, programDay(day, 9+10+j)),
					3,
				))
			}
			// the first day starts at the window's min, not at midnight
			dayStart := min
			if i > 0 {
				dayStart = parisDayStart(day)
			}
			f.repo.EXPECT().
				CappedByBoundsAndBeginRange(bounds,
					dayStart, parisDayStart(nextDayOf(day)).Add(-time.Millisecond),
					gomock.Nil()).
				Return(rows, nil)
		}
		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(bounds, parisDayStart("2026-12-09"), max, gomock.Nil()).
			Return([]application.CappedProgramRow{}, nil)

		program, err := f.service.GetProgram(bounds, min, max, nil, "")
		require.NoError(t, err)
		require.Len(t, program.Rows, 6)
		require.Equal(t, 6, program.Total) // 3 + 3 + 0
		require.Empty(t, program.Hidden)
		require.Empty(t, program.NextDay)
	})

	t.Run("rejects an invalid after_day", func(t *testing.T) {
		f := newProgramFixture(t)
		_, err := f.service.GetProgram(bounds,
			time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC),
			nil, "not-a-date")
		require.Error(t, err)
	})

	t.Run("empty window past the cursor", func(t *testing.T) {
		f := newProgramFixture(t)
		program, err := f.service.GetProgram(bounds,
			time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC),
			nil, "2026-12-20")
		require.NoError(t, err)
		require.Equal(t, application.Program{}, program)
	})

	t.Run("propagates repository errors", func(t *testing.T) {
		f := newProgramFixture(t)
		f.repo.EXPECT().
			CappedByBoundsAndBeginRange(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(nil, fmt.Errorf("db down"))

		_, err := f.service.GetProgram(bounds,
			time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC),
			nil, "")
		require.Error(t, err)
	})
}

// nextDayOf returns the calendar day after a "2006-01-02" day string.
func nextDayOf(day string) string {
	parsed, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return parsed.AddDate(0, 0, 1).Format(time.DateOnly)
}
