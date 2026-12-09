<script lang="ts">
  import FloatingPanel from "./FloatingPanel.svelte";
  import type { PlacePin } from "#lib/stores/places";
  import { sheetState } from "#lib/stores/sheet";
  import { sheetDrag } from "#lib/utils/bottomSheet";
  import CrossIcon from "./CrossIcon.svelte";
  import { theme } from "#lib/theme.svelte";

  let {
    place,
    onclose = () => {},
  }: {
    place?: PlacePin;
    onclose?: () => void;
  } = $props();

  /**
   * Fiche of a permanent place (ADR 0016): everything is carried by the pin
   * itself, so there is no fetch — just the render. Same FloatingPanel +
   * sheetDrag contract as EventPopup: bottom sheet on touch devices,
   * floating card on desktop.
   */

  const KIND_LABELS: Record<string, string> = {
    museum: "Musée",
    culture: "Lieu culturel",
    leisure: "Loisirs",
    nature: "Nature",
    heritage: "Patrimoine",
  };

  // Only the unmissable tier gets a mention; the rest stays quiet.
  const FAME_LABELS: Record<number, string> = {
    5: "Incontournable",
  };

  let mapsOpen = $state(false);

  // Descriptions past this length get a "Tout afficher" spoiler (ADR 0016)
  const DESCRIPTION_PREVIEW = 220;
  let descriptionOpen = $state(false);

  $effect(() => {
    // Each focused place restarts the sheet at its neutral detent
    sheetState.set("normal");
    mapsOpen = false;
    descriptionOpen = false;
  });

  function mapsLinks(placePin: PlacePin) {
    const name = encodeURIComponent(
      [placePin.name, placePin.address].filter(Boolean).join(", ")
    );
    // OSM search (Nominatim) is weak on venue names: query by address only,
    // falling back to the pin coordinates when no address is set
    const address = encodeURIComponent(
      placePin.address || `${placePin.loc.lat},${placePin.loc.lon}`
    );
    return {
      google: `https://www.google.com/maps/search/?api=1&query=${name}`,
      osm: `https://www.openstreetmap.org/search?query=${address}`,
      waze: `https://www.waze.com/ul?ll=${placePin.loc.lat}%2C${placePin.loc.lon}&q=${name}`,
    };
  }
</script>

{#snippet mapChips(links: ReturnType<typeof mapsLinks>)}
  <a
    class="map-button map-button--osm"
    href={links.osm}
    target="_blank"
    rel="noopener noreferrer"
    aria-label="Ouvrir dans OpenStreetMap"
    title="Ouvrir dans OpenStreetMap"
  >
    <svg class="osm-icon" viewBox="0 0 24 24" aria-hidden="true">
      <path
        fill="#fff"
        d="M2.672 23.969c-.352-.089-.534-.234-1.471-1.168C.085 21.688.014 21.579.018 20.999c0-.645-.196-.414 3.368-3.986 3.6-3.608 3.415-3.451 4.064-3.449.302 0 .378.016.62.14l.277.14 1.744-1.744-.218-.343c-.425-.662-.825-1.629-1.006-2.429a7.657 7.657 0 0 1 1.479-6.44c2.49-3.12 6.959-3.812 10.26-1.588 1.812 1.218 2.99 3.099 3.328 5.314.07.467.07 1.579 0 2.074a7.554 7.554 0 0 1-2.205 4.402 6.712 6.712 0 0 1-1.943 1.401c-.959.483-1.775.71-2.881.803-1.573.131-3.32-.305-4.656-1.163l-.343-.218-1.744 1.744.14.28c.125.241.14.316.14.617.003.651.156.467-3.426 4.049-2.761 2.756-3.186 3.164-3.398 3.261-.271.125-.69.171-.945.106zM17.485 13.95a6.425 6.425 0 0 0 4.603-3.51c1.391-2.899.455-6.306-2.227-8.108-.638-.43-1.529-.794-2.367-.962-.581-.117-1.809-.104-2.414.025a6.593 6.593 0 0 0-2.452 1.064c-.444.315-1.177 1.048-1.487 1.487a6.384 6.384 0 0 0 .38 7.907 6.406 6.406 0 0 0 3.901 2.136c.509.078 1.542.058 2.065-.037zm-3.738 7.376a80.97 80.97 0 0 1-2.196-.651c-.025-.028 1.207-4.396 1.257-4.449.023-.026 4.242 1.152 4.414 1.236.062.026-.003.288-.525 2.102a398.513 398.513 0 0 0-.635 2.236c-.025.087-.069.156-.097.156-.028-.003-1.028-.287-2.219-.631zm2.912.524c0-.053 1.227-4.333 1.246-4.347.047-.034 4.324-1.23 4.341-1.211.019.019-1.199 4.337-1.23 4.36-.02.019-4.126 1.191-4.259 1.218-.054.011-.098 0-.098-.019z"
      />
    </svg>
  </a>
  <a
    class="map-button map-button--waze"
    href={links.waze}
    target="_blank"
    rel="noopener noreferrer"
    aria-label="Ouvrir dans Waze"
    title="Ouvrir dans Waze"
  >
    <svg class="waze-icon" viewBox="0 0 50 50" aria-hidden="true">
      <path
        fill="#fff"
        d="M27.5,2.674C21.319,2.674 15.556,5.451 11.667,10.382C8.958,13.854 7.5,18.16 7.5,22.535L7.5,26.215C7.5,27.812 6.875,29.34 5.833,30.451C5,31.285 3.958,31.91 2.847,32.188C3.264,33.229 4.236,34.826 5.972,36.563C7.431,38.09 9.167,39.34 11.042,40.243L11.042,40.174C12.222,38.368 14.167,37.326 16.319,37.326C16.736,37.326 17.083,37.396 17.5,37.465C20,37.951 21.944,39.896 22.431,42.326L27.569,42.326C32.917,42.326 37.986,40.104 41.667,36.493C47.361,30.799 49.097,22.257 45.972,14.896C42.847,7.465 35.625,2.674 27.5,2.674Z"
      />
      <path
        fill="#fff"
        d="M22.5,15.035C21.111,15.035 20,16.146 20,17.535C20,18.924 21.111,20.035 22.5,20.035C23.889,20.035 25,18.924 25,17.535C25,16.146 23.889,15.035 22.5,15.035Z"
      />
      <path
        fill="#fff"
        d="M22.083,24.965C21.181,24.965 20.556,25.868 20.972,26.701C22.639,30.174 26.111,32.396 30,32.396C33.889,32.396 37.361,30.174 39.028,26.701C39.375,25.868 38.819,24.965 37.917,24.965C37.431,24.965 37.014,25.243 36.806,25.66C35.556,28.229 32.917,29.896 30.069,29.896C27.153,29.896 24.514,28.229 23.333,25.66C23.056,25.243 22.639,24.965 22.083,24.965Z"
      />
    </svg>
  </a>
  <a
    class="map-button"
    href={links.google}
    target="_blank"
    rel="noopener noreferrer"
    aria-label="Ouvrir dans Google Maps"
    title="Ouvrir dans Google Maps"
  >
    <svg class="gmaps-icon" viewBox="0 0 92.3 132.3" aria-hidden="true">
      <path
        fill="#1a73e8"
        d="M60.2 2.2C55.8.8 51 0 46.1 0 32 0 19.3 6.4 10.8 16.5l21.8 18.3L60.2 2.2z"
      />
      <path
        fill="#ea4335"
        d="M10.8 16.5C4.1 24.5 0 34.9 0 46.1c0 8.7 1.7 15.7 4.6 22l28-33.3-21.8-18.3z"
      />
      <path
        fill="#4285f4"
        d="M46.2 28.5c9.8 0 17.7 7.9 17.7 17.7 0 4.3-1.6 8.3-4.2 11.4 0 0 13.9-16.6 27.5-32.7-5.6-10.8-15.3-19-27-22.7L32.6 34.8c3.3-3.8 8.1-6.3 13.6-6.3"
      />
      <path
        fill="#fbbc04"
        d="M46.2 63.8c-9.8 0-17.7-7.9-17.7-17.7 0-4.3 1.5-8.3 4.1-11.3l-28 33.3c4.8 10.6 12.8 19.2 21 29.9l34.1-40.5c-3.3 3.9-8.1 6.3-13.5 6.3"
      />
      <path
        fill="#34a853"
        d="M59.1 109.2c15.4-24.1 33.3-35 33.3-63 0-7.7-1.9-14.9-5.2-21.3L25.6 98c2.6 3.4 5.3 7.3 7.9 11.3 9.4 14.5 6.8 23.1 12.8 23.1s3.4-8.7 12.8-23.2"
      />
    </svg>
  </a>
  <button
    class="map-button maps-toggle"
    class:open={mapsOpen}
    onclick={() => (mapsOpen = !mapsOpen)}
    aria-label="Voir sur une carte"
    aria-expanded={mapsOpen}
    title="Voir sur une carte"
  >
    <svg
      class="chevron-icon"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M9 18l6-6-6-6" />
    </svg>
  </button>
{/snippet}

{#if place}
  <FloatingPanel
    compact
    withAnimation
    className="place-panel {theme.legacy ? 'legacy' : ''} {$sheetState ===
    'expanded'
      ? 'sheet-expanded'
      : ''} {$sheetState === 'peek' ? 'sheet-peeked' : ''}"
  >
    {#snippet chrome()}
      <button
        type="button"
        class="popup-close"
        onclick={onclose}
        aria-label="Fermer"
      >
        <CrossIcon size={16} />
      </button>
    {/snippet}
    <div class="popup-content" use:sheetDrag>
      <div class="popup-header">
        <div class="popup-meta">
          {#if KIND_LABELS[place.kind]}
            <span class="popup-kind">{KIND_LABELS[place.kind]}</span>
          {/if}
          {#if FAME_LABELS[place.fame]}
            <span class="fame-mention">{FAME_LABELS[place.fame]}</span>
          {/if}
        </div>
        <h2 class="location-title" title={place.name}>{place.name}</h2>
        {#if place.address || place.loc.city}
          <div class="location-address">
            {place.address || place.loc.city}
          </div>
        {/if}
        {#if place.description}
          {@const long = place.description.length > DESCRIPTION_PREVIEW}
          <p
            class="place-description"
            class:clamped={long && !descriptionOpen}
          >
            {place.description}
          </p>
          {#if long}
            <button
              type="button"
              class="description-toggle"
              onclick={() => (descriptionOpen = !descriptionOpen)}
            >
              {descriptionOpen ? "Réduire" : "Tout afficher"}
            </button>
          {/if}
        {/if}
        <div class="contact-row">
          {#if place.phone}
            <a class="contact-link" href="tel:{place.phone}">{place.phone}</a>
          {/if}
          {#if place.website}
            <a
              class="contact-link"
              href={place.website}
              target="_blank"
              rel="noopener noreferrer">Site web</a
            >
          {/if}
        </div>
        <div class="map-links">
          {@render mapChips(mapsLinks(place))}
        </div>
      </div>
    </div>
  </FloatingPanel>
{/if}

<style>
  /* Same swiss card skin as EventPopup: flat white, #111 hairline, no
     shadow — the map provides the separation */
  :global(.maplibregl-popup-content .floating-panel.place-panel) {
    background: #fff;
    backdrop-filter: none;
    -webkit-backdrop-filter: none;
    border: 1px solid #111;
    border-radius: 0;
    box-shadow: none;
    color: #111;
    width: min(calc(80vw - 82px), 300px);
  }

  .popup-content {
    padding: 17px;
  }

  .popup-close {
    display: none;
  }

  .popup-header {
    margin-bottom: 0;
  }

  .popup-meta {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin-bottom: 4px;
  }

  .popup-kind {
    font-size: 11px;
    font-weight: 700;
    color: #8e8e93;
    text-transform: uppercase;
    letter-spacing: 0.08em;
  }

  .fame-mention {
    font-size: 11px;
    font-weight: 700;
    color: #e30613;
    text-transform: uppercase;
    letter-spacing: 0.08em;
  }

  .location-title {
    font-size: 20px;
    font-weight: 700;
    color: #111;
    margin: 0 0 4px 0;
    line-height: 1.3;
    hyphens: auto;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .location-address {
    font-size: 11px;
    color: #111;
    margin-bottom: 4px;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    word-wrap: break-word;
    overflow-wrap: break-word;
  }

  .place-description {
    font-size: 12px;
    line-height: 1.5;
    color: #333;
    margin: 6px 0 0 0;
    white-space: pre-line;
  }

  .place-description.clamped {
    display: -webkit-box;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .description-toggle {
    display: block;
    padding: 0;
    margin: 4px 0 8px 0;
    border: none;
    background: none;
    font-size: 11px;
    font-weight: 700;
    color: #e30613;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    cursor: pointer;
  }

  .contact-row {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    margin-bottom: 10px;
  }

  .contact-link {
    font-size: 12px;
    font-weight: 600;
    color: #e30613;
    text-decoration: none;
  }

  .contact-link:hover {
    text-decoration: underline;
  }

  .map-links {
    display: flex;
    gap: 8px;
  }

  .map-button {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    border: 1px solid #111;
    border-radius: 0;
    background: #fff;
    box-shadow: none;
    color: #111;
    padding: 0;
    cursor: pointer;
    transition:
      transform 0.15s ease,
      box-shadow 0.15s ease;
  }

  .map-button:hover {
    transform: none;
    box-shadow: 2px 2px 0 #111;
  }

  .map-button:active {
    transform: translate(1px, 1px);
  }

  .map-button svg {
    display: block;
  }

  .map-button--osm {
    background: #111;
  }

  .map-button--waze {
    background: #e30613;
  }

  .maps-toggle {
    border: none;
  }

  .maps-toggle.open .chevron-icon {
    transform: rotate(90deg);
  }

  .chevron-icon {
    width: 14px;
    height: 14px;
    transition: transform 0.15s ease;
  }

  .gmaps-icon {
    width: 11px;
    height: 16px;
  }

  .osm-icon,
  .waze-icon {
    width: 16px;
    height: 16px;
  }

  /* Legacy theme: the historical frosted-glass look */
  :global(.maplibregl-popup-content .floating-panel.place-panel.legacy) {
    background: rgba(240, 240, 245, 0.7);
    backdrop-filter: blur(15px);
    -webkit-backdrop-filter: blur(15px);
    border: none;
    border-radius: 16px;
    box-shadow: 0 8px 32px rgba(0, 0, 0, 0.1);
    color: #4f4f4f;
  }

  :global(.place-panel.legacy) .popup-kind {
    color: inherit;
    text-transform: none;
    letter-spacing: normal;
    font-weight: 400;
    font-size: 13px;
  }

  :global(.place-panel.legacy) .fame-mention {
    text-transform: none;
    letter-spacing: normal;
    font-weight: 400;
    font-size: 13px;
  }

  :global(.place-panel.legacy) .location-title {
    color: #323232;
  }

  :global(.place-panel.legacy) .location-address {
    text-transform: none;
    letter-spacing: normal;
    color: #666;
    font-size: 13px;
  }

  :global(.place-panel.legacy) .description-toggle {
    text-transform: none;
    letter-spacing: normal;
    font-weight: 400;
    font-size: 13px;
  }

  :global(.place-panel.legacy) .map-button {
    border: none;
    border-radius: 50%;
    background: #fff;
    box-shadow:
      0 0 0 1px rgba(0, 0, 0, 0.06),
      0 1px 4px rgba(0, 0, 0, 0.12);
  }

  :global(.place-panel.legacy) .map-button:hover {
    transform: scale(1.1);
    box-shadow:
      0 0 0 1px rgba(0, 0, 0, 0.06),
      0 3px 10px rgba(0, 0, 0, 0.18);
  }

  :global(.place-panel.legacy) .map-button--osm {
    background: #2d3335;
  }

  :global(.place-panel.legacy) .map-button--waze {
    background: #33ccff;
  }

  :global(.place-panel.legacy) .contact-link {
    color: #007aff;
  }

  /* Bottom sheet on touch devices: same contract as EventPopup */
  @media (hover: none) and (pointer: coarse) {
    .popup-close {
      display: flex;
      align-items: center;
      justify-content: center;
      position: absolute;
      top: 12px;
      right: 12px;
      width: 36px;
      height: 36px;
      padding: 0;
      border: 1px solid #111;
      border-radius: 0;
      background-color: #fff;
      box-shadow: none;
      color: #111;
      cursor: pointer;
      z-index: 10;
    }

    :global(.maplibregl-popup-content .floating-panel.place-panel) {
      width: 100%;
      max-height: 95vh;
      max-height: 95dvh;
      will-change: transform;
      transition: border-radius 300ms cubic-bezier(0.32, 0.72, 0, 1);
      animation: none;
    }

    .popup-content {
      padding: 20px 17px calc(20px + env(safe-area-inset-bottom));
    }

    .popup-header {
      touch-action: none;
      padding-right: 56px;
    }
  }
</style>
