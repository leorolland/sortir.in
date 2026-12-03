# ADR 0010 — Poster landing page

- **Status:** Accepted
- **Date:** 2026-12-02
- **Supersedes:** the landing-page part of ADR 0009 (the multi-kind filter
  store and map-side chips it introduced remain in force), and the
  sentence-based "guichet" design this ADR first recorded

## Context

The category landing page (ADR 0009) reads as a generic AI-generated page:
dark background, aurora gradient blobs, glassmorphism cards, emoji icon tiles,
staggered entrance animations — every hallmark of the "AI slop" aesthetic.
It also hides the product: the map, the real events and the real numbers
never appear before `/map/`.

A fill-in-the-blank sentence version was built first ("Je veux sortir voir
[quoi] [quand] [où]"), then replaced the same day: a bake-off of six
style directions was run as temporary routes and the Swiss poster won. The
losing variants were deleted; the mechanics they shared (state, editors,
URL contract) survived in one module.

## Decision

- `/` renders a two-column poster grid (white paper): a left page with the
  logo, a rule table and the live results; a right red field that acts as
  one giant button to the map.
- **The fiche is a rule table** — three rows (Quand / Quoi / Où), separated
  by hairlines under a single 2px top rule, zero radius. Each row is a
  button that swaps its content for an inline editor panel (same spot, same
  rhythm, ✕ or outside click to close, one panel at a time):
  - **Quand** — one row per `DateRange` value (`today` / `tomorrow` /
    `this_week`), labeled like the map's selector (time-aware "Ce soir" after
    4pm), plus an "Une date" row revealing a native date input (min = today,
    max = +1 year).
  - **Où** — "Votre position" (browser geolocation + Photon reverse
    geocoding), "France entière" (default) or one of twelve cities mirroring
    the backend catalog (`pkg/application/locations.go`, temporary until the
    locations table of ADR 0004).
  - **Quoi** — the four categories of ADR 0009, each with its kinds
    pre-checked and refinable; the selection lives in the shared
    `kindFilters` store, so the map's sidebar chips and the landing stay in
    sync.
- **Résultats** — the live search results for the current quand+où+quoi
  triple, listed under the fiche as rows (day, kind, name) linking to
  `/map/`. The same `/api/pins` request that counts events also lists them
  (`loadEvents`, one request per change, same window/bounds/kinds contract
  as ADR 0003).
- **The red field is the CTA** — an `<a>` to `/map/` reusing the ADR 0005
  URL contract (`lat`, `lng`, `z=12`, `range` omitted when today, a specific
  day carried by `date=YYYY-MM-DD`). It shows a faded duotone ghost of the
  map: MapLibre mounts, fits the target bounds, snapshots its canvas to an
  image and unmounts (no live map on the landing, no maplibre CSS in the
  bundle); event positions are drawn as white dots. A white band "Voir la
  carte" sits at the bottom; hover inverts the field.
- Style rules, Swiss / international typographic style, chosen against the
  documented AI-slop patterns: white background, near-black ink (#111), one
  spot color only (red #E30613), 2px rules with 1px hairlines, zero radius,
  zero shadows, no gradients, no glass, no entrance animations, no
  decorative icons, 8px spacing scale, system font, objective copy, real
  French text and real numbers only.
- All shared state (quand/où/quoi selection, city bounds, count and results
  fetching) lives in `landing/guichet-state.svelte.ts`, used only by
  `landing/Landing.svelte`.

## Alternatives considered

- Keeping the sentence-based guichet: replaced — the poster shows data (real
  events, real count, a map ghost) where the guichet showed only controls.
- A map-first landing (real map as hero): rejected for now — map
  initialization cost on every cold start of the PWA and geolocation
  permission handling on the first screen.

## Consequences

- water.css (loaded globally) draws focus as a blue `box-shadow` and
  `water_extras.scss` scales every button on `:active`; the landing
  neutralizes both on its controls (`transform: none; box-shadow: none`)
  and keeps its own focus rings.
- The landing makes small anonymous `/api/pins` requests on every quand/où/
  quoi change (debounced by user interaction only); acceptable at current
  traffic, revisit if it shows up in server load.
- The city shortlist is a second hard-coded copy of the backend catalog; both
  should be replaced together when the locations table lands (ADR 0004).
- `date` joins the ADR 0005 URL contract; Back/Forward navigation restores a
  specific-day view like any other view state.
