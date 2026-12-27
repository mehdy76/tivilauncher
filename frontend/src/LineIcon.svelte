<script lang="ts">
  /** Stroked on a 24 x 24 grid. */
  let { path }: { path: string } = $props();
</script>

<svg viewBox="0 0 24 24" aria-hidden="true"><path d={path} /></svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 100%;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.7;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
