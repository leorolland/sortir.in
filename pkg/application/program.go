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
// otherwise push everything else below the fold.
const ProgramRowsPerKindPerDay = 10

// ProgramRowsPerUnknownPerDay caps unclassified events the same way, a bit
// looser: they have no category name on the reveal button, only a count.
const ProgramRowsPerUnknownPerDay = 30

// ProgramChunkRows is the row target of one /api/program response: the
// service walks Paris days until the chunk carries this many listed rows, so
// sparse windows come in one request and fat ones paginate. Day-aligned
// chunks keep the caps and masked counts exact — each chunk re-derives them
// from whole days.
const ProgramChunkRows = 120

// ProgramChunkQueryLimit bounds the rows one chunk loads from the database,
// so a request's memory stays flat however big the window is. A chunk whose
// query hits the limit refetches its last, possibly incomplete day from its
// own start.
const ProgramChunkQueryLimit = 4000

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

// programGroupKey buckets the cap per (category, Paris-local day).
type programGroupKey struct {
	kind Kind
	day  string
}

// programCapFor returns the listed-rows cap for one kind.
func programCapFor(kind Kind) int {
	if _, labeled := programCappedKinds[kind]; labeled {
		return ProgramRowsPerKindPerDay
	}
	return ProgramRowsPerUnknownPerDay
}

// GetProgram serves one chunk of the landing program. It loads the window's
// events from afterDay's Paris midnight (or from minDate on the first chunk),
// caps them at ten listed rows per labeled category and day — thirty for
// unclassified ones, earliest first, the repository's begin-ascending order —
// and reports what it masked for the days it returns. Total counts every
// matching event in the whole window; computing it costs an extra query only
// when the chunk stops early. NextDay names the first day the chunk did not
// return, empty when the window is walked through.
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

	rows, err := p.eventRepository.ByBoundsAndBeginRange(bounds, chunkStart, maxDate, kinds, ProgramChunkQueryLimit)
	if err != nil {
		return Program{}, err
	}

	listed, hidden, nextDay := programChunk(rows)

	total := 0
	if firstChunk {
		if nextDay == "" {
			// the walk consumed the whole loaded set and the set is
			// complete: its length is the window total, no count query
			total = len(rows)
		} else {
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

// programDayBlock groups the ordered rows of one Paris day: the capping is
// decided per whole day, so a chunk always returns complete days.
type programDayBlock struct {
	day  string
	rows []ProgramRow
}

// programChunk walks the ordered rows day by day, caps every (category, day)
// group, and stops once the chunk carries ProgramChunkRows listed rows. A
// query that hit the load limit leaves its last day's contents unsure: that
// day is left out for the next chunk to refetch from its own start — unless
// nothing else was returned, where returning it keeps the pagination moving
// at the cost of an undercounted mask.
func programChunk(rows []ProgramRow) ([]ProgramRow, map[programGroupKey]int, string) {
	truncated := len(rows) >= ProgramChunkQueryLimit

	var blocks []programDayBlock
	for _, row := range rows {
		day := row.Begin.In(programLocation).Format("2006-01-02")
		if len(blocks) == 0 || blocks[len(blocks)-1].day != day {
			blocks = append(blocks, programDayBlock{day: day})
		}
		last := &blocks[len(blocks)-1]
		last.rows = append(last.rows, row)
	}

	shown := make(map[programGroupKey]int)
	hidden := make(map[programGroupKey]int)
	listed := make([]ProgramRow, 0, ProgramChunkRows+ProgramRowsPerKindPerDay)
	nextDay := ""

	for i, block := range blocks {
		last := i == len(blocks)-1
		if last && truncated && len(listed) > 0 {
			nextDay = block.day
			break
		}
		for _, row := range block.rows {
			key := programGroupKey{kind: row.Kind, day: block.day}
			if shown[key] >= programCapFor(row.Kind) {
				hidden[key]++
				continue
			}
			shown[key]++
			listed = append(listed, row)
		}
		if len(listed) >= ProgramChunkRows && !last {
			nextDay = blocks[i+1].day
			break
		}
	}

	// truncated data may hold days beyond the loaded set: always hand a
	// cursor back so the walk resumes
	if nextDay == "" && truncated && len(blocks) > 0 {
		nextDay = nextParisDay(blocks[len(blocks)-1].day)
	}

	return listed, hidden, nextDay
}

// nextParisDay returns the calendar day after a "2006-01-02" Paris day,
// normalized through the location so DST shifts stay midnights.
func nextParisDay(day string) string {
	parsed, err := time.ParseInLocation("2006-01-02", day, programLocation)
	if err != nil {
		return day
	}
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day()+1, 0, 0, 0, 0, programLocation).Format("2006-01-02")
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
