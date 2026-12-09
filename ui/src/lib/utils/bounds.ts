// Map bounds shared by the pins and places stores: both fetch for a larger
// area than displayed so results are already on screen when a pan finishes.
export interface MapBounds {
  getNorth(): number;
  getSouth(): number;
  getEast(): number;
  getWest(): number;
}

// A factor of 3 spans one extra screen on each side (9x the visible area)
export const EAGER_LOAD_FACTOR = 3;

export function expandBounds(bounds: MapBounds, factor: number): MapBounds {
  const centerLat = (bounds.getNorth() + bounds.getSouth()) / 2;
  const centerLng = (bounds.getEast() + bounds.getWest()) / 2;
  const latSpan = (bounds.getNorth() - bounds.getSouth()) * factor;
  const lngSpan = (bounds.getEast() - bounds.getWest()) * factor;

  // Clamp to valid coordinate ranges: an expanded view can overshoot the
  // poles or the antimeridian, and the API expects bounded coordinates
  return {
    getNorth: () => Math.min(90, centerLat + latSpan / 2),
    getSouth: () => Math.max(-90, centerLat - latSpan / 2),
    getEast: () => Math.min(180, centerLng + lngSpan / 2),
    getWest: () => Math.max(-180, centerLng - lngSpan / 2),
  };
}
