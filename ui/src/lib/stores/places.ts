import { writable } from "svelte/store";
import {
  EAGER_LOAD_FACTOR,
  expandBounds,
  type MapBounds,
} from "#lib/utils/bounds";

// One permanent venue rendered on the map. Places carry everything the
// popup shows: a click needs no follow-up fetch, unlike event pins. Fame
// (1-5) drives the marker size and the zoom it first shows at.
export type PlacePin = {
  loc: {
    lat: number;
    lon: number;
    city?: string;
  };
  kind: string;
  name: string;
  address?: string;
  description?: string;
  phone?: string;
  website?: string;
  fame: number;
};

function createPlacesStore() {
  const { subscribe, set } = writable<PlacePin[]>([]);

  return {
    subscribe,
    // Places are permanent: no date window, only the map bounds. Same eager
    // loading as the pins so venues are on screen when a pan finishes.
    loadPlaces: async (bounds: MapBounds) => {
      const eagerBounds = expandBounds(bounds, EAGER_LOAD_FACTOR);
      try {
        const url = new URL("/api/places", window.location.origin);
        url.searchParams.append("north", eagerBounds.getNorth().toString());
        url.searchParams.append("south", eagerBounds.getSouth().toString());
        url.searchParams.append("east", eagerBounds.getEast().toString());
        url.searchParams.append("west", eagerBounds.getWest().toString());

        const response = await fetch(url.toString());
        if (!response.ok) {
          throw new Error(`Failed to fetch places: ${response.statusText}`);
        }

        const places = await response.json();
        set(places);
        return places;
      } catch (error) {
        console.error("Error loading places:", error);
        return [];
      }
    },
    reset: () => set([]),
  };
}

export const placesStore = createPlacesStore();
