<script lang="ts">
  import AlertIcon from "../AlertIcon.svelte";
  import Cap from "../input/Cap.svelte";
  import { device } from "../input/device.svelte";
  import Phrase from "../input/Phrase.svelte";
  import type { KeyboardView } from "../types";
  import { keyAt, keyButtons } from "./keyboard";
  import Screen from "./Screen.svelte";

  let { view, open, clock }: { view: KeyboardView; open: boolean; clock: string } = $props();

  const focused = $derived(keyAt(view.board, view.place));
  const character = $derived("character" in focused ? focused.character : undefined);
  const action = $derived("action" in focused ? focused.action : undefined);
  // The first column of each wide key, for a click to find it.
  const columns = $derived(view.board.actions.map((_, i) => view.board.actions.slice(0, i).reduce((sum, { span }) => sum + span, 0)));
</script>

<Screen {view} {open} {clock} full>
  <div class="content" data-hover>
    <p class={["value", { empty: !view.value }]}><span>{view.value || view.placeholder}</span></p>
    <p class={["message", { alert: view.alert }]} role="status">
      {#if view.alert}<AlertIcon />{/if}<Phrase text={view.message} />
    </p>
    <div class={["keys", { many: view.board.rows.length > 5, full: view.board.rows.length > 6 }]}>
      {#each view.board.rows as row, r (r)}
        {#each row as key, c (key)}
          <span class={{ focused: key === character }} aria-current={key === character} data-row={r} data-i={c}>{view.upper ? key.toLocaleUpperCase() : key}</span>
        {/each}
      {/each}
      {#each view.board.actions as { id, span }, i (id)}
        <span
          class={["wide", { focused: id === action, on: id === "shift" && view.upper }]}
          style:--span={span}
          aria-current={id === action}
          data-row={view.board.rows.length}
          data-i={columns[i]}>{#if device.pad}<kbd><Cap name={keyButtons[id]} /></kbd>{/if}{view.labels[id]}</span>
      {/each}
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
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 10%, transparent);
    font-size: calc(48 * var(--u));
    font-weight: 600;
    line-height: calc(100 * var(--u));
    white-space: pre;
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

  /* With all the signs of an address and the accents. */
  .many {
    --key-height: 82;
  }

  /* With every sign of a password. */
  .full {
    --key-height: 70;
  }

  .keys span {
    height: calc(var(--key-height, 100) * var(--u));
    border-radius: var(--round-tile);
    background: color-mix(in oklab, var(--ink) 7%, transparent);
    box-shadow: inset 0 0 0 calc(2 * var(--u)) var(--line);
    color: var(--ink-soft);
    font-size: calc(44 * var(--u));
    line-height: calc(var(--key-height, 100) * var(--u));
    text-align: center;
  }

  .keys .wide {
    grid-column: span var(--span);
    font-size: calc(36 * var(--u));
  }

  .keys kbd {
    margin-right: calc(16 * var(--u));
    background: color-mix(in oklab, currentColor 18%, transparent);
    color: inherit;
    font: inherit;
    font-size: calc(26 * var(--u));
    line-height: 1;
  }

  .keys .on {
    background: color-mix(in oklab, var(--ink) 24%, transparent);
    color: var(--ink);
  }

  .keys .focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    font-weight: 700;
    transform: scale(1.06);
  }
</style>
