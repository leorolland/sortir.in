# ADR 0013 — Per-city hub pages and chunked sitemapindex

- **Status:** Accepted
- **Date:** 2026-12-03

## Context

ADR 0012's event pages link nowhere but the map: crawlers have no path
between them, and the sitemap urlset already holds ~47k URLs, close to the
50k ceiling. The `loc` JSON column already groups events by city next to
their coordinates, but nothing exposes that grouping.

## Decision

- **`GET /villes/`** lists every city with active events (name, slug,
  active count). **`GET /villes/{slug}/`** lists up to 20 active events,
  earliest `begin` first, each linking its `/e/<id>` page. The
  `end` >= now comparison binds a `types.DefaultDateLayout` string (ADR
  0002). The head carries `<title>Événements à <City> — sortir.in</title>`, a French meta
  description, the canonical URL and a JSON-LD **`ItemList`** of the
  page's events.
- **Slugs fold French names deterministically** (lowercase, accents to
  their ASCII base, non-alphanumeric runs to `-`); a helper in the
  requests package, no dependency. Unknown slugs **301 to `/villes/`**:
  city slugs are recurring resources, unlike one-shot event ids which 410
  (ADR 0012). `/villes` and `/villes/<slug>` without a trailing slash 301
  to the slash forms.
- **Cities come from `json_extract(loc, '$.city')`** with a `COUNT(*)` of
  active events; cityless events keep their `/e/` page but never appear on
  hubs. Distinct names folding to the same slug ("Saint-Denis" vs "Saint
  Denis") resolve to the most active variant.
- **`/sitemap.xml` becomes a sitemapindex** pointing to
  `/sitemaps/pages.xml` and `/sitemaps/events-N.xml` chunks of at most
  40 000 `/e/` URLs, so the 50k ceiling stays out of reach. pages.xml
  lists `/`, `/villes/` and every hub; unknown files 404. robots.txt is
  unchanged.
- **Meshing**: an event page's footer links its city page when it carries
  a city; a hub links back to `/villes/` and to `/map/?pin=<lat>,<lon>`
  centered on its first event. The landing links `/villes/` from its
  pages menu, folded out of the map CTA (amended 06.12.2026: the landing
  footer is gone); the SvelteKit app stays untouched otherwise.

## Consequences

- City queries run `json_extract` unindexed in WHERE/GROUP BY: a few tens
  of milliseconds on ~47k rows; add an index if profiles ever show it.
- `/api/pins` payloads gain an optional `"city"` key inside `loc`; the map
  ignores it.
- Hub content follows the active set, so it flaps with the event
  lifecycle; the `/e/` URLs stay stable (ADR 0012).
- The new templates duplicate `event.html`'s chrome; extract a shared
  layout when a fourth page lands.
