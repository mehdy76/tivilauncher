<script lang="ts">
  import { phrase } from "./buttons";
  import Cap from "./Cap.svelte";
  import { device } from "./device.svelte";

  /** A sentence of ours that may name a button, as "Hold OK: options" does. */
  let { text }: { text: string } = $props();
</script>

{#if device.kind !== "remote"}{#each phrase(text, device.kind) as part, i (i)}{#if part.button}<kbd class="inline"><Cap name={part.text} /></kbd>{:else}{part.text}{/if}{/each}{:else}{text}{/if}

<style>
  /* In the ink of the sentence: a drawing of the button rather than a key to press. */
  .inline {
    font: inherit;
    font-size: 0.82em;
    line-height: 1;
    min-width: 1.6em;
    height: 1.6em;
    background: none;
    box-shadow: inset 0 0 0 0.11em currentColor;
    color: inherit;
  }

  /* Already a shape by itself. */
  .inline:has(:global(.mouse)) {
    box-shadow: none;
  }

  .inline :global(.mouse svg) {
    width: 1.8em;
    height: 1.8em;
  }
</style>
