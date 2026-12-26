<script lang="ts">
  import AlertIcon from "../AlertIcon.svelte";
  import type { KeyboardView } from "../types";
  import { keyAt, keyRows } from "./keyboard";
  import Screen from "./Screen.svelte";

  let { view, open, clock }: { view: KeyboardView; open: boolean; clock: string } = $props();

  const focused = $derived(keyAt(view.place));
</script>

<Screen {view} {open} {clock}>
  <div class="content">
    <p class={["value", { empty: !view.value }]}><span>{view.value || view.placeholder}</span></p>
    <p class={["message", { alert: view.alert }]} role="status">
      {#if view.alert}<AlertIcon />{/if}{view.message}
    </p>
    <div class="keys">
      {#each keyRows.flat() as key (key)}
        <span class={{ focused: key === focused }} aria-current={key === focused}>{key}</span>
      {/each}
      <span class={["wide", { focused: focused === "delete" }]} aria-current={focused === "delete"}>{view.erase}</span>
      <span class={["wide", { focused: focused === "done" }]} aria-current={focused === "done"}>{view.done}</span>
    </div>
  </div>
</Screen>

<style>
  .content {
    position: absolute;
    inset: calc(180 * var(--u)) calc(96 * var(--u)) auto;
  }

  .value,
  .message {
    margin: 0;
  }

  .value {
    display: flex;
    justify-content: flex-end;
    height: calc(100 * var(--u));
    padding: 0 calc(36 * var(--u));
    border-radius: calc(20 * var(--u));
    background: oklch(1 0 0 / 0.1);
    font-size: calc(48 * var(--u));
    font-weight: 600;
    line-height: calc(100 * var(--u));
    white-space: nowrap;
    overflow: hidden;
  }

  /* A long address shows its end, where the typing goes on. */
  .value span {
    flex: none;
    min-width: 100%;
  }

  .empty {
    color: var(--ink-soft);
    font-weight: 400;
  }

  .message {
    display: flex;
    align-items: center;
    gap: calc(14 * var(--u));
    height: calc(80 * var(--u));
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
  }

  .alert {
    color: var(--alert);
  }

  .keys {
    display: grid;
    grid-template-columns: repeat(10, 1fr);
    gap: calc(14 * var(--u));
  }

  .keys span {
    height: calc(100 * var(--u));
    border-radius: calc(16 * var(--u));
    background: oklch(1 0 0 / 0.07);
    color: var(--ink-soft);
    font-size: calc(44 * var(--u));
    line-height: calc(100 * var(--u));
    text-align: center;
  }

  .keys .wide {
    grid-column: span 5;
    font-size: calc(36 * var(--u));
  }

  .keys .focused {
    background: var(--key);
    color: var(--key-ink);
    font-weight: 700;
    transform: scale(1.06);
  }
</style>
