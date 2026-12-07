package application

import (
	"errors"
	"time"
)

type Bounds struct {
	North float64
	South float64
	East  float64
	West  float64
}

// ErrEventNotFound is returned by EventRepository.ByID when no event matches
// the requested id.
var ErrEventNotFound = errors.New("event not found")

//go:generate go run github.com/golang/mock/mockgen -destination=mocks/mock_event_repository.go -package=applicationmocks github.com/leorolland/sortir.in/pkg/application EventRepository
type EventRepository interface {
	ByBoundsAndDateRange(bounds Bounds, minDate, maxDate time.Time) ([]Pin, error)
	// ByID returns the event with the given id, or an error wrapping
	// ErrEventNotFound when it does not exist.
	ByID(id string) (Event, error)
	// IDsEndingAfter returns lightweight (id, end) references for every event
	// whose end is at or after minEnd, ordered by id. Meant for URL listings
	// (the sitemap), where loading full events would be wasteful.
	IDsEndingAfter(minEnd time.Time) ([]EventIDEnd, error)
	// CitiesWithActiveEvents returns the distinct city names found in the
	// events' loc JSON, each with its number of active (end >= now) events,
	// most active first. Events whose loc carries no city never appear.
	CitiesWithActiveEvents(now time.Time) ([]CityEventCount, error)
	// ActiveEventsByCity returns up to limit events in the given city whose
	// end is at or after now, earliest begin first.
	ActiveEventsByCity(city string, now time.Time, limit int) ([]CityEvent, error)
	// CappedByBoundsAndBeginRange returns the events beginning inside
	// [minDate, maxDate] and the bounds, restricted to kinds when non-empty,
	// capped at ProgramRowsPerKindPerDay listed rows per labeled category —
	// ProgramRowsPerUnknownPerDay for the others — earliest first, each row
	// carrying its group's raw count. The cap applies per category within the
	// range, so callers pass one Paris day as the range to get day-aligned
	// capping. Unlike the pins window (which matches on end), the landing
	// program lists events that have not started yet.
	CappedByBoundsAndBeginRange(bounds Bounds, minDate, maxDate time.Time, kinds []Kind) ([]CappedProgramRow, error)
	// CountByBoundsAndBeginRange counts the events ByBoundsAndBeginRange
	// would return, without loading them.
	CountByBoundsAndBeginRange(bounds Bounds, minDate, maxDate time.Time, kinds []Kind) (int, error)
	// ExistsByBoundsAndBeginRange reports whether any event
	// CappedByBoundsAndBeginRange would see exists in [minDate, maxDate] and
	// the bounds. The indexed lookup stops at the first match, so it is the
	// cheap "is there anything left" probe behind the chunk cursor.
	ExistsByBoundsAndBeginRange(bounds Bounds, minDate, maxDate time.Time, kinds []Kind) (bool, error)
}

// EventIDEnd is a lightweight event reference carrying only the fields needed
// to build URL listings.
type EventIDEnd struct {
	ID  string
	End time.Time
}

// CityEventCount is one distinct city found in the events' loc JSON, with the
// number of its active events.
type CityEventCount struct {
	Name  string
	Count int
}

// CityEvent is a lightweight event reference for the city pages (/villes/):
// the id the page links to plus the fields it renders.
type CityEvent struct {
	ID    string
	Name  string
	Begin time.Time
	End   time.Time
	Loc   EventLocation
	Place string
	Img   string
}
