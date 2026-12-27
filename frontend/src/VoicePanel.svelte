<script lang="ts">
  import ActionHint from "./ActionHint.svelte";
  import Tile from "./Tile.svelte";
  import type { VoiceView } from "./view";
  import Phrase from "./input/Phrase.svelte";

  let { view }: { view: VoiceView | undefined } = $props();
</script>

{#if view}
  <aside role="status">
    <div class="line">
      {#if !view.quiet}
        <div class={["mic", { busy: view.busy }]} style:--level={view.level}>
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <rect x="9" y="2.500" width="6" height="12" rx="3" />
            <path d="M5.500 11.500a6.500 6.500 0 0 0 13 0M12 18v3.500" />
          </svg>
        </div>
      {/if}
      <div class="words">
        {#if view.asked}<p class="asked">{view.asked}</p>{/if}
        {#if view.answer}<p class="answer">{view.answer}</p>{:else}<h2><Phrase text={view.title} /></h2>{/if}
        {#if view.text}<p>{view.text}</p>{/if}
      </div>
      <div class="hints">
        {#each view.actions as action (action.button)}<ActionHint {action} />{/each}
      </div>
    </div>
    {#if view.tiles}
      <ul>
        {#each view.tiles as tile, i (tile.id)}
          <li aria-current={i === view.picked} data-i={i}><Tile {tile} focused={i === view.picked} /></li>
        {/each}
      </ul>
    {/if}
    {#if view.bar}
      {#key view.key}<div class="bar"><i style:--time="{view.bar}ms"></i></div>{/key}
    {/if}
  </aside>
{/if}

<style>
  /* Over every screen, but not over a dimmed one. */
  aside {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(54 * var(--u));
    z-index: 170;
    padding: calc(36 * var(--u)) calc(44 * var(--u));
    border-radius: var(--round-panel);
    background: var(--panel);
    backdrop-filter: var(--panel-filter);
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--panel-edge), 0 calc(20 * var(--u)) calc(80 * var(--u)) oklch(0 0 0 / 0.7);
    color: var(--ink);
    animation: rise 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(calc(60 * var(--u)));
    }
  }

  .line {
    display: flex;
    align-items: center;
    gap: calc(44 * var(--u));
  }

  .mic {
    flex: none;
    display: grid;
    place-items: center;
    width: calc(104 * var(--u));
    height: calc(104 * var(--u));
    border-radius: 50%;
    background: var(--key);
    color: var(--key-ink);
    box-shadow: 0 0 0 calc(var(--level) * 34 * var(--u)) color-mix(in oklab, var(--ink) 20%, transparent);
    transition: box-shadow 100ms linear;
  }

  .busy {
    opacity: 0.6;
  }

  svg {
    width: 56%;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
  }

  rect {
    fill: currentColor;
  }

  .words {
    flex: 1;
    min-width: 0;
  }

  h2,
  p {
    margin: 0;
  }

  h2 {
    font-size: calc(48 * var(--u));
    font-weight: 700;
    line-height: 1.2;
  }

  p {
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    line-height: 1.35;
  }

  .asked {
    margin-bottom: calc(6 * var(--u));
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .answer {
    color: var(--ink);
    font-size: calc(42 * var(--u));
    font-weight: 550;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }

  /* Under the words. */
  ul {
    --hue: 165;
    display: grid;
    grid-template-columns: repeat(3, calc(384 * var(--u)));
    gap: calc(64 * var(--u));
    margin: calc(38 * var(--u)) 0 0 calc(148 * var(--u));
    padding: 0;
    list-style: none;
  }

  li {
    min-width: 0;
  }

  .bar {
    position: absolute;
    inset: 0;
    border-radius: inherit;
    overflow: hidden;
    pointer-events: none;
  }

  .bar i {
    position: absolute;
    inset: auto 0 0;
    height: calc(10 * var(--u));
    background: var(--ink);
    transform-origin: left;
    animation: fill var(--time) linear forwards;
  }

  @keyframes fill {
    from {
      transform: scaleX(0);
    }
  }

  /* Full from the start, it would say nothing. */
  :global([data-motion="reduced"]) .bar {
    display: none;
  }

  .hints {
    flex: none;
    white-space: nowrap;
    display: grid;
    gap: calc(14 * var(--u));
  }
</style>
