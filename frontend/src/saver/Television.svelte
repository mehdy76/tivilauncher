<script lang="ts">
  import type { SaverProps } from "./index";
  import { picture, televisionAt } from "./paths";
  import still from "./television-still.webp";
  import moving from "./television.webp";
  import { ticker } from "./ticker.svelte";

  let { motion }: SaverProps = $props();

  const clock = ticker(() => motion);
  const x = $derived(televisionAt(clock.t).x);
</script>

<img
  src={motion === "frozen" ? still : moving}
  alt=""
  style:width="calc({picture.width} * var(--su))"
  style:height="calc({picture.height} * var(--su))"
  style:transform="translateX(calc({x} * var(--su)))"
/>

<style>
  img {
    position: absolute;
    top: 0;
    left: 0;
    display: block;
    /* It lights most of the screen: a little less of it. */
    opacity: 0.8;
    will-change: transform;
  }
</style>
