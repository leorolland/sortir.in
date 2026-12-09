package application

import (
	"fmt"
	"log/slog"
)

// Place is a permanent venue shown on the map independently of the event
// cycle: it has no dates and is refreshed by a much slower collection run
// (see docs/adr/0016-permanent-places.md).
type Place struct {
	Name string
	Kind PlaceKind
	// Loc reuses the events' geo point shape (lat/lon plus the optional
	// city from the source address): both collections store the same
	// GeoPoint column layout.
	Loc         EventLocation
	Address     string
	Description string
	// Fame ranks the place's notoriety from 1 (anonymous) to 5 (city
	// landmark); it drives pin size and zoom visibility on the map.
	Fame int
	// URL is the source's stable page for the place; it is the upsert key.
	URL     string
	Website string
	Phone   string
	Source  string
}

// Fame clamps p.Fame into the 1-5 ladder: sources may omit the field
// entirely and nobody trusts open-data integers.
func (p *Place) FameClamped() int {
	if p.Fame < 1 {
		return 1
	}
	if p.Fame > 5 {
		return 5
	}
	return p.Fame
}

func (p Place) IsValid() bool {
	return p.Name != "" && p.URL != "" && p.Loc.Lat != 0 && p.Loc.Lon != 0
}

// PlacePin is one place rendered on the map. Unlike event pins it is not an
// aggregate: one place is one pin, and it carries everything the popup
// shows, so a click needs no follow-up fetch.
type PlacePin struct {
	Loc         EventLocation `json:"loc"`
	Kind        PlaceKind     `json:"kind"`
	Name        string        `json:"name"`
	Address     string        `json:"address,omitempty"`
	Description string        `json:"description,omitempty"`
	Phone       string        `json:"phone,omitempty"`
	Website     string        `json:"website,omitempty"`
	Fame        int           `json:"fame"`
}

//go:generate go run github.com/golang/mock/mockgen -destination=mocks/mock_place_repository.go -package=applicationmocks github.com/leorolland/sortir.in/pkg/application PlaceRepository
type PlaceRepository interface {
	InBounds(bounds Bounds) ([]PlacePin, error)
}

type PlacesService interface {
	GetPlaces(bounds Bounds) ([]PlacePin, error)
}

type places struct {
	placeRepository PlaceRepository
}

func NewPlaces(placeRepository PlaceRepository) PlacesService {
	return &places{placeRepository: placeRepository}
}

func (p *places) GetPlaces(bounds Bounds) ([]PlacePin, error) {
	return p.placeRepository.InBounds(bounds)
}

// PlaceCollector collects permanent places from one nationwide source. Like
// GlobalCollector for events there is no per-location query: one run covers
// the whole dataset, and runs are much rarer than event collections.
type PlaceCollector interface {
	CollectAll() ([]Place, error)
}

type PlaceSaver interface {
	SavePlaces(places []Place) error
}

// placeSaveBatchSize bounds each SavePlaces call: the write path upserts one
// row per place, so the full dataset must not arrive in a single request.
const placeSaveBatchSize = 1000

type placePopulator struct {
	collector PlaceCollector
	saver     PlaceSaver
}

func NewPlacePopulator(collector PlaceCollector, saver PlaceSaver) placePopulator {
	return placePopulator{collector: collector, saver: saver}
}

func (p *placePopulator) PopulateAll() error {
	placesCollected, err := p.collector.CollectAll()
	if err != nil {
		return err
	}

	slog.Info("Saving places", "count", len(placesCollected))
	for start := 0; start < len(placesCollected); start += placeSaveBatchSize {
		end := min(start+placeSaveBatchSize, len(placesCollected))
		if err := p.saver.SavePlaces(placesCollected[start:end]); err != nil {
			return fmt.Errorf("failed to save places batch %d-%d: %w", start, end, err)
		}
	}
	return nil
}
