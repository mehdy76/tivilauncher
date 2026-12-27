<script lang="ts">
  import type { Snippet } from "svelte";

  /** height is that of the window on the list, in 1080p pixels, and fade that of its edges
      where the list goes on, above or below. */
  let { height, fade = 56, above, below, children }: { height: number; fade?: number; above: boolean; below: boolean; children: Snippet } = $props();
</script>

<div class={["window", { above, below }]} style:--height={height} style:--fade={fade}>{@render children()}</div>
{#if above}<svg class="up" viewBox="0 0 24 24" aria-hidden="true"><path d="m5 15 7-7 7 7" /></svg>{/if}
{#if below}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 9 7 7 7-7" /></svg>{/if}

<style>
  /* With room around for the focus. */
  .window {
    height: calc((var(--height) + 24) * var(--u));
    margin: calc(-12 * var(--u)) 0;
    padding-inline: calc(36 * var(--u));
    overflow: hidden;
    --top: 0px;
    --bottom: 0px;
    mask-image: linear-gradient(transparent, black var(--top), black calc(100% - var(--bottom)), transparent);
  }

  /* The list goes on there. */
  .above {
    --top: calc(var(--fade) * var(--u));
  }

  .below {
    --bottom: calc(var(--fade) * var(--u));
  }

  /* Between the list and what is around it, which must be positioned. */
  svg {
    position: absolute;
    top: 100%;
    left: 50%;
    width: calc(34 * var(--u));
    height: calc(34 * var(--u));
    margin: calc(-14 * var(--u)) calc(-17 * var(--u));
    color: var(--ink-soft);
    fill: none;
    stroke: currentColor;
    stroke-width: 2.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .up {
    top: 0;
    margin-top: calc(-26 * var(--u));
  }
</style>
