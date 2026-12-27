<script lang="ts">
  import ActionHint from "../../ActionHint.svelte";
  import LineIcon from "../../LineIcon.svelte";
  import Screen from "../../screens/Screen.svelte";
  import type { Fact } from "../../types";
  import { skyPath } from "./sky";
  import type { WeatherView } from "./types";

  let { view, open, clock }: { view: WeatherView; open: boolean; clock: string } = $props();

  const detail = $derived(view.detail);
  const curve = $derived(view.hours.map(({ height }, i) => `${i ? "L" : "M"}${i + 0.5} ${1 - height}`).join(""));
</script>

{#snippet list(facts: Fact[])}
  <dl>
    {#each facts as { label, value, note, level } (label)}
      <div>
        <dt>{label}</dt>
        <dd data-level={level}>{value}</dd>
        {#if note}<dd class="note">{note}</dd>{/if}
      </div>
    {/each}
  </dl>
{/snippet}

<Screen {view} {open} {clock} full>
  <ul class="days" data-hover>
    {#each view.days as day, i (day.name)}
      <li class={{ focused: i === view.focused }} aria-current={i === view.focused} data-i={i} data-pick>
        <b>{day.name}</b>
        <span class="icon"><LineIcon path={skyPath(day.condition)} /></span>
        <span class="range"><strong>{day.max}</strong>{day.min}</span>
        <span class="rain">{day.rain}</span>
      </li>
    {/each}
  </ul>

  {#if detail}
    <section class="detail">
      <span class="sky"><LineIcon path={skyPath(detail.condition, detail.day)} /></span>
      <div class="words">
        <strong>{detail.temperature}{#if detail.low}<small>{detail.low}</small>{/if}</strong>
        <p>{detail.words}</p>
      </div>
      <div class="facts">{@render list(detail.facts)}{@render list(detail.more)}</div>
    </section>
  {/if}

  {#if view.hours.length > 0}
    <section class="hours" style:--count={view.hours.length}>
      <div class="row times"><i></i>{#each view.hours as hour (hour.time)}<span>{hour.time}</span>{/each}</div>
      <div class="row icons"><i></i>{#each view.hours as hour (hour.time)}<span><LineIcon path={skyPath(hour.condition, hour.day)} /></span>{/each}</div>
      <div class="row curve">
        <i>{view.rows.temperature}</i>
        <svg viewBox="0 0 {view.hours.length} 1" preserveAspectRatio="none" aria-hidden="true"><path d={curve} /></svg>
        {#each view.hours as hour (hour.time)}<b style:--height={hour.height}>{hour.temperature}</b>{/each}
      </div>
      {#if view.rows.rain}
        <div class="row chances"><i>{view.rows.rain}</i>{#each view.hours as hour (hour.time)}<span style:--chance={hour.chance}>{hour.rain}</span>{/each}</div>
      {/if}
      {#if view.rows.wind}
        <div class="row">
          <i>{view.rows.wind}<small>km/h</small></i>
          {#each view.hours as hour (hour.time)}
            <span>
              {#if hour.heading !== undefined}<svg class="arrow" viewBox="0 0 24 24" style:rotate="{hour.heading}deg" aria-hidden="true"><path d="M12 21V4M5 11l7-7 7 7" /></svg>{/if}
              {hour.wind}
            </span>
          {/each}
        </div>
      {/if}
      {#if view.rows.uv}
        <div class="row"><i>{view.rows.uv}</i>{#each view.hours as hour (hour.time)}<span data-level={hour.uvLevel}>{hour.uv}</span>{/each}</div>
      {/if}
      {#if view.rows.air}
        <div class="row"><i>{view.rows.air}</i>{#each view.hours as hour (hour.time)}<span data-level={hour.airLevel}>{hour.air}</span>{/each}</div>
      {/if}
      {#if view.air}
        <p class="row"><i>{view.rows.pollutants}</i><span class="pollutants">{view.air}</span></p>
      {/if}
    </section>
  {/if}
  <footer><ActionHint action={view.change} /><span>{view.credit}</span></footer>
</Screen>

<style>
  p,
  dl,
  dd,
  ul {
    margin: 0;
    padding: 0;
  }

  .days {
    position: absolute;
    inset: calc(140 * var(--u)) calc(96 * var(--u)) auto;
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    gap: calc(16 * var(--u));
    list-style: none;
  }

  .days li {
    display: grid;
    grid-template-columns: auto 1fr;
    align-items: center;
    column-gap: calc(18 * var(--u));
    height: calc(144 * var(--u));
    padding: calc(10 * var(--u)) calc(20 * var(--u));
    box-sizing: border-box;
    border-radius: var(--round-row);
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    outline: var(--ring-width) solid transparent;
    outline-offset: 0;
    transition: transform 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  .days .focused {
    background: oklch(var(--lit-l) var(--lit-c) var(--hue));
    color: var(--ink);
    outline-color: var(--ring);
    /* The name of the town is right above. */
    box-shadow: 0 calc(10 * var(--u)) calc(40 * var(--u) * var(--highlight, 1)) calc(4 * var(--u) * var(--highlight, 1)) var(--halo);
  }

  .days b {
    grid-column: 1 / -1;
    font-weight: 650;
  }

  .days .icon {
    grid-row: 2 / span 2;
    width: calc(64 * var(--u));
    height: calc(64 * var(--u));
  }

  .range {
    display: flex;
    gap: calc(12 * var(--u));
  }

  .range strong {
    color: var(--ink);
    font-weight: 700;
  }

  .days .rain {
    min-height: 1.2em;
    font-size: calc(28 * var(--u));
    line-height: 1.2;
  }

  .detail {
    position: absolute;
    inset: calc(306 * var(--u)) calc(96 * var(--u)) auto;
    display: flex;
    align-items: center;
    height: calc(218 * var(--u));
  }

  .sky {
    flex: none;
    width: calc(150 * var(--u));
    height: calc(150 * var(--u));
  }

  .words {
    flex: none;
    width: calc(330 * var(--u));
    margin-left: calc(30 * var(--u));
  }

  .words strong {
    font-size: calc(124 * var(--u));
    font-weight: 700;
    letter-spacing: -0.04em;
    line-height: 1;
  }

  .words small {
    margin-left: calc(22 * var(--u));
    color: var(--ink-soft);
    font-size: calc(56 * var(--u));
    font-weight: 600;
    letter-spacing: normal;
  }

  .words p {
    font-size: calc(36 * var(--u));
    font-weight: 600;
    line-height: 1.2;
  }

  .facts {
    flex: 1;
    display: grid;
    gap: calc(18 * var(--u));
  }

  dl {
    display: grid;
    grid-template-columns: repeat(5, 1fr);
    column-gap: calc(20 * var(--u));
    white-space: nowrap;
  }

  dt,
  .note {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-weight: 500;
    line-height: 1.2;
  }

  dd {
    font-size: calc(36 * var(--u));
    font-weight: 650;
    line-height: 1.2;
  }

  .hours {
    position: absolute;
    inset: calc(536 * var(--u)) calc(96 * var(--u)) auto;
    padding: calc(16 * var(--u)) 0;
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 7%, transparent);
    font-size: calc(30 * var(--u));
    font-weight: 600;
  }

  .row {
    position: relative;
    display: grid;
    grid-template-columns: calc(228 * var(--u)) repeat(var(--count), 1fr);
    align-items: center;
    height: calc(42 * var(--u));
    padding-right: calc(16 * var(--u));
  }

  .row i {
    padding-left: calc(28 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-style: normal;
    font-weight: 500;
  }

  .row small {
    margin-left: calc(10 * var(--u));
    font-size: inherit;
  }

  .row span {
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .row .pollutants {
    grid-column: 2 / -1;
    justify-content: flex-start;
    padding-left: calc(20 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    white-space: pre;
  }

  .times span {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-weight: 500;
  }

  .icons {
    height: calc(52 * var(--u));
  }

  .icons :global(svg) {
    width: calc(48 * var(--u));
    height: calc(48 * var(--u));
  }

  .curve {
    height: calc(96 * var(--u));
  }

  /* The curve keeps to the bottom, each number stands above it. */
  .curve svg {
    position: absolute;
    left: calc(228 * var(--u));
    right: calc(16 * var(--u));
    bottom: calc(14 * var(--u));
    width: calc(100% - 244 * var(--u));
    height: calc(36 * var(--u));
    overflow: visible;
  }

  .curve path {
    fill: none;
    stroke: var(--ink);
    stroke-width: calc(4 * var(--u));
    stroke-linecap: round;
    stroke-linejoin: round;
    vector-effect: non-scaling-stroke;
  }

  .curve b {
    align-self: end;
    justify-self: center;
    margin-bottom: calc(24 * var(--u));
    font-size: calc(32 * var(--u));
    font-weight: 700;
    line-height: 1;
    transform: translateY(calc(var(--height) * -36 * var(--u)));
  }

  /* The likelier, the bluer; the number says how much. */
  .chances span {
    align-self: stretch;
    margin: calc(2 * var(--u)) calc(1 * var(--u));
    border-radius: calc(4 * var(--u));
    background: oklch(0.55 0.15 250 / calc(var(--chance) * 0.85));
  }

  .arrow {
    width: calc(24 * var(--u));
    height: calc(24 * var(--u));
    margin-right: calc(8 * var(--u));
    fill: none;
    stroke: var(--ink-soft);
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  footer {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(30 * var(--u));
    display: flex;
    align-items: center;
    justify-content: space-between;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }
</style>
