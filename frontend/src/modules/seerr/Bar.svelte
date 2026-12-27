<script lang="ts">
  /** done is from 0 to 1. */
  let { done, words }: { done: number; words: string } = $props();
</script>

<span class="bar"><i><b style:--done={done}></b></i>{words}</span>

<style>
  .bar {
    display: flex;
    align-items: center;
    gap: calc(20 * var(--u));
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }

  i {
    flex: 1;
    height: calc(12 * var(--u));
    border-radius: calc(6 * var(--u));
    background: color-mix(in oklab, currentColor 25%, transparent);
    overflow: hidden;
  }

  b {
    display: block;
    height: 100%;
    background: currentColor;
    transform: scaleX(var(--done));
    transform-origin: left;
    transition: transform var(--move);
  }
</style>
