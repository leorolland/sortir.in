# ADR 0012 — Server-rendered public event pages and sitemap

- **Status:** Accepted
- **Date:** 2026-12-03

## Context

Events only exist inside the client-rendered map app: no per-event URL, so
Google Events cannot surface them. The pages must come from the same binary
that serves the map and the API; no second server, no JS.

The expired-events cron deleted each event the minute it ended, while a
public URL must outlive its event for search engines to notice it. The
sitemap protocol caps one file at 50k URLs / 50 MB; the events table holds
~47k rows.

## Decision

- **`GET /e/{id}`** renders an embedded `html/template`
  (pkg/infrastructure/server/templates): zero JS, paper/swiss styling
  inline. Unknown or purged id returns **410 Gone** with a standalone
  noindex page linking home; a 301 to `/` would read as a soft 404 to
  Google, while a 410 deindexes faster.
- **Every page carries JSON-LD `Event`**: name, `startDate`/`endDate` in
  Europe/Paris, `location` (name, address, geo) and `offers` (price) when
  present, `image` when present. `json.Marshal` escapes `<`, `>` and `&`,
  so user-supplied names cannot break out of the `<script>` tag.
- **Expired events render a "Cet événement est terminé" banner and
  `noindex`** and stay reachable until the cron purges them at **90 days**
  after `end` (`requests.EventRetention`); the date filters already exclude
  them from pins and windows (ADR 0001/0003).
- **`GET /sitemap.xml` is a Go route** (it takes precedence over the static
  FS catch-all) listing `/` plus every `/e/<id>` whose `end` is still in
  the future, `lastmod` = the event's end. Expired pages are noindex and
  stay out of the sitemap: each URL's lifecycle is 200 indexable, then
  200 noindex, then 410. robots.txt points to it.
- **Dates render in Europe/Paris** with `time/tzdata` embedded, so the
  binary never depends on the OS tz database.

## Consequences

- Live and expired events have stable crawlable URLs; opaque 15-char ids
  make renames irrelevant.
- Expired rows linger up to 90 extra days, invisible to the map.
- The sitemap lists only the active set, far below the 50k ceiling; ADR
  0013 landed the chunked sitemapindex it scales into.
- The page is presentation-only (kind label, name, dates, place, address,
  price, two map deep links and a link back to the source event): the pin
  link opens the map focused on the event, the nearby link opens it on the
  event's city for the week with every kind visible. The handler reads
  `EventRepository` directly; no new application service.
