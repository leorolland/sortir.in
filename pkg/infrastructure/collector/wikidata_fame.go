package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Wikidata fame enrichment: the number of Wikipedia language editions
// linking to a place (sitelinks) is the only usable notoriety proxy —
// DATAtourisme carries no reviews or visit counts. One SPARQL download per
// collect run returns every French POI with sitelinks above the floor;
// matching against DATAtourisme entries is then local (distance + name).
// See docs/adr/0016-permanent-places.md for the tier thresholds.

const (
	wikidataSparqlURL = "https://query-next.wikidata.org/sparql"
	wikidataFloor     = 25 // sitelinks below this never reach fame 4
	wikidataFameFive  = 55 // the ~270 most-linked POIs of France
	wikidataTimeout   = 90 * time.Second

	// wikidataMatchMeters: a Wikidata item only matches a place this close;
	// beyond that, same-name places (chain stores, twin churches) diverge.
	wikidataMatchMeters = 150

	// fame grid cell size (~2km): the 3x3 neighborhood of a lookup covers
	// any point within 150m with margin at French latitudes.
	fameGridCell = 0.02
)

// placeFameSource answers "how famous is a place here". It returns 0 when it
// has no signal (source unavailable or nothing matched); the collector
// combines it with its description-based tiers via max.
type placeFameSource interface {
	fameAt(lat, lon float64, name string) int
}

// wikidataFameItem is one SPARQL result row: a labeled, located French POI.
type wikidataFameItem struct {
	name string // folded label, lowercase letters and digits only
	lat  float64
	lon  float64
	tier int
}

type wikidataFameSource struct {
	grid map[[2]int][]wikidataFameItem
}

type wikidataSparqlResponse struct {
	Results struct {
		Bindings []struct {
			Label struct {
				Value string `json:"value"`
			} `json:"itemLabel"`
			Lat struct {
				Value string `json:"value"`
			} `json:"lat"`
			Lon struct {
				Value string `json:"value"`
			} `json:"lon"`
			Sl struct {
				Value string `json:"value"`
			} `json:"sl"`
		} `json:"bindings"`
	} `json:"results"`
}

// wikidataFameQuery: French POIs with coordinates and enough sitelinks to
// matter. Communes, departments, regions and humans are excluded at the
// source — a village church named after its commune must not inherit the
// commune's notoriety.
const wikidataFameQuery = `SELECT ?itemLabel ?lat ?lon ?sl WHERE {
  ?item wdt:P17 wd:Q142 .
  ?item p:P625 ?loc .
  ?loc ps:P625 ?coord .
  ?loc psv:P625 ?coordNode .
  ?coordNode wikibase:geoLatitude ?lat ; wikibase:geoLongitude ?lon .
  ?item wikibase:sitelinks ?sl .
  FILTER(?sl >= 25)
  FILTER NOT EXISTS { ?item wdt:P31 wd:Q5 }
  FILTER NOT EXISTS { ?item wdt:P31 wd:Q484170 }
  FILTER NOT EXISTS { ?item wdt:P31 wd:Q2747928 }
  FILTER NOT EXISTS { ?item wdt:P31 wd:Q6465 }
  FILTER NOT EXISTS { ?item wdt:P31 wd:Q36784 }
  SERVICE wikibase:label { bd:serviceParam wikibase:language "fr,en". }
}`

// fetchWikidataFame downloads the full French fame dataset in one request —
// the documented WDQS limits allow far more than one call per collect run.
func fetchWikidataFame(ctx context.Context, endpoint string, client *http.Client) (*wikidataFameSource, error) {
	sparqlCtx, cancel := context.WithTimeout(ctx, wikidataTimeout)
	defer cancel()

	form := url.Values{"query": {wikidataFameQuery}}
	req, err := http.NewRequestWithContext(sparqlCtx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/sparql-results+json")
	req.Header.Set("User-Agent", "sortir.in places collector (github.com/leorolland/sortir.in)")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return nil, fmt.Errorf("wikidata fame query returned %d: %.300s", resp.StatusCode, body)
	}

	var parsed wikidataSparqlResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}

	source := &wikidataFameSource{grid: make(map[[2]int][]wikidataFameItem)}
	for _, binding := range parsed.Results.Bindings {
		sitelinks, err := strconv.Atoi(binding.Sl.Value)
		if err != nil {
			continue
		}
		tier := 0
		switch {
		case sitelinks >= wikidataFameFive:
			tier = 5
		case sitelinks >= wikidataFloor:
			tier = 4
		}
		lat, latErr := strconv.ParseFloat(binding.Lat.Value, 64)
		lon, lonErr := strconv.ParseFloat(binding.Lon.Value, 64)
		if tier == 0 || latErr != nil || lonErr != nil || binding.Label.Value == "" {
			continue
		}
		source.grid[fameCellKey(lat, lon)] = append(
			source.grid[fameCellKey(lat, lon)],
			wikidataFameItem{name: foldFameName(binding.Label.Value), lat: lat, lon: lon, tier: tier},
		)
	}
	return source, nil
}

// idleFameSource is the graceful-degradation fallback: no signal, no panic
// when the SPARQL download fails.
type idleFameSource struct{}

func (idleFameSource) fameAt(lat, lon float64, name string) int { return 0 }

// fameAt returns the highest fame tier among the Wikidata items within
// matching distance of (lat, lon) whose folded name overlaps the place's.
func (s *wikidataFameSource) fameAt(lat, lon float64, name string) int {
	if len(s.grid) == 0 {
		return 0
	}
	folded := foldFameName(name)
	if folded == "" {
		return 0
	}

	cellX, cellY := int(math.Floor(lat/fameGridCell)), int(math.Floor(lon/fameGridCell))
	best := 0
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for _, item := range s.grid[[2]int{cellX + dx, cellY + dy}] {
				if item.tier <= best {
					continue
				}
				if distanceMeters(lat, lon, item.lat, item.lon) > wikidataMatchMeters {
					continue
				}
				if strings.Contains(item.name, folded) || strings.Contains(folded, item.name) {
					best = item.tier
				}
			}
		}
	}
	return best
}

func fameCellKey(lat, lon float64) [2]int {
	return [2]int{int(math.Floor(lat / fameGridCell)), int(math.Floor(lon / fameGridCell))}
}

// distanceMeters is the equirectangular approximation: at 150m threshold and
// French latitudes it stays well under a meter of error, with no deps.
func distanceMeters(lat1, lon1, lat2, lon2 float64) float64 {
	dLat := (lat2 - lat1) * 111320
	dLon := (lon2 - lon1) * 111320 * math.Cos((lat1+lat2)/2*math.Pi/180)
	return math.Hypot(dLat, dLon)
}

// foldFameName reduces a label to lowercase unaccented letters and digits so
// "Château de Chambord" matches "chateau de chambord". Punctuation and
// spaces are stripped: containment matching works on the compact form
// ("latoureiffel" vs "toureiffel").
func foldFameName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch r {
		case 'à', 'â', 'ä':
			r = 'a'
		case 'é', 'è', 'ê', 'ë':
			r = 'e'
		case 'î', 'ï':
			r = 'i'
		case 'ô', 'ö':
			r = 'o'
		case 'ù', 'û', 'ü':
			r = 'u'
		case 'ç':
			r = 'c'
		case 'œ':
			b.WriteRune('o')
			r = 'e'
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// truncateRunes cuts s to at most max runes, on a rune boundary.
func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}
