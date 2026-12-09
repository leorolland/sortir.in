package server

import (
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/leorolland/sortir.in/pkg/infrastructure/repository"
	"github.com/leorolland/sortir.in/pkg/infrastructure/server/requests"
	"github.com/leorolland/sortir.in/ui"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

func RegisterApp(app *pocketbase.PocketBase) {
	initServices(app)
	bindRoutes(app)
	bindCrons(app)
}

func initServices(app *pocketbase.PocketBase) {
	dbGetter := repository.NewDBGetter(app)
	eventRepository := repository.NewEventRepository(dbGetter)
	app.Store().Set("pinsService", application.NewPins(eventRepository))
	app.Store().Set("programService", application.NewProgram(eventRepository))
	app.Store().Set("eventRepository", eventRepository)

	placeRepository := repository.NewPlaceRepository(dbGetter)
	app.Store().Set("placeRepository", placeRepository)
	app.Store().Set("placesService", application.NewPlaces(placeRepository))
}

func bindRoutes(app *pocketbase.PocketBase) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// Go's ServeMux serves the most specific pattern: the /e/{id} and
		// /sitemap.xml routes below take precedence over this static
		// catch-all regardless of registration order (ADR 0012).
		se.Router.GET("/{path...}", apis.Static(ui.BuildDirFS, true)).Bind(apis.Gzip())
		se.Router.PUT("/api/events", requests.PutEvents)
		se.Router.PUT("/api/places", requests.PutPlaces)
		se.Router.GET("/api/pins", requests.GetPins)
		se.Router.GET("/api/places", requests.GetPlaces)
		se.Router.GET("/api/program", requests.GetProgram).Bind(apis.Gzip())
		se.Router.GET("/api/version", requests.GetVersion)
		se.Router.GET("/e/{id}", requests.GetEventPage).Bind(apis.Gzip())
		// The {$} suffix pins each pattern to an exact path (no deeper
		// matching); the no-slash patterns below 301 to the canonical
		// trailing-slash forms (the mux's built-in redirect is 307,
		// ADR 0013).
		se.Router.GET("/villes/{$}", requests.GetCitiesIndex).Bind(apis.Gzip())
		se.Router.GET("/villes/{slug}/{$}", requests.GetCityPage).Bind(apis.Gzip())
		se.Router.GET("/villes", requests.RedirectToCitiesIndex)
		se.Router.GET("/villes/{slug}", requests.RedirectToCityPage)
		se.Router.GET("/sitemap.xml", requests.GetSitemap).Bind(apis.Gzip())
		se.Router.GET("/sitemaps/{file}", requests.GetSitemapFile).Bind(apis.Gzip())
		return se.Next()
	})
}

func bindCrons(app *pocketbase.PocketBase) {
	app.Cron().MustAdd("delete_expired_events_cron", "* * * * *", func() {
		if err := DeleteExpiredEvents(app); err != nil {
			app.Logger().Error("failed to delete expired events", "error", err)
		}
	})
}

// DeleteExpiredEvents purges events whose end is older than the URL stability
// window (requests.EventRetention): the /e/{id} pages of expired events stay
// reachable — with a "Cet événement est terminé" banner and noindex — long
// enough for search engines to drop them gracefully (ADR 0012). Expired rows
// are already excluded from pins and windows by the date filters
// (ADR 0001/0003), so nothing else needs the tighter cutoff.
func DeleteExpiredEvents(app core.App) error {
	cutoff := time.Now().UTC().Add(-requests.EventRetention).Format(types.DefaultDateLayout)
	_, err := app.DB().Delete("events",
		dbx.NewExp("`end` < {:cutoff}", dbx.Params{"cutoff": cutoff}),
	).Execute()
	return err
}
