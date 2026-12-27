<script lang="ts">
  import { savers } from "./index";
  import type { SaverData } from "./idle";
  import type { Drawn } from "./options";
  import type { Motion } from "./ticker.svelte";

  let { name, data, motion }: { name: Drawn; data: SaverData; motion: Motion } = $props();

  const Saver = $derived(savers[name]);
</script>

<!-- Black, with a box of 16:9 in the middle for the saver to draw in. -->
<div class="box">
  <div class="stage">
    {#if Saver}{#key name}<Saver {data} {motion} />{/key}{/if}
  </div>
</div>

<style>
  .box {
    display: grid;
    place-content: center;
    width: 100%;
    height: 100%;
    overflow: hidden;
    background: #000;
    container-type: size;
  }

  .stage {
    --su: min(100cqw / 1920, 100cqh / 1080);
    position: relative;
    overflow: hidden;
    width: calc(1920 * var(--su));
    height: calc(1080 * var(--su));
  }
</style>
