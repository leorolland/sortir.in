import { kindFilters } from "#lib/stores/filters";
import { CATEGORIES, type Category } from "#lib/utils/categories";
import {
  DateRange,
  getTodayRangeLabel,
  toDayString,
} from "#lib/utils/dateUtils";
import { reverseGeocode, placeDisplayPhrase } from "#lib/utils/geocode";
import { kindPhrase } from "#lib/utils/kinds";

export type Editor = "quoi" | "quand" | "ou";

export type Where =
  | { type: "france" }
  | { type: "around"; lat: number; lon: number; label: string | null }
  | { type: "city"; name: string; lat: number; lon: number; radius: number };

export const CITIES: {
  name: string;
  lat: number;
  lon: number;
  radius: number;
}[] = [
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

export const FRANCE_BOUNDS = {
  north: 51.5,
  south: 41.0,
  west: -5.5,
  east: 9.8,
};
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
  return (
    CATEGORIES.find((category) =>
      kinds.every((kind) => category.kinds.includes(kind))
    ) ?? null
  );
}

// Shared filter state (quoi / quand / où) for the filter tray and every
// surface that reuses it — presentation lives in the components.
export class FilterState {
  range = $state<DateRange>(DateRange.TODAY);
  dayMode = $state(false);
  pickedDay = $state<Date | null>(null);
  where = $state<Where>({ type: "france" });
  locating = $state(false);
  locateError = $state<string | null>(null);
  openEditor = $state<Editor | null>(null);
  pickedCategoryId = $state<string | null>(null);

  // Live où as seen on the map: the geocoded center. Once set (map scale,
  // zoom ≥ 8), the coordinates are THE search key — display and URL
  // serialization prefer them over the pick; only a new pick clears them
  // (until the next geocode). The phrase can lag one geocode behind the
  // coordinates, or be null when the place resolved to nothing. The
  // landing never sets it.
  viewing = $state<{ lat: number; lon: number; phrase: string | null } | null>(
    null
  );

  // Mirror of the shared kindFilters store: $store auto-subscriptions don't
  // compile inside .svelte.ts class bodies, so subscribe explicitly.
  // Protected: subclasses (LandingState URL sync, list filters) read it.
  protected kinds = $state<string[]>([]);

  constructor() {
    kindFilters.subscribe((value) => (this.kinds = value));
  }

  readonly todayString = toDayString(new Date());
  readonly maxDayString = toDayString(
    new Date(Date.now() + 365 * 24 * 60 * 60 * 1000)
  );
  readonly rangeOptions = [
    { id: DateRange.TODAY, label: getTodayRangeLabel() },
    { id: DateRange.TOMORROW, label: "Demain" },
    { id: DateRange.THIS_WEEK, label: "Cette semaine" },
    { id: DateRange.TWO_WEEKS, label: "2 semaines" },
  ];

  private dayPhraseFormatter = new Intl.DateTimeFormat("fr-FR", {
    weekday: "long",
    day: "numeric",
    month: "long",
  });

  pickedCategory = $derived(
    this.pickedCategoryId
      ? (CATEGORIES.find((category) => category.id === this.pickedCategoryId) ??
          null)
      : null
  );

  selectedCategoryId = $derived(categoryForKinds(this.kinds)?.id ?? null);

  // True while nothing has been touched — the state a fresh visit starts
  // from (localStorage included). First-visit affordances may key on it.
  pristine = $derived.by(() => {
    const kinds = this.kinds;
    return (
      kinds.length === 0 &&
      this.range === DateRange.TODAY &&
      !this.dayMode &&
      this.pickedDay === null &&
      this.where.type === "france" &&
      this.viewing === null
    );
  });

  whatPhrase = $derived.by(() => {
    const kinds = this.kinds;
    if (kinds.length === 0) return "n'importe quoi";
    const category = categoryForKinds(kinds);
    if (category && category.kinds.length === kinds.length)
      return category.name;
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
      this.rangeOptions.find((option) => option.id === this.range)?.label ??
      "aujourd'hui";
    return decapitalize(label);
  });

  wherePhrase = $derived(
    this.viewing?.phrase ??
      (this.where.type === "france"
        ? "en France"
        : this.where.type === "around"
          ? this.where.label
            ? decapitalize(this.where.label)
            : "près de chez moi"
          : `à ${this.where.name}`)
  );

  isCategoryActive(category: Category): boolean {
    return this.selectedCategoryId === category.id;
  }

  toggleEditor(editor: Editor) {
    this.pickedCategoryId = null;
    this.openEditor = this.openEditor === editor ? null : editor;
  }

  // Back to the ADR 0011 defaults (n'importe quoi, today, France)
  resetFilters() {
    kindFilters.set([]);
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
    this.viewing = null;
    this.openEditor = null;
  }

  pickFrance() {
    this.where = { type: "france" };
    this.viewing = null;
    this.openEditor = null;
  }

  pickRange(range: DateRange): void {
    this.dayMode = false;
    this.pickedDay = null;
    this.range = range;
    this.openEditor = null;
  }

  pickDay(day: Date | null): void {
    this.dayMode = day !== null;
    this.pickedDay = day;
    this.openEditor = null;
  }

  hydrateRange(range: DateRange | null, day: Date | null): void {
    if (range !== null) this.range = range;
    if (day !== null) {
      this.dayMode = true;
      this.pickedDay = day;
    } else if (range !== null) {
      this.dayMode = false;
      this.pickedDay = null;
    }
  }

  // Parses an `ou` param (ADR 0011) back into a Where pick, or null when it
  // does not match any form: `name@lat,lon` (a searched city), a pinned
  // CITIES name, or bare coordinates (an "around" pick).
  whereFromParam(ou: string): Where | null {
    const at = ou.indexOf("@");
    if (at !== -1) {
      const name = ou.slice(0, at);
      const [lat, lon] = ou
        .slice(at + 1)
        .split(",")
        .map(Number);
      if (name && Number.isFinite(lat) && Number.isFinite(lon)) {
        return { type: "city", name, lat, lon, radius: AROUND_RADIUS_KM };
      }
      return null;
    }

    const city = CITIES.find((c) => c.name.toLowerCase() === ou.toLowerCase());
    if (city) return { type: "city", ...city };

    const [lat, lon] = ou.split(",").map(Number);
    if (Number.isFinite(lat) && Number.isFinite(lon)) {
      return { type: "around", lat, lon, label: null };
    }
    return null;
  }

  // Restores a where pick serialized by urlWhere() (the ADR 0011 `ou`
  // param). Coordinates — the canonical map-side form — land as an "around"
  // pick; the display phrase comes back from the live map geocode. null
  // resets to the default France pick.
  hydrateWhere(ou: string | null): void {
    if (ou === null || ou === "") {
      this.where = { type: "france" };
      return;
    }
    const restored = this.whereFromParam(ou);
    if (restored) this.where = restored;
  }

  // URL contract (ADR 0011): the three picks anchor as `quoi`, `quand`, `ou`
  // — names mirroring the fields, disjoint from the map params. A missing
  // param always means "the default" (n'importe quoi, today, France), never
  // an explicit pick: `tout` still parses for links shared before the
  // default became the empty filter itself.
  static RANGE_PARAMS: Partial<Record<DateRange, string>> = {
    [DateRange.TODAY]: "aujourdhui",
    [DateRange.TOMORROW]: "demain",
    [DateRange.THIS_WEEK]: "semaine",
    [DateRange.TWO_WEEKS]: "quinzaine",
  };

  urlWhat(): string | null {
    if (this.kinds.length === 0) return null;
    const category = categoryForKinds(this.kinds);
    if (category && category.kinds.length === this.kinds.length)
      return category.id;
    return this.kinds.join(",");
  }

  urlWhen(): string | null {
    if (this.dayMode)
      return this.pickedDay ? toDayString(this.pickedDay) : null;
    if (this.range === DateRange.TODAY) return null;
    return FilterState.RANGE_PARAMS[this.range] ?? null;
  }

  urlWhere(): string | null {
    // The geocoded map position is the search key: the landing cannot map
    // it to one of its cities, so it travels as raw coordinates
    if (this.viewing)
      return `${this.viewing.lat.toFixed(6)},${this.viewing.lon.toFixed(6)}`;
    if (this.where.type === "city") {
      const where = this.where;
      const pinned = CITIES.some(
        (c) => c.name.toLowerCase() === where.name.toLowerCase()
      );
      // A pinned city travels as its bare name (readable, matches the
      // landing's params); a searched one carries its coordinates or the
      // pick could never be restored — it is not in the pinned list
      return pinned
        ? where.name.toLowerCase()
        : `${where.name}@${where.lat.toFixed(6)},${where.lon.toFixed(6)}`;
    }
    if (this.where.type === "around")
      return `${this.where.lat.toFixed(6)},${this.where.lon.toFixed(6)}`;
    return null;
  }

  // Home link carrying the current picks, so the landing re-anchors on
  // exactly this state instead of the defaults — landing <> map round-trips
  // lose nothing
  landingUrl = $derived.by(() => {
    const params = new URLSearchParams();
    const quoi = this.urlWhat();
    if (quoi !== null) params.set("quoi", quoi);
    const quand = this.urlWhen();
    if (quand !== null) params.set("quand", quand);
    const ou = this.urlWhere();
    if (ou !== null) params.set("ou", ou);
    const query = params.toString();
    return `/${query ? `?${query}` : ""}`;
  });

  // Resolves the device position into an "around" pick. onPicked fires on
  // success only (the host surface folds itself, like after a city pick);
  // on failure the editor stays open and shows locateError.
  locate(onPicked?: () => void) {
    if (this.locating) return;
    if (!("geolocation" in navigator)) {
      this.locateError =
        "La géolocalisation n'est pas disponible sur cet appareil.";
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
        const label = phrase
          ? phrase.charAt(0).toUpperCase() + phrase.slice(1)
          : null;
        this.where = { type: "around", lat, lon, label };
        this.viewing = null;
        this.locating = false;
        this.openEditor = null;
        onPicked?.();
      },
      () => {
        this.locating = false;
        this.locateError = "Localisation impossible — recherchez une ville.";
      },
      { enableHighAccuracy: true, timeout: 10000, maximumAge: 300000 }
    );
  }
}
