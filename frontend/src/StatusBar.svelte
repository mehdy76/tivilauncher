<script lang="ts">
  import AlertIcon from "./AlertIcon.svelte";
  import LineIcon from "./LineIcon.svelte";
  import type { HomeView } from "./types";

  let { view }: { view: HomeView } = $props();

  // Next to an application in the corner, there is no room for more.
  const room = $derived(view.alerts.length === 0 && !view.aside && view.place !== "raised");
  const facts = $derived(room ? (view.glance?.facts ?? []) : []);
  const other = $derived(room ? view.other : undefined);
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
{:else if other || pairs.length > 0}
  <div class="facts fits">
    {#if other}
      <div class="other">
        <span class="icon"><LineIcon path={other.icon} /></span>
        <div>
          <div class="value"><strong>{other.value}</strong>{#if other.place}<span>{other.place}</span>{/if}</div>
          <p>{other.words}</p>
        </div>
      </div>
    {/if}
    {#each pairs as pair (pair[0]!.label)}
      <dl>
        {#each pair as { label, value, level, heading } (label)}
          <div><dt>{label}</dt><dd data-level={level}>{value}{#if heading !== undefined}<svg class="arrow" viewBox="0 0 24 24" style:rotate="{heading}deg" aria-hidden="true"><path d="M12 21V4M5 11l7-7 7 7" /></svg>{/if}</dd></div>
        {/each}
      </dl>
    {/each}
  </div>
{/if}
<div class={["bar", "fits", view.aside]}>
  {#if view.glance}
    <span class="icon"><LineIcon path={view.glance.icon} /></span>
  {/if}
  <!-- Line by line: a long town takes the room that the clock leaves above the date. -->
  <div class="lines">
    <div class="line">
      {#if view.glance}
        <div class="value"><strong>{view.glance.value}</strong>{#if view.glance.place}<span>{view.glance.place}</span>{/if}</div>
      {/if}
      <time>{view.clock}</time>
    </div>
    <div class="line">
      {#if view.glance}<p class="words">{view.glance.words}</p>{/if}
      <p class="date">{view.date}</p>
    </div>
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
    align-items: center;
    gap: calc(20 * var(--u));
    /* The tabs are not far. */
    max-width: calc(664 * var(--u));
  }

  .lines {
    min-width: 0;
  }

  .line {
    display: flex;
    justify-content: space-between;
    gap: calc(48 * var(--u));
  }

  .line:first-child {
    gap: calc(30 * var(--u));
  }

  time,
  .date {
    margin-left: auto;
  }

  /* An application covers the corner on the right: the clock comes first. */
  .bar.right {
    right: auto;
    left: calc(96 * var(--u));
    display: grid;
    grid-template-columns: auto auto minmax(0, auto);
    gap: 0;
  }

  .right .lines,
  .right .line {
    display: contents;
  }

  .right time,
  .right .date {
    grid-column: 1;
    margin-left: 0;
  }

  .right .icon {
    grid-area: 1 / 2 / 3 / 3;
    margin: 0 calc(20 * var(--u)) 0 calc(48 * var(--u));
  }

  .right .value,
  .right .words {
    grid-column: 3;
  }

  .right .value,
  .right time {
    grid-row: 1;
  }

  .right p {
    grid-row: 2;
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
    max-width: calc(660 * var(--u));
    height: calc(100 * var(--u));
    overflow: hidden;
  }

  /* As large as what is on the right. */
  .other {
    display: flex;
    align-items: center;
    gap: calc(20 * var(--u));
    height: calc(84 * var(--u));
    margin-right: calc(14 * var(--u));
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

  .value {
    display: flex;
    align-items: baseline;
    gap: calc(14 * var(--u));
    min-width: 0;
  }

  .value span {
    overflow: hidden;
    color: var(--ink);
    font-weight: 650;
    text-overflow: ellipsis;
  }

  .arrow {
    width: 0.8em;
    height: 0.8em;
    margin-left: 0.3em;
    vertical-align: -0.06em;
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .icon {
    flex: none;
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
</style>
