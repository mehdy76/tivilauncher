<script lang="ts">
  import AlertIcon from "../AlertIcon.svelte";
  import type { Row } from "../types";
  import Switch from "./Switch.svelte";
  import Phrase from "../input/Phrase.svelte";

  /** height is that of the window on the list, in 1080p pixels. */
  let { rows, focused, height }: { rows: Row[]; focused: number; height: number } = $props();

  // Heights are known, and never measured: a hidden screen has none.
  const ends = $derived.by(() => {
    let end = 0;
    return rows.map(({ heading, note }) => (end += (heading ? 54 : 0) + (note ? 108 : 80) + 6));
  });
  /** The next row stays in sight, which tells that there is more. */
  const shift = $derived(Math.max(0, (ends[focused + 1] ?? ends.at(-1) ?? 0) - height));
  const below = $derived((ends.at(-1) ?? 0) - 6 - shift > height);
</script>

<div class={["window", { above: shift > 0, below }]} style:--height={height}>
  <ul style:--shift={shift}>
    {#each rows as row, i (row.id)}
      {#if row.heading}<li class="heading" role="presentation">{row.heading}</li>{/if}
      <li class={["row", { focused: i === focused, tall: row.note, disabled: row.disabled }]} aria-current={i === focused} data-i={i}>
        <span class="name">{row.label}{#if row.note}<small>{row.note}</small>{/if}</span>
        <span class="value">
          {#if row.problem}<AlertIcon />{/if}
          {#if row.value}<em>{row.value}</em>{/if}
          {#if row.action}<b><Phrase text={row.action} /></b>{/if}
          {#if row.on !== undefined}<Switch on={row.on} />{/if}
          {#if row.used}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5" /></svg>{/if}
          {#if row.opens}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 5 7 7-7 7" /></svg>{/if}
        </span>
      </li>
    {/each}
  </ul>
</div>
{#if shift > 0}<svg class="more up" viewBox="0 0 24 24" aria-hidden="true"><path d="m5 15 7-7 7 7" /></svg>{/if}
{#if below}<svg class="more" viewBox="0 0 24 24" aria-hidden="true"><path d="m5 9 7 7 7-7" /></svg>{/if}

<style>
  /* With room around for the focus. */
  .window {
    height: calc((var(--height) + 24) * var(--u));
    margin: calc(-12 * var(--u)) 0;
    padding-inline: calc(36 * var(--u));
    overflow: hidden;
    --top: 0px;
    --bottom: 0px;
    mask-image: linear-gradient(transparent, black var(--top), black calc(100% - var(--bottom)), transparent);
  }

  /* The list goes on there. */
  .above {
    --top: calc(56 * var(--u));
  }

  .below {
    --bottom: calc(56 * var(--u));
  }

  ul {
    margin: 0;
    padding: calc(12 * var(--u)) 0 0;
    list-style: none;
    transform: translateY(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  .heading {
    height: calc(54 * var(--u));
    padding: calc(12 * var(--u)) calc(36 * var(--u)) 0;
    box-sizing: border-box;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-weight: 700;
    line-height: 1.2;
  }

  .row {
    --under: var(--ground);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: calc(48 * var(--u));
    box-sizing: border-box;
    height: calc(80 * var(--u));
    margin-bottom: calc(6 * var(--u));
    padding: 0 calc(36 * var(--u));
    border-radius: var(--round-row);
    font-size: calc(36 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .tall {
    height: calc(108 * var(--u));
  }

  .name {
    flex: none;
  }

  small {
    display: block;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-weight: 500;
    line-height: 1.3;
  }

  small::first-letter {
    text-transform: uppercase;
  }

  .value {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: calc(20 * var(--u));
    min-width: 0;
    color: var(--ink-soft);
    font-weight: 500;
  }

  em {
    overflow: hidden;
    font-style: normal;
    text-overflow: ellipsis;
  }

  b {
    flex: none;
    padding: calc(9 * var(--u)) calc(26 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key-ink);
    color: var(--key);
    font-size: calc(30 * var(--u));
    font-weight: 700;
    line-height: 1.25;
  }

  svg {
    flex: none;
    width: calc(38 * var(--u));
    height: calc(38 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* Between the list and what is around it, which must be positioned. */
  .more {
    position: absolute;
    top: 100%;
    left: 50%;
    width: calc(34 * var(--u));
    height: calc(34 * var(--u));
    margin: calc(-14 * var(--u)) calc(-17 * var(--u));
    color: var(--ink-soft);
  }

  .up {
    top: 0;
    margin-top: calc(-26 * var(--u));
  }

  .row.focused {
    --under: var(--key);
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: scale(var(--row-scale));
  }

  .focused .name {
    font-weight: 700;
  }

  .focused :is(.value, small) {
    color: inherit;
  }

  .disabled:not(.focused) .name {
    color: var(--ink-soft);
  }
</style>
