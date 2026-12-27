<script lang="ts">
  import LineIcon from "../../LineIcon.svelte";
  import type { OptionsView } from "./files";
  import { star } from "./icons";

  let { view }: { view: OptionsView | undefined } = $props();

  /** Still drawn while the door leaves. */
  let last = $state.raw<OptionsView>();
  $effect.pre(() => {
    if (view) last = view;
  });
  const shown = $derived(view ?? last);
</script>

<div class={["scrim", { open: view }]} data-key="Escape"></div>
<div class={["door", "fits", { open: view }]} role="dialog" aria-label={shown?.title} aria-hidden={!view} style:--lines={shown && shown.items.length > 1 ? 3 : 6}>
  {#if shown}
    <header>
      <span class="icon"><LineIcon path={shown.icon} /></span>
      <div>
        <h2>{shown.title}</h2>
        <p>{shown.kind}</p>
      </div>
    </header>
    <dl>
      {#each shown.facts as { label, value } (label)}<div><dt>{label}</dt><dd>{value}</dd></div>{/each}
      <div class="where"><dt>{shown.where.label}</dt><dd>{shown.where.value}</dd></div>
    </dl>
    <ul role="menu" data-hover>
      {#each shown.items as { id, label, value, used, heading }, i (id)}
        {#if heading}<li class="heading" role="presentation">{heading}</li>{/if}
        <li role="menuitem" class={{ focused: i === shown.focused, apart: id === "hidden" }} aria-current={i === shown.focused} data-i={i}>
          <svg viewBox="0 0 24 24" aria-hidden="true">{#if used}<path d="m5 12.500 4.500 4.500L19 7.500" />{:else if id === "close"}<path d="M6 6l12 12 M18 6L6 18" />{:else if id === "favourite" || id === "here"}<path d={star} />{/if}</svg>
          <strong>{label}</strong>
          <span>{value}</span>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .scrim,
  .door {
    position: absolute;
    inset: 0;
    z-index: 150;
    --move: 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  .scrim {
    background: black;
    opacity: 0;
    pointer-events: none;
    transition: opacity var(--move);
  }

  .scrim.open {
    opacity: 0.6;
    pointer-events: auto;
  }

  .door {
    left: auto;
    display: flex;
    flex-direction: column;
    width: calc(960 * var(--u));
    padding: calc(54 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u)) calc(72 * var(--u));
    box-sizing: border-box;
    color: var(--ink);
    background: var(--panel);
    backdrop-filter: var(--panel-filter);
    box-shadow: calc(-3 * var(--u)) 0 0 var(--panel-edge);
    transform: translateX(105%);
    visibility: hidden;
    transition:
      transform var(--move),
      visibility 0s 240ms;
  }

  .door.open {
    transform: none;
    visibility: visible;
    transition: transform var(--move);
  }

  h2,
  p,
  dl,
  dd,
  ul {
    margin: 0;
    padding: 0;
  }

  header {
    display: flex;
    flex: none;
    gap: calc(28 * var(--u));
  }

  header > div {
    min-width: 0;
  }

  .icon {
    flex: none;
    width: calc(72 * var(--u));
    height: calc(72 * var(--u));
  }

  /* The whole name, which the list may have cut. */
  h2 {
    display: -webkit-box;
    font-size: calc(40 * var(--u));
    font-weight: 700;
    line-height: 1.2;
    overflow: hidden;
    overflow-wrap: anywhere;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: var(--lines);
    line-clamp: var(--lines);
  }

  p,
  dt {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    line-height: 1.3;
  }

  p {
    margin-top: calc(6 * var(--u));
  }

  dl {
    display: grid;
    flex: none;
    gap: calc(14 * var(--u));
    margin-top: calc(28 * var(--u));
  }

  dd {
    font-size: calc(32 * var(--u));
    font-weight: 600;
    line-height: 1.25;
  }

  .where dd {
    display: -webkit-box;
    overflow: hidden;
    overflow-wrap: anywhere;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  ul {
    flex: none;
    margin: auto calc(-36 * var(--u)) 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: calc(22 * var(--u));
    height: calc(66 * var(--u));
    padding: 0 calc(32 * var(--u));
    border-radius: var(--round-row);
    white-space: nowrap;
  }

  li.heading {
    height: calc(56 * var(--u));
    padding: calc(8 * var(--u)) calc(36 * var(--u)) 0;
    box-sizing: border-box;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-weight: 600;
  }

  .apart {
    margin-top: calc(12 * var(--u));
  }

  li svg {
    flex: none;
    width: calc(38 * var(--u));
    height: calc(38 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  li strong {
    flex: 1;
    font-size: calc(36 * var(--u));
    font-weight: 600;
  }

  li span {
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
  }

  li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: scale(var(--row-scale));
  }

  .focused span {
    color: inherit;
  }

  .focused strong {
    font-weight: 700;
  }
</style>
