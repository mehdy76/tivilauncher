<script lang="ts">
  import AlertIcon from "./AlertIcon.svelte";
  import type { MenuView, SiteAction, TileAction } from "./types";
  import Cap from "./input/Cap.svelte";

  let { menu, open }: { menu: MenuView<TileAction | SiteAction>; open: boolean } = $props();

  // Stroked on a 24 x 24 grid.
  const icons: Record<TileAction | SiteAction, string> = {
    browse: "M4 5h7v6H4Z M13 5h7v6h-7Z M4 13h7v6H4Z M13 13h7v6h-7Z",
    corner: "M3 5h18v14H3Z M13 12.5h4.5v3H13Z",
    reduce: "M5 18h14 M12 4.500v9 M8 10l4 4 4-4",
    close: "M6 6l12 12 M18 6L6 18",
    move: "M3 12h18 M7 8l-4 4 4 4 M17 8l4 4-4 4",
    hide: "M3 12s3.5-6 9-6 9 6 9 6-3.5 6-9 6-9-6-9-6Z M4 20 20 4",
    keep: "m12 3.5 2.600 5.400 5.900.800-4.300 4.100 1 5.900-5.200-2.800-5.200 2.800 1-5.900L3.500 9.700l5.900-.800Z",
    pin: "M3.500 11.500 12 4l8.500 7.500 M6 10v9.500h12V10 M12 12.500v4 M10 14.500h4",
    unpin: "M3.500 11.500 12 4l8.500 7.500 M6 10v9.500h12V10 M10 14.500h4",
    rename: "M4 20h4L19.500 8.500l-4-4L4 16Z M13 7l4 4",
    remove: "M5 7h14 M9.500 7V4.500h5V7 M7 7l1 12.500h8L17 7",
  };
</script>

<div class={["scrim", { open }]} data-key="Escape"></div>
<div class={["door", { open }]} role="menu" aria-label={menu.title} aria-hidden={!open} data-hover>
  <h2>{menu.title}</h2>
  {#if menu.text}<p class="text">{menu.text}</p>{/if}
  <ul>
    {#each menu.items as item, i (item.action)}
      <li role="menuitem" class={{ focused: i === menu.focused }} aria-current={i === menu.focused} data-i={i}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d={icons[item.action]} /></svg>
        <span>{item.label}</span>
        <kbd><Cap name={menu.button} /></kbd>
      </li>
    {/each}
  </ul>
  {#if menu.message}<p class="alert" role="alert"><AlertIcon />{menu.message}</p>{/if}
</div>

<style>
  .scrim,
  .door {
    position: absolute;
    inset: 0;
    z-index: 150;
    --move: 220ms cubic-bezier(0.16, 1, 0.3, 1);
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

  /* Slides in like the doors of the home screen. */
  .door {
    left: auto;
    width: calc(884 * var(--u));
    padding: calc(150 * var(--u)) calc(96 * var(--u)) 0 calc(64 * var(--u));
    box-sizing: border-box;
    background: var(--panel);
    backdrop-filter: var(--panel-filter);
    transform: translateX(105%);
    visibility: hidden;
    transition:
      transform var(--move),
      visibility 0s 220ms;
  }

  .door.open {
    transform: none;
    visibility: visible;
    transition: transform var(--move);
  }

  h2 {
    margin: 0 0 calc(48 * var(--u)) calc(36 * var(--u));
    font-family: var(--display);
    font-size: calc(64 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1;
  }

  ul {
    display: grid;
    gap: calc(12 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    height: calc(112 * var(--u));
    padding: 0 calc(36 * var(--u));
    border-radius: var(--round-row);
    color: var(--ink-soft);
    font-size: calc(40 * var(--u));
    font-weight: 550;
    white-space: nowrap;
  }

  li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: scale(var(--row-scale));
    font-weight: 700;
  }

  svg {
    flex: none;
    width: calc(48 * var(--u));
    height: calc(48 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  kbd {
    margin-left: auto;
    padding: calc(9 * var(--u)) calc(22 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key-ink);
    color: var(--key);
    font: inherit;
    font-size: calc(30 * var(--u));
    line-height: 1.2;
    visibility: hidden;
  }

  .open .focused kbd {
    visibility: visible;
  }

  .text {
    margin: calc(-20 * var(--u)) calc(36 * var(--u)) calc(48 * var(--u));
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    line-height: 1.35;
  }

  .alert {
    display: flex;
    align-items: flex-start;
    gap: calc(16 * var(--u));
    margin: calc(40 * var(--u)) calc(36 * var(--u)) 0;
    color: var(--alert);
    font-size: calc(32 * var(--u));
    line-height: 1.35;
  }

  .alert :global(svg) {
    margin-top: calc(5 * var(--u));
  }
</style>
