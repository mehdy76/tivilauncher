<script lang="ts">
  import AlertIcon from "../AlertIcon.svelte";
  import Phrase from "../input/Phrase.svelte";

  let { text, alert }: { text: string; alert: boolean } = $props();
</script>

<p class={{ alert }} role="status">{#if alert}<AlertIcon />{/if}<Phrase {text} /></p>

<style>
  /* Two lines, at the bottom of the panel. */
  p {
    position: absolute;
    inset: auto calc(72 * var(--u)) calc(30 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(18 * var(--u));
    height: calc(84 * var(--u));
    margin: 0;
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    line-height: 1.35;
    text-wrap: pretty;
  }

  .alert {
    color: var(--alert);
  }
</style>
