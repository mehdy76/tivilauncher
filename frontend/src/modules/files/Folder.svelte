<script lang="ts">
  import ActionHint from "../../ActionHint.svelte";
  import LineIcon from "../../LineIcon.svelte";
  import { pageHeight } from "../../scale.svelte";
  import Screen from "../../screens/Screen.svelte";
  import type { FolderView, OnePhoto } from "./files";
  import Grid from "./Grid.svelte";
  import { star } from "./icons";
  import Viewer from "./Viewer.svelte";

  type View = FolderView & { leaping: boolean; one: OnePhoto | undefined };
  let { view, open, clock }: { view: View | undefined; open: boolean; clock: string } = $props();

  /** Still drawn while the screen leaves. */
  let last = $state.raw<View>();
  $effect.pre(() => {
    if (view) last = view;
  });
  const shown = $derived(view ?? last);

  // In units of --u. Heights are known, and never measured.
  const step = $derived(shown?.tiles ? 242 : 94);
  const room = $derived(pageHeight() - 222 - 112);
  const visible = $derived(Math.max(1, Math.floor((room - 24) / step)));
  /** The focus stays in the middle, but at both ends. */
  const lines = $derived(shown ? Math.ceil(shown.count / shown.columns) : 0);
  const line = $derived(shown ? Math.floor(shown.focused / shown.columns) : 0);
  const first = $derived(Math.max(0, Math.min(line - Math.floor(visible / 2), lines - visible)));
</script>

{#if shown}
  <Screen view={shown} {open} {clock}>
    <p class="summary">{#each shown.summary as words, i (i)}<span>{words}</span>{/each}</p>
    <!-- Another folder is another list: its rows do not travel. -->
    {#key shown.id}
      <div class={["window", { above: first > 0, below: first + visible < lines, leaping: shown.leaping }]} style:--room={room}>
        {#if shown.tiles}
          <Grid view={shown} {first} {step} {open} />
        {:else}
          <ul style:--shift={first * step}>
            {#each shown.rows as { id, index, icon, stem, ending, size, date, folder, hidden, favourite } (id)}
              <li class={{ focused: index === shown.focused, folder, hidden }} style:--y={index * step} aria-current={index === shown.focused} data-i={index}>
                <span class="icon"><LineIcon path={icon} /></span>
                <h2><span>{stem}</span>{ending}</h2>
                {#if favourite}<svg class="star" viewBox="0 0 24 24" aria-hidden="true"><path d={star} /></svg>{/if}
                <span class="size">{size}</span>
                <span class="date">{date}</span>
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    {/key}
    <footer>
      {#if shown.hint}<ActionHint action={shown.hint} />{/if}
      <span class="arrow" data-key={shown.atEnd ? "ArrowRight" : undefined}><kbd><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 5 7 7-7 7" /></svg></kbd>{shown.options}</span>
      <span class="name">{shown.name}</span>
      <span class="position">{shown.position}</span>
    </footer>
    {#if shown.one}<Viewer one={shown.one} />{/if}
  </Screen>
{/if}

<style>
  .summary {
    position: absolute;
    inset: calc(160 * var(--u)) calc(96 * var(--u)) auto;
    display: flex;
    gap: calc(40 * var(--u));
    margin: 0;
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    font-weight: 500;
    line-height: 1.4;
    white-space: nowrap;
  }

  /* With room around for the light of the focus. */
  .window {
    position: absolute;
    inset: calc(206 * var(--u)) 0 auto;
    height: calc((var(--room) + 16) * var(--u));
    overflow: hidden;
    --top: 0px;
    --bottom: 0px;
    mask-image: linear-gradient(transparent, black var(--top), black calc(100% - var(--bottom)), transparent);
  }

  .above {
    --top: calc(24 * var(--u));
  }

  .below {
    --bottom: calc(40 * var(--u));
  }

  ul {
    position: absolute;
    inset: calc(22 * var(--u)) calc(96 * var(--u)) auto;
    margin: 0;
    padding: 0;
    list-style: none;
    transform: translateY(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  .leaping ul {
    transition: none;
  }

  li {
    --at: translateY(calc(var(--y) * var(--u)));
    position: absolute;
    inset: 0 0 auto;
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    box-sizing: border-box;
    height: calc(86 * var(--u));
    padding: 0 calc(32 * var(--u));
    border-radius: var(--round-row);
    font-size: calc(30 * var(--u));
    white-space: nowrap;
    transform: var(--at);
  }

  /* What can be gone into stands out from what cannot. */
  .folder {
    background: color-mix(in oklab, var(--ink) 8%, transparent);
    box-shadow: inset 0 0 0 calc(2 * var(--u)) var(--line);
  }

  .icon {
    flex: none;
    width: calc(46 * var(--u));
    height: calc(46 * var(--u));
  }

  li:not(.folder, .focused) .icon,
  .size,
  .date {
    color: var(--ink-soft);
  }

  .star {
    flex: none;
    width: calc(34 * var(--u));
    height: calc(34 * var(--u));
    fill: currentColor;
  }

  /* Its end always shows. */
  h2 {
    flex: 1;
    display: flex;
    min-width: 0;
    margin: 0;
    font-size: calc(36 * var(--u));
    font-weight: 550;
    line-height: 1.3;
    white-space: pre;
  }

  h2 span {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .folder h2 {
    font-weight: 650;
  }

  .size,
  .date {
    flex: none;
    text-align: right;
  }

  .size {
    width: calc(140 * var(--u));
  }

  .date {
    width: calc(230 * var(--u));
  }

  .hidden:not(.focused) :is(.icon, h2) {
    color: var(--ink-soft);
    font-style: italic;
  }

  li.focused {
    z-index: 1;
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: var(--at) scale(var(--row-scale));
  }

  .focused :is(.size, .date) {
    color: inherit;
  }

  .focused h2 {
    font-weight: 700;
  }

  footer {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(30 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(56 * var(--u));
    color: var(--ink-soft);
    white-space: nowrap;
  }

  .arrow {
    display: inline-flex;
    align-items: center;
    gap: calc(20 * var(--u));
    font-size: calc(38 * var(--u));
    font-weight: 600;
  }

  kbd {
    display: grid;
    padding: calc(10 * var(--u)) calc(20 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
  }

  kbd svg {
    width: calc(34 * var(--u));
    height: calc(34 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .name {
    flex: 1;
    overflow: hidden;
    font-size: calc(30 * var(--u));
    text-align: right;
    text-overflow: ellipsis;
  }

  .position {
    font-size: calc(30 * var(--u));
    font-variant-numeric: tabular-nums;
  }
</style>
