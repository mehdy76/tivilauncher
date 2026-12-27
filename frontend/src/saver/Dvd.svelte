<script lang="ts">
  import type { SaverProps } from "./index";
  import { badge, dvdAt, fade, spot } from "./paths";
  import { ticker } from "./ticker.svelte";

  let { motion }: SaverProps = $props();

  const colours = ["#d8494d", "#d9a227", "#4fb35c", "#2fb3c4", "#4d82e0", "#a876f2", "#d85ca8"];
  const stay = 20;

  const clock = ticker(() => motion);
  const at = $derived.by(() => {
    if (motion !== "fade") return { ...dvdAt(clock.t), opacity: 1 };
    const i = Math.floor(clock.t / stay);
    return { ...spot(i, badge.width, badge.height), bounces: i, corner: undefined, opacity: fade(clock.t - i * stay, stay) };
  });
  // The sparks of a perfect corner fly into the screen.
  const sparks = $derived.by(() => {
    const { corner } = at;
    if (!corner) return [];
    const [x, y] = [corner.x > 0 ? 1920 : 0, corner.y > 0 ? 1080 : 0];
    return Array.from({ length: 14 }, (_, i) => {
      const angle = (i / 13) * (Math.PI / 2);
      const reach = (90 + 130 * (i % 2) + 320) * Math.min(1, corner.since / 2);
      return {
        x: x + (x ? -1 : 1) * Math.cos(angle) * reach,
        y: y + (y ? -1 : 1) * Math.sin(angle) * reach,
        colour: colours[i % colours.length],
        opacity: fade(corner.since, 2.5, 0.6),
      };
    });
  });
</script>

<svg
  class="badge"
  viewBox="0 0 300 170"
  style:width="calc({badge.width} * var(--su))"
  style:transform="translate(calc({at.x} * var(--su)), calc({at.y} * var(--su)))"
  style:color={colours[at.bounces % colours.length]}
  style:opacity={at.opacity * 0.85}
>
  <!-- Our own badge: an oval of two lines, like an old sign. -->
  <ellipse cx="150" cy="85" rx="144" ry="79" />
  <ellipse class="inner" cx="150" cy="85" rx="132" ry="68" />
  <text class="big" x="150" y="100">TV</text>
  <text class="small" x="150" y="128">TIVILAUNCHER</text>
</svg>
{#each sparks as spark, i (i)}
  <i style:transform="translate(calc({spark.x} * var(--su)), calc({spark.y} * var(--su)))" style:background={spark.colour} style:opacity={spark.opacity}></i>
{/each}

<style>
  .badge,
  i {
    position: absolute;
    top: 0;
    left: 0;
    will-change: transform, opacity;
  }

  i {
    width: calc(12 * var(--su));
    height: calc(12 * var(--su));
    margin: calc(-6 * var(--su));
    border-radius: 50%;
  }

  ellipse {
    fill: none;
    stroke: currentColor;
    stroke-width: 7;
  }

  .inner {
    stroke-width: 2;
  }

  text {
    fill: currentColor;
    font-family: var(--font);
    font-weight: 800;
    text-anchor: middle;
  }

  .big {
    font-size: 78px;
    letter-spacing: -2px;
  }

  .small {
    font-size: 19px;
    letter-spacing: 3px;
  }
</style>
