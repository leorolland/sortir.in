import { client } from "#lib/pocketbase";
import type { EventsResponse } from "#lib/pocketbase/generated-types";
import { kindFilters } from "#lib/stores/filters";
import { CATEGORIES } from "#lib/utils/categories";
import {
  DateRange,
  formatDateForFilter,
  getDateWindow,
  getDateWindowForDay,
  parseDayString,
  toDayString,
} from "#lib/utils/dateUtils";
import { reverseGeocode, placeDisplayPhrase } from "#lib/utils/geocode";
import { parseKindsParam } from "#lib/utils/kinds";
import {
  CITY_ZOOM,
  FilterState,
  boundsFor,
} from "../filters/filter-state.svelte";

// Landing-specific filter state: the shared quoi/quand/où logic lives in
// FilterState; this adds what only the landing needs — the result count,
// the CTA, the /map link and ownership of the `quoi`/`quand`/`ou` URL
// contract (ADR 0011).

// Mirror of the /api/program response (pkg/application/program.go). Dates
// are RFC3339 strings; the rows arrive pre-capped per (kind, day) and
// sorted by begin.
export type ProgramRow = {
  id: string;
  name: string;
  kind: string;
  begin: string;
  end: string;
  loc: { lat: number; lon: number; city: string };
  place: string;
  address: string;
  price: number;
  price_currency: string;
  source: string;
  img: string;
};

export type Program = {
  total: number;
  rows: ProgramRow[];
  hidden: { kind: string; day: string; count: number }[];
  // the Paris day the next chunk resumes from, "" once the window is
  // walked through
  next_day: string;
};

// UTC instants delimiting one Paris calendar day: the server buckets rows
// by Paris date, so a reveal query must use the same bounds. Noon-UTC
// guesses the offset safely away from the 02:00/03:00 transitions.
function parisDayBounds(day: string): { start: Date; end: Date } {
  const parisOffset = (guess: Date) => {
    const parts = new Intl.DateTimeFormat("en-US", {
      timeZone: "Europe/Paris",
      hour12: false,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    })
      .formatToParts(guess)
      .reduce<Record<string, string>>((acc, part) => {
        if (part.type !== "literal") acc[part.type] = part.value;
        return acc;
      }, {});
    const asUTC = Date.UTC(
      Number(parts.year),
      Number(parts.month) - 1,
      Number(parts.day),
      Number(parts.hour) % 24,
      Number(parts.minute),
      Number(parts.second)
    );
    return asUTC - guess.getTime();
  };
  const next = new Date(new Date(`${day}T00:00:00Z`).getTime() + 86_400_000);
  const nextDay = next.toISOString().slice(0, 10);
  const startGuess = new Date(`${day}T00:00:00Z`);
  const endGuess = new Date(`${nextDay}T00:00:00Z`);
  return {
    start: new Date(startGuess.getTime() - parisOffset(startGuess)),
    end: new Date(endGuess.getTime() - parisOffset(endGuess)),
  };
}

export class LandingState extends FilterState {
  count = $state<number | null>(null);
  countFailed = $state(false);
  durationMs = $state<number | null>(null);
  program = $state<Program | null>(null);

  constructor() {
    super();
    if (typeof window !== "undefined") {
      const params = new URLSearchParams(window.location.search);
      // The landing owns the filter state: every visit re-anchors the shared
      // store to the URL's `quoi` or the site default — a stale pick left by
      // the map must not resurface here (ADR 0011)
      const quoi = this.parseWhat(params.get("quoi"));
      kindFilters.set(quoi ?? []);
      this.parseWhen(params.get("quand"));
      this.parseWhere(params.get("ou"));
      this.syncUrl();
    }
  }

  ctaLabel = $derived(
    this.countFailed || this.count === 0
      ? "Voir la carte"
      : this.count === null
        ? "Voir les événements"
        : `Voir ${this.count} événement${this.count > 1 ? "s" : ""}`
  );

  mapUrl = $derived.by(() => {
    const params = new URLSearchParams();
    if (this.where.type !== "france") {
      params.set("lat", this.where.lat.toFixed(6));
      params.set("lng", this.where.lon.toFixed(6));
      params.set("z", String(CITY_ZOOM));
    }
    if (this.dayMode && this.pickedDay) {
      params.set("date", toDayString(this.pickedDay));
    } else if (this.range !== DateRange.TODAY) {
      params.set("range", this.range);
    }
    const query = params.toString();
    return `/map/${query ? `?${query}` : ""}`;
  });

  private dateWindow() {
    return this.dayMode && this.pickedDay
      ? getDateWindowForDay(this.pickedDay)
      : getDateWindow(this.range);
  }

  // One /api/program call per filter change replaces the old count probe +
  // paged fill: the first chunk carries the headline total, the rows
  // already capped per (category, day) and the masked counts behind the
  // reveal buttons; later chunks (after_day) append to it (ADR 0014). The
  // begin-range semantics stay the list's (begin within the window), not
  // the pins' interval overlap.
  async loadProgram(afterDay: string | null, signal: AbortSignal) {
    const firstChunk = afterDay === null;
    if (!firstChunk && (this.program === null || this.program.next_day === ""))
      return;
    const debut = performance.now();
    try {
      const { min, max } = this.dateWindow();
      const b = boundsFor(this.where);
      const params = new URLSearchParams();
      params.set("north", String(b.north));
      params.set("south", String(b.south));
      params.set("east", String(b.east));
      params.set("west", String(b.west));
      params.set("min_time", min.toISOString());
      params.set("max_time", max.toISOString());
      if (this.kinds.length > 0) params.set("kinds", this.kinds.join(","));
      if (afterDay !== null) params.set("after_day", afterDay);
      const response = await fetch(`/api/program?${params}`, { signal });
      if (!response.ok) throw new Error(`program: ${response.status}`);
      const chunk = (await response.json()) as Program;
      if (signal.aborted) return;
      if (firstChunk) {
        this.program = chunk;
        this.count = chunk.total;
        this.durationMs = Math.round(performance.now() - debut);
      } else {
        const current = this.program;
        if (current === null) return; // the query moved on meanwhile
        this.program = {
          total: current.total,
          rows: [...current.rows, ...chunk.rows],
          hidden: [...current.hidden, ...chunk.hidden],
          next_day: chunk.next_day,
        };
      }
    } catch {
      if (signal.aborted) return;
      // a failed chunk keeps what is listed; the sentinel retries on the
      // next intersection
      if (firstChunk) this.countFailed = true;
    }
  }

  // A reveal button unmasks one (category, day) group: the server capped it
  // at ten rows, the rest lives behind the button's count. The query is the
  // frozen list filter narrowed to the kind and to the Paris day the server
  // bucketed by, so the fetched rows re-slice to exactly shown + masked.
  // Records carry PB's date layout and their generated type lacks the
  // loc city — both are ProgramRow-shaped at runtime, so they cast.
  async loadKindRows(kind: string, day: string): Promise<ProgramRow[]> {
    const { start, end } = parisDayBounds(day);
    const dayBounds = `&&begin>='${formatDateForFilter(start)}'&&begin<'${formatDateForFilter(end)}'`;
    const perPage = 500;
    const items: ProgramRow[] = [];
    for (let page = 1; page <= 10; page++) {
      const result = await client
        .collection("events")
        .getList<EventsResponse>(page, perPage, {
          filter: `${this.listFilter}&&kind='${kind}'${dayBounds}`,
          sort: "begin,id",
          skipTotal: true,
          requestKey: null,
        });
      items.push(...(result.items as unknown as ProgramRow[]));
      if (result.items.length < perPage) break;
    }
    return items;
  }

  // The list's record filter — same window+bounds+kinds contract as the
  // pins request (ADR 0003). Now only the reveal queries use it (/api/program
  // takes its bounds, window and kinds as plain params, ADR 0014). It
  // freezes per query state — $derived re-runs only when a filter input
  // moves, never per request — so a reveal fetch slices the exact set the
  // rendered buttons were counted on
  listFilter = $derived.by(() => {
    const { min, max } = this.dateWindow();
    const bounds = boundsFor(this.where);
    const kinds = this.kinds;
    const kindFilter =
      kinds.length > 0
        ? `&&(${kinds.map((kind) => `kind='${kind}'`).join("||")})`
        : "";
    return `(begin>='${formatDateForFilter(min)}'&&begin<='${formatDateForFilter(max)}'&&loc.lat>${bounds.south}&&loc.lat<${bounds.north}&&loc.lon<${bounds.east}&&loc.lon>${bounds.west}${kindFilter})`;
  });

  // URL contract (ADR 0011): serialization lives on FilterState (the map's
  // home link bakes the same params); the landing additionally parses them
  // below, re-anchoring its state on every visit.
  private parseWhat(param: string | null): string[] | null {
    return parseKindsParam(param, CATEGORIES);
  }

  private parseWhen(param: string | null) {
    if (param === null) return;
    const parsed = parseDayString(param);
    if (parsed) {
      this.dayMode = true;
      this.pickedDay = parsed;
      return;
    }
    const range = (
      Object.entries(FilterState.RANGE_PARAMS) as [DateRange, string][]
    ).find(([, value]) => value === param)?.[0];
    if (range) {
      this.dayMode = false;
      this.range = range;
    }
  }

  private parseWhere(param: string | null) {
    if (param === null || param === "france") return;
    const restored = this.whereFromParam(param);
    if (!restored) return;
    this.where = restored;
    if (restored.type === "around")
      this.fillAroundLabel(restored.lat, restored.lon);
  }

  // A coordinate hand-off from the map carries no label: geocode it in the
  // background so the où value reads as a place. Guarded against racing a
  // newer pick.
  private async fillAroundLabel(lat: number, lon: number) {
    const place = await reverseGeocode(lat, lon);
    if (
      this.where.type !== "around" ||
      this.where.lat !== lat ||
      this.where.lon !== lon
    )
      return;
    const phrase = placeDisplayPhrase(place, CITY_ZOOM);
    this.where = { type: "around", lat, lon, label: phrase ?? null };
  }

  private syncUrl() {
    $effect.root(() => {
      $effect(() => {
        const params = new URLSearchParams();
        const quoi = this.urlWhat();
        if (quoi !== null) params.set("quoi", quoi);
        const quand = this.urlWhen();
        if (quand !== null) params.set("quand", quand);
        const ou = this.urlWhere();
        if (ou !== null) params.set("ou", ou);
        const query = params.toString();
        history.replaceState(
          null,
          "",
          `${window.location.pathname}${query ? `?${query}` : ""}`
        );
      });
    });
  }
}

export function createLandingState(): LandingState {
  return new LandingState();
}
