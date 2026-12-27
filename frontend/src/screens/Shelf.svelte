<script lang="ts">
  import { pageHeight, pageWidth } from "../scale.svelte";
  import Tile from "../Tile.svelte";
  import type { ShelfView } from "../types";
  import Screen from "./Screen.svelte";

  let { view, open, clock, beneath }: { view: ShelfView; open: boolean; clock: string; beneath: boolean } = $props();

  // In pixels of the 1080p page. Avatars leave room for a glimpse of the next row.
  const fit = (step: number) => Math.floor((pageWidth() - 130) / step);
  const pictures = $derived({ height: 452, step: 500, fit: fit(500) });
  const avatars = $derived({ height: 352, step: 260, fit: fit(260) });
  const visible = $derived(pageHeight() - 156);
  /** Drawn before and after what is shown: it takes time to slide. */
  const spare = 3;

  const lines = $derived.by(() => {
    let top = 0;
    return view.rows.map((row) => {
      const size = row.round ? avatars : pictures;
      // The edge of one more tile tells that there are others.
      const shift = Math.max(0, Math.min(row.focused, row.tiles.length - size.fit));
      const first = Math.max(0, shift - spare);
      const tiles = row.tiles.slice(first, shift + size.fit + 1 + spare).map((tile, i) => ({ tile, index: first + i }));
      const line = { row, size, shift, tiles, top };
      top += size.height;
      return line;
    });
  });
  /** How far the page moves up for the focused row to fit. It stops at the top of a row. */
  const scroll = $derived.by(() => {
    const focused = lines[view.row];
    if (!focused) return 0;
    const bottom = focused.top + focused.size.height;
    return lines.find(({ top }) => bottom - top <= visible)?.top ?? focused.top;
  });
</script>

<Screen {view} {open} {clock} {beneath}>
  {#each lines as { row, size, shift, tiles, top } (row.id)}
    <section class={{ round: row.round, gone: top < scroll }} style:--top={top - scroll}>
      <h2>{row.title}</h2>
      {#if row.tiles.length > 0}
        <ul style:--shift={shift * size.step}>
          {#each tiles as { tile, index } (tile.id)}
            {const focused = $derived(row === view.rows[view.row] && index === row.focused)}
            <li aria-current={focused} data-row={row.id} data-i={index} style:--left={index * size.step}>
              <Tile {tile} {focused} shape={row.round ? "round" : "wide"} />
            </li>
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
    inset: calc(156 * var(--u)) 0 auto;
    transform: translateY(calc(var(--top) * var(--u)));
    transition:
      transform var(--move),
      opacity var(--move);
  }

  .gone {
    opacity: 0;
    pointer-events: none;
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
    margin: calc(24 * var(--u)) 0 0;
    padding: 0;
    list-style: none;
    transform: translateX(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  /* Each at its place: those out of sight are not there. */
  li {
    position: absolute;
    left: calc((96 + var(--left)) * var(--u));
    width: calc(440 * var(--u));
  }

  .round li {
    width: calc(200 * var(--u));
  }
</style>
