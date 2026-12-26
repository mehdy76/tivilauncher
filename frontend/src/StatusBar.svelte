<script lang="ts">
  import AlertIcon from "./AlertIcon.svelte";
  import type { HomeView } from "./types";
  import WeatherIcon from "./WeatherIcon.svelte";

  let { view }: { view: HomeView } = $props();

  // Next to an application in the corner, there is no room for more.
  const facts = $derived(view.alerts.length > 0 || view.aside || view.place === "raised" ? [] : (view.weather?.facts ?? []));
</script>

<div class={["bar", { aside: view.aside }]}>
  <ul class="alerts" role="status">
    {#each view.alerts as alert (alert)}
      <li>
        <AlertIcon />
        {alert}
      </li>
    {/each}
  </ul>
  {#if view.weather}
    <section>
      <span class="icon"><WeatherIcon condition={view.weather.condition} day={view.weather.day} /></span>
      <div>
        <strong>{view.weather.temperature}</strong>
        <p>{view.weather.words}</p>
      </div>
    </section>
    {#if facts.length > 0}
      <dl>
        {#each facts as { label, value, level } (label)}
          <div><dt>{label}</dt><dd data-level={level}>{value}</dd></div>
        {/each}
      </dl>
    {/if}
  {/if}
  <div class="now">
    <time>{view.clock}</time>
    <p>{view.date}</p>
  </div>
</div>

<style>
  .bar {
    position: absolute;
    z-index: 100;
    top: calc(48 * var(--u));
    right: calc(96 * var(--u));
    display: flex;
    align-items: flex-start;
    gap: calc(52 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-weight: 500;
    line-height: 1.2;
    white-space: nowrap;
  }

  /* Next to the application in the corner. */
  .aside {
    right: calc(776 * var(--u));
  }

  .alerts {
    display: grid;
    gap: calc(6 * var(--u));
    margin: 0;
    padding: calc(5 * var(--u)) 0 0;
    list-style: none;
  }

  li {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: calc(14 * var(--u));
    color: var(--alert);
  }

  section {
    display: flex;
    align-items: center;
    gap: calc(22 * var(--u));
  }

  .icon {
    width: calc(88 * var(--u));
    height: calc(88 * var(--u));
  }

  strong,
  time {
    display: block;
    color: var(--ink);
    font-size: calc(60 * var(--u));
    font-weight: 650;
    letter-spacing: -0.02em;
    line-height: 1;
  }

  p,
  dl,
  dd {
    margin: 0;
  }

  p {
    margin-top: calc(8 * var(--u));
  }

  /* Two rows of three. */
  dl {
    display: grid;
    grid-template-rows: repeat(2, auto);
    grid-auto-flow: column;
    gap: calc(14 * var(--u)) calc(36 * var(--u));
    padding-top: calc(12 * var(--u));
  }

  dl div {
    display: flex;
    gap: calc(12 * var(--u));
  }

  dd {
    color: var(--ink);
    font-weight: 650;
  }

  .now {
    text-align: right;
  }
</style>
