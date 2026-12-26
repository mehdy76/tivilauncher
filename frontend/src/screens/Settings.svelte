<script lang="ts">
  import type { SettingsView } from "../types";
  import Screen from "./Screen.svelte";

  let { view, open, clock, floating = false }: { view: SettingsView; open: boolean; clock: string; floating?: boolean } = $props();

  // Seven rows fit, or six in a panel, and the edge of the next one tells that there
  // is more.
  const fit = $derived(floating ? 6 : 7);
  const row = $derived(Math.max(0, Math.min(view.focused - fit + 2, view.items.length - fit)));
</script>

<Screen {view} {open} {clock} {floating}>
  <div class={["window", { floating }]}>
  <ul style:--row={row}>
    {#each view.items as item, i (item.id)}
      <li class={{ focused: i === view.focused, choice: item.choice }} aria-current={i === view.focused} data-i={i}>
        <span>{item.label}</span>
        <strong>
          {#if item.action}{#if !floating}<kbd>{item.action.button}</kbd>{/if}{item.action.label}{:else}{item.value}{/if}
        </strong>
      </li>
    {/each}
  </ul>
  </div>
</Screen>

<style>
  .window {
    position: absolute;
    inset: calc(170 * var(--u)) 0 0;
    overflow: hidden;
  }

  .window.floating {
    inset: calc(140 * var(--u)) 0 0;
  }

  .floating ul {
    padding-inline: calc(36 * var(--u));
  }

  ul {
    transform: translateY(calc(var(--row) * -114 * var(--u)));
    transition: transform var(--move);
    display: grid;
    gap: calc(10 * var(--u));
    margin: 0;
    padding: calc(20 * var(--u)) calc(60 * var(--u));
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: calc(48 * var(--u));
    height: calc(104 * var(--u));
    padding: 0 calc(36 * var(--u));
    border-radius: calc(20 * var(--u));
    color: var(--ink-soft);
    font-size: calc(38 * var(--u));
    white-space: nowrap;
  }

  strong {
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    font-weight: 600;
  }

  li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: scale(var(--row-scale));
    font-weight: 650;
  }

  kbd {
    padding: calc(9 * var(--u)) calc(22 * var(--u));
    border-radius: calc(999 * var(--u));
    background: var(--key-ink);
    color: var(--key);
    font: inherit;
    font-size: calc(30 * var(--u));
    line-height: 1.2;
  }

  /* In line with the values that have arrows. */
  li:not(.choice) strong {
    margin-right: calc(47 * var(--u));
  }

  /* Left and right go through the values. */
  .choice strong::before,
  .choice strong::after {
    width: calc(14 * var(--u));
    height: calc(14 * var(--u));
    border: solid currentColor;
    border-width: calc(5 * var(--u)) calc(5 * var(--u)) 0 0;
    content: "";
    visibility: hidden;
  }

  .choice strong::before {
    transform: rotate(-135deg);
  }

  .choice strong::after {
    transform: rotate(45deg);
  }

  .choice.focused strong::before,
  .choice.focused strong::after {
    visibility: visible;
  }
</style>
