<script lang="ts">
  let { text }: { text: string } = $props();
</script>

<!-- Discreet, above the clock: the one corner that no screen fills. -->
{#if text}<p role="status">♪ {text}</p>{/if}

<style>
  p {
    position: absolute;
    top: calc(10 * var(--u));
    right: calc(96 * var(--u));
    z-index: 130;
    max-width: calc(900 * var(--u));
    margin: 0;
    padding: calc(4 * var(--u)) calc(26 * var(--u));
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ground) 82%, transparent);
    color: var(--ink-soft);
    font-size: calc(26 * var(--u));
    font-weight: 600;
    line-height: 1.4;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    pointer-events: none;
  }
</style>
