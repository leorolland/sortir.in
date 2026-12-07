# ADR 0014 — Server-capped program endpoint

- **Status:** Accepted
- **Date:** 2026-12-07

## Context

The landing list caps volume categories at ten rows per (kind, day) so a few
flooded kinds do not push everything else below the fold. With that cap
applied client-side, the list had to fetch every event of the window and page
through them while scrolling: a quinzaine + whole-France query pulled ~2 850
events over 57 requests (~435 kB) to display ~200 rows — over 90% of the
transfer was masked by the cap, and the pagination chain stuttered the fill.

## Decision

- One endpoint serves the program per filter change:
  `GET /api/program?north&south&east&west&min_time&max_time&kinds&after_day`.
  It returns `{total, rows, hidden, next_day}` — paginated by Paris day.
- The server caps rows at ten per (kind, Paris day) — same rule the client
  used — and reports the masked counts in `hidden: [{kind, day, count}]`,
  sorted by day then kind. Unclassified events (`unknown`, or any unlabeled
  slug) cap at thirty per day: their reveal button carries a count only, no
  category name.
- Day buckets are **Paris calendar days** of `begin` (the site's audience), not
  the 3am-cut windows of ADR 0001: the group header is a calendar day.
- The list filter semantics differ from `/api/pins` (ADR 0001 overlap): the
  program selects events whose `begin` falls inside the window, matching the
  landing list's existing behavior.
- **Chunks are day-aligned.** The service walks the window's Paris days
  (earliest first) until the chunk carries 120 listed rows, then hands back
  the first day it did not return as `next_day`; the client resumes with
  `after_day`. Sparse windows (a town, a single evening) fit one chunk and
  never paginate; a whole-France window fetches as the reader scrolls.
  Whole days keep the caps and masked counts exact — each chunk re-derives
  them from the days it returns.
- The chunk query loads at most 4000 rows (`ProgramChunkQueryLimit`), so one
  request's memory stays flat however big the window is. When the limit cuts
  a day short, that day is left to the next chunk — and if it is the only
  day loaded, it is returned partially so the pagination always moves
  (its mask count may undercount in that pathological case).
- `total` is authoritative only on the first chunk; it costs a COUNT query
  there when the walk stops early, and is free (the loaded set's length)
  when one chunk covers the whole window. Later chunks never recount.
- The reveal buttons query the events collection directly — the frozen list
  filter narrowed to the kind and to the Paris day bounds — and the client
  merges (dedupes) the fetched rows into the list.

## Consequences

- A quinzaine + France program opens on ~128 rows in one small request and
  appends a day-sized chunk per scroll step, instead of a 57-request fill or
  a 1 MB single response; the count, the listed rows and the masked counts
  can never disagree.
- Reveal is per (kind, day) — the granularity the button displays — instead of
  unmasking a kind for the whole session. Unlabeled kinds reveal with a
  generic "autres événements" button.
- `parisDayBounds` (landing-state) recomputes Paris midnight UTC instants via
  `Intl`; the Go side uses `time.LoadLocation("Europe/Paris")` with
  `time/tzdata` imported so the binary carries the zone database.
- Tests: pkg/application/program_test.go (cap, per-day independence, Paris
  bucketing, chunk target and resume cursor, truncated fat day, hidden
  ordering), test/integration/program_test.go (endpoint contract, kinds
  filter, two-chunk partition).
