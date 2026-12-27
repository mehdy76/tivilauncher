<script lang="ts">
  import type { Snippet } from "svelte";
  import { renderSVG } from "uqr";
  import ActionHint from "../ActionHint.svelte";
  import AlertIcon from "../AlertIcon.svelte";
  import type { ScreenView } from "../types";

  /** With floating, a panel in the middle, over what was there. */
  let {
    view,
    open,
    clock,
    floating = false,
    children,
  }: { view: ScreenView; open: boolean; clock: string; floating?: boolean; children?: Snippet } = $props();

  const qr = $derived(view.panel?.code ? renderSVG(view.panel.code.url, { border: 2 }) : "");
</script>


{#if floating}<div class={["scrim", { open }]} data-key="Escape"></div>{/if}
<main class={{ open, floating }} style:--hue={view.hue} aria-hidden={!open}>
  <header>
    <h1>{view.title}</h1>
    {#if view.note}<p class="note" role="status"><AlertIcon />{view.note}</p>{/if}
    {#if !floating}<time>{clock}</time>{/if}
  </header>

  {#if view.panel}
    <section class="panel">
      <div>
        <h2>{view.panel.title}</h2>
        {#if view.panel.text}<p>{view.panel.text}</p>{/if}
        {#if view.panel.code}
          <p class="site">{view.panel.code.site}</p>
          <p class="code">{view.panel.code.value}</p>
        {/if}
        {#if view.panel.busy}<div class="progress"><span></span></div>{/if}
        {#if view.panel.action}
          {#if floating}<span class="button" data-key="Enter">{view.panel.action.label}</span>{:else}<ActionHint action={view.panel.action} />{/if}
        {/if}
      </div>
      <!-- Generated here from the address, not received from anywhere. -->
      <div class="side">
        {#if qr}<div class="qr">{@html qr}</div>{/if}
        {#if view.panel.list}
          <p>{view.panel.list.title}</p>
          <ul>
            {#each view.panel.list.items as item (item.label)}
              <li class={{ focused: item.focused }} aria-current={item.used}>
                <span>{item.label}</span>{item.value}
                <svg viewBox="0 0 24 24" aria-hidden="true">{#if item.used}<path d="m5 12.5 4.5 4.5L19 7.5" />{/if}</svg>
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    </section>
  {:else}
    {@render children?.()}
  {/if}
</main>

<style>
  main {
    position: absolute;
    inset: 0;
    z-index: 120;
    color: var(--ink);
    background:
      var(--page),
      linear-gradient(180deg, oklch(var(--rest-l) var(--rest-c) var(--hue)), oklch(calc(var(--rest-l) * var(--deep)) var(--rest-c) var(--hue)))
      var(--ground);
    transform: translateX(100%);
    visibility: hidden;
    --move: 240ms cubic-bezier(0.16, 1, 0.3, 1);
    transition:
      transform var(--move),
      visibility 0s 240ms;
  }

  main.open {
    transform: none;
    visibility: visible;
    transition: transform var(--move);
  }

  .scrim {
    position: absolute;
    inset: 0;
    z-index: 120;
    background: black;
    opacity: 0;
    pointer-events: none;
    transition: opacity 220ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  .scrim.open {
    opacity: 0.5;
    pointer-events: auto;
  }

  main.floating {
    inset: calc(90 * var(--u)) calc(210 * var(--u));
    border-radius: var(--round-panel);
    background: var(--panel);
    backdrop-filter: var(--panel-filter);
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--panel-edge), 0 calc(20 * var(--u)) calc(80 * var(--u)) oklch(0 0 0 / 0.7);
    overflow: hidden;
    opacity: 0;
    transform: scale(0.94);
    transition:
      transform var(--move),
      opacity var(--move),
      visibility 0s 240ms;
  }

  main.floating.open {
    opacity: 1;
    transform: none;
    transition:
      transform var(--move),
      opacity var(--move);
  }

  .floating header {
    inset: calc(48 * var(--u)) calc(72 * var(--u)) auto;
  }

  .floating .panel {
    inset: calc(140 * var(--u)) calc(72 * var(--u)) calc(48 * var(--u));
    gap: calc(56 * var(--u));
  }

  .floating .panel h2 {
    font-size: calc(60 * var(--u));
  }

  .floating .panel p {
    font-size: calc(32 * var(--u));
  }

  .floating .panel .code {
    font-size: calc(88 * var(--u));
  }

  .button {
    padding: calc(20 * var(--u)) calc(40 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
    font-size: calc(34 * var(--u));
    font-weight: 700;
    line-height: 1.2;
  }

  header {
    position: absolute;
    inset: calc(54 * var(--u)) calc(96 * var(--u)) auto;
    display: flex;
    align-items: baseline;
    gap: calc(40 * var(--u));
  }

  h1,
  h2,
  p {
    margin: 0;
    padding: 0;
  }

  h1 {
    font-family: var(--display);
    font-size: calc(64 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.1;
  }

  .note {
    display: flex;
    align-items: center;
    gap: calc(14 * var(--u));
    color: var(--alert);
    font-size: calc(28 * var(--u));
    font-weight: 500;
  }

  time {
    align-self: flex-start;
    margin-left: auto;
    line-height: 1;
    color: var(--ink-soft);
    font-size: calc(44 * var(--u));
    font-weight: 500;
  }

  .panel {
    position: absolute;
    inset: calc(156 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u));
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: calc(96 * var(--u));
  }

  .panel > div:first-child {
    display: grid;
    justify-items: start;
    gap: calc(32 * var(--u));
    max-width: calc(1080 * var(--u));
  }

  .panel h2 {
    font-family: var(--display);
    font-size: calc(80 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.05;
    text-wrap: balance;
  }

  .panel p {
    max-width: 38ch;
    font-size: calc(38 * var(--u));
    line-height: 1.35;
    text-wrap: pretty;
  }

  .panel .site {
    color: var(--ink-soft);
  }

  .panel .code {
    margin-top: calc(-20 * var(--u));
    font-size: calc(96 * var(--u));
    font-weight: 700;
    letter-spacing: 0.08em;
    line-height: 1.1;
  }

  /* Phones need dark modules on a light ground. */
  .qr {
    flex: none;
    width: calc(480 * var(--u));
    height: calc(480 * var(--u));
    border-radius: var(--round-row);
    background: oklch(0.95 0.012 90);
    overflow: hidden;
  }

  .qr :global(svg) {
    display: block;
    width: 100%;
    height: 100%;
    mix-blend-mode: multiply;
  }

  .side {
    flex: none;
    display: grid;
    justify-items: end;
  }

  .panel .side p {
    margin: calc(28 * var(--u)) 0 calc(10 * var(--u));
    max-width: none;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }

  ul {
    width: calc(640 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: calc(20 * var(--u));
    padding: calc(6 * var(--u)) calc(20 * var(--u));
    border-radius: var(--round-row);
    font-size: calc(30 * var(--u));
    font-weight: 600;
  }

  li span {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  li.focused {
    background: var(--ink);
    color: var(--ground);
  }

  li svg {
    width: calc(32 * var(--u));
    height: calc(32 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .progress {
    width: calc(420 * var(--u));
    height: calc(6 * var(--u));
    border-radius: calc(3 * var(--u));
    background: color-mix(in oklab, var(--ink) 18%, transparent);
    overflow: hidden;
  }

  .progress span {
    display: block;
    width: 35%;
    height: 100%;
    border-radius: inherit;
    background: var(--ink);
    animation: slide 1.4s ease-in-out infinite;
  }

  @media (prefers-reduced-motion: reduce) {
    .progress {
      display: none;
    }
  }

  @keyframes slide {
    from {
      transform: translateX(-100%);
    }
    to {
      transform: translateX(290%);
    }
  }
</style>
