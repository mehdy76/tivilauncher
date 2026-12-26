<script lang="ts">
  import Tile from "../../Tile.svelte";
  import type { RowView } from "./view";

  let { row, top }: { row: RowView; /** In pixels of the 1080p page. */ top: number } = $props();
</script>

<section class={row.shape} style:--top={top}>
  <h2>{row.title}</h2>
  {#if row.text}
    <p>{row.text}</p>
  {:else}
    <ul style:--shift={row.shift}>
      {#each row.tiles as { tile, index } (tile.id)}
        {const focused = $derived(index === row.focused)}
        <li aria-current={focused} data-row={row.id} data-i={index} style:--i={index}>
          <Tile {tile} {focused} shape={row.shape} />
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  section {
    --width: 400;
    --step: 442;
    position: absolute;
    inset: calc(var(--top) * var(--u)) 0 auto;
  }

  .round,
  .tall {
    --width: 210;
    --step: 270;
  }

  h2,
  p {
    margin: 0 calc(96 * var(--u));
    color: var(--ink-soft);
  }

  h2 {
    font-size: calc(36 * var(--u));
    font-weight: 600;
    line-height: 1.2;
  }

  p {
    margin-top: calc(24 * var(--u));
    font-size: calc(32 * var(--u));
  }

  ul {
    margin: calc(24 * var(--u)) 0 0;
    padding: 0;
    list-style: none;
    transform: translateX(calc(var(--shift) * var(--step) * -1 * var(--u)));
    transition: transform var(--move);
  }

  /* Each at its place: those out of sight are not there. */
  li {
    position: absolute;
    left: calc((96 + var(--i) * var(--step)) * var(--u));
    width: calc(var(--width) * var(--u));
  }
</style>
