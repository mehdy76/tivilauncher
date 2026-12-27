<script lang="ts">
  import ActionHint from "./ActionHint.svelte";
  import AppIcon from "./AppIcon.svelte";
  import { cardsShown, corners, type SwitcherView } from "./multitask";
  import StateIcon from "./StateIcon.svelte";
  import type { LivePicture } from "./types";

  let { view, open, preview }: { view: SwitcherView; open: boolean; preview: (pictures: LivePicture[]) => void } = $props();

  let sheet: HTMLElement;
  const listed = $derived(open && !view.moving);
  const onScreen = (i: number) => i >= view.first && i < view.first + cardsShown;
  /** Changes whenever a card moves, and only then. */
  const places = $derived(listed ? [view.first, ...view.cards.map(({ id }) => id)].join() : "");

  // Windows draws the live pictures above the page, and they do not follow it:
  // they go before anything moves, and come back once it is at rest.
  let shown = false;
  $effect.pre(() => {
    void places;
    if (shown) preview([]);
    shown = false;
  });
  $effect(() => {
    if (!places) return;
    let current = true;
    const moves = sheet.getAnimations({ subtree: true }).map(({ finished }) => finished);
    void Promise.allSettled(moves).then(() => {
      if (!current) return;
      shown = true;
      preview([...sheet.querySelectorAll<HTMLElement>("[data-picture]")].map((element) => {
        const { x, y, width, height } = element.getBoundingClientRect();
        return { id: element.dataset["picture"]!, x: x / innerWidth, y: y / innerHeight, width: width / innerWidth, height: height / innerHeight };
      }));
    });
    return () => (current = false);
  });
</script>

<div class={["scrim", { open: listed }]} data-key="Escape"></div>
<section bind:this={sheet} class={["sheet", { open: listed }]} aria-label={view.title} aria-hidden={!listed}>
  <h2>{view.title}</h2>
  <ul style:--first={view.first}>
    {#each view.cards as card, i (card.id)}
      <li
        class={{ focused: card.focused, near: card.focused && view.actions.some(({ focused }) => focused) }}
        aria-current={card.focused}
        data-i={i}
        data-hover={onScreen(i) ? "" : undefined}
        style:--hue={card.hue}
      >
        <div class={["plate", { home: !card.id }]}>
          <div class="picture" data-picture={card.id && onScreen(i) ? card.id : undefined}>
            <span>{#if card.id}<AppIcon icon={card.icon} image={card.image} name={card.name} />{:else}<StateIcon sign="home" />{/if}</span>
          </div>
        </div>
        <h3>{card.name}</h3>
        <p>{#if card.sign}<i><StateIcon sign={card.sign} /></i>{/if}{card.state}</p>
      </li>
    {/each}
  </ul>
  <div class="actions">
    <ActionHint action={view.ok} />
    {#if view.actions.length > 0}
      <div class="more">
        <kbd data-key="ArrowDown">{view.down}</kbd>
        {#each view.actions as { action, label, focused }, i (action)}
          <span class={{ focused }} aria-current={focused} data-row="1" data-i={i} data-hover>{label}</span>
        {/each}
      </div>
    {/if}
  </div>
</section>

{#if open && view.moving}
  <div class="spots">
    {#each corners as corner, i (corner)}
      <div class={[corner, { focused: corner === view.moving }]} aria-current={corner === view.moving} data-i={i}></div>
    {/each}
    <p>{#each view.hints as hint (hint.button)}<ActionHint action={hint} />{/each}</p>
  </div>
{/if}

<style>
  .scrim,
  .sheet,
  .spots {
    position: absolute;
    inset: 0;
    z-index: 140;
    --move: 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  .scrim {
    background: black;
    opacity: 0;
    pointer-events: none;
    transition: opacity var(--move);
  }

  .scrim.open {
    opacity: 0.45;
    pointer-events: auto;
  }

  .sheet {
    top: auto;
    padding: calc(40 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u));
    overflow: hidden;
    background: color-mix(in oklch, var(--ground) 94%, transparent);
    color: var(--ink);
    transform: translateY(104%);
    visibility: hidden;
    transition:
      transform var(--move),
      visibility 0s 240ms;
  }

  .sheet.open {
    transform: none;
    visibility: visible;
    transition: transform var(--move);
  }

  h2,
  h3,
  p,
  ul {
    margin: 0;
    padding: 0;
  }

  h2 {
    font-size: calc(44 * var(--u));
    font-weight: 700;
    line-height: 1.1;
  }

  ul {
    display: flex;
    gap: calc(40 * var(--u));
    margin-top: calc(32 * var(--u));
    list-style: none;
    transform: translateX(calc(var(--first) * -442 * var(--u)));
    transition: transform var(--move);
  }

  li {
    flex: none;
    width: calc(402 * var(--u));
    color: var(--ink-soft);
  }

  /* Nothing here grows with the focus: the live picture would not follow. The
     plate keeps the frame of the focus and its round corners out of it. */
  .plate {
    padding: calc(10 * var(--u));
    border-radius: var(--round-row);
    background: oklch(var(--rest-l) var(--rest-c) var(--hue));
    outline: calc(7 * var(--u)) solid transparent;
    outline-offset: calc(4 * var(--u));
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--line);
  }

  .home {
    background: color-mix(in oklab, var(--ink) 8%, transparent);
  }

  .picture {
    display: grid;
    place-items: center;
    aspect-ratio: 16 / 9;
  }

  .picture span {
    width: calc(104 * var(--u));
  }

  .focused {
    color: var(--ink);
  }

  .focused .plate {
    background: oklch(var(--lit-l) var(--lit-c) var(--hue));
    outline-color: var(--key);
  }

  .focused .home {
    background: color-mix(in oklab, var(--ink) 20%, transparent);
  }

  /* The focus is on its actions. */
  .near .plate {
    outline: calc(4 * var(--u)) solid var(--ink-soft);
  }

  h3 {
    margin-top: calc(22 * var(--u));
    overflow: hidden;
    font-size: calc(36 * var(--u));
    font-weight: 700;
    line-height: 1.2;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  li p {
    display: flex;
    align-items: center;
    gap: calc(12 * var(--u));
    height: calc(42 * var(--u));
    font-size: calc(30 * var(--u));
    white-space: nowrap;
  }

  i {
    width: calc(36 * var(--u));
    height: calc(36 * var(--u));
  }

  .actions,
  .more {
    display: flex;
    align-items: center;
    gap: calc(18 * var(--u));
    white-space: nowrap;
  }

  .actions {
    justify-content: space-between;
    height: calc(84 * var(--u));
    margin-top: calc(24 * var(--u));
  }

  .more {
    color: var(--ink-soft);
    font-size: calc(36 * var(--u));
    font-weight: 600;
  }

  kbd {
    padding: calc(9 * var(--u)) calc(22 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
    font: inherit;
    font-size: calc(30 * var(--u));
    font-weight: 750;
    line-height: 1.2;
  }

  .more span {
    padding: calc(12 * var(--u)) calc(28 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 12%, transparent);
    transition: transform var(--move);
  }

  .more .focused {
    background: var(--key);
    color: var(--key-ink);
    font-weight: 700;
    transform: scale(1.06);
  }

  .spots div {
    position: absolute;
    box-sizing: border-box;
    width: calc(100% / 3);
    height: calc(100% / 3);
    border: calc(5 * var(--u)) dashed oklch(1 0 0 / 0.7);
    background: oklch(0 0 0 / 0.35);
  }

  /* Around the application, that covers this place. */
  .spots .focused {
    border-color: transparent;
    outline: calc(8 * var(--u)) solid var(--ink);
    outline-offset: calc(4 * var(--u));
    background: none;
  }

  .top-left,
  .top-right {
    top: 5%;
  }

  .bottom-left,
  .bottom-right {
    bottom: 5%;
  }

  .top-left,
  .bottom-left {
    left: 5%;
  }

  .top-right,
  .bottom-right {
    right: 5%;
  }

  .spots p {
    position: absolute;
    top: 50%;
    left: 50%;
    display: flex;
    gap: calc(48 * var(--u));
    padding: calc(24 * var(--u)) calc(36 * var(--u));
    border-radius: var(--round-row);
    background: var(--ground);
    color: var(--ink);
    white-space: nowrap;
    transform: translate(-50%, -50%);
  }
</style>
