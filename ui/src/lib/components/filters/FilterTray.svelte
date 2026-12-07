<script lang="ts">
  import { kindFilters } from "#lib/stores/filters";
  import { CATEGORIES } from "#lib/utils/categories";
  import { parseDayString, toDayString } from "#lib/utils/dateUtils";
  import { searchCities, type CityResult } from "#lib/utils/geocode";
  import { kindLabel, kindPhrase } from "#lib/utils/kinds";
  import { untrack } from "svelte";
  import { AROUND_RADIUS_KM, type FilterState } from "./filter-state.svelte";

  let {
    filters,
    // called after a city pick — surfaces that host the tray can fold
    // themselves to reveal what the filter acts on
    onPicked,
    // plays the quoi demo on the landing: three random phrases flash in
    // the value slot to hint that the field is editable
    demo = false,
  }: { filters: FilterState; onPicked?: () => void; demo?: boolean } = $props();

  // The demo is a visual fake: the real phrase stays authoritative, the
  // results never move, and any interaction with the sheet kills it. It
  // only runs in the browser (hydration), so the prerendered HTML keeps
  // the default value for crawlers.
  let demoPhrase = $state<string | null>(null);
  let demoTimers: ReturnType<typeof setTimeout>[] = [];

  function stopDemo() {
    for (const timer of demoTimers) clearTimeout(timer);
    demoTimers = [];
    demoPhrase = null;
  }

  // Demo pacing: 5 flashes at 720ms, the last one holds a moment before
  // the real phrase returns — ~4.7s in total
  const DEMO_STEPS = 5;
  const DEMO_STEP_MS = 720;
  const DEMO_HOLD_MS = 1100;

  $effect(() => {
    if (!demo) return;
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    // A parametrized URL (?quoi=…) is a deep link, and restored filters are
    // a returning visit — both are past the demo's point
    const params = new URLSearchParams(untrack(() => location.search));
    const touched = [
      "quoi",
      "quand",
      "ou",
      "range",
      "date",
      "day",
      "pin",
      "lat",
      "lng",
      "z",
    ].some((param) => params.has(param));
    if (touched || !untrack(() => filters.pristine)) return;
    // untrack: a later phrase change (a real pick) must not replay the demo
    const current = untrack(() => filters.whatPhrase);
    // The pool shows concrete kind choices in the exact phrase the value
    // displays ("un concert"); category labels and the phrase already on
    // display are excluded
    const kindPhrases = [
      ...new Set(CATEGORIES.flatMap((category) => category.kinds)),
    ].map((kind) => kindPhrase(kind));
    const pool = kindPhrases.filter((phrase) => phrase !== current);
    const picks: string[] = [];
    while (picks.length < DEMO_STEPS - 1 && pool.length > 0) {
      const index = Math.floor(Math.random() * pool.length);
      picks.push(...pool.splice(index, 1));
    }
    // "n'importe quoi" always closes the demo: the "everything" option is
    // the broadest invitation before the real phrase returns
    picks.push("n'importe quoi");
    for (const [step, phrase] of picks.entries()) {
      demoTimers.push(
        setTimeout(() => (demoPhrase = phrase), step * DEMO_STEP_MS)
      );
    }
    demoTimers.push(
      setTimeout(
        () => (demoPhrase = null),
        picks.length * DEMO_STEP_MS + DEMO_HOLD_MS
      )
    );
    return () => stopDemo();
  });

  const editorLabel = {
    quoi: "Je cherche",
    quand: "Ça se passe",
    ou: "Quelque part",
  };

  function rank(index: number): string {
    return String(index + 1).padStart(2, "0");
  }

  function focusOnMount(node: HTMLElement) {
    node.focus();
  }

  let query = $state("");
  let results = $state<CityResult[]>([]);
  let searching = $state(false);
  let searchRun = 0;

  // Debounced full-text city search; the run counter discards stale
  // responses landing after a newer query
  $effect(() => {
    const trimmed = query.trim();
    searchRun += 1;
    const run = searchRun;
    if (trimmed === "") {
      results = [];
      searching = false;
      return;
    }
    searching = true;
    const timer = setTimeout(async () => {
      const near = filters.viewing
        ? { lat: filters.viewing.lat, lon: filters.viewing.lon }
        : undefined;
      const found = await searchCities(trimmed, { near });
      if (run !== searchRun) return;
      results = found;
      searching = false;
    }, 250);
    return () => clearTimeout(timer);
  });

  function pickResult(city: CityResult) {
    filters.pickCity({
      name: city.name,
      lat: city.lat,
      lon: city.lon,
      radius: AROUND_RADIUS_KM,
    });
    onPicked?.();
  }

  // Arrow navigation inside the editors: up/down move focus across the
  // visible options (wrapping at both ends), Enter activates natively.
  // The date field keeps its native arrow behavior (day stepping).
  function onKeydown(event: KeyboardEvent) {
    if (event.key === "Escape") {
      filters.pickedCategoryId = null;
      filters.openEditor = null;
      return;
    }
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;

    const target = event.target as HTMLElement | null;
    if (target instanceof HTMLInputElement && target.type === "date") return;
    const list = target?.closest(".editor-list");
    if (!list || !target) return;

    const items = Array.from(
      list.querySelectorAll<HTMLElement>("button, input[type='text']")
    );
    const index = items.indexOf(target);
    if (index === -1) return;

    event.preventDefault();
    const next = event.key === "ArrowDown" ? index + 1 : index - 1;
    items[(next + items.length) % items.length].focus();
  }
</script>

<svelte:window onkeydown={onKeydown} />

{#if filters.openEditor}
  <div class="editor">
    <header class="editor-head">
      <button
        type="button"
        class="close-btn"
        onclick={() => {
          filters.pickedCategoryId = null;
          filters.openEditor = null;
        }}
      >
        <svg class="close-x" aria-hidden="true" viewBox="0 0 16 16" fill="none">
          <path
            d="M3 3l10 10M13 3L3 13"
            stroke="currentColor"
            stroke-width="2.4"
            stroke-linecap="round"
          />
        </svg>
        Fermer
      </button>
    </header>

    <p class="prompt">
      {editorLabel[filters.openEditor]}<span class="logo-dot">&nbsp;:</span>
    </p>

    <div class="editor-list">
      {#if filters.openEditor === "quoi"}
        {#if filters.pickedCategory}
          <button
            type="button"
            class="back-btn"
            onclick={() => (filters.pickedCategoryId = null)}
          >
            ← {filters.pickedCategory.name}
          </button>
          {#each filters.pickedCategory.kinds as kind, index}
            <button
              type="button"
              class="option"
              class:on={$kindFilters.length === 1 && $kindFilters[0] === kind}
              onclick={() => filters.pickKind(kind)}
            >
              <span class="option-rank">{rank(index)}</span>
              {kindLabel(kind)}
            </button>
          {/each}
          <button
            type="button"
            class="option notice"
            class:on={filters.isCategoryActive(filters.pickedCategory!)}
            onclick={() => filters.pickWholeCategory(filters.pickedCategory!)}
          >
            Voir tout
          </button>
        {:else}
          {#each CATEGORIES as category, index}
            <button
              type="button"
              class="option"
              class:on={filters.isCategoryActive(category)}
              onclick={() => filters.pickCategory(category)}
            >
              <span class="option-rank">{rank(index)}</span>
              {category.name}
            </button>
          {/each}
          <button
            type="button"
            class="option notice"
            class:on={$kindFilters.length === 0}
            onclick={() => filters.pickEverything()}
          >
            n'importe quoi
          </button>
        {/if}
      {:else if filters.openEditor === "quand"}
        {#each filters.rangeOptions as option, index}
          <button
            type="button"
            class="option"
            class:on={!filters.dayMode && filters.range === option.id}
            onclick={() => filters.pickRange(option.id)}
          >
            <span class="option-rank">{rank(index)}</span>
            {option.label}
          </button>
        {/each}
        <button
          type="button"
          class="option"
          class:on={filters.dayMode}
          onclick={() => {
            filters.dayMode = true;
            if (!filters.pickedDay)
              filters.pickedDay = parseDayString(filters.todayString);
          }}
        >
          <span class="option-rank">{rank(filters.rangeOptions.length)}</span>
          Une date
        </button>
        {#if filters.dayMode}
          <input
            class="field-input"
            type="date"
            min={filters.todayString}
            max={filters.maxDayString}
            value={filters.pickedDay
              ? toDayString(filters.pickedDay)
              : filters.todayString}
            oninput={(event) => {
              const parsed = parseDayString(
                (event.target as HTMLInputElement).value
              );
              if (parsed) filters.pickDay(parsed);
            }}
          />
          <button
            type="button"
            class="option notice"
            onclick={() => filters.pickDay(null)}
          >
            Effacer la date
          </button>
        {/if}
      {:else}
        <input
          class="field-input"
          type="text"
          aria-label="Rechercher une ville"
          placeholder="Paris, Rennes, Genève…"
          bind:value={query}
          use:focusOnMount
          onkeydown={(event) => {
            if (event.key === "Enter" && results.length > 0) {
              pickResult(results[0]);
            }
          }}
        />
        <button
          type="button"
          class="option notice"
          class:on={filters.where.type === "around"}
          onclick={() => filters.locate(onPicked)}
        >
          {filters.locating ? "Localisation…" : "Utiliser ma localisation"}
        </button>
        {#if filters.locateError}
          <p class="search-note error">{filters.locateError}</p>
        {/if}
        {#if searching}
          <p class="search-note">Recherche…</p>
        {:else if query.trim() === ""}
          <p class="search-note">Villes, bourgs et villages d'Europe</p>
        {:else if results.length === 0}
          <p class="search-note">Aucune ville trouvée</p>
        {/if}
        {#each results as city, index}
          <button type="button" class="option" onclick={() => pickResult(city)}>
            <span class="option-rank">{rank(index)}</span>
            {city.name}
            <span class="option-sub">
              {city.admin ? `${city.admin} · ` : ""}{city.country}
            </span>
          </button>
        {/each}
      {/if}
    </div>
  </div>
{:else}
  <div class="sheet">
    <button
      type="button"
      class="entry entry-quoi"
      onpointerdown={stopDemo}
      onfocusin={stopDemo}
      onkeydown={stopDemo}
      onclick={() => filters.toggleEditor("quoi")}
    >
      <span class="rank">01</span>
      <span class="core">
        <span class="tag">Je cherche</span>
        <span class="value">{demoPhrase ?? filters.whatPhrase}</span>
      </span>
      <span class="toggle" aria-hidden="true">+</span>
    </button>
    <button
      type="button"
      class="entry"
      onpointerdown={stopDemo}
      onfocusin={stopDemo}
      onkeydown={stopDemo}
      onclick={() => filters.toggleEditor("quand")}
    >
      <span class="rank">02</span>
      <span class="core">
        <span class="tag">Ça se passe</span>
        <span class="value">{filters.whenPhrase}</span>
      </span>
      <span class="toggle" aria-hidden="true">+</span>
    </button>
    <button
      type="button"
      class="entry"
      onpointerdown={stopDemo}
      onfocusin={stopDemo}
      onkeydown={stopDemo}
      onclick={() => filters.toggleEditor("ou")}
    >
      <span class="rank">03</span>
      <span class="core">
        <span class="tag">Quelque part</span>
        <span class="value">{filters.wherePhrase}</span>
      </span>
      <span class="toggle" aria-hidden="true">+</span>
    </button>
  </div>
{/if}

<style>
  /* TLD treatment (Logo Lava "subtle" rule): same size as the name, a
     lighter weight and the accent color — the suffix stays part of the
     name, hierarchy comes from weight alone */
  .logo-dot {
    color: #e30613;
    font-weight: 500;
  }

  .sheet {
    border-top: 2px solid #111;
    padding-top: 20px;
    background: #fff;
  }

  .entry {
    display: flex;
    align-items: center;
    gap: 20px;
    width: 100%;
    border: none;
    border-radius: 0;
    border-top: 1px solid #dcdcd7;
    background: #fff;
    padding: 16px clamp(16px, 2.4vw, 24px);
    font-family: inherit;
    text-align: left;
    color: #111;
    cursor: pointer;
    transition: background-color 100ms ease;
  }

  .entry:first-child {
    border-top: none;
  }

  .entry:hover {
    background: #f2f2f2;
  }

  .rank {
    font-size: 11px;
    font-weight: 900;
    font-variant-numeric: tabular-nums;
    color: #999;
    flex-shrink: 0;
  }

  .core {
    display: flex;
    flex-direction: column;
    gap: 3px;
    flex: 1;
    min-width: 0;
  }

  .tag {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.24em;
    text-transform: uppercase;
    color: #999;
  }

  .value {
    font-size: clamp(1.25rem, 2.6vw, 1.7rem);
    font-weight: 800;
    letter-spacing: -0.02em;
    line-height: 1.2;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* The quoi value reads as a sentence fragment ("un concert",
     "arts/événementiel") — lowercase even when the phrase comes from a
     capitalized category label */
  .entry-quoi .value {
    text-transform: lowercase;
  }

  .toggle {
    font-size: 24px;
    font-weight: 900;
    line-height: 1;
    color: #e30613;
    flex-shrink: 0;
  }

  /* Full-page chooser: nothing but the options */
  .editor {
    min-height: 100dvh;
    display: flex;
    flex-direction: column;
    background: #fff;
    color: #111;
    padding: 32px clamp(24px, 5vw, 64px) 24px;
  }

  .editor-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 16px;
    border-bottom: 3px solid #111;
    padding-bottom: 16px;
  }

  .prompt {
    margin: 40px 0 8px;
    font-size: clamp(2rem, 5.5vw, 3.2rem);
    font-weight: 900;
    letter-spacing: -0.03em;
    line-height: 1.05;
  }

  .editor-list {
    flex: 1;
    display: flex;
    flex-direction: column;
    padding: 16px 0;
  }

  .option {
    display: flex;
    align-items: baseline;
    gap: clamp(16px, 3vw, 32px);
    width: 100%;
    border: none;
    border-radius: 0;
    border-bottom: 1px solid #ebebe8;
    background: none;
    padding: clamp(14px, 2.4vw, 20px) 0;
    font-family: inherit;
    font-size: clamp(1.3rem, 3vw, 2rem);
    font-weight: 800;
    letter-spacing: -0.02em;
    text-align: left;
    color: #111;
    cursor: pointer;
    transition: color 100ms ease;
  }

  .option:hover {
    color: #e30613;
  }

  .option.on {
    color: #e30613;
  }

  .option.on::after {
    content: "";
    width: 12px;
    height: 12px;
    background: #e30613;
    margin-left: auto;
    align-self: center;
  }

  .option-rank {
    font-size: 11px;
    font-weight: 900;
    font-variant-numeric: tabular-nums;
    color: #999;
    min-width: 2.4ch;
  }

  .option.notice {
    font-size: clamp(1rem, 2vw, 1.3rem);
    font-weight: 500;
    color: #777;
  }

  .back-btn {
    border: none;
    border-radius: 0;
    background: none;
    align-self: flex-start;
    margin: 8px 0 8px;
    padding: 0;
    font-family: inherit;
    font-size: 13px;
    font-weight: 700;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: #777;
    cursor: pointer;
  }

  .back-btn:hover {
    color: #e30613;
  }

  .field-input {
    margin: 8px 0 16px;
    align-self: stretch;
    border: none;
    border-bottom: 3px solid #111;
    border-radius: 0;
    background: none;
    font-family: inherit;
    font-size: 16px;
    font-weight: 700;
    padding: 8px 0;
  }

  .search-note {
    margin: 12px 0;
    font-size: 14px;
    font-weight: 500;
    color: #999;
  }

  .search-note.error {
    color: #e30613;
  }

  .option-sub {
    font-size: 12px;
    font-weight: 500;
    letter-spacing: 0;
    color: #999;
  }

  .close-btn {
    border: none;
    border-radius: 0;
    background: none;
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 0;
    font-family: inherit;
    font-size: 13px;
    font-weight: 700;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: #777;
    cursor: pointer;
  }

  .close-x {
    width: 12px;
    height: 12px;
  }

  .close-btn:hover {
    color: #111;
  }

  /* Mouse focus stays silent; only keyboard focus gets the visible ring */
  :where(button, input):focus {
    outline: none;
  }

  /* Kill every native interaction extra: UA press-shift, focus rings, tap
     flash, link drag ghosts, accidental text selection */
  :where(button) {
    appearance: none;
    -webkit-appearance: none;
    -webkit-tap-highlight-color: transparent;
    -webkit-user-drag: none;
    user-select: none;
  }

  button::-moz-focus-inner {
    border: none;
    padding: 0;
  }

  .field-input::-webkit-datetime-edit,
  .field-input::-webkit-datetime-edit-month-field:focus,
  .field-input::-webkit-datetime-edit-day-field:focus,
  .field-input::-webkit-datetime-edit-year-field:focus {
    background: none;
  }

  .field-input::-webkit-datetime-edit-month-field:focus,
  .field-input::-webkit-datetime-edit-day-field:focus,
  .field-input::-webkit-datetime-edit-year-field:focus {
    color: #111;
  }

  /* water.css dips every button 2px on :active; presses here stay put —
     feedback comes from color, not movement */
  button:active {
    transform: none;
  }

  /* water.css draws its focus glow as a blue box-shadow and water_extras
     scales buttons on :active — neutralize both on this page's controls.
     The text/date fields keep their paper ink: focus feedback comes from
     the red outline in the :focus-visible rules below */
  .entry:active,
  .option:active,
  .back-btn:active,
  .close-btn:active {
    transform: none;
    box-shadow: none;
  }

  .field-input:focus {
    box-shadow: none;
  }

  .entry:focus,
  .entry:focus-visible,
  .option:focus,
  .option:focus-visible,
  .back-btn:focus,
  .back-btn:focus-visible,
  .close-btn:focus,
  .close-btn:focus-visible {
    box-shadow: none;
  }

  .entry:focus-visible,
  .option:focus-visible,
  .field-input:focus-visible,
  .back-btn:focus-visible,
  .close-btn:focus-visible {
    outline: 3px solid #e30613;
    outline-offset: 2px;
  }
</style>
