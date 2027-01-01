<script lang="ts">
  import Help from "../../screens/Help.svelte";
  import Screen from "../../screens/Screen.svelte";
  import Switch from "../../screens/Switch.svelte";
  import type { CarView } from "./types";

  let { view, open, clock }: { view: CarView; open: boolean; clock: string } = $props();
</script>

<Screen {view} {open} {clock} full>
  {#if view.battery}
    {const { value, percent, low, charging, words, range } = $derived(view.battery)}
    <section class={{ low, charging }}>
      <strong>{value}</strong>
      <div class="bar"><span style:width="{percent}%"></span></div>
      <p class="range">{range}</p>
      <p>{words}</p>
      <dl>
        {#each view.facts as { label, value } (label)}<div><dt>{label}</dt><dd>{value}</dd></div>{/each}
      </dl>
      <p class="told">{view.told}</p>
    </section>
  {/if}
  <ul data-hover>
    {#each view.rows as row, i (row.id)}
      <li class={{ focused: i === view.focused }} aria-current={i === view.focused} data-i={i} data-id={row.id}>
        <span>{row.label}</span>
        <em class={{ turns: row.turns }}>
          {#if row.level !== undefined}<i aria-hidden="true">{#each [1, 2, 3] as step (step)}<b class={{ on: step <= row.level }}></b>{/each}</i>{/if}
          {row.value}
          {#if row.on !== undefined}<Switch on={row.on} />{/if}
        </em>
      </li>
    {/each}
  </ul>
  <div class="help"><Help text={view.help} alert={view.alert} /></div>
</Screen>

<style>
  section {
    position: absolute;
    inset: calc(220 * var(--u)) auto auto calc(96 * var(--u));
    width: calc(640 * var(--u));
    font-size: calc(36 * var(--u));
    font-weight: 600;
    line-height: 1.35;
  }

  p,
  dl,
  dd {
    margin: 0;
  }

  strong {
    display: block;
    font-size: calc(200 * var(--u));
    font-weight: 700;
    letter-spacing: -0.04em;
    line-height: 1;
    white-space: nowrap;
  }

  .bar {
    height: calc(28 * var(--u));
    margin: calc(28 * var(--u)) 0;
    overflow: hidden;
    border-radius: 99px;
    background: color-mix(in oklab, var(--ink) 16%, transparent);
  }

  .bar span {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--ink);
  }

  .low .bar span {
    background: var(--alert);
  }

  .range {
    font-size: calc(56 * var(--u));
    font-weight: 700;
    line-height: 1.2;
  }

  dl {
    display: flex;
    gap: calc(72 * var(--u));
    margin-top: calc(40 * var(--u));
  }

  dt,
  .told {
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    font-weight: 500;
  }

  .told {
    margin-top: calc(32 * var(--u));
  }

  ul {
    position: absolute;
    inset: calc(220 * var(--u)) calc(96 * var(--u)) auto calc(840 * var(--u));
    display: grid;
    gap: calc(12 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: calc(28 * var(--u));
    height: calc(100 * var(--u));
    padding: 0 calc(36 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 6%, transparent);
    font-size: calc(38 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  em,
  i {
    display: flex;
    align-items: center;
    font-style: normal;
  }

  em {
    gap: calc(24 * var(--u));
  }

  i {
    gap: calc(8 * var(--u));
  }

  i b {
    width: calc(34 * var(--u));
    height: calc(14 * var(--u));
    border-radius: 99px;
    background: color-mix(in oklab, currentColor 24%, transparent);
  }

  i .on {
    background: currentColor;
  }

  /* In line with the rest. */
  .help {
    position: absolute;
    inset: 0 calc(24 * var(--u));
    pointer-events: none;
  }

  .focused {
    color: var(--ground);
    background: var(--ink);
  }

  /* The arrows that change it. */
  .focused .turns::before,
  .focused .turns::after {
    content: "‹";
    font-size: calc(52 * var(--u));
    line-height: 1;
  }

  .focused .turns::after {
    content: "›";
  }
</style>
