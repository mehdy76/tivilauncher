<script lang="ts">
  import Phrase from "./input/Phrase.svelte";
  import type { EngineView } from "./screens/build";

  let { view, open }: { view: EngineView; open: boolean } = $props();
</script>

<div class={["scrim", { open }]} data-key="Escape"></div>
<div class={["panel", { open }]} role="alertdialog" aria-label={view.title} aria-hidden={!open}>
  <h2>{view.title}</h2>
  <p><Phrase text={view.text} /></p>
  {#if view.percent !== undefined}
    <div class="progress">
      <div role="progressbar" aria-label={view.title} aria-valuenow={view.percent}><span style:width="{view.percent}%"></span></div>
      <b>{view.share}</b>
    </div>
  {/if}
  <ul style:--count={view.answers.length}>
    {#each view.answers as answer, i (answer)}
      <li class={{ focused: i === view.focused }} aria-current={i === view.focused} data-i={i} data-hover>{answer}</li>
    {/each}
  </ul>
</div>

<style>
  .scrim,
  .panel {
    position: absolute;
    z-index: 125;
    opacity: 0;
    transition: opacity 200ms ease-out;
  }

  .scrim {
    inset: 0;
    background: black;
    pointer-events: none;
  }

  .scrim.open {
    opacity: 0.6;
    pointer-events: auto;
  }

  .panel {
    top: 50%;
    left: 50%;
    display: grid;
    gap: calc(28 * var(--u));
    box-sizing: border-box;
    width: calc(1120 * var(--u));
    padding: calc(56 * var(--u));
    border-radius: var(--round-panel);
    background: color-mix(in oklab, var(--ground) 92%, var(--ink));
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--panel-edge), 0 calc(20 * var(--u)) calc(80 * var(--u)) oklch(0 0 0 / 0.7);
    color: var(--ink);
    text-align: center;
    transform: translate(-50%, -50%) scale(0.96);
    visibility: hidden;
    transition:
      transform 240ms cubic-bezier(0.16, 1, 0.3, 1),
      opacity 200ms ease-out,
      visibility 0s 240ms;
  }

  .panel.open {
    opacity: 1;
    transform: translate(-50%, -50%);
    visibility: visible;
    transition:
      transform 240ms cubic-bezier(0.16, 1, 0.3, 1),
      opacity 200ms ease-out;
  }

  h2,
  p,
  ul {
    margin: 0;
    padding: 0;
  }

  h2 {
    font-family: var(--display);
    font-size: calc(56 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.15;
    text-wrap: balance;
  }

  p {
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    line-height: 1.4;
    text-wrap: balance;
  }

  .progress {
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    margin-top: calc(12 * var(--u));
  }

  .progress div {
    flex: 1;
    height: calc(14 * var(--u));
    border-radius: calc(7 * var(--u));
    background: color-mix(in oklab, var(--ink) 18%, transparent);
    overflow: hidden;
  }

  .progress span {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--ink);
    transition: width 200ms linear;
  }

  b {
    min-width: calc(110 * var(--u));
    font-size: calc(36 * var(--u));
    font-variant-numeric: tabular-nums;
    text-align: right;
  }

  ul {
    display: grid;
    grid-template-columns: repeat(var(--count), minmax(0, calc(500 * var(--u))));
    justify-content: center;
    gap: calc(24 * var(--u));
    margin-top: calc(12 * var(--u));
    list-style: none;
  }

  li {
    padding: calc(24 * var(--u)) 0;
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ink) 10%, transparent);
    font-size: calc(36 * var(--u));
    font-weight: 600;
    line-height: 1.2;
  }

  li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }
</style>
