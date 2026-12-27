<script lang="ts">
  import Tile from "../../Tile.svelte";
  import type { GridView } from "./view";
  import Phrase from "../../input/Phrase.svelte";

  /** compact leaves room above the two rows, and gives the names two lines. */
  let { grid, compact = false }: { grid: GridView; compact?: boolean } = $props();
</script>

<!-- The place of each tile is explicit: those out of sight are not there. -->
<ul class={[grid.shape, { compact }]} style:--row={grid.row} style:--columns={grid.columns}>
  {#each grid.tiles as { tile, index } (tile.id)}
    {const focused = $derived(index === grid.focused)}
    <li
      aria-current={focused}
      data-row="0"
      data-i={index}
      style:grid-area="{Math.floor(index / grid.columns) + 1} / {(index % grid.columns) + 1}"
    >
      <Tile {tile} {focused} shape={grid.shape} />
      {#if focused && grid.hint}<p><Phrase text={grid.hint} /></p>{/if}
    </li>
  {/each}
</ul>

<style>
  ul {
    --height: 446;
    display: grid;
    grid-template-columns: repeat(var(--columns), calc(240 * var(--u)));
    grid-auto-rows: calc(var(--height) * var(--u));
    justify-content: space-between;
    margin: 0;
    padding: calc(20 * var(--u)) calc(96 * var(--u));
    list-style: none;
    transform: translateY(calc(var(--row) * var(--height) * -1 * var(--u)));
    transition: transform var(--move);
  }

  .wide {
    grid-template-columns: repeat(var(--columns), calc(500 * var(--u)));
  }

  .round {
    --height: 420;
  }

  li {
    position: relative;
    min-width: 0;
  }

  /* At the bottom of the picture, which is 500 x 281. */
  p {
    position: absolute;
    left: calc(16 * var(--u));
    top: calc(213 * var(--u));
    margin: 0;
    padding: 0 calc(20 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklch, var(--ground) 88%, transparent);
    font-size: calc(28 * var(--u));
    font-weight: 600;
    line-height: calc(52 * var(--u));
    white-space: nowrap;
  }

  .compact {
    --height: 346;
    justify-content: start;
    column-gap: calc(72 * var(--u));
    padding-block: calc(18 * var(--u)) 0;
  }

  .compact.wide {
    grid-template-columns: repeat(var(--columns), calc(384 * var(--u)));
  }

  .compact :global(h3) {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    margin-top: calc(8 * var(--u));
    font-size: calc(30 * var(--u));
    line-height: 1.2;
    white-space: normal;
    overflow-wrap: anywhere;
  }
</style>
