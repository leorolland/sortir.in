package application

import (
	"cmp"
	"slices"
	"time"

	// The program buckets rows into Paris days: the tz database must resolve
	// even in minimal containers that ship none.
	_ "time/tzdata"
)

// ProgramRowsPerKindPerDay caps how many events of one category one day may
// list on the landing program: volume-heavy categories would otherwise push
// everything else below the fold.
const ProgramRowsPerKindPerDay = 10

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
// window, the capped rows the program lists, and the masked (category, day)
// counts behind the reveal buttons.
type Program struct {
	Total  int             `json:"total"`
	Rows   []ProgramRow    `json:"rows"`
	Hidden []ProgramHidden `json:"hidden"`
}

type ProgramService interface {
	GetProgram(bounds Bounds, minDate, maxDate time.Time, kinds []Kind) (Program, error)
}

type program struct {
	eventRepository EventRepository
}

func NewProgram(eventRepository EventRepository) ProgramService {
	return &program{eventRepository: eventRepository}
}

// programCappedKinds mirrors the landing's labeled categories: only kinds
// with a label on the reveal button get capped — unclassified events carry
// no category name to put on one, so they stay uncapped.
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

// GetProgram caps the window's events at ProgramRowsPerKindPerDay per
// (category, day) — earliest first, the repository's begin-ascending order —
// and reports what it masked. Total counts every matching event, capped or
// not: it is the landing's headline number.
func (p *program) GetProgram(bounds Bounds, minDate, maxDate time.Time, kinds []Kind) (Program, error) {
	rows, err := p.eventRepository.ByBoundsAndBeginRange(bounds, minDate, maxDate, kinds)
	if err != nil {
		return Program{}, err
	}

	shown := make(map[programGroupKey]int)
	hidden := make(map[programGroupKey]int)
	listed := make([]ProgramRow, 0, len(rows))

	for _, row := range rows {
		if _, capped := programCappedKinds[row.Kind]; capped {
			key := programGroupKey{kind: row.Kind, day: row.Begin.In(programLocation).Format("2006-01-02")}
			if shown[key] >= ProgramRowsPerKindPerDay {
				hidden[key]++
				continue
			}
			shown[key]++
		}
		listed = append(listed, row)
	}

	return Program{
		Total:  len(rows),
		Rows:   listed,
		Hidden: programHiddenSlice(hidden),
	}, nil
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
