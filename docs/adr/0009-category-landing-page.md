# ADR 0009 — Category landing page and multi-kind filters

- **Status:** Accepted
- **Date:** 2026-10-07

## Context

The map is the app's entry surface, but usage is target-driven: users arrive
knowing the kind of outing they want, not the precise place. The default view
shows every pin at once and buries the relevant ones. Kind filtering exists
only in the Suggestions pane, is single-select, and is hidden behind a
collapsed sidebar.

## Decision

- `/` becomes a category landing page (static SvelteKit route, no map): a
  single-column menu of four large category buttons — emoji in a white
  circle, very light gray button, dark gray text — with a staggered entrance
  animation, plus an underlined "Voir toutes les sorties" link that opens the
  unfiltered map. The PWA `start_url` (`/`) therefore opens the landing,
  which also removes the map-init cost from every cold start.
- The map moves from `/` to `/map/`. The URL query contract of ADR 0005 is
  unchanged; only the path differs. Shared map URLs carrying `lat`, `lng`,
  `z`, `range` or `pin` on `/` are client-redirected to `/map/` with the same
  query, so pre-existing links keep working.
- Category buttons activate several kind filters at once. The filter store
  changes from a single optional kind (`string | null`, localStorage
  `kind-filter`) to a set (`string[]`, localStorage `kind-filters`, empty
  array = no filter). The old key is ignored, not migrated. Sidebar chips
  become multi-select toggles, pin visibility matches any active kind, and
  the collapsed-pane clear pill shows the active count.
- Categories are a UI-only grouping over the existing kinds (no schema
  change). Mapping (covers all 16 kinds; `unknown` only appears unfiltered):

  | Category | Kinds |
  |---|---|
  | Arts | concert, theater, movie, festival, party, karaoke, exhibitions, circus |
  | Physique | sports, health-wellness, workshop |
  | Commerce | market, flea-market, food-drinks |
  | Développement | business, solidarity |

## Alternatives considered

- Floating category menu over the map at `/`: no URL change, but the menu
  competes with the map UI (sidebar, bottom sheet, popup), pays map
  initialization on every launch, and cannot deliver the calm full-screen
  landing design.
- Migrating the old single-kind localStorage value into the new format:
  rejected — a stale single filter carried into a fresh session has low
  value and the migration code outlives its usefulness.

## Consequences

- Direct visits to `/` no longer show the map; one click is needed to reach
  it (or none, via the legacy redirect).
- Map URLs produced by the app are now `/map/...`; legacy `/...` links
  redirect client-side, costing one extra navigation when entered.
- The filter set can in principle mix kinds across categories; the mapping
  above is disjoint, so a category selection is always a union of whole
  categories.
