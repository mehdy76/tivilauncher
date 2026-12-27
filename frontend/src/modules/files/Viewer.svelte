<script lang="ts">
  import { fade } from "svelte/transition";
  import Cap from "../../input/Cap.svelte";
  import { motionReduced } from "../../motion.svelte";
  import type { OnePhoto } from "./files";

  let { one }: { one: OnePhoto } = $props();

  const still = $derived(motionReduced());

  // The one after, ready before it is asked for.
  const next = $derived(one.next);
  $effect(() => {
    new Image().src = next;
  });
</script>

<div class="one">
  {#key one.id}
    <img src={one.src} alt={one.date} transition:fade={{ duration: still ? 0 : one.playing ? 900 : 120 }} />
  {/key}
  <button type="button" tabindex="-1" class="previous" aria-label={one.labels.previous} data-key="ArrowLeft"></button>
  <button type="button" tabindex="-1" class="play" aria-label={one.labels.hint} data-key="Enter"></button>
  <button type="button" tabindex="-1" class="next" aria-label={one.labels.next} data-key="ArrowRight"></button>
  <footer class={{ shown: one.info }}>
    <span data-key="Escape">‹ {one.labels.back}</span>
    <strong>{one.date}</strong>
    <span>{one.position}</span>
    <span class="hint" data-key="Enter"><kbd><Cap name="OK" /></kbd>{one.labels.hint}</span>
  </footer>
</div>

<style>
  /* A photo alone, on black whatever the theme: it lights only its own pixels. */
  .one {
    position: absolute;
    inset: 0;
    z-index: 2;
    background: #000;
    color: oklch(0.92 0 0);
  }

  .one img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: contain;
  }

  button {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 34%;
    border: 0;
    background: none;
  }

  .previous {
    left: 0;
  }

  .play {
    left: 34%;
    width: 32%;
  }

  .next {
    right: 0;
  }

  footer {
    position: absolute;
    inset: auto 0 0;
    display: flex;
    align-items: center;
    gap: calc(48 * var(--u));
    padding: calc(120 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u));
    background: linear-gradient(transparent, oklch(0 0 0 / 0.82));
    font-size: calc(32 * var(--u));
    opacity: 0;
    visibility: hidden;
    transition:
      opacity 400ms,
      visibility 0s 400ms;
  }

  footer.shown {
    opacity: 1;
    visibility: visible;
    transition: opacity 120ms;
  }

  footer strong {
    font-size: calc(40 * var(--u));
    font-weight: 700;
  }

  .hint {
    display: flex;
    align-items: center;
    gap: calc(18 * var(--u));
    margin-left: auto;
    font-weight: 600;
  }

  kbd {
    padding: calc(6 * var(--u)) calc(20 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
    font: inherit;
    font-size: calc(30 * var(--u));
    font-weight: 750;
  }
</style>
