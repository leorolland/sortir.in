<script lang="ts">
  import FilterTray from "#lib/components/filters/FilterTray.svelte";
  import { kindFilters } from "#lib/stores/filters";
  import { KIND_LABELS, kindLabel } from "#lib/utils/kinds";
  import { DateRange } from "#lib/utils/dateUtils";
  import { shortPlaceTitle } from "#lib/utils/placeTitle";
  import { createLandingState, type ProgramRow } from "./landing-state.svelte";
  import { boundsFor } from "#lib/components/filters/filter-state.svelte";
  import { cubicOut } from "svelte/easing";
  import { Tween } from "svelte/motion";
  import { slide } from "svelte/transition";

  const g = createLandingState();

  // Counter roll-up: the displayed count races to each new total (fast,
  // out-eased); the last total stays while the next one loads
  const countRoll = new Tween(0, { duration: 550, easing: cubicOut });
  $effect(() => {
    if (g.count !== null && !g.countFailed) countRoll.target = g.count;
  });

  let menuOpen = $state(false);
  const onWindowPointerDown = (event: PointerEvent) => {
    if (!menuOpen) return;
    if (
      !(event.target instanceof Element) ||
      !event.target.closest(".field-foot")
    )
      menuOpen = false;
  };

  // The roll repaints one text line per frame; cap the paint at ~30fps —
  // the tween keeps running per frame, only the DOM write is throttled,
  // and the settled value always lands exactly
  let countDisplay = $state(0);
  let lastCountPaint = 0;
  $effect(() => {
    const value = Math.round(countRoll.current);
    const settled = g.count !== null && value === g.count;
    const now = performance.now();
    if (settled || now - lastCountPaint >= 33) {
      lastCountPaint = now;
      countDisplay = value;
    }
  });

  // A row carries its reveal delay: the first viewport plays the cascade,
  // the rest paints at once. Rows arrive in one request (ADR 0014), so a
  // full stagger would only delay rows the reader cannot scroll past
  type Row = ProgramRow & { delay: number };

  const REVEAL_MAX = 24;
  const REVEAL_STAGGER_MS = 7;

  // Rows unmasked by a reveal button, keyed `${day}|${kind}`: the server
  // capped the group at ten (ADR 0014), the fetch brings the rest of that
  // day's category and they splice into the merged list
  let revealed = $state<Record<string, Row[]>>({});
  let revealing = $state<Record<string, boolean>>({});

  // One detail panel at a time, under the pressed row (SBB journey-list
  // behavior); toggling the open row folds it back
  let openEventId = $state<string | null>(null);

  function toggleDetail(id: string) {
    openEventId = openEventId === id ? null : id;
  }

  const detailDay = new Intl.DateTimeFormat("fr-FR", {
    weekday: "short",
    day: "numeric",
    month: "short",
  });

  function detailDates(begin: string, end: string): string {
    const b = new Date(begin);
    const e = new Date(end);
    if (b.toDateString() === e.toDateString()) return detailDay.format(b);
    return `${detailDay.format(b)} → ${detailDay.format(e)}`;
  }

  function detailTimes(begin: string, end: string): string | null {
    const b = new Date(begin);
    const e = new Date(end);
    if (b.toDateString() !== e.toDateString()) return null;
    return `${fullTime(begin)} – ${fullTime(end)}`;
  }

  function detailDuration(begin: string, end: string): string {
    const mins = Math.max(
      0,
      Math.round((new Date(end).getTime() - new Date(begin).getTime()) / 60000)
    );
    if (mins < 60) return `${mins} min`;
    const h = Math.floor(mins / 60);
    const m = mins % 60;
    return m ? `${h} h ${String(m).padStart(2, "0")}` : `${h} h`;
  }

  function detailPrice(event: ProgramRow): string | null {
    if (event.price === null || event.price === undefined) return null;
    if (event.price === 0) return "Gratuit";
    return event.price_currency
      ? `${event.price} ${event.price_currency}`
      : `${event.price}`;
  }

  function sourceDomain(url: string | null | undefined): string | null {
    if (!url) return null;
    try {
      return new URL(url).hostname.replace(/^www\./, "");
    } catch {
      return null;
    }
  }

  let resetKey = "";

  // The program restarts on every query change: the first chunk brings the
  // total, the capped rows and the masked counts (ADR 0014), later chunks
  // append as the reader scrolls. The effect only writes state it never
  // reads, so it cannot loop; the shared controller also cancels an
  // in-flight chunk when the query moves.
  let programController: AbortController | null = null;
  let chunkLoading = $state(false);

  $effect(() => {
    const nextKey = JSON.stringify([
      g.where,
      $kindFilters,
      g.range,
      g.dayMode,
      g.pickedDay,
    ]);
    if (nextKey === resetKey) return;
    resetKey = nextKey;
    programController?.abort();
    programController = new AbortController();
    g.count = null;
    g.durationMs = null;
    g.countFailed = false;
    g.program = null;
    revealed = {};
    chunkLoading = false;
    g.loadProgram(null, programController.signal);
    return () => programController?.abort();
  });

  // The list keeps fetching chunks while the sentinel sits inside the fold
  // margin — each one is day-aligned and capped, so pages stay small even
  // for a whole-France window
  async function loadNextChunk() {
    const cursor = g.program?.next_day;
    if (!cursor || chunkLoading) return;
    chunkLoading = true;
    programController = new AbortController();
    try {
      await g.loadProgram(cursor, programController.signal);
    } finally {
      chunkLoading = false;
    }
  }

  $effect(() => {
    const sentinel = document.getElementById("program-sentinel");
    if (!sentinel) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) loadNextChunk();
      },
      { rootMargin: "600px 0px" }
    );
    observer.observe(sentinel);
    return () => observer.disconnect();
  });

  async function revealKind(day: string, kind: string) {
    const key = `${day}|${kind}`;
    if (revealed[key] || revealing[key]) return;
    const keyBefore = resetKey;
    revealing[key] = true;
    try {
      const items = await g.loadKindRows(kind, day);
      if (resetKey !== keyBefore) return;
      revealed[key] = items.map((event) => ({ ...event, delay: 0 }));
    } finally {
      revealing[key] = false;
    }
  }

  // The listed rows: the capped program rows plus whatever the reader
  // revealed, re-sorted by begin so revealed rows splice between the
  // others. Reveal fetches overlap the listed ten (the day bounds sit
  // inside the query window), so ids dedupe; rows are rebuilt (never
  // mutated): they can be $state proxies, and writing to them inside a
  // derived is forbidden.
  const allRows = $derived.by(() => {
    const program = g.program;
    if (!program) return [];
    const seen = new Set<string>();
    const merged = [];
    for (const event of [...program.rows, ...Object.values(revealed).flat()]) {
      if (seen.has(event.id)) continue;
      seen.add(event.id);
      merged.push(event);
    }
    merged.sort(
      (a, b) => new Date(a.begin).getTime() - new Date(b.begin).getTime()
    );
    return merged.map((event, i) => ({
      ...event,
      delay: i < REVEAL_MAX ? i * REVEAL_STAGGER_MS : 0,
    }));
  });

  // Rows grouped under one header per day; today and tomorrow are named.
  type DayGroup = {
    key: string;
    num: string;
    label: string;
    events: Row[];
    hidden: { kind: string; count: number }[];
  };

  // Category names pluralize naively; a few are invariable in French
  const INVARIABLE_KINDS = new Set([
    "Bien-être",
    "Solidarité",
    "Food & boissons",
  ]);
  const kindSingular = (label: string): string =>
    INVARIABLE_KINDS.has(label) || !label.endsWith("s")
      ? label
      : label.slice(0, -1);
  const kindPlural = (label: string): string =>
    INVARIABLE_KINDS.has(label) || label.endsWith("s") ? label : `${label}s`;

  const totalHidden = (group: DayGroup): number =>
    group.hidden.reduce((sum, entry) => sum + entry.count, 0);

  // Kind tag: shown whenever the selection holds more than one kind —
  // mixed picks, "everything", or a whole category. Rows tag the title
  // with the full kind label; unclassified events get the dash (the CFF
  // "no service" mark)
  const showKindColumn = $derived($kindFilters.length !== 1);

  // Empty-search nudge: "cette semaine" only helps when the window is not
  // already a week wide (a picked day or "ce soir" both leave room)
  const canRelaxRange = $derived(g.range !== DateRange.THIS_WEEK || g.dayMode);

  function kindMark(kind: string): string {
    return kind in KIND_LABELS ? `· ${kindLabel(kind)}` : "—";
  }

  // Paris-day bucketing: the server capped and counted rows per Paris
  // date (ADR 0014), so the groups must slice on the same boundaries, not
  // the viewer's timezone. en-CA renders the ISO "YYYY-MM-DD" key.
  const PARIS_DAY_KEY = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Europe/Paris",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  });
  const PARIS_DAY_LABEL = new Intl.DateTimeFormat("fr-FR", {
    timeZone: "Europe/Paris",
    weekday: "long",
    day: "numeric",
    month: "long",
  });

  const dayGroups = $derived.by(() => {
    const groups: DayGroup[] = [];
    const byKey = new Map<string, DayGroup>();
    const todayKey = PARIS_DAY_KEY.format(new Date());
    const tomorrowKey = PARIS_DAY_KEY.format(new Date(Date.now() + 86_400_000));
    for (const event of allRows) {
      const key = PARIS_DAY_KEY.format(new Date(event.begin));
      let group = byKey.get(key);
      if (!group) {
        const prefix =
          key === todayKey
            ? "Aujourd'hui · "
            : key === tomorrowKey
              ? "Demain · "
              : "";
        group = {
          key,
          num: key.slice(8),
          label: (
            prefix + PARIS_DAY_LABEL.format(new Date(`${key}T12:00:00Z`))
          ).toUpperCase(),
          events: [],
          hidden: [],
        };
        byKey.set(key, group);
        groups.push(group);
      }
      group.events.push(event);
    }
    // the server's masked counts minus the groups the reader already
    // revealed — their rows are in the list, the button is gone
    for (const group of groups) {
      group.hidden = (g.program?.hidden ?? [])
        .filter(
          (entry) =>
            entry.day === group.key && !revealed[`${group.key}|${entry.kind}`]
        )
        .map((entry) => ({ kind: entry.kind, count: entry.count }));
    }
    return groups;
  });

  // Strict two-color map ghost: white land polygons on the field's red.
  // Natural Earth coastlines pre-projected to Mercator into
  // static/europe-land.json, drawn as plain SVG with the viewBox cropped
  // around the searched zone. No maplibre: its persistent canvas broke page
  // clicks in Firefox, and every workaround (snapshot, remount) broke
  // something else.
  let previewLand = $state<{
    paths: string[];
    lakes: string[];
    rivers: string[];
    places: { x: number; y: number; n: string; r: number }[];
  } | null>(null);

  // City-zoom layers (10m lakes, secondary cities, fine rivers — the
  // Seine's OSM trace among them) live in a second file, fetched the
  // first time the view actually zooms into a city
  let previewUrban = $state<{
    lakes: string[];
    placesMinor: { x: number; y: number; n: string; r: number }[];
    rivers: string[];
  } | null>(null);

  // Mobile never renders the ghost (CSS hides it below 720px), so it must
  // not pay for it either: both map files stay unloaded on small screens.
  // Desktop loads idle-deferred: hydration and the event list go first.
  function loadPreviewData() {
    if (!previewWanted || previewLand !== null) return;
    fetch("/europe-land.json", { cache: "no-cache" })
      .then((response) => response.json())
      .then((data) => (previewLand = data));
  }

  let previewWanted = $state(false);
  $effect(() => {
    const mq = matchMedia("(min-width: 721px)");
    previewWanted = mq.matches;
    const onChange = (event: MediaQueryListEvent) => {
      previewWanted = event.matches;
      if (event.matches) loadPreviewData();
    };
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  });

  if (typeof requestIdleCallback === "function") {
    requestIdleCallback(loadPreviewData, { timeout: 2000 });
  } else {
    setTimeout(loadPreviewData, 500);
  }

  $effect(() => {
    if (!previewWanted || previewView.w >= 6 || previewUrban !== null) return;
    fetch("/europe-urbain.json", { cache: "no-cache" })
      .then((response) => response.json())
      .then((data) => (previewUrban = data));
  });

  const DEG = 180 / Math.PI;

  // Mercator y, negated so north is up (SVG y grows downward)
  function mercY(lat: number): number {
    return -DEG * Math.log(Math.tan(Math.PI / 4 + (lat * (Math.PI / 180)) / 2));
  }

  // SVG viewBox over the searched zone, in Mercator degrees. Zoomed-in
  // views are floored so the 50m coastline keeps some shape; 0.3° keeps
  // the city plus its near ring, where the 10m lake layer takes over.
  // Picked cities are then capped at 0.115°: closer than the full search
  // radius, without cropping the city's ring. Geolocated views keep the
  // whole frame — their events spread across the entire 10km radius, and
  // the neighborhood context (a lakeshore, a border) must stay visible
  const previewView = $derived.by(() => {
    const b = boundsFor(g.where);
    const cx = (b.west + b.east) / 2;
    const cy = (mercY(b.north) + mercY(b.south)) / 2;
    let w = b.east - b.west;
    let h = mercY(b.south) - mercY(b.north);
    if (w < 0.3) {
      const s = 0.3 / w;
      w *= s;
      h *= s;
    }
    if (g.where.type === "city" && w > 0.115) {
      const s = 0.115 / w;
      w *= s;
      h *= s;
    }
    return { x: cx - w / 2, y: cy - h / 2, w, h };
  });

  // One dot per listed row: revealed rows are listed too (the reader
  // opted in), masked ones stay off the map ghost
  const previewDots = $derived.by(() => {
    const dots: { id: string; cx: number; cy: number; r: number }[] = [];
    for (const event of allRows) {
      dots.push({
        id: event.id,
        cx: event.loc.lon,
        cy: mercY(event.loc.lat),
        r: previewView.w * 0.012,
      });
    }
    return dots;
  });

  // At most three names per view: the searched city always leads (a picked
  // town must be findable even when too small for the data set), then the
  // biggest ranked places inside the frame; minor towns only surface once
  // the view is zoomed in on them
  const previewLabels = $derived.by(() => {
    if (!previewLand) return [];
    const v = previewView;
    const pad = v.w * 0.06;
    const inView = (p: { x: number; y: number }) =>
      p.x > v.x + pad &&
      p.x < v.x + v.w - pad &&
      p.y > v.y + pad &&
      p.y < v.y + v.h - pad;
    const pool = [
      ...(previewUrban?.placesMinor ?? []).map((p) => ({ ...p, minor: true })),
      ...previewLand.places.map((p) => ({ ...p, minor: false })),
    ].filter(inView);
    pool.sort((a, b) => a.r - b.r);
    const labels = pool.slice(0, 3);
    const where = g.where;
    if (where.type === "city" && !labels.some((l) => l.n === where.name)) {
      labels.unshift({
        x: where.lon,
        y: mercY(where.lat),
        n: where.name,
        r: 0,
        minor: false,
      });
      if (labels.length > 3) labels.length = 3;
    }
    return labels;
  });

  function fullTime(begin: string): string {
    const date = new Date(begin);
    return `${String(date.getHours()).padStart(2, "0")}:${String(date.getMinutes()).padStart(2, "0")}`;
  }
</script>

<svelte:window onpointerdown={onWindowPointerDown} />

<div class="poster">
  <main class="page">
    <h1 class="logo">
      <a
        href="/"
        onclick={(e) => {
          e.preventDefault();
          g.resetFilters();
        }}
      >
        <svg class="logo-mark" viewBox="0 0 512 512" aria-hidden="true">
          <rect width="512" height="512" fill="#e30613" />
          <path d="M0 96 L316 256 L0 416 Z" fill="#fff" />
        </svg>sortir<span class="logo-dot">.in</span>
      </a>
    </h1>

    <FilterTray filters={g} demo />

    {#if allRows.length > 0}
      <section class="program" id="program" aria-label="Résultats">
        <p class="program-title">
          <span class="program-count">
            {g.countFailed ? "—" : countDisplay}
          </span>
          résultats
          {#if g.durationMs !== null}
            <span class="program-duration">
              en {g.durationMs} millisecondes
            </span>
          {/if}
        </p>
        {#each dayGroups as group (group.key)}
          <header class="day-head">
            <span class="day-num" aria-hidden="true">{group.num}</span>
            <span class="day-label">{group.label}</span>
            <span class="day-count">
              {group.events.length + totalHidden(group)}
            </span>
          </header>
          {#each group.events as event, i (event.id)}
            <button
              type="button"
              class="event-row"
              class:open={openEventId === event.id}
              aria-expanded={openEventId === event.id}
              aria-controls={`detail-${event.id}`}
              onclick={() => toggleDetail(event.id)}
              style="animation-delay: {event.delay}ms"
            >
              <span class="event-time">{fullTime(event.begin)}</span>
              <span class="event-name">
                {event.name}{#if showKindColumn}<span class="event-kind">
                    {kindMark(event.kind)}
                  </span>{/if}{#if event.place}<span class="event-place-inline">
                    — {shortPlaceTitle(event.place)}
                  </span>{/if}
              </span>
              {#if event.place}
                <span class="event-place">{shortPlaceTitle(event.place)}</span>
              {/if}
            </button>
            {#if openEventId === event.id}
              <div
                class="event-detail"
                id={`detail-${event.id}`}
                transition:slide={{ duration: 170, easing: cubicOut }}
              >
                {#if event.img}
                  <div class="detail-media">
                    <img
                      src={event.img}
                      alt=""
                      loading="lazy"
                      referrerpolicy="no-referrer"
                      onerror={(e) => e.currentTarget?.parentElement?.remove()}
                    />
                  </div>
                {/if}
                {#if KIND_LABELS[event.kind] || detailPrice(event)}
                  <p class="detail-kicker">
                    {#if KIND_LABELS[event.kind]}{kindLabel(
                        event.kind
                      )}{/if}{#if detailPrice(event)}
                      · {detailPrice(event)}{/if}
                  </p>
                {/if}
                <p class="detail-title">{event.name}</p>
                <dl class="detail-grid">
                  {#if event.place}
                    <div class="detail-cell detail-cell-wide">
                      <dt>Lieu</dt>
                      <dd>
                        {event.place}{#if event.address}<br
                          />{event.address}{/if}
                      </dd>
                    </div>
                  {/if}
                  <div class="detail-cell">
                    <dt>Quand</dt>
                    <dd>{detailDates(event.begin, event.end)}</dd>
                  </div>
                  {#if detailTimes(event.begin, event.end)}
                    <div class="detail-cell">
                      <dt>Horaires</dt>
                      <dd>
                        {detailTimes(event.begin, event.end)} · {detailDuration(
                          event.begin,
                          event.end
                        )}
                      </dd>
                    </div>
                  {/if}
                </dl>
                {#if event.source}
                  <a
                    class="detail-source"
                    href={event.source}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    <span>{sourceDomain(event.source)}</span>
                    <svg
                      class="detail-arrow"
                      aria-hidden="true"
                      viewBox="-1 -1 19 17"
                      fill="none"
                    >
                      <path
                        d="M2 13L15 3M9 3h6v6"
                        stroke="currentColor"
                        stroke-width="2.5"
                      />
                    </svg>
                  </a>
                {/if}
              </div>
            {/if}
          {/each}
          {#each group.hidden as entry (entry.kind)}
            <button
              type="button"
              class="movies-reveal"
              class:pending={revealing[`${group.key}|${entry.kind}`]}
              onclick={() => revealKind(group.key, entry.kind)}
            >
              <span class="movies-reveal-count">{entry.count}</span>
              {#if entry.kind in KIND_LABELS}
                {#if entry.count === 1}
                  autre {kindSingular(kindLabel(entry.kind))} - Afficher
                {:else}
                  autres {kindPlural(kindLabel(entry.kind))} - Afficher
                {/if}
              {:else}
                {#if entry.count === 1}
                  autre événement - Afficher
                {:else}
                  autres événements - Afficher
                {/if}
              {/if}
            </button>
          {/each}
        {/each}
      </section>
    {:else if g.program !== null}
      <section class="program" aria-label="Résultats">
        <header class="day-head">
          <span class="day-num" aria-hidden="true">0</span>
          <span class="day-label">Rien à l'affiche</span>
          <span class="day-count">0</span>
        </header>
        <div class="empty">
          <p class="empty-body">
            Aucun événement ne correspond à <strong>
              « {g.whatPhrase}, {g.whenPhrase}, {g.wherePhrase} »
            </strong>.
          </p>
          {#if canRelaxRange || $kindFilters.length > 0 || g.where.type !== "france"}
            <p class="empty-hint">Élargir :</p>
            <p class="empty-actions">
              {#if $kindFilters.length > 0}
                <button
                  type="button"
                  class="empty-chip"
                  onclick={() => g.pickEverything()}
                >
                  n'importe quoi
                </button>
              {/if}
              {#if canRelaxRange}
                <button
                  type="button"
                  class="empty-chip"
                  onclick={() => g.pickRange(DateRange.THIS_WEEK)}
                >
                  cette semaine
                </button>
              {/if}
              {#if g.where.type !== "france"}
                <button
                  type="button"
                  class="empty-chip"
                  onclick={() => g.pickFrance()}
                >
                  toute la France
                </button>
              {/if}
            </p>
          {:else}
            <p class="empty-hint">
              Revenez plus tard : de nouveaux événements sont collectés chaque
              jour.
            </p>
          {/if}
        </div>
      </section>
    {/if}
    <div id="program-sentinel" aria-hidden="true"></div>
  </main>

  <div class="field">
    <!-- stretched link: the whole card navigates to the map; the foot paints above it -->
    <a
      class="field-link"
      href={g.mapUrl}
      data-sveltekit-reload
      tabindex="-1"
      aria-hidden="true"
      draggable="false"
    ></a>
    <div class="preview" aria-hidden="true">
      {#if previewLand}
        <svg
          class="preview-svg"
          viewBox="{previewView.x} {previewView.y} {previewView.w} {previewView.h}"
          preserveAspectRatio="xMidYMid meet"
        >
          {#each previewLand.paths as d}
            <path class="preview-land" {d} />
          {/each}
          {#each previewLand.lakes as d}
            <path class="preview-lake" {d} vector-effect="non-scaling-stroke" />
          {/each}
          {#if previewView.w < 6 && previewUrban}
            {#each previewUrban.lakes as d}
              <path
                class="preview-lake"
                {d}
                vector-effect="non-scaling-stroke"
              />
            {/each}
          {/if}
          {#if previewUrban}
            {#each previewUrban.rivers as d}
              <path
                class="preview-river"
                {d}
                vector-effect="non-scaling-stroke"
              />
            {/each}
          {:else}
            {#each previewLand.rivers as d}
              <path
                class="preview-river"
                {d}
                vector-effect="non-scaling-stroke"
              />
            {/each}
          {/if}
          {#each previewDots as dot (dot.id)}
            <circle
              class="preview-dot"
              cx={dot.cx}
              cy={dot.cy}
              r={dot.r}
              vector-effect="non-scaling-stroke"
            ></circle>
          {/each}
          {#each previewLabels as p}
            <text
              class="preview-city"
              class:preview-city-min={p.minor}
              x={p.x}
              y={p.y}
              font-size={p.minor
                ? previewView.w * 0.032
                : previewView.w * 0.045}
            >
              {p.n}
            </text>
          {/each}
        </svg>
      {/if}
    </div>
    <div class="field-plate">
      <p class="field-count">
        {g.count !== null && !g.countFailed ? g.count : "—"}
      </p>
      <p class="field-legend">Événements</p>
    </div>
    <div class="field-foot">
      {#if menuOpen}
        <nav class="field-menu" id="field-menu" aria-label="Autres pages">
          <a
            href="/villes/"
            data-sveltekit-reload
            onclick={() => (menuOpen = false)}
          >
            <span>Toutes les villes</span>
            <svg class="field-arrow" aria-hidden="true" viewBox="0 96 316 320">
              <path d="M0 96 L316 256 L0 416 Z" fill="currentColor" />
            </svg>
          </a>
          <a
            href="/stats/"
            data-sveltekit-reload
            onclick={() => (menuOpen = false)}
          >
            <span>Statistiques</span>
            <svg class="field-arrow" aria-hidden="true" viewBox="0 96 316 320">
              <path d="M0 96 L316 256 L0 416 Z" fill="currentColor" />
            </svg>
          </a>
          <a
            href="/a-propos/"
            data-sveltekit-reload
            onclick={() => (menuOpen = false)}
          >
            <span>À propos</span>
            <svg class="field-arrow" aria-hidden="true" viewBox="0 96 316 320">
              <path d="M0 96 L316 256 L0 416 Z" fill="currentColor" />
            </svg>
          </a>
          <a
            href="https://github.com/leorolland/sortir.in"
            target="_blank"
            rel="noopener noreferrer"
            onclick={() => (menuOpen = false)}
          >
            <span>GitHub</span>
            <svg class="field-arrow" aria-hidden="true" viewBox="0 96 316 320">
              <path d="M0 96 L316 256 L0 416 Z" fill="currentColor" />
            </svg>
          </a>
        </nav>
      {/if}
      <button
        class="field-toggle"
        aria-expanded={menuOpen}
        aria-controls="field-menu"
        aria-label="Autres pages"
        onclick={() => (menuOpen = !menuOpen)}
      >
        <svg
          class="field-toggle-tri"
          class:open={menuOpen}
          aria-hidden="true"
          viewBox="0 96 316 320"
        >
          <path d="M0 96 L316 256 L0 416 Z" fill="currentColor" />
        </svg>
      </button>
      <a
        class="field-cta"
        href={g.mapUrl}
        data-sveltekit-reload
        aria-label="Voir la carte"
        draggable="false"
      >
        <span>Voir la carte</span>
        <svg class="field-arrow" aria-hidden="true" viewBox="0 96 316 320">
          <path d="M0 96 L316 256 L0 416 Z" fill="currentColor" />
        </svg>
      </a>
    </div>
  </div>
</div>

<style>
  /* TLD treatment (Logo Lava "subtle" rule): same size as the name, a
     lighter weight and the accent color — the suffix stays part of the
     name, hierarchy comes from weight alone */
  .logo-dot {
    color: #e30613;
    font-weight: 500;
  }

  /* lockup proportions: the mark matches the height of the "s" (x-height
     plus its overshoot) and sits on the baseline — the square shares the
     word's optical band edge to edge. Gap is a quarter of the mark;
     everything in em, so the ratio survives every font size */
  .logo-mark {
    width: 0.55em;
    height: 0.55em;
    margin-right: 0.14em;
  }

  /* Main page: logo, rule table of three fields, one action, one number */
  .poster {
    display: grid;
    grid-template-columns: 1fr clamp(180px, 24vw, 280px);
    min-height: 100dvh;
    background: #fff;
    color: #111;
  }

  /* Ultrawide: the sheet stops growing (readable row lengths) and centers;
     the map field keeps its normal size */
  @media (min-width: 1800px) {
    .poster {
      grid-template-columns: minmax(0, 1040px) clamp(180px, 24vw, 280px);
      justify-content: center;
    }
  }

  .page {
    display: flex;
    flex-direction: column;
    padding: 32px 40px 32px clamp(24px, 5vw, 64px);
    min-width: 0;
  }

  .logo {
    margin: 0 0 32px;
    font-size: clamp(2.2rem, 5.5vw, 3.4rem);
    font-weight: 800;
    letter-spacing: -0.03em;
    line-height: 1;
  }

  /* The logo resets the filters; keep the poster look, signal click */
  .logo a {
    color: inherit;
    text-decoration: none;
  }

  .logo a:hover {
    color: #e30613;
  }

  .program {
    margin-top: 48px;
    /* shared first column: the day numeral and the row hours live in the
       same track, so the day label aligns exactly with the event titles */
    --col-time: 3.5rem;
  }

  .program-title {
    margin: 0 0 16px;
    font-size: 11px;
    font-weight: 900;
    letter-spacing: 0.24em;
    text-transform: uppercase;
  }

  .program-count {
    color: #e30613;
  }

  .program-duration {
    margin-left: 12px;
    font-weight: 500;
    letter-spacing: 0.18em;
    text-transform: uppercase;
    color: #8a8a8a;
  }

  /* One header per day: giant numeral, small tracked label, count pushed
     to the right edge — hairline 2px rule opens the group. Same grid as
     the rows so label and titles share a left edge. */
  .day-head {
    display: grid;
    grid-template-columns: var(--col-time) 1fr auto;
    gap: 16px;
    align-items: baseline;
    border-top: 2px solid #111;
    padding: 12px 0 8px;
    margin-top: 28px;
    margin-bottom: 8px;
  }

  /* the first day hangs right under the results title, no extra gap */
  .program header.day-head:first-of-type {
    margin-top: 0;
  }

  .day-num {
    font-size: 42px;
    font-weight: 900;
    letter-spacing: -0.04em;
    line-height: 0.9;
    font-variant-numeric: tabular-nums;
  }

  .day-label {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.18em;
    text-transform: uppercase;
  }

  .day-count {
    margin-left: auto;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    color: #e30613;
    font-variant-numeric: tabular-nums;
  }

  /* Timetable row: tabular hour column, flush-left title, arrow that
     appears on hover only. Entrance is a CSS animation, not a Svelte
     intro: hydration skips intros, so the first batch would never play */
  /* water.css dips every button 2px on :active; presses here stay put —
     feedback comes from color, not movement */
  button:active {
    transform: none;
  }

  .event-row {
    display: grid;
    grid-template-columns: var(--col-time) 1fr;
    gap: 16px;
    align-items: baseline;
    padding: 10px 0;
    width: 100%;
    appearance: none;
    background: none;
    border: 0;
    border-radius: 0;
    border-bottom: 1px solid #e6e6e6;
    margin: 0;
    -webkit-tap-highlight-color: transparent;
    color: #111;
    text-align: left;
    font-size: 13px;
    font-weight: 500;
    cursor: pointer;
    animation: row-in 30ms cubic-bezier(0.33, 1, 0.68, 1) backwards;
    /* skip rendering rows the reader has scrolled past; auto remembers
       each row's measured height so the scrollbar stays stable */
    content-visibility: auto;
    contain-intrinsic-size: auto 40px;
  }

  /* detail panel of the open row: a pocket poster. Same surface, marked
     by a red rule on the left — the accent color is reserved for the
     active state (open marker, kicker, action) */
  .event-detail {
    margin: 0 0 16px calc(var(--col-time) + 16px);
    padding: 10px 0 0 14px;
    border-left: 2px solid #e30613;
  }

  /* Masked-category reveal: a quiet timetable row closing the day group,
     text aligned on the title column; the count takes the accent red.
     One per masked kind, stacked at the foot of the day */
  .movies-reveal {
    display: block;
    width: 100%;
    appearance: none;
    background: none;
    border: 0;
    border-radius: 0;
    border-bottom: 1px solid #e6e6e6;
    margin: 0;
    padding: 12px 0 12px calc(var(--col-time) + 16px);
    -webkit-tap-highlight-color: transparent;
    color: #777;
    text-align: left;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    font-variant-numeric: tabular-nums;
    cursor: pointer;
  }

  .movies-reveal-count {
    color: #e30613;
    margin-right: 4px;
  }

  .movies-reveal:hover {
    color: #111;
  }

  /* the fetch is in flight: the label fades so the click still reads */
  .movies-reveal.pending {
    opacity: 0.4;
  }

  /* Empty search: a day group that reads zero, then the echo of the picks
     and quiet ways to widen them — the relaxation chips underline in the
     accent red, the only loudness an empty sheet is allowed */
  .empty {
    padding: 18px 0 28px;
    border-bottom: 1px solid #e6e6e6;
    animation: row-in 30ms cubic-bezier(0.33, 1, 0.68, 1) backwards;
  }

  .empty-body {
    margin: 0 0 18px;
    font-size: 15px;
    line-height: 1.55;
    max-width: 34em;
  }

  .empty-body strong {
    font-weight: 700;
  }

  .empty-hint {
    margin: 0 0 10px;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.18em;
    text-transform: uppercase;
    color: #777;
  }

  .empty-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 22px;
    margin: 0;
  }

  .empty-chip {
    appearance: none;
    background: none;
    border: 0;
    border-radius: 0;
    margin: 0;
    padding: 0 0 2px;
    font: inherit;
    font-size: 13px;
    font-weight: 500;
    color: #111;
    text-decoration: underline 1.5px #e30613;
    text-underline-offset: 4px;
    cursor: pointer;
  }

  .empty-chip:hover {
    color: #e30613;
  }

  .detail-media {
    height: clamp(120px, 15vw, 168px);
    margin-bottom: 14px;
  }

  .detail-media img {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .detail-kicker {
    margin: 0 0 6px;
    color: #e30613;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.14em;
    text-transform: uppercase;
  }

  .detail-title {
    margin: 0 0 14px;
    color: #111;
    font-size: 21px;
    font-weight: 700;
    letter-spacing: -0.01em;
    line-height: 1.15;
  }

  .detail-grid {
    display: grid;
    grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) minmax(0, 1fr);
    column-gap: 24px;
    row-gap: 12px;
    margin: 0;
  }

  .detail-grid dt {
    color: #8a8a8a;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.14em;
    text-transform: uppercase;
  }

  .detail-grid dd {
    margin: 4px 0 0;
    color: #111;
    font-size: 13px;
    font-weight: 500;
    overflow-wrap: anywhere;
  }

  .detail-source {
    display: inline-flex;
    align-items: baseline;
    gap: 8px;
    margin-top: 18px;
    color: #e30613;
    text-decoration: none;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.12em;
    text-transform: uppercase;
  }

  .detail-arrow {
    width: 20px;
    height: 12px;
    transition: transform 140ms ease;
  }

  .detail-source:hover .detail-arrow {
    transform: translateX(3px);
  }

  @keyframes row-in {
    from {
      opacity: 0;
      transform: translateY(14px);
    }
  }

  .event-row:hover {
    background: #f2f2f2;
  }

  .event-row:hover .event-name {
    color: #e30613;
  }

  /* Station-board time: full HH:MM, tabular, every row — the reference
     CFF vertical display repeats the time so each line stands alone */
  .event-time {
    font-weight: 900;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  /* Multi-kind lists tag the title with its kind on the same line — the
     editorial inline tag (Exhibition Magazine): small caps, gray, glued
     to the title so the row stays a single line */
  .event-kind {
    margin-left: 8px;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.14em;
    text-transform: uppercase;
    color: #999;
  }

  /* Venue in a right-aligned column, wide screens only — the departure
     board's secondary zone; the short label is the same tool that names
     the pins on the map */
  .event-place {
    display: none;
    justify-self: end;
    max-width: 16rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 12px;
    color: #999;
  }

  /* Narrow screens have no room for the column: the venue rides after the
     title and the kind tag, truncated with the rest of the line */
  .event-place-inline {
    display: none;
    margin-left: 6px;
    font-size: 10px;
    font-weight: 500;
    letter-spacing: 0.08em;
    color: #999;
  }

  @media (max-width: 1099.9px) {
    .event-place-inline {
      display: inline;
    }
  }

  @media (min-width: 1100px) {
    .event-row {
      grid-template-columns: var(--col-time) 1fr max-content;
    }

    .event-place {
      display: block;
    }
  }

  .event-name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .field {
    /* Full-bleed and pinned: rides with the list instead of scrolling
       away (its grid column grows with the results) */
    position: sticky;
    top: 0;
    height: 100dvh;
    overflow: hidden;
    background: #e30613;
    color: #fff;
    padding: 32px 24px 0;
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    transition: background-color 100ms ease;
  }

  /* Hovering the pages menu keeps the map card flat: the banner
     darkening and the CTA inversion read as "open the map", not as
     "browse the menu" */
  .field:hover:not(:has(.field-toggle:hover, .field-menu a:hover)) {
    background: #c40510;
  }

  /* Stretched map link: the whole card is the button again — the foot
     paints above it, so only the empty red goes through to the map */
  .field-link {
    position: absolute;
    inset: 0;
  }

  /* Strict two-color map ghost: white land polygons (Natural Earth,
     Mercator) over the field's red. Pure SVG, purely decorative */
  .preview {
    position: absolute;
    inset: 0;
    pointer-events: none;
  }

  .preview-svg {
    display: block;
    width: 100%;
    height: 100%;
  }

  /* Land carries the white fill explicitly: a bare `.preview-svg path`
     selector would out-rank the per-layer classes and paint lakes and
     rivers white too */
  .preview-land {
    fill: #fff;
  }

  .preview-river {
    fill: none;
    stroke: #e30613;
    stroke-width: 1px;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* Lakes are water: red holes punched into the white land */
  .preview-lake {
    fill: #e30613;
  }

  /* Clean labels: black ink, no halo — black stays readable on the white
     land and on the red water alike (red names drowned on red lakes) */
  .preview-city {
    fill: #111;
    font-weight: 700;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    text-anchor: middle;
    font-family: inherit;
  }

  .preview-city-min {
    font-weight: 400;
  }

  .preview-dot {
    fill: #111;
  }

  .field-count,
  .field-legend,
  .field-cta {
    position: relative;
  }

  /* White plaque carrying the count — mobile only; on desktop the count
     lives in the results title */
  .field-plate {
    display: none;
  }

  /* The CTA glyph: the brand triangle, not a font glyph — reads at any
     size and inherits the chip or banner color */
  .field-arrow {
    width: 10px;
    height: 10px;
    flex-shrink: 0;
    align-self: center;
  }

  /* The map CTA and its carved menu toggle share one full-bleed foot: the
     bar stretches, the toggle keeps its square, the menu unfolds from the
     same edge */
  .field-foot {
    position: relative;
    display: flex;
    align-items: stretch;
    margin: 0 -24px;
  }

  .field-cta {
    flex: 1;
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 18px 24px;
    background: #fff;
    color: #e30613;
    text-decoration: none;
    font-size: 13px;
    font-weight: 900;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    transition:
      background-color 100ms ease,
      color 100ms ease;
  }

  .field:hover:not(:has(.field-toggle:hover, .field-menu a:hover)) .field-cta {
    background: #111;
    color: #fff;
  }

  /* The notch: a black square cut out of the white bar, its triangle the
     unfold invite — it spins to point back once the menu is open */
  .field-toggle {
    aspect-ratio: 1;
    border: 0;
    padding: 0;
    background: #111;
    color: #fff;
    cursor: pointer;
    display: grid;
    place-items: center;
    transition: background-color 100ms ease;
  }

  .field-toggle:hover {
    background: #333;
  }

  .field-toggle-tri {
    width: 12px;
    height: 12px;
    transform: rotate(-90deg);
    transition: transform 120ms ease;
  }

  .field-toggle-tri.open {
    transform: rotate(90deg);
  }

  /* The unfolded pages menu: flush above the bar, mirroring the CTA's
     typography; items invert like the bar does on hover */
  .field-menu {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 100%;
    background: #fff;
    color: #111;
  }

  .field-menu a {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 16px 24px;
    color: #111;
    text-decoration: none;
    font-size: 13px;
    font-weight: 900;
    letter-spacing: 0.08em;
    text-transform: uppercase;
  }

  .field-menu a + a {
    border-top: 1px solid #e6e6e6;
  }

  .field-menu a:hover {
    background: #111;
    color: #fff;
  }

  .field-menu .field-arrow {
    color: #e30613;
  }

  .field-count {
    margin: 0;
    font-size: clamp(2.8rem, 6vw, 4.5rem);
    font-weight: 900;
    letter-spacing: -0.04em;
    line-height: 0.9;
    font-variant-numeric: tabular-nums;
  }

  .field-legend {
    margin: 6px 0 0;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.24em;
    text-transform: uppercase;
  }

  @media (max-width: 720px) {
    .poster {
      grid-template-columns: 1fr;

      /* grid stretches auto rows to fill 100dvh — the red banner would
         balloon into an empty 290px block instead of hugging its content */
      align-content: start;
    }

    .field {
      /* back to a plain banner: full-bleed, no float, no stick — it is
         the map button, so it gets a visible CTA and a press state. The
         count lives in the results title; the banner repeats nothing.
         Overflow shows: the carved menu unfolds below the banner.
         Relative anchors the stretched map link to the banner box */
      position: relative;
      height: auto;
      margin: 0;
      order: -1;
      flex-direction: row;
      align-items: stretch;
      justify-content: space-between;
      padding: 0;
      overflow: visible;
      gap: 12px;
    }

    .field:active:not(:has(.field-toggle:active, .field-menu a:active)) {
      background: #c40510;
    }

    .field-plate {
      display: none;
    }

    .preview {
      display: none;
    }

    /* the foot carries the full bleed here: CTA text and toggle square
       share the banner row, the menu drops below it */
    .field-foot {
      flex: 1;
      margin: 0;
    }

    .field-cta {
      display: flex;
      align-items: center;
      justify-content: flex-end;
      gap: 6px;
      padding: 10px 20px 10px 14px;
      background: none;
      color: #fff;
      font-size: 12px;
      white-space: nowrap;
    }

    /* the desktop hover inverts the CTA on a white chip; the touch banner
       keeps it flat — the press state lives on the banner itself. Same
       selector as the desktop rule: its :has() guard out-specifies a
       bare .field:hover .field-cta */
    .field:hover:not(:has(.field-toggle:hover, .field-menu a:hover))
      .field-cta {
      background: none;
      color: #fff;
    }

    .field-toggle {
      min-width: 42px;
    }

    .field-menu {
      bottom: auto;
      top: 100%;
    }

    .field-menu a {
      padding: 12px 20px;
      font-size: 12px;
    }

    .field-arrow {
      width: 11px;
      height: 11px;
      align-self: center;
    }

    /* optimal use of the narrow screen: the hour column hugs its text and
       the day numeral is sized to share the exact same track */
    .program {
      --col-time: min-content;
    }

    .event-row {
      gap: 6px;
    }

    /* the time column is min-content on mobile, so the panel drops the
       column indent and the red rule sits flush at the sheet edge */
    .event-detail {
      margin-left: 0;
      padding-left: 12px;
    }

    .movies-reveal {
      padding-left: 12px;
    }

    .detail-grid {
      grid-template-columns: 1fr;
    }

    .detail-title {
      font-size: 17px;
    }

    .day-head {
      gap: 6px;
    }

    .day-num {
      font-size: 32px;
    }

    .logo {
      margin-bottom: 32px;
    }

    /* the desktop 40px right pad starves small screens; the same pad on
       both sides keeps the sheet symmetric */
    .page {
      padding: 24px 20px 32px;
    }
  }

  /* Mouse focus stays silent; only keyboard focus gets the visible ring */
  :where(a, button):focus {
    outline: none;
  }

  /* Kill every native interaction extra: UA press-shift, focus rings, tap
     flash, link drag ghosts, accidental text selection */
  :where(a, button) {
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

  /* water.css draws its focus glow as a blue box-shadow — neutralize it on
     this page's controls */
  .field:focus,
  .field:focus-visible,
  .event-row:focus,
  .event-row:focus-visible {
    box-shadow: none;
  }

  .field:focus-visible {
    outline: 3px solid #111;
    outline-offset: 2px;
  }
</style>
