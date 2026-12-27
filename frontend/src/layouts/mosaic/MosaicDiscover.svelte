<script lang="ts">
  import AlertIcon from "../../AlertIcon.svelte";
  import type { DiscoverView } from "../../screens/discover";
  import StatusBar from "../../StatusBar.svelte";
  import type { HomeView } from "../../types";
  import Board from "./Board.svelte";
  import { choiceBoxes } from "./geometry";
  import Scene from "./Scene.svelte";

  let { view, home }: { view: DiscoverView; home: HomeView } = $props();

  const row = $derived(view.rows[0]);
  const choices = $derived(row?.choices ?? []);
  const boxes = $derived(choiceBoxes(choices.length, home));
</script>

<Board room={home} {boxes} focused={row?.focused ?? 0}>
  {#each choices as choice, i (choice.id)}
    {const { x, y, w, h } = $derived(boxes[i]!)}
    {const focused = $derived(view.row === 0 && i === row!.focused)}
    <li class={{ focused }} aria-current={focused} data-row="0" data-i={i} style:--hue={choice.hue} style:--x={x} style:--y={y} style:--w={w} style:--h={h}>
      <Scene {choice} ok={view.ok} {focused} large={h > 1 && w > 1} tall={h > w} />
    </li>
  {/each}
</Board>
{#if view.note}<p role="status"><AlertIcon />{view.note}</p>{/if}
<StatusBar view={home} />

<style>
  li {
    background: oklch(var(--rest-l) var(--rest-c) var(--hue));
  }

  p {
    position: absolute;
    bottom: calc(24 * var(--u));
    left: calc(96 * var(--u));
    z-index: 2;
    display: flex;
    padding: calc(14 * var(--u)) calc(28 * var(--u));
    border-radius: var(--round-row);
    background: var(--ground);
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--alert);
    align-items: center;
    gap: calc(14 * var(--u));
    margin: 0;
    color: var(--alert);
    font-size: calc(28 * var(--u));
    font-weight: 600;
  }
</style>
