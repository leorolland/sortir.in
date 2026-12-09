package repository

import (
	"encoding/json"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/pocketbase/dbx"
)

type placeRepository struct {
	db DBGetter
}

func NewPlaceRepository(db DBGetter) placeRepository {
	return placeRepository{db: db}
}

// InBounds returns the places whose loc falls inside the bounds. Places are
// permanent: no date filter applies. The loc GeoPoint is stored as JSON, so
// the bounds compare against json_extract — same layout as events. Fame
// ordering puts the most notable first: the 5000-row cap keeps famous
// places at far zooms, and same-spot pins render (and win clicks) by fame.
func (r placeRepository) InBounds(bounds application.Bounds) ([]application.PlacePin, error) {
	query := r.db.Get().
		Select("kind", "loc", "name", "address", "description", "phone", "website", "fame").
		From("places").
		Where(dbx.And(
			dbx.NewExp("json_extract(loc, '$.lat') >= {:south}", dbx.Params{"south": bounds.South}),
			dbx.NewExp("json_extract(loc, '$.lat') <= {:north}", dbx.Params{"north": bounds.North}),
			dbx.NewExp("json_extract(loc, '$.lon') >= {:west}", dbx.Params{"west": bounds.West}),
			dbx.NewExp("json_extract(loc, '$.lon') <= {:east}", dbx.Params{"east": bounds.East}),
		)).
		OrderBy("fame DESC").
		Limit(5000)

	var rows []struct {
		Kind        string `db:"kind"`
		Loc         []byte `db:"loc"`
		Name        string `db:"name"`
		Address     string `db:"address"`
		Description string `db:"description"`
		Phone       string `db:"phone"`
		Website     string `db:"website"`
		Fame        int    `db:"fame"`
	}

	if err := query.All(&rows); err != nil {
		return nil, err
	}

	pins := make([]application.PlacePin, len(rows))
	for i, row := range rows {
		pins[i] = application.PlacePin{
			Kind:        application.PlaceKind(row.Kind),
			Loc:         parseEventLocation(row.Loc),
			Name:        row.Name,
			Address:     row.Address,
			Description: row.Description,
			Phone:       row.Phone,
			Website:     row.Website,
			Fame:        row.Fame,
		}
	}

	return pins, nil
}

// SavePlaces upserts a batch by URL, the source's stable page address. It
// exists on the repository because the PUT handler and future collection
// paths share it; the events write path stays inline in its handler for
// historical reasons.
func (r placeRepository) SavePlaces(places []application.Place) error {
	for _, place := range places {
		locJSON, err := json.Marshal(place.Loc)
		if err != nil {
			return err
		}

		_, err = r.db.Get().NewQuery(`
			INSERT INTO places (name, kind, loc, address, city, description, fame, url, website, phone, source)
			VALUES ({:name}, {:kind}, {:loc}, {:address}, {:city}, {:description}, {:fame}, {:url}, {:website}, {:phone}, {:source})
			ON CONFLICT (url) DO UPDATE SET
				name = {:name},
				kind = {:kind},
				loc = {:loc},
				address = {:address},
				city = {:city},
				description = {:description},
				fame = {:fame},
				website = {:website},
				phone = {:phone},
				source = {:source}
		`).Bind(dbx.Params{
			"name":        place.Name,
			"kind":        place.Kind,
			"loc":         locJSON,
			"address":     place.Address,
			"city":        place.Loc.City,
			"description": place.Description,
			"fame":        place.FameClamped(),
			"url":         place.URL,
			"website":     place.Website,
			"phone":       place.Phone,
			"source":      place.Source,
		}).Execute()
		if err != nil {
			return err
		}
	}

	return nil
}
