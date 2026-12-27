<script lang="ts">
  import type { Entry } from "../screens/entry.svelte";
  import Cap from "../input/Cap.svelte";
  import { device } from "../input/device.svelte";
  import { keyAt, keyButtons, type KeyAction } from "../screens/keyboard";

  /** A keyboard at the bottom, for the page to stay visible. */
  let { entry, title, labels, secret = false }: { entry: Entry; title: string; labels: Record<KeyAction, string>; secret?: boolean } = $props();

  const focused = $derived(keyAt(entry.board, entry.place));
  const character = $derived("character" in focused ? focused.character : undefined);
  const action = $derived("action" in focused ? focused.action : undefined);
  const value = $derived(secret ? "•".repeat([...entry.value].length) : entry.value);
</script>

<div class="panel" role="dialog" aria-label={title}>
  <p class="title">{title}</p>
  <p class="value"><span>{value}<i></i></span></p>
  <div class="keys">
    {#each entry.board.rows as row, r (r)}
      {#each row as key (key)}
        <span class={{ focused: key === character }} aria-current={key === character}>{entry.upper ? key.toLocaleUpperCase() : key}</span>
      {/each}
    {/each}
    {#each entry.board.actions as { id, span } (id)}
      <span class={["wide", { focused: id === action, on: id === "shift" && entry.upper }]} style:--span={span} aria-current={id === action}>{#if device.pad}<kbd><Cap name={keyButtons[id]} /></kbd>{/if}{labels[id]}</span>
    {/each}
  </div>
</div>

<style>
  .panel {
    position: absolute;
    inset: auto 0 0;
    padding: calc(28 * var(--u)) calc(260 * var(--u)) calc(44 * var(--u));
    background: var(--panel);
    animation: arrive 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  @keyframes arrive {
    from { transform: translateY(20%); opacity: 0; }
  }

  p {
    margin: 0;
  }

  .title {
    margin-bottom: calc(12 * var(--u));
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .value {
    display: flex;
    justify-content: flex-end;
    height: calc(76 * var(--u));
    margin-bottom: calc(20 * var(--u));
    padding: 0 calc(28 * var(--u));
    border-radius: calc(16 * var(--u));
    background: color-mix(in oklab, var(--ink) 10%, transparent);
    font-size: calc(42 * var(--u));
    font-weight: 600;
    line-height: calc(76 * var(--u));
    white-space: pre;
    overflow: hidden;
  }

  /* A long text shows its end, where the typing goes on. */
  .value span {
    flex: none;
    min-width: 100%;
  }

  .value i {
    display: inline-block;
    width: calc(3 * var(--u));
    height: 1em;
    margin-left: calc(6 * var(--u));
    background: var(--ink);
    vertical-align: -0.12em;
  }

  .keys {
    display: grid;
    grid-template-columns: repeat(10, 1fr);
    gap: calc(10 * var(--u));
  }

  .keys span {
    height: calc(70 * var(--u));
    border-radius: calc(14 * var(--u));
    background: color-mix(in oklab, var(--ink) 7%, transparent);
    color: var(--ink-soft);
    font-size: calc(38 * var(--u));
    line-height: calc(70 * var(--u));
    text-align: center;
  }

  .keys .wide {
    grid-column: span var(--span);
    font-size: calc(32 * var(--u));
  }

  .keys kbd {
    margin-right: calc(14 * var(--u));
    background: color-mix(in oklab, currentColor 18%, transparent);
    color: inherit;
    font: inherit;
    font-size: calc(25 * var(--u));
    line-height: 1;
  }

  .keys .on {
    color: var(--ink);
    background: color-mix(in oklab, var(--ink) 25%, transparent);
  }

  .keys .focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    font-weight: 700;
    transform: scale(1.06);
  }
</style>
