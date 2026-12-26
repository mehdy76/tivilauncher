<script lang="ts">
  import AlertIcon from "./AlertIcon.svelte";
  import type { MenuAction, MenuView, TileAction } from "./types";

  let { menu, open }: { menu: MenuView<MenuAction | TileAction>; open: boolean } = $props();

  // Stroked on a 24 x 24 grid.
  const icons: Record<MenuAction | TileAction, string> = {
    sleep: "M20 14.5A8.5 8.5 0 1 1 9.5 4 7 7 0 0 0 20 14.5Z",
    restart: "M20 12a8 8 0 1 1-2.6-5.9 M20.5 3v4.5H16",
    shutdown: "M12 3v8.5 M7 6a8 8 0 1 0 10 0",
    settings: "M4 7h9 M19 7h1 M4 17h1 M11 17h9 M16 4.5v5 M8 14.5v5",
    move: "M3 12h18 M7 8l-4 4 4 4 M17 8l4 4-4 4",
    hide: "M3 12s3.5-6 9-6 9 6 9 6-3.5 6-9 6-9-6-9-6Z M4 20 20 4",
    cancel: "M6 6l12 12 M18 6L6 18",
    desktop: "M3 4.5h18v12H3Z M8.5 20.5h7 M12 16.5v4",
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
        <kbd>{menu.button}</kbd>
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
    font-size: calc(64 * var(--u));
    font-weight: 700;
    letter-spacing: -0.025em;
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
    border-radius: calc(20 * var(--u));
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
    border-radius: calc(999 * var(--u));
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
