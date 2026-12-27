<script lang="ts">
  import ActionHint from "../../ActionHint.svelte";
  import LineIcon from "../../LineIcon.svelte";
  import { pageHeight, pageWidth } from "../../scale.svelte";
  import Screen from "../../screens/Screen.svelte";
  import type { StartView } from "./files";
  import { startColumns } from "./page.svelte";

  let { view, open, clock }: { view: StartView; open: boolean; clock: string } = $props();

  // In units of --u. Heights are known, and never measured.
  const [heading, gap, between] = [62, 24, 34];
  const heightOf = (tall: boolean) => (tall ? 196 : 128);
  const columns = $derived(startColumns());
  const wide = $derived((pageWidth() - 192 - (columns - 1) * gap) / columns);
  const room = $derived(pageHeight() - 150 - 110);

  const laid = $derived.by(() => {
    let [y, index] = [0, 0];
    const groups = view.groups.map(({ title, tall, cards }) => {
      const height = heightOf(tall);
      const top = y;
      y += heading;
      const placed = cards.map((card, i) => ({ card, i: index++, x: (i % columns) * (wide + gap), y: y + Math.floor(i / columns) * (height + gap) }));
      y += Math.ceil(cards.length / columns) * (height + gap) - gap + between;
      return { title, top, height, cards: placed };
    });
    return { groups, height: y - between };
  });
  /** The row of the focus shows whole, with the title of its group. */
  const shift = $derived.by(() => {
    for (const { top, height, cards } of laid.groups) {
      const at = cards.find(({ i }) => i === view.focused);
      if (!at) continue;
      const above = at.y === top + heading ? top : at.y;
      return Math.max(0, Math.min(above, Math.max(at.y + height + gap - room + 16, 0)));
    }
    return 0;
  });
</script>

<Screen {view} {open} {clock}>
  <div class={["window", { above: shift > 0, below: shift + room < laid.height }]} style:--room={room}>
    <div class="all" style:--shift={shift}>
      {#each laid.groups as { title, top, height, cards } (title)}
        <h2 style:--y={top}>{title}</h2>
        <ul>
          {#each cards as { card, i, x, y } (card.id)}
            <li
              class={{ focused: i === view.focused, problem: card.problem }}
              aria-current={i === view.focused}
              data-i={i}
              style:--x={x}
              style:--y={y}
              style:--wide={wide}
              style:--high={height}
            >
              <span class="icon"><LineIcon path={card.icon} /></span>
              <div>
                <strong><span>{card.name}</span>{card.letter}</strong>
                {#if card.note}<span class="note">{card.note}</span>{/if}
                {#if card.used !== undefined}<span class="bar"><i style:--used={card.used}></i></span>{/if}
              </div>
            </li>
          {/each}
        </ul>
      {/each}
    </div>
  </div>
  <footer>{#each view.hints as action (action.button)}<ActionHint {action} />{/each}</footer>
</Screen>

<style>
  .window {
    position: absolute;
    inset: calc(150 * var(--u)) 0 auto;
    height: calc(var(--room) * var(--u));
    overflow: hidden;
    --top: 0px;
    --bottom: 0px;
    mask-image: linear-gradient(transparent, black var(--top), black calc(100% - var(--bottom)), transparent);
  }

  .above {
    --top: calc(24 * var(--u));
  }

  .below {
    --bottom: calc(24 * var(--u));
  }

  .all {
    position: absolute;
    inset: calc(16 * var(--u)) calc(96 * var(--u)) auto;
    transform: translateY(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  h2 {
    position: absolute;
    top: calc(var(--y) * var(--u));
    margin: 0;
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    font-weight: 600;
    line-height: 1.3;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    position: absolute;
    top: calc(var(--y) * var(--u));
    left: calc(var(--x) * var(--u));
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    box-sizing: border-box;
    width: calc(var(--wide) * var(--u));
    height: calc(var(--high) * var(--u));
    padding: 0 calc(32 * var(--u));
    border-radius: var(--round-tile);
    background: color-mix(in oklab, var(--ink) 8%, transparent);
    box-shadow: inset 0 0 0 calc(2 * var(--u)) var(--line);
    transition: transform var(--move);
  }

  li.focused {
    z-index: 1;
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: scale(var(--row-scale));
  }

  .icon {
    flex: none;
    width: calc(64 * var(--u));
    height: calc(64 * var(--u));
  }

  li > div {
    flex: 1;
    min-width: 0;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: calc(6 * var(--u));
  }

  strong span,
  .note {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  strong {
    display: flex;
    white-space: pre;
    font-size: calc(36 * var(--u));
    font-weight: 650;
    line-height: 1.25;
  }

  .note {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    line-height: 1.3;
  }

  .problem .note {
    color: var(--alert);
  }

  .focused .note {
    color: inherit;
  }

  .bar {
    height: calc(10 * var(--u));
    margin-top: calc(8 * var(--u));
    border-radius: calc(5 * var(--u));
    background: color-mix(in oklab, currentColor 22%, transparent);
    overflow: hidden;
  }

  .bar i {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: currentColor;
    transform: translateX(calc((var(--used) - 1) * 100%));
  }

  footer {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(30 * var(--u));
    color: var(--ink-soft);
  }
</style>
