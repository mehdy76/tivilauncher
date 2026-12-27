<script lang="ts">
  import type { SaverData } from "./idle";
  import type { Drawn } from "./options";
  import SaverBox from "./SaverBox.svelte";

  let { name, data }: { name: Drawn; data: SaverData } = $props();

  const still = matchMedia("(prefers-reduced-motion: reduce)").matches;

  // The page under it keeps its state, but is not drawn.
  $effect(() => {
    document.documentElement.classList.add("saving");
    return () => document.documentElement.classList.remove("saving");
  });
</script>

<div class="saver" aria-hidden="true">
  <SaverBox {name} {data} motion={still ? "fade" : "move"} />
</div>

<style>
  .saver {
    position: fixed;
    inset: 0;
    z-index: 210;
    cursor: none;
  }

  :global(html.saving #app > :not(.saver)),
  :global(html.saving #app > :not(.saver) *) {
    visibility: hidden !important;
  }
</style>
