<script lang="ts">
  import Tile from "./Tile.svelte";
  import type { Card } from "./types";

  let { preview }: { preview: NonNullable<Card["preview"]> } = $props();
</script>

<!-- One line: what does not fit in the width given by the parent is left out. -->
<h3>{preview.title}</h3>
<ul>
  {#each preview.tiles.slice(0, 4) as tile (tile.id)}
    <li><Tile tile={{ ...tile, title: "" }} /></li>
  {/each}
</ul>

<style>
  h3 {
    margin: 0 0 calc(18 * var(--u));
    font-size: calc(30 * var(--u));
    font-weight: 600;
    line-height: 1.2;
  }

  ul {
    display: flex;
    flex-wrap: wrap;
    gap: calc(24 * var(--u));
    height: calc(255 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
    overflow: hidden;
  }

  /* Nothing here can have the focus: these pictures do not make room for it. */
  li {
    --rest-opacity: 0.9;
    width: calc(276 * var(--u));
  }
</style>
