<script lang="ts">
  import type { SaverProps } from "./index";
  import { fade, height, starsAt, width } from "./paths";
  import { ticker } from "./ticker.svelte";

  let { motion }: SaverProps = $props();

  const stay = 20;
  // Half a 1080p screen is enough for dots, and cheap for a weak GPU.
  const scale = 0.5;
  const clock = ticker(() => motion);
  let canvas = $state<HTMLCanvasElement>();

  $effect(() => {
    const context = canvas?.getContext("2d");
    if (!context) return;
    let t = clock.t;
    let shown = 1;
    if (motion === "fade") {
      const i = Math.floor(t / stay);
      shown = fade(t - i * stay, stay);
      t = i * 7.3; // a still sky, another one each time
    }
    context.clearRect(0, 0, width * scale, height * scale);
    context.fillStyle = "#cfd6ea";
    for (const star of starsAt(t)) {
      context.globalAlpha = Math.min(1, 0.15 + star.light) * shown * 0.85;
      context.fillRect(star.x * scale, star.y * scale, star.size * scale, star.size * scale);
    }
  });
</script>

<canvas bind:this={canvas} width={width * scale} height={height * scale}></canvas>

<style>
  canvas {
    width: 100%;
    height: 100%;
  }
</style>
