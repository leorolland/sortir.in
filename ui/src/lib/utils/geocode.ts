const PHOTON_REVERSE_URL = "https://photon.komoot.io/reverse";
const PHOTON_SEARCH_URL = "https://photon.komoot.io/api";

// Continental Europe, including Iceland and Cyprus: city search stays
// relevant to the app's area instead of returning same-named places from
// the rest of the world ("Florence" in the US, ...). The Canary Islands
// fall outside on purpose (geographically African).
const EUROPE_BBOX = "-25, 34, 35, 72";

// City-level OSM place types matched by the full text search
const CITY_OSM_TAGS = ["place:city", "place:town", "place:village"];

const CACHE_TTL_MS = 24 * 60 * 60 * 1000;
// coordinates are rounded to 2 decimals to share cache entries, ~1km grid
const CACHE_PRECISION = 2;

export type Place = {
  city?: string;
  town?: string;
  village?: string;
  municipality?: string;
  locality?: string;
  hamlet?: string;
  suburb?: string;
  borough?: string;
  district?: string;
  county?: string;
  state?: string;
  country?: string;
};

// city/zone level keys, checked in order, the first non empty one is used
const cityTierProperties = [
  "city",
  "town",
  "village",
  "municipality",
  "locality",
  "hamlet",
  "suburb",
  "borough",
  "district",
] as const;

const placeProperties = [
  ...cityTierProperties,
  "county",
  "state",
  "country",
] as const;

type PhotonResponse = {
  features: {
    properties?: Record<string, unknown>;
  }[];
};

const cache = new Map<string, CacheEntry>();

type CacheEntry = {
  place: Place;
  expiresAt: number;
};

function cacheKey(lat: number, lon: number): string {
  return `${lat.toFixed(CACHE_PRECISION)}:${lon.toFixed(CACHE_PRECISION)}`;
}

/**
 * Resolves coordinates into the place hierarchy (city/zone, department, country)
 * using the public Photon reverse geocoding API (OpenStreetMap data, fair-use policy).
 * Returns an empty object when no place could be found or on failure.
 */
export async function reverseGeocode(lat: number, lon: number): Promise<Place> {
  const key = cacheKey(lat, lon);

  const cached = cache.get(key);
  if (cached && cached.expiresAt > Date.now()) {
    return cached.place;
  }

  try {
    const url = new URL(PHOTON_REVERSE_URL);
    url.searchParams.append("lat", lat.toString());
    url.searchParams.append("lon", lon.toString());
    url.searchParams.append("lang", "fr");
    url.searchParams.append("radius", "50");

    const response = await fetch(url.toString());
    if (!response.ok) {
      throw new Error(`Reverse geocoding failed: ${response.statusText}`);
    }

    const result: PhotonResponse = await response.json();
    const place = extractPlace(result);

    cache.set(key, { place, expiresAt: Date.now() + CACHE_TTL_MS });
    return place;
  } catch (error) {
    console.error("Error during reverse geocoding:", error);
    return {};
  }
}

function extractPlace(result: PhotonResponse): Place {
  const properties = result.features?.[0]?.properties;
  if (!properties) {
    return {};
  }

  const place: Place = {};
  for (const key of placeProperties) {
    const value = properties[key];
    if (typeof value === "string" && value !== "") {
      place[key] = value;
    }
  }

  return place;
}

export type CityResult = {
  name: string;
  // department/state, for disambiguation between same-named cities
  admin?: string;
  country: string;
  lat: number;
  lon: number;
};

type PhotonSearchResponse = {
  features: {
    geometry?: { coordinates?: [number, number] };
    properties?: Record<string, unknown>;
  }[];
};

const searchCache = new Map<
  string,
  { results: CityResult[]; expiresAt: number }
>();

/**
 * Full-text city search across Europe (Photon forward geocoding, the same
 * provider as reverseGeocode): typo tolerant, French display names, cities
 * and villages only. Results are ranked by importance, closer to `near`
 * when given. Returns an empty array on failure.
 */
export async function searchCities(
  query: string,
  options: { near?: { lat: number; lon: number }; limit?: number } = {}
): Promise<CityResult[]> {
  const trimmed = query.trim();
  if (trimmed === "") {
    return [];
  }

  const limit = options.limit ?? 8;
  const key = `${trimmed.toLowerCase()}:${limit}`;
  const cached = searchCache.get(key);
  if (cached && cached.expiresAt > Date.now()) {
    return cached.results;
  }

  try {
    const url = new URL(PHOTON_SEARCH_URL);
    url.searchParams.append("q", trimmed);
    url.searchParams.append("lang", "fr");
    url.searchParams.append("limit", limit.toString());
    url.searchParams.append("bbox", EUROPE_BBOX);
    for (const tag of CITY_OSM_TAGS) {
      url.searchParams.append("osm_tag", tag);
    }
    if (options.near) {
      url.searchParams.append("lat", options.near.lat.toString());
      url.searchParams.append("lon", options.near.lon.toString());
    }

    const response = await fetch(url.toString());
    if (!response.ok) {
      throw new Error(`City search failed: ${response.statusText}`);
    }

    const result: PhotonSearchResponse = await response.json();
    const results = (result.features ?? [])
      .map(extractCity)
      .filter((city): city is CityResult => city !== null);

    searchCache.set(key, { results, expiresAt: Date.now() + CACHE_TTL_MS });
    return results;
  } catch (error) {
    console.error("Error during city search:", error);
    return [];
  }
}

function extractCity(
  feature: PhotonSearchResponse["features"][number]
): CityResult | null {
  const properties = feature.properties;
  const coordinates = feature.geometry?.coordinates;
  if (!properties || !coordinates) {
    return null;
  }

  const name = properties.name;
  const country = properties.country;
  if (typeof name !== "string" || typeof country !== "string") {
    return null;
  }

  const admin = [properties.state, properties.county].find(
    (value): value is string => typeof value === "string" && value !== ""
  );

  return {
    name,
    country,
    ...(admin ? { admin } : {}),
    lon: coordinates[0],
    lat: coordinates[1],
  };
}

/**
 * Returns the display phrase for the place matching the given zoom level:
 * zoomed in on a city or zone ("autour de Rennes"), department scale
 * ("en Ille-et-Vilaine"), or country when zoomed way out ("en France").
 * Returns an empty string when no place is available at that level.
 */
export function placeDisplayPhrase(place: Place, zoom: number): string {
  // country scale
  if (zoom < 8) {
    return place.country ? `en ${place.country}` : "";
  }

  // department scale, falls back to the region
  if (zoom < 11) {
    const department = place.county ?? place.state;
    return department ? `en ${department}` : "";
  }

  // city/zone scale
  for (const key of cityTierProperties) {
    const city = place[key];
    if (city) {
      return /^[aeiouyéèêàâîôû]/i.test(city)
        ? `autour d'${city}`
        : `autour de ${city}`;
    }
  }

  return "";
}
