package repository

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/tools/types"
)

type eventRepository struct {
	db DBGetter
}

func NewEventRepository(db DBGetter) eventRepository {
	return eventRepository{db: db}
}

func (r eventRepository) ByBoundsAndDateRange(bounds application.Bounds, minDate, maxDate time.Time) ([]application.Pin, error) {
	// Dates are stored in the canonical PocketBase layout (UTC), so binding the
	// bounds as strings in the same layout makes the comparisons exact.
	maxDateParam := maxDate.UTC().Format(types.DefaultDateLayout)
	conditions := []dbx.Expression{
		dbx.NewExp("json_extract(loc, '$.lat') >= {:south}", dbx.Params{"south": bounds.South}),
		dbx.NewExp("json_extract(loc, '$.lat') <= {:north}", dbx.Params{"north": bounds.North}),
		dbx.NewExp("json_extract(loc, '$.lon') >= {:west}", dbx.Params{"west": bounds.West}),
		dbx.NewExp("json_extract(loc, '$.lon') <= {:east}", dbx.Params{"east": bounds.East}),
		dbx.NewExp("`begin` <= {:maxDate}", dbx.Params{"maxDate": maxDateParam}),
	}

	if !minDate.IsZero() {
		minDateParam := minDate.UTC().Format(types.DefaultDateLayout)
		conditions = append(conditions, dbx.NewExp("`end` >= {:minDate}", dbx.Params{"minDate": minDateParam}))
	}

	// The place feeds the pin label in the application layer; it never
	// reaches the API payload itself.
	query := r.db.Get().Select("kind", "loc", "place").From("events").Where(dbx.And(conditions...)).Limit(5000)

	var rows []struct {
		Kind  string `db:"kind"`
		Loc   []byte `db:"loc"`
		Place string `db:"place"`
	}

	err := query.All(&rows)
	if err != nil {
		return nil, err
	}

	pins := make([]application.Pin, len(rows))
	for i, row := range rows {
		pins[i] = application.Pin{
			Kind:   application.Kind(row.Kind),
			Loc:    parseEventLocation(row.Loc),
			Amount: 1,
			Place:  row.Place,
		}
	}

	return pins, nil
}

// parseEventLocation unmarshals the raw loc JSON column. A malformed cell
// degrades to the zero location instead of failing the whole query — the same
// tolerance ByID applies to genres — since one bad row must not take down the
// pins or a public page. The raw scan (instead of a typed map) also lets the
// JSON carry the optional city name next to the coordinates.
func parseEventLocation(raw []byte) application.EventLocation {
	var loc application.EventLocation
	if err := json.Unmarshal(raw, &loc); err != nil {
		return application.EventLocation{}
	}
	return loc
}

// ByID returns the event with the given id, or application.ErrEventNotFound
// when it does not exist.
func (r eventRepository) ByID(id string) (application.Event, error) {
	var rows []struct {
		Id            string `db:"id"`
		Name          string `db:"name"`
		Kind          string `db:"kind"`
		Genres        []byte `db:"genres"`
		Begin         string `db:"begin"`
		End           string `db:"end"`
		Loc           []byte `db:"loc"`
		Place         string `db:"place"`
		Address       string `db:"address"`
		Price         float64 `db:"price"`
		PriceCurrency string  `db:"price_currency"`
		Source        string  `db:"source"`
		Img           string  `db:"img"`
	}

	query := r.db.Get().
		Select("id", "name", "kind", "genres", "`begin`", "`end`", "loc", "place", "address", "price", "price_currency", "source", "img").
		From("events").
		Where(dbx.HashExp{"id": id}).
		Limit(1)

	if err := query.All(&rows); err != nil {
		return application.Event{}, err
	}

	if len(rows) == 0 {
		return application.Event{}, application.ErrEventNotFound
	}

	row := rows[0]

	event := application.Event{
		Name:    row.Name,
		Kind:    application.Kind(row.Kind),
		Loc:     parseEventLocation(row.Loc),
		Place:   row.Place,
		Address: row.Address,
		Source:  row.Source,
		Img:     row.Img,
	}

	// A malformed genres cell must not 500 the public page: the page never
	// renders genres anyway.
	if err := json.Unmarshal(row.Genres, &event.Genres); err != nil {
		event.Genres = nil
	}

	// Dates are stored in the canonical PocketBase layout (UTC) — cf. ADR 0002.
	begin, err := types.ParseDateTime(row.Begin)
	if err != nil {
		return application.Event{}, err
	}
	event.Begin = begin.Time()

	end, err := types.ParseDateTime(row.End)
	if err != nil {
		return application.Event{}, err
	}
	event.End = end.Time()

	// PUT /api/events writes 0 / "" for absent values, so a stored price of 0
	// means "no price".
	if row.Price > 0 {
		event.Price = &row.Price
		if row.PriceCurrency != "" {
			event.PriceCurrency = &row.PriceCurrency
		}
	}

	return event, nil
}

// IDsEndingAfter returns (id, end) pairs for events whose end is at or after
// minEnd, ordered by id for a stable listing.
func (r eventRepository) IDsEndingAfter(minEnd time.Time) ([]application.EventIDEnd, error) {
	var rows []struct {
		Id  string `db:"id"`
		End string `db:"end"`
	}

	// Dates are stored in the canonical PocketBase layout (UTC), so binding
	// the bound as a string in the same layout makes the comparison exact.
	err := r.db.Get().
		Select("id", "`end`").
		From("events").
		Where(dbx.NewExp("`end` >= {:minEnd}", dbx.Params{"minEnd": minEnd.UTC().Format(types.DefaultDateLayout)})).
		OrderBy("id").
		All(&rows)
	if err != nil {
		return nil, err
	}

	refs := make([]application.EventIDEnd, len(rows))
	for i, row := range rows {
		end, err := types.ParseDateTime(row.End)
		if err != nil {
			return nil, err
		}
		refs[i] = application.EventIDEnd{ID: row.Id, End: end.Time()}
	}

	return refs, nil
}

// programIndexWideBounds is the lon-span above which a program query's
// bounds are regional or national (the France hexagon spans ~15°; a city or
// a geolocated radius stays under 1°). SQLite's planner always prefers the
// begin index for ORDER BY begin queries — programIndexFrom's hint keeps
// narrow bounds on the selective index instead.
const programIndexWideBounds = 2.0

// programIndexFrom returns the events table with the index hint the program
// queries need: wide bounds read begin-ordered through the whole day range,
// narrow ones jump straight to their few rows through the lat/lon index.
func programIndexFrom(bounds application.Bounds) string {
	if bounds.East-bounds.West >= programIndexWideBounds {
		return "`events` INDEXED BY `idx_events_begin`"
	}
	return "`events` INDEXED BY `idx_events_lat_lon_end`"
}

// programWhere builds the begin range, bounds and kinds conditions shared by
// the program queries, registering the binds into params.
func programWhere(bounds application.Bounds, minDate, maxDate time.Time, kinds []application.Kind, params dbx.Params) string {
	params["minDate"] = minDate.UTC().Format(types.DefaultDateLayout)
	params["maxDate"] = maxDate.UTC().Format(types.DefaultDateLayout)
	params["south"] = bounds.South
	params["north"] = bounds.North
	params["west"] = bounds.West
	params["east"] = bounds.East

	kindsSQL := ""
	if len(kinds) > 0 {
		marks := make([]string, len(kinds))
		for i, kind := range kinds {
			name := fmt.Sprintf("kind%d", i)
			marks[i] = "{:" + name + "}"
			params[name] = string(kind)
		}
		kindsSQL = " AND kind IN (" + strings.Join(marks, ", ") + ")"
	}
	return "`begin` >= {:minDate} AND `begin` <= {:maxDate}" +
		" AND json_extract(loc, '$.lat') >= {:south} AND json_extract(loc, '$.lat') <= {:north}" +
		" AND json_extract(loc, '$.lon') >= {:west} AND json_extract(loc, '$.lon') <= {:east}" + kindsSQL
}

// CappedByBoundsAndBeginRange runs the program's capping query: the range's
// rows get a per-category sequence number and raw count (SQLite window
// functions, computed in C over the raw rows), and only the rows inside the
// per-kind caps survive — ten listed per labeled kind, thirty otherwise. The
// caller passes one Paris day as the range, so day boundaries never split a
// cap and Go only ever scans the listed rows, never the masked ones. Dates
// bind as canonical-layout strings because SQLite compares them as text
// (ADR 0002).
func (r eventRepository) CappedByBoundsAndBeginRange(bounds application.Bounds, minDate, maxDate time.Time, kinds []application.Kind) ([]application.CappedProgramRow, error) {
	params := dbx.Params{}
	where := programWhere(bounds, minDate, maxDate, kinds, params)

	// The labeled slugs are code constants (application.ProgramLabeledKinds),
	// so inlining them in the SQL is safe; the cap limits are the shared
	// application constants.
	labeled := make([]string, 0, 16)
	for _, kind := range application.ProgramLabeledKinds() {
		labeled = append(labeled, "'"+string(kind)+"'")
	}
	capSQL := fmt.Sprintf("rn <= CASE WHEN kind IN (%s) THEN %d ELSE %d END",
		strings.Join(labeled, ", "), application.ProgramRowsPerKindPerDay, application.ProgramRowsPerUnknownPerDay)

	query := r.db.Get().NewQuery(`
		SELECT id, name, kind, ` + "`begin`" + `, ` + "`end`" + `, loc, place, address, price, price_currency, source, img, cnt
		FROM (
			SELECT id, name, kind, ` + "`begin`" + `, ` + "`end`" + `, loc, place, address, price, price_currency, source, img,
				ROW_NUMBER() OVER (PARTITION BY kind ORDER BY ` + "`begin`" + ` ASC, id ASC) AS rn,
				COUNT(*) OVER (PARTITION BY kind) AS cnt
			FROM ` + programIndexFrom(bounds) + `
			WHERE ` + where + `
		)
		WHERE ` + capSQL + `
		ORDER BY ` + "`begin`" + ` ASC, id ASC
	`).Bind(params)

	var rows []struct {
		Id            string  `db:"id"`
		Name          string  `db:"name"`
		Kind          string  `db:"kind"`
		Begin         string  `db:"begin"`
		End           string  `db:"end"`
		Loc           []byte  `db:"loc"`
		Place         string  `db:"place"`
		Address       string  `db:"address"`
		Price         float64 `db:"price"`
		PriceCurrency string  `db:"price_currency"`
		Source        string  `db:"source"`
		Img           string  `db:"img"`
		Cnt           int     `db:"cnt"`
	}

	if err := query.All(&rows); err != nil {
		return nil, err
	}

	events := make([]application.CappedProgramRow, len(rows))
	for i, row := range rows {
		begin, err := types.ParseDateTime(row.Begin)
		if err != nil {
			return nil, err
		}
		end, err := types.ParseDateTime(row.End)
		if err != nil {
			return nil, err
		}
		events[i] = application.CappedProgramRow{
			ProgramRow: application.ProgramRow{
				ID:            row.Id,
				Name:          row.Name,
				Kind:          application.Kind(row.Kind),
				Begin:         begin.Time(),
				End:           end.Time(),
				Loc:           parseEventLocation(row.Loc),
				Place:         row.Place,
				Address:       row.Address,
				Price:         row.Price,
				PriceCurrency: row.PriceCurrency,
				Source:        row.Source,
				Img:           row.Img,
			},
			RawCount: row.Cnt,
		}
	}

	return events, nil
}

// CountByBoundsAndBeginRange counts the events ByBoundsAndBeginRange would
// return: the same conditions, one COUNT(*) instead of the rows.
func (r eventRepository) CountByBoundsAndBeginRange(bounds application.Bounds, minDate, maxDate time.Time, kinds []application.Kind) (int, error) {
	conditions := []dbx.Expression{
		dbx.NewExp("`begin` >= {:minDate}", dbx.Params{"minDate": minDate.UTC().Format(types.DefaultDateLayout)}),
		dbx.NewExp("`begin` <= {:maxDate}", dbx.Params{"maxDate": maxDate.UTC().Format(types.DefaultDateLayout)}),
		dbx.NewExp("json_extract(loc, '$.lat') >= {:south}", dbx.Params{"south": bounds.South}),
		dbx.NewExp("json_extract(loc, '$.lat') <= {:north}", dbx.Params{"north": bounds.North}),
		dbx.NewExp("json_extract(loc, '$.lon') >= {:west}", dbx.Params{"west": bounds.West}),
		dbx.NewExp("json_extract(loc, '$.lon') <= {:east}", dbx.Params{"east": bounds.East}),
	}

	if len(kinds) > 0 {
		kindValues := make([]any, len(kinds))
		for i, kind := range kinds {
			kindValues[i] = string(kind)
		}
		conditions = append(conditions, dbx.In("kind", kindValues...))
	}

	var rows []struct {
		Amount int `db:"amount"`
	}
	err := r.db.Get().
		Select("COUNT(*) AS amount").
		From("events").
		Where(dbx.And(conditions...)).
		All(&rows)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return rows[0].Amount, nil
}

// ExistsByBoundsAndBeginRange reports whether any event matches the program
// conditions in [minDate, maxDate]: the same WHERE as the capping query, one
// indexed column instead of rows, LIMIT 1 so the scan stops at the first
// match.
func (r eventRepository) ExistsByBoundsAndBeginRange(bounds application.Bounds, minDate, maxDate time.Time, kinds []application.Kind) (bool, error) {
	params := dbx.Params{}
	where := programWhere(bounds, minDate, maxDate, kinds, params)

	var rows []struct {
		One int `db:"one"`
	}
	err := r.db.Get().NewQuery(
		"SELECT 1 AS one FROM " + programIndexFrom(bounds) + " WHERE " + where + " LIMIT 1",
	).Bind(params).All(&rows)
	if err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

// CitiesWithActiveEvents aggregates the distinct city names stored in the
// events' loc JSON, counting each one's active (end >= now) events. json_extract
// returns the raw value, so null and empty names are filtered out. Dates bind
// as canonical-layout strings because SQLite compares them as text (ADR 0002).
func (r eventRepository) CitiesWithActiveEvents(now time.Time) ([]application.CityEventCount, error) {
	var rows []struct {
		City  string `db:"city"`
		Count int    `db:"amount"`
	}

	err := r.db.Get().
		Select("json_extract(loc, '$.city') AS city", "COUNT(*) AS amount").
		From("events").
		Where(dbx.And(
			dbx.NewExp("json_extract(loc, '$.city') IS NOT NULL AND json_extract(loc, '$.city') != ''"),
			dbx.NewExp("`end` >= {:now}", dbx.Params{"now": now.UTC().Format(types.DefaultDateLayout)}),
		)).
		GroupBy("city").
		OrderBy("amount DESC", "city ASC").
		All(&rows)
	if err != nil {
		return nil, err
	}

	cities := make([]application.CityEventCount, len(rows))
	for i, row := range rows {
		cities[i] = application.CityEventCount{Name: row.City, Count: row.Count}
	}

	return cities, nil
}

// ActiveEventsByCity returns up to limit events of one city whose end is at or
// after now, earliest begin first. The city matches the loc JSON's city name
// exactly, so it must come from CitiesWithActiveEvents.
func (r eventRepository) ActiveEventsByCity(city string, now time.Time, limit int) ([]application.CityEvent, error) {
	var rows []struct {
		Id    string `db:"id"`
		Name  string `db:"name"`
		Begin string `db:"begin"`
		End   string `db:"end"`
		Loc   []byte `db:"loc"`
		Place string `db:"place"`
		Img   string `db:"img"`
	}

	err := r.db.Get().
		Select("id", "name", "`begin`", "`end`", "loc", "place", "img").
		From("events").
		Where(dbx.And(
			dbx.NewExp("json_extract(loc, '$.city') = {:city}", dbx.Params{"city": city}),
			dbx.NewExp("`end` >= {:now}", dbx.Params{"now": now.UTC().Format(types.DefaultDateLayout)}),
		)).
		OrderBy("`begin` ASC").
		Limit(int64(limit)).
		All(&rows)
	if err != nil {
		return nil, err
	}

	events := make([]application.CityEvent, len(rows))
	for i, row := range rows {
		begin, err := types.ParseDateTime(row.Begin)
		if err != nil {
			return nil, err
		}
		end, err := types.ParseDateTime(row.End)
		if err != nil {
			return nil, err
		}
		events[i] = application.CityEvent{
			ID:    row.Id,
			Name:  row.Name,
			Begin: begin.Time(),
			End:   end.Time(),
			Loc:   parseEventLocation(row.Loc),
			Place: row.Place,
			Img:   row.Img,
		}
	}

	return events, nil
}
