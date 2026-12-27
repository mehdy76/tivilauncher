<script lang="ts">
  import { signs } from "./icons";
  import type { SignId } from "./types";

  let { id }: { id: SignId } = $props();
</script>

<svg viewBox="0 0 24 24" aria-hidden="true"><path d={signs[id]} /></svg>

<style>
  svg {
    flex: none;
    display: block;
    width: 1.2em;
    height: 1.2em;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
