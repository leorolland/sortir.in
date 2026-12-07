package requests

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/pocketbase/pocketbase/core"
)

// GetProgram serves GET /api/program: the landing program in one response —
// the headline total over the window, the rows capped per (category, day),
// and the masked counts behind the reveal buttons (ADR 0014).
func GetProgram(e *core.RequestEvent) error {
	bounds, err := getBoundsFromQueryParams(e.Request.URL.Query())
	if err != nil {
		return e.Error(http.StatusBadRequest, fmt.Sprintf("invalid bounds: %v", err), nil)
	}

	minTime, err := getMinTimeFromQueryParams(e.Request.URL.Query())
	if err != nil {
		return e.Error(http.StatusBadRequest, fmt.Sprintf("invalid min time: %v", err), nil)
	}

	maxTime, err := getMaxTimeFromQueryParams(e.Request.URL.Query())
	if err != nil {
		return e.Error(http.StatusBadRequest, fmt.Sprintf("invalid max time: %v", err), nil)
	}

	programService, ok := e.App.Store().Get("programService").(application.ProgramService)
	if !ok {
		return e.Error(http.StatusInternalServerError, "program service not found", nil)
	}

	program, err := programService.GetProgram(bounds, minTime, maxTime, getKindsFromQueryParams(e.Request.URL.Query()))
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to get program: %v", err), nil)
	}

	return e.JSON(http.StatusOK, program)
}

// getKindsFromQueryParams returns the optional comma-separated kind filter;
// empty means every kind.
func getKindsFromQueryParams(queryParams url.Values) []application.Kind {
	raw := queryParams.Get("kinds")
	if raw == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	kinds := make([]application.Kind, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			kinds = append(kinds, application.Kind(part))
		}
	}

	return kinds
}
