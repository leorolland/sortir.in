package collector

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
)

const (
	jdsBaseURL       = "https://www.jds.fr"
	jdsMaxPages      = 5
	jdsParisLocation = "Europe/Paris"
	jdsUserAgent     = "Mozilla/5.0 (compatible; sortir.in/1.0; +https://sortir.in)"
)

type jdsCollector struct {
	client *http.Client
}

func NewJDSCollector() application.Collector {
	return &jdsCollector{
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

// jdsInFrance is a cheap pre-gate bounding the collector to the area JDS
// covers: outside it, slugs (london, berlin, ...) never match a city page.
// It is not authoritative — some in-box slugs (bruxelles, geneve, ...)
// soft-404 into a national template; the agenda h1 marker decides.
func jdsInFrance(loc application.CollectLocation) bool {
	return loc.Lat >= 41.0 && loc.Lat <= 51.3 && loc.Lon >= -5.5 && loc.Lon <= 9.8
}

// jdsCityAgendaMarker is the h1 a real JDS city agenda renders
// ("Lyon : Tous les événements"); national fallback templates (soft-404
// slugs, home page) never do.
var jdsCityAgendaMarker = regexp.MustCompile(`<h1[^>]*>[^<]*Tous les événements`)

func jdsCitySlug(city string) string {
	slug := removeAccents(strings.ToLower(city))
	var b strings.Builder
	for _, r := range slug {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

type jdsCard struct {
	URL          string
	Title        string
	DateText     string
	Category     string
	CategoryText string
}

var (
	jdsCardSplit = regexp.MustCompile(`<li class="liste-article-v2-item`)
	// First anchor in a card is the title link to the event page (_A suffix);
	// editorial links (/actu/) share the suffix but never carry a date line.
	jdsCardLink  = regexp.MustCompile(`href="(https://www\.jds\.fr/[^"]+?-[0-9]+_A)"[^>]*>([^<]+)</a>`)
	jdsCardDate  = regexp.MustCompile(`bi-calendar[^>]*></i>\s*([^<]+)`)
	jdsCardBadge = regexp.MustCompile(`<a href="([^"]+?-[0-9]+_B)" class="badge-tag[^"]*">([^<]+)</a>`)
)

func jdsParseCards(body string) []jdsCard {
	var cards []jdsCard
	seen := map[string]bool{}
	chunks := jdsCardSplit.Split(body, -1)
	for _, chunk := range chunks[1:] {
		if end := strings.Index(chunk, "</li>"); end >= 0 {
			chunk = chunk[:end]
		}
		link := jdsCardLink.FindStringSubmatch(chunk)
		if link == nil || strings.Contains(link[1], "/actu/") {
			continue
		}
		card := jdsCard{
			URL:      link[1],
			Title:    html.UnescapeString(strings.TrimSpace(link[2])),
		}
		if date := jdsCardDate.FindStringSubmatch(chunk); date != nil {
			card.DateText = strings.TrimSpace(date[1])
		}
		if badge := jdsCardBadge.FindStringSubmatch(chunk); badge != nil {
			card.Category = badge[1]
			card.CategoryText = html.UnescapeString(strings.TrimSpace(badge[2]))
		}
		if seen[card.URL] {
			continue
		}
		seen[card.URL] = true
		cards = append(cards, card)
	}
	return cards
}

var jdsMonths = map[string]time.Month{
	"janvier": time.January, "février": time.February, "mars": time.March,
	"avril": time.April, "mai": time.May, "juin": time.June,
	"juillet": time.July, "août": time.August, "septembre": time.September,
	"octobre": time.October, "novembre": time.November, "décembre": time.December,
}

// jdsCardEndDate parses the four date-line shapes JDS renders on agenda
// cards ("Le 06/12/2026", "Jusqu'au 03/01/2027", "12/12/2026 → 30/05/2027",
// "Décembre 2026") and returns the latest day the event can still be
// running. Unknown shapes return false so the card stays in (the JSON-LD
// of the detail page is the authority).
func jdsCardEndDate(text string, paris *time.Location) (time.Time, bool) {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return time.Time{}, false
	}

	day := func(s string) (time.Time, bool) {
		t, err := time.ParseInLocation("02/01/2006", strings.TrimSpace(s), paris)
		if err != nil {
			return time.Time{}, false
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, paris), true
	}

	if strings.HasPrefix(text, "le ") {
		return day(strings.TrimPrefix(text, "le "))
	}
	if strings.HasPrefix(text, "jusqu'au ") {
		return day(strings.TrimPrefix(text, "jusqu'au "))
	}
	if _, to, found := strings.Cut(text, " → "); found {
		return day(to) // the start is irrelevant: only the end gates the prefilter
	}
	if month, year, found := strings.Cut(text, " "); found {
		if m, ok := jdsMonths[month]; ok {
			y, err := strconv.Atoi(strings.TrimSpace(year))
			if err != nil {
				return time.Time{}, false
			}
			end := time.Date(y, m+1, 0, 23, 59, 59, 0, paris)
			return end, true
		}
	}
	return time.Time{}, false
}

func (c *jdsCollector) get(url string) (string, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", fmt.Errorf("error creating request: %w", err)
	}
	req.Header.Set("User-Agent", jdsUserAgent)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("error executing request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status code %d for %s", resp.StatusCode, url)
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("error reading response: %w", err)
	}
	return string(raw), nil
}

func (c *jdsCollector) Collect(location application.CollectLocation) ([]application.Event, error) {
	if !jdsInFrance(location) {
		return nil, nil
	}

	paris, err := time.LoadLocation(jdsParisLocation)
	if err != nil {
		return nil, err
	}

	slug := jdsCitySlug(location.City)
	now := time.Now()
	events := []application.Event{}
	seen := map[string]bool{}

	for page := 1; page <= jdsMaxPages; page++ {
		body, err := c.get(fmt.Sprintf("%s/%s/agenda/?page=%d", jdsBaseURL, slug, page))
		if err != nil {
			if page == 1 {
				return nil, err
			}
			break
		}
		if page == 1 && !jdsCityAgendaMarker.MatchString(body) {
			// Slug matched no JDS city: the server rendered a national
			// template whose events would be collected under the wrong city.
			return nil, nil
		}

		cards := jdsParseCards(body)
		if len(cards) == 0 {
			break
		}

		hasUpcoming := false
		for _, card := range cards {
			if end, ok := jdsCardEndDate(card.DateText, paris); ok && end.Before(now) {
				continue
			}
			hasUpcoming = true
			if seen[card.URL] {
				continue
			}
			seen[card.URL] = true

			event := jdsCollectEvent(c, card, paris)
			if event != nil {
				events = append(events, *event)
			}
		}

		if !hasUpcoming {
			break
		}
	}

	return events, nil
}

// jdsCollectEvent fetches one event detail page and turns its JSON-LD into
// an Event; a dead or malformed page only costs that one event.
func jdsCollectEvent(c *jdsCollector, card jdsCard, paris *time.Location) *application.Event {
	body, err := c.get(card.URL)
	if err != nil {
		return nil
	}
	event, err := jdsEventFromHTML(body, card, paris)
	if err != nil {
		return nil
	}
	return event
}

type jdsAddress struct {
	StreetAddress   string `json:"streetAddress"`
	AddressLocality string `json:"addressLocality"`
	PostalCode      string `json:"postalCode"`
}

type jdsPlace struct {
	Name    string     `json:"name"`
	URL     string     `json:"url"`
	Address jdsAddress `json:"address"`
	Geo     struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"geo"`
}

type jdsOffer struct {
	Type     string `json:"@type"`
	Price    any    `json:"price"`
	LowPrice any    `json:"lowPrice"`
}

type jdsEvent struct {
	Name      string          `json:"name"`
	URL       string          `json:"url"`
	StartDate string          `json:"startDate"`
	EndDate   string          `json:"endDate"`
	Location  jdsPlace        `json:"location"`
	Offers    json.RawMessage `json:"offers"`
	Image     json.RawMessage `json:"image"`
}

var jdsLDBlock = regexp.MustCompile(`(?s)<script type="application/ld\+json"[^>]*>(.*?)</script>`)

// jdsFindEventJSON digs the schema.org Event dict (startDate marker) out of
// a page's JSON-LD blocks; JDS emits FAQ/Breadcrumb/Event blocks side by
// side and types vary (MusicEvent, ChildrensEvent, Festival, ...).
func jdsFindEventJSON(block string) (json.RawMessage, bool) {
	var root any
	if err := json.Unmarshal([]byte(block), &root); err != nil {
		return nil, false
	}
	var walk func(node any) json.RawMessage
	walk = func(node any) json.RawMessage {
		switch v := node.(type) {
		case map[string]any:
			if _, ok := v["startDate"]; ok {
				raw, err := json.Marshal(v)
				if err == nil {
					return raw
				}
				return nil
			}
			for _, child := range v {
				if found := walk(child); found != nil {
					return found
				}
			}
		case []any:
			for _, child := range v {
				if found := walk(child); found != nil {
					return found
				}
			}
		}
		return nil
	}
	found := walk(root)
	return found, found != nil
}

func jdsToFloat(v any) (*float64, bool) {
	switch n := v.(type) {
	case float64:
		return &n, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil {
			return nil, false
		}
		return &f, true
	}
	return nil, false
}

func jdsEventPrice(raw json.RawMessage) (*float64, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var single jdsOffer
	if err := json.Unmarshal(raw, &single); err == nil {
		if price, ok := jdsToFloat(single.Price); ok {
			return price, true
		}
		if price, ok := jdsToFloat(single.LowPrice); ok {
			return price, true
		}
	}
	var many []jdsOffer
	if err := json.Unmarshal(raw, &many); err == nil {
		for _, offer := range many {
			if price, ok := jdsToFloat(offer.Price); ok {
				return price, true
			}
		}
		for _, offer := range many {
			if price, ok := jdsToFloat(offer.LowPrice); ok {
				return price, true
			}
		}
	}
	return nil, false
}

func jdsEventImage(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var url string
	if err := json.Unmarshal(raw, &url); err == nil {
		return url
	}
	var obj struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return obj.URL
	}
	return ""
}

// jdsParseLDTime accepts the three layouts schema.org data carries on JDS
// ("2026-12-11T20:00:00+01:00", "2026-12-11T20:00:00", "2027-03-27").
// Date-only values anchor to Paris midnight (begin) or end of day (end),
// the same convention as the datatourisme collector.
func jdsParseLDTime(s string, paris *time.Location, endOfDay bool) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
		return t.In(paris), true
	}
	if t, err := time.ParseInLocation("2006-01-02", s, paris); err == nil {
		if endOfDay {
			return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, paris), true
		}
		return t, true
	}
	return time.Time{}, false
}

// jdsCategoryWords extracts the category words from a badge URL
// (".../manifestations-fetes-festivals-137_B" -> the three words).
func jdsCategoryWords(categoryURL string) []string {
	segment := categoryURL
	if i := strings.LastIndex(segment, "/"); i >= 0 {
		segment = segment[i+1:]
	}
	segment = strings.TrimSuffix(segment, "_B")
	if i := strings.LastIndex(segment, "-"); i >= 0 {
		if _, err := strconv.Atoi(segment[i+1:]); err == nil {
			segment = segment[:i]
		}
	}
	return strings.Split(segment, "-")
}

func jdsEventFromHTML(body string, card jdsCard, paris *time.Location) (*application.Event, error) {
	var eventJSON json.RawMessage
	for _, block := range jdsLDBlock.FindAllStringSubmatch(body, -1) {
		if found, ok := jdsFindEventJSON(block[1]); ok {
			eventJSON = found
			break
		}
	}
	if eventJSON == nil {
		return nil, fmt.Errorf("no JSON-LD event found in %s", card.URL)
	}

	var data jdsEvent
	if err := json.Unmarshal(eventJSON, &data); err != nil {
		return nil, fmt.Errorf("error decoding JSON-LD event: %w", err)
	}

	if data.Name == "" || data.Location.Geo.Latitude == 0 && data.Location.Geo.Longitude == 0 {
		return nil, fmt.Errorf("event lacks name or geo: %s", card.URL)
	}

	begin, ok := jdsParseLDTime(data.StartDate, paris, false)
	if !ok {
		return nil, fmt.Errorf("unparseable startDate %q: %s", data.StartDate, card.URL)
	}
	end, ok := jdsParseLDTime(data.EndDate, paris, true)
	if !ok {
		return nil, fmt.Errorf("unparseable endDate %q: %s", data.EndDate, card.URL)
	}

	words := []string{}
	if card.Category != "" {
		words = jdsCategoryWords(card.Category)
	}
	keywords := append([]string{}, words...)
	if card.CategoryText != "" {
		keywords = append(keywords, card.CategoryText)
	}

	source := data.URL
	if source == "" {
		source = card.URL
	}

	event := application.Event{
		Name:   html.UnescapeString(data.Name),
		Kind:   application.ClassifyKind(application.KindSignals{
			Title:    data.Name,
			Keywords: keywords,
			Place:    data.Location.Name,
			Address:  data.Location.Address.StreetAddress,
			Source:   source,
		}),
		Genres: words,
		Begin:  begin,
		End:    end,
		Loc: application.EventLocation{
			Lat:  data.Location.Geo.Latitude,
			Lon:  data.Location.Geo.Longitude,
			City: data.Location.Address.AddressLocality,
		},
		Place:   data.Location.Name,
		Address: strings.TrimSpace(strings.Join([]string{
			data.Location.Address.StreetAddress,
			data.Location.Address.PostalCode,
			data.Location.Address.AddressLocality,
		}, " ")),
		Source: source,
		Img:    jdsEventImage(data.Image),
	}
	if price, ok := jdsEventPrice(data.Offers); ok {
		event.Price = price
		currency := "EUR"
		event.PriceCurrency = &currency
	}

	return &event, nil
}
