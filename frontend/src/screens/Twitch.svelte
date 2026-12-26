<script lang="ts">
  import Tile from "../Tile.svelte";
  import type { TwitchView } from "../types";
  import Screen from "./Screen.svelte";

  let { view, columns, open, clock }: { view: TwitchView; columns: number; open: boolean; clock: string } = $props();

  // Two rows fit. The focused one comes first, unless it is the last of all.
  const lastRow = $derived(Math.ceil(view.tiles.length / columns) - 1);
  const row = $derived(Math.max(0, Math.min(Math.floor(view.focused / columns), lastRow - 1)));
</script>

<Screen {view} {open} {clock}>
  <div class="window">
    <ul style:--row={row}>
      {#each view.tiles as tile, i (tile.id)}
        <li aria-current={i === view.focused}><Tile {tile} focused={i === view.focused} /></li>
      {/each}
    </ul>
  </div>
</Screen>

<style>
  /* Rows leave through the top, under the header. */
  .window {
    position: absolute;
    inset: calc(134 * var(--u)) 0 0;
    overflow: hidden;
  }

  ul {
    display: grid;
    grid-template-columns: repeat(3, calc(500 * var(--u)));
    grid-auto-rows: calc(446 * var(--u));
    column-gap: calc(114 * var(--u));
    margin: 0;
    padding: calc(20 * var(--u)) calc(96 * var(--u));
    list-style: none;
    transform: translateY(calc(var(--row) * -446 * var(--u)));
    transition: transform var(--move);
  }

  li {
    min-width: 0;
  }
</style>
