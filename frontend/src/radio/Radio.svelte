<script lang="ts">
  import Screen from "../screens/Screen.svelte";
  import { columns, type RadioView } from "./radio";
  import Phrase from "../input/Phrase.svelte";

  let { view, open, clock }: { view: RadioView; open: boolean; clock: string } = $props();

  const row = $derived(Math.floor(view.focused / columns));
</script>

<Screen {view} {open} {clock} full>
  <p class="status" role="status">{view.status}</p>

  <div class="window">
    <!-- Three rows show: the list moves once there are more. -->
    <ul data-hover style:--above={Math.max(0, row - 2)}>
      {#each view.stations as station, i (station.id)}
        <li class={{ focused: i === view.focused, playing: station.playing }} style:--own={station.hue} aria-current={i === view.focused} data-i={i} data-row="0">
          <strong>{station.name}</strong>
          {#if station.favourite}<span class="star" role="img" aria-label={view.favourite}>★</span>{/if}
          {#if station.state}
            <span class="state">
              {#if view.sounding}<span class="bars" aria-hidden="true"><i></i><i></i><i></i></span>{/if}
              {station.state}
            </span>
          {/if}
        </li>
      {/each}
    </ul>
  </div>

  <p class="hint"><Phrase text={view.hint} /></p>
</Screen>

<style>
  p {
    margin: 0;
  }

  .status {
    position: absolute;
    inset: calc(156 * var(--u)) calc(96 * var(--u)) auto;
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    font-weight: 600;
  }

  .window {
    position: absolute;
    inset: calc(216 * var(--u)) 0 calc(108 * var(--u));
    overflow: hidden;
  }

  /* Room around the tiles for the focus, which grows. */
  ul {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    grid-auto-rows: calc(220 * var(--u));
    gap: calc(24 * var(--u));
    width: auto;
    margin: 0;
    padding: calc(22 * var(--u)) calc(96 * var(--u));
    list-style: none;
    transform: translateY(calc(var(--above) * -244 * var(--u)));
    transition: transform 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  /* Plain colours and names: no logo is copied. */
  li {
    position: relative;
    display: grid;
    place-content: center;
    padding: calc(20 * var(--u));
    border-radius: calc(24 * var(--u));
    background: linear-gradient(160deg, oklch(0.47 0.12 var(--own)), oklch(0.3 0.08 var(--own)));
    color: oklch(0.98 0.01 var(--own));
    text-align: center;
    transition: transform 180ms ease-out;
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

  strong {
    font-size: calc(46 * var(--u));
    font-weight: 750;
    line-height: 1.15;
    overflow-wrap: anywhere;
  }

  .star {
    position: absolute;
    top: calc(12 * var(--u));
    right: calc(22 * var(--u));
    font-size: calc(36 * var(--u));
  }

  .state {
    position: absolute;
    bottom: calc(18 * var(--u));
    left: 0;
    right: 0;
    display: flex;
    justify-content: center;
    align-items: center;
    gap: calc(12 * var(--u));
    font-size: calc(28 * var(--u));
    font-weight: 650;
  }

  .playing {
    outline: calc(4 * var(--u)) solid oklch(0.98 0.01 var(--own) / 0.85);
    outline-offset: calc(-10 * var(--u));
  }

  .bars {
    display: flex;
    align-items: flex-end;
    gap: calc(4 * var(--u));
    height: calc(24 * var(--u));
  }

  .bars i {
    width: calc(6 * var(--u));
    height: 100%;
    background: currentColor;
    transform-origin: bottom;
    animation: bar 900ms ease-in-out infinite alternate;
  }

  .bars i:nth-child(2) {
    animation-delay: -600ms;
  }

  .bars i:nth-child(3) {
    animation-delay: -300ms;
  }

  @keyframes bar {
    from {
      transform: scaleY(0.3);
    }
  }

  :global([data-motion="reduced"]) .bars i {
    animation: none;
  }

  .hint {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(58 * var(--u));
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    text-align: right;
  }
</style>
