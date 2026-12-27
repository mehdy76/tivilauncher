<script lang="ts">
  import ActionHint from "../../ActionHint.svelte";
  import AppIcon from "../../AppIcon.svelte";
  import StateIcon from "../../StateIcon.svelte";
  import StatusBar from "../../StatusBar.svelte";
  import Tile from "../../Tile.svelte";
  import type { HomeView } from "../../types";
  import Board from "./Board.svelte";
  import { appBoxes } from "./geometry";

  let { view }: { view: HomeView } = $props();

  const boxes = $derived(appBoxes(view.cards.length, view));
</script>

<Board room={view} {boxes} focused={view.focused}>
  {#each view.cards as card, i (card.id)}
    {const { x, y, w, h } = $derived(boxes[i]!)}
    {const focused = $derived(i === view.focused && !view.away)}
    {const large = $derived(h > 1)}
    <li
      class={["app", { focused, large, moving: view.moving && i === view.focused }]}
      aria-current={i === view.focused}
      data-i={i}
      style:--hue={card.hue}
      style:--x={x}
      style:--y={y}
      style:--w={w}
      style:--h={h}
    >
      <span class="logo"><AppIcon icon={card.icon} image={card.image} name={card.name} /></span>
      {#if card.open}<span class="state"><StateIcon sign={card.open.state} label={card.open.label} /></span>{/if}
      {#if w > 1 && card.preview}
        <div class="pictures">
          {#each card.preview.tiles.slice(0, large ? 2 : 1) as tile (tile.id)}<Tile {tile} bare />{/each}
        </div>
      {/if}
      <div class={["words", { beside: large && card.preview }]}>
        <h2>{card.name}</h2>
        {#if large ? card.message : card.badge || card.message}<p class={{ error: card.status === "error" }}>{large ? card.message : card.badge || card.message}</p>
        {:else if card.preview}<p>{card.preview.tiles[0]?.name ?? card.preview.title}</p>{/if}
        {#if large}<div class="hints"><ActionHint action={card.action} /></div>{/if}
      </div>
    </li>
  {/each}
</Board>
<StatusBar {view} />

<style>
  .app {
    background: oklch(var(--rest-l) var(--rest-c) var(--hue));
    color: var(--ink-soft);
  }

  .focused {
    background: oklch(var(--lit-l) var(--lit-c) var(--hue));
    color: var(--ink);
  }

  .moving {
    transform: translateY(calc(-14 * var(--u))) scale(var(--tile-scale));
  }

  .logo {
    position: absolute;
    top: calc(28 * var(--u));
    left: calc(28 * var(--u));
    width: calc(68 * var(--u));
    height: calc(68 * var(--u));
  }

  .large .logo {
    top: calc(38 * var(--u));
    left: calc(40 * var(--u));
    width: calc(104 * var(--u));
    height: calc(104 * var(--u));
  }

  .state {
    position: absolute;
    top: calc(40 * var(--u));
    left: calc(118 * var(--u));
    width: calc(42 * var(--u));
    height: calc(42 * var(--u));
  }

  .large .state {
    top: calc(68 * var(--u));
    left: calc(168 * var(--u));
  }

  .pictures {
    position: absolute;
    top: calc(28 * var(--u));
    right: calc(28 * var(--u));
    display: grid;
    gap: calc(20 * var(--u));
    width: calc(320 * var(--u));
    --rest-opacity: 0.9;
  }

  .words {
    position: absolute;
    inset: auto calc(28 * var(--u)) calc(20 * var(--u));
  }

  .large .words {
    inset: auto calc(40 * var(--u)) calc(36 * var(--u));
  }

  h2,
  p {
    margin: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  h2 {
    font-size: calc(40 * var(--u));
    font-weight: 700;
    line-height: 1.2;
  }

  .large h2 {
    font-family: var(--display);
    font-size: calc(84 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
  }

  /* The pictures are on the right. */
  .beside h2 {
    max-width: calc(100% - 330 * var(--u));
  }

  p {
    font-size: calc(28 * var(--u));
    line-height: 1.32;
  }

  .large p {
    font-size: calc(34 * var(--u));
  }

  .error {
    color: var(--alert);
  }

  .hints {
    margin-top: calc(20 * var(--u));
  }

  .large:not(.focused) .hints {
    opacity: 0.45;
  }
</style>
