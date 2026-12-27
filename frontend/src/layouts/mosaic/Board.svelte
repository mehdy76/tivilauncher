<script lang="ts">
  import type { Snippet } from "svelte";
  import { columnShift, gap, high, side, topOf, wide, type Box, type Room } from "./geometry";

  /** The tiles are li elements that give their place in --x, --y, --w and --h. */
  let { room, boxes, focused, children }: { room: Room; boxes: Box[]; focused: number; children: Snippet } = $props();
</script>

<main class={["fits", room.place, { over: room.over }]}>
  <ul
    style:--shift={columnShift(boxes, focused) * (wide + gap)}
    style:--side={side}
    style:--gap={gap}
    style:--wide={wide}
    style:--high={high(room)}
    style:--top={topOf(room)}
  >
    {@render children()}
  </ul>
</main>

<style>
  main {
    position: absolute;
    inset: 0;
    isolation: isolate;
    overflow: hidden;
    background: var(--page) var(--ground);
    --move: 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  /* Something plays behind: dark under the tiles and the clock, clear elsewhere. */
  .over {
    --dense: color-mix(in oklch, var(--ground) 95%, transparent);
    --thin: color-mix(in oklch, var(--ground) 20%, transparent);
    background: linear-gradient(color-mix(in oklch, var(--ground) 80%, transparent) 9%, var(--thin) 24%, var(--thin) 44%, var(--dense) 70%);
  }

  .over.raised {
    background: linear-gradient(var(--dense) 44%, var(--thin) 66%);
  }

  ul {
    position: absolute;
    inset: 0;
    margin: 0;
    padding: 0;
    list-style: none;
    transform: translateX(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  ul > :global(li) {
    position: absolute;
    box-sizing: border-box;
    left: calc((var(--side) + var(--x) * (var(--wide) + var(--gap))) * var(--u));
    top: calc((var(--top) + var(--y) * (var(--high) + var(--gap))) * var(--u));
    width: calc((var(--w) * (var(--wide) + var(--gap)) - var(--gap)) * var(--u));
    height: calc((var(--h) * (var(--high) + var(--gap)) - var(--gap)) * var(--u));
    overflow: hidden;
    border-radius: var(--round-tile);
    outline: var(--ring-width) solid transparent;
    outline-offset: var(--ring-gap);
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--line);
    transition: transform var(--move);
  }

  /* The large ones would cover the others if they grew as much as a small picture. */
  ul > :global(li.focused) {
    z-index: 1;
    outline-color: var(--ring);
    box-shadow: var(--focus-shadow);
    transform: scale(calc(1 + (var(--tile-scale) - 1) / (var(--w) * 2)));
  }
</style>
