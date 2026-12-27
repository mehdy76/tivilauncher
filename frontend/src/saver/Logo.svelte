<script lang="ts">
  import symbol from "../../../brand/logo/symbole.svg";
  import type { SaverProps } from "./index";
  import { emblem, logoAt } from "./paths";
  import { ticker } from "./ticker.svelte";

  let { motion }: SaverProps = $props();

  const clock = ticker(() => motion);
  const at = $derived(logoAt(clock.t, motion === "fade"));
</script>

<img
  src={symbol}
  alt=""
  style:width="calc({emblem.size} * var(--su))"
  style:transform="translate(calc({at.x} * var(--su)), calc({at.y} * var(--su)))"
  style:opacity={at.opacity * 0.6}
/>

<style>
  img {
    position: absolute;
    top: 0;
    left: 0;
    will-change: transform, opacity;
  }
</style>
