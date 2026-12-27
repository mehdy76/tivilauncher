<script lang="ts">
  import { pageHeight, pageWidth } from "../scale.svelte";
  import { motionReduced } from "../motion.svelte";
  import { fade } from "svelte/transition";
  import type { PhotosView } from "./photos";
  import Screen from "./Screen.svelte";
  import Cap from "../input/Cap.svelte";

  let { view, open, clock }: { view: PhotosView; open: boolean; clock: string } = $props();

  const still = $derived(motionReduced());
  const albums = $derived(view.id === "albums");
  // In units of --u. Only the rows around the focus are drawn: an album may hold 20 000.
  const step = $derived(albums ? 392 : 224);
  const shown = $derived(Math.max(1, Math.floor((pageHeight() - 160) / step)));
  const rows = $derived(Math.ceil(view.tiles.length / view.columns));
  const row = $derived(Math.floor(view.focused / view.columns));
  const top = $derived(Math.max(0, Math.min(shown > 1 ? row - 1 : row, rows - shown)));
  const first = $derived(Math.max(0, top - 1) * view.columns);
  const drawn = $derived(view.tiles.slice(first, (top + shown + 3) * view.columns));

  // The one after, ready before it is asked for.
  $effect(() => {
    if (view.one) new Image().src = view.one.next;
  });
</script>

<Screen {view} {open} {clock}>
  <div class="window">
    {#key view.id}
      <ul class={{ albums }} style:--top={top} style:--step={step} style:--columns={view.columns} style:--room={pageWidth() - 192}>
        {#each drawn as tile, n (tile.id)}
          {const i = $derived(first + n)}
          <li
            class={{ focused: i === view.focused }}
            aria-current={i === view.focused}
            data-i={i}
            data-row="0"
            style:--line={Math.floor(i / view.columns)}
            style:--column={i % view.columns}
          >
            {#if open}<img src={tile.src} alt="" decoding="async" />{/if}
            {#if tile.name}
              <p><strong>{tile.name}</strong><span>{tile.count}</span></p>
            {/if}
          </li>
        {/each}
      </ul>
    {/key}
  </div>

  {#if view.one}
    {const one = $derived(view.one)}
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
  {/if}
</Screen>

<style>
  .window {
    position: absolute;
    inset: calc(160 * var(--u)) 0 0;
    overflow: hidden;
  }

  ul {
    --gap: 24;
    --wide: calc((var(--room) - (var(--columns) - 1) * var(--gap)) / var(--columns));
    position: absolute;
    inset: calc(20 * var(--u)) calc(96 * var(--u)) auto;
    margin: 0;
    padding: 0;
    list-style: none;
    transform: translateY(calc(var(--top) * var(--step) * -1 * var(--u)));
    transition: transform var(--move);
  }

  li {
    position: absolute;
    top: calc(var(--line) * var(--step) * var(--u));
    left: calc(var(--column) * (var(--wide) + var(--gap)) * var(--u));
    width: calc(var(--wide) * var(--u));
    height: calc(200 * var(--u));
    border-radius: calc(16 * var(--u));
    background: color-mix(in oklab, var(--ink) 9%, transparent);
    transition: transform var(--move);
  }

  .albums li {
    display: flex;
    flex-direction: column;
    height: calc(362 * var(--u));
  }

  li img {
    display: block;
    width: 100%;
    height: 100%;
    border-radius: inherit;
    object-fit: cover;
  }

  .albums img {
    height: calc(264 * var(--u));
    border-radius: calc(16 * var(--u)) calc(16 * var(--u)) 0 0;
  }

  li.focused {
    z-index: 1;
    box-shadow:
      0 0 0 calc(6 * var(--u) * var(--highlight, 1)) var(--ring),
      var(--focus-shadow);
    transform: scale(var(--tile-scale));
  }

  :global([data-theme="daylight"]) li.focused {
    box-shadow:
      0 0 0 calc(5 * var(--u) * var(--highlight, 1)) var(--ground),
      0 0 0 calc(12 * var(--u) * var(--highlight, 1)) var(--ring),
      var(--focus-shadow);
  }

  p {
    display: grid;
    align-content: center;
    flex: 1;
    min-width: 0;
    margin: 0;
    padding: 0 calc(22 * var(--u));
  }

  p strong,
  p span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  p strong {
    font-size: calc(32 * var(--u));
    font-weight: 650;
    line-height: 1.3;
  }

  p span {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    line-height: 1.3;
  }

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
