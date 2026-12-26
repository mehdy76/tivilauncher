<script lang="ts">
  import { flip } from "svelte/animate";
  import ActionHint from "../../ActionHint.svelte";
  import AppIcon from "../../AppIcon.svelte";
  import Preview from "../../Preview.svelte";
  import StatusBar from "../../StatusBar.svelte";
  import type { HomeView } from "../../types";

  let { view }: { view: HomeView } = $props();

  // The style sheet cannot stop this one.
  const duration = matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 200;

  const current = $derived(view.cards[view.focused]);
</script>

<main>
  {#each view.cards as card, i (card.id)}
    <div class={["light", { lit: i === view.focused }]} style:--hue={card.hue}></div>
  {/each}
  {#if current}
    <section class="stage">
      <h2>{current.name}</h2>
      {#if current.message}<p class={{ error: current.status === "error" }}>{current.message}</p>{/if}
      <div class="hints">
        <ActionHint action={current.action} />
        {#if current.more}<ActionHint action={current.more} />{/if}
      </div>
    </section>
    {#if current.preview}
      <div class="preview" style:--hue={current.hue}><Preview preview={current.preview} /></div>
    {/if}
  {/if}
  <ul>
    {#each view.cards as card, i (card.id)}
      <li
        animate:flip={{ duration }}
        class={{ focused: i === view.focused, moving: view.moving && i === view.focused, first: i === 0, last: i === view.cards.length - 1 }}
        aria-current={i === view.focused}
        data-i={i}
        style:--hue={card.hue}
      >
        <span><AppIcon icon={card.icon} name={card.name} /></span>
        {card.name}
      </li>
    {/each}
  </ul>
  <StatusBar {view} />
</main>

<style>
  main {
    position: absolute;
    inset: 0;
    --move: 200ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  .light {
    position: absolute;
    inset: 0;
    background: radial-gradient(
      ellipse at 70% 0%,
      oklch(var(--lit-l) var(--lit-c) var(--hue) / var(--glow)),
      transparent 75%
    );
    opacity: 0;
    transition: opacity var(--move);
  }

  .lit {
    opacity: 1;
  }

  .stage {
    position: absolute;
    left: calc(96 * var(--u));
    top: calc(250 * var(--u));
    display: grid;
    justify-items: start;
    gap: calc(34 * var(--u));
  }

  .hints {
    display: flex;
    gap: calc(48 * var(--u));
  }

  .preview {
    position: absolute;
    right: calc(96 * var(--u));
    top: calc(250 * var(--u));
    width: calc(876 * var(--u));
  }

  h2,
  p {
    margin: 0;
  }

  h2 {
    font-size: calc(148 * var(--u));
    font-weight: 700;
    letter-spacing: -0.035em;
    line-height: 1;
  }

  p {
    max-width: 30ch;
    font-size: calc(40 * var(--u));
    line-height: 1.3;
  }

  .error {
    color: var(--alert);
  }

  ul {
    position: absolute;
    left: calc(96 * var(--u));
    bottom: calc(90 * var(--u));
    display: flex;
    gap: calc(36 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    position: relative;
    display: flex;
    align-items: center;
    gap: calc(24 * var(--u));
    height: calc(150 * var(--u));
    padding: 0 calc(44 * var(--u));
    border-radius: calc(20 * var(--u));
    background: oklch(var(--rest-l) var(--rest-c) var(--hue));
    color: var(--ink-soft);
    font-size: calc(40 * var(--u));
    font-weight: 600;
    outline: calc(6 * var(--u)) solid transparent;
    outline-offset: calc(8 * var(--u));
    transition: transform var(--move);
  }

  li.focused {
    background: oklch(var(--lit-l) var(--lit-c) var(--hue));
    color: var(--ink);
    outline-color: var(--ring);
    box-shadow: var(--focus-shadow);
    transform: translateY(calc(-14 * var(--u))) scale(var(--tile-scale));
  }

  li.moving {
    z-index: 1;
    transform: translateY(calc(-34 * var(--u))) scale(var(--tile-scale));
  }

  /* Where it can still go. */
  .moving::before,
  .moving::after {
    position: absolute;
    top: 50%;
    width: calc(12 * var(--u));
    height: calc(12 * var(--u));
    border: solid currentColor;
    border-width: calc(5 * var(--u)) calc(5 * var(--u)) 0 0;
    content: "";
  }

  .moving::before {
    left: calc(20 * var(--u));
    transform: translateY(-50%) rotate(-135deg);
  }

  .moving::after {
    right: calc(20 * var(--u));
    transform: translateY(-50%) rotate(45deg);
  }

  .moving.first::before,
  .moving.last::after {
    visibility: hidden;
  }

  li span {
    width: calc(64 * var(--u));
    height: calc(64 * var(--u));
  }
</style>
