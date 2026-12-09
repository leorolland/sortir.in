package collector

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/leorolland/sortir.in/pkg/application"
)

// dedupeEvents removes events sharing the same name and time span, a common
// artifact of sources expanding multi-occurrence events per date.
func dedupeEvents(events []application.Event) []application.Event {
	seen := make(map[string]bool)
	unique := make([]application.Event, 0, len(events))
	for _, event := range events {
		key := fmt.Sprintf("%s|%d|%d", event.Name, event.Begin.Unix(), event.End.Unix())
		if seen[key] {
			continue
		}
		seen[key] = true
		unique = append(unique, event)
	}
	return unique
}

// Near-identical place entries: DATAtourisme carries the venue ("Arc de
// Triomphe", "Dominant les Champs-Élysées…") next to derived products at
// the same spot ("Visitez l'Arc de triomphe", "Audioguide…", "Billet…").
// Each doc has its own URI, so the url upsert keeps them all as separate
// pins. The crawl dedupes instead: entries cluster when their folded names
// overlap (containment either way) and they sit within
// placeDedupMaxMeters; one winner survives per cluster.
//
// Winner: higher fame first (the Wikidata-matched landmark), then the
// shortest folded name (the canonical label — products prepend "visitez",
// "audioguide", suffix tickets), then the richest description ("Arc de
// Triomphe" appears twice with different texts), then URL for stability.
const (
	placeDedupMaxMeters = 150
	placeDedupCell      = 0.005 // ~550m: the 3x3 neighborhood covers the radius
)

type placeDedupNode struct {
	parent int
	lat    float64
	lon    float64
	folded string
}

func dedupePlaces(places []application.Place) []application.Place {
	nodes := make([]placeDedupNode, len(places))
	for i, place := range places {
		nodes[i] = placeDedupNode{
			parent: i,
			lat:    place.Loc.Lat, lon: place.Loc.Lon,
			folded: foldFameName(place.Name),
		}
	}

	find := func(i int) int {
		for nodes[i].parent != i {
			nodes[i].parent = nodes[nodes[i].parent].parent
			i = nodes[i].parent
		}
		return i
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			nodes[ra].parent = rb
		}
	}

	grid := make(map[[2]int][]int, len(places))
	for i := range nodes {
		cell := [2]int{
			int(math.Floor(nodes[i].lat / placeDedupCell)),
			int(math.Floor(nodes[i].lon / placeDedupCell)),
		}
		grid[cell] = append(grid[cell], i)
	}

	for i := range nodes {
		cellX, cellY := int(math.Floor(nodes[i].lat/placeDedupCell)), int(math.Floor(nodes[i].lon/placeDedupCell))
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for _, j := range grid[[2]int{cellX + dx, cellY + dy}] {
					if j >= i {
						continue
					}
					if nodes[i].folded == "" || nodes[j].folded == "" {
						continue
					}
					overlap := nodes[i].folded == nodes[j].folded ||
						strings.Contains(nodes[i].folded, nodes[j].folded) ||
						strings.Contains(nodes[j].folded, nodes[i].folded)
					if !overlap {
						continue
					}
					if distanceMeters(nodes[i].lat, nodes[i].lon, nodes[j].lat, nodes[j].lon) <= placeDedupMaxMeters {
						union(i, j)
					}
				}
			}
		}
	}

	clusters := make(map[int][]int)
	for i := range nodes {
		root := find(i)
		clusters[root] = append(clusters[root], i)
	}

	deduped := make([]application.Place, 0, len(clusters))
	dropped := 0
	for _, members := range clusters {
		winner := members[0]
		for _, m := range members[1:] {
			if placeDedupBetter(places[m], places[winner], nodes[m].folded, nodes[winner].folded) {
				winner = m
			}
		}
		deduped = append(deduped, places[winner])
		dropped += len(members) - 1
	}
	if dropped > 0 {
		sort.Slice(deduped, func(a, b int) bool {
			return deduped[a].URL < deduped[b].URL
		})
	}
	return deduped
}

// placeDedupBetter reports whether a should win the cluster over b.
func placeDedupBetter(a, b application.Place, aFolded, bFolded string) bool {
	if a.Fame != b.Fame {
		return a.Fame > b.Fame
	}
	if len(aFolded) != len(bFolded) {
		return len(aFolded) < len(bFolded)
	}
	if len([]rune(a.Description)) != len([]rune(b.Description)) {
		return len([]rune(a.Description)) > len([]rune(b.Description))
	}
	return a.URL < b.URL
}
