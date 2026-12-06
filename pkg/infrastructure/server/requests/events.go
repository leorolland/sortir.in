package requests

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

func PutEvents(e *core.RequestEvent) error {
	var events []application.Event
	if err := json.NewDecoder(e.Request.Body).Decode(&events); err != nil {
		return e.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	city := sanitizeCity(e.Request.URL.Query().Get("city"))
	written := 0
	sources := map[string]int{}

	for _, event := range events {
		genresJSON, err := json.Marshal(event.Genres)
		if err != nil {
			return e.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to marshal genres: " + err.Error()})
		}

		locJSON, err := json.Marshal(event.Loc)
		if err != nil {
			return e.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to marshal loc: " + err.Error()})
		}

		if !event.IsValid() {
			continue
		}

		priceFloat := 0.0
		if event.Price != nil {
			priceFloat = *event.Price
		}

		currencyString := ""
		if event.PriceCurrency != nil {
			currencyString = *event.PriceCurrency
		}

		_, err = e.App.DB().NewQuery(`
			INSERT INTO events (name, kind, genres, begin, end, loc, place, address, price, price_currency, source, img)
			VALUES ({:name}, {:kind}, {:genres}, {:begin}, {:end}, {:loc}, {:place}, {:address}, {:price}, {:price_currency}, {:source}, {:img})
			ON CONFLICT (name, begin, end) DO UPDATE SET
				kind = {:kind},
				genres = {:genres},
				loc = {:loc},
				place = {:place},
				address = {:address},
				price = {:price},
				price_currency = {:price_currency},
				source = {:source},
				img = {:img}
		`).Bind(dbx.Params{
			"name":           event.Name,
			"kind":           event.Kind,
			"genres":         genresJSON,
			"begin":          event.Begin.UTC().Format(types.DefaultDateLayout),
			"end":            event.End.UTC().Format(types.DefaultDateLayout),
			"loc":            locJSON,
			"place":          event.Place,
			"address":        event.Address,
			"price":          priceFloat,
			"price_currency": currencyString,
			"source":         event.Source,
			"img":            event.Img,
		}).Execute()
		if err != nil {
			return e.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to update event: " + err.Error()})
		}

		written++
		sources[sourceDomain(event.Source)]++
	}

	journalRun(e.App, city, written, sources)

	return e.JSON(http.StatusOK, map[string]string{"message": "Events batch updated"})
}

// sanitizeCity keeps the run journal free of oversized or blank values: the
// city travels as a query parameter from cmd/populate and is display data
// only.
func sanitizeCity(city string) string {
	city = strings.TrimSpace(city)
	if len(city) > 100 {
		city = city[:100]
	}
	return city
}

// sourceDomain reduces a source URL to its host so the run journal groups
// events by collector (jds.fr, openagenda.com, ...).
func sourceDomain(raw string) string {
	if raw == "" {
		return "autre"
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return raw
	}
	return strings.TrimPrefix(parsed.Host, "www.")
}

// journalRun appends one collect_runs row per PUT batch — the /stats
// poster reads the last 12h of rows as "la dernière collecte". Best
// effort: a journaling failure must never fail the event write.
func journalRun(app core.App, city string, written int, sources map[string]int) {
	collection, err := app.FindCollectionByNameOrId("collect_runs")
	if err != nil {
		app.Logger().Error("collect_runs collection missing", "error", err)
		return
	}

	record := core.NewRecord(collection)
	record.Set("city", city)
	record.Set("events", written)
	record.Set("sources", sources)
	if err := app.Save(record); err != nil {
		app.Logger().Error("failed to journal collection run", "error", err)
	}
}
