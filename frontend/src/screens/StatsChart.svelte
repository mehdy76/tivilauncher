<script lang="ts">
  import { points, type Chart } from "./stats";

  /** With bare, only the line: for one of the processors. */
  let { chart, tick, span, now, bare = false }: { chart: Chart; tick: number; span: string; now: string; bare?: boolean } = $props();

  let plot = $state<SVGSVGElement>();
  const still = matchMedia("(prefers-reduced-motion: reduce)");

  // The newest point slides in from the right. Only a transform moves, for a short
  // moment: the panel must not be what keeps the PC busy.
  $effect(() => {
    if (tick < 2 || still.matches) return;
    plot?.animate([{ transform: `translateX(${100 / (points - 1)}%)` }, { transform: "none" }], { duration: 250, easing: "linear" });
  });
</script>

<figure class={{ bare }} style:--metric="var(--metric-{chart.metric})" style:--second="var(--metric-{chart.metric}-second, var(--metric))">
  <figcaption>
    <span class="name">{#if chart.series.length === 1}<i></i>{/if}{chart.label}</span>
    {#if chart.series.length > 1 && !bare}<small class="beside">{chart.detail}</small>{/if}
    {#if chart.value}<strong>{chart.value}</strong>{/if}
    {#if chart.series.length > 1}
      <span class="break"></span>
      {#each chart.series as series (series.label)}
        <span class={["key", { dashed: series.dashed }]}><i></i>{series.label} <strong>{series.value}</strong></span>
      {/each}
    {/if}
    {#if chart.detail && chart.series.length === 1}<small>{chart.detail}</small>{/if}
  </figcaption>
  <div class="plot">
    <svg bind:this={plot} viewBox="0 0 {points - 1} 100" preserveAspectRatio="none" aria-hidden="true">
      {#each chart.series as series (series.label)}
        {#if !series.dashed}<path class="area" d={series.area} />{/if}
      {/each}
      {#each chart.series as series (series.label)}
        <path class={["line", { dashed: series.dashed }]} d={series.line} />
      {/each}
    </svg>
    {#if !bare}<span class="top">{chart.top}</span>{/if}
  </div>
  {#if !bare}<div class="axis"><span>{span}</span><span>{now}</span></div>{/if}
</figure>

<style>
  figure {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    margin: 0;
    padding: calc(18 * var(--u)) calc(24 * var(--u)) calc(10 * var(--u));
    border-radius: calc(24 * var(--u));
    background: color-mix(in oklab, var(--ink) 5.5%, transparent);
  }

  figcaption {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    column-gap: calc(20 * var(--u));
    line-height: 1.25;
  }

  .name,
  .key {
    display: flex;
    align-items: baseline;
    gap: calc(12 * var(--u));
    font-size: calc(30 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .key {
    color: var(--ink-soft);
    font-weight: 500;
  }

  i {
    align-self: center;
    width: calc(18 * var(--u));
    height: calc(18 * var(--u));
    border-radius: 50%;
    background: var(--metric);
  }

  /* The legend of two lines shows how each is drawn. */
  .key i {
    width: calc(34 * var(--u));
    height: 0;
    border-radius: 0;
    border-top: calc(6 * var(--u)) solid var(--metric);
    background: none;
  }

  .key.dashed i {
    border-top: calc(6 * var(--u)) dashed var(--second);
  }

  strong {
    color: var(--ink);
    font-size: calc(34 * var(--u));
    font-weight: 700;
    white-space: nowrap;
  }

  .name + strong {
    margin-left: auto;
    font-size: calc(52 * var(--u));
    line-height: 1;
  }

  small {
    flex-basis: 100%;
    overflow: hidden;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  /* With two series: the detail beside the name, then the values on their line. */
  small.beside {
    flex: 1;
    min-width: 0;
    text-align: right;
  }

  .break {
    flex-basis: 100%;
    height: calc(8 * var(--u));
  }

  .plot {
    position: relative;
    flex: 1;
    min-height: 0;
    margin-top: calc(12 * var(--u));
    border-bottom: calc(2 * var(--u)) solid oklch(1 0 0 / 0.28);
    /* Lines at the top and in the middle, which do not move. */
    background:
      linear-gradient(oklch(1 0 0 / 0.14) 0 0) top / 100% calc(2 * var(--u)) no-repeat,
      linear-gradient(oklch(1 0 0 / 0.09) 0 0) center / 100% calc(2 * var(--u)) no-repeat;
    overflow: hidden;
  }

  svg {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }

  path {
    vector-effect: non-scaling-stroke;
  }

  .area {
    fill: var(--metric);
    opacity: 0.18;
  }

  .line {
    fill: none;
    stroke: var(--metric);
    stroke-width: calc(4 * var(--u));
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .line.dashed {
    stroke: var(--second);
    stroke-dasharray: calc(12 * var(--u)) calc(9 * var(--u));
    stroke-linecap: butt;
  }

  .top {
    position: absolute;
    top: calc(6 * var(--u));
    left: 0;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    line-height: 1.1;
    text-shadow: 0 0 calc(8 * var(--u)) var(--ground), 0 0 calc(8 * var(--u)) var(--ground);
  }

  .axis {
    display: flex;
    justify-content: space-between;
    margin-top: calc(4 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    line-height: 1.2;
  }

  .bare {
    padding: calc(10 * var(--u)) calc(20 * var(--u));
    border-radius: calc(18 * var(--u));
  }

  .bare .name {
    font-size: calc(28 * var(--u));
    color: var(--ink-soft);
    font-weight: 500;
  }

  .bare i {
    display: none;
  }

  .bare .name + strong {
    font-size: calc(32 * var(--u));
  }

  .bare .plot {
    margin-top: calc(6 * var(--u));
    background: none;
  }
</style>
