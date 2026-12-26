<script lang="ts">
  import AlertIcon from "./AlertIcon.svelte";
  import type { HomeView } from "./types";
  import WeatherIcon from "./WeatherIcon.svelte";

  let { view }: { view: HomeView } = $props();
</script>

<div class={["bar", { aside: view.aside }]}>
  <ul role="status">
    {#each view.alerts as alert (alert)}
      <li>
        <AlertIcon />
        {alert}
      </li>
    {/each}
  </ul>
  {#if view.weather}
    <p><span><WeatherIcon condition={view.weather.condition} day={view.weather.day} /></span>{view.weather.temperature}</p>
  {/if}
  <time>{view.clock}</time>
</div>

<style>
  .bar {
    position: absolute;
    z-index: 100;
    top: calc(54 * var(--u));
    right: calc(96 * var(--u));
    display: flex;
    align-items: flex-start;
    gap: calc(56 * var(--u));
  }

  /* Next to the application in the corner. */
  .aside {
    right: calc(776 * var(--u));
  }

  ul {
    display: grid;
    gap: calc(10 * var(--u));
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
    font-size: calc(28 * var(--u));
    font-weight: 500;
  }

  p {
    display: flex;
    align-items: center;
    gap: calc(14 * var(--u));
    margin: 0;
  }

  p span {
    width: calc(46 * var(--u));
    height: calc(46 * var(--u));
  }

  p,
  time {
    color: var(--ink-soft);
    font-size: calc(44 * var(--u));
    font-weight: 500;
    line-height: 1;
  }
</style>
