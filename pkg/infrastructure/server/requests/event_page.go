package requests

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	_ "time/tzdata" // embed the tz database: Europe/Paris must resolve without OS tzdata

	"github.com/leorolland/sortir.in/pkg/application"
	"github.com/leorolland/sortir.in/pkg/infrastructure/server/templates"
	"github.com/pocketbase/pocketbase/core"
)

// EventRetention is how long an event stays reachable on /e/{id} after its
// end: expired pages render a "terminated" banner and noindex, and are purged
// by the expired-events cron after this window (ADR 0012).
const EventRetention = 90 * 24 * time.Hour

var parisLocation = loadParisLocation()

func loadParisLocation() *time.Location {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		return time.UTC
	}
	return loc
}

func GetEventPage(e *core.RequestEvent) error {
	eventRepository, ok := e.App.Store().Get("eventRepository").(application.EventRepository)
	if !ok {
		return e.Error(http.StatusInternalServerError, "event repository not found", nil)
	}

	event, err := eventRepository.ByID(e.Request.PathValue("id"))
	if errors.Is(err, application.ErrEventNotFound) {
		// The event was purged (90 days after its end, ADR 0012) or never
		// existed: 410, not a redirect — Google reads a 301 to an unrelated
		// page as a soft 404 and deindexes 410s faster.
		var page bytes.Buffer
		if err := templates.Gone.Execute(&page, nil); err != nil {
			return e.Error(http.StatusInternalServerError, "failed to render gone page", nil)
		}
		return e.HTML(http.StatusGone, page.String())
	}
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to get event: %v", err), nil)
	}

	expired := !event.End.After(time.Now())

	data, err := buildEventPageData(event, expired, baseURL(e.Request), e.Request.PathValue("id"))
	if err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to render event page: %v", err), nil)
	}

	// Buffer the whole page so a template error cannot leave a half-written
	// body behind a 200.
	var page bytes.Buffer
	if err := templates.Event.Execute(&page, data); err != nil {
		return e.Error(http.StatusInternalServerError, fmt.Sprintf("failed to render event page: %v", err), nil)
	}

	e.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err = e.Response.Write(page.Bytes())
	return err
}

type eventPageData struct {
	Title          string
	Description    string
	Expired        bool
	JSONLD         template.JS
	BreadcrumbJSON template.JS
	OGURL          string
	OGImage        string
	KindLabel      string
	Name           string
	When           string
	Place          string
	Address        string
	Price          string
	Image          string
	MapURL         string
	NearbyURL      string
	SourceURL      string
	CityURL        string
	CityName       string
}

// buildEventPageData assembles the page data. base is the absolute
// scheme://host prefix the Open Graph URLs need (og:url and the og:image
// fallback must be absolute), id the event's public record id.
func buildEventPageData(event application.Event, expired bool, base, id string) (eventPageData, error) {
	when := formatWhen(event.Begin, event.End)

	name := event.Name
	if name == "" {
		name = "Événement"
	}

	data := eventPageData{
		Title:       buildTitle(event.Name),
		Description: buildMetaDescription(event, when),
		Expired:     expired,
		KindLabel:   kindLabel(event.Kind),
		Name:        name,
		When:        when,
		Place:       event.Place,
		Address:     event.Address,
		Price:       formatPrice(event.Price, event.PriceCurrency),
		Image:       event.Img,
		MapURL:      buildMapURL(event.Loc, event.Begin),
		NearbyURL:   buildNearbyURL(event),
		SourceURL:   event.Source,
		OGURL:       base + "/e/" + id,
		OGImage:     ogImageOf(event.Img, base),
	}

	// The footer links to the event's city page when the loc JSON carries a
	// city name, meshing the /e/ pages with the /villes/ hubs (ADR 0013).
	// The breadcrumb follows the same mesh: Accueil → Villes → <Ville> →
	// <Event> with a city, Accueil → <Event> without. The last crumb is the
	// page itself and carries no URL.
	crumbs := []breadcrumb{{Name: "Accueil", URL: base + "/"}}
	if event.Loc.City != "" {
		data.CityName = event.Loc.City
		data.CityURL = "/villes/" + slugify(event.Loc.City) + "/"
		crumbs = append(crumbs,
			breadcrumb{Name: "Villes", URL: base + "/villes/"},
			breadcrumb{Name: event.Loc.City, URL: base + data.CityURL},
		)
	}
	crumbs = append(crumbs, breadcrumb{Name: name})

	breadcrumbJSON, err := buildBreadcrumbJSONLD(crumbs)
	if err != nil {
		return eventPageData{}, err
	}
	data.BreadcrumbJSON = breadcrumbJSON

	jsonLD, err := buildJSONLD(event, data.Description)
	if err != nil {
		return eventPageData{}, err
	}
	data.JSONLD = jsonLD

	return data, nil
}

func buildTitle(name string) string {
	if name == "" {
		return "Événement — sortir.in"
	}
	return fmt.Sprintf("«%s» — sortir.in", name)
}

// buildMetaDescription assembles a short description from what we know of the
// event (name, place, date), truncated to the ~160 characters search engines
// display.
func buildMetaDescription(event application.Event, when string) string {
	description := event.Name
	if description == "" {
		description = "Événement"
	}
	if event.Place != "" {
		description += " — " + event.Place
	}
	description += ", " + when + ". Retrouvez tous les événements autour de vous sur sortir.in."
	return truncateRunes(description, 160)
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

// kindLabel mirrors the French labels of ui/src/lib/utils/kinds.ts, in the
// singular form a single event page expects.
func kindLabel(kind application.Kind) string {
	labels := map[application.Kind]string{
		application.KindConcert:        "Concert",
		application.KindTheater:        "Théâtre",
		application.KindMovie:          "Cinéma",
		application.KindFestival:       "Festival",
		application.KindParty:          "Soirée",
		application.KindKaraoke:        "Karaoké",
		application.KindBusiness:       "Professionnel",
		application.KindFoodDrinks:     "Food & boissons",
		application.KindSports:         "Sport",
		application.KindExhibitions:    "Exposition",
		application.KindHealthWellness: "Bien-être",
		application.KindCircus:         "Cirque",
		application.KindWorkshop:       "Atelier",
		application.KindFleaMarket:     "Brocante",
		application.KindMarket:         "Marché",
		application.KindSolidarity:     "Solidarité",
	}
	if label, ok := labels[kind]; ok {
		return label
	}
	return "Événement"
}

var (
	frenchDays   = [...]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}
	frenchMonths = [...]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
)

// formatWhen renders the event's date range in French, in Europe/Paris time,
// in one of the two shapes: "samedi 5 décembre 2026, de 20h30 à 23h" or
// "du samedi 5 décembre 2026 à 20h30 au dimanche 7 décembre 2026 à 2h".
func formatWhen(begin, end time.Time) string {
	beginParis, endParis := begin.In(parisLocation), end.In(parisLocation)

	if sameDay(beginParis, endParis) {
		return fmt.Sprintf("%s, de %s à %s",
			formatFrenchDate(beginParis),
			formatFrenchTime(beginParis), formatFrenchTime(endParis))
	}

	return fmt.Sprintf("du %s à %s au %s à %s",
		formatFrenchDate(beginParis), formatFrenchTime(beginParis),
		formatFrenchDate(endParis), formatFrenchTime(endParis))
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func formatFrenchDate(t time.Time) string {
	return fmt.Sprintf("%s %d %s %d", frenchDays[t.Weekday()], t.Day(), frenchMonths[t.Month()-1], t.Year())
}

func formatFrenchTime(t time.Time) string {
	if t.Minute() == 0 {
		return fmt.Sprintf("%dh", t.Hour())
	}
	return fmt.Sprintf("%dh%02d", t.Hour(), t.Minute())
}

// formatPrice renders the price with the UI's conventions (EUR becomes "€",
// cf. EventDescription.svelte; a missing currency defaults to it) and the
// French decimal separator. Returns "" when there is nothing to show:
// PUT /api/events stores 0 for an absent price.
func formatPrice(price *float64, currency *string) string {
	if price == nil || *price <= 0 {
		return ""
	}

	symbol := "€"
	if currency != nil && *currency != "" && *currency != "EUR" {
		symbol = *currency
	}

	value := strconv.FormatFloat(*price, 'f', -1, 64)
	return strings.Replace(value, ".", ",", 1) + " " + symbol
}

// buildMapURL returns the map deep link focusing the event's pin — the
// `pin=<lat>,<lon>` parameter of ui/src/lib/utils/viewState.ts — or "" when
// the event has no coordinates. The time filter opens on the two-weeks
// range; events beginning further out open on their own day (`date=`),
// the only window guaranteed to show them.
func buildMapURL(loc application.EventLocation, begin time.Time) string {
	if !hasCoordinates(loc) {
		return ""
	}
	link := "/map/?pin=" + strconv.FormatFloat(loc.Lat, 'f', -1, 64) + "," + strconv.FormatFloat(loc.Lon, 'f', -1, 64)
	if begin.After(time.Now().Add(14 * 24 * time.Hour)) {
		// -3h folds the 3am boundary onto midnight: a night event starting
		// after midnight lands on its starting day's window
		day := begin.In(parisLocation).Add(-3 * time.Hour).Format("2006-01-02")
		return link + "&date=" + day
	}
	return link + "&range=two_weeks"
}

func hasCoordinates(loc application.EventLocation) bool {
	return loc.Lat != 0 || loc.Lon != 0
}

// buildNearbyURL returns the map deep link for the "other events nearby"
// door: centered on the event's city (or, cityless, on its coordinates as
// an "around" pick), this-week range, every kind visible. "" when the event
// has no coordinates to anchor on.
func buildNearbyURL(event application.Event) string {
	if !hasCoordinates(event.Loc) {
		return ""
	}
	coords := strconv.FormatFloat(event.Loc.Lat, 'f', -1, 64) + "," + strconv.FormatFloat(event.Loc.Lon, 'f', -1, 64)
	ou := coords
	if event.Loc.City != "" {
		ou = url.QueryEscape(event.Loc.City) + "@" + coords
	}
	return "/map/?lat=" + strconv.FormatFloat(event.Loc.Lat, 'f', -1, 64) +
		"&lng=" + strconv.FormatFloat(event.Loc.Lon, 'f', -1, 64) +
		"&z=12&ou=" + ou + "&range=this_week&quoi=tout"
}

// The structs below mirror the schema.org Event subset Google Events reads
// (https://developers.google.com/search/docs/appearance/structured-data/event).

type jsonLDGeo struct {
	Type      string  `json:"@type"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type jsonLDPlace struct {
	Type    string     `json:"@type"`
	Name    string     `json:"name,omitempty"`
	Address string     `json:"address,omitempty"`
	Geo     *jsonLDGeo `json:"geo,omitempty"`
}

type jsonLDOffer struct {
	Type          string  `json:"@type"`
	Price         float64 `json:"price"`
	PriceCurrency string  `json:"priceCurrency"`
	Availability  string  `json:"availability"`
}

type jsonLDEvent struct {
	Context             string       `json:"@context"`
	Type                string       `json:"@type"`
	Name                string       `json:"name"`
	StartDate           string       `json:"startDate"`
	EndDate             string       `json:"endDate,omitempty"`
	EventStatus         string       `json:"eventStatus"`
	EventAttendanceMode string       `json:"eventAttendanceMode"`
	Description         string       `json:"description,omitempty"`
	Location            *jsonLDPlace `json:"location,omitempty"`
	Image               []string     `json:"image,omitempty"`
	Offers              *jsonLDOffer `json:"offers,omitempty"`
}

// buildJSONLD serializes the schema.org Event payload. json.Marshal escapes
// <, > and & by default, so the result can never break out of the <script>
// tag it is injected into.
func buildJSONLD(event application.Event, description string) (template.JS, error) {
	ld := jsonLDEvent{
		Context:             "https://schema.org",
		Type:                "Event",
		Name:                event.Name,
		StartDate:           event.Begin.In(parisLocation).Format("2006-01-02T15:04:05Z07:00"),
		EndDate:             event.End.In(parisLocation).Format("2006-01-02T15:04:05Z07:00"),
		EventStatus:         "https://schema.org/EventScheduled",
		EventAttendanceMode: "https://schema.org/OfflineEventAttendanceMode",
		Description:         description,
	}

	if event.Place != "" || event.Address != "" || hasCoordinates(event.Loc) {
		location := &jsonLDPlace{Type: "Place", Name: event.Place, Address: event.Address}
		if hasCoordinates(event.Loc) {
			location.Geo = &jsonLDGeo{Type: "GeoCoordinates", Latitude: event.Loc.Lat, Longitude: event.Loc.Lon}
		}
		ld.Location = location
	}

	if event.Img != "" {
		ld.Image = []string{event.Img}
	}

	if event.Price != nil && *event.Price > 0 {
		currency := "EUR"
		if event.PriceCurrency != nil && *event.PriceCurrency != "" {
			currency = *event.PriceCurrency
		}
		ld.Offers = &jsonLDOffer{
			Type:          "Offer",
			Price:         *event.Price,
			PriceCurrency: currency,
			Availability:  "https://schema.org/InStock",
		}
	}

	payload, err := json.Marshal(ld)
	if err != nil {
		return "", err
	}
	return template.JS(payload), nil
}
