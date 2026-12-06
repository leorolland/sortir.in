package requests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/leorolland/sortir.in/pkg/infrastructure/server/templates"
	"github.com/pocketbase/pocketbase/core"
)

// CityPageEventLimit caps how many events a city page lists: the page is a
// crawlable hub pointing at the /e/{id} pages, not an exhaustive listing —
// the map holds the full inventory.
const CityPageEventLimit = 20

// canonicalBaseURL is the origin canonical links point to: pages must
// self-canonicalize to the public domain whatever host serves them.
const canonicalBaseURL = "https://sortir.in"

// GetCitiesIndex serves GET /villes/: every city that has active events, with
// its slug and active-event count (ADR 0013).
func GetCitiesIndex(e *core.RequestEvent) error {
	eventRepository, err := eventRepositoryOf(e)
	if err != nil {
		return err
	}

	cities, err := eventRepository.CitiesWithActiveEvents(time.Now())
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to list cities: %v", err), nil)
	}

	var page bytes.Buffer
	data, err := buildCitiesPageData(cities, baseURL(e.Request))
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to render cities page: %v", err), nil)
	}
	if err := templates.Cities.Execute(&page, data); err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to render cities page: %v", err), nil)
	}

	e.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err = e.Response.Write(page.Bytes())
	return err
}

// GetCityPage serves GET /villes/{slug}/: up to CityPageEventLimit active
// events of one city, each linking to its /e/{id} page (ADR 0013). Unknown
// slugs redirect to the index.
func GetCityPage(e *core.RequestEvent) error {
	eventRepository, err := eventRepositoryOf(e)
	if err != nil {
		return err
	}

	cities, err := eventRepository.CitiesWithActiveEvents(time.Now())
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to list cities: %v", err), nil)
	}

	city, found := findCityBySlug(cities, e.Request.PathValue("slug"))
	if !found {
		// Unknown slugs redirect to the index so stale links keep their
		// accumulated signals and users land on a useful page — the same
		// semantics /e/{id} applies to dead events (ADR 0012).
		return e.Redirect(http.StatusMovedPermanently, "/villes/")
	}

	events, err := eventRepository.ActiveEventsByCity(city.Name, time.Now(), CityPageEventLimit)
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to list events: %v", err), nil)
	}

	data, err := buildCityPageData(city.Name, events, baseURL(e.Request))
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to render city page: %v", err), nil)
	}

	var page bytes.Buffer
	if err := templates.City.Execute(&page, data); err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to render city page: %v", err), nil)
	}

	e.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err = e.Response.Write(page.Bytes())
	return err
}

// RedirectToCitiesIndex serves GET /villes: a permanent 301 to the canonical
// /villes/. The router's built-in trailing-slash redirect is 307, which
// search engines treat as temporary.
func RedirectToCitiesIndex(e *core.RequestEvent) error {
	return e.Redirect(http.StatusMovedPermanently, "/villes/")
}

// RedirectToCityPage serves GET /villes/{slug}: a permanent 301 to the
// canonical /villes/{slug}/.
func RedirectToCityPage(e *core.RequestEvent) error {
	return e.Redirect(http.StatusMovedPermanently, "/villes/"+e.Request.PathValue("slug")+"/")
}

// eventRepositoryOf returns the shared EventRepository the server registers in
// the app store at boot.
func eventRepositoryOf(e *core.RequestEvent) (application.EventRepository, error) {
	eventRepository, ok := e.App.Store().Get("eventRepository").(application.EventRepository)
	if !ok {
		return nil, e.Error(http.StatusInternalServerError, "event repository not found", nil)
	}
	return eventRepository, nil
}

// findCityBySlug resolves a URL slug to the city whose folded name produced
// it. When several spellings fold to the same slug, the most active one wins.
func findCityBySlug(cities []application.CityEventCount, slug string) (application.CityEventCount, bool) {
	for _, city := range cities {
		if slugify(city.Name) == slug {
			return city, true
		}
	}
	return application.CityEventCount{}, false
}

type citiesPageData struct {
	Title          string
	Description    string
	Canonical      string
	BreadcrumbJSON template.JS
	OGURL          string
	OGImage        string
	Cities         []citiesPageCity
}

type citiesPageCity struct {
	Name  string
	URL   string
	Count int
}

func buildCitiesPageData(cities []application.CityEventCount, base string) (citiesPageData, error) {
	entries := make([]citiesPageCity, len(cities))
	for i, city := range cities {
		entries[i] = citiesPageCity{
			Name:  city.Name,
			URL:   "/villes/" + slugify(city.Name) + "/",
			Count: city.Count,
		}
	}

	// The index sits directly under the home page: Accueil → Villes.
	breadcrumbJSON, err := buildBreadcrumbJSONLD([]breadcrumb{
		{Name: "Accueil", URL: base + "/"},
		{Name: "Villes"},
	})
	if err != nil {
		return citiesPageData{}, err
	}

	return citiesPageData{
		Title:          "Événements par ville — sortir.in",
		Description:    "Tous les événements par ville : concerts, festivals, marchés et plus encore. Trouvez votre prochaine sortie près de chez vous sur sortir.in.",
		Canonical:      canonicalBaseURL + "/villes/",
		BreadcrumbJSON: breadcrumbJSON,
		OGURL:          base + "/villes/",
		OGImage:        base + ogDefaultImagePath,
		Cities:         entries,
	}, nil
}

type cityPageData struct {
	Title          string
	Description    string
	Canonical      string
	BreadcrumbJSON template.JS
	OGURL          string
	OGImage        string
	CityName       string
	MapURL         string
	Events         []cityPageEvent
	JSONLD         template.JS
}

type cityPageEvent struct {
	URL   string
	Name  string
	When  string
	Place string
}

func buildCityPageData(city string, events []application.CityEvent, base string) (cityPageData, error) {
	pageEvents := make([]cityPageEvent, len(events))
	for i, event := range events {
		pageEvents[i] = cityPageEvent{
			URL:   "/e/" + event.ID,
			Name:  event.Name,
			When:  formatWhen(event.Begin, event.End),
			Place: event.Place,
		}
	}

	// The map link centers on the first (earliest) event's pin — the same
	// /map/?pin=<lat>,<lon> convention as the event page — and degrades to
	// the plain map when that event has no coordinates.
	mapURL := "/map/"
	if len(events) > 0 {
		if withPin := buildMapURL(events[0].Loc, events[0].Begin); withPin != "" {
			mapURL = withPin
		}
	}

	// The breadcrumb places the hub in the mesh: Accueil → Villes → <Ville>.
	// The last crumb is the page itself and carries no URL.
	breadcrumbJSON, err := buildBreadcrumbJSONLD([]breadcrumb{
		{Name: "Accueil", URL: base + "/"},
		{Name: "Villes", URL: base + "/villes/"},
		{Name: city},
	})
	if err != nil {
		return cityPageData{}, err
	}

	data := cityPageData{
		Title:          fmt.Sprintf("Événements à %s — sortir.in", city),
		Description:    truncateRunes(fmt.Sprintf("Tous les événements à %s : concerts, festivals, marchés et plus. Retrouvez les sorties à %s autour de vous sur sortir.in.", city, city), 160),
		Canonical:      cityURL(city),
		BreadcrumbJSON: breadcrumbJSON,
		OGURL:          base + "/villes/" + slugify(city) + "/",
		OGImage:        ogImageOf(firstEventImage(events), base),
		CityName:       city,
		MapURL:         mapURL,
		Events:         pageEvents,
	}

	jsonLD, err := buildCityJSONLD(events)
	if err != nil {
		return cityPageData{}, err
	}
	data.JSONLD = jsonLD

	return data, nil
}

// cityURL returns the canonical path of a city page.
func cityURL(city string) string {
	return canonicalBaseURL + "/villes/" + slugify(city) + "/"
}

// The structs below mirror the schema.org ItemList subset used to describe
// the city page: a flat list of the events it links to.

type jsonLDItem struct {
	Type     string         `json:"@type"`
	Position int            `json:"position"`
	Item     jsonLDEventRef `json:"item"`
}

type jsonLDEventRef struct {
	Type string `json:"@type"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

type jsonLDItemList struct {
	Context string       `json:"@context"`
	Type    string       `json:"@type"`
	Items   []jsonLDItem `json:"itemListElement"`
}

// buildCityJSONLD serializes the ItemList payload. Like the event page, the
// result is json.Marshal'd — which escapes <, > and & — so a city or event
// name can never break out of the <script> tag it is injected into.
func buildCityJSONLD(events []application.CityEvent) (template.JS, error) {
	items := make([]jsonLDItem, len(events))
	for i, event := range events {
		items[i] = jsonLDItem{
			Type:     "ListItem",
			Position: i + 1,
			Item: jsonLDEventRef{
				Type: "Event",
				Name: event.Name,
				URL:  canonicalBaseURL + "/e/" + event.ID,
			},
		}
	}

	payload, err := json.Marshal(jsonLDItemList{
		Context: "https://schema.org",
		Type:    "ItemList",
		Items:   items,
	})
	if err != nil {
		return "", err
	}
	return template.JS(payload), nil
}
