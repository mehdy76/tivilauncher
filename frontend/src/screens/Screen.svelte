<script lang="ts">
  import type { Snippet } from "svelte";
  import { renderSVG } from "uqr";
  import ActionHint from "../ActionHint.svelte";
  import AlertIcon from "../AlertIcon.svelte";
  import type { ScreenView } from "../types";

  let { view, open, clock, children }: { view: ScreenView; open: boolean; clock: string; children?: Snippet } = $props();

  const qr = $derived(view.panel?.code ? renderSVG(view.panel.code.url, { border: 2 }) : "");
</script>


<main class={{ open }} style:--hue={view.hue} aria-hidden={!open}>
  <header>
    <h1>{view.title}</h1>
    {#if view.note}<p class="note" role="status"><AlertIcon />{view.note}</p>{/if}
    <time>{clock}</time>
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
        {#if view.panel.action}<ActionHint action={view.panel.action} />{/if}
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
    background: linear-gradient(
        180deg,
        oklch(var(--rest-l) var(--rest-c) var(--hue)),
        oklch(calc(var(--rest-l) * 0.6) var(--rest-c) var(--hue))
      )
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
    font-size: calc(64 * var(--u));
    font-weight: 700;
    letter-spacing: -0.025em;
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
    font-size: calc(80 * var(--u));
    font-weight: 700;
    letter-spacing: -0.03em;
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
    border-radius: calc(24 * var(--u));
    background: var(--ink);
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
    border-radius: calc(14 * var(--u));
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
    background: oklch(1 0 0 / 0.18);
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
