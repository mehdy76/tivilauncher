<script lang="ts">
  import type { FeedsView } from "./feeds";
  import Screen from "./Screen.svelte";

  let { view, open, clock }: { view: FeedsView; open: boolean; clock: string } = $props();

  // Six sources fit; the focused one stays in sight.
  const fit = 6;
  const focused = $derived(view.feeds.findIndex((feed) => feed.focused || feed.removing));
  const row = $derived(Math.max(0, Math.min(focused - fit + 2, view.feeds.length - fit)));
</script>

<Screen {view} {open} {clock}>
  <nav data-hover>
    <ul>
      {#each view.topics as topic, i (topic.id)}
        <li class={{ current: topic.current, focused: topic.focused }} style:--topic={topic.hue} aria-current={topic.focused} data-i={i} data-row="0">
          <span>{topic.label}</span><small>{topic.count}</small>
        </li>
      {/each}
      <li class={["add", { focused: view.add.focused }]} aria-current={view.add.focused} data-i={view.topics.length} data-row="0">+ {view.add.label}</li>
    </ul>
  </nav>

  <section>
    {#if view.empty}
      <p class="empty">{view.empty}</p>
    {:else}
      <div class="window">
        <ul style:--row={row}>
          {#each view.feeds as feed, i (feed.id)}
            <li>
              <div class={["source", { focused: feed.focused, off: !feed.on }]} aria-current={feed.focused} data-i={i} data-row="1">
                <span>{feed.name}{#if feed.note}<small>{feed.note}</small>{/if}</span>
                <small class="state">{feed.state}</small>
                <i class={{ on: feed.on }}></i>
              </div>
              {#if feed.remove}
                <div class={["remove", { focused: feed.removing }]} aria-current={feed.removing} data-i={i} data-row="2">{feed.remove}</div>
              {/if}
            </li>
          {/each}
        </ul>
      </div>
    {/if}
    <p class="total">{view.total}</p>
  </section>
</Screen>

<style>
  ul {
    display: grid;
    gap: calc(10 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  nav {
    position: absolute;
    inset: calc(170 * var(--u)) auto auto calc(96 * var(--u));
    width: calc(520 * var(--u));
  }

  nav li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    height: calc(80 * var(--u));
    padding: 0 calc(32 * var(--u));
    border-radius: calc(20 * var(--u));
    color: var(--ink-soft);
    font-size: calc(36 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  nav small {
    font-size: calc(28 * var(--u));
    font-weight: 500;
  }

  nav .current {
    background: color-mix(in oklab, var(--ink) 10%, transparent);
    color: var(--ink);
  }

  nav .add {
    justify-content: center;
    margin-top: calc(20 * var(--u));
    box-shadow: inset 0 0 0 calc(3 * var(--u)) color-mix(in oklab, var(--ink) 24%, transparent);
    color: var(--ink);
  }

  .focused,
  nav li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  section {
    position: absolute;
    inset: calc(170 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u)) calc(680 * var(--u));
  }

  /* With room around for the focus. */
  .window {
    position: absolute;
    inset: calc(-12 * var(--u)) calc(-24 * var(--u)) calc(70 * var(--u));
    overflow: hidden;
  }

  .window ul {
    padding: calc(12 * var(--u)) calc(24 * var(--u));
    transform: translateY(calc(var(--row) * -124 * var(--u)));
    transition: transform var(--move);
  }

  .window li {
    display: flex;
    gap: calc(20 * var(--u));
    height: calc(114 * var(--u));
  }

  .source,
  .remove {
    display: flex;
    align-items: center;
    border-radius: calc(20 * var(--u));
    background: color-mix(in oklab, var(--ink) 7%, transparent);
    font-size: calc(40 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .source {
    flex: 1;
    gap: calc(28 * var(--u));
    min-width: 0;
    padding: 0 calc(36 * var(--u));
  }

  .remove {
    padding: 0 calc(36 * var(--u));
    font-size: calc(32 * var(--u));
  }

  .source.focused,
  .remove.focused {
    background: var(--key);
    color: var(--key-ink);
    transform: scale(var(--row-scale));
  }

  .source span {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .source span small {
    margin-left: calc(20 * var(--u));
  }

  small {
    font-size: calc(28 * var(--u));
    font-weight: 500;
    opacity: 0.75;
  }

  .off span {
    opacity: 0.6;
  }

  /* A switch: where the knob is tells, not only its colour. */
  i {
    position: relative;
    flex: none;
    width: calc(96 * var(--u));
    height: calc(52 * var(--u));
    border-radius: var(--round-pill);
    box-shadow: inset 0 0 0 calc(4 * var(--u)) currentColor;
  }

  i::after {
    position: absolute;
    top: calc(12 * var(--u));
    left: calc(12 * var(--u));
    width: calc(28 * var(--u));
    height: calc(28 * var(--u));
    border-radius: 50%;
    background: currentColor;
    content: "";
    transition: transform var(--move);
  }

  i.on {
    background: currentColor;
  }

  i.on::after {
    background: var(--ground);
    transform: translateX(calc(44 * var(--u)));
  }

  .focused i.on::after {
    background: var(--key);
  }

  .empty {
    max-width: 36ch;
    margin: 0;
    font-size: calc(40 * var(--u));
    line-height: 1.4;
  }

  .total {
    position: absolute;
    bottom: 0;
    margin: 0;
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
  }
</style>
