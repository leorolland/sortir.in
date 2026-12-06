package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// collect_runs journals every PUT /api/events batch (one city per populate
// run): the public read rule powers the /stats poster's "dernière collecte"
// sheet without a dedicated endpoint.
func init() {
	m.Register(func(app core.App) error {
		collection := core.NewCollection(core.CollectionTypeBase, "collect_runs")
		collection.ListRule = types.Pointer("")
		collection.ViewRule = types.Pointer("")
		collection.Fields.Add(
			&core.TextField{Name: "city", Max: 100},
			&core.NumberField{Name: "events", OnlyInt: true},
			&core.JSONField{Name: "sources", MaxSize: 1_000_000},
			&core.AutodateField{Name: "created", OnCreate: true},
		)
		return app.Save(collection)
	}, func(app core.App) error {
		collection, err := app.FindCollectionByNameOrId("collect_runs")
		if err != nil {
			return err
		}
		return app.Delete(collection)
	})
}
