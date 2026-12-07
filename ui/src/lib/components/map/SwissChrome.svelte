<script lang="ts">
  import FilterTray from "#lib/components/filters/FilterTray.svelte";
  import type { FilterState } from "#lib/components/filters/filter-state.svelte";
  import type { EventsResponse } from "#lib/pocketbase/generated-types";
  import SwissSidebar from "./SwissSidebar.svelte";

  let {
    filters,
    sidebarCollapsed = $bindable(false),
    onEventClick,
  }: {
    filters: FilterState;
    /** Bindable through to the suggestions panel */
    sidebarCollapsed: boolean;
    onEventClick: (event: EventsResponse) => void;
  } = $props();

  let open = $state(false);
  let chromeEl: HTMLElement | undefined;

  function toggleOpen() {
    open = !open;
  }

  // Interacting anywhere outside the chrome (map pan, pin click, sidebar,
  // geolocate) folds the search back. The full-page editor lives inside the
  // chrome element, so picking a filter never triggers the fold.
  function handlePointerDown(event: PointerEvent) {
    if (!open) return;
    if (
      chromeEl &&
      event.target instanceof Node &&
      !chromeEl.contains(event.target)
    ) {
      open = false;
    }
  }

  // Escape dismisses progressively: an open editor first (FilterTray's own
  // handler), then the folded panel itself.
  function handleKeydown(event: KeyboardEvent) {
    if (event.key === "Escape" && open && filters.openEditor === null)
      open = false;
  }

  // The bar is click-through convenience; the real control is the toggle
  // button (tab order, keyboard, aria all live there)
  function barKeydown(event: KeyboardEvent) {
    if (event.key === "Enter" || event.key === " ") toggleOpen();
  }
</script>

<svelte:window onpointerdown={handlePointerDown} onkeydown={handleKeydown} />

<header class="chrome" bind:this={chromeEl}>
  <!-- BAR_HEIGHT (56px) is mirrored in SwissSidebar's dock top offset -->
  <div
    class="bar"
    role="button"
    tabindex="0"
    aria-expanded={open}
    aria-label={open ? "Fermer les filtres" : "Ouvrir les filtres"}
    onclick={toggleOpen}
    onkeydown={barKeydown}
  >
    <a
      class="mark"
      href={filters.landingUrl}
      aria-label="Retour à l'accueil avec ces filtres"
      onclick={(event) => event.stopPropagation()}
    >
      <svg viewBox="0 0 512 512" aria-hidden="true">
        <rect width="512" height="512" fill="#e30613" />
        <path d="M0 96 L316 256 L0 416 Z" fill="#fff" />
      </svg>
    </a>
    <span class="summary">
      {filters.whatPhrase} · {filters.whenPhrase}
    </span>
  </div>

  {#if open}
    <div class="panel">
      <FilterTray {filters} onPicked={() => (open = false)} />
    </div>
  {/if}
</header>

<SwissSidebar bind:collapsed={sidebarCollapsed} {onEventClick} />

<style>
  .chrome {
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    z-index: 1000;
  }

  .bar {
    display: flex;
    align-items: center;
    gap: 14px;
    height: 56px;
    box-sizing: border-box;
    padding: 0 0 0 16px;
    background: #fff;
    border-bottom: 2px solid #111;
    cursor: pointer;
    user-select: none;
    -webkit-tap-highlight-color: transparent;
  }

  /* Logo mark only: the square shares the bar's optical band */
  .mark {
    display: flex;
    width: 18px;
    height: 18px;
    flex-shrink: 0;
  }

  .mark svg {
    display: block;
    width: 100%;
    height: 100%;
  }

  .summary {
    flex: 1;
    min-width: 0;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.18em;
    text-transform: uppercase;
    color: #111;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .bar:focus-visible {
    outline: 3px solid #e30613;
    outline-offset: -3px;
  }

  /* Drop-down editor sheet: full width under the bar, hard poster shadow */
  .panel {
    background: #fff;
    border-bottom: 2px solid #111;
    box-shadow: 4px 4px 0 #111;
    max-height: 60vh;
    overflow-y: auto;
  }
</style>
