import type { Pin } from "#lib/stores/pins";
import type { PlacePin } from "#lib/stores/places";
// @ts-ignore
import type { Feature, FeatureCollection, Geometry } from "geojson";

/**
 * Converts an array of Pin to a GeoJSON FeatureCollection
 */
export function pinsToGeoJSON(pins: Pin[]): FeatureCollection {
  const features: Feature[] = pins.map((pin) => {
    return {
      type: "Feature",
      geometry: {
        type: "Point",
        coordinates: [pin.loc.lon, pin.loc.lat],
      },
      // lat feeds event_points' symbol-sort-key: southern pins place
      // first, so when two close titles collide the southern one keeps
      // its label (it hangs into free space below both pins).
      properties: { ...pin, lat: pin.loc.lat },
    } as Feature<Geometry, Pin>;
  });

  return {
    type: "FeatureCollection",
    features,
  };
}

/**
 * Converts an array of PlacePin to a GeoJSON FeatureCollection. Places are
 * never clustered and carry their full popup data in the properties.
 */
export function placePinsToGeoJSON(places: PlacePin[]): FeatureCollection {
  const features: Feature[] = places.map((place) => {
    return {
      type: "Feature",
      geometry: {
        type: "Point",
        coordinates: [place.loc.lon, place.loc.lat],
      },
      properties: place,
    } as Feature<Geometry, PlacePin>;
  });

  return {
    type: "FeatureCollection",
    features,
  };
}
