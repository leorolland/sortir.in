<script lang="ts">
  import { metadata } from "#lib/metadata.js";
  import { client } from "#lib/pocketbase";
  import { KIND_LABELS } from "#lib/utils/kinds";
  import { formatDateForFilter } from "#lib/utils/dateUtils";
  import { Tween } from "svelte/motion";
  import { cubicOut } from "svelte/easing";

  $effect(() => {
    $metadata.title = "L'affiche des chiffres";
    $metadata.headline = "";
  });

  type KindStat = { kind: string; label: string; count: number };
  type RunRow = {
    created: string;
    city: string;
    events: number;
    sources: Record<string, number> | null;
  };
  type Counted = { label: string; count: number; href?: string };
  type Collecte = {
    when: Date;
    total: number;
    cityCount: number;
    cityCounts: Counted[];
    sourceCounts: Counted[];
    spanMinutes: number | null;
    nextInHours: number;
  };

  const nf = new Intl.NumberFormat("fr-FR");
  const hourFmt = new Intl.DateTimeFormat("fr-FR", {
    hour: "2-digit",
    minute: "2-digit",
  });
  const dotFmt = new Intl.DateTimeFormat("fr-FR", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  });
  const dot = (date: Date): string => dotFmt.format(date).replaceAll("/", ".");
  const num = (value: number | null): string =>
    value === null ? "—" : nf.format(value);

  const edition = dot(new Date());

  const totalRoll = new Tween(0, { duration: 1200, easing: cubicOut });
  let total = $state<number | null>(null);
  let kindStats = $state<KindStat[]>([]);
  let spanFrom = $state<Date | null>(null);
  let spanTo = $state<Date | null>(null);
  let weekCount = $state<number | null>(null);
  let imgCount = $state<number | null>(null);
  let collecte = $state<Collecte | null>(null);
  let failed = $state(false);

  const since = (date: Date): string => {
    const mins = Math.max(
      0,
      Math.round((Date.now() - date.getTime()) / 60_000)
    );
    if (mins < 60) return `il y a ${mins} min`;
    const hours = Math.floor(mins / 60);
    const rest = mins % 60;
    return rest === 0
      ? `il y a ${hours} h`
      : `il y a ${hours} h ${String(rest).padStart(2, "0")}`;
  };

  $effect(() => {
    let stale = false;
    const guard = <T,>(promise: Promise<T>): Promise<T> =>
      promise.then((value) => {
        if (stale) throw new DOMException("unmounted", "AbortError");
        return value;
      });

    (async () => {
      try {
        const now = new Date();
        const weekEnd = new Date(now.getTime() + 7 * 24 * 3_600_000);
        const count = (filter?: string, sort?: string) =>
          guard(
            client.collection("events").getList(1, 1, {
              skipTotal: false,
              requestKey: null,
              filter,
              sort,
            }) as Promise<{ totalItems: number; items: { begin: string }[] }>
          );

        const [totalRes, weekRes, imgRes, firstRes, lastRes, runsRes] =
          await Promise.all([
            count(),
            count(
              `(begin<='${formatDateForFilter(weekEnd)}'&&end>='${formatDateForFilter(now)}')`
            ),
            count("img!=''"),
            count(undefined, "begin"),
            count(undefined, "-begin"),
            guard(
              client
                .collection("collect_runs")
                .getList(1, 500, { sort: "-created", requestKey: null })
            ),
          ]);

        total = totalRes.totalItems;
        totalRoll.target = total;
        weekCount = weekRes.totalItems;
        imgCount = imgRes.totalItems;
        if (firstRes.items[0]) spanFrom = new Date(firstRes.items[0].begin);
        if (lastRes.items[0]) spanTo = new Date(lastRes.items[0].begin);

        const kinds = await Promise.all(
          Object.entries(KIND_LABELS).map(async ([kind, label]) => {
            const res = await guard(count(`kind='${kind}'`));
            return { kind, label, count: res.totalItems } satisfies KindStat;
          })
        );
        if (stale) return;
        kindStats = kinds
          .filter((entry) => entry.count > 0)
          .sort((a, b) => b.count - a.count);

        const runs = runsRes.items as unknown as RunRow[];
        if (runs.length === 0) return;
        const latest = new Date(runs[0].created);
        const batch = runs.filter(
          (run) =>
            new Date(run.created).getTime() >= latest.getTime() - 12 * 3_600_000
        );

        const cities = new Map<string, number>();
        const sources = new Map<string, number>();
        let sum = 0;
        for (const run of batch) {
          sum += run.events ?? 0;
          if (run.city)
            cities.set(
              run.city,
              (cities.get(run.city) ?? 0) + (run.events ?? 0)
            );
          for (const [source, count] of Object.entries(run.sources ?? {})) {
            sources.set(source, (sources.get(source) ?? 0) + count);
          }
        }
        const first = new Date(batch[batch.length - 1].created);
        collecte = {
          when: latest,
          total: sum,
          cityCount: cities.size,
          cityCounts: [...cities]
            .map(([city, count]) => ({ label: city, count }))
            .sort((a, b) => b.count - a.count),
          sourceCounts: [...sources]
            .map(([source, count]) => ({
              label: source,
              count,
              href: `https://${source}`,
            }))
            .sort((a, b) => b.count - a.count),
          spanMinutes: Math.round(
            (latest.getTime() - first.getTime()) / 60_000
          ),
          nextInHours: Math.max(
            0,
            Math.round(
              (latest.getTime() + 12 * 3_600_000 - Date.now()) / 3_600_000
            )
          ),
        };
      } catch (error) {
        if ((error as Error)?.name !== "AbortError") failed = true;
      }
    })();

    return () => {
      stale = true;
    };
  });

  const podiumHeight = (count: number, max: number): number =>
    44 + Math.round((count / Math.max(max, 1)) * 128);
</script>

<svelte:head>
  <meta name="robots" content="noindex" />
</svelte:head>

<div class="kiosk">
  <p class="back"><a href="/" data-sveltekit-reload>← retour à l'affiche</a></p>

  <!-- FEUILLET 1 — LE CATALOGUE -->
  <article class="sheet">
    <header class="masthead">
      <span class="mast-title">sortir.in — l'affiche de la france</span>
      <span class="mast-meta">édition du {edition}</span>
      <span class="mast-issue">nº 001</span>
    </header>

    <div class="hero">
      <div class="hero-count">
        {total === null ? "—" : nf.format(Math.round(totalRoll.current))}
      </div>
      <div class="hero-meta">
        <span class="label">événements</span>
        <span class="label">à l'affiche en france</span>
        {#if spanFrom && spanTo}
          <span class="hero-span">du {dot(spanFrom)} au {dot(spanTo)}</span>
        {/if}
      </div>
    </div>

    <div class="section-head">
      <span class="section-title">par catégorie</span>
      <span class="section-count">
        {kindStats.length > 0 ? `${kindStats.length} catégories` : ""}
      </span>
    </div>
    {#if kindStats.length > 0}
      {@render podium(kindStats.slice(0, 3), true)}
      {@render ranking(kindStats.slice(3), 3)}
    {:else if !failed}
      <p class="pending">comptage en cours…</p>
    {/if}

    <div class="section-head">
      <span class="section-title">en bref</span>
    </div>
    <div class="facts">
      <div class="fact">
        <span class="fact-num">{num(weekCount)}</span>
        <span class="fact-label">cette semaine</span>
      </div>
      <div class="fact">
        <span class="fact-num">{num(imgCount)}</span>
        <span class="fact-label">avec affiche</span>
      </div>
      <div class="fact">
        <span class="fact-num">
          {collecte ? String(collecte.sourceCounts.length) : "—"}
        </span>
        <span class="fact-label">sources actives</span>
      </div>
    </div>

    <footer class="sheet-foot">
      <span>deux collectes par jour</span>
      <span>sortir.in/stats</span>
      <span>1 / 2</span>
    </footer>
  </article>

  <!-- FEUILLET 2 — LA DERNIÈRE COLLECTE -->
  <article class="sheet">
    <header class="masthead">
      <span class="mast-title">sortir.in — journal de collecte</span>
      <span class="mast-meta">édition du {edition}</span>
      <span class="mast-issue">nº 002</span>
    </header>

    {#if collecte}
      <div class="hero">
        <div class="hero-count hero-clock">{hourFmt.format(collecte.when)}</div>
        <div class="hero-meta">
          <span class="label">dernière collecte</span>
          <span class="hero-span">{since(collecte.when)}</span>
          <span class="hero-span">le {dot(collecte.when)}</span>
        </div>
      </div>

      <div class="facts">
        <div class="fact">
          <span class="fact-num">{nf.format(collecte.total)}</span>
          <span class="fact-label">événements entrés</span>
        </div>
        <div class="fact">
          <span class="fact-num">{String(collecte.cityCount)}</span>
          <span class="fact-label">villes approvisionnées</span>
        </div>
        <div class="fact">
          <span class="fact-num">
            {collecte.spanMinutes === null
              ? "—"
              : `~${collecte.spanMinutes} min`}
          </span>
          <span class="fact-label">durée du cycle</span>
        </div>
      </div>

      {#if collecte.sourceCounts.length > 0}
        <div class="section-head">
          <span class="section-title">par source</span>
          <span class="section-count">
            {collecte.sourceCounts.length} sources
          </span>
        </div>
        {@render podium(collecte.sourceCounts.slice(0, 3), false)}
        {#if collecte.sourceCounts.length > 3}
          {@render ranking(collecte.sourceCounts.slice(3), 3)}
        {/if}
      {/if}

      {#if collecte.cityCounts.length > 0}
        <div class="section-head">
          <span class="section-title">par ville</span>
          <span class="section-count">{collecte.cityCount} villes</span>
        </div>
        {@render ranking(collecte.cityCounts.slice(0, 10), 0)}
      {/if}

      <footer class="sheet-foot">
        <span>
          prochaine collecte dans ~{collecte.nextInHours} h (toutes les 12 h)
        </span>
        <span>2 / 2</span>
      </footer>
    {:else if failed}
      <div class="hero">
        <div class="hero-count">—</div>
        <div class="hero-meta">
          <span class="label">dernière collecte</span>
        </div>
      </div>
      <p class="pending">données indisponibles — réessayez dans un instant.</p>
      <footer class="sheet-foot">
        <span>toutes les 12 h</span>
        <span>2 / 2</span>
      </footer>
    {:else}
      <div class="hero">
        <div class="hero-count">--:--</div>
        <div class="hero-meta">
          <span class="label">dernière collecte</span>
        </div>
      </div>
      <p class="pending">
        première collecte en cours — ce journal se remplit au prochain cycle
        (toutes les 12 h).
      </p>
      <footer class="sheet-foot">
        <span>toutes les 12 h</span>
        <span>2 / 2</span>
      </footer>
    {/if}
  </article>

  <p class="colophon">
    affiches composées en direct depuis les données publiques de sortir.in —
    api/pins &amp; api/collections
  </p>
</div>

{#snippet podium(items: Counted[], accent: boolean)}
  {@const max = Math.max(...items.map((item) => item.count), 1)}
  <div class="podium">
    {#each items as item, i (item.label)}
      <div class="podium-step" class:accent={accent && i === 0}>
        <div class="podium-count">{nf.format(item.count)}</div>
        <div
          class="podium-block"
          style="height: {podiumHeight(item.count, max)}px"
        ></div>
        <div class="podium-rank">nº {String(i + 1).padStart(2, "0")}</div>
        <div class="podium-label">
          {#if item.href}
            <a
              class="counted-link"
              href={item.href}
              target="_blank"
              rel="noopener noreferrer"
            >
              {item.label}
            </a>
          {:else}
            {item.label}
          {/if}
        </div>
      </div>
    {/each}
  </div>
{/snippet}

{#snippet ranking(items: Counted[], startRank: number)}
  {@const max = Math.max(...items.map((item) => item.count), 1)}
  <div class="ranking">
    {#each items as item, i (item.label)}
      <div class="ranking-row">
        <span class="ranking-rank">
          {String(startRank + i + 1).padStart(2, "0")}
        </span>
        <span class="ranking-label">
          {#if item.href}
            <a
              class="counted-link"
              href={item.href}
              target="_blank"
              rel="noopener noreferrer"
            >
              {item.label}
            </a>
          {:else}
            {item.label}
          {/if}
        </span>
        <span class="ranking-bar">
          <span style="width: {Math.round((item.count / max) * 100)}%"></span>
        </span>
        <span class="ranking-count">{nf.format(item.count)}</span>
      </div>
    {/each}
  </div>
{/snippet}

<style>
  .kiosk {
    min-height: 100vh;
    background: #edecea;
    padding: 40px 16px 72px;
  }

  /* Minimal way back to the poster, on the wall above the first sheet */
  .back {
    max-width: 794px;
    margin: 0 auto 24px;
  }

  .back a {
    font-size: 12px;
    font-weight: 900;
    letter-spacing: 0.14em;
    text-transform: uppercase;
    color: #111;
    text-decoration: none;
  }

  .back a:hover {
    color: #e30613;
  }

  /* A4: 794 × 1123 px at 96dpi; min-height lets a data-heavy sheet breathe */
  .sheet {
    width: min(794px, 100%);
    min-height: 1123px;
    margin: 0 auto 48px;
    padding: 48px 56px 40px;
    background: #fff;
    box-shadow: 0 24px 60px rgb(17 17 17 / 14%);
    display: flex;
    flex-direction: column;
  }

  /* ————— masthead ————— */

  .masthead {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 12px;
    border-top: 5px solid #111;
    padding-top: 12px;
  }

  .mast-title {
    font-size: 12px;
    font-weight: 900;
    letter-spacing: 0.22em;
    text-transform: uppercase;
  }

  .mast-meta,
  .mast-issue {
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.18em;
    text-transform: uppercase;
    color: #777;
    white-space: nowrap;
  }

  /* ————— hero ————— */

  .hero {
    display: flex;
    justify-content: space-between;
    align-items: flex-end;
    gap: 24px;
    padding: 44px 0 40px;
  }

  .hero-count {
    font-size: clamp(72px, 21vw, 164px);
    line-height: 0.8;
    font-weight: 900;
    letter-spacing: -0.05em;
    font-variant-numeric: tabular-nums;
  }

  .hero-clock {
    color: #e30613;
  }

  .hero-meta {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 6px;
    padding-bottom: 6px;
    text-align: right;
  }

  .label {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.2em;
    text-transform: uppercase;
    color: #111;
  }

  .hero-span {
    font-size: 12px;
    font-weight: 500;
    color: #777;
    font-variant-numeric: tabular-nums;
  }

  /* ————— sections ————— */

  .section-head {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    border-top: 3px solid #111;
    padding-top: 10px;
    margin: 10px 0 20px;
  }

  .section-title {
    font-size: 11px;
    font-weight: 900;
    letter-spacing: 0.22em;
    text-transform: uppercase;
  }

  .section-count {
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.16em;
    text-transform: uppercase;
    color: #e30613;
  }

  .pending {
    margin: 0 0 24px;
    font-size: 13px;
    color: #777;
  }

  /* ————— podium ————— */

  .podium {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 20px;
    align-items: end;
    margin-bottom: 28px;
  }

  .podium-step {
    display: flex;
    flex-direction: column;
  }

  .podium-count {
    font-size: clamp(40px, 10vw, 76px);
    line-height: 0.9;
    font-weight: 900;
    letter-spacing: -0.04em;
    font-variant-numeric: tabular-nums;
    margin-bottom: 10px;
  }

  .podium-block {
    width: 100%;
    background: #111;
  }

  .podium-step.accent .podium-block {
    background: #e30613;
  }

  .podium-step.accent .podium-count {
    color: #e30613;
  }

  .podium-rank {
    margin-top: 10px;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.18em;
    text-transform: uppercase;
    color: #777;
    font-variant-numeric: tabular-nums;
  }

  .podium-label {
    font-size: 13px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.06em;
  }

  /* ————— ranking rows ————— */

  .ranking {
    margin-bottom: 12px;
  }

  .ranking-row {
    display: grid;
    grid-template-columns: 30px minmax(90px, 200px) 1fr 70px;
    gap: 14px;
    align-items: center;
    padding: 8px 0;
    border-bottom: 1px solid #e6e6e6;
  }

  .ranking-rank {
    font-size: 11px;
    font-weight: 700;
    color: #777;
    font-variant-numeric: tabular-nums;
  }

  .ranking-label {
    font-size: 13px;
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .ranking-bar {
    height: 7px;
    background: #f1f0ed;
    overflow: hidden;
  }

  .ranking-bar span {
    display: block;
    height: 100%;
    background: #111;
  }

  .ranking-count {
    font-size: 13px;
    font-weight: 700;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  /* Source domains open their site: the link disappears into the label
     until hover paints it in the accent red */
  .counted-link {
    color: inherit;
    text-decoration: none;
  }

  .counted-link:hover {
    color: #e30613;
    text-decoration: underline;
    text-underline-offset: 3px;
  }

  /* ————— factoids ————— */

  .facts {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 20px;
    margin-bottom: 20px;
  }

  .fact {
    border-left: 3px solid #e30613;
    padding-left: 14px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .fact-num {
    font-size: clamp(32px, 7vw, 54px);
    line-height: 0.9;
    font-weight: 900;
    letter-spacing: -0.03em;
    font-variant-numeric: tabular-nums;
  }

  .fact-label {
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.18em;
    text-transform: uppercase;
    color: #777;
  }

  /* ————— sheet footer ————— */

  .sheet-foot {
    margin-top: auto;
    border-top: 2px solid #111;
    padding-top: 12px;
    display: flex;
    justify-content: space-between;
    gap: 12px;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.18em;
    text-transform: uppercase;
    color: #777;
  }

  .colophon {
    max-width: 794px;
    margin: 0 auto;
    font-size: 11px;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: #999;
    text-align: center;
  }

  @media (max-width: 560px) {
    .sheet {
      padding: 32px 24px 28px;
    }

    .ranking-row {
      grid-template-columns: 24px 1fr 56px;
    }

    .ranking-bar {
      display: none;
    }

    .hero {
      flex-direction: column;
      align-items: flex-start;
      padding: 32px 0 28px;
    }

    .hero-meta {
      align-items: flex-start;
      text-align: left;
    }
  }
</style>
