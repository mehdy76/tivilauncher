<script lang="ts">
  import type { Messages } from "../i18n";
  import { pageHeight } from "../scale.svelte";
  import Help from "../screens/Help.svelte";
  import Switch from "../screens/Switch.svelte";
  import Window from "../screens/Window.svelte";
  import { adjustText, clock, pictureText, trackTexts } from "./names";
  import type { Row, Session, Sheet } from "./session.svelte";
  import type { View } from "./types";
  import type { Words } from "./words";

  // On the right: the video stays in sight, to judge a size or a delay.
  let { session, sheet, view, t, words }: { session: Session; sheet: Sheet; view: View; t: Messages; words: Words } = $props();

  const { list, below } = $derived(session.rows);
  const texts = $derived(trackTexts(sheet === "audio" ? view.audios : view.subtitles, words, t.locale));
  const picture = $derived(sheet === "options" ? pictureText(view.picture, words) : "");
  const help = $derived.by(() => {
    const { focused } = session;
    return focused?.kind === "adjust" || focused?.kind === "switch" ? words.help[focused.name] : "";
  });

  // Heights are known, as in the settings.
  const gap = 6;
  const heightOf = (row: Row): number => (row.kind === "track" && row.track ? 108 : 80);
  const ends = $derived.by(() => {
    let end = 0;
    return list.map((row) => (end += heightOf(row) + gap));
  });
  const total = $derived(ends.at(-1) ?? 0);
  const top = $derived(picture ? 190 : 150);
  // A little more than the lines, for the light of the focus.
  const room = $derived(Math.min(total + 30, pageHeight() - top - (below.length > 0 ? below.length * (80 + gap) + 48 : 0) - 140));
  /** The next line stays in sight, which tells that there is more. */
  const shift = $derived(Math.max(0, (ends[session.focus + 1] ?? total) - room));

  interface Text {
    name: string;
    note?: string;
    value?: string;
  }

  function textOf(row: Row): Text {
    switch (row.kind) {
      case "track":
        return row.track ? texts.get(row.id)! : { name: words.none };
      case "adjust":
        return { name: words.adjust[row.name], value: adjustText(row.name, session.settings, view.speed, words, t.locale) };
      case "switch":
        return { name: words.switches[row.name] };
      case "chapters":
        return { name: words.sheets.chapters, value: String(view.chapters.length) };
      case "chapter":
        return { name: row.chapter.title || words.chapter(row.index + 1), value: clock(row.chapter.time, view.duration) };
    }
  }
</script>

{#snippet line(row: Row, i: number)}
  {const { name, note, value } = $derived(textOf(row))}
  <li class={{ focused: i === session.focus }} style:--height={heightOf(row)} aria-current={i === session.focus} data-place="rows" data-i={i}>
    <span class="name">{name}{#if note}<small>{note}</small>{/if}</span>
    <span class="value">
      {#if row.kind === "adjust"}
        <svg class={["step", { off: !row.less }]} viewBox="0 0 24 24" aria-hidden="true" data-step="ArrowLeft"><path d="m15 5-7 7 7 7" /></svg>
        <em>{value}</em>
        <svg class={["step", { off: !row.more }]} viewBox="0 0 24 24" aria-hidden="true" data-step="ArrowRight"><path d="m9 5 7 7-7 7" /></svg>
      {:else if row.kind === "switch"}
        <Switch on={row.on} />
      {:else}
        {#if value}<em>{value}</em>{/if}
        {#if row.kind === "chapters"}
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 5 7 7-7 7" /></svg>
        {:else}
          <svg class={{ off: !row.on }} viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5" /></svg>
        {/if}
      {/if}
    </span>
  </li>
{/snippet}

<section aria-label={words.sheets[sheet]}>
  <header style:height="calc({top} * var(--u))">
    <h2>{words.sheets[sheet]}</h2>
    {#if picture}<p>{picture}</p>{/if}
  </header>
  <div class="list">
    <Window height={room} above={shift > 0} below={total - shift > room}>
      <ul style:--shift={shift}>
        {#each list as row, i (i)}{@render line(row, i)}{/each}
      </ul>
    </Window>
  </div>
  {#if below.length > 0}
    <ul class="below">
      {#each below as row, i (i)}{@render line(row, list.length + i)}{/each}
    </ul>
  {/if}
  {#if help}<Help text={help} alert={false} />{/if}
</section>

<style>
  section {
    position: absolute;
    inset: 0 0 0 auto;
    z-index: 3;
    width: calc(860 * var(--u));
    box-sizing: border-box;
    border-left: calc(2 * var(--u)) solid var(--line);
    /* Not --panel: over a video, words are light in every theme. */
    background: var(--ground);
    color: var(--ink);
    animation: arrive 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  @keyframes arrive {
    from {
      opacity: 0;
      transform: translateX(30%);
    }
  }

  h2,
  p,
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  header {
    box-sizing: border-box;
    padding: calc(54 * var(--u)) calc(72 * var(--u)) 0;
  }

  h2 {
    font-family: var(--display);
    font-size: calc(54 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.1;
  }

  p {
    margin-top: calc(10 * var(--u));
    overflow: hidden;
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    line-height: 1.3;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .list {
    position: relative;
  }

  .list ul {
    padding-top: calc(12 * var(--u));
    transform: translateY(calc(var(--shift) * -1 * var(--u)));
    transition: transform 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  .below {
    margin: calc(22 * var(--u)) calc(36 * var(--u)) 0;
    padding-top: calc(18 * var(--u));
    border-top: calc(2 * var(--u)) solid color-mix(in oklab, var(--ink) 18%, transparent);
  }

  li {
    --under: var(--ground);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: calc(32 * var(--u));
    box-sizing: border-box;
    height: calc(var(--height) * var(--u));
    margin-bottom: calc(6 * var(--u));
    padding: 0 calc(36 * var(--u));
    border-radius: var(--round-row);
    font-size: calc(36 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .name,
  small {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  small {
    display: block;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-weight: 500;
    line-height: 1.3;
  }

  .value {
    display: flex;
    flex: none;
    align-items: center;
    gap: calc(16 * var(--u));
    color: var(--ink-soft);
    font-weight: 500;
  }

  em {
    font-style: normal;
  }

  /* The arrows around do not move with what they change. */
  .step + em {
    min-width: calc(150 * var(--u));
    text-align: center;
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

  .off {
    visibility: hidden;
  }

  .focused {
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
</style>
