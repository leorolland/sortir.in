import { base } from "$app/paths";
import { client } from "$lib/pocketbase";
import type { EventsResponse } from "$lib/pocketbase/generated-types";
import { kindFilters, DEFAULT_KINDS } from "$lib/stores/filters";
import { CATEGORIES, type Category } from "$lib/utils/categories";
import {
  DateRange,
  formatDateForFilter,
  getDateWindow,
  getDateWindowForDay,
  getTodayRangeLabel,
  parseDayString,
  toDayString,
} from "$lib/utils/dateUtils";
import { reverseGeocode, placeDisplayPhrase } from "$lib/utils/geocode";
import { KIND_LABELS, kindPhrase } from "$lib/utils/kinds";

// Shared landing state for the landing style explorations (/v1…/v5): the
// fill-in-the-blank UX stays identical, only the presentation changes.

export type Editor = "quoi" | "quand" | "ou";

export type Where =
  | { type: "france" }
  | { type: "around"; lat: number; lon: number; label: string | null }
  | { type: "city"; name: string; lat: number; lon: number; radius: number };

export const CITIES: { name: string; lat: number; lon: number; radius: number }[] = [
  { name: "Paris", lat: 48.8566, lon: 2.3522, radius: 10 },
  { name: "Marseille", lat: 43.2965, lon: 5.3698, radius: 8 },
  { name: "Lyon", lat: 45.764, lon: 4.8357, radius: 8 },
  { name: "Toulouse", lat: 43.6047, lon: 1.4442, radius: 7 },
  { name: "Nice", lat: 43.7102, lon: 7.262, radius: 6 },
  { name: "Nantes", lat: 47.2184, lon: -1.5536, radius: 6 },
  { name: "Montpellier", lat: 43.6108, lon: 3.8767, radius: 6 },
  { name: "Strasbourg", lat: 48.5734, lon: 7.7521, radius: 6 },
  { name: "Bordeaux", lat: 44.8378, lon: -0.5792, radius: 6 },
  { name: "Lille", lat: 50.6292, lon: 3.0573, radius: 6 },
  { name: "Rennes", lat: 48.1173, lon: -1.6778, radius: 5 },
  { name: "Grenoble", lat: 45.1885, lon: 5.7245, radius: 5 },
];

export const FRANCE_BOUNDS = { north: 51.5, south: 41.0, west: -5.5, east: 9.8 };
export const AROUND_RADIUS_KM = 10;
export const CITY_ZOOM = 12;

export function boundsAround(lat: number, lon: number, radiusKm: number) {
  const latSpan = radiusKm / 111.32;
  const lonSpan = radiusKm / (111.32 * Math.cos((lat * Math.PI) / 180));
  return {
    north: lat + latSpan,
    south: lat - latSpan,
    east: lon + lonSpan,
    west: lon - lonSpan,
  };
}

export function boundsFor(location: Where) {
  if (location.type === "france") return FRANCE_BOUNDS;
  if (location.type === "around")
    return boundsAround(location.lat, location.lon, AROUND_RADIUS_KM);
  return boundsAround(location.lat, location.lon, location.radius);
}

export function decapitalize(phrase: string): string {
  return phrase.charAt(0).toLowerCase() + phrase.slice(1);
}

export function categoryForKinds(kinds: string[]): Category | null {
  if (kinds.length === 0) return null;
  return CATEGORIES.find((category) => kinds.every((kind) => category.kinds.includes(kind))) ?? null;
}

export class LandingState {
  range = $state<DateRange>(DateRange.TODAY);
  dayMode = $state(false);
  pickedDay = $state<Date | null>(null);
  where = $state<Where>({ type: "france" });
  locating = $state(false);
  locateError = $state<string | null>(null);
  count = $state<number | null>(null);
  countFailed = $state(false);
  durationMs = $state<number | null>(null);
  openEditor = $state<Editor | null>(null);
  pickedCategoryId = $state<string | null>(null);

  // Mirror of the shared kindFilters store: $store auto-subscriptions don't
  // compile inside .svelte.ts class bodies, so subscribe explicitly
  private kinds = $state<string[]>([]);

  constructor() {
    kindFilters.subscribe((value) => (this.kinds = value));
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

  readonly todayString = toDayString(new Date());
  readonly maxDayString = toDayString(new Date(Date.now() + 365 * 24 * 60 * 60 * 1000));
  readonly rangeOptions = [
    { id: DateRange.TODAY, label: getTodayRangeLabel() },
    { id: DateRange.TOMORROW, label: "Demain" },
    { id: DateRange.THIS_WEEK, label: "Cette semaine" },
  ];

  private dayPhraseFormatter = new Intl.DateTimeFormat("fr-FR", {
    weekday: "long",
    day: "numeric",
    month: "long",
  });

  pickedCategory = $derived(
    this.pickedCategoryId
      ? (CATEGORIES.find((category) => category.id === this.pickedCategoryId) ?? null)
      : null,
  );

  selectedCategoryId = $derived(categoryForKinds(this.kinds)?.id ?? null);

  whatPhrase = $derived.by(() => {
    const kinds = this.kinds;
    if (kinds.length === 0) return "n'importe quoi";
    const category = categoryForKinds(kinds);
    if (category && category.kinds.length === kinds.length) return category.name;
    const phrases = kinds.map((kind) => kindPhrase(kind));
    if (phrases.length === 1) return phrases[0];
    if (phrases.length === 2) return `${phrases[0]} ou ${phrases[1]}`;
    return `${phrases[0]}, ${phrases[1]}…`;
  });

  whenPhrase = $derived.by(() => {
    if (this.dayMode && this.pickedDay) {
      return `le ${decapitalize(this.dayPhraseFormatter.format(this.pickedDay))}`;
    }
    const label =
      this.rangeOptions.find((option) => option.id === this.range)?.label ?? "aujourd'hui";
    return decapitalize(label);
  });

  wherePhrase = $derived(
    this.where.type === "france"
      ? "en France"
      : this.where.type === "around"
        ? this.where.label
          ? decapitalize(this.where.label)
          : "près de chez moi"
        : `à ${this.where.name}`,
  );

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

  isCategoryActive(category: Category): boolean {
    return this.selectedCategoryId === category.id;
  }

  private dateWindow() {
    return this.dayMode && this.pickedDay ? getDateWindowForDay(this.pickedDay) : getDateWindow(this.range);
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

  toggleEditor(editor: Editor) {
    this.pickedCategoryId = null;
    this.openEditor = this.openEditor === editor ? null : editor;
  }

  // Back to the ADR 0011 defaults (arts category, today, France); the URL
  // sync effect drops the query params once no pick remains
  resetFilters() {
    kindFilters.set([...DEFAULT_KINDS]);
    this.range = DateRange.TODAY;
    this.dayMode = false;
    this.pickedDay = null;
    this.where = { type: "france" };
  }

  pickCategory(category: Category) {
    this.pickedCategoryId = category.id;
  }

  pickWholeCategory(category: Category) {
    kindFilters.set(category.kinds);
    this.openEditor = null;
  }

  pickKind(kind: string) {
    kindFilters.set([kind]);
    this.openEditor = null;
  }

  pickEverything() {
    kindFilters.clear();
    this.openEditor = null;
  }

  pickCity(city: { name: string; lat: number; lon: number; radius: number }) {
    this.where = { type: "city", ...city };
    this.openEditor = null;
  }

  pickFrance() {
    this.where = { type: "france" };
    this.openEditor = null;
  }

  locate() {
    if (this.locating) return;
    if (!("geolocation" in navigator)) {
      this.locateError = "La géolocalisation n'est pas disponible sur cet appareil.";
      return;
    }

    this.locating = true;
    this.locateError = null;
    navigator.geolocation.getCurrentPosition(
      async (position) => {
        const lat = position.coords.latitude;
        const lon = position.coords.longitude;
        const place = await reverseGeocode(lat, lon);
        const phrase = placeDisplayPhrase(place, CITY_ZOOM);
        const label = phrase ? phrase.charAt(0).toUpperCase() + phrase.slice(1) : null;
        this.where = { type: "around", lat, lon, label };
        this.locating = false;
        this.openEditor = null;
      },
      () => {
        this.locating = false;
        this.locateError = "Localisation impossible — choisissez une ville dans la liste.";
      },
      { enableHighAccuracy: true, timeout: 10000, maximumAge: 300000 },
    );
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

  // URL contract (ADR 0011): the three sheet entries anchor as `quoi`,
  // `quand`, `ou` — names mirroring the fields, and disjoint from the map
  // params that +page.ts redirects to /map. A missing param always means
  // "the default" (arts category, today, France), never an explicit pick:
  // "tout" is its own value.
  private static RANGE_PARAMS: Partial<Record<DateRange, string>> = {
    [DateRange.TOMORROW]: "demain",
    [DateRange.THIS_WEEK]: "semaine",
  };

  private serializeWhat(kinds: string[]): string | null {
    if (kinds.length === 0) return "tout";
    const category = categoryForKinds(kinds);
    if (category && category.kinds.length === kinds.length)
      return category.id === CATEGORIES[0].id ? null : category.id;
    return kinds.join(",");
  }

  private parseWhat(param: string | null): string[] | null {
    if (param === null) return null;
    if (param === "tout" || param === "") return [];
    const category = CATEGORIES.find((candidate) => candidate.id === param);
    if (category) return [...category.kinds];
    const kinds = param.split(",").filter((kind) => kind in KIND_LABELS);
    return kinds.length > 0 ? kinds : null;
  }

  private serializeWhen(): string | null {
    if (this.dayMode) return this.pickedDay ? toDayString(this.pickedDay) : null;
    return LandingState.RANGE_PARAMS[this.range] ?? null;
  }

  private parseWhen(param: string | null) {
    if (param === null) return;
    const parsed = parseDayString(param);
    if (parsed) {
      this.dayMode = true;
      this.pickedDay = parsed;
      return;
    }
    const range = (Object.entries(LandingState.RANGE_PARAMS) as [DateRange, string][]).find(
      ([, value]) => value === param,
    )?.[0];
    if (range) {
      this.dayMode = false;
      this.range = range;
    }
  }

  private serializeWhere(): string | null {
    if (this.where.type === "city") return this.where.name.toLowerCase();
    if (this.where.type === "around")
      return `${this.where.lat.toFixed(6)},${this.where.lon.toFixed(6)}`;
    return null;
  }

  private parseWhere(param: string | null) {
    if (param === null || param === "france") return;
    const city = CITIES.find((candidate) => candidate.name.toLowerCase() === param);
    if (city) {
      this.where = { type: "city", ...city };
      return;
    }
    const [lat, lon] = param.split(",").map(Number);
    if (Number.isFinite(lat) && Number.isFinite(lon))
      this.where = { type: "around", lat, lon, label: null };
  }

  private syncUrl() {
    $effect.root(() => {
      $effect(() => {
        const params = new URLSearchParams();
        const quoi = this.serializeWhat(this.kinds);
        if (quoi !== null) params.set("quoi", quoi);
        const quand = this.serializeWhen();
        if (quand !== null) params.set("quand", quand);
        const ou = this.serializeWhere();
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
