<script lang="ts">
  import { SvelteSet } from "svelte/reactivity";
  import ActionHint from "../../ActionHint.svelte";
  import AlertIcon from "../../AlertIcon.svelte";
  import Screen from "../../screens/Screen.svelte";
  import Bar from "./Bar.svelte";
  import MarkLine from "./MarkLine.svelte";
  import { posterColumns, posterPitch, type BrowseView, type CellView } from "./seerr";
  import Phrase from "../../input/Phrase.svelte";
  import Shoulder from "../../input/Shoulder.svelte";

  let { view, open, clock }: { view: BrowseView; open: boolean; clock: string } = $props();

  /** Posters that do not load: the name is written instead. */
  const broken = new SvelteSet<string>();

  // In 1080p pixels. The lines go under the focus once it is on the third one.
  const pitch = $derived(view.kind === "lines" ? 184 : posterPitch());
  const top = $derived(view.kind === "lines" ? Math.max(0, view.row - 2) : view.row);
</script>

{#snippet poster(cell: CellView)}
  <div class="poster">
    {#if cell.poster && !broken.has(cell.poster)}
      <img src={cell.poster} alt="" decoding="async" referrerpolicy="no-referrer" onerror={() => broken.add(cell.poster)} />
    {:else if view.kind === "posters"}
      <strong>{cell.title}</strong>
    {/if}
    {#if cell.mark && view.kind === "posters"}<div class="mark" data-over><MarkLine mark={cell.mark} /></div>{/if}
  </div>
{/snippet}

<Screen {view} {open} {clock}>
  <nav>
    <Shoulder name="LB" />
    {#each view.chips as chip, i (chip.id)}
      <span class={{ current: chip.current, focused: chip.focused }} aria-current={chip.focused} data-i={i} data-row="1">{chip.label}</span>
    {/each}
    <Shoulder name="RB" />
  </nav>

  {#if view.message}
    <section>
      <h2>{view.message.title}</h2>
      {#if view.message.text}<p><Phrase text={view.message.text} /></p>{/if}
      {#if view.message.busy}<div class="progress"><span></span></div>{/if}
      {#if view.message.action}<ActionHint action={view.message.action} />{/if}
    </section>
  {:else}
    <div class="window">
      <div class="list" style:--top={top * pitch} style:--columns={posterColumns()}>
        {#each view.rows as row (row.at)}
          <ul class={view.kind} style:--at={row.at * pitch}>
            {#each row.cells as cell (cell.key)}
              <li class={{ focused: cell.focused }} aria-current={cell.focused} data-i={cell.index} data-row="0">
                {@render poster(cell)}
                {#if view.kind === "posters"}
                  <h3>{cell.title}</h3>
                  <p>{cell.year}</p>
                {:else}
                  <div class="words">
                    <h3>{cell.title}</h3>
                    <p>{[cell.year, cell.details].filter(Boolean).join(" · ")}</p>
                  </div>
                  <div class="state">
                    {#if cell.mark}<MarkLine mark={cell.mark} />{/if}
                    {#if cell.progress}<Bar {...cell.progress} />{/if}
                  </div>
                {/if}
              </li>
            {/each}
          </ul>
        {/each}
        {#if view.end}
          <p class={["end", { alert: view.end.alert }]} style:--at={view.end.at * pitch} role="status">{#if view.end.alert}<AlertIcon />{/if}<Phrase text={view.end.text} /></p>
        {/if}
      </div>
    </div>
  {/if}
</Screen>

<style>
  nav {
    position: absolute;
    inset: calc(150 * var(--u)) calc(96 * var(--u)) auto;
    display: flex;
    gap: calc(14 * var(--u));
  }

  nav span {
    max-width: calc(520 * var(--u));
    padding: 0 calc(28 * var(--u));
    border-radius: var(--round-pill);
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    font-weight: 600;
    line-height: calc(64 * var(--u));
    overflow: hidden;
    text-overflow: ellipsis;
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

  section {
    position: absolute;
    inset: calc(236 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u));
    display: grid;
    align-content: center;
    justify-items: start;
    gap: calc(28 * var(--u));
  }

  h2,
  h3,
  p {
    margin: 0;
  }

  h2 {
    max-width: 24ch;
    font-family: var(--display);
    font-size: calc(68 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.08;
    text-wrap: balance;
    overflow-wrap: anywhere;
  }

  section p {
    max-width: 44ch;
    font-size: calc(38 * var(--u));
    line-height: 1.35;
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

  .window {
    position: absolute;
    inset: calc(228 * var(--u)) 0 0;
    overflow: hidden;
  }

  .list {
    transform: translateY(calc(var(--top) * -1 * var(--u)));
    transition: transform var(--move);
  }

  /* With room above for the focus, which grows. */
  ul,
  .end {
    position: absolute;
    top: calc((36 + var(--at)) * var(--u));
    left: calc(96 * var(--u));
    right: calc(96 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .end {
    display: flex;
    align-items: center;
    gap: calc(14 * var(--u));
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
  }

  .end.alert {
    color: var(--alert);
  }

  /* Nothing of the line above shows. */
  .lines {
    top: calc((16 + var(--at)) * var(--u));
  }

  .posters {
    display: grid;
    grid-template-columns: repeat(var(--columns), 1fr);
    gap: calc(36 * var(--u));
  }

  li {
    min-width: 0;
    color: var(--ink-soft);
  }

  .focused {
    color: var(--ink);
  }

  .poster {
    position: relative;
    display: grid;
    place-items: center;
    aspect-ratio: 2 / 3;
    border-radius: var(--round-tile);
    background: oklch(var(--lit-l) calc(var(--lit-c) * 0.6) var(--hue));
    outline: var(--ring-width) solid transparent;
    outline-offset: var(--ring-gap);
    box-shadow: 0 0 0 calc(2 * var(--u)) var(--line);
  }

  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    border-radius: inherit;
    object-fit: cover;
  }

  .poster strong {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 6;
    line-clamp: 6;
    padding: 0 calc(20 * var(--u));
    color: var(--ink);
    font-size: calc(32 * var(--u));
    line-height: 1.2;
    text-align: center;
    overflow: hidden;
    overflow-wrap: anywhere;
  }

  .posters li {
    transition: transform var(--move);
  }

  .posters li:not(.focused) img {
    opacity: var(--rest-opacity);
  }

  .posters .focused .poster {
    outline-color: var(--ring);
    box-shadow: var(--focus-shadow);
    transform: scale(var(--tile-scale));
  }

  .posters .focused > :not(.poster) {
    transform: translateY(calc(12 * var(--u)));
  }

  /* Dark in every theme: it is over a picture. */
  .mark {
    position: absolute;
    inset: auto calc(10 * var(--u)) calc(10 * var(--u)) auto;
    padding: calc(6 * var(--u)) calc(14 * var(--u));
    border-radius: var(--round-tile);
    background: color-mix(in oklab, var(--ground) 88%, transparent);
    color: var(--ink);
    font-size: calc(28 * var(--u));
    line-height: 1.25;
  }

  .posters h3 {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    margin-top: calc(14 * var(--u));
    font-size: calc(28 * var(--u));
    font-weight: 700;
    line-height: 1.2;
    overflow: hidden;
    overflow-wrap: anywhere;
  }

  .posters p {
    font-size: calc(28 * var(--u));
    line-height: 1.25;
  }

  .lines li {
    display: flex;
    align-items: center;
    gap: calc(32 * var(--u));
    box-sizing: border-box;
    height: calc(168 * var(--u));
    padding: calc(12 * var(--u)) calc(36 * var(--u)) calc(12 * var(--u)) calc(16 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 6%, transparent);
    box-shadow: 0 0 0 calc(2 * var(--u)) var(--line);
  }

  .lines .focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: scale(var(--row-scale));
  }

  .lines .poster {
    flex: none;
    width: calc(96 * var(--u));
    border-radius: calc(10 * var(--u));
  }

  .words {
    flex: 1;
    min-width: 0;
  }

  .lines :is(h3, p) {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .lines h3 {
    font-size: calc(36 * var(--u));
    line-height: 1.3;
  }

  .lines li:not(.focused) h3 {
    color: var(--ink);
  }

  .lines p {
    font-size: calc(30 * var(--u));
    line-height: 1.35;
  }

  .state {
    flex: none;
    display: grid;
    gap: calc(12 * var(--u));
    width: calc(420 * var(--u));
    font-size: calc(30 * var(--u));
    font-weight: 600;
  }
</style>
