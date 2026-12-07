# ADR 0015 — Program and maintenance indexes on events

- **Status:** Accepted
- **Date:** 2026-12-07

## Context

The program endpoint (ADR 0014) filters on a `begin` range plus the `loc` JSON
coordinates, orders by `begin`; the expired-events cron deletes on
`end < now` every minute; the sitemap and the cities page filter on
`end >= now`. An earlier migration (1763805732) removed the plain
`begin`/`end` indexes and kept only lat/lon expression indexes, so every one
of those queries scanned the whole table and the program query materialized a
temp b-tree over its entire result set to sort it.

SQLite's planner cannot make this choice well on its own: for any
`ORDER BY begin LIMIT` query it prefers a `begin` index even when the bounds
are a tight city box (where the lat/lon index reads a few hundred rows), and
`ANALYZE` statistics do not change that because it cannot estimate the
selectivity of `json_extract` ranges.

## Decision

- `idx_events_begin` and `idx_events_end` are back (migration
  1796680983), next to the unique `(name, begin, end)` index and the lat/lon
  expression indexes.
- The program repository picks the index explicitly by bounds span, a
  2-degree threshold: regional or national bounds (the France hexagon spans
  ~15°) read `INDEXED BY idx_events_begin` — begin-ordered, streaming through
  the day range; city or geolocated bounds (under 1°) keep
  `INDEXED BY idx_events_lat_lon_end` — a few hundred rows. dbx quotes a
  `From` string unless it carries backticks, which is how the hint passes
  through verbatim.
- No `ANALYZE` step: the explicit hints are deterministic and cannot go stale
  the way `sqlite_stat1` would.

## Consequences

- The France program chunk's raw query dropped from ~34 ms to ~15 ms locally
  (34k events, C sqlite3): no temp b-tree, the scan stops at the day range.
  In the server, the same queries run ~2-3x slower because PocketBase's
  driver is modernc.org/sqlite — SQLite translated to Go — so SQL time
  dominates the endpoint's latency, the whole-France quinzaine's headline
  COUNT (~20 ms C, ~30 ms served) being the largest single piece. The cron
  `DELETE` went from a full table scan to an index search — at 150k events
  that removes a per-minute scan of the whole table.
- Collector upserts maintain two more b-trees per write: negligible at their
  batch rates.
- The repository now encodes an index choice: changing the index names or the
  bounds-width threshold touches `pkg/infrastructure/repository/event.go`.
