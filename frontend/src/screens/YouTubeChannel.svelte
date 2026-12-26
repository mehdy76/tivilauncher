<script lang="ts">
  import Screen from "./Screen.svelte";
  import Grid from "./twitch/Grid.svelte";
  import type { ChannelView } from "./youtube";

  let { view, open, clock }: { view: ChannelView; open: boolean; clock: string } = $props();
</script>

<Screen {view} {open} {clock}>
  <!-- What moves up leaves under the header. -->
  <div>{#if view.grid}<Grid grid={view.grid} />{/if}</div>
</Screen>

<style>
  div {
    position: absolute;
    inset: calc(156 * var(--u)) 0 0;
    overflow: hidden;
  }
</style>
