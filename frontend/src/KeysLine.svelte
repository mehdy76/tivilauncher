<script lang="ts">
  /** What the letters of a keyboard do: each word begins with its own, or names it. */
  let { open, words }: { open: boolean; words: { key: string; word: string }[] } = $props();
</script>

<ul class={{ open }} aria-hidden={!open}>
  {#each words as { key, word } (key)}<li><kbd>{key}</kbd>{word}</li>{/each}
</ul>

<style>
  ul {
    position: absolute;
    bottom: calc(14 * var(--u));
    left: 50%;
    z-index: 110;
    display: flex;
    gap: calc(36 * var(--u));
    margin: 0;
    padding: calc(8 * var(--u)) calc(28 * var(--u));
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ground) 82%, transparent);
    color: var(--ink);
    font-size: calc(26 * var(--u));
    font-weight: 600;
    line-height: 1.3;
    list-style: none;
    white-space: nowrap;
    transform: translateX(-50%);
    opacity: 0;
    transition: opacity 200ms;
    pointer-events: none;
  }

  ul.open {
    opacity: 1;
  }

  li {
    display: flex;
    align-items: center;
    gap: calc(12 * var(--u));
  }

  kbd {
    min-width: calc(22 * var(--u));
    padding: calc(2 * var(--u)) calc(10 * var(--u));
    border-radius: calc(8 * var(--u));
    background: var(--key);
    color: var(--key-ink);
    font: inherit;
    font-weight: 750;
    text-align: center;
  }
</style>
