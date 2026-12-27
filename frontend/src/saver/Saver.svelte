<script lang="ts">
  import type { SaverData } from "./idle";
  import { defaultSaver, type Drawn } from "./options";
  import SaverBox from "./SaverBox.svelte";

  let { name, data }: { name: Drawn; data: SaverData } = $props();

  // Windows without animations: the saver that nobody chose stays calm. The others only
  // show when they were chosen, and their movement is what was chosen.
  const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const still = $derived(calm && name === defaultSaver);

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
