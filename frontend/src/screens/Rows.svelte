<script lang="ts">
  import AlertIcon from "../AlertIcon.svelte";
  import AppIcon from "../AppIcon.svelte";
  import type { Row } from "../types";
  import Switch from "./Switch.svelte";
  import Phrase from "../input/Phrase.svelte";
  import Window from "./Window.svelte";

  /** height is that of the window on the list, in 1080p pixels. */
  let { rows, focused, height }: { rows: Row[]; focused: number; height: number } = $props();

  // Heights are known, and never measured: a hidden screen has none.
  const [heading, gap, footer] = [58, 24, 46];
  const heightOf = ({ card, note }: Row) => (card ? 132 : note ? 108 : 80);
  /** Where each row ends. A group starts with its title or a space, unless it is the first one. */
  const ends = $derived.by(() => {
    let end = 0;
    return rows.map((row, i) => {
      end += (row.heading ? heading : begins(row, i) && i ? gap : 0) + heightOf(row);
      const at = end;
      if (row.footer) end += footer;
      return at;
    });
  });
  const begins = (row: Row, i: number) => i === 0 || Boolean(row.heading || row.starts);
  const closes = (i: number) => i === rows.length - 1 || begins(rows[i + 1]!, i + 1);
  const total = $derived((ends.at(-1) ?? 0) + (rows.at(-1)?.footer ? footer : 0));
  /** The next row stays in sight, which tells that there is more. */
  const shift = $derived(Math.max(0, (focused + 1 < rows.length ? ends[focused + 1]! : total) - height));
  const below = $derived(total - shift > height);
</script>

<Window {height} above={shift > 0} {below}>
  <ul style:--shift={shift}>
    {#each rows as row, i (row.id)}
      {#if row.heading}<li class="heading" role="presentation">{row.heading}</li>{:else if i && begins(row, i)}<li class="gap" role="presentation"></li>{/if}
      <li
        class={["row", { focused: i === focused, tall: row.note, card: row.card, disabled: row.disabled, danger: row.danger, first: begins(row, i), last: closes(i), after: i === focused + 1 }]}
        aria-current={i === focused}
        data-i={i}
        data-id={row.id}
      >
        {#if row.card}<svg class="badge tv" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 5h18v12H3Z M8.500 20.500h7" /></svg>
        {:else if row.icon}
          <span class={["badge", { line: row.icon.path }]} style:--hue={row.icon.hue}>
            {#if row.icon.path}<svg viewBox="0 0 24 24" aria-hidden="true"><path d={row.icon.path} /></svg>{:else}<AppIcon icon={row.icon.name ?? ""} name={row.label} image={row.icon.image ?? ""} />{/if}
          </span>
        {:else if row.adds}<svg class="add" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 4.500v15 M4.500 12h15" /></svg>{/if}
        <span class="name">{row.label}{#if row.note}<small>{row.note}</small>{/if}</span>
        <span class="value">
          {#if row.problem}<AlertIcon />{/if}
          {#if row.value}<em>{row.value}</em>{/if}
          {#if row.badge}<i>{row.badge}</i>{/if}
          {#if row.swatch !== undefined}<span class="swatch" style:--hue={row.swatch}></span>{/if}
          {#if row.action}<b><Phrase text={row.action} /></b>{/if}
          {#if row.on !== undefined}<Switch on={row.on} />{/if}
          {#if row.used}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5" /></svg>{/if}
          {#if row.moves}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m7 9.500 5-5 5 5 M7 14.500l5 5 5-5" /></svg>{/if}
          {#if row.opens}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 5 7 7-7 7" /></svg>{/if}
        </span>
      </li>
      {#if row.footer}<li class="footer" role="presentation">{row.footer}</li>{/if}
    {/each}
  </ul>
</Window>

<style>
  ul {
    margin: 0;
    padding: calc(12 * var(--u)) 0 0;
    list-style: none;
    transform: translateY(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  .heading,
  .footer {
    box-sizing: border-box;
    padding: 0 calc(36 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    white-space: nowrap;
  }

  .heading {
    height: calc(58 * var(--u));
    padding-top: calc(16 * var(--u));
    font-weight: 700;
    line-height: 1.2;
  }

  .footer {
    height: calc(46 * var(--u));
    padding-top: calc(8 * var(--u));
    overflow: hidden;
    font-size: calc(26 * var(--u));
    text-overflow: ellipsis;
  }

  .gap {
    height: calc(24 * var(--u));
  }

  /* Those of a group make one card. */
  .row {
    --under: color-mix(in oklab, var(--ground) 93%, var(--ink));
    position: relative;
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    box-sizing: border-box;
    height: calc(80 * var(--u));
    padding: 0 calc(36 * var(--u));
    background: color-mix(in oklab, var(--ink) 6%, transparent);
    font-size: calc(36 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .first {
    border-radius: var(--round-row) var(--round-row) 0 0;
  }

  .last {
    border-radius: 0 0 var(--round-row) var(--round-row);
  }

  .first.last {
    border-radius: var(--round-row);
  }

  /* Between two of them, but not against the one that has the focus. */
  .row:not(.first, .focused, .after)::before {
    content: "";
    position: absolute;
    inset: calc(-1 * var(--u)) calc(36 * var(--u)) auto;
    height: calc(2 * var(--u));
    background: color-mix(in oklab, var(--ink) 12%, transparent);
  }

  .tall {
    height: calc(108 * var(--u));
  }

  .card {
    height: calc(132 * var(--u));
    font-size: calc(42 * var(--u));
  }

  /* In the colour of what the line is about. */
  .badge {
    flex: none;
    box-sizing: border-box;
    width: calc(54 * var(--u));
    height: calc(54 * var(--u));
    padding: calc(11 * var(--u));
    border-radius: calc(14 * var(--u));
    background: oklch(calc(var(--lit-l) + 0.1) var(--lit-c) var(--hue));
    color: var(--ink);
  }

  .badge.line {
    padding: calc(9 * var(--u));
  }

  .badge svg {
    display: block;
    width: 100%;
    height: 100%;
    stroke-width: 2.2;
  }

  .tv {
    --hue: 250;
    width: calc(92 * var(--u));
    height: calc(92 * var(--u));
    padding: calc(18 * var(--u));
    border-radius: calc(24 * var(--u));
    stroke-width: 1.8;
  }

  .add {
    margin-right: calc(-6 * var(--u));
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
    margin-left: auto;
    padding-left: calc(20 * var(--u));
    color: var(--ink-soft);
    font-weight: 500;
  }

  em {
    overflow: hidden;
    font-style: normal;
    text-overflow: ellipsis;
  }

  /* How many things wait. */
  i {
    flex: none;
    min-width: calc(44 * var(--u));
    box-sizing: border-box;
    padding: 0 calc(12 * var(--u));
    border-radius: calc(22 * var(--u));
    background: var(--alert);
    color: var(--ground);
    font-size: calc(28 * var(--u));
    font-style: normal;
    font-weight: 700;
    line-height: calc(44 * var(--u));
    text-align: center;
  }

  .swatch {
    flex: none;
    width: calc(40 * var(--u));
    height: calc(40 * var(--u));
    border-radius: 50%;
    background: oklch(var(--lit-l) var(--lit-c) var(--hue));
    box-shadow: 0 0 0 calc(3 * var(--u)) color-mix(in oklab, currentColor 40%, transparent);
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

  .danger:not(.focused) .name {
    color: var(--alert);
  }

  .row.focused {
    --under: var(--key);
    z-index: 1;
    border-radius: var(--round-row);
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
