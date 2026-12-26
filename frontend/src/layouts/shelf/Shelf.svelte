<script lang="ts">
  import ActionHint from "../../ActionHint.svelte";
  import AppIcon from "../../AppIcon.svelte";
  import Preview from "../../Preview.svelte";
  import StatusBar from "../../StatusBar.svelte";
  import type { HomeView } from "../../types";

  let { view }: { view: HomeView } = $props();

  const current = $derived(view.cards[view.focused]);
</script>

<main>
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
      <li class={{ focused: i === view.focused }} aria-current={i === view.focused} data-i={i} style:--hue={card.hue}>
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
    outline-color: var(--ink);
    transform: translateY(calc(-14 * var(--u)));
  }

  li span {
    width: calc(64 * var(--u));
    height: calc(64 * var(--u));
  }
</style>
