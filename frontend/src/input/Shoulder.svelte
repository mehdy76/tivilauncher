<script lang="ts">
  import Cap from "./Cap.svelte";
  import { device } from "./device.svelte";

  /** LB or RB at one end of a row of tabs, for whoever holds a controller. With tight,
      in the margin of the last tab: there is no room outside. */
  let { name, tight = false }: { name: "LB" | "RB"; tight?: boolean } = $props();
</script>

{#if device.pad}<kbd class={["shoulder", name, { tight }]} data-button={name}><Cap {name} /></kbd>{/if}

<style>
  /* Out of the row, which does not move when it comes. */
  .shoulder {
    position: absolute;
    top: 50%;
    right: calc(100% + 14 * var(--u));
    background: color-mix(in oklab, var(--ink) 16%, transparent);
    color: var(--ink);
    font: inherit;
    font-size: calc(26 * var(--u));
    transform: translateY(-50%);
  }

  .shoulder.RB {
    right: auto;
    left: calc(100% + 14 * var(--u));
  }

  .shoulder.tight {
    right: calc(100% - 18 * var(--u));
    height: 1.7em;
    padding: 0 0.3em;
    font-size: calc(26 * var(--u));
  }

  .shoulder.tight.RB {
    left: calc(100% - 18 * var(--u));
  }
</style>
