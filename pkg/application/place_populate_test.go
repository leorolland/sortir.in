package application

import (
	"errors"
	"slices"
	"testing"
)

type fakePlaceCollector struct {
	places []Place
	err    error
}

func (c *fakePlaceCollector) CollectAll() ([]Place, error) {
	return c.places, c.err
}

type fakePlaceSaver struct {
	batches [][]Place
	err     error
}

func (s *fakePlaceSaver) SavePlaces(places []Place) error {
	if s.err != nil {
		return s.err
	}
	s.batches = append(s.batches, places)
	return nil
}

func TestPlacePopulatorBatchesSaves(t *testing.T) {
	places := make([]Place, placeSaveBatchSize+1)
	for i := range places {
		places[i] = Place{Name: "place", URL: "https://source/place"}
	}

	collector := &fakePlaceCollector{places: places}
	saver := &fakePlaceSaver{}
	populator := NewPlacePopulator(collector, saver)

	if err := populator.PopulateAll(); err != nil {
		t.Fatalf("PopulateAll() error = %v", err)
	}

	if len(saver.batches) != 2 {
		t.Fatalf("expected 2 batches, got %d", len(saver.batches))
	}
	if len(saver.batches[0]) != placeSaveBatchSize || len(saver.batches[1]) != 1 {
		t.Errorf("unexpected batch sizes %d and %d", len(saver.batches[0]), len(saver.batches[1]))
	}
	if !slices.EqualFunc(saver.batches[0], places[:placeSaveBatchSize], func(a, b Place) bool { return a.Name == b.Name }) {
		t.Error("first batch content mismatch")
	}
}

func TestPlacePopulatorPropagatesErrors(t *testing.T) {
	collectorErr := errors.New("collect failed")
	populator := NewPlacePopulator(&fakePlaceCollector{err: collectorErr}, &fakePlaceSaver{})
	if err := populator.PopulateAll(); !errors.Is(err, collectorErr) {
		t.Errorf("PopulateAll() error = %v, want %v", err, collectorErr)
	}

	saveErr := errors.New("save failed")
	populator = NewPlacePopulator(&fakePlaceCollector{places: []Place{{Name: "x", URL: "u", Loc: EventLocation{Lat: 1, Lon: 1}}}}, &fakePlaceSaver{err: saveErr})
	if err := populator.PopulateAll(); !errors.Is(err, saveErr) {
		t.Errorf("PopulateAll() error = %v, want %v", err, saveErr)
	}
}
