<script lang="ts">
  import ActionHint from "../ActionHint.svelte";
  import type { WeatherView } from "../types";
  import WeatherIcon from "../WeatherIcon.svelte";
  import Screen from "./Screen.svelte";

  let { view, open, clock }: { view: WeatherView; open: boolean; clock: string } = $props();
</script>

<Screen {view} {open} {clock}>
  {#if view.now}
    <section class="now">
      <div class="sky">
        <span><WeatherIcon condition={view.now.condition} day={view.now.day} /></span>
        <strong>{view.now.temperature}</strong>
      </div>
      <p>{view.now.words}</p>
      <dl>
        {#each view.now.facts as { label, value } (label)}
          <div><dt>{label}</dt><dd>{value}</dd></div>
        {/each}
      </dl>
    </section>
  {/if}
  <ul class="days">
    {#each view.days as day (day.name)}
      <li>
        <b>{day.name}</b>
        <span class="rain">{day.rain}</span>
        <span class="icon"><WeatherIcon condition={day.condition} /></span>
        <span class="min">{day.min}</span>
        <span class="max">{day.max}</span>
      </li>
    {/each}
  </ul>
  <ul class="hours">
    {#each view.hours as hour (hour.time)}
      <li>
        <span>{hour.time}</span>
        <span class="icon"><WeatherIcon condition={hour.condition} day={hour.day} /></span>
        <b>{hour.temperature}</b>
        <span class="rain">{hour.rain}</span>
      </li>
    {/each}
  </ul>
  <footer><ActionHint action={view.change} /><span>{view.credit}</span></footer>
</Screen>

<style>
  .now {
    position: absolute;
    left: calc(96 * var(--u));
    top: calc(168 * var(--u));
    width: calc(780 * var(--u));
  }

  .sky {
    display: flex;
    align-items: center;
    gap: calc(48 * var(--u));
  }

  .sky span {
    width: calc(220 * var(--u));
    height: calc(220 * var(--u));
  }

  .sky strong {
    font-size: calc(200 * var(--u));
    font-weight: 700;
    letter-spacing: -0.04em;
    line-height: 1.1;
  }

  p,
  dl,
  dd,
  ul {
    margin: 0;
    padding: 0;
  }

  .now p {
    font-size: calc(48 * var(--u));
    font-weight: 600;
  }

  dl {
    display: flex;
    flex-wrap: wrap;
    gap: calc(16 * var(--u)) calc(44 * var(--u));
    margin-top: calc(28 * var(--u));
    font-size: calc(32 * var(--u));
  }

  dt {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }

  dd {
    font-weight: 650;
  }

  ul {
    position: absolute;
    list-style: none;
  }

  .icon {
    width: calc(52 * var(--u));
    height: calc(52 * var(--u));
  }

  .rain {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }

  .days {
    right: calc(96 * var(--u));
    top: calc(160 * var(--u));
    width: calc(860 * var(--u));
    font-size: calc(36 * var(--u));
  }

  .days li {
    display: grid;
    grid-template-columns: 1fr calc(100 * var(--u)) calc(52 * var(--u)) calc(100 * var(--u)) calc(100 * var(--u));
    align-items: center;
    gap: calc(28 * var(--u));
    height: calc(76 * var(--u));
  }

  .days span {
    text-align: right;
  }

  .days .min {
    color: var(--ink-soft);
  }

  .days .max,
  b {
    font-weight: 650;
  }

  .hours {
    inset: calc(724 * var(--u)) calc(96 * var(--u)) auto;
    display: grid;
    grid-template-columns: repeat(12, 1fr);
    padding: calc(24 * var(--u)) 0;
    border-radius: calc(20 * var(--u));
    background: oklch(1 0 0 / 0.07);
    font-size: calc(34 * var(--u));
  }

  .hours li {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: calc(8 * var(--u));
    min-height: calc(200 * var(--u));
  }

  .hours li > span:first-child {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }

  footer {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(38 * var(--u));
    display: flex;
    align-items: center;
    justify-content: space-between;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }
</style>
