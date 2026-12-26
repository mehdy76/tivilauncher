<script lang="ts">
  import Tile from "../Tile.svelte";
  import type { JellyfinView } from "../types";
  import Screen from "./Screen.svelte";

  let { view, open, clock }: { view: JellyfinView; open: boolean; clock: string } = $props();

  // Three tiles fit, and the edge of a fourth tells that there is more.
  const shift = (focused: number, count: number): number => Math.max(0, Math.min(focused, count - 3));
</script>

<Screen {view} {open} {clock}>
  {#each view.rows as row, r (row.title)}
    <section style:--top={r}>
      <h2>{row.title}</h2>
      {#if row.tiles.length > 0}
        <ul style:--shift={shift(row.focused, row.tiles.length)}>
          {#each row.tiles as tile, i (tile.id)}
            {let focused = $derived(r === view.row && i === row.focused)}
            <li aria-current={focused} data-row={r} data-i={i}><Tile {tile} {focused} /></li>
          {/each}
        </ul>
      {:else}
        <p>{row.empty}</p>
      {/if}
    </section>
  {/each}
</Screen>

<style>
  section {
    position: absolute;
    inset: calc((156 + var(--top) * 452) * var(--u)) 0 auto;
  }

  h2,
  section > p {
    margin: 0 calc(96 * var(--u));
    color: var(--ink-soft);
  }

  h2 {
    font-size: calc(36 * var(--u));
    font-weight: 600;
    line-height: 1.2;
  }

  section > p {
    margin-top: calc(24 * var(--u));
    font-size: calc(32 * var(--u));
  }

  ul {
    display: flex;
    gap: calc(60 * var(--u));
    margin: calc(24 * var(--u)) 0 0;
    padding: 0 calc(96 * var(--u));
    list-style: none;
    transform: translateX(calc(var(--shift) * -500 * var(--u)));
    transition: transform var(--move);
  }

  li {
    flex: none;
    width: calc(440 * var(--u));
  }
</style>
