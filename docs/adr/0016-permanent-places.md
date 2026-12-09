# ADR 0016 — Permanent places outside the event cycle

- **Status:** Accepted
- **Date:** 2026-12-08

## Context

The map only shows events: dated records that expire and get re-collected in
fast cycles. "Things you can go out to" — museums, pools, libraries, parks,
venues — are permanent and have no dates, but nothing represents them. The
first source considered was sortons.app's permanent-places directory; its
CGU forbid scraping and its robots.txt blocks every robot outside the big
search engines, so it was dropped.

## Decision

- **New `places` collection**, one row per venue, no dates: `name`, `kind`,
  `loc` (GeoPoint, same JSON layout as events), `address`, `city`,
  `description`, `url` (upsert key, unique index), `website`, `phone`,
  `source`. Read rules public; writes go through the server only.
- **`PlaceKind` is separate from event `Kind`** (`museum`, `culture`,
  `leisure`, `nature`, `heritage`): places are venues, not event categories,
  and the kind filter chips must not mix the two. `kind` stays free text in
  the DB so new kinds ship without a migration.
- **Collection source: DATAtourisme open data** (open licence, ~110k POIs)
  via the same anonymous Elasticsearch endpoint as the event collector
  (ADR 0007's nationwide pattern): the four ontology branches
  `CulturalSite`, `SportsAndLeisurePlace`, `NaturalHeritage`,
  `ReligiousSite`, minus `EntertainmentAndEvent` docs. Hotels, restaurants
  and shops are out of scope for now. The crawl also dedupes: DATAtourisme
  publishes a venue next to derived products at the same spot ("Visitez…",
  "Audioguide…"); entries whose folded names overlap within 150m collapse
  to one winner (fame, then shortest canonical name, then richest
  description) — ~3.9k docs dropped on the 12/2026 run.
- **Fame ranks every place 1-5** (amended 08.12.2026): pin size grows with
  fame and each tier gets its own zoom threshold — fame 5 (the ~270
  unmissable landmarks) surfaces from city level (z10), fame 1-2 only at
  street level (z14). DATAtourisme carries no popularity signal (no
  reviews, and description length does not separate the Louvre from a
  gîte), so fame combines two proxies:
  - **Wikidata sitelinks own the top of the ladder** (downloaded once per
    collect run, one SPARQL request — within the documented WDQS budget):
    ≥55 links → fame 5, ≥25 → fame 4. Communes, regions and humans are
    excluded in the query so a village church never inherits the commune's
    notoriety. Matching is local: ≤150m plus folded-name overlap
    (accents/case stripped, containment either way); multiple matches take
    the max tier.
  - **Editorial effort of the source entry grades the anonymous middle
    only, capped at 3**: empty description → 1, <300 chars → 2, else → 3.
    A rich description must never outrank a landmark with a thin entry
    (the Rennes parliament, 13 sitelinks, vs a well-edited dance center
    settled it). Descriptions are ingested for the popup (capped at 2000
    chars) regardless of fame.
  If the Wikidata download fails the run degrades to description tiers —
  a collect never fails because of fame.
- **Slow cycle, run rarely**: `go run cmd/populate/populate.go places` walks
  the whole dataset with `search_after` paging (from+size caps at 10k) and
  upserts by `url` — idempotent re-runs, no expiry cron. Nothing refreshes
  places automatically; the dataset barely changes.
- **API**: `GET /api/places?north&south&east&west` returns `PlacePin`s in
  bounds (no date window — ADR 0003's shared window does not apply),
  ordered by fame DESC: the 5000-row cap keeps famous places in far-zoom
  payloads, and render order makes them win clicks at the same spot.
  `PUT /api/places` batches upserts. A pin carries its whole popup data
  (name, kind, address, phone, website, description, fame): one place is
  one pin, no aggregation, no click-time fetch. Eager bounds expansion
  matches the pins store.
- **Map rendering (amended 08.12.2026: raw emoji markers)**: places render
  **under** the event pins as plain emoji — no circle, no glyph design —
  one emoji per kind, drawn to a canvas image at load. One symbol layer
  per fame tier; tier drives both size and the zoom the tier first shows
  at (landmarks from city level z10, the anonymous ones from z15). The
  tiers are placement-ordered famous-first with `icon-allow-overlap` off:
  MapLibre's collision index gives the space to the most famous emoji and
  the least known one hides when two are visually close — pins of the same
  family never overlap. Every place carries its name on the same symbol
  as plain text under the emoji: icon and text are placed as one unit, so
  a symbol hidden by collision takes its label with it — no orphan labels,
  no label without its emoji. Every symbol above
  the map negotiates space through MapLibre's one shared collision index,
  walked from the **top** of the style down — the topmost layer claims
  space first, so paint order and win order coincide: cluster count text
  first, then event balloons (balloon + title, ADR 0008), then place
  tiers famous-first — the least known emoji is what yields. Within a
  tier, fame is equal, so the shortest name claims space first (verbose
  compound names are almost never the emblematic one). Balloons and
  emojis never hide themselves (`allow-overlap`); they win by sitting
  higher in the style. Clicks route through one `queryRenderedFeatures`
  across every tier and the event layers — the topmost layer wins.
- **Popups**: a place click opens a lighter `PlacePopup` (same
  FloatingPanel/sheet contract as ADR 0006) with contact info and map-app
  links. The focus is ephemeral — **not** encoded in the URL, unlike event
  pins (ADR 0005): places are background data, not a shareable focus.

## Consequences

- The `quoi` kind filter ignores places: they always render, whatever the
  date range picked (they have none).
- `place_fame_*` joins `event_points` in the click layer list; new pin
  families must be added there and kept topmost-aware.
- Fame is bounded by its proxies: a landmark absent from Wikidata caps at
  description tier (4), and ~270 places share fame 5 nationally. Revisit
  the thresholds only with a better signal, not by tuning numbers.
- Adding venue categories later (hotels, restaurants, shops) means listing
  more ontology URIs in the collector and new kinds + glyphs; the schema
  already accepts them.
- The collect_runs journal stays event-only: the stats poster reads "last
  collection" in event terms.
