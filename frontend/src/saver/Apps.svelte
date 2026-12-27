<script lang="ts">
  import { untrack } from "svelte";
  import AppIcon from "../AppIcon.svelte";
  import type { SaverProps } from "./index";
  import { bodies, fade, iconSize, spot, step } from "./paths";
  import { ticker } from "./ticker.svelte";

  let { data, motion }: SaverProps = $props();

  const stay = 20;
  // More would fill the screen with light.
  const apps = $derived(data.apps.slice(0, 8));
  const clock = ticker(() => motion);
  const moved = $derived(bodies(apps.length));
  let last = 0;
  const places = $derived.by(() => {
    if (motion !== "move") {
      const i = Math.floor(clock.t / stay);
      const opacity = fade(clock.t - i * stay, stay);
      return apps.map((_, n) => ({ ...spot(i * apps.length + n, iconSize, iconSize), opacity }));
    }
    const t = clock.t;
    const all = moved;
    // A timer that slept must not throw the icons through each other.
    untrack(() => {
      step(all, Math.max(0, Math.min(0.1, t - last)));
      last = t;
    });
    return all.map(({ x, y }) => ({ x, y, opacity: 1 }));
  });
</script>

{#each apps as app, i (app.id)}
  {const place = $derived(places[i]!)}
  <div
    style:width="calc({iconSize} * var(--su))"
    style:height="calc({iconSize} * var(--su))"
    style:transform="translate(calc({place.x} * var(--su)), calc({place.y} * var(--su)))"
    style:opacity={place.opacity * 0.65}
    style:color="oklch(0.66 0.13 {app.hue})"
  >
    <AppIcon icon={app.icon} image={app.image} name={app.name} />
  </div>
{/each}

<style>
  div {
    position: absolute;
    top: 0;
    left: 0;
    box-sizing: border-box;
    padding: calc(20 * var(--su));
    will-change: transform, opacity;
  }
</style>
