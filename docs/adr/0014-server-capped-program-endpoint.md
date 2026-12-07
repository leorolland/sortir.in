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

- One endpoint serves the whole program per filter change:
  `GET /api/program?north&south&east&west&min_time&max_time&kinds`. It returns
  `{total, rows, hidden}` in a single response.
- The server caps rows at ten per (kind, Paris day) — same rule the client
  used — and reports the masked counts in `hidden: [{kind, day, count}]`,
  sorted by day then kind. Unclassified events (`unknown`) stay uncapped:
  there is no category name to put on a reveal button.
- Day buckets are **Paris calendar days** of `begin` (the site's audience), not
  the 3am-cut windows of ADR 0001: the group header is a calendar day.
- The list filter semantics differ from `/api/pins` (ADR 0001 overlap): the
  program selects events whose `begin` falls inside the window, matching the
  landing list's existing behavior.
- The reveal buttons query the events collection directly — the frozen list
  filter narrowed to the kind and to the Paris day bounds — and the client
  merges (dedupes) the fetched rows into the list.
- No pagination: the capped response is small (2 100 rows ≈ 1 MB raw, gzip on
  the wire) and one request per filter change replaces the count probe and
  the paged fill.

## Consequences

- A quinzaine + France program is one request (~80 ms server-side) instead of
  a 57-request fill; the count, the rows and the masked counts can never
  disagree.
- Reveal is per (kind, day) — the granularity the button displays — instead of
  unmasking a kind for the whole session.
- `parisDayBounds` (landing-state) recomputes Paris midnight UTC instants via
  `Intl`; the Go side uses `time.LoadLocation("Europe/Paris")` with
  `time/tzdata` imported so the binary carries the zone database.
- Tests: pkg/application/program_test.go (cap, per-day independence, Paris
  bucketing, hidden ordering), test/integration/program_test.go (endpoint
  contract, kinds filter).
