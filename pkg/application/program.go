package application

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	// The program buckets rows into Paris days: the tz database must resolve
	// even in minimal containers that ship none.
	_ "time/tzdata"
)

// ProgramRowsPerKindPerDay caps how many events of one labeled category one
// day may list on the landing program: volume-heavy categories would
// otherwise push everything else below the fold. The repository's capping
// query embeds this limit.
const ProgramRowsPerKindPerDay = 10

// ProgramRowsPerUnknownPerDay caps unclassified events the same way, a bit
// looser: they have no category name on the reveal button, only a count.
const ProgramRowsPerUnknownPerDay = 30

// ProgramChunkRows is the row target of one /api/program response: the
// service queries Paris days one by one until the chunk carries this many
// listed rows, so sparse windows come in one request and fat ones paginate.
// Day-aligned chunks keep the caps and masked counts exact — each chunk
// re-derives them from whole days.
const ProgramChunkRows = 120

// ProgramRow is one event listed on the landing program.
type ProgramRow struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Kind          Kind          `json:"kind"`
	Begin         time.Time     `json:"begin"`
	End           time.Time     `json:"end"`
	Loc           EventLocation `json:"loc"`
	Place         string        `json:"place"`
	Address       string        `json:"address"`
	Price         float64       `json:"price"`
	PriceCurrency string        `json:"price_currency"`
	Source        string        `json:"source"`
	Img           string        `json:"img"`
}

// CappedProgramRow is one listed program row with the raw count of its
// (category, day) group. The repository's capping query returns the count so
// the service can report masked rows without loading them: loading a France
// day caps ~2,700 raw events down to ~115 listed ones.
type CappedProgramRow struct {
	ProgramRow
	RawCount int
}

// ProgramHidden counts the events one (category, day) group masks behind its
// reveal button. Day is the group's Paris-local date, "2006-01-02".
type ProgramHidden struct {
	Kind  Kind   `json:"kind"`
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// Program is one landing program response: the headline total over the whole
// window, the capped rows the program lists, the masked (category, day)
// counts behind the reveal buttons, and the day to resume from. Only the
// first chunk (empty after_day) carries an authoritative Total; NextDay is
// empty once the window is walked through.
type Program struct {
	Total   int             `json:"total"`
	Rows    []ProgramRow    `json:"rows"`
	Hidden  []ProgramHidden `json:"hidden"`
	NextDay string          `json:"next_day"`
}

type ProgramService interface {
	GetProgram(bounds Bounds, minDate, maxDate time.Time, kinds []Kind, afterDay string) (Program, error)
}

type program struct {
	eventRepository EventRepository
}

func NewProgram(eventRepository EventRepository) ProgramService {
	return &program{eventRepository: eventRepository}
}

// programCappedKinds are the landing's labeled categories, which get the
// tighter cap. Everything else — unclassified or a stray slug — gets the
// loose cap: no category name on the button, only a count.
var programCappedKinds = map[Kind]struct{}{
	KindConcert: {}, KindTheater: {}, KindMovie: {}, KindFestival: {},
	KindParty: {}, KindKaraoke: {}, KindBusiness: {}, KindFoodDrinks: {},
	KindSports: {}, KindExhibitions: {}, KindHealthWellness: {}, KindCircus: {},
	KindWorkshop: {}, KindFleaMarket: {}, KindMarket: {}, KindSolidarity: {},
}

var programLocation = mustLoadParis()

func mustLoadParis() *time.Location {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		return time.UTC
	}
	return loc
}

// ProgramLabeledKinds returns the slugs that get the tight per-day cap, in a
// stable order. The repository embeds them in its capping SQL.
func ProgramLabeledKinds() []Kind {
	kinds := make([]Kind, 0, len(programCappedKinds))
	for kind := range programCappedKinds {
		kinds = append(kinds, kind)
	}
	slices.Sort(kinds)
	return kinds
}

// programGroupKey buckets the cap per (category, Paris-local day).
type programGroupKey struct {
	kind Kind
	day  string
}

// GetProgram serves one chunk of the landing program. It walks the window
// Paris day by Paris day, asking the repository for each day's capped rows
// (the cap lives in the capping query: ten listed rows per labeled category
// and day, thirty for unclassified ones, earliest first), and stops once the
// chunk carries ProgramChunkRows listed rows. Total counts every matching
// event in the whole window; it falls back to a COUNT query only when the
// walk stops before the window's end, since each day's raw counts sum to the
// exact total once every day has been visited. NextDay names the first day
// the chunk did not return, empty when the window is walked through.
func (p *program) GetProgram(bounds Bounds, minDate, maxDate time.Time, kinds []Kind, afterDay string) (Program, error) {
	firstChunk := afterDay == ""
	chunkStart := minDate
	if !firstChunk {
		dayStart, err := time.ParseInLocation("2006-01-02", afterDay, programLocation)
		if err != nil {
			return Program{}, fmt.Errorf("invalid after_day: %w", err)
		}
		chunkStart = dayStart
		if chunkStart.Before(minDate) {
			chunkStart = minDate
		}
	}
	if !chunkStart.Before(maxDate) {
		return Program{}, nil
	}

	var listed []ProgramRow
	hidden := make(map[programGroupKey]int)
	rawSeen := 0
	nextDay := ""

	day := chunkStart
	for day.Before(maxDate) {
		dayEnd := programNextParisMidnight(day)
		queryMax := dayEnd.Add(-time.Millisecond)
		if maxDate.Before(dayEnd) {
			queryMax = maxDate
		}

		rows, err := p.eventRepository.CappedByBoundsAndBeginRange(bounds, day, queryMax, kinds)
		if err != nil {
			return Program{}, err
		}

		dayKey := day.In(programLocation).Format("2006-01-02")
		type groupStat struct{ raw, listed int }
		groups := make(map[programGroupKey]groupStat, len(rows))
		for _, row := range rows {
			key := programGroupKey{kind: row.Kind, day: dayKey}
			stat := groups[key]
			stat.raw = row.RawCount
			stat.listed++
			groups[key] = stat
			listed = append(listed, row.ProgramRow)
		}
		for key, stat := range groups {
			rawSeen += stat.raw
			if stat.raw > stat.listed {
				hidden[key] = stat.raw - stat.listed
			}
		}

		day = dayEnd
		if len(listed) >= ProgramChunkRows && day.Before(maxDate) {
			// the threshold is reached, but only hand a cursor back when
			// something actually follows: a festival's last fat day must
			// close the walk, not open an empty request
			more, err := p.eventRepository.ExistsByBoundsAndBeginRange(bounds, day, maxDate, kinds)
			if err != nil {
				return Program{}, err
			}
			if more {
				nextDay = day.In(programLocation).Format("2006-01-02")
			}
			break
		}
	}

	total := 0
	if firstChunk {
		if nextDay == "" {
			total = rawSeen
		} else {
			var err error
			total, err = p.eventRepository.CountByBoundsAndBeginRange(bounds, minDate, maxDate, kinds)
			if err != nil {
				return Program{}, err
			}
		}
	}

	return Program{
		Total:   total,
		Rows:    listed,
		Hidden:  programHiddenSlice(hidden),
		NextDay: nextDay,
	}, nil
}

// programNextParisMidnight returns the instant of the Paris midnight that
// follows t's Paris day. time.Date normalizes a day overflow, so DST
// transitions still land on a midnight.
func programNextParisMidnight(t time.Time) time.Time {
	local := t.In(programLocation)
	return time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, programLocation)
}

// programHiddenSlice flattens the masked counts, day then kind, so the
// payload is stable across identical requests.
func programHiddenSlice(hidden map[programGroupKey]int) []ProgramHidden {
	out := make([]ProgramHidden, 0, len(hidden))
	for key, count := range hidden {
		out = append(out, ProgramHidden{Kind: key.kind, Day: key.day, Count: count})
	}
	slices.SortFunc(out, func(a, b ProgramHidden) int {
		if c := cmp.Compare(a.Day, b.Day); c != 0 {
			return c
		}
		return cmp.Compare(a.Kind, b.Kind)
	})
	return out
}
