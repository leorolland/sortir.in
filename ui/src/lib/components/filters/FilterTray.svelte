<script lang="ts">
  import { kindFilters } from "$lib/stores/filters";
  import { CATEGORIES } from "$lib/utils/categories";
  import { parseDayString, toDayString } from "$lib/utils/dateUtils";
  import { kindLabel } from "$lib/utils/kinds";
  import { CITIES, type FilterState } from "./filter-state.svelte";

  let { state }: { state: FilterState } = $props();

  const editorLabel = {
    quoi: "Je cherche",
    quand: "Ça se passe",
    ou: "Quelque part",
  };

  function rank(index: number): string {
    return String(index + 1).padStart(2, "0");
  }
</script>

<svelte:window
  onkeydown={(event) => {
    if (event.key === "Escape") {
      state.pickedCategoryId = null;
      state.openEditor = null;
    }
  }}
/>

{#if state.openEditor}
  <div class="editor">
    <header class="editor-head">
      <span class="logo-mini">sortir<span class="logo-dot">.in</span></span>
    </header>

    <p class="prompt">{editorLabel[state.openEditor]}<span class="logo-dot">&nbsp;:</span></p>

    <div class="editor-list">
      {#if state.openEditor === "quoi"}
        {#if state.pickedCategory}
          <button type="button" class="back-btn" onclick={() => (state.pickedCategoryId = null)}>
            ← {state.pickedCategory.name}
          </button>
          {#each state.pickedCategory.kinds as kind, index}
            <button
              type="button"
              class="option"
              class:on={$kindFilters.length === 1 && $kindFilters[0] === kind}
              onclick={() => state.pickKind(kind)}
            >
              <span class="option-rank">{rank(index)}</span>
              {kindLabel(kind)}
            </button>
          {/each}
          <button
            type="button"
            class="option notice"
            class:on={state.isCategoryActive(state.pickedCategory!)}
            onclick={() => state.pickWholeCategory(state.pickedCategory!)}
          >
            Voir tout
          </button>
        {:else}
          {#each CATEGORIES as category, index}
            <button
              type="button"
              class="option"
              class:on={state.isCategoryActive(category)}
              onclick={() => state.pickCategory(category)}
            >
              <span class="option-rank">{rank(index)}</span>
              {category.name}
            </button>
          {/each}
          <button
            type="button"
            class="option notice"
            class:on={$kindFilters.length === 0}
            onclick={() => state.pickEverything()}
          >
            n'importe quoi
          </button>
        {/if}
      {:else if state.openEditor === "quand"}
        {#each state.rangeOptions as option, index}
          <button
            type="button"
            class="option"
            class:on={!state.dayMode && state.range === option.id}
            onclick={() => state.pickRange(option.id)}
          >
            <span class="option-rank">{rank(index)}</span>
            {option.label}
          </button>
        {/each}
        <button
          type="button"
          class="option"
          class:on={state.dayMode}
          onclick={() => {
            state.dayMode = true;
            if (!state.pickedDay) state.pickedDay = parseDayString(state.todayString);
          }}
        >
          <span class="option-rank">{rank(state.rangeOptions.length)}</span>
          Une date
        </button>
        {#if state.dayMode}
          <input
            class="field-input"
            type="date"
            min={state.todayString}
            max={state.maxDayString}
            value={state.pickedDay ? toDayString(state.pickedDay) : state.todayString}
            oninput={(event) => {
              const parsed = parseDayString((event.target as HTMLInputElement).value);
              if (parsed) state.pickDay(parsed);
            }}
          />
          <button type="button" class="option notice" onclick={() => state.pickDay(null)}>
            Effacer la date
          </button>
        {/if}
      {:else}
        <button
          type="button"
          class="option"
          class:on={state.where.type === "around"}
          onclick={() => state.locate()}
        >
          <span class="option-rank">{rank(0)}</span>
          Près de chez moi
        </button>
        <button
          type="button"
          class="option"
          class:on={state.where.type === "france"}
          onclick={() => state.pickFrance()}
        >
          <span class="option-rank">{rank(1)}</span>
          France entière
        </button>
        {#each CITIES as city, index}
          <button
            type="button"
            class="option"
            class:on={state.where.type === "city" && state.where.name === city.name}
            onclick={() => state.pickCity(city)}
          >
            <span class="option-rank">{rank(index + 2)}</span>
            {city.name}
          </button>
        {/each}
        {#if state.locateError}
          <p class="error-note">{state.locateError}</p>
        {/if}
      {/if}
    </div>

    <button
      type="button"
      class="close-btn"
      onclick={() => {
        state.pickedCategoryId = null;
        state.openEditor = null;
      }}
    >
      ← Fermer
    </button>
  </div>
{:else}
  <div class="sheet">
    <button type="button" class="entry" onclick={() => state.toggleEditor("quoi")}>
      <span class="rank">01</span>
      <span class="core">
        <span class="tag">Je cherche</span>
        <span class="value">{state.whatPhrase}</span>
      </span>
      <span class="toggle" aria-hidden="true">+</span>
    </button>
    <button type="button" class="entry" onclick={() => state.toggleEditor("quand")}>
      <span class="rank">02</span>
      <span class="core">
        <span class="tag">Ça se passe</span>
        <span class="value">{state.whenPhrase}</span>
      </span>
      <span class="toggle" aria-hidden="true">+</span>
    </button>
    <button type="button" class="entry" onclick={() => state.toggleEditor("ou")}>
      <span class="rank">03</span>
      <span class="core">
        <span class="tag">Quelque part</span>
        <span class="value">{state.wherePhrase}</span>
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

  .logo-mini {
    font-size: 20px;
    font-weight: 900;
    letter-spacing: -0.03em;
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

  .error-note {
    margin: 12px 0;
    font-size: 13px;
    font-weight: 700;
    color: #e30613;
  }

  .close-btn {
    border: none;
    border-radius: 0;
    background: none;
    align-self: flex-start;
    margin-top: 24px;
    padding: 0;
    font-family: inherit;
    font-size: 13px;
    font-weight: 700;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: #777;
    cursor: pointer;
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
     scales buttons on :active — neutralize both on this page's controls */
  .entry:active,
  .option:active,
  .back-btn:active,
  .close-btn:active {
    transform: none;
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
