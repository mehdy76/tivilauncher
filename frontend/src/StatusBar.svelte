<script lang="ts">
  import AlertIcon from "./AlertIcon.svelte";
  import type { HomeView } from "./types";
  import WeatherIcon from "./WeatherIcon.svelte";

  let { view }: { view: HomeView } = $props();

  // Next to an application in the corner, there is no room for more.
  const facts = $derived(view.alerts.length > 0 || view.aside || view.place === "raised" ? [] : (view.weather?.facts ?? []));
  /** Two of them above each other. */
  const pairs = $derived(facts.flatMap((_, i) => (i % 2 === 0 ? [facts.slice(i, i + 2)] : [])));
</script>

<!-- The tabs are in the middle. -->
{#if view.alerts.length > 0}
  <ul class={["alerts", view.aside]} role="status">
    {#each view.alerts as alert (alert)}
      <li>
        <AlertIcon />
        {alert}
      </li>
    {/each}
  </ul>
{:else if pairs.length > 0}
  <div class="facts">
    {#each pairs as pair (pair[0]!.label)}
      <dl>
        {#each pair as { label, value, level } (label)}
          <div><dt>{label}</dt><dd data-level={level}>{value}</dd></div>
        {/each}
      </dl>
    {/each}
  </div>
{/if}
<div class={["bar", view.aside]}>
  {#if view.weather}
    <section>
      <span class="icon"><WeatherIcon condition={view.weather.condition} day={view.weather.day} /></span>
      <div>
        <strong>{view.weather.temperature}</strong>
        <p>{view.weather.words}</p>
      </div>
    </section>
  {/if}
  <div class="now">
    <time>{view.clock}</time>
    <p>{view.date}</p>
  </div>
</div>

<style>
  .bar,
  .facts,
  .alerts {
    position: absolute;
    z-index: 100;
    top: calc(48 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-weight: 500;
    line-height: 1.2;
    white-space: nowrap;
  }

  .bar {
    right: calc(96 * var(--u));
    display: flex;
    align-items: flex-start;
    gap: calc(48 * var(--u));
  }

  /* An application covers the corner on the right. */
  .bar.right {
    right: auto;
    left: calc(96 * var(--u));
    flex-direction: row-reverse;
  }

  .facts,
  .alerts {
    left: calc(96 * var(--u));
    margin: 0;
    padding: calc(5 * var(--u)) 0 0;
    list-style: none;
  }

  /* Those that do not fit before the tabs are left out. */
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: calc(22 * var(--u));
    max-width: calc(644 * var(--u));
    height: calc(84 * var(--u));
    overflow: hidden;
  }

  dl {
    display: grid;
    align-content: start;
    gap: calc(14 * var(--u));
    height: calc(84 * var(--u));
  }

  dl div {
    display: flex;
    gap: calc(10 * var(--u));
  }

  dd {
    color: var(--ink);
    font-weight: 650;
  }

  .alerts {
    display: grid;
    gap: calc(4 * var(--u));
    max-width: calc(664 * var(--u));
  }

  /* Under the clock, which took their place, or on its side. */
  .alerts.right {
    top: calc(160 * var(--u));
  }

  .alerts.left {
    top: calc(160 * var(--u));
    right: calc(96 * var(--u));
    left: auto;
  }

  li {
    display: flex;
    align-items: center;
    gap: calc(14 * var(--u));
    color: var(--alert);
  }

  section {
    display: flex;
    align-items: center;
    gap: calc(20 * var(--u));
  }

  .icon {
    width: calc(88 * var(--u));
    height: calc(88 * var(--u));
  }

  strong,
  time {
    display: block;
    color: var(--ink);
    font-family: var(--display);
    font-size: calc(60 * var(--u));
    font-weight: var(--display-weight);
    font-variant-numeric: tabular-nums lining-nums;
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

  .now {
    text-align: right;
  }

  .right .now {
    text-align: left;
  }
</style>
