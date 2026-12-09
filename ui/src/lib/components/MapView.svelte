<script module lang="ts">
  // maplibre-gl v6 builds its worker URL dynamically, which Vite cannot
  // resolve — register it explicitly so the worker gets emitted as an asset
  // (svelte-maplibre README, "If you use Vite")
  import * as maplibregl from "maplibre-gl";
  import maplibreWorkerUrl from "maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url";

  maplibregl.setWorkerUrl(maplibreWorkerUrl);
</script>

<script lang="ts">
  import MapLibre from "svelte-maplibre/MapLibre.svelte";
  import GeoJSON from "svelte-maplibre/GeoJSON.svelte";
  import CircleLayer from "svelte-maplibre/CircleLayer.svelte";
  import SymbolLayer from "svelte-maplibre/SymbolLayer.svelte";
  import Popup from "svelte-maplibre/Popup.svelte";
  import { pinsStore, type FocusedPin, type Pin } from "#lib/stores/pins";
  import { placesStore, type PlacePin } from "#lib/stores/places";
  import "maplibre-gl/dist/maplibre-gl.css";
  import type { Map as MaplibreMap, Popup as MaplibrePopup } from "maplibre-gl";
  import { GeolocateControl } from "maplibre-gl";
  import SwissChrome from "#lib/components/map/SwissChrome.svelte";
  import { pinsToGeoJSON, placePinsToGeoJSON } from "#lib/utils/geoJsonUtils";
  import EventPopup from "#lib/components/EventPopup.svelte";
  import PlacePopup from "#lib/components/PlacePopup.svelte";
  import type { EventsResponse } from "#lib/pocketbase/generated-types";
  import { theme } from "#lib/theme.svelte";
  import {
    boundsFor,
    type FilterState,
  } from "#lib/components/filters/filter-state.svelte";
  import AppVersion from "#lib/components/AppVersion.svelte";
  import {
    pinSVGs,
    createPlacePinEmoji,
    placeEmojis,
    PIN_PIXEL_RATIO,
    PLACE_PIXEL_RATIO,
  } from "#lib/components/pins/svg";
  import { untrack } from "svelte";
  import { get } from "svelte/store";
  import {
    DateRange,
    getDateWindow,
    getDateWindowForDay,
    parseDayString,
    toDayString,
  } from "#lib/utils/dateUtils";
  import { eventsStore } from "#lib/stores/events";
  import { kindFilters } from "#lib/stores/filters";
  import { parseKindsParam } from "#lib/utils/kinds";
  import { CATEGORIES } from "#lib/utils/categories";
  import { sheetState } from "#lib/stores/sheet";
  import {
    placeDisplayPhrase,
    reverseGeocode,
    type Place,
  } from "#lib/utils/geocode";
  import { metadata } from "#lib/metadata.js";
  import {
    parseViewState,
    routerState,
    writeViewState,
  } from "#lib/utils/viewState";
  import { afterNavigate, pushState, replaceState } from "$app/navigation";

  // The shared filter state is created by /map's +page and passed down, so
  // the chrome components can share it with the landing pickers.
  let { filters }: { filters: FilterState } = $props();

  const initialView = parseViewState(window.location.search);

  // Pins currently displayed: narrowed by the kind filters shared with the
  // landing categories and the Suggestions pane (client-side, so toggling
  // them needs no refetch)
  const pins = $derived(
    $kindFilters.length > 0
      ? $pinsStore.filter((p) => $kindFilters.includes(p.kind))
      : $pinsStore
  );
  let map = $state<MaplibreMap | undefined>(undefined);
  let sidebarCollapsed = $state<boolean>(window.innerWidth < 768);
  const initialCenter: [number, number] = initialView.center
    ? [initialView.center.lon, initialView.center.lat]
    : [2.4, 46.6];
  const initialZoom = initialView.zoom ?? (window.innerWidth < 768 ? 4.5 : 5.5);

  // Basemap by theme, read once at init — no live swap when it changes.
  // The swiss style is a vendored Positron variant (ui/static/basemaps/)
  // with small red nods to the theme color: water washes toward a pale
  // rose-grey and boundaries become threads of #e30613.
  const basemapStyle = theme.legacy
    ? "https://basemaps.cartocdn.com/gl/voyager-gl-style/style.json"
    : "/basemaps/positron-swiss.json";
  let geoJsonData = $state(pinsToGeoJSON([]));
  let placeGeoJsonData = $state(placePinsToGeoJSON([]));
  let initialized = $state(false);
  let place = $state<Place>({});
  let zoom = $state<number>(0);

  // Pin focused in the popup. Also drives the `pin` URL parameter, so a
  // copied URL reopens the same view (ADR 0005).
  let selectedPin = $state<FocusedPin | null>(
    initialView.pin ? { loc: initialView.pin } : null
  );
  let popupOpen = $state(false);

  // Place focused in its popup. Ephemeral (not in the URL): place pins are
  // a background layer, not part of the shareable event focus (ADR 0016).
  let selectedPlace = $state<PlacePin | null>(null);
  let placePopupOpen = $state(false);

  // One symbol layer per fame tier, iterated ascending: MapLibre's
  // collision placement walks the style from the TOP layer down (the
  // topmost symbol claims space first), so fame 5 — painted last, on
  // top — also claims collision space first and the least known emoji is
  // the one that hides when two are visually close (icon-allow-overlap
  // off). The whole family sits under the event layers (template order).
  const PLACE_FAME_TIERS: { fame: number; minzoom: number; iconSize: number }[] = [
    { fame: 1, minzoom: 15, iconSize: 0.55 },
    { fame: 2, minzoom: 15, iconSize: 0.7 },
    { fame: 3, minzoom: 13, iconSize: 0.9 },
    { fame: 4, minzoom: 12, iconSize: 1.15 },
    { fame: 5, minzoom: 10, iconSize: 1.4 },
  ];

  const eventsOnScreen = $derived(
    pins.reduce((sum, pin) => sum + pin.amount, 0)
  );

  let geocodeTimer: ReturnType<typeof setTimeout> | undefined;

  let popupResizeObserver: ResizeObserver | undefined;

  // Same media query as the bottom-sheet CSS in the style block
  function isTouchDevice(): boolean {
    return window.matchMedia("(hover: none) and (pointer: coarse)").matches;
  }

  // Desktop only: pans the map by exactly the amount needed to bring the
  // popup fully inside the viewport. Measured from the rendered element
  // (not derived from screen heuristics), so it works for any popup size
  // and any viewport. panBy([dx, dy]) shifts map content by (-dx, -dy).
  function fitPopupToViewport(el: HTMLElement) {
    if (!map) return;

    const rect = el.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return;

    const margin = 16;
    let dx = 0;
    let dy = 0;

    if (rect.left < margin) dx = rect.left - margin;
    else if (rect.right > window.innerWidth - margin) {
      dx = rect.right - (window.innerWidth - margin);
    }

    if (rect.top < margin) dy = rect.top - margin;
    else if (rect.bottom > window.innerHeight - margin) {
      dy = rect.bottom - (window.innerHeight - margin);
    }

    if (dx || dy) map.panBy([dx, dy], { duration: 300 });
  }

  function handlePopupOpen(popup: MaplibrePopup) {
    if (isTouchDevice()) return; // mobile uses the bottom sheet, no fitting

    const el = popup.getElement();
    fitPopupToViewport(el);

    // The popup grows when its events finish loading: re-fit on each resize
    popupResizeObserver?.disconnect();
    popupResizeObserver = new ResizeObserver(() => fitPopupToViewport(el));
    popupResizeObserver.observe(el);
  }

  function handlePopupClose() {
    popupResizeObserver?.disconnect();
    popupResizeObserver = undefined;
  }

  function updatePlace() {
    if (!map) return;

    zoom = map.getZoom();
    const center = map.getCenter();

    // Coordinates are the search key from the first move at map scale —
    // written synchronously so a logo click right after a pan still hands
    // off the position. Below country scale there is no landing equivalent:
    // the pick stays the key there.
    if (zoom >= 8) {
      filters.viewing = {
        lat: center.lat,
        lon: center.lng,
        phrase: filters.viewing?.phrase ?? null,
      };
    } else {
      filters.viewing = null;
    }

    clearTimeout(geocodeTimer);
    geocodeTimer = setTimeout(async () => {
      const current = map?.getCenter();
      if (!current) return;

      place = await reverseGeocode(current.lat, current.lng);

      if (zoom >= 8) {
        filters.viewing = {
          lat: current.lat,
          lon: current.lng,
          phrase: placeDisplayPhrase(place, zoom) || null,
        };
      }
    }, 500);
  }

  // While a pin is open, any user move of the map (pan, pinch, wheel)
  // collapses the bottom sheet to its title bar ("peek"), keeping the pin
  // reachable: tapping the bar restores the sheet. MapLibre sets
  // originalEvent only on user-initiated moves, so programmatic moves
  // (flyTo on pin click, geolocation recentering) are ignored.
  function handleMoveStart(e: { originalEvent?: Event }) {
    if (!e.originalEvent) return;
    sheetState.set("peek");
  }

  // Hydrate the shared filter state from the URL (`range`/`date` params,
  // ADR 0005, and the `ou` where pick, ADR 0011) before the first pins
  // load. untrack: init-time, not reactive.
  untrack(() => {
    filters.hydrateRange(
      initialView.range ?? null,
      initialView.day ? parseDayString(initialView.day) : null
    );
    filters.hydrateWhere(new URLSearchParams(window.location.search).get("ou"));
    // The `quoi` param (ADR 0011) carries the kind pick for deep links: the
    // Go pages open the map with `tout` (every kind). localStorage keeps the
    // landing handoff, the URL keeps the deep links.
    const kinds = parseKindsParam(
      new URLSearchParams(window.location.search).get("quoi"),
      CATEGORIES
    );
    if (kinds !== null) kindFilters.set(kinds);
  });

  // Specific-day view (URL `date` param, set by the landing guichet):
  // overrides filters.range while set, the window is that day 3am–3am.
  const currentDay = $derived(
    filters.dayMode && filters.pickedDay ? filters.pickedDay : null
  );

  // Mirrors the current view (position, zoom, range, focused pin) into the
  // URL so it can be copied and reopened as-is (ADR 0005). replaceState keeps
  // the address bar in sync without polluting history; pushState is reserved
  // for pin focus so the Back button closes the popup.
  // URL writes wait for the SvelteKit router: its replaceState/pushState
  // throw before the initial navigation completes, and mount-time effects
  // (updatePins) can run before that. afterNavigate fires once the router is
  // initialized — and provides the first write.
  afterNavigate(() => {
    routerState.ready = true;
    syncUrl("replace");
  });

  function syncUrl(mode: "replace" | "push") {
    if (!map || !routerState.ready) return;

    const center = map.getCenter();
    const params = new URLSearchParams(window.location.search);
    writeViewState(params, {
      center: { lat: center.lat, lon: center.lng },
      zoom: map.getZoom(),
      range: filters.range,
      day: currentDay ? toDayString(currentDay) : null,
      // untrack: a pin focus must not re-run the caller effect (and refetch pins)
      pin: untrack(() => selectedPin)?.loc ?? null,
    });

    // The where pick travels in the `ou` param (ADR 0011) so a refresh or a
    // copied URL restores what the tray shows, not just the map position
    const ou = filters.urlWhere();
    if (ou) params.set("ou", ou);
    else params.delete("ou");

    // Same for the kind pick: absent = the default (every kind)
    const kinds = get(kindFilters);
    if (kinds.length === 0) params.delete("quoi");
    else params.set("quoi", kinds.join(","));

    const query = params.toString();
    const url = `${window.location.pathname}${query ? `?${query}` : ""}`;
    if (mode === "push") pushState(url, {});
    else replaceState(url, {});
  }

  function focusPin(pin: FocusedPin) {
    selectedPin = pin;
    syncUrl("push");
  }

  // Everything a click on a rendered pin does: focus it (opens the popup)
  // and, on touch devices, bring it above the bottom sheet. Desktop makes
  // no map move: the popup opens next to the pin and handlePopupOpen pans
  // only if it overflows the viewport. Shared by the map click handler and
  // suggestion clicks (focusEvent), so the popup placement stays identical.
  function pinClicked(loc: FocusedPin["loc"], kind?: string) {
    focusPin({ loc, kind });

    if (!map || !isTouchDevice()) return;

    // Mobile: bring the pin to the middle of the map strip above the
    // bottom sheet (which covers up to ~60% of the screen)
    map.flyTo({
      center: [loc.lon, loc.lat],
      duration: 300,
      freezeElevation: true,
      offset: [0, -window.innerHeight * 0.3],
    });
  }

  // Click on a suggestion: same behavior as a direct click on the pin.
  function focusEvent(event: EventsResponse) {
    // Focusing an event dismisses a place popup, if any
    selectedPlace = null;
    pinClicked({ lat: event.loc.lat, lon: event.loc.lon }, event.kind);
  }

  function clearPinSelection() {
    if (!selectedPin) return;
    selectedPin = null;
    syncUrl("replace");
  }

  // Focus a place pin: opens the place popup and dismisses the event one.
  // On touch, same bring-above-the-sheet move as event pins.
  function placeClicked(placePin: PlacePin) {
    if (selectedPin) {
      selectedPin = null;
      syncUrl("replace");
    }
    selectedPlace = placePin;

    if (!map || !isTouchDevice()) return;

    map.flyTo({
      center: [placePin.loc.lon, placePin.loc.lat],
      duration: 300,
      freezeElevation: true,
      offset: [0, -window.innerHeight * 0.3],
    });
  }

  // Outside clicks close the popup inside svelte-maplibre, and on touch the
  // sheet's own close button (EventPopup) calls back here: reflect that in
  // the selection (and URL).
  $effect(() => {
    popupOpen = selectedPin !== null;
  });

  $effect(() => {
    if (!popupOpen && selectedPin) clearPinSelection();
  });

  // Same contract for the place popup (no URL to sync)
  $effect(() => {
    placePopupOpen = selectedPlace !== null;
  });

  $effect(() => {
    if (!placePopupOpen && selectedPlace) selectedPlace = null;
  });

  // A focused pin is the center of attention — whether it came from a map
  // click, a suggestion row or a deep link, the suggestions fold away
  $effect(() => {
    if (selectedPin) sidebarCollapsed = true;
  });

  // Back/Forward restore the full view encoded in the target history entry
  // (position, range, pin focus) without rewriting the URL.
  $effect(() => {
    const handlePopState = () => {
      const view = parseViewState(window.location.search);

      if (map && (view.center || view.zoom !== undefined)) {
        map.jumpTo({
          ...(view.center
            ? { center: [view.center.lon, view.center.lat] as [number, number] }
            : {}),
          ...(view.zoom !== undefined ? { zoom: view.zoom } : {}),
        });
      }

      filters.hydrateRange(
        view.range ?? DateRange.TODAY,
        view.day ? parseDayString(view.day) : null
      );
      filters.hydrateWhere(
        new URLSearchParams(window.location.search).get("ou")
      );
      selectedPin = view.pin ? { loc: view.pin } : null;
    };

    window.addEventListener("popstate", handlePopState);
    return () => window.removeEventListener("popstate", handlePopState);
  });

  function loadPinImages() {
    if (!map) return;

    Object.entries(pinSVGs).forEach(([name, svg]) => {
      const img = new Image();
      img.onload = () => {
        if (map && !map.hasImage(`pin-${name}`)) {
          map.addImage(`pin-${name}`, img, { pixelRatio: PIN_PIXEL_RATIO });
        }
      };

      const blob = new Blob([svg as string], { type: "image/svg+xml" });
      const url = URL.createObjectURL(blob);
      img.src = url;
    });

    placeEmojis().forEach(([name, emoji]) => {
      const img = new Image();
      img.onload = () => {
        if (map && !map.hasImage(`place-${name}`)) {
          map.addImage(`place-${name}`, img, {
            pixelRatio: PLACE_PIXEL_RATIO,
          });
        }
      };

      img.src = createPlacePinEmoji(emoji);
    });
  }

  // The pin properties carry the authoritative location (the events filter
  // matches it exactly); the geometry mirrors it as [lon, lat]. loc may
  // arrive as a JSON string depending on how the feature was serialized.
  function pinLocFromFeature(feature: any): FocusedPin["loc"] | undefined {
    const loc = feature?.properties?.loc;
    if (!loc) return undefined;
    if (typeof loc !== "string") return loc;
    try {
      return JSON.parse(loc);
    } catch {
      return undefined;
    }
  }

  async function updatePins() {
    if (!map) return;

    syncUrl("replace");

    const window = currentDay
      ? getDateWindowForDay(currentDay)
      : getDateWindow(filters.range);
    await pinsStore.loadPins(map.getBounds(), window);
    eventsStore.getEventsInBounds(map.getBounds(), window);
    // Places are permanent: same bounds, no date window
    placesStore.loadPlaces(map.getBounds());

    // geoJsonData is derived from the pins store (and the kind filter) by
    // the effect below — no direct assignment here

    updatePlace();
  }

  $effect(() => {
    if (!map) return;

    map.on("moveend", updatePins);
    map.on("load", loadPinImages);
    map.on("movestart", handleMoveStart);

    // MapLibre only resizes on window resize: keep the canvas in sync with
    // its container (standalone viewport settling, chrome collapse)
    const mapInstance = map;
    const containerObserver = new ResizeObserver(() => mapInstance.resize());
    containerObserver.observe(mapInstance.getContainer());

    const handleMapClick = (e: any) => {
      if (!map) return;

      // One query across every symbol family: queryRenderedFeatures
      // orders by style order (topmost first), so a balloon covering a
      // place emoji wins the click.
      const features = map.queryRenderedFeatures(e.point, {
        layers: [
          "event_points",
          ...PLACE_FAME_TIERS.map((tier) => `place_fame_${tier.fame}`).reverse(),
        ],
      });

      if (features.length > 0) {
        const feature = features[0];
        if (feature.geometry && feature.geometry.type === "Point") {
          const focusedLoc = pinLocFromFeature(feature);
          if (!focusedLoc) return;

          if (feature.layer.id.startsWith("place_fame_")) {
            placeClicked({
              loc: focusedLoc,
              kind: feature.properties?.kind,
              name: feature.properties?.name,
              address: feature.properties?.address,
              description: feature.properties?.description,
              phone: feature.properties?.phone,
              website: feature.properties?.website,
              fame: feature.properties?.fame ?? 1,
            });
          } else {
            selectedPlace = null;
            pinClicked(focusedLoc, feature.properties?.kind);
          }
        }
      } else {
        clearPinSelection();
        selectedPlace = null;
      }
    };

    map.on("click", handleMapClick);

    if (!initialized) {
      loadPinImages();
      map.addControl(
        new GeolocateControl({
          positionOptions: {
            enableHighAccuracy: true,
          },
          trackUserLocation: true,
          showAccuracyCircle: true,
          showUserLocation: true,
        }),
        "top-right"
      );
      initialized = true;
    }

    return () => {
      map?.off("moveend", updatePins);
      map?.off("load", loadPinImages);
      map?.off("movestart", handleMoveStart);
      map?.off("click", handleMapClick);
      containerObserver.disconnect();
      popupResizeObserver?.disconnect();
      clearTimeout(geocodeTimer);
    };
  });

  // Range/day changes (chrome pickers, history restore) refetch the pins;
  // updatePins reads filters.range/currentDay and syncs the URL itself, so
  // both are tracked here. Runs once at map bind, replacing the call the
  // map effect used to make (no double fetch on mount).
  $effect(() => {
    if (!map) return;
    updatePins();
  });

  // Follow the shared "where" pick (France default, city, around): fly the
  // map to its bounds. The first run — mount, and the map bind that re-runs
  // it — is skipped: a deep link (lat/lng/z) or the default view already
  // position the map, and flying to the France default would override them.
  // Only a filter pick after mount flies.
  let whereArmed = false;
  $effect(() => {
    const w = filters.where;
    if (!map) return;
    if (!whereArmed) {
      whereArmed = true;
      return;
    }
    const b = boundsFor(w);
    map.fitBounds(
      [
        [b.west, b.south],
        [b.east, b.north],
      ],
      {
        padding: { top: 140, bottom: 40, left: 40, right: 40 },
        duration: 800,
        essential: true,
      }
    );
  });

  $effect(() => {
    const location = placeDisplayPhrase(place, zoom) || "autour de vous";
    const title = `${eventsOnScreen} ${eventsOnScreen === 1 ? "sortie" : "sorties"} ${location}`;
    metadata.update((m) => ({ ...m, title }));
  });

  let prevPinsLength = 0;
  let prevPinsString = "";
  let prevZoom = -1;

  // Two pills closer than this (screen px) would overlap: the later pin
  // keeps its balloon but loses its label. First come, first served.
  const LABEL_SPACING_PX = 75;

  function declutterLabels(pins: Pin[]): Pin[] {
    const m = map;
    if (!m) return pins;

    const kept: { x: number; y: number }[] = [];
    return pins.map((pin) => {
      if (!pin.label) return pin;

      const p = m.project([pin.loc.lon, pin.loc.lat]);
      if (
        kept.some((k) => Math.hypot(k.x - p.x, k.y - p.y) < LABEL_SPACING_PX)
      ) {
        // Delete the key: a `label: undefined` property would still satisfy
        // the layer's ['has', 'label'] filter and render an empty pill.
        const withoutLabel = { ...pin };
        delete withoutLabel.label;
        return withoutLabel;
      }

      kept.push({ x: p.x, y: p.y });
      return pin;
    });
  }

  $effect(() => {
    const currentPinsString = JSON.stringify(pins);

    if (
      pins.length !== prevPinsLength ||
      currentPinsString !== prevPinsString ||
      zoom !== prevZoom
    ) {
      prevPinsLength = pins.length;
      prevPinsString = currentPinsString;
      prevZoom = zoom;

      geoJsonData = pinsToGeoJSON(declutterLabels(pins));
    }
  });

  // Places: no kind filter (they are not event categories), no decluttering
  // (no labels), no zoom-dependent geometry — just the store mapped as-is.
  $effect(() => {
    placeGeoJsonData = placePinsToGeoJSON($placesStore);
  });
</script>

<div class="map-container" class:legacy={theme.legacy}>
  {#if theme.legacy}
    {#await import("#lib/components/legacy/LegacyChrome.svelte") then Legacy}
      <Legacy.default
        collapsed={sidebarCollapsed}
        onEventClick={focusEvent}
        dateRange={filters.range}
        day={filters.dayMode ? filters.pickedDay : null}
        onPickRange={(r) => filters.pickRange(r)}
        onPickDay={(d) => filters.pickDay(d)}
      />
    {/await}
  {:else}
    <SwissChrome {filters} bind:sidebarCollapsed onEventClick={focusEvent} />
  {/if}

  <AppVersion />

  <MapLibre
    center={initialCenter}
    zoom={initialZoom}
    class="map"
    style={basemapStyle}
    bind:map
    zoomOnDoubleClick={true}
  >
    <!-- Collision priority on this map is MapLibre's placement order,
         which walks the style from the TOP layer down: the topmost symbol
         layer claims space first, so paint order and win order coincide.
         Template order, bottom to top: places (yield to everything,
         tiers 1→5 so the most famous paints on top and claims space
         first), then cluster circles and event balloons over them, then
         the cluster count text, which nothing may cover. -->
    <!-- Places: a discreet layer outside the event cycle — no clusters,
         no date window (ADR 0016). One layer per fame tier: size and
         zoom threshold both grow with fame. -->
    <GeoJSON id="places" data={placeGeoJsonData}>
      {#each PLACE_FAME_TIERS as { fame, minzoom, iconSize }}
        <!-- One symbol = emoji + name: MapLibre places icon and text as
             a unit, so a symbol hidden by collision takes its label with
             it — no orphan labels, no label without emoji. -->
        <SymbolLayer
          id={`place_fame_${fame}`}
          minzoom={minzoom}
          hoverCursor="pointer"
          filter={["==", ["get", "fame"], fame]}
          layout={{
            "icon-image": [
              "match",
              ["get", "kind"],
              "museum",
              "place-museum",
              "culture",
              "place-culture",
              "leisure",
              "place-leisure",
              "nature",
              "place-nature",
              "heritage",
              "place-heritage",
              "place-default",
            ],
            "icon-size": iconSize,
            "icon-allow-overlap": false,
            "icon-anchor": "center",
            // Within a tier fame is equal: the shortest name places first
            // and wins collisions — "Le Vieux Port" over "Balade du
            // Vieux-Port au stade nautique Florence Arthaud". Verbose
            // compound names are almost never the emblematic one.
            "symbol-sort-key": ["length", ["get", "name"]],
            "text-field": ["get", "name"],
            "text-font": ["Open Sans Regular"],
            "text-size": 10,
            "text-anchor": "top",
            "text-offset": [
              "interpolate",
              ["linear"],
              ["get", "fame"],
              1,
              ["literal", [0, 0.8]],
              2,
              ["literal", [0, 0.9]],
              3,
              ["literal", [0, 1.0]],
              4,
              ["literal", [0, 1.2]],
              5,
              ["literal", [0, 1.5]],
            ],
            "text-allow-overlap": false,
          }}
          paint={{
            "icon-opacity": 0.75,
            "text-color": "#000000",
          }}
        ></SymbolLayer>
      {/each}
    </GeoJSON>

    <GeoJSON
      id="events"
      data={geoJsonData}
      cluster={{
        radius: 60,
        maxZoom: 13,
      }}
    >
      <CircleLayer
        id="cluster_circles"
        applyToClusters
        cursor="pointer"
        paint={{
          "circle-color": [
            "interpolate",
            ["linear"],
            ["get", "point_count"],
            1,
            "rgba(255, 240, 50, 0.95)",
            5,
            "rgba(255, 150, 0, 0.95)",
            15,
            "rgba(255, 0, 50, 0.95)",
            30,
            "rgba(200, 0, 100, 0.95)",
            50,
            "rgba(100, 0, 150, 0.95)",
          ],
          "circle-radius": [
            "interpolate",
            ["linear"],
            ["get", "point_count"],
            1,
            35,
            5,
            45,
            15,
            55,
            30,
            65,
            50,
            75,
          ],
          "circle-blur": 1.5,
          "circle-opacity": 0.8,
        }}
      ></CircleLayer>

      <SymbolLayer
        id="event_points"
        applyToClusters={false}
        hoverCursor="pointer"
        layout={{
          // One symbol = balloon + title: icon and text are placed as a
          // unit against the shared index, so no title floats without
          // its pin. The balloon registers its box (nothing below it in
          // the style may overlap it) but never hides itself.
          "icon-image": [
            "match",
            ["get", "kind"],
            "movie",
            "pin-movie",
            "concert",
            "pin-concert",
            "festival",
            "pin-festival",
            "theater",
            "pin-theater",
            "party",
            "pin-party",
            "market",
            "pin-market",
            "pin-default",
          ],
          "icon-size": 1.0,
          "icon-allow-overlap": true,
          "icon-anchor": "bottom",
          // Placement sorts by this key ascending: the southern pin is
          // placed first and keeps its title when two close titles
          // collide — a label under the southern pin reads as belonging
          // to neither pin; under the southern one it reads right.
          "symbol-sort-key": ["get", "lat"],
          "text-field": ["get", "label"],
          "text-font": ["Open Sans Bold"],
          "text-size": 10,
          "text-anchor": "top",
          "text-offset": [0, 0.15],
          "text-allow-overlap": false,
          "text-optional": true,
        }}
        paint={{
          "text-color": "#000000",
        }}
      ></SymbolLayer>

      <!-- Topmost symbol layer: placed first in the collision walk, so
           the count inside a cluster beats every balloon and emoji. -->
      <SymbolLayer
        id="cluster_labels"
        interactive={false}
        applyToClusters
        layout={{
          "text-field": ["get", "point_count_abbreviated"],
          "text-size": 12,
          "text-offset": [0, 0.1],
          "text-font": ["Open Sans Bold"],
          "text-allow-overlap": false,
        }}
        paint={{
          "text-color": "#222222",
        }}
      />
    </GeoJSON>

    <!-- Manual popup driven by selectedPin: opens on pin clicks (handled in
         handleMapClick) and from the `pin` URL parameter, so a shared link
         restores the exact same popup (ADR 0005). -->
    <Popup
      openOn="manual"
      closeButton={false}
      maxWidth="none"
      bind:open={popupOpen}
      lngLat={selectedPin
        ? [selectedPin.loc.lon, selectedPin.loc.lat]
        : undefined}
      onopen={handlePopupOpen}
      onclose={handlePopupClose}
    >
      {#snippet children()}
        <EventPopup
          pin={selectedPin ?? undefined}
          dateRange={filters.range}
          day={currentDay}
          onclose={() => (popupOpen = false)}
        />
      {/snippet}
    </Popup>
    <!-- Place popup: driven by selectedPlace, same manual-popup pattern as
         the event popup -->
    <Popup
      openOn="manual"
      closeButton={false}
      maxWidth="none"
      bind:open={placePopupOpen}
      lngLat={selectedPlace
        ? [selectedPlace.loc.lon, selectedPlace.loc.lat]
        : undefined}
    >
      {#snippet children()}
        <PlacePopup
          place={selectedPlace ?? undefined}
          onclose={() => (placePopupOpen = false)}
        />
      {/snippet}
    </Popup>
  </MapLibre>
</div>

<style>
  .map-container {
    width: 100%;
    height: 100%;
    position: relative;
  }

  :global(.map) {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 0;
    right: 0;
  }

  :global(.maplibregl-ctrl-top-right) {
    top: calc(10px + env(safe-area-inset-top));
    right: calc(10px + env(safe-area-inset-right));
  }

  @media (display-mode: standalone) {
    /* the map fills the physical screen: keep controls above the home
       indicator */
    :global(.maplibregl-ctrl-bottom-left),
    :global(.maplibregl-ctrl-bottom-right) {
      bottom: env(safe-area-inset-bottom);
    }
  }

  :global(.maplibregl-popup-content) {
    background: transparent !important;
    padding: 0 !important;
    box-shadow: none !important;
    border-radius: 0 !important;
    z-index: 1;
  }

  /* Legacy theme: the original soft grey triangle */
  .map-container.legacy :global(.maplibregl-popup-tip) {
    border-bottom-color: rgb(240, 240, 245) !important;
    border-top-color: transparent !important;
  }

  .map-container.legacy
    :global(.maplibregl-popup-anchor-bottom .maplibregl-popup-tip) {
    border-top-color: rgb(240, 240, 245) !important;
    border-bottom-color: transparent !important;
  }

  .map-container.legacy
    :global(.maplibregl-popup-anchor-left .maplibregl-popup-tip) {
    border-right-color: rgb(240, 240, 245) !important;
    border-left-color: transparent !important;
  }

  .map-container.legacy
    :global(.maplibregl-popup-anchor-right .maplibregl-popup-tip) {
    border-left-color: rgb(240, 240, 245) !important;
    border-right-color: transparent !important;
  }

  /* Swiss theme: the border-triangle becomes a rotated square — a white
     diamond matching the bordered card. It stacks ABOVE the card (z-index 2
     vs the content's 1): its white fill masks the card's border segment it
     overlaps, and only its two exposed edges carry the #111 outline, so the
     card + tip read as one continuous paper outline (popover-arrow trick).
     The outer margin keeps the diamond's visual tip (which reaches past the
     rotated layout box) on the pin. */
  .map-container:not(.legacy) :global(.maplibregl-popup-tip) {
    border: 1px solid transparent !important;
    background: #fff;
    width: 12px;
    height: 12px;
    transform: rotate(45deg);
    box-shadow: none;
    z-index: 2;
  }

  .map-container:not(.legacy)
    :global(.maplibregl-popup-anchor-bottom .maplibregl-popup-tip) {
    margin-top: -6px;
    margin-bottom: 2.5px;
    border-right-color: #111 !important;
    border-bottom-color: #111 !important;
  }

  .map-container:not(.legacy)
    :global(.maplibregl-popup-anchor-top .maplibregl-popup-tip) {
    margin-bottom: -6px;
    margin-top: 2.5px;
    border-left-color: #111 !important;
    border-top-color: #111 !important;
  }

  .map-container:not(.legacy)
    :global(.maplibregl-popup-anchor-left .maplibregl-popup-tip) {
    margin-right: -6px;
    margin-left: 2.5px;
    border-bottom-color: #111 !important;
    border-left-color: #111 !important;
  }

  .map-container:not(.legacy)
    :global(.maplibregl-popup-anchor-right .maplibregl-popup-tip) {
    margin-left: -6px;
    margin-right: 2.5px;
    border-top-color: #111 !important;
    border-right-color: #111 !important;
  }

  :global(.maplibregl-marker) {
    background: none !important;
  }

  /* On touch devices, the pin popup becomes a bottom sheet: it
     slides up from the bottom edge with rounded top corners and the map
     stays visible above it. Geometry (translateY detents) is driven by
     the sheetDrag action (ADR 0006). */
  @media (hover: none) and (pointer: coarse) {
    :global(.maplibregl-popup) {
      position: fixed !important;
      top: auto !important;
      right: 2.5% !important;
      bottom: 0 !important;
      left: 2.5% !important;
      transform: none !important;
      z-index: 800 !important; /* above map controls, below global alerts */
      transition:
        left 300ms cubic-bezier(0.32, 0.72, 0, 1),
        right 300ms cubic-bezier(0.32, 0.72, 0, 1);
    }

    /* The entrance starts when the sheet appears (EventPopup mounts it only
       once its events are loaded), with the detent offset already applied:
       it slides straight to its final position */
    :global(.maplibregl-popup:has(.dynamic-panel)) {
      animation: popup-sheet-in 300ms cubic-bezier(0.32, 0.72, 0, 1);
    }

    /* Expanded sheet: edge to edge, no side gaps */
    :global(.maplibregl-popup:has(.sheet-expanded)) {
      left: 0 !important;
      right: 0 !important;
    }

    /* Peeking sheet: narrower pill, more map visible on both sides */
    :global(.maplibregl-popup:has(.sheet-peeked)) {
      left: 6% !important;
      right: 6% !important;
    }

    :global(.maplibregl-popup-content) {
      width: 100% !important;
      max-width: none !important;
      padding: 0 !important;
      display: flex !important;
      flex-direction: column;
      /* The sheet moves with translateY (ADR 0006) while this box keeps its
         full untranslated height: without this, the empty region above the
         translated sheet would swallow map pans. The panel re-enables
         pointer events for the whole visible sheet. */
      pointer-events: none;
    }

    :global(.maplibregl-popup .sv-popup) {
      display: flex;
      flex-direction: column;
    }

    :global(.maplibregl-popup-content .floating-panel) {
      position: relative;
      border-radius: 22px 22px 0 0;
      box-shadow: 0 -8px 32px rgba(0, 0, 0, 0.15);
      pointer-events: auto;
    }

    /* Grabber: visual cue that the sheet can be expanded/collapsed */
    :global(.maplibregl-popup-content .floating-panel)::before {
      content: "";
      position: absolute;
      top: 6px;
      left: 50%;
      transform: translateX(-50%);
      width: 15%;
      min-width: 54px;
      max-width: 108px;
      height: 4px;
      border-radius: 2px;
      background-color: rgba(0, 0, 0, 0.2);
    }

    /* The scroller fills the panel (base height: 100% + overflow-y: auto),
       so overflowing content scrolls internally once the sheet is fully
       expanded. overscroll-behavior: none disables Safari's rubber-band
       bounce on the sheet (pull-to-collapse is the sheetDrag action) and
       keeps drags on the sheet from chaining into map pans. */
    :global(.maplibregl-popup-content .floating-panel-content) {
      overscroll-behavior: none;
    }

    :global(.maplibregl-popup-tip) {
      display: none !important;
    }
  }

  @keyframes popup-sheet-in {
    from {
      translate: 0 100%;
      opacity: 0.4;
    }
    to {
      translate: 0 0;
      opacity: 1;
    }
  }

  @media (hover: none) and (pointer: coarse) and (prefers-reduced-motion: reduce) {
    :global(.maplibregl-popup) {
      animation: none;
      transition: none;
    }
  }
</style>
