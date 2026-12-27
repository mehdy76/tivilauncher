<script lang="ts">
  /** A small home screen, drawn with the variables of a theme. */
  let { value }: { value: string } = $props();

  const hues = [25, 295, 235, 165];
</script>

<div class="screen" data-theme={value} aria-hidden="true">
  <b>21:05</b>
  <h3>Severance</h3>
  <p><kbd>OK</kbd><i></i></p>
  <ul>
    {#each hues as hue, i (hue)}<li class={{ lit: i === 1 }} style:--hue={hue}></li>{/each}
  </ul>
</div>

<style>
  /* In pixels of the 1080p page, all made smaller. */
  .screen {
    --u: calc(min(100vw / 1920, 100vh / 1080) * min(var(--scale, 1), 1) * 0.32);
    position: relative;
    height: calc(512 * var(--u));
    border-radius: calc(36 * var(--u));
    background: var(--page) var(--ground);
    box-shadow: inset 0 0 0 calc(4 * var(--u)) color-mix(in oklab, var(--ink) 16%, transparent);
    color: var(--ink);
    font-family: var(--font);
    overflow: hidden;
  }

  b {
    position: absolute;
    top: calc(52 * var(--u));
    right: calc(72 * var(--u));
    color: var(--ink-soft);
    font-family: var(--display);
    font-variant-numeric: lining-nums;
    font-size: calc(76 * var(--u));
    font-weight: var(--display-weight);
    line-height: 1;
  }

  h3 {
    position: absolute;
    top: calc(74 * var(--u));
    left: calc(72 * var(--u));
    margin: 0;
    font-family: var(--display);
    font-size: calc(132 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    line-height: 1;
    text-transform: var(--display-case);
  }

  p {
    position: absolute;
    top: calc(214 * var(--u));
    left: calc(72 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    margin: 0;
  }

  kbd {
    padding: calc(12 * var(--u)) calc(36 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
    font: inherit;
    font-size: calc(44 * var(--u));
    font-weight: 750;
    line-height: 1.1;
  }

  i {
    width: calc(240 * var(--u));
    height: calc(24 * var(--u));
    border-radius: calc(12 * var(--u));
    background: var(--ink-soft);
  }

  ul {
    position: absolute;
    inset: auto calc(72 * var(--u)) calc(46 * var(--u));
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: calc(44 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    height: calc(156 * var(--u));
    border-radius: var(--round-tile);
    background: linear-gradient(oklch(var(--rest-l) var(--rest-c) var(--hue)), oklch(calc(var(--rest-l) * var(--deep)) var(--rest-c) var(--hue)));
    box-shadow: 0 0 0 calc(4 * var(--u)) var(--line);
  }

  .lit {
    background: linear-gradient(oklch(var(--lit-l) var(--lit-c) var(--hue)), oklch(calc(var(--lit-l) * var(--deep)) var(--lit-c) var(--hue)));
    outline: calc(var(--ring-width) * 1.6) solid var(--ring);
    outline-offset: var(--ring-gap);
    box-shadow: var(--focus-shadow);
    transform: scale(var(--tile-scale));
  }
</style>
