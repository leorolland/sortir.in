import { writable } from "svelte/store";
import type { DateWindow } from "#lib/utils/dateUtils";
import {
  EAGER_LOAD_FACTOR,
  expandBounds,
  type MapBounds,
} from "#lib/utils/bounds";

export type { MapBounds };

export type Pin = {
  loc: {
    lat: number;
    lon: number;
  };
  kind: string;
  amount: number;
  // Short place title shown on the pin ("Saint André"); absent when the
  // grouped events have no known place.
  label?: string;
};

// Pin currently focused in the popup. kind is unknown when the focus comes
// from a shared URL, where only the location is encoded.
export type FocusedPin = {
  loc: {
    lat: number;
    lon: number;
  };
  kind?: string;
};

function createPinsStore() {
  const { subscribe, set } = writable<Pin[]>([]);

  return {
    subscribe,
    loadPins: async (bounds: MapBounds, { min, max }: DateWindow) => {
      const eagerBounds = expandBounds(bounds, EAGER_LOAD_FACTOR);
      try {
        const url = new URL("/api/pins", window.location.origin);
        url.searchParams.append("north", eagerBounds.getNorth().toString());
        url.searchParams.append("south", eagerBounds.getSouth().toString());
        url.searchParams.append("east", eagerBounds.getEast().toString());
        url.searchParams.append("west", eagerBounds.getWest().toString());
        url.searchParams.append("min_time", min.toISOString());
        url.searchParams.append("max_time", max.toISOString());

        const response = await fetch(url.toString());
        if (!response.ok) {
          throw new Error(`Failed to fetch pins: ${response.statusText}`);
        }

        const pins = await response.json();

        set(pins);
        return pins;
      } catch (error) {
        console.error("Error loading pins:", error);
        return [];
      }
    },
    reset: () => set([]),
  };
}

export const pinsStore = createPinsStore();
