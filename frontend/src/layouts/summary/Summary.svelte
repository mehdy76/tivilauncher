<script lang="ts">
  import ActionHint from "../../ActionHint.svelte";
  import AlertIcon from "../../AlertIcon.svelte";
  import AppIcon from "../../AppIcon.svelte";
  import Window from "../../screens/Window.svelte";
  import StateIcon from "../../StateIcon.svelte";
  import StatusBar from "../../StatusBar.svelte";
  import Tile from "../../Tile.svelte";
  import type { HomeView } from "../../types";
  import { bodyWidth, isTight, itemHeight, listScroll, space } from "./geometry";

  let { view }: { view: HomeView } = $props();

  const { top, height } = $derived(space(view));
  const scroll = $derived(listScroll(view.cards.length, view.focused, itemHeight, height));
  const card = $derived(view.cards[view.focused]);
  const showsContent = $derived(card?.preview && !view.over && !isTight(view));
</script>

<main class={["fits", { over: view.over }]} style:--top={top} style:--height={height} style:--body={bodyWidth()}>
  {#if card}{#key card.id}<div class="wash" style:--hue={card.hue}></div>{/key}{/if}
  <div class="side">
    <Window {height} above={scroll.shift > 0} below={scroll.below}>
      <ul class="names" style:--shift={scroll.shift}>
        {#each view.cards as one, i (one.id)}
          <li class={{ chosen: i === view.focused, focused: i === view.focused && !view.away, moving: view.moving && i === view.focused }} aria-current={i === view.focused} data-i={i}>
            <span class="icon"><AppIcon icon={one.icon} image={one.image} name={one.name} /></span>
            <strong>{one.name}</strong>
            {#if one.open}<span class="icon"><StateIcon sign={one.open.state} label={one.open.label} /></span>
            {:else if one.status === "error"}<span class="icon error"><AlertIcon /></span>{/if}
          </li>
        {/each}
      </ul>
    </Window>
  </div>
  {#if card}
    <section class={["body", { tight: isTight(view) }]} style:--hue={card.hue}>
      <h2>{card.name}</h2>
      {#if card.message}<p class={{ error: card.status === "error" }}>{card.message}</p>{/if}
      <div class="hints">
        <ActionHint action={card.action} />
        {#if card.more}<ActionHint action={card.more} />{/if}
      </div>
      {#if showsContent}
        <h3>{card.preview!.title}</h3>
        <div class="pictures">{#each card.preview!.tiles.slice(0, 2) as tile (tile.id)}<Tile tile={{ ...tile, title: "" }} />{/each}</div>
      {/if}
    </section>
  {/if}
</main>
<StatusBar {view} />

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

  .moving {
    transform: translateX(calc(24 * var(--u)));
  }

  .error {
    color: var(--alert);
  }

  h2,
  h3,
  p {
    margin: 0;
  }

  h2 {
    padding: 0.12em 0; /* or the ellipsis would clip accents and descenders */
    margin: -0.12em 0;
    overflow: hidden;
    font-family: var(--display);
    font-size: calc(128 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    line-height: 1.02;
    text-overflow: ellipsis;
    text-transform: var(--display-case);
    white-space: nowrap;
  }

  .tight h2 {
    font-size: calc(96 * var(--u));
  }

  p {
    margin-top: calc(14 * var(--u));
    overflow: hidden;
    font-size: calc(36 * var(--u));
    line-height: 1.3;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .hints {
    display: flex;
    gap: calc(48 * var(--u));
    margin-top: calc(24 * var(--u));
  }

  h3 {
    margin: calc(36 * var(--u)) 0 calc(18 * var(--u));
    font-size: calc(32 * var(--u));
    font-weight: 650;
    line-height: 1.2;
  }

  .pictures {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: calc(28 * var(--u));
    --rest-opacity: 0.9;
  }
</style>
