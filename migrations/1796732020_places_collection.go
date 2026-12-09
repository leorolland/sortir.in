package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// places holds permanent venues (museums, libraries, pools, ...) shown on
// the map outside the event cycle — no dates, one row per venue, refreshed
// by rare nationwide collection runs (docs/adr/0016-permanent-places.md).
// url is the source's stable page and the upsert key.
func init() {
	m.Register(func(app core.App) error {
		collection := core.NewCollection(core.CollectionTypeBase, "places")
		collection.ListRule = types.Pointer("")
		collection.ViewRule = types.Pointer("")
		collection.Fields.Add(
			&core.TextField{Name: "name", Required: true, Max: 255, Presentable: true},
			&core.TextField{Name: "kind", Required: true, Max: 64},
			&core.GeoPointField{Name: "loc", Required: true},
			&core.TextField{Name: "address", Max: 500},
			&core.TextField{Name: "city", Max: 255},
			&core.TextField{Name: "description", Max: 4000},
			// Notoriety 1-5 (description richness + Wikidata sitelinks);
			// drives pin size and zoom visibility (ADR 0016).
			&core.NumberField{Name: "fame", Required: true, Min: types.Pointer(1.0), Max: types.Pointer(5.0)},
			&core.URLField{Name: "url", Required: true},
			&core.URLField{Name: "website"},
			&core.TextField{Name: "phone", Max: 64},
			&core.TextField{Name: "source", Max: 64},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		collection.AddIndex("idx_places_url", true, "url", "")
		collection.AddIndex("idx_places_lat_lon", false, "json_extract(loc, '$.lat'), json_extract(loc, '$.lon')", "")
		return app.Save(collection)
	}, func(app core.App) error {
		collection, err := app.FindCollectionByNameOrId("places")
		if err != nil {
			return err
		}
		return app.Delete(collection)
	})
}
