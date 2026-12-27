<script lang="ts">
  import type { Tile } from "./types";

  let { tile, focused = false, shape = "wide", bare = false }: {
    tile: Tile;
    focused?: boolean;
    /** Of the picture: a video, a box art or an avatar. */
    shape?: "wide" | "tall" | "round";
    /** Only the picture. */
    bare?: boolean;
  } = $props();

  let broken = $state("");
  let loaded = $state("");
  let lost = $state<string>();
</script>

<!-- As wide as its parent. -->
<div class={["tile", shape, { focused }]}>
  <div class="picture">
    {#if tile.poster && (!tile.image || tile.image === broken) && tile.poster !== lost}
      <img class="poster" src={tile.poster} alt="" loading="lazy" decoding="async" onerror={() => (lost = tile.poster)} />
    {:else if !tile.image || tile.image !== loaded}<span>{tile.name.slice(0, 1)}</span>{/if}
    {#if tile.image && tile.image !== broken}
      <img src={tile.image} alt="" loading="lazy" decoding="async" onload={() => (loaded = tile.image)} onerror={() => (broken = tile.image)} />
    {/if}
    {#if tile.progress > 0}<div class="watched"><i style:--done={tile.progress}></i></div>{/if}
  </div>
  {#if !bare}
    <h3>{tile.name}</h3>
    {#if tile.title}<p>{tile.title}</p>{/if}
    {#if tile.details}<p class="soft">{tile.details}</p>{/if}
  {/if}
</div>

<style>
  .tile {
    min-width: 0;
    color: var(--ink-soft);
  }

  .picture {
    position: relative;
    display: grid;
    place-items: center;
    aspect-ratio: 16 / 9;
    border-radius: var(--round-tile);
    background: oklch(var(--lit-l) calc(var(--lit-c) * 0.6) var(--hue));
    outline: var(--ring-width) solid transparent;
    outline-offset: var(--ring-gap);
    box-shadow: 0 0 0 calc(2 * var(--u)) var(--line);
    font-size: calc(90 * var(--u));
    font-weight: 700;
    transition: transform var(--move);
  }

  .picture span {
    opacity: 0.4;
  }

  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    border-radius: inherit;
    object-fit: cover;
  }

  /* Whole, in its own shape. */
  .poster {
    inset: 0 auto;
    width: auto;
    border-radius: 0;
    aspect-ratio: 2 / 3;
  }

  .tile:not(.focused) img {
    opacity: var(--rest-opacity);
  }

  .focused {
    color: var(--ink);
  }

  /* Out of the way of the frame. */
  .focused > :not(.picture) {
    transform: translateY(calc(10 * var(--u)));
  }

  .focused .picture {
    outline-color: var(--ring);
    box-shadow: var(--focus-shadow);
    transform: scale(var(--tile-scale));
  }

  .watched {
    position: absolute;
    inset: auto calc(16 * var(--u)) calc(16 * var(--u));
    height: calc(8 * var(--u));
    border-radius: calc(4 * var(--u));
    background: oklch(0 0 0 / 0.65);
    overflow: hidden;
  }

  .watched i {
    display: block;
    height: 100%;
    background: var(--ink);
    transform: scaleX(var(--done));
    transform-origin: left;
  }

  h3,
  p {
    margin: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  h3 {
    margin-top: calc(20 * var(--u));
    font-size: calc(32 * var(--u));
    font-weight: 700;
    line-height: 1.25;
  }

  p {
    font-size: calc(28 * var(--u));
    line-height: 1.32;
  }

  .tall .picture {
    aspect-ratio: 3 / 4;
  }

  .round .picture {
    aspect-ratio: 1;
    border-radius: 50%;
  }

  .round :is(h3, p) {
    text-align: center;
  }

  /* Names of games are long, and there is nothing below. */
  .tall h3 {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    font-size: calc(28 * var(--u));
    line-height: 1.2;
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .soft {
    color: var(--ink-soft);
  }
</style>
