package requests

import (
	"encoding/json"
	"net/http"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/pocketbase/pocketbase/core"
)

// PutPlaces upserts a batch of permanent places by url. It is the write
// surface of the slow places collection cycle (cmd/populate places), not a
// public API: places never expire and upserting keeps re-runs idempotent.
func PutPlaces(e *core.RequestEvent) error {
	var places []application.Place
	if err := json.NewDecoder(e.Request.Body).Decode(&places); err != nil {
		return e.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	valid := make([]application.Place, 0, len(places))
	for _, place := range places {
		if place.IsValid() {
			valid = append(valid, place)
		}
	}

	placeRepository, ok := e.App.Store().Get("placeRepository").(application.PlaceSaver)
	if !ok {
		return e.JSON(http.StatusInternalServerError, map[string]string{"error": "places repository not found"})
	}

	if err := placeRepository.SavePlaces(valid); err != nil {
		return e.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to save places: " + err.Error()})
	}

	return e.JSON(http.StatusOK, map[string]string{"message": "Places batch updated"})
}

// GetPlaces returns the places inside the bounds. Places are permanent: no
// date window applies, only the map bounds.
func GetPlaces(e *core.RequestEvent) error {
	bounds, err := getBoundsFromQueryParams(e.Request.URL.Query())
	if err != nil {
		return e.Error(http.StatusBadRequest, "invalid bounds", nil)
	}

	placesService, ok := e.App.Store().Get("placesService").(application.PlacesService)
	if !ok {
		return e.Error(http.StatusInternalServerError, "places service not found", nil)
	}

	places, err := placesService.GetPlaces(bounds)
	if err != nil {
		return e.Error(http.StatusInternalServerError, "failed to get places", nil)
	}

	return e.JSON(http.StatusOK, places)
}
