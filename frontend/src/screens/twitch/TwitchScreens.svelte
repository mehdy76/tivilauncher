<script lang="ts">
  import ActionHint from "../../ActionHint.svelte";
  import AlertIcon from "../../AlertIcon.svelte";
  import { messagesFor } from "../../i18n";
  import type { Panel } from "../../types";
  import Keyboard from "../Keyboard.svelte";
  import Screen from "../Screen.svelte";
  import Channel from "./Channel.svelte";
  import Grid from "./Grid.svelte";
  import type { TwitchPages } from "./pages.svelte";
  import Row from "./Row.svelte";
  import { twitchTextsFor } from "./texts";
  import { buildPages, buildTyping } from "./view";
  import { device } from "../../input/device.svelte";
  import Shoulder from "../../input/Shoulder.svelte";

  let { pages, language, open, beneath, clock, panel, note, hue }: {
    pages: TwitchPages;
    language: string;
    open: boolean;
    beneath: boolean;
    clock: string;
    /** Shown instead of everything: signing in, starting. */
    panel?: Panel;
    note: string;
    hue: number;
  } = $props();

  const t = $derived(messagesFor(language));
  const text = $derived(twitchTextsFor(language));
  const view = $derived(buildPages(pages, hue, note, t, text));
  const typing = $derived(buildTyping(pages, hue, t, text));
</script>

<!-- The note is drawn here: the tabs take its place in the header. -->
<Screen view={{ title: panel ? "Twitch" : view.title, hue, note: panel ? note : "", panel }} {open} {clock} {beneath}>
  {#if view.tabs}
    <nav class={["fits", { pad: device.pad }]}>
      <Shoulder name="LB" tight />
      {#each view.tabs.items as { id, label }, i (id)}
        {const selected = $derived(id === view.tabs.selected)}
        <span
          class={{ selected, focused: selected && view.tabs.focused }}
          aria-current={selected}
          data-row="-1"
          data-i={i}>{label}</span>
      {/each}
      <Shoulder name="RB" tight />
    </nav>
  {/if}
  {#if view.note}
    <p class="note" role="status"><AlertIcon />{view.note}</p>
  {:else if view.adding}
    <div class="note adding" role="status">
      <strong>{view.adding.title}</strong>
      {#each view.adding.hints as hint (hint.button)}<ActionHint action={hint} />{/each}
    </div>
  {/if}
  <div class={["body", { noted: view.note || view.adding }]}>
    {#key view.key}
      <div class="page" style:--from={pages.returning ? -1 : 1}>
        {#if view.message}
          <div class="message">
            <h2>{view.message.title}</h2>
            {#if view.message.text}<p>{view.message.text}</p>{/if}
            {#if view.message.busy}<div class="progress"><span></span></div>{/if}
            {#if view.message.action}<ActionHint action={view.message.action} />{/if}
          </div>
        {:else if view.channel}
          <Channel channel={view.channel} />
        {:else if view.grid}
          <Grid grid={view.grid} />
        {:else if view.rows}
          {#each view.rows as row, i (row.id)}<Row {row} top={(view.note || view.adding ? 10 : 22) + i * 452} />{/each}
        {/if}
      </div>
    {/key}
  </div>
</Screen>
<Keyboard view={typing} open={open && !panel && Boolean(pages.entry)} {clock} />

<style>
  nav {
    position: absolute;
    left: calc(350 * var(--u));
    top: calc(54 * var(--u));
    display: flex;
    gap: calc(8 * var(--u));
  }

  /* The title of some themes is wide: room for LB. */
  .pad {
    transform: translateX(calc(14 * var(--u)));
  }

  nav span {
    position: relative;
    padding: 0 calc(28 * var(--u));
    border-radius: var(--round-row);
    color: var(--ink-soft);
    font-size: calc(36 * var(--u));
    font-weight: 600;
    line-height: calc(72 * var(--u));
    white-space: nowrap;
  }

  nav .selected {
    color: var(--ink);
  }

  /* Which list this is, while the focus is in it. */
  nav .selected:not(.focused)::after {
    position: absolute;
    inset: auto calc(28 * var(--u)) calc(4 * var(--u));
    height: calc(5 * var(--u));
    border-radius: calc(3 * var(--u));
    background: var(--ink);
    content: "";
  }

  nav .focused {
    background: var(--key);
    color: var(--key-ink);
  }

  .note {
    position: absolute;
    left: calc(96 * var(--u));
    top: calc(136 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(14 * var(--u));
    margin: 0;
    color: var(--alert);
    font-size: calc(28 * var(--u));
    font-weight: 500;
    line-height: 1.2;
  }

  .adding {
    top: calc(130 * var(--u));
    gap: calc(28 * var(--u));
    color: var(--ink);
  }

  /* Between the tabs and the frame of the first picture. */
  .adding > :global(:not(strong)) {
    zoom: 0.75;
  }

  /* What moves up leaves under the header. */
  .body {
    position: absolute;
    inset: calc(134 * var(--u)) 0 0;
    overflow: hidden;
  }

  .noted {
    top: calc(176 * var(--u));
  }

  .page {
    position: absolute;
    inset: 0;
    animation: enter var(--move);
  }

  @keyframes enter {
    from {
      opacity: 0;
      transform: translateX(calc(var(--from) * 120 * var(--u)));
    }
  }

  .message {
    position: absolute;
    inset: 0 calc(96 * var(--u)) calc(80 * var(--u));
    display: grid;
    align-content: center;
    justify-items: start;
    gap: calc(32 * var(--u));
  }

  .message h2,
  .message p {
    margin: 0;
  }

  .message h2 {
    max-width: calc(1400 * var(--u));
    font-family: var(--display);
    font-size: calc(72 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.05;
    text-wrap: balance;
  }

  .message p {
    max-width: 44ch;
    font-size: calc(38 * var(--u));
    line-height: 1.35;
    text-wrap: pretty;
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

  :global([data-motion="reduced"]) .progress {
    display: none;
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
