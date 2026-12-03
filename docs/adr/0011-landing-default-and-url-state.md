# ADR 0011 — Landing default selection and shareable URL state

- **Status:** Accepted
- **Date:** 2026-12-03

## Context

The landing always opened on "n'importe quoi / ce soir / en France". The
product default should highlight the site's focus (the Arts/Événementiel
category), and any choice made through the fiche was lost on refresh: no way
to share or bookmark a pre-filtered landing.

The root path also redirects URLs carrying `lat`, `lng`, `z`, `range` or
`pin` to `/map` (ADR 0005 legacy links), so the landing cannot reuse those
parameter names.

## Decision

- Default selection, no parameters and nothing stored: the whole
  **Arts/Événementiel** category, **Aujourd'hui**, **France**. The shared
  `kindFilters` store seeds this default when nothing is persisted (the map
  inherits it — pin visibility follows the site default).
- The fiche state anchors into the URL with `replaceState` on every change
  (no history spam), under three parameters mirroring the fields:
  - `quoi` — a category id (`arts` is the default and stays omitted), a
    comma-separated list of kind ids, or `tout` for an explicit empty filter.
  - `quand` — `demain`, `semaine`, or a `YYYY-MM-DD` day; omitted for the
    default relative window (Aujourd'hui).
  - `ou` — a city name (lowercase), or `lat,lng` for the "around" view;
    omitted for France.
- Reads happen once at guichet-state creation, client-side. Unknown values
  are ignored (fall back to the default), never guessed.
- The names are disjoint from ADR 0005's map params by construction;
  `+page.ts` keeps redirecting legacy map links untouched.

## Consequences

- Refresh and share keep the exact view; every fiche state has a canonical
  URL, and the default state has a clean one (no parameters).
- "Tout afficher" is session-local (the store keeps no persisted empty
  state): a later parameterless visit returns to the arts default. A shared
  `quoi=tout` link survives refresh.
- Kind picks made on the landing carry over to the map through the shared
  store, unchanged from the previous behavior.
- Every landing visit re-anchors the shared store to the URL's `quoi` or the
  site default: a kind pick left by a previous map session never resurfaces
  on the landing, at the cost of overwriting it. The landing is the source
  of truth for the filter state.
