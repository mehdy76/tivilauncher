<script lang="ts">
  import Screen from "../screens/Screen.svelte";
  import Discs from "../video/Discs.svelte";
  import type { MusicView } from "./music";

  let { view, title, hue, focused, open, clock }: {
    /** Undefined once the music has gone, while the screen leaves. */
    view: MusicView | undefined;
    title: string;
    hue: number;
    focused: number;
    open: boolean;
    clock: string;
  } = $props();
</script>

<Screen view={{ title, note: "", hue }} {open} {clock} full>
  {#if view}
    <div class="music">
      <div class="cover">
        {#if view.cover}
          <img src={view.cover} alt="" />
        {:else}
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 18V6l10-2v12 M9 18a2.500 2.500 0 1 1-5 0 2.500 2.500 0 0 1 5 0Z M19 16a2.500 2.500 0 1 1-5 0 2.500 2.500 0 0 1 5 0Z" /></svg>
        {/if}
      </div>
      <div class="about">
        <p class="state" role="status">{view.state}</p>
        <h2>{view.title}</h2>
        {#if view.by}<p class="by">{view.by}</p>{/if}
        {#if view.album}<p class="album">{view.album}</p>{/if}
        {#if view.time}
          <div class="time">
            <span>{view.time.at}</span>
            <div class="track" role="progressbar" aria-valuenow={Math.round(view.time.share * 100)}><div style:--share={view.time.share}></div></div>
            <span>{view.time.length}</span>
          </div>
        {/if}
        {#if view.buttons.length}<div data-hover><Discs place="buttons" items={view.buttons} {focused} /></div>{/if}
        <p class="note" role="status">{view.note}</p>
      </div>
    </div>
  {/if}
</Screen>

<style>
  p,
  h2 {
    margin: 0;
  }

  .music {
    position: absolute;
    inset: calc(180 * var(--u)) calc(96 * var(--u)) calc(80 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(88 * var(--u));
  }

  .cover {
    flex: none;
    display: grid;
    place-items: center;
    width: calc(680 * var(--u));
    height: calc(680 * var(--u));
    overflow: hidden;
    border-radius: calc(28 * var(--u));
    background: linear-gradient(160deg, oklch(0.47 0.12 var(--hue)), oklch(0.3 0.08 var(--hue)));
    color: oklch(0.98 0.01 var(--hue));
    box-shadow: 0 calc(24 * var(--u)) calc(80 * var(--u)) oklch(0 0 0 / 0.45);
  }

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  svg {
    width: 38%;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .about {
    flex: 1;
    min-width: 0;
  }

  .state,
  .album {
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    font-weight: 600;
  }

  h2,
  .by,
  .album {
    display: -webkit-box;
    overflow: hidden;
    overflow-wrap: anywhere;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 1;
    line-clamp: 1;
  }

  h2 {
    margin-top: calc(14 * var(--u));
    font-size: calc(76 * var(--u));
    font-weight: 750;
    letter-spacing: -0.02em;
    line-height: 1.15;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  .by {
    margin-top: calc(16 * var(--u));
    font-size: calc(46 * var(--u));
    font-weight: 600;
    line-height: 1.25;
  }

  .album {
    margin-top: calc(8 * var(--u));
    line-height: 1.3;
  }

  .time {
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    margin-top: calc(44 * var(--u));
    font-size: calc(32 * var(--u));
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  .track {
    flex: 1;
    height: calc(12 * var(--u));
    overflow: hidden;
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ink) 32%, transparent);
  }

  .track div {
    height: 100%;
    background: var(--key);
    transform: scaleX(var(--share));
    transform-origin: left;
  }

  .note {
    min-height: calc(42 * var(--u));
    margin-top: calc(20 * var(--u));
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    line-height: 1.3;
  }
</style>
