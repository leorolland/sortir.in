package main

import (
	"log/slog"
	"os"
	"strconv"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/leorolland/sortir.in/pkg/infrastructure/client/pb"
	"github.com/leorolland/sortir.in/pkg/infrastructure/collector"
)

const serverURL = "http://localhost:8090"

func main() {
	if len(os.Args) < 2 {
		slog.Error("Missing argument. Usage: populate <city_limit> | populate places")
		os.Exit(1)
	}

	if os.Args[1] == "places" {
		populatePlaces()
		return
	}

	populateEvents(os.Args[1])
}

// populateEvents runs the fast event collection over the first <limit>
// cities of the iterator.
func populateEvents(limitArg string) {
	limit, err := strconv.Atoi(limitArg)
	if err != nil {
		slog.Error("Invalid limit argument. Must be an integer", "error", err)
		os.Exit(1)
	}

	compositeCollector := collector.NewCompositeCollector(
		collector.NewAllEventsCollector(),
		collector.NewBobineCollector(),
		collector.NewParisEventsCollector(),
		collector.NewInfomaniakCollector(),
		collector.NewOpenAgendaCollector(),
		collector.NewDataTourismeCollector(),
		collector.NewJDSCollector(),
	)

	eventSaver := pb.NewPBClient(serverURL)
	populator := application.NewPopulator(compositeCollector, eventSaver)

	globalPopulator := application.NewGlobalPopulator(collector.NewMarchesDeFranceCollector(), eventSaver)
	slog.Info("Populating nationwide events")
	if err := globalPopulator.PopulateAll(); err != nil {
		slog.Error("Failed to populate nationwide events", "error", err)
	}

	slog.Info("Populating events", "location_limit", limit)

	iterator := application.NewEuropeCitiesIterator()
	locationsProcessed := 0

	for locationsProcessed < limit {
		location := iterator.Next()
		if location == nil {
			slog.Info("No more locations available")
			break
		}

		slog.Info("Processing location", "city", location.City)

		err := populator.Populate(*location)
		if err != nil {
			slog.Error("Failed to populate events", "city", location.City, "error", err)
			continue
		}

		locationsProcessed++
		slog.Info("Events populated successfully", "city", location.City)
	}

	slog.Info("All locations processed", "count", locationsProcessed)
}

// populatePlaces runs the slow permanent-places collection: one crawl of
// the DATAtourisme open-data POIs (open license), saved to PUT /api/places.
// It is meant to be run rarely (the dataset barely changes); see ADR 0016.
func populatePlaces() {
	saver := pb.NewPBClient(serverURL)
	populator := application.NewPlacePopulator(collector.NewDataTourismePlacesCollector(), saver)

	slog.Info("Populating permanent places")
	if err := populator.PopulateAll(); err != nil {
		slog.Error("Failed to populate places", "error", err)
		os.Exit(1)
	}
}
