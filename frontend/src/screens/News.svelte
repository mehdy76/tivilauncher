<script lang="ts">
  import { SvelteSet } from "svelte/reactivity";
  import ActionHint from "../ActionHint.svelte";
  import AlertIcon from "../AlertIcon.svelte";
  import { columns, type NewsView, type Story } from "./news";
  import Screen from "./Screen.svelte";

  let { view, open, clock, labels }: { view: NewsView; open: boolean; clock: string; labels: { previous: string; next: string } } = $props();

  /** Pictures that do not load: their story is shown as one without. */
  const broken = new SvelteSet<string>();
  const pictured = (story: Story) => Boolean(story.image) && !broken.has(story.image);

  // No picture is asked for before the screen is first opened.
  let seen = $state(false);
  $effect(() => {
    if (open) seen = true;
  });

  const rowOf = (i: number) => (i < columns ? 0 : Math.floor(i / columns));
  const row = $derived(Math.max(0, rowOf(view.focused)));
  // Far rows are not drawn, nor their pictures loaded.
  const near = (i: number) => Math.abs(rowOf(i) - row) < 3;
  const top = $derived(view.stories.slice(0, columns));
  const rest = $derived(view.stories.slice(columns));
</script>

{#snippet image(story: Story)}
  <img src={story.image} alt="" referrerpolicy="no-referrer" onerror={() => broken.add(story.image)} />
{/snippet}

{#snippet meta(story: Story)}
  <p class="meta"><strong>{story.source}</strong>{#if story.age}<span>{story.age}</span>{/if}</p>
{/snippet}

{#snippet card(story: Story, i: number, kind: string)}
  <li class={[kind, { focused: i === view.focused, plain: !pictured(story) }]} style:--topic={story.hue} aria-current={i === view.focused} data-i={i} data-row="0">
    {#if pictured(story) && seen && near(i)}<div class="picture">{@render image(story)}</div>{/if}
    <div class="words" data-over={i === 0 || !pictured(story) ? "" : undefined}>
      <h2>{story.title}</h2>
      {#if !pictured(story) && story.summary}<p class="summary">{story.summary}</p>{/if}
      {@render meta(story)}
    </div>
  </li>
{/snippet}

{#snippet page(story: NonNullable<NewsView["reading"]>)}
    <article data-over style:--topic={story.hue} class={{ plain: !pictured(story) }}>
      <div class="text">
        {@render meta(story)}
        <h2>{story.title}</h2>
        <p class="summary">{story.summary}</p>
        {#if story.note}<p class="failed" role="alert"><AlertIcon />{story.note}</p>{/if}
        <ActionHint action={story.open} />
      </div>
      {#if pictured(story)}<div class="picture">{@render image(story)}</div>{/if}
      <footer>
        <span class={{ off: !story.previous }} data-key="ArrowLeft">‹ {labels.previous}</span>
        <span>{story.position}</span>
        <span class={{ off: !story.next }} data-key="ArrowRight">{labels.next} ›</span>
      </footer>
    </article>
{/snippet}

<Screen {view} {open} {clock}>
  <nav>
    {#each view.chips as chip, i (chip.id)}
      <span class={{ current: chip.current, focused: chip.focused, last: chip.id === "sources" }} aria-current={chip.focused} data-i={i} data-row="1">{chip.label}</span>
    {/each}
  </nav>

  <div class="window">
    <div class="list" style:--row={row}>
      <ul class="top">
        {#each top as story, i (story.id)}{@render card(story, i, i === 0 ? "lead" : "side")}{/each}
      </ul>
      <ul class="grid">
        {#each rest as story, i (story.id)}{@render card(story, i + columns, "small")}{/each}
      </ul>
    </div>
  </div>

  {#if view.reading}{@render page(view.reading)}{/if}
</Screen>

<style>
  nav {
    position: absolute;
    inset: calc(156 * var(--u)) calc(96 * var(--u)) auto;
    display: flex;
    gap: calc(14 * var(--u));
  }

  nav span {
    padding: 0 calc(28 * var(--u));
    border-radius: var(--round-pill);
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    font-weight: 600;
    line-height: calc(64 * var(--u));
    white-space: nowrap;
  }

  nav .current {
    background: color-mix(in oklab, var(--ink) 14%, transparent);
    color: var(--ink);
  }

  nav .focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  nav .last {
    margin-left: auto;
    box-shadow: inset 0 0 0 calc(3 * var(--u)) color-mix(in oklab, var(--ink) 24%, transparent);
  }

  /* Room around the cards for the focus, which grows. */
  .window {
    position: absolute;
    inset: calc(236 * var(--u)) 0 0;
    overflow: hidden;
  }

  /* The top is 500 high, a row 390, and both are 24 apart. */
  .list {
    padding: calc(24 * var(--u)) calc(96 * var(--u));
    transform: translateY(calc((min(var(--row), 1) * -524 - max(var(--row) - 1, 0) * 414) * var(--u)));
    transition: transform var(--move);
  }

  ul {
    display: grid;
    gap: calc(24 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .top {
    grid-template-columns: calc(1100 * var(--u)) 1fr;
    grid-template-rows: repeat(2, calc(238 * var(--u)));
    margin-bottom: calc(24 * var(--u));
  }

  .grid {
    grid-template-columns: repeat(3, 1fr);
    grid-auto-rows: calc(390 * var(--u));
  }

  li {
    position: relative;
    display: flex;
    flex-direction: column;
    min-height: 0;
    border-radius: calc(24 * var(--u));
    background: color-mix(in oklab, var(--ink) 7%, transparent);
    overflow: hidden;
    transition: transform var(--move);
  }

  li.plain {
    background: linear-gradient(160deg, oklch(0.34 0.08 var(--topic)), oklch(0.2 0.04 var(--topic)));
  }

  li.focused {
    z-index: 1;
    box-shadow:
      0 0 0 calc(6 * var(--u)) var(--ring),
      var(--focus-shadow);
    transform: scale(var(--tile-scale));
  }

  /* A dark frame needs room around a dark card. */
  :global([data-theme="daylight"]) li.focused {
    box-shadow:
      0 0 0 calc(5 * var(--u)) var(--ground),
      0 0 0 calc(12 * var(--u)) var(--ring),
      var(--focus-shadow);
  }

  /* Glass has no frame: it comes closer, and lights up. */
  :global([data-theme="glass"]) li.focused {
    background-color: color-mix(in oklab, var(--ink) 20%, transparent);
    transform: scale(1.04);
  }

  .picture {
    position: relative;
    flex: 1;
    min-height: 0;
    overflow: hidden;
  }

  img {
    position: absolute;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .words {
    display: grid;
    gap: calc(10 * var(--u));
    padding: calc(18 * var(--u)) calc(26 * var(--u)) calc(20 * var(--u));
  }

  li.plain .words {
    flex: 1;
    grid-template-rows: auto 1fr auto;
    min-height: 0;
  }

  h2,
  p {
    margin: 0;
  }

  h2,
  .summary {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    overflow: hidden;
    text-wrap: pretty;
  }

  h2 {
    font-size: calc(32 * var(--u));
    font-weight: 650;
    line-height: 1.22;
    -webkit-line-clamp: 3;
    line-clamp: 3;
  }

  .summary {
    align-self: start;
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    line-height: 1.35;
    -webkit-line-clamp: 3;
    line-clamp: 3;
  }

  .meta {
    display: flex;
    align-items: baseline;
    gap: calc(18 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    white-space: nowrap;
  }

  .meta strong {
    overflow: hidden;
    text-overflow: ellipsis;
    color: oklch(0.86 0.09 var(--topic));
    font-weight: 700;
  }

  /* On a light card, the name of the source is dark. */
  :global([data-theme="daylight"]) .words:not([data-over]) strong {
    color: oklch(0.45 0.11 var(--topic));
  }

  /* The large one: its picture fills it, and the words are over it. */
  .lead {
    grid-row: span 2;
    justify-content: flex-end;
  }

  .lead .picture {
    position: absolute;
    inset: 0;
  }

  .lead .words {
    position: relative;
    gap: calc(16 * var(--u));
    padding: calc(150 * var(--u)) calc(40 * var(--u)) calc(32 * var(--u));
    background: linear-gradient(transparent, oklch(0.08 0.01 270 / 0.86) 45%, oklch(0.08 0.01 270 / 0.95));
  }

  .lead h2 {
    font-size: calc(54 * var(--u));
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.12;
  }

  .lead .meta {
    font-size: calc(32 * var(--u));
  }

  .lead.plain .words {
    padding-top: calc(40 * var(--u));
    background: none;
  }

  .lead.plain h2 {
    font-size: calc(68 * var(--u));
    -webkit-line-clamp: 4;
    line-clamp: 4;
  }

  .lead.plain .summary {
    font-size: calc(34 * var(--u));
  }

  /* The two next to it: the picture on the side. */
  .side {
    flex-direction: row;
  }

  .side .picture {
    flex: none;
    width: calc(220 * var(--u));
  }

  .side .words {
    flex: 1;
    grid-template-rows: 1fr auto;
    min-width: 0;
    padding-inline: calc(22 * var(--u));
  }

  .side h2 {
    align-self: center;
    font-size: calc(30 * var(--u));
    -webkit-line-clamp: 4;
    line-clamp: 4;
  }

  /* Without a picture, there is room for the start of the summary. */
  .side .summary {
    display: -webkit-box;
    font-size: calc(28 * var(--u));
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  .side.plain .words {
    grid-template-rows: auto 1fr auto;
  }

  .side.plain h2 {
    align-self: start;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  .small.plain h2 {
    font-size: calc(36 * var(--u));
    -webkit-line-clamp: 4;
    line-clamp: 4;
  }

  /* Reading, over the whole screen. */
  article {
    position: absolute;
    inset: 0;
    z-index: 2;
    background: linear-gradient(160deg, oklch(0.23 0.05 var(--topic)), oklch(0.11 0.02 var(--topic)) 70%);
  }

  article .text {
    position: absolute;
    inset: calc(96 * var(--u)) auto calc(150 * var(--u)) calc(96 * var(--u));
    display: flex;
    flex-direction: column;
    justify-content: center;
    align-items: flex-start;
    gap: calc(34 * var(--u));
    width: calc(860 * var(--u));
  }

  article.plain .text {
    left: calc(260 * var(--u));
    width: calc(1400 * var(--u));
  }

  article .meta {
    font-size: calc(34 * var(--u));
  }

  article h2 {
    flex: none;
    font-size: calc(58 * var(--u));
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.14;
    -webkit-line-clamp: 5;
    line-clamp: 5;
  }

  article.plain h2 {
    font-size: calc(76 * var(--u));
  }

  article .summary {
    align-self: stretch;
    color: var(--ink);
    font-size: calc(36 * var(--u));
    line-height: 1.45;
    -webkit-line-clamp: 7;
    line-clamp: 7;
  }

  article .picture {
    position: absolute;
    inset: calc(230 * var(--u)) calc(96 * var(--u)) calc(284 * var(--u)) calc(1040 * var(--u));
    border-radius: calc(32 * var(--u));
  }

  .failed {
    display: flex;
    align-items: center;
    gap: calc(14 * var(--u));
    color: var(--alert);
    font-size: calc(30 * var(--u));
  }

  footer {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(54 * var(--u));
    display: flex;
    justify-content: space-between;
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    font-weight: 600;
  }

  footer .off {
    visibility: hidden;
  }
</style>
