<script lang="ts">
  import type { TabsView } from "./types";
  import Shoulder from "./input/Shoulder.svelte";

  /** With reachable, an arrow tells that Up leads here. */
  let { view, reachable }: { view: TabsView; reachable: boolean } = $props();
</script>

<nav class={["fits", { focused: view.focused }]}>
  {#if !view.focused}<Shoulder name="LB" tight />{/if}
  <svg class={{ shown: reachable && !view.focused }} viewBox="0 0 24 24" aria-hidden="true"><path d="m5 15 7-7 7 7" /></svg>
  {#each view.items as { id, label }, i (id)}
    {const selected = $derived(id === view.selected)}
    <span class={{ selected }} aria-current={selected} data-row="-1" data-i={i} data-pick>{label}</span>
  {/each}
  {#if !view.focused}<Shoulder name="RB" tight />{/if}
</nav>

<style>
  /* Between what the bar of the clock says on the left and on the right. */
  nav {
    position: absolute;
    z-index: 101;
    top: calc(52 * var(--u));
    left: 50%;
    display: flex;
    gap: calc(8 * var(--u));
    transform: translateX(-50%);
  }

  span {
    position: relative;
    padding: 0 calc(28 * var(--u));
    border-radius: var(--round-row);
    color: var(--ink-soft);
    font-size: calc(36 * var(--u));
    font-weight: 650;
    line-height: calc(68 * var(--u));
    white-space: nowrap;
  }

  .selected {
    color: var(--ink);
  }

  /* Which page this is, while the focus is in it. */
  .selected::after {
    position: absolute;
    inset: auto calc(28 * var(--u)) calc(3 * var(--u));
    height: calc(5 * var(--u));
    border-radius: calc(3 * var(--u));
    background: var(--ink);
    content: "";
  }

  .focused .selected {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  .focused .selected::after {
    display: none;
  }

  svg {
    position: absolute;
    top: calc(-34 * var(--u));
    left: 50%;
    width: calc(34 * var(--u));
    height: calc(34 * var(--u));
    margin-left: calc(-17 * var(--u));
    fill: none;
    stroke: var(--ink-soft);
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
    opacity: 0;
    transition: opacity 200ms ease-out;
  }

  .shown {
    opacity: 1;
  }
</style>
