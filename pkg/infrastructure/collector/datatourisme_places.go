package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
)

// DATAtourisme permanent places via the same anonymous Elasticsearch
// endpoint as the events collector (see datatourisme.go): the open-license
// national index covers the whole French territory. The crawl targets the
// venue branches of the ontology — cultural sites, sports and leisure
// places, natural heritage, religious sites (~109k POIs as of 12/2026; the
// religious branch is queried but currently empty in the index) — and
// excludes EntertainmentAndEvent docs (temporary activities at venues,
// already collected by the event cycle).
//
// It backs the slow places collection cycle (ADR 0016): one full run walks
// the dataset with search_after paging, no per-location query. Hotels,
// restaurants and shops (Accommodation, FoodEstablishment, Store branches)
// are deliberately out of scope for now.
const (
	dataTourismePlacesPageSize = 500
	// Hard stop guarding against a paging loop on a misbehaving endpoint.
	dataTourismePlacesMaxPages = 1000

	dataTourismeEventTypeURI = "https://www.datatourisme.fr/ontology/core#EntertainmentAndEvent"
)

var dataTourismePlaceTypeURIs = []string{
	"https://www.datatourisme.fr/ontology/core#CulturalSite",
	"https://www.datatourisme.fr/ontology/core#SportsAndLeisurePlace",
	"https://www.datatourisme.fr/ontology/core#NaturalHeritage",
	"https://www.datatourisme.fr/ontology/core#ReligiousSite",
}

type dataTourismePlacesCollector struct {
	client    *http.Client
	searchURL string
	// fame enriches places with the Wikidata sitelinks tiers; nil means
	// CollectAll fetches the dataset itself and falls back to no signal.
	fame placeFameSource
}

func NewDataTourismePlacesCollector() application.PlaceCollector {
	return newDataTourismePlacesCollector(dataTourismeSearchURL)
}

func newDataTourismePlacesCollector(searchURL string) *dataTourismePlacesCollector {
	return &dataTourismePlacesCollector{
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		searchURL: searchURL,
	}
}

type dataTourismePlaceDoc struct {
	URI            string                      `json:"uri"`
	Label          dataTourismeLabel           `json:"label"`
	Type           []string                    `json:"type"`
	HasDescription dataTourismeHasDescription  `json:"hasDescription"`
	IsLocatedAt    *dataTourismeLocation       `json:"isLocatedAt"`
	HasContact     json.RawMessage             `json:"hasContact"`
}

// dataTourismeHasDescription carries the editorial text: one object or a
// list of them (the schema is list-happy, same as addresses), each holding
// the full description plus a condensed variant.
type dataTourismeHasDescription struct {
	Description      dataTourismeLabel `json:"description"`
	ShortDescription dataTourismeLabel `json:"shortDescription"`
}

func (h *dataTourismeHasDescription) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	type plain dataTourismeHasDescription
	var single plain
	if err := json.Unmarshal(b, &single); err == nil {
		*h = dataTourismeHasDescription(single)
		return nil
	}
	var list []plain
	if err := json.Unmarshal(b, &list); err == nil {
		if len(list) > 0 {
			*h = dataTourismeHasDescription(list[0])
		}
		return nil
	}
	return fmt.Errorf("unsupported hasDescription shape: %.60s", b)
}

// Text prefers the full description over the condensed variant.
func (h dataTourismeHasDescription) Text() string {
	if t := h.Description.French(); t != "" {
		return t
	}
	return h.ShortDescription.French()
}

// dataTourismeDescriptionMax caps the stored text: the source reaches 12k
// chars, far beyond what a popup shows, and the text ships in every pin.
const dataTourismeDescriptionMax = 2000

type dataTourismePlacesResponse struct {
	Hits struct {
		Total struct {
			Value int `json:"value"`
		} `json:"total"`
		Hits []struct {
			Source dataTourismePlaceDoc `json:"_source"`
			Sort   []any                `json:"sort"`
		} `json:"hits"`
	} `json:"hits"`
}

// CollectAll walks the whole places dataset with search_after paging sorted
// by (lastUpdate, uri): from+size pagination would stop at the 10k ES
// window, far below the dataset size. The Wikidata fame dataset is
// downloaded once per run, up front.
func (c *dataTourismePlacesCollector) CollectAll() ([]application.Place, error) {
	fame := c.fame
	if fame == nil {
		source, err := fetchWikidataFame(context.Background(), wikidataSparqlURL, c.client)
		if err != nil {
			slog.Warn("Wikidata fame enrichment unavailable, falling back to description tiers", "error", err)
			fame = idleFameSource{}
		} else {
			fame = source
		}
	}

	places := []application.Place{}
	var sortValues []any
	total := -1
	collected := 0

	for page := 0; page < dataTourismePlacesMaxPages; page++ {
		response, err := c.fetchPage(sortValues)
		if err != nil {
			return nil, err
		}
		if page == 0 {
			total = response.Hits.Total.Value
			slog.Info("Requesting DATAtourisme places", "total", total)
		}
		if len(response.Hits.Hits) == 0 {
			break
		}

		for _, hit := range response.Hits.Hits {
			if place, ok := c.docToPlace(hit.Source, fame); ok {
				places = append(places, place)
			}
		}
		collected += len(response.Hits.Hits)
		if page%25 == 24 {
			slog.Info("DATAtourisme places crawl in progress", "fetched", collected, "kept", len(places))
		}

		sortValues = response.Hits.Hits[len(response.Hits.Hits)-1].Sort
	}
	if total > collected {
		slog.Warn("DATAtourisme places crawl truncated", "collected", collected, "total", total)
	}

	slog.Info("Collected DATAtourisme places", "count", len(places))

	deduped := dedupePlaces(places)
	if dropped := len(places) - len(deduped); dropped > 0 {
		slog.Info("Deduped DATAtourisme places", "dropped", dropped, "kept", len(deduped))
	}
	return deduped, nil
}

func (c *dataTourismePlacesCollector) fetchPage(searchAfter []any) (dataTourismePlacesResponse, error) {
	body, err := json.Marshal(dataTourismePlacesQuery(searchAfter))
	if err != nil {
		return dataTourismePlacesResponse{}, fmt.Errorf("error encoding query: %w", err)
	}

	resp, err := c.client.Post(c.searchURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return dataTourismePlacesResponse{}, fmt.Errorf("error executing request: %w", err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return dataTourismePlacesResponse{}, fmt.Errorf("error reading response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return dataTourismePlacesResponse{}, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var response dataTourismePlacesResponse
	if err := json.Unmarshal(payload, &response); err != nil {
		return dataTourismePlacesResponse{}, fmt.Errorf("error decoding response: %w", err)
	}
	return response, nil
}

func dataTourismePlacesQuery(searchAfter []any) map[string]any {
	query := map[string]any{
		"size": dataTourismePlacesPageSize,
		// The explorer caps the default total at 10000: track the real one
		// so the truncation warning stays meaningful.
		"track_total_hits": true,
		"sort": []map[string]any{
			{"lastUpdate": map[string]string{"order": "desc"}},
			{"uri": map[string]string{"order": "asc"}},
		},
		"_source": map[string]any{
			"includes": []string{
				"uri",
				"label",
				"type",
				"hasDescription.description",
				"hasDescription.shortDescription",
				"isLocatedAt.geo",
				"isLocatedAt.address.streetAddress",
				"isLocatedAt.address.addressLocality",
				"isLocatedAt.address.postalCode",
				"isLocatedAt.address.hasAddressCity.label",
				"hasContact",
			},
		},
		"query": map[string]any{
			"bool": map[string]any{
				"filter": []map[string]any{
					{"terms": map[string]any{"type": dataTourismePlaceTypeURIs}},
				},
				"must_not": []map[string]any{
					{"term": map[string]string{"type": dataTourismeEventTypeURI}},
				},
			},
		},
	}
	if searchAfter != nil {
		query["search_after"] = searchAfter
	}
	return query
}

// dataTourismePlaceKind maps the doc's type hierarchy to a PlaceKind, from
// the most specific type to the branch fallback: the index returns the whole
// hierarchy and the first match wins.
var dataTourismePlaceTypeKinds = []struct {
	typeName string
	kind     application.PlaceKind
}{
	{"museum", application.PlaceKindMuseum},
	{"cinematheque", application.PlaceKindCulture},
	{"movietheater", application.PlaceKindCulture},
	{"cinema", application.PlaceKindCulture},
	{"theater", application.PlaceKindCulture},
	{"library", application.PlaceKindCulture},
	{"culturalsite", application.PlaceKindCulture},
	{"swimmingpool", application.PlaceKindLeisure},
	{"themepark", application.PlaceKindLeisure},
	{"amusementpark", application.PlaceKindLeisure},
	{"zooanimalpark", application.PlaceKindLeisure},
	{"golfcourse", application.PlaceKindLeisure},
	{"minigolf", application.PlaceKindLeisure},
	{"adventurepark", application.PlaceKindLeisure},
	{"terrainpark", application.PlaceKindLeisure},
	{"sportsandleisureplace", application.PlaceKindLeisure},
	{"park", application.PlaceKindNature},
	{"parkandgarden", application.PlaceKindNature},
	{"naturalpark", application.PlaceKindNature},
	{"naturalheritage", application.PlaceKindNature},
	{"religioussite", application.PlaceKindHeritage},
}

func dataTourismePlaceKind(types []string) application.PlaceKind {
	lookup := make(map[string]bool, len(types))
	for _, name := range dataTourismeShortTypes(types) {
		lookup[name] = true
	}
	for _, mapping := range dataTourismePlaceTypeKinds {
		if lookup[mapping.typeName] {
			return mapping.kind
		}
	}
	return application.PlaceKindUnknown
}

func (c *dataTourismePlacesCollector) docToPlace(doc dataTourismePlaceDoc, fame placeFameSource) (application.Place, bool) {
	name := doc.Label.French()
	if name == "" || doc.IsLocatedAt == nil || doc.IsLocatedAt.Geo == nil {
		return application.Place{}, false
	}

	// Belt and suspenders: event docs must not leak in as places if the
	// query's must_not ever drifts.
	for _, t := range doc.Type {
		if t == dataTourismeEventTypeURI {
			return application.Place{}, false
		}
	}

	phone, website := dataTourismePlaceContact(doc.HasContact)
	description := truncateRunes(doc.HasDescription.Text(), dataTourismeDescriptionMax)
	lat, lon := doc.IsLocatedAt.Geo.Latitude, doc.IsLocatedAt.Geo.Longitude
	return application.Place{
		Name: name,
		Kind: dataTourismePlaceKind(doc.Type),
		Loc: application.EventLocation{
			Lat:  lat,
			Lon:  lon,
			City: dataTourismeCity(doc.IsLocatedAt.Address),
		},
		Address:     dataTourismeAddressLine(doc.IsLocatedAt.Address),
		Description: description,
		Fame:        dataTourismePlaceFame(description, fame, lat, lon, name),
		URL:         doc.URI,
		Website:     website,
		Phone:       phone,
		Source:      "datatourisme.fr",
	}, true
}

// dataTourismePlaceFame combines the two notoriety signals with clear
// roles: the Wikidata sitelinks tiers own the top of the ladder (4-5 =
// actually known, per its international presence), while the editorial
// effort of the source entry only grades the anonymous middle (1-3). A
// rich description must never outrank a landmark with a thin entry.
func dataTourismePlaceFame(description string, fame placeFameSource, lat, lon float64, name string) int {
	tier := 1
	switch runes := len([]rune(description)); {
	case runes >= 300:
		tier = 3
	case runes >= 1:
		tier = 2
	}
	if f := fame.fameAt(lat, lon, name); f > tier {
		tier = f
	}
	return tier
}

// dataTourismePlaceContact extracts the first phone and homepage from
// hasContact, which can be a single contact or a list.
func dataTourismePlaceContact(raw json.RawMessage) (string, string) {
	contacts := []dataTourismeContact{}
	if len(raw) == 0 || string(raw) == "null" {
		return "", ""
	}
	var single dataTourismeContact
	if err := json.Unmarshal(raw, &single); err == nil {
		contacts = append(contacts, single)
	} else if err := json.Unmarshal(raw, &contacts); err != nil {
		slog.Warn("error parsing DATAtourisme place contacts", "error", err)
		return "", ""
	}

	var phone, website string
	for _, contact := range contacts {
		if phone == "" {
			phone = string(contact.Phone)
		}
		if website == "" {
			website = string(contact.Homepage)
		}
	}
	return phone, website
}
