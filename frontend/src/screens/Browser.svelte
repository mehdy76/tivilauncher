<script lang="ts">
  import ActionHint from "../ActionHint.svelte";
  import AppIcon from "../AppIcon.svelte";
  import type { BrowserView, SiteView } from "./browser";
  import Screen from "./Screen.svelte";
  import Phrase from "../input/Phrase.svelte";

  let { view, open, clock, beneath }: { view: BrowserView; open: boolean; clock: string; beneath: boolean } = $props();
</script>

{#snippet icon({ image, name, hue }: SiteView)}
  <b style:--hue={hue}><AppIcon icon="" {image} {name} /></b>
{/snippet}

<Screen {view} {open} {clock} {beneath}>
  <div class={["address", { focused: view.address.focused }]} aria-current={view.address.focused} data-i="0" data-row="0" data-hover>
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M10.500 4a6.500 6.500 0 1 0 0 13 6.500 6.500 0 0 0 0-13Z M15.500 15.500 21 21" /></svg>
    <span>{view.address.label}</span>
    <small>{view.address.note}</small>
  </div>

  <div class="lists">
    <div class="shift" style:--sites={view.hidden.sites} style:--recent={view.hidden.recent}>
      <h2>{view.labels.sites}</h2>
      {#if view.empty}
        <p class="empty"><Phrase text={view.empty} /></p>
      {:else}
        <ul class="sites">
          {#each view.sites as site, i (site.url)}
            <li class={{ focused: site.focused, gone: Math.floor(i / 5) < view.hidden.sites }} aria-current={site.focused} data-i={i} data-row="1" data-hover>
              {@render icon(site)}
              <strong>{site.name}</strong>
              <small>{site.pinned ? view.labels.pinned : site.host}</small>
            </li>
          {/each}
        </ul>
      {/if}
      {#if view.recent.length > 0}
        <h2>{view.labels.recent}</h2>
        <ul class="recent">
          {#each view.recent as page, i (page.url)}
            <li class={{ focused: page.focused }} aria-current={page.focused} data-i={i} data-row="2" data-hover>
              {@render icon(page)}
              <strong>{page.name}</strong>
              <small>{page.host}</small>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  </div>
  <div class="hints">{#each view.hints as { button, label } (label)}{#if button}<ActionHint action={{ button, label }} />{:else}<span><Phrase text={label} /></span>{/if}{/each}</div>
</Screen>

<style>
  .address,
  li {
    background: color-mix(in oklab, var(--ink) 8%, transparent);
    transition: transform var(--move);
  }

  .address {
    position: absolute;
    inset: calc(170 * var(--u)) calc(96 * var(--u)) auto;
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    height: calc(104 * var(--u));
    padding: 0 calc(40 * var(--u));
    border-radius: var(--round-row);
    font-size: calc(42 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .address svg {
    width: calc(44 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2.2;
    stroke-linecap: round;
  }

  .address span {
    flex: 1;
  }

  small {
    font-size: calc(28 * var(--u));
    font-weight: 500;
    opacity: 0.75;
  }

  .focused {
    --under: var(--key);
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  /* With room around for the focus. */
  .lists {
    position: absolute;
    inset: calc(290 * var(--u)) calc(72 * var(--u)) calc(110 * var(--u));
    overflow: hidden;
  }

  .shift {
    padding: 0 calc(24 * var(--u));
    transform: translateY(calc((var(--sites) * -254 - var(--recent) * 116) * var(--u)));
    transition: transform var(--move);
  }

  h2 {
    margin: calc(24 * var(--u)) 0 calc(18 * var(--u));
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    font-weight: 600;
    line-height: calc(40 * var(--u));
  }

  ul {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .sites {
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: calc(24 * var(--u));
  }

  .recent {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: calc(16 * var(--u)) calc(24 * var(--u));
  }

  li {
    border-radius: var(--round-tile);
  }

  .sites li {
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    height: calc(230 * var(--u));
    padding: calc(26 * var(--u)) calc(28 * var(--u));
    box-sizing: border-box;
  }

  .recent li {
    display: flex;
    align-items: center;
    gap: calc(24 * var(--u));
    height: calc(100 * var(--u));
    padding: 0 calc(28 * var(--u));
  }

  .gone {
    visibility: hidden;
  }

  li b {
    flex: none;
    width: calc(68 * var(--u));
    height: calc(68 * var(--u));
    padding: calc(12 * var(--u));
    border-radius: calc(16 * var(--u));
    background: oklch(var(--lit-l) var(--lit-c) var(--hue));
    color: var(--ink);
    box-sizing: border-box;
  }

  .sites b {
    margin-bottom: auto;
  }

  strong,
  li small {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  strong {
    font-size: calc(36 * var(--u));
    font-weight: 650;
    line-height: 1.3;
  }

  .recent strong {
    flex: 1;
    font-size: calc(34 * var(--u));
  }

  .recent small {
    flex: none;
    max-width: 40%;
  }

  .empty {
    max-width: 46ch;
    margin: 0 0 calc(30 * var(--u));
    font-size: calc(38 * var(--u));
    line-height: 1.4;
  }

  .hints {
    position: absolute;
    bottom: calc(44 * var(--u));
    left: calc(96 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(48 * var(--u));
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
  }
</style>
