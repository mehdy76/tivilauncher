<script lang="ts">
  import ActionHint from "../../ActionHint.svelte";
  import Screen from "../../screens/Screen.svelte";
  import Board from "./Board.svelte";
  import { hue, type PlayView } from "./games";
  import type { Game } from "./play/game";

  let { view, game, open, clock, step, ok, back }: {
    view: PlayView | undefined;
    game: Game | undefined;
    open: boolean;
    clock: string;
    /** Only while it is played. */
    step: ((ms: number) => void) | undefined;
    ok: string;
    back: string;
  } = $props();

  const colours = ["--metric-cpu", "--metric-memory", "--metric-gpu", "--metric-network-second"];
  const colourOf = (player: number | undefined) => (player === undefined ? "var(--ink-soft)" : `var(${colours[player]})`);
</script>

<Screen view={{ title: view?.title ?? "", hue, note: "" }} {open} {clock} full>
  {#if open && view}
    <ul class="chips fits">
      {#each view.chips as chip (chip.label)}
        <li class={{ player: chip.colour !== undefined }} style:--own={colourOf(chip.colour)}><span>{chip.label}</span>{chip.value}</li>
      {/each}
    </ul>
    <div class="table fits">{#if game}<Board {game} step={step} />{/if}</div>
    {#if view.notice}
      {const { title, text, players, ok: start, back: leave } = $derived(view.notice)}
      <div class="notice fits" role="status">
        <div>
          <h2>{title}</h2>
          {#if players.length}
            <ul class="players">
              {#each players as { colour, name } (colour)}<li style:--own={colourOf(colour)}><i>{colour + 1}</i>{name}</li>{/each}
            </ul>
          {/if}
          {#if text}<p>{text}</p>{/if}
          <p class="hints"><ActionHint action={{ button: ok, label: start }} /><ActionHint action={{ button: back, label: leave }} /></p>
        </div>
      </div>
    {/if}
  {/if}
</Screen>

<style>
  ul,
  h2,
  p {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .chips {
    position: absolute;
    top: calc(62 * var(--u));
    right: calc(300 * var(--u));
    display: flex;
    gap: calc(20 * var(--u));
  }

  .chips li {
    display: flex;
    align-items: baseline;
    gap: calc(14 * var(--u));
    padding: calc(8 * var(--u)) calc(22 * var(--u));
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ink) 8%, transparent);
    font-size: calc(40 * var(--u));
    font-weight: 750;
    font-variant-numeric: tabular-nums;
    line-height: 1.2;
  }

  .chips span {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-weight: 600;
  }

  .chips .player {
    box-shadow: inset 0 0 0 calc(4 * var(--u)) var(--own);
  }

  .table {
    position: absolute;
    inset: calc(166 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 4%, transparent);
    box-shadow: 0 0 0 calc(3 * var(--u)) color-mix(in oklab, var(--ink) 22%, transparent);
  }

  .notice {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    background: color-mix(in oklab, var(--ground) 55%, transparent);
    animation: show 160ms ease-out;
  }

  @keyframes show {
    from {
      opacity: 0;
    }
  }

  .notice > div {
    display: grid;
    justify-items: center;
    gap: calc(32 * var(--u));
    min-width: calc(760 * var(--u));
    max-width: calc(1160 * var(--u));
    padding: calc(56 * var(--u));
    box-sizing: border-box;
    border-radius: var(--round-panel);
    background: color-mix(in oklab, var(--ground) 92%, var(--ink));
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--panel-edge);
    text-align: center;
  }

  h2 {
    font-family: var(--display);
    font-size: calc(68 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.1;
    text-wrap: balance;
  }

  .notice p {
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    line-height: 1.35;
    text-wrap: balance;
    white-space: pre-wrap;
  }

  .notice .hints {
    display: flex;
    gap: calc(56 * var(--u));
    color: var(--ink);
  }

  .players {
    display: flex;
    gap: calc(36 * var(--u));
    font-size: calc(36 * var(--u));
    font-weight: 650;
  }

  .players li {
    display: flex;
    align-items: center;
    gap: calc(14 * var(--u));
  }

  i {
    display: grid;
    place-items: center;
    width: calc(56 * var(--u));
    height: calc(56 * var(--u));
    border-radius: 50%;
    background: var(--own);
    color: var(--ground);
    font-style: normal;
    font-weight: 800;
  }
</style>
