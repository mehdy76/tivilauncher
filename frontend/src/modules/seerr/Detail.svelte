<script lang="ts">
  import { SvelteSet } from "svelte/reactivity";
  import ActionHint from "../../ActionHint.svelte";
  import AlertIcon from "../../AlertIcon.svelte";
  import Screen from "../../screens/Screen.svelte";
  import Bar from "./Bar.svelte";
  import MarkLine from "./MarkLine.svelte";
  import type { DetailView } from "./seerr";
  import Phrase from "../../input/Phrase.svelte";

  let { view, open, clock }: { view: DetailView; open: boolean; clock: string } = $props();

  const broken = new SvelteSet<string>();
  const shown = (image: string) => (image && !broken.has(image) ? image : "");
  const backdrop = $derived(shown(view.backdrop));
  // While it loads, the poster would only show to leave.
  const poster = $derived(backdrop || view.busy ? "" : shown(view.poster));
</script>

<Screen {view} {open} {clock} full>
  {#if backdrop}<img class="backdrop" src={backdrop} alt="" referrerpolicy="no-referrer" onerror={() => broken.add(backdrop)} />{/if}
  {#if poster}<img class="poster" src={poster} alt="" referrerpolicy="no-referrer" onerror={() => broken.add(poster)} />{/if}

  <article>
    <h2>{view.name}</h2>
    {#if view.facts}<p class="facts">{view.facts}</p>{/if}
    {#each view.more as line (line)}<p class="facts more">{line}</p>{/each}
    {#if view.mark || view.request}
      <div class="state">
        {#if view.mark}<MarkLine mark={view.mark} />{/if}
        {#if view.progress}<div class="bar"><Bar {...view.progress} /></div>{/if}
        {#if view.request}<span class="request">{view.request}</span>{/if}
      </div>
    {/if}
    {#if view.overview}<p class={["overview", { short: view.actions.length > 3 || view.more.length > 0 }]}>{view.overview}</p>{/if}
    {#if view.actions.length}
      <ul class={{ beside: poster }}>
        {#each view.actions as action, i (action.id)}
          <li class={{ focused: action.focused }} aria-current={action.focused} data-i={i} data-row="0">{action.label}</li>
        {/each}
      </ul>
    {/if}
    <p class={["said", { alert: view.said.alert }]} role="status">{#if view.said.alert}<AlertIcon />{/if}<Phrase text={view.said.text} /></p>
    {#if view.back}<ActionHint action={view.back} />{/if}
  </article>
</Screen>

<style>
  .backdrop {
    position: absolute;
    top: 0;
    right: 0;
    z-index: -1;
    width: 72%;
    height: 80%;
    object-fit: cover;
    opacity: 0.75;
    mask-image: linear-gradient(90deg, transparent 12%, black 75%), linear-gradient(black 45%, transparent);
    mask-composite: intersect;
  }

  .poster {
    position: absolute;
    top: calc(170 * var(--u));
    right: calc(96 * var(--u));
    width: calc(420 * var(--u));
    aspect-ratio: 2 / 3;
    border-radius: var(--round-tile);
    box-shadow: 0 0 0 calc(2 * var(--u)) var(--line);
    object-fit: cover;
  }

  article {
    position: absolute;
    inset: calc(130 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u));
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    justify-content: center;
    gap: calc(28 * var(--u));
  }

  article > :not(ul) {
    max-width: calc(1080 * var(--u));
  }

  h2,
  p,
  ul {
    margin: 0;
    padding: 0;
  }

  h2,
  .overview {
    flex: none;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    overflow: hidden;
    text-wrap: pretty;
    overflow-wrap: anywhere;
  }

  h2 {
    padding-bottom: 0.06em;
    font-family: var(--display);
    font-size: calc(76 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.1;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  .facts {
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    line-height: 1.35;
  }

  .more {
    margin-top: calc(-18 * var(--u));
    font-size: calc(30 * var(--u));
  }

  .state {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: calc(12 * var(--u)) calc(32 * var(--u));
    font-size: calc(34 * var(--u));
  }

  .bar {
    width: calc(340 * var(--u));
  }

  .request {
    color: var(--ink-soft);
  }

  .request::first-letter {
    text-transform: uppercase;
  }

  .overview {
    font-size: calc(34 * var(--u));
    line-height: 1.42;
    -webkit-line-clamp: 5;
    line-clamp: 5;
  }

  /* The buttons may need a second line. */
  .short {
    -webkit-line-clamp: 3;
    line-clamp: 3;
  }

  ul {
    display: flex;
    flex-wrap: wrap;
    gap: calc(24 * var(--u)) calc(32 * var(--u));
    margin-top: calc(12 * var(--u));
    list-style: none;
  }

  .beside {
    max-width: calc(1260 * var(--u));
  }

  li {
    padding: 0 calc(44 * var(--u));
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ground) 82%, var(--ink));
    box-shadow: 0 0 0 calc(2 * var(--u)) var(--line);
    font-size: calc(36 * var(--u));
    font-weight: 650;
    line-height: calc(84 * var(--u));
    max-width: calc(700 * var(--u));
    box-sizing: border-box;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    transition: transform var(--move);
  }

  li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: scale(var(--tile-scale));
  }

  /* Its room is kept, for nothing to move when it speaks. */
  .said {
    display: flex;
    align-items: center;
    gap: calc(16 * var(--u));
    min-height: calc(44 * var(--u));
    font-size: calc(34 * var(--u));
    line-height: 1.3;
  }

  .alert {
    color: var(--alert);
  }
</style>
