<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import type { EventsResponse } from "#lib/pocketbase/generated-types";
  import { kindFilters } from "#lib/stores/filters";
  import { eventsStore } from "#lib/stores/events";
  import { getRelativeTimeDisplay } from "#lib/utils/dateUtils";
  import { kindLabel } from "#lib/utils/kinds";
  import { shortPlaceTitle } from "#lib/utils/placeTitle";

  type SidebarEvent = EventsResponse & {
    timeInfo: { status: string; display: string };
  };

  let {
    onEventClick,
    collapsed = $bindable(false),
  }: {
    onEventClick: (event: EventsResponse) => void;
    /** Bindable: the owner (MapView) folds the panel when a pin is focused */
    collapsed: boolean;
  } = $props();

  // $state, not a plain let: this component is runes mode, and a plain
  // variable reassigned from the store callback would never invalidate the
  // derived pipeline below (the old MapSidebar ran in legacy mode, where
  // top-level lets were still reactive)
  let events = $state<EventsResponse[]>([]);
  let unsubscribe: () => void;

  // Subscribe to events store
  onMount(() => {
    unsubscribe = eventsStore.subscribeEventsForBounds((value) => {
      events = value;
    });
  });

  onDestroy(() => {
    if (unsubscribe) unsubscribe();
  });

  // Same pipeline as MapSidebar: precompute time info once per event, then
  // drop terminated events and unlabeled unknown kinds, and sort by soonest
  // begin (PocketBase dates sort lexicographically). Movies stay: "Film" is
  // a proper label and often the only thing an area has.
  const sidebarEvents = $derived(
    events
      .map((event) => ({
        ...event,
        timeInfo: getRelativeTimeDisplay(event.begin, event.end),
      }))
      .filter((event) => event.timeInfo.status !== "Terminé")
      .filter((event) => event.kind !== "unknown")
      .sort((a, b) => a.begin.localeCompare(b.begin))
  );

  // Group events by kind
  const groupedEvents = $derived(
    sidebarEvents.reduce(
      (acc, event) => {
        acc[event.kind] = [...(acc[event.kind] || []), event];
        return acc;
      },
      {} as Record<string, SidebarEvent[]>
    )
  );

  const kinds = $derived(Object.keys(groupedEvents));

  // The panel always offers something to open: active-category groups
  // first, and when the area has none of them, every kind in sight —
  // flagged so the list says so instead of pretending nothing is there
  const visibleGroups = $derived.by(() => {
    if ($kindFilters.length === 0) return groupedEvents;
    const active = Object.fromEntries(
      Object.entries(groupedEvents).filter(([kind]) =>
        $kindFilters.includes(kind)
      )
    );
    return Object.keys(active).length > 0 ? active : groupedEvents;
  });

  const showingOtherKinds = $derived(
    $kindFilters.length > 0 &&
      Object.keys(visibleGroups).length > 0 &&
      Object.keys(visibleGroups).every((kind) => !$kindFilters.includes(kind))
  );

  function timeLabel(event: SidebarEvent): string {
    return event.timeInfo.status === "En cours"
      ? "En cours"
      : event.timeInfo.display;
  }

  // Collapse/expand only moves the panel itself: the map camera is left
  // untouched, so no moveend (and no pins/suggestions refetch) fires.
  function toggleCollapsed() {
    collapsed = !collapsed;
  }
</script>

<!-- DOCK_TOP (56px) mirrors the bar height in SwissChrome -->
<div class="dock">
  {#if collapsed}
    <button
      type="button"
      class="tab"
      onclick={toggleCollapsed}
      aria-label="Ouvrir les suggestions"
    >
      <svg class="star" viewBox="0 0 24 24" aria-hidden="true">
        <path
          d="M12 2 L14.4 9.6 L22 12 L14.4 14.4 L12 22 L9.6 14.4 L2 12 L9.6 9.6 Z"
          fill="#fff"
        />
      </svg>
    </button>
  {:else}
    <aside class="panel">
      <header class="head">
        <span class="head-label">Suggestions</span>
        <span class="head-count">{sidebarEvents.length}</span>
        <button
          type="button"
          class="fold"
          onclick={toggleCollapsed}
          aria-label="Fermer les suggestions"
        >
          <span class="cross" aria-hidden="true"></span>
        </button>
      </header>
      <div class="list">
        {#if kinds.length > 0}
          {#if showingOtherKinds}
            <p class="fallback-note">
              Aucune sortie de la catégorie ici — autres sorties&nbsp;:
            </p>
          {/if}
          {#each Object.keys(visibleGroups) as kind (kind)}
            <h3 class="kind-head">
              <span class="kind-bullet" aria-hidden="true"></span>
              {kindLabel(kind)}
              <span class="kind-count">{visibleGroups[kind].length}</span>
            </h3>
            {#each visibleGroups[kind] as event (event.id)}
              <button
                type="button"
                class="row"
                onclick={() => onEventClick(event)}
              >
                <span
                  class="row-time"
                  class:ongoing={event.timeInfo.status === "En cours"}
                >
                  {timeLabel(event)}
                </span>
                <span class="row-body">
                  <span class="row-name">{event.name}</span>
                  {#if event.place}
                    <span class="row-place">
                      {shortPlaceTitle(event.place)}
                    </span>
                  {/if}
                </span>
              </button>
            {/each}
          {/each}
        {:else}
          <p class="empty">Aucune suggestion dans cette zone</p>
        {/if}
      </div>
    </aside>
  {/if}
</div>

<style>
  .dock {
    position: fixed;
    top: 56px; /* DOCK_TOP: keep in sync with SwissChrome's bar height */
    left: 0;
    bottom: 0;
    z-index: 990; /* under the SwissChrome bar + filter panel */
    display: flex;
    align-items: flex-start;
    pointer-events: none;
  }

  /* Collapsed state: a black print tab hanging off the left edge */
  .tab {
    pointer-events: auto;
    width: 36px;
    height: 36px;
    margin: 10px 0 0 10px;
    box-sizing: border-box;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0;
    background: #111;
    border: 2px solid #fff;
    border-radius: 0;
    cursor: pointer;
  }

  /* Four-point star: the "suggestions" mark, crisp at tab size */
  .star {
    display: block;
    width: 18px;
    height: 18px;
  }

  /* Expanded panel: white sheet ruled to the edges */
  .panel {
    pointer-events: auto;
    width: min(360px, calc(100vw - 24px));
    max-height: calc(100% - 24px);
    margin: 12px 0 12px 12px; /* lets the hard shadow read against the map */
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    background: #fff;
    border-right: 2px solid #111;
    border-bottom: 2px solid #111;
    box-shadow: 4px 4px 0 #111;
    overflow: hidden;
  }

  .head {
    display: flex;
    align-items: baseline;
    gap: 12px;
    padding: 12px 16px;
    border-bottom: 2px solid #111;
    flex-shrink: 0;
    box-sizing: border-box;
  }

  .head-label {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.24em;
    text-transform: uppercase;
    color: #111;
  }

  .head-count {
    font-size: 34px;
    font-weight: 900;
    letter-spacing: -0.04em;
    line-height: 0.9;
    color: #e30613;
    font-variant-numeric: tabular-nums;
  }

  .fold {
    margin-left: auto;
    align-self: center;
    width: 28px;
    height: 28px;
    flex-shrink: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0;
    background: #111;
    border: none;
    border-radius: 0;
    cursor: pointer;
  }

  /* Close cross from two crossed bars, centered by flex */
  .cross {
    position: relative;
    width: 12px;
    height: 2px;
    background: #fff;
    transform: rotate(45deg);
  }

  .cross::before {
    content: "";
    position: absolute;
    left: 0;
    top: 0;
    width: 12px;
    height: 2px;
    background: #fff;
    transform: rotate(90deg);
  }

  .list {
    flex: 1;
    overflow-y: auto;
    scrollbar-width: none; /* Firefox */
    -ms-overflow-style: none; /* IE and Edge */
  }

  .list::-webkit-scrollbar {
    display: none; /* Chrome, Safari and Opera */
  }

  /* Kind groups: 2px rule opens the group, red square marks the label */
  .kind-head {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    padding: 12px 16px 8px;
    border-top: 2px solid #111;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.18em;
    text-transform: uppercase;
    color: #111;
  }

  .kind-head:first-child {
    border-top: none;
  }

  .kind-bullet {
    width: 8px;
    height: 8px;
    flex-shrink: 0;
    background: #e30613;
  }

  .kind-count {
    margin-left: auto;
    color: #e30613;
    font-variant-numeric: tabular-nums;
  }

  /* Timetable row: tabular hour column, bold title, venue underneath */
  .row {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 12px;
    align-items: baseline;
    width: 100%;
    padding: 10px 16px;
    box-sizing: border-box;
    appearance: none;
    background: #fff;
    border: none;
    border-bottom: 1px solid #111;
    border-radius: 0;
    margin: 0;
    font-family: inherit;
    font-size: 13px;
    color: #111;
    text-align: left;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
  }

  .row:hover {
    background: #f2f2f2;
  }

  .row:hover .row-name {
    color: #e30613;
  }

  .row-time {
    font-weight: 900;
    font-size: 12px;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  .row-time.ongoing {
    color: #e30613;
  }

  .row-body {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .row-name {
    font-weight: 700;
    font-size: 13px;
    line-height: 1.3;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .row-place {
    font-size: 11px;
    color: #111;
    opacity: 0.6;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .empty {
    margin: 0;
    padding: 20px 16px;
    font-size: 12px;
    font-weight: 500;
    color: #111;
    opacity: 0.6;
  }

  .fallback-note {
    margin: 0;
    padding: 12px 16px 4px;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.18em;
    text-transform: uppercase;
    color: #e30613;
  }

  .row:focus-visible,
  .tab:focus-visible,
  .fold:focus-visible {
    outline: 3px solid #e30613;
    outline-offset: 2px;
  }
</style>
