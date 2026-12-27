<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HomeTab } from "./types";

  /** The pages of the two tabs, side by side. Without slides, a change is at once. */
  let { tab, slides, left, right }: { tab: HomeTab; slides: boolean; left: Snippet; right: Snippet } = $props();

  // Well past the slide, which a slow PC starts late. A timer: without motion, no event
  // tells that it ended.
  const after = 600;

  /** The page that is left stays until it is out of sight. */
  const kept = $state({ discover: false, apps: false });
  $effect(() => {
    kept[tab] = true;
    const other = tab === "discover" ? "apps" : "discover";
    const timer = setTimeout(() => (kept[other] = false), slides ? after : 0);
    return () => clearTimeout(timer);
  });
</script>

<div class={["strip", { slide: slides, second: tab === "apps" }]}>
  {#if tab === "discover" || kept.discover}
    <div class="page" inert={tab !== "discover"}>{@render left()}</div>
  {/if}
  {#if tab === "apps" || kept.apps}
    <div class="page right" inert={tab !== "apps"}>{@render right()}</div>
  {/if}
</div>

<style>
  .strip,
  .page {
    position: absolute;
    inset: 0;
  }

  .slide {
    transition: transform 360ms cubic-bezier(0.22, 1, 0.36, 1);
  }

  .second {
    transform: translateX(-100%);
  }

  /* Nothing of one page may show over the other. */
  .page {
    overflow: hidden;
  }

  .right {
    transform: translateX(100%);
  }
</style>
