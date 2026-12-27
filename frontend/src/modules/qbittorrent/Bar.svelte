<script lang="ts">
  /** In the colour of the words around it. */
  let { progress, still }: { progress: number; still: boolean } = $props();
</script>

<span class={["bar", { still }]}><i style:--progress={progress}></i></span>

<style>
  .bar {
    display: block;
    flex: none;
    height: calc(16 * var(--u));
    border-radius: calc(8 * var(--u));
    background: color-mix(in oklab, currentColor 22%, transparent);
    overflow: hidden;
  }

  i {
    display: block;
    width: 100%;
    height: 100%;
    border-radius: inherit;
    background: currentColor;
    transform: translateX(calc((var(--progress) - 1) * 100%));
    transition: transform 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  .still i {
    opacity: 0.6;
  }
</style>
