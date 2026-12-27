<script lang="ts">
  /** The home screen in small: which application is chosen, and where its content goes. */
  let { value }: { value: string } = $props();

  const hues = [25, 295, 325, 235, 165];
  /** The large tile comes first in the mosaic, or it would not look like one. */
  const chosen = $derived(value === "mosaic" ? 0 : 1);
  /** Those that draw the content in the chosen one. */
  const within = $derived(value === "columns" || value === "mosaic");
</script>

{#snippet content()}
  <h3>{value === "mosaic" ? "YouTube" : "Jellyfin"}</h3>
  <p><kbd>OK</kbd><i></i></p>
  <div class="videos"><b></b><b></b></div>
{/snippet}

<div class={["screen", value]} aria-hidden="true">
  <ul>
    {#each hues as hue, i (hue)}
      <li class={{ lit: i === chosen }} style:--hue={hue}>{#if i === chosen && within}{@render content()}{/if}</li>
    {/each}
  </ul>
  {#if !within}<section>{@render content()}</section>{/if}
</div>

<style>
  /* In pixels of the 1080p page, all made smaller. */
  .screen {
    --u: calc(min(100vw / 1920, 100vh / 1080) * min(var(--scale, 1), 1) * 0.19);
    position: relative;
    height: calc(1080 * var(--u));
    border-radius: calc(48 * var(--u));
    background: var(--page) var(--ground);
    box-shadow: inset 0 0 0 calc(4 * var(--u)) color-mix(in oklab, var(--ink) 16%, transparent);
    color: var(--ink);
    overflow: hidden;
  }

  ul,
  h3,
  p {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    box-sizing: border-box;
    background: oklch(var(--rest-l) var(--rest-c) var(--hue));
    box-shadow: 0 0 0 calc(4 * var(--u)) var(--line);
  }

  .lit {
    background: linear-gradient(165deg, oklch(var(--lit-l) var(--lit-c) var(--hue)), oklch(calc(var(--lit-l) * var(--deep)) var(--lit-c) var(--hue)));
  }

  .columns ul {
    display: grid;
    grid-template-columns: 1fr 6fr 1fr 1fr 1fr;
    height: 100%;
  }

  .columns .lit {
    padding: calc(230 * var(--u)) calc(90 * var(--u)) 0;
  }

  .shelf ul {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(90 * var(--u));
    display: grid;
    grid-template-columns: repeat(5, 1fr);
    gap: calc(36 * var(--u));
  }

  .shelf li {
    height: calc(150 * var(--u));
    border-radius: var(--round-row);
  }

  .shelf .lit {
    outline: calc(12 * var(--u)) solid var(--ink);
    outline-offset: calc(8 * var(--u));
  }

  .mosaic ul {
    position: absolute;
    inset: calc(150 * var(--u)) calc(96 * var(--u)) calc(90 * var(--u));
    display: grid;
    grid-template: repeat(3, 1fr) / repeat(4, 1fr);
    gap: calc(36 * var(--u));
  }

  .mosaic li {
    border-radius: var(--round-tile);
  }

  .mosaic .lit {
    grid-area: 1 / 1 / 3 / 3;
    padding: calc(70 * var(--u)) calc(60 * var(--u)) 0;
    outline: calc(12 * var(--u)) solid var(--ink);
    outline-offset: calc(8 * var(--u));
  }

  .mosaic li:nth-child(2),
  .mosaic li:nth-child(5) {
    grid-column: span 2;
  }

  .mosaic .videos {
    display: none;
  }

  .summary ul {
    position: absolute;
    inset: calc(180 * var(--u)) auto auto calc(80 * var(--u));
    display: grid;
    gap: calc(30 * var(--u));
    width: calc(470 * var(--u));
  }

  .summary li {
    height: calc(130 * var(--u));
    border-radius: var(--round-row);
  }

  .summary .lit {
    background: var(--key);
  }

  .summary section {
    left: calc(680 * var(--u));
  }

  section {
    position: absolute;
    inset: calc(200 * var(--u)) calc(96 * var(--u)) auto;
  }

  h3 {
    font-family: var(--display);
    font-size: calc(148 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    line-height: 1;
    text-transform: var(--display-case);
  }

  p {
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    margin: calc(40 * var(--u)) 0;
  }

  kbd {
    padding: calc(12 * var(--u)) calc(36 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
    font: inherit;
    font-size: calc(50 * var(--u));
    font-weight: 750;
    line-height: 1.1;
  }

  i {
    width: calc(260 * var(--u));
    height: calc(24 * var(--u));
    border-radius: calc(12 * var(--u));
    background: var(--ink-soft);
  }

  .videos {
    display: flex;
    gap: calc(30 * var(--u));
  }

  b {
    width: calc(340 * var(--u));
    height: calc(190 * var(--u));
    border-radius: var(--round-tile);
    background: color-mix(in oklab, var(--ink) 30%, transparent);
  }

  .shelf .videos {
    position: absolute;
    top: 0;
    right: 0;
  }
</style>
