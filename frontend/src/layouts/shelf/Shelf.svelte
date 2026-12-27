<script lang="ts">
  import { fitWidth } from "../../scale.svelte";
  import { flip } from "svelte/animate";
  import ActionHint from "../../ActionHint.svelte";
  import AppIcon from "../../AppIcon.svelte";
  import { motionReduced } from "../../motion.svelte";
  import Preview from "../../Preview.svelte";
  import StatusBar from "../../StatusBar.svelte";
  import StateIcon from "../../StateIcon.svelte";
  import type { HomeView } from "../../types";
  import { rowShift } from "./geometry";

  let { view }: { view: HomeView } = $props();

  // The style sheet cannot stop this one.
  const duration = $derived(motionReduced() ? 0 : 200);

  // The names decide the widths, so the page is asked for them. In 1080p pixels.
  let width = $state(0);
  let row = $state<HTMLElement>();
  let shift = $state(0);
  $effect(() => {
    const tile = row?.children[view.focused] as HTMLElement | undefined;
    void view.cards;
    if (!row || !tile || !width) return;
    const unit = width / fitWidth();
    shift = rowShift(tile.offsetLeft, tile.offsetWidth, row.offsetWidth, width - 192 * unit) / unit;
  });

  const current = $derived(view.cards[view.focused]);
</script>

<main bind:clientWidth={width} class={["fits", view.place, { away: view.away, over: view.over, signs: view.cards.some((card) => card.open) }]}>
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
    {#if current.preview && !view.place}
      <div class="preview" style:--hue={current.hue}><Preview preview={current.preview} /></div>
    {/if}
  {/if}
  <ul bind:this={row} style:--shift={shift}>
    {#each view.cards as card, i (card.id)}
      <li
        animate:flip={{ duration }}
        class={{ open: card.open, focused: i === view.focused, moving: view.moving && i === view.focused, first: i === 0, last: i === view.cards.length - 1 }}
        aria-current={i === view.focused}
        data-i={i}
        style:--hue={card.hue}
      >
        <span><AppIcon icon={card.icon} image={card.image} name={card.name} /></span>
        <em>{card.name}</em>
        {#if card.open}<b><StateIcon sign={card.open.state} label={card.open.label} /></b>{/if}
      </li>
    {/each}
  </ul>
  <StatusBar {view} />
</main>

<style>
  main {
    position: absolute;
    inset: 0;
    background: var(--page) var(--ground);
    --move: 200ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  /* Something plays behind: dark under the words and the clock, clear elsewhere. */
  .over {
    --dense: color-mix(in oklch, var(--ground) 95%, transparent);
    --thin: color-mix(in oklch, var(--ground) 20%, transparent);
    background: linear-gradient(color-mix(in oklch, var(--ground) 80%, transparent) 9%, var(--thin) 24%, var(--thin) 30%, var(--dense) 54%);
  }

  .over.raised {
    background: linear-gradient(var(--dense) 60%, var(--thin) 84%);
  }

  .over .light {
    display: none;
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

  /* Away from the application in a corner, or low to let the video show. */
  .low .stage {
    top: auto;
    bottom: calc(310 * var(--u));
  }

  /* Under what the bar says. */
  .raised .stage {
    top: calc(150 * var(--u));
    gap: calc(24 * var(--u));
  }

  .raised ul {
    bottom: calc(456 * var(--u));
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
    font-family: var(--display);
    font-size: calc(148 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1;
    max-width: calc(1728 * var(--u));
    padding: 0.2em 0; /* or the ellipsis would clip accents and descenders */
    margin: -0.2em 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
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
    width: max-content;
    margin: 0;
    padding: 0;
    list-style: none;
    transform: translateX(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  em {
    max-width: calc(420 * var(--u));
    overflow: hidden;
    font-style: normal;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  li {
    position: relative;
    display: flex;
    align-items: center;
    gap: calc(24 * var(--u));
    height: calc(150 * var(--u));
    padding: 0 calc(44 * var(--u));
    border-radius: var(--round-row);
    background: oklch(var(--rest-l) var(--rest-c) var(--hue));
    color: var(--ink-soft);
    font-size: calc(40 * var(--u));
    font-weight: 600;
    outline: var(--ring-width) solid transparent;
    outline-offset: var(--ring-gap);
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--line);
    transition: transform var(--move);
  }

  li.focused {
    background: oklch(var(--lit-l) var(--lit-c) var(--hue));
    color: var(--ink);
    outline-color: var(--ring);
    box-shadow: var(--focus-shadow);
    transform: translateY(calc(-14 * var(--u))) scale(var(--tile-scale));
  }

  .away li.focused {
    outline-color: transparent;
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--line);
    transform: none;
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

  li b {
    width: calc(36 * var(--u));
    height: calc(36 * var(--u));
    margin-left: calc(-12 * var(--u));
  }

  .signs ul {
    gap: calc(22 * var(--u));
  }

  /* Hardly wider with the icon: the row must still fit. */
  li.open:not(.moving) {
    padding: 0 calc(24 * var(--u));
  }

  li span {
    width: calc(64 * var(--u));
    height: calc(64 * var(--u));
  }
</style>
