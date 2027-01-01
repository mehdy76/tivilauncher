<script lang="ts">
  import Screen from "../../screens/Screen.svelte";
  import Board from "./Board.svelte";
  import { hue, kinds, still, type MenuView } from "./games";

  let { view, open, clock }: { view: MenuView; open: boolean; clock: string } = $props();

  const stills = kinds.map(still);
</script>

<Screen view={{ title: view.title, hue, note: "" }} {open} {clock} full>
  {#if open}
    <ul class="fits" data-hover>
      {#each view.cards as card, i (card.name)}
        <li class={{ focused: i === view.focused }} aria-current={i === view.focused} data-i={i} data-row="0">
          <div class="board"><Board game={stills[i]!} /></div>
          <div class="words">
            <h2>{card.name}</h2>
            <p>{card.details}{#if card.best}<span>{card.best}</span>{/if}</p>
          </div>
        </li>
      {/each}
      <li class={["phone", { focused: view.focused === kinds.length }]} aria-current={view.focused === kinds.length} data-i={kinds.length} data-row="0">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <rect x="6.500" y="2" width="11" height="20" rx="2.500" />
          <path d="M12 7v5M9.500 9.500h5M10.500 18.500h3" />
          {#if view.phone.ready}<circle cx="17.500" cy="4" r="3" />{/if}
        </svg>
        <div class="words">
          <h2>{view.phone.name}</h2>
          <p>{view.phone.details}</p>
        </div>
      </li>
    </ul>
    <p class="help fits">{view.help}</p>
  {/if}
</Screen>

<style>
  h2,
  p {
    margin: 0;
  }

  ul {
    position: absolute;
    top: calc(166 * var(--u));
    left: calc(96 * var(--u));
    display: grid;
    grid-template-columns: repeat(3, calc(552 * var(--u)));
    grid-auto-rows: calc(368 * var(--u));
    gap: calc(36 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    flex-direction: column;
    border-radius: var(--round-panel);
    background: color-mix(in oklab, var(--ink) 7%, transparent);
    transition: transform 160ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  li.focused {
    background: color-mix(in oklab, var(--ink) 15%, transparent);
    box-shadow: var(--focus-shadow);
    transform: scale(1.03);
  }

  .board {
    position: relative;
    flex: 1;
    margin: calc(24 * var(--u)) calc(24 * var(--u)) 0;
  }

  .words {
    padding: calc(18 * var(--u)) calc(28 * var(--u)) calc(22 * var(--u));
  }

  h2 {
    font-size: calc(36 * var(--u));
    font-weight: 700;
    line-height: 1.2;
  }

  li p {
    display: flex;
    justify-content: space-between;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    line-height: 1.3;
  }

  .focused p {
    color: var(--ink);
  }

  svg {
    flex: 1;
    min-height: 0;
    margin: calc(36 * var(--u)) 0 calc(4 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 1.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  circle {
    fill: var(--metric-gpu);
    stroke: none;
  }

  .help {
    position: absolute;
    bottom: calc(54 * var(--u));
    left: calc(96 * var(--u));
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    line-height: 1.3;
  }
</style>
