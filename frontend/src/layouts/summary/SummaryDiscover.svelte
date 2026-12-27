<script lang="ts">
  import AlertIcon from "../../AlertIcon.svelte";
  import AppIcon from "../../AppIcon.svelte";
  import Cap from "../../input/Cap.svelte";
  import Phrase from "../../input/Phrase.svelte";
  import type { DiscoverView } from "../../screens/discover";
  import Window from "../../screens/Window.svelte";
  import StatusBar from "../../StatusBar.svelte";
  import Tile from "../../Tile.svelte";
  import type { HomeView } from "../../types";
  import Scene from "../mosaic/Scene.svelte";
  import { columnsOf, isTall } from "./discover";
  import { bodyWidth, isTight, itemHeight, listScroll, space } from "./geometry";

  let { view, home }: { view: DiscoverView; home: HomeView } = $props();

  const { top, height } = $derived(space(home));
  const tight = $derived(isTight(home));
  const names = $derived(listScroll(view.rows.length, view.chosen, itemHeight, height));
  const row = $derived(view.rows[view.chosen]);
  const columns = $derived(row ? columnsOf(row) : 1);
  const tall = $derived(Boolean(row && isTall(row)));
  /** The best things have no title: their picture says enough. */
  const titled = $derived(!tight && row?.shape !== "hero");
  const width = $derived(bodyWidth());
  const head = 194;
  /** Of the choices, in pixels of the 1080p page. */
  const room = $derived(height - (titled ? head : 0));
  /** The words of a picture and the gap under them. */
  const under = 124;
  const step = $derived(row?.shape === "lines" ? 112 : Math.round(((width - (columns - 1) * 28) / columns) * (tall ? 4 / 3 : 9 / 16)) + under);
  /** Whole lines: half a picture would hide its name. */
  const lines = $derived(Math.max(1, Math.floor((room + (row?.shape === "lines" ? 12 : 30)) / step)));
  const count = $derived(Math.ceil((row?.choices.length ?? 0) / columns));
  const line = $derived(Math.floor((row?.focused ?? 0) / columns));
  const first = $derived(Math.max(0, Math.min(line - lines + 1, count - lines)));
  /** Drawn before and after what is shown: it takes time to slide. */
  const near = (i: number) => Math.floor(i / columns) >= first - 1 && Math.floor(i / columns) <= first + lines;
  /** What stands for a row in the list. */
  const iconOf = (i: number) => (view.rows[i]!.shape === "hero" ? "photos" : view.rows[i]!.choices[0]!.screen);
  /** With an application in a corner, one line of pictures is all there is room for. */
  const large = $derived(tight ? height : Math.max(320, height - 288));
</script>

{#snippet lined(i: number)}
  {const choice = $derived(row!.choices[i]!)}
  {#if choice.mark}<svg class={{ alert: choice.mark.alert }} viewBox="0 0 24 24" aria-hidden="true"><path d={choice.mark.sign} /></svg>{/if}
  <div class="line"><strong>{choice.tile.name}</strong><em>{choice.tile.details}</em></div>
  {#if choice.mark}
    <div class="mark">
      {choice.mark.value}
      {#if choice.mark.progress !== undefined}<div><i style:--done={choice.mark.progress}></i></div>{/if}
    </div>
  {/if}
{/snippet}

<main class={["fits", { over: home.over }]} style:--top={top} style:--height={height} style:--body={width}>
  {#if row}{#key row.id}<div class="wash" style:--hue={row.choices[0]!.hue}></div>{/key}{/if}
  <div class="side">
    <Window {height} above={names.shift > 0} below={names.below}>
      <ul class="names" style:--shift={names.shift}>
        {#each view.rows as one, i (one.id)}
          <li class={{ chosen: i === view.chosen, focused: i === view.row && !view.inside }} aria-current={i === view.row && !view.inside} data-row={i} data-i="-1">
            <span class="icon"><AppIcon icon={iconOf(i)} name={one.title} /></span>
            <strong>{one.short}</strong>
          </li>
        {/each}
      </ul>
    </Window>
  </div>
  {#if row}
    <section class="body">
      {#if titled}
        <h1>{row.title}</h1>
        <p class="hints">{#each view.hints as { button, label } (label)}<span>{#if button}<kbd><Cap name={button} /></kbd>{/if}<Phrase text={label} /></span>{/each}</p>
      {/if}
      {#if row.shape === "hero"}
        <ul class="best" style:--large={large} style:--count={Math.max(2, row.choices.length - 1)}>
          {#each row.choices as choice, i (choice.id)}
            {const focused = $derived(view.inside && i === row.focused)}
            {#if !tight || i === row.focused}
              <li class={["scene", { focused, first: i === 0 || tight }]} aria-current={focused} data-row={view.chosen} data-i={i} style:--hue={choice.hue}>
                <Scene {choice} ok={view.ok} {focused} large={i === 0 || tight} />
              </li>
            {/if}
          {/each}
        </ul>
      {:else}
        <div class="choices" style:--room={lines * step + 24}>
          <ul class={row.shape} style:--columns={columns} style:--shift={first * step} style:--step={step}>
            {#each row.choices as choice, i (choice.id)}
              {#if near(i)}
                {const focused = $derived(view.inside && i === row.focused)}
                <li
                  class={{ focused, gone: Math.floor(i / columns) < first || Math.floor(i / columns) >= first + lines }}
                  aria-current={focused}
                  data-row={view.chosen}
                  data-i={i}
                  style:--hue={choice.hue}
                  style:--x={i % columns}
                  style:--y={Math.floor(i / columns)}
                >
                  {#if row.shape === "lines"}{@render lined(i)}
                  {:else if row.shape === "links"}<b><AppIcon icon={choice.id} name={choice.tile.name} /></b><strong>{choice.tile.name}</strong>
                  {:else}<Tile tile={tall ? { ...choice.tile, image: choice.tile.poster! } : choice.tile} shape={tall ? "tall" : "wide"} {focused} />{/if}
                </li>
              {/if}
            {/each}
          </ul>
        </div>
      {/if}
    </section>
  {/if}
</main>
{#if view.note}<p class="note" role="status"><AlertIcon />{view.note}</p>{/if}
<StatusBar view={home} />

<style>
  main {
    position: absolute;
    inset: 0;
    isolation: isolate;
    overflow: hidden;
    background: var(--page) var(--ground);
    --move: 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  /* Something plays behind: it shows on the right. */
  .over {
    background: linear-gradient(90deg, color-mix(in oklch, var(--ground) 95%, transparent) 30%, color-mix(in oklch, var(--ground) 72%, transparent));
  }

  .wash {
    position: absolute;
    inset: 0;
    z-index: -1;
    background: radial-gradient(ellipse at 88% 30%, oklch(var(--lit-l) var(--lit-c) var(--hue) / 0.7), transparent 68%);
  }

  .over .wash {
    display: none;
  }

  .side,
  .body {
    position: absolute;
    top: calc(var(--top) * var(--u));
  }

  .side {
    left: calc(36 * var(--u));
    width: calc(544 * var(--u));
  }

  .body {
    left: calc(632 * var(--u));
    width: calc(var(--body) * var(--u));
  }

  /* Between the list and what it opens. */
  .body::before {
    position: absolute;
    top: 0;
    left: calc(-46 * var(--u));
    width: calc(2 * var(--u));
    height: calc(var(--height) * var(--u));
    background: color-mix(in oklab, var(--ink) 16%, transparent);
    content: "";
  }

  .names {
    margin: 0;
    padding: calc(12 * var(--u)) 0 0;
    list-style: none;
    transform: translateY(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  .names li {
    display: flex;
    align-items: center;
    gap: calc(24 * var(--u));
    box-sizing: border-box;
    height: calc(82 * var(--u));
    margin-bottom: calc(8 * var(--u));
    padding: 0 calc(28 * var(--u));
    border-radius: var(--round-row);
    color: var(--ink-soft);
    font-size: calc(36 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .names li.chosen {
    background: color-mix(in oklab, var(--ink) 14%, transparent);
    color: var(--ink);
  }

  .names li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  .icon {
    flex: none;
    width: calc(42 * var(--u));
    height: calc(42 * var(--u));
  }

  strong {
    flex: 1;
    overflow: hidden;
    font-weight: inherit;
    text-overflow: ellipsis;
  }

  h1,
  p,
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .names {
    padding-top: calc(12 * var(--u));
  }

  h1 {
    overflow: hidden;
    font-family: var(--display);
    font-size: calc(76 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    line-height: 1.2;
    text-overflow: ellipsis;
    text-transform: var(--display-case);
    white-space: nowrap;
  }

  .hints {
    display: flex;
    align-items: center;
    gap: calc(40 * var(--u));
    height: calc(52 * var(--u));
    margin: calc(14 * var(--u)) 0 calc(37 * var(--u));
    font-size: calc(32 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .hints span + span {
    color: var(--ink-soft);
    font-weight: 500;
  }

  kbd {
    margin-right: calc(16 * var(--u));
    padding: calc(6 * var(--u)) calc(20 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
    font: inherit;
    font-weight: 750;
  }

  .best {
    display: grid;
    grid-template-columns: repeat(var(--count), minmax(0, 1fr));
    gap: calc(28 * var(--u));
  }

  .scene {
    position: relative;
    height: calc(260 * var(--u));
    overflow: hidden;
    border-radius: var(--round-tile);
    background: oklch(var(--rest-l) var(--rest-c) var(--hue));
    outline: var(--ring-width) solid transparent;
    outline-offset: var(--ring-gap);
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--line);
    transition: transform var(--move);
  }

  .scene.first {
    grid-column: 1 / -1;
    height: calc(var(--large) * var(--u));
  }

  .scene.focused {
    z-index: 1;
    outline-color: var(--ring);
    box-shadow: var(--focus-shadow);
  }

  .choices {
    position: relative;
    height: calc(var(--room) * var(--u));
  }

  .choices ul {
    transform: translateY(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  .choices li {
    position: absolute;
    left: calc(var(--x) * ((var(--body) + 28) * var(--u)) / var(--columns));
    top: calc(var(--y) * var(--step) * var(--u));
    width: calc(((var(--body) + 28) * var(--u)) / var(--columns) - 28 * var(--u));
    transition: opacity var(--move);
  }

  .gone {
    opacity: 0;
  }

  .lines li,
  .links li {
    display: flex;
    align-items: center;
    gap: calc(24 * var(--u));
    box-sizing: border-box;
    height: calc(100 * var(--u));
    padding: 0 calc(28 * var(--u));
    border-radius: var(--round-row);
    font-size: calc(32 * var(--u));
    font-weight: 650;
    white-space: nowrap;
  }

  .links li {
    background: oklch(var(--rest-l) var(--rest-c) var(--hue));
  }

  :is(.lines, .links) .focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  .links b {
    flex: none;
    width: calc(44 * var(--u));
    height: calc(44 * var(--u));
  }

  .line {
    flex: 1;
    display: grid;
    min-width: 0;
  }

  em {
    overflow: hidden;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-style: normal;
    font-weight: 500;
    text-overflow: ellipsis;
  }

  .focused em {
    color: inherit;
  }

  .lines svg {
    flex: none;
    width: calc(40 * var(--u));
    height: calc(40 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .lines li:not(.focused) .alert {
    color: var(--alert);
  }

  .mark {
    flex: none;
    min-width: calc(130 * var(--u));
    text-align: right;
  }

  .mark div {
    height: calc(8 * var(--u));
    margin-top: calc(8 * var(--u));
    border-radius: calc(4 * var(--u));
    background: color-mix(in oklab, currentColor 24%, transparent);
    overflow: hidden;
  }

  .mark i {
    display: block;
    height: 100%;
    background: currentColor;
    transform: scaleX(var(--done));
    transform-origin: left;
  }

  .note {
    position: absolute;
    bottom: calc(24 * var(--u));
    left: calc(96 * var(--u));
    z-index: 2;
    display: flex;
    padding: calc(14 * var(--u)) calc(28 * var(--u));
    border-radius: var(--round-row);
    background: var(--ground);
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--alert);
    align-items: center;
    gap: calc(14 * var(--u));
    color: var(--alert);
    font-size: calc(28 * var(--u));
    font-weight: 600;
  }
</style>
