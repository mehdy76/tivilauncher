<script lang="ts">
  import { fitWidth } from "../../scale.svelte";
  import ActionHint from "../../ActionHint.svelte";
  import AlertIcon from "../../AlertIcon.svelte";
  import AppIcon from "../../AppIcon.svelte";
  import Preview from "../../Preview.svelte";
  import StatusBar from "../../StatusBar.svelte";
  import StateIcon from "../../StateIcon.svelte";
  import type { HomeView } from "../../types";
  import { edges, inset, margin, nameSizes, padding, range } from "./geometry";

  let { view }: { view: HomeView } = $props();

  const count = $derived(view.cards.length);
  // The door of the source being opened slides over the whole screen.
  const opening = $derived(view.cards[view.focused]?.status === "starting");
  const names = $derived(nameSizes(view.cards.map((card) => nameWidth(card.name)), view.focused, fitWidth()));
  // To a pixel, or a line would show between two doors that let the video through.
  const lefts = $derived(edges(count, view.focused, opening).map((left) => Math.round(left * 1920) / 1920));

  /** What the next doors cover, for those that let the video show. */
  const covered = $derived(lefts.map((left, i) => 1 - ((lefts[i + 1] ?? 1) - left)));

  /** Those next to the others only show an edge. The rest is not drawn. */
  const near = $derived(range(count, view.focused));
  const inside = (i: number) => i >= near.start && i < near.end;

  // Never in another order in the page: a column that moves would jump.
  const placed = $derived(view.cards.map((card, i) => ({ card, i })).sort((a, b) => (a.card.id < b.card.id ? -1 : 1)));

  // Everything moves up together, or the names would not line up.
  const rich = $derived(view.cards.some((card) => card.preview));

  const canvas = document.createElement("canvas").getContext("2d")!;

  /** Full width of a name in 1080p pixels, never less than the real one. */
  function nameWidth(name: string): number {
    const theme = getComputedStyle(document.documentElement);
    canvas.font = `${theme.getPropertyValue("--display-weight")} 148px ${theme.getPropertyValue("--display")}`;
    const upper = theme.getPropertyValue("--display-case") === "uppercase";
    // Letters that are spaced out take more room; those that are closer are ignored.
    const space = Math.max(0, parseFloat(theme.getPropertyValue("--display-space")) || 0) * 148;
    return canvas.measureText(upper ? name.toUpperCase() : name).width + space * name.length;
  }
</script>

<main class={["fits", view.place || { rich }, { away: view.away, over: view.over, alerted: view.cards.some((card) => card.status === "error") }]}>
  {#each placed as { card, i } (card.id)}
    <section
      class={{ focused: i === view.focused, edge: !inside(i), gone: i < near.start - 1 || i > near.end }}
      aria-current={i === view.focused}
      data-i={i}
      data-pick={inside(i) ? undefined : ""}
      style:--hue={card.hue}
      style:z-index={i}
      style:--x={lefts[i]}
      style:--covered={covered[i]}
      style:--pad={padding(count, i)}
      style:--dx={i !== view.focused ? 0 : opening ? margin - padding(count, i) : inset(count, i)}
      style:--name-scale={names[i]?.scale}
      style:--name-room={names[i]?.room}
    >
      <div class="light"></div>
      <div class="content">
        <div class="mark"><AppIcon icon={card.icon} image={card.image} name={card.name} /></div>
        {#if card.open}<div class="state"><StateIcon sign={card.open.state} label={card.open.label} /></div>{/if}
        <h2>{card.name}</h2>
        <div class="details">
          {#if card.message}<p class={{ error: card.status === "error" }}>{card.message}</p>{/if}
          {#if card.status === "starting"}<div class="progress"><span></span></div>{/if}
          <div class="hints">
            <ActionHint action={card.action} />
            {#if card.more}<ActionHint action={card.more} />{/if}
          </div>
        </div>
      </div>
      {#if card.preview}<div class="preview"><Preview preview={card.preview} /></div>{/if}
      {#if card.badge}
        <p class={["badge", { error: card.status === "error" }]}>
          {#if card.status === "error"}<AlertIcon />{/if}
          {card.badge}
        </p>
      {/if}
    </section>
  {/each}
  <div class="ground"></div>
  {#if !opening}
    {#if near.start > 0}<p class="more"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m15 5-7 7 7 7" /></svg>{near.start}</p>{/if}
    {#if near.end < count}<p class="more right"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 5 7 7-7 7" /></svg>{count - near.end}</p>{/if}
  {/if}
  <StatusBar {view} />
</main>

<style>
  main {
    position: absolute;
    inset: 0;
    isolation: isolate;
    overflow: hidden;
    --move: 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  section {
    position: absolute;
    inset: 0;
    background: oklch(var(--rest-l) var(--rest-c) var(--hue));
    box-shadow: calc(-18 * var(--u)) 0 calc(50 * var(--u)) oklch(0 0 0 / 0.45);
    transform: translateX(calc(var(--x) * 100%));
    outline: calc(3 * var(--u)) solid var(--line);
    transition: transform var(--move);
  }

  /* Hidden once it has left, not before. */
  .gone {
    visibility: hidden;
    transition:
      transform var(--move),
      visibility 0s 240ms;
  }

  .edge > :is(.content, .badge) {
    opacity: 0;
  }

  /* How many more there are on that side, over the edge of the next one. */
  .more {
    position: absolute;
    left: 0;
    top: calc(494 * var(--u));
    z-index: 50;
    display: grid;
    justify-items: center;
    gap: calc(6 * var(--u));
    width: calc(48 * var(--u));
    margin: 0;
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    font-weight: 650;
    line-height: 1.2;
    pointer-events: none;
    transform: translateY(var(--lift, 0px));
  }

  .more.right {
    right: 0;
    left: auto;
  }

  .more svg {
    width: calc(36 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* The tabs and the clock run over several doors: no seam may cross their words. */
  .ground {
    position: absolute;
    inset: 0 0 auto;
    z-index: 50;
    height: calc(var(--band, 200) * var(--u));
    background: linear-gradient(var(--ground) 62%, transparent);
    opacity: 0.94;
    pointer-events: none;
  }

  .light {
    position: absolute;
    inset: 0;
    background: linear-gradient(
      165deg,
      oklch(var(--lit-l) var(--lit-c) var(--hue)),
      oklch(calc(var(--lit-l) * (0.3 + var(--deep) * 0.7)) var(--lit-c) var(--hue)) 85%
    );
    opacity: 0;
    transition: opacity var(--move);
  }

  .focused .light {
    opacity: 1;
  }

  /* The door that OK opens, told by more than its colour. */
  .focused .light::after {
    position: absolute;
    inset: auto 0 0;
    height: calc(16 * var(--u) * var(--highlight, 1));
    background: var(--ring);
    box-shadow: 0 0 calc(50 * var(--u) * var(--highlight, 1)) calc(8 * var(--u) * var(--highlight, 1)) var(--halo);
    content: "";
  }

  .away .focused .light {
    opacity: 0.3;
  }

  .away .focused .content {
    opacity: 0.6;
  }

  .away .focused .light::after {
    display: none;
  }

  .content {
    position: absolute;
    left: calc(var(--pad) * var(--u));
    top: calc(300 * var(--u));
    width: calc(1760 * var(--u));
  }

  .content,
  .badge {
    transform: translate(calc(var(--dx) * var(--u)), var(--lift, 0px));
    transition:
      transform var(--move),
      opacity var(--move);
  }

  .rich {
    --lift: calc(-120 * var(--u));
  }

  /* Away from the application in a corner, or low to let the video show. */
  .low {
    --lift: calc(205 * var(--u));
    --band: 330;
  }

  /* Its message may take three lines. */
  .low.alerted {
    --lift: calc(110 * var(--u));
  }

  .raised {
    --lift: calc(-145 * var(--u));
    --band: 170;
  }

  :is(.low, .raised) .preview {
    display: none;
  }

  /* Dark behind the clock and the names, clear elsewhere. The doors cannot
     cover each other: each one ends where the next begins. */
  .over section {
    --l: var(--rest-l);
    --c: var(--rest-c);
    background: none;
    box-shadow: none;
    clip-path: inset(0 calc(var(--covered) * 100%) 0 0);
    transition:
      transform var(--move),
      clip-path var(--move);
  }

  .over section::before,
  .over .light {
    --dense: oklch(calc(var(--l) * (0.3 + var(--deep) * 0.7)) var(--c) var(--hue) / 0.96);
    --thin: oklch(var(--l) var(--c) var(--hue) / 0.5);
    background: linear-gradient(oklch(calc(var(--l) * var(--deep)) var(--c) var(--hue) / 0.86) 9%, var(--thin) 24%, var(--thin) 38%, var(--dense) 60%);
  }

  .over section::before {
    position: absolute;
    inset: 0;
    content: "";
  }

  .over .light {
    --l: var(--lit-l);
    --c: var(--lit-c);
  }

  .raised.over section::before,
  .raised.over .light {
    background: linear-gradient(var(--dense) 58%, var(--thin) 80%);
  }

  .hints {
    display: flex;
    flex-wrap: wrap;
    max-width: calc(var(--name-room) * var(--name-scale) * var(--u));
    gap: calc(48 * var(--u));
  }

  .preview {
    position: absolute;
    left: calc(var(--pad) * var(--u));
    bottom: calc(54 * var(--u));
    width: calc(var(--name-room) * var(--name-scale) * var(--u));
    opacity: 0;
    transform: translateX(calc(var(--dx) * var(--u)));
    transition: opacity var(--move);
  }

  .focused .preview {
    opacity: 1;
  }

  .mark {
    width: calc(150 * var(--u));
    height: calc(150 * var(--u));
    color: var(--ink-soft);
    transform: scale(0.6);
    transform-origin: left bottom;
    transition: transform var(--move);
  }

  /* To the right of the icon. */
  .state {
    position: absolute;
    left: 0;
    top: calc(108 * var(--u));
    width: calc(42 * var(--u));
    height: calc(42 * var(--u));
    color: var(--ink-soft);
    transform: translateX(calc(106 * var(--u)));
    transition: transform var(--move);
  }

  .focused .state {
    color: var(--ink);
    transform: translateX(calc(174 * var(--u)));
  }

  h2 {
    margin: calc(34 * var(--u) - 0.2em) 0 0;
    color: var(--ink-soft);
    font-family: var(--display);
    font-size: calc(148 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    line-height: 1;
    max-width: calc(var(--name-room) * var(--u));
    padding: 0.2em 0; /* or the ellipsis would clip accents and descenders */
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-transform: var(--display-case);
    transform: scale(var(--name-scale));
    transform-origin: left 0.2em;
    transition: transform var(--move);
  }

  .focused .mark,
  .focused h2 {
    color: var(--ink);
  }

  .focused .mark {
    transform: none;
  }

  .details {
    display: grid;
    justify-items: start;
    gap: calc(34 * var(--u));
    margin-top: calc(18 * var(--u));
    opacity: 0;
    transition: opacity var(--move);
  }

  .focused .details {
    opacity: 1;
  }

  .details p {
    max-width: min(30ch, calc(var(--name-room) * var(--name-scale) * var(--u)));
    margin: 0;
    font-size: calc(40 * var(--u));
    font-weight: 500;
    line-height: 1.3;
    text-wrap: balance;
  }

  /* At rest there is only room for a short reminder, under the name. */
  .badge {
    position: absolute;
    left: calc(var(--pad) * var(--u));
    top: calc((494 + 177 * var(--name-scale)) * var(--u));
    display: flex;
    align-items: center;
    gap: calc(12 * var(--u));
    margin: 0;
    color: var(--ink-soft);
    white-space: nowrap;
    font-size: calc(30 * var(--u));
    line-height: 1.3;
  }

  .focused .badge {
    opacity: 0;
  }

  .error {
    color: var(--alert);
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

  /* A bar that does not move would look stuck; the text is enough. */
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
