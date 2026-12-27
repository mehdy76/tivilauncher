<script lang="ts">
  import ActionHint from "../../ActionHint.svelte";
  import { fitHeight } from "../../scale.svelte";
  import Screen from "../../screens/Screen.svelte";
  import Bar from "./Bar.svelte";
  import Sign from "./Sign.svelte";
  import type { TorrentRow, TorrentsView } from "./types";
  import Cap from "../../input/Cap.svelte";
  import { device } from "../../input/device.svelte";

  let { view, open, clock }: { view: TorrentsView; open: boolean; clock: string } = $props();

  // In 1080p pixels. Heights are known, and never measured: a hidden screen has none.
  const step = 118;
  const room = $derived(fitHeight() - 314);
  const shown = $derived(Math.floor((room - 58) / step));
  /** Far rows are not drawn: there may be 200. */
  const drawn = 10;

  /** The row after the focus is whole, and the edge of one more tells that the list goes on. */
  const first = $derived(Math.max(0, Math.min(view.focused + 2 - shown, view.rows.length - shown)));
  const below = $derived(first + shown < view.rows.length);
  const near = $derived(view.rows.map((row, i) => ({ row, i })).filter(({ i }) => Math.abs(i - view.focused) <= drawn));
  const filter = $derived(view.filters.find(({ current }) => current)?.id);
</script>

{#snippet line({ title, state, alert, sign, time, speed, quality, origin, finished, still, progress, percent, size }: TorrentRow)}
  <span class={["sign", { alert }]}><Sign id={sign} /></span>
  <div class="words">
    <h2>{title}</h2>
    <p>
      <strong class={{ alert }}>{state}</strong>
      {#if time}<span>{time}</span>{/if}
      {#if speed}<span class="speed"><Sign id={finished ? "up" : "down"} />{speed}</span>{/if}
      {#if quality}<span>{quality}</span>{/if}
      {#if origin}<span class="origin">{origin}</span>{/if}
    </p>
  </div>
  {#if !percent}
    <span class="size">{size}</span>
  {:else}
    <div class="progress"><Bar {progress} {still} /></div>
    <b>{percent}</b>
  {/if}
{/snippet}

<Screen {view} {open} {clock} full>
  <p class="summary">
    <strong>{view.summary.active}</strong>
    {#if view.summary.paused}<span>{view.summary.paused}</span>{/if}
    {#if view.summary.down}<span class="total"><Sign id="down" />{view.summary.down}</span>{/if}
    {#if view.summary.up}<span class="total"><Sign id="up" />{view.summary.up}</span>{/if}
  </p>

  <div class="filters">
    {#if view.filtering}<svg class={{ off: !view.before }} viewBox="0 0 24 24" aria-hidden="true" data-key="ArrowLeft"><path d="m15 5-7 7 7 7" /></svg>{/if}
    {#each view.filters as { id, label, count, current } (id)}
      <span class={{ current }} aria-current={current}>{#if id === "attention" && count > 0}<i><Sign id="alert" /></i>{/if}{label}<em>{count}</em></span>
    {/each}
    {#if view.filtering}<svg class={{ off: !view.after }} viewBox="0 0 24 24" aria-hidden="true" data-key="ArrowRight"><path d="m9 5 7 7-7 7" /></svg>{/if}
  </div>

  {#if view.nothing}
    <p class="nothing" role="status">{view.nothing}</p>
  {:else}
    <!-- Another filter is another list: its rows do not travel. -->
    {#key filter}
      <div class={["window", { above: first > 0, below }]} style:--room={room}>
        <ul style:--shift={first * step}>
          {#each near as { row, i } (row.id)}
            <li class={{ focused: i === view.focused, finished: row.finished }} style:--y={i * step} aria-current={i === view.focused} data-i={i}>{@render line(row)}</li>
          {/each}
        </ul>
      </div>
    {/key}
  {/if}

  <footer>
    {#if view.filtering}
      <span class="arrows"><kbd>{#if device.kind !== "remote"}<Cap name="◀ ▶" />{:else}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 6-6 6 6 6 M15 6l6 6-6 6" /></svg>{/if}</kbd>{view.filtering}</span>
    {/if}
    {#each view.hints as action (action.button)}<ActionHint {action} />{/each}
    {#if view.cut}<span class="cut">{view.cut}</span>{/if}
  </footer>
</Screen>

<style>
  h2,
  p,
  ul {
    margin: 0;
    padding: 0;
  }

  .alert {
    color: var(--alert);
  }

  .summary {
    position: absolute;
    inset: calc(130 * var(--u)) calc(96 * var(--u)) auto;
    display: flex;
    align-items: center;
    gap: calc(36 * var(--u));
    height: calc(44 * var(--u));
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    font-weight: 500;
    white-space: nowrap;
  }

  .summary strong {
    color: var(--ink);
    font-weight: 700;
  }

  .total,
  .speed {
    display: inline-flex;
    align-items: center;
    gap: calc(8 * var(--u));
    /* It changes all the time: what follows must not move. Tabular figures would
       leave a hole around the comma. */
    min-width: calc(172 * var(--u));
  }

  /* One object with an arrow on each side: that is how it moves. It never has the
     focus, nor looks like it. */
  .filters {
    position: absolute;
    left: calc(96 * var(--u));
    top: calc(186 * var(--u));
    display: flex;
    align-items: center;
    height: calc(60 * var(--u));
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ink) 8%, transparent);
    box-shadow: inset 0 0 0 calc(2 * var(--u)) var(--line);
  }


  .filters > span {
    display: flex;
    align-items: center;
    gap: calc(12 * var(--u));
    height: 100%;
    padding: 0 calc(30 * var(--u));
    border-radius: inherit;
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .filters .current {
    background: color-mix(in oklab, var(--ink) 20%, transparent);
    color: var(--ink);
    font-weight: 700;
  }

  .filters i {
    color: var(--alert);
  }

  .filters em {
    font-style: normal;
    font-variant-numeric: tabular-nums;
    opacity: 0.8;
  }

  .filters > svg,
  .arrows svg {
    flex: none;
    width: calc(34 * var(--u));
    height: calc(34 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .filters > svg {
    padding: calc(13 * var(--u)) calc(16 * var(--u));
  }

  .filters .off {
    opacity: 0.25;
  }

  .nothing {
    position: absolute;
    inset: calc(276 * var(--u)) calc(96 * var(--u)) calc(110 * var(--u));
    display: grid;
    place-content: center;
    color: var(--ink-soft);
    font-size: calc(44 * var(--u));
    font-weight: 600;
    text-align: center;
  }

  /* With room around for the light of the focus. */
  .window {
    position: absolute;
    inset: calc(218 * var(--u)) 0 auto;
    height: calc(var(--room) * var(--u));
    padding: 0 calc(96 * var(--u));
    overflow: hidden;
    --hidden: 0px;
    --top: 0px;
    --bottom: 0px;
    mask-image: linear-gradient(transparent var(--hidden), black var(--top), black calc(100% - var(--bottom)), transparent);
  }

  /* The list goes on there. Above, the rows leave before they reach the filters. */
  .above {
    --hidden: calc(30 * var(--u));
    --top: calc(40 * var(--u));
  }

  .below {
    --bottom: calc(18 * var(--u));
  }

  ul {
    position: relative;
    top: calc(40 * var(--u));
    list-style: none;
    transform: translateY(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  /* Each at its own height, for the eye to follow one that changes place. */
  li {
    --at: translateY(calc(var(--y) * var(--u)));
    position: absolute;
    inset: 0 0 auto;
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    box-sizing: border-box;
    height: calc(110 * var(--u));
    padding: 0 calc(36 * var(--u)) 0 calc(32 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 6%, transparent);
    box-shadow: inset 0 0 0 calc(2 * var(--u)) var(--line);
    transform: var(--at);
    transition: transform var(--move);
  }

  .finished {
    background: none;
  }

  .sign {
    font-size: calc(38 * var(--u));
  }

  .sign:not(.alert) {
    color: var(--ink-soft);
  }

  .words {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: calc(3 * var(--u));
  }

  h2 {
    overflow: hidden;
    font-size: calc(38 * var(--u));
    font-weight: 650;
    line-height: 1.22;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .finished:not(.focused) h2 {
    color: var(--ink-soft);
  }

  li p {
    display: flex;
    align-items: center;
    gap: calc(30 * var(--u));
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    line-height: 1.25;
    white-space: nowrap;
  }

  li p strong {
    font-weight: 600;
  }

  .origin {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .progress {
    flex: none;
    width: calc(320 * var(--u));
  }

  li b {
    flex: none;
    width: calc(136 * var(--u));
    font-size: calc(50 * var(--u));
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    letter-spacing: -0.02em;
    text-align: right;
    white-space: nowrap;
  }

  .size {
    flex: none;
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    white-space: nowrap;
  }

  li.focused {
    z-index: 1;
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: var(--at) scale(var(--row-scale));
  }

  .focused :is(p, .sign, .alert, .size) {
    color: inherit;
  }

  .focused h2 {
    font-weight: 750;
  }

  footer {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(30 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(56 * var(--u));
    color: var(--ink-soft);
  }

  .arrows {
    display: inline-flex;
    align-items: center;
    gap: calc(20 * var(--u));
    font-size: calc(38 * var(--u));
    font-weight: 600;
  }

  kbd {
    display: grid;
    padding: calc(10 * var(--u)) calc(20 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
  }

  .cut {
    margin-left: auto;
    font-size: calc(30 * var(--u));
  }
</style>
