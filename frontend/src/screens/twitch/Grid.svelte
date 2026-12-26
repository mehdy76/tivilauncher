<script lang="ts">
  import Tile from "../../Tile.svelte";
  import type { GridView } from "./view";

  let { grid }: { grid: GridView } = $props();
</script>

<!-- The place of each tile is explicit: those out of sight are not there. -->
<ul class={grid.shape} style:--row={grid.row} style:--columns={grid.columns}>
  {#each grid.tiles as { tile, index } (tile.id)}
    {const focused = $derived(index === grid.focused)}
    <li
      aria-current={focused}
      data-row="0"
      data-i={index}
      style:grid-area="{Math.floor(index / grid.columns) + 1} / {(index % grid.columns) + 1}"
    >
      <Tile {tile} {focused} shape={grid.shape} />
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
    min-width: 0;
  }
</style>
