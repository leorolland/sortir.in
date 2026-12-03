import { base } from "$app/paths";
import { client } from "$lib/pocketbase";
import type { EventsResponse } from "$lib/pocketbase/generated-types";
import { kindFilters, DEFAULT_KINDS } from "$lib/stores/filters";
import { CATEGORIES } from "$lib/utils/categories";
import {
  DateRange,
  formatDateForFilter,
  getDateWindow,
  getDateWindowForDay,
  parseDayString,
  toDayString,
} from "$lib/utils/dateUtils";
import { reverseGeocode, placeDisplayPhrase } from "$lib/utils/geocode";
import { KIND_LABELS } from "$lib/utils/kinds";
import {
  CITIES,
  CITY_ZOOM,
  FilterState,
  boundsFor,
} from "../filters/filter-state.svelte";

// Landing-specific filter state: the shared quoi/quand/où logic lives in
// FilterState; this adds what only the landing needs — the result count,
// the CTA, the /map link and ownership of the `quoi`/`quand`/`ou` URL
// contract (ADR 0011).

export class LandingState extends FilterState {
  count = $state<number | null>(null);
  countFailed = $state(false);
  durationMs = $state<number | null>(null);

  constructor() {
    super();
    if (typeof window !== "undefined") {
      const params = new URLSearchParams(window.location.search);
      // The landing owns the filter state: every visit re-anchors the shared
      // store to the URL's `quoi` or the site default — a stale pick left by
      // the map must not resurface here (ADR 0011)
      const quoi = this.parseWhat(params.get("quoi"));
      kindFilters.set(quoi ?? [...DEFAULT_KINDS]);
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
        : `Voir ${this.count} événement${this.count > 1 ? "s" : ""}`,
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
    return `${base}/map/${query ? `?${query}` : ""}`;
  });

  private dateWindow() {
    return this.dayMode && this.pickedDay
      ? getDateWindowForDay(this.pickedDay)
      : getDateWindow(this.range);
  }

  // Same filter contract as loadCount (ADR 0003): the event list under the
  // sheet and the count in the red field are one single search. Paginated —
  // the landing appends pages as the list scrolls.
  async loadEventsPage(
    page: number,
    perPage: number,
  ): Promise<{ items: EventsResponse[]; hasMore: boolean }> {
    try {
      const result = await client
        .collection("events")
        .getList<EventsResponse>(page, perPage, {
          filter: this.listFilter(),
          sort: "begin",
          skipTotal: true,
          requestKey: null,
        });
      return { items: result.items, hasMore: result.items.length === perPage };
    } catch {
      return { items: [], hasMore: false };
    }
  }

  // One pins request per quand+où+quoi change, summed over the aggregates
  // (same contract as the production landing, ADR 0003)
  // The list (and its count) only shows events that have not started yet:
  // ongoing ones stay visible on the map but would read as stale past-dated
  // rows here. Same window+bounds+kinds contract as before (ADR 0003).
  private listFilter() {
    const { min, max } = this.dateWindow();
    const bounds = boundsFor(this.where);
    const kinds = this.kinds;
    const kindFilter =
      kinds.length > 0 ? `&&(${kinds.map((kind) => `kind='${kind}'`).join("||")})` : "";
    return `(begin>='${formatDateForFilter(min)}'&&begin<='${formatDateForFilter(max)}'&&loc.lat>${bounds.south}&&loc.lat<${bounds.north}&&loc.lon<${bounds.east}&&loc.lon>${bounds.west}${kindFilter})`;
  }

  async loadCount(signal: AbortSignal) {
    const debut = performance.now();
    try {
      const result = await client
        .collection("events")
        .getList<EventsResponse>(1, 1, {
          filter: this.listFilter(),
          skipTotal: false,
          requestKey: null,
        });
      if (signal.aborted) return;
      this.count = result.totalItems;
      this.durationMs = Math.round(performance.now() - debut);
    } catch {
      if (signal.aborted) return;
      this.countFailed = true;
    }
  }

  // URL contract (ADR 0011): serialization lives on FilterState (the map's
  // home link bakes the same params); the landing additionally parses them
  // below, re-anchoring its state on every visit.
  private parseWhat(param: string | null): string[] | null {
    if (param === null) return null;
    if (param === "tout" || param === "") return [];
    const category = CATEGORIES.find((candidate) => candidate.id === param);
    if (category) return [...category.kinds];
    const kinds = param.split(",").filter((kind) => kind in KIND_LABELS);
    return kinds.length > 0 ? kinds : null;
  }

  private parseWhen(param: string | null) {
    if (param === null) return;
    const parsed = parseDayString(param);
    if (parsed) {
      this.dayMode = true;
      this.pickedDay = parsed;
      return;
    }
    const range = (Object.entries(FilterState.RANGE_PARAMS) as [DateRange, string][]).find(
      ([, value]) => value === param,
    )?.[0];
    if (range) {
      this.dayMode = false;
      this.range = range;
    }
  }

  private parseWhere(param: string | null) {
    if (param === null || param === "france") return;
    const city = CITIES.find((candidate) => candidate.name.toLowerCase() === param);
    if (city) {
      this.where = { type: "city", ...city };
      return;
    }
    const [lat, lon] = param.split(",").map(Number);
    if (Number.isFinite(lat) && Number.isFinite(lon)) {
      this.where = { type: "around", lat, lon, label: null };
      this.fillAroundLabel(lat, lon);
    }
  }

  // A coordinate hand-off from the map carries no label: geocode it in the
  // background so the où value reads as a place. Guarded against racing a
  // newer pick.
  private async fillAroundLabel(lat: number, lon: number) {
    const place = await reverseGeocode(lat, lon);
    if (this.where.type !== "around" || this.where.lat !== lat || this.where.lon !== lon) return;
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
        history.replaceState(null, "", `${window.location.pathname}${query ? `?${query}` : ""}`);
      });
    });
  }
}

export function createLandingState(): LandingState {
  return new LandingState();
}
