<script lang="ts">
  import type { SaverProps } from "./index";
  import { clockAt, clockBox } from "./paths";
  import { ticker } from "./ticker.svelte";

  let { data, motion }: SaverProps = $props();

  // It only moves once a minute.
  const clock = ticker(() => (motion === "frozen" ? "frozen" : "fade"));
  const at = $derived(clockAt(clock.t));
</script>

<div
  style:width="calc({clockBox.width} * var(--su))"
  style:transform="translate(calc({at.x} * var(--su)), calc({at.y} * var(--su)))"
  style:opacity={at.opacity}
>
  <strong>{data.time}</strong>
  <span>{data.date}</span>
  <span>{data.temperature}</span>
</div>

<style>
  /* Grey and thin: little light. */
  div {
    position: absolute;
    top: 0;
    left: 0;
    display: grid;
    justify-items: center;
    color: oklch(0.55 0 0);
    font-size: calc(40 * var(--su));
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  strong {
    font-size: calc(170 * var(--su));
    font-weight: 300;
    line-height: 1.1;
  }
</style>
