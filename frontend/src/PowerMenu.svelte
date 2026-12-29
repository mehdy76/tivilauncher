<script lang="ts">
  import AlertIcon from "./AlertIcon.svelte";
  import type { MenuAction, MenuView } from "./types";

  /** With asks, the menu is a question and its answers. Any menu with a text has its title above. */
  let { menu, asks, open, columns = 4, wide = false }: { menu: MenuView; asks: boolean; open: boolean; columns?: number; /** For long labels. */ wide?: boolean } = $props();

  // Stroked on a 24 x 24 grid.
  const icons: Record<Exclude<MenuAction, "cancel" | "after">, string> = {
    power: "M12 3v8.5 M7 6a8 8 0 1 0 10 0",
    screenoff: "M3 4.5h18v12H3Z M8.5 20.5h7 M12 16.5v4 M9.5 8l5 5 M14.5 8l-5 5",
    closeapps: "M3 4.5h18v15H3Z M9.5 9.500l5 5 M14.500 9.500l-5 5",
    black: "M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17Z M12 3.5v17 M15 5v14 M18 7.5v9",
    timer: "M12 9v4l3 2 M12 5a8 8 0 1 0 0 16 8 8 0 0 0 0-16Z M9.5 2.5h5",
    sleep: "M20 14.5A8.5 8.5 0 1 1 9.5 4 7 7 0 0 0 20 14.5Z",
    restart: "M20 12a8 8 0 1 1-2.6-5.9 M20.5 3v4.5H16",
    shutdown: "M12 3v8.5 M7 6a8 8 0 1 0 10 0",
    settings: "M4 7h9 M19 7h1 M4 17h1 M11 17h9 M16 4.5v5 M8 14.5v5",
    phone: "M7 2.5h10v19H7Z M11 18.5h2",
    update: "M12 3.5v11 M7.500 10l4.500 4.500 4.500-4.500 M4.500 20h15",
    desktop: "M3 4.5h18v12H3Z M8.5 20.5h7 M12 16.5v4",
  };
</script>

<div class={["scrim", { open }]} data-key="Escape"></div>
<div class={["panel", { open, wide }]} role="menu" aria-label={menu.title} aria-hidden={!open} data-hover>
  {#if menu.text}
    <h2>{menu.title}</h2>
    <p class={["text", { steady: !asks }]}>{menu.text}</p>
  {/if}
  <ul class={{ asks }} style:--columns={columns}>
    {#each menu.items as item, i (item.minutes ?? item.action)}
      <li role="menuitem" class={{ focused: i === menu.focused }} aria-current={i === menu.focused} data-i={i}>
        {#if !asks && item.action !== "cancel" && item.action !== "after"}
          <span class="disc"><svg viewBox="0 0 24 24" aria-hidden="true"><path d={icons[item.action]} /></svg></span>
        {/if}
        <span>{item.label}</span>
        {#if item.detail}<small>{item.detail}</small>{/if}
      </li>
    {/each}
  </ul>
  {#if menu.message}<p class="alert" role="alert"><AlertIcon />{menu.message}</p>{/if}
</div>

<style>
  .scrim,
  .panel {
    position: absolute;
    z-index: 150;
    --move: 220ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  .scrim {
    inset: 0;
    background: black;
    opacity: 0;
    pointer-events: none;
    transition: opacity var(--move);
  }

  .scrim.open {
    opacity: 0.5;
    pointer-events: auto;
  }

  .panel {
    top: 50%;
    left: 50%;
    width: calc(1060 * var(--u));
    padding: calc(56 * var(--u));
    box-sizing: border-box;
    border-radius: var(--round-panel);
    background: var(--panel);
    backdrop-filter: var(--panel-filter);
    box-shadow: 0 0 0 calc(3 * var(--u)) var(--panel-edge), 0 calc(20 * var(--u)) calc(80 * var(--u)) oklch(0 0 0 / 0.7);
    color: var(--ink);
    text-align: center;
    opacity: 0;
    transform: translate(-50%, -50%) scale(0.94);
    visibility: hidden;
    transition:
      transform var(--move),
      opacity var(--move),
      visibility 0s 220ms;
  }

  .panel.wide {
    width: calc(1360 * var(--u));
  }

  .panel.open {
    opacity: 1;
    transform: translate(-50%, -50%);
    visibility: visible;
    transition:
      transform var(--move),
      opacity var(--move);
  }

  ul {
    display: grid;
    grid-template-columns: repeat(var(--columns), 1fr);
    gap: calc(40 * var(--u)) calc(16 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: grid;
    justify-items: center;
    align-content: start; /* a detail under one label does not move the others */
    gap: calc(18 * var(--u));
    color: var(--ink-soft);
    font-size: calc(36 * var(--u));
    font-weight: 550;
    line-height: 1.2;
    white-space: nowrap;
  }

  .disc {
    display: grid;
    place-items: center;
    width: calc(160 * var(--u));
    height: calc(160 * var(--u));
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ink) 10%, transparent);
    box-shadow: inset 0 0 0 calc(2 * var(--u)) var(--line);
    color: var(--ink);
    transition: transform var(--move);
  }

  li.focused {
    color: var(--ink);
    font-weight: 700;
  }

  .focused .disc {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: scale(1.1);
  }

  svg {
    width: calc(68 * var(--u));
    height: calc(68 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  h2 {
    margin: 0;
    font-family: var(--display);
    font-size: calc(56 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.15;
  }

  .text {
    margin: calc(16 * var(--u)) 0 calc(44 * var(--u));
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    line-height: 1.35;
  }

  /* What it says changes with the focus: the buttons stay in place. */
  .steady {
    min-height: 2.7em;
  }

  /* Under the label, without moving the line below. */
  small {
    margin: calc(-12 * var(--u)) 0 calc(-20 * var(--u));
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    font-weight: 550;
  }

  .asks {
    gap: calc(24 * var(--u));
  }

  .asks li {
    padding: calc(30 * var(--u)) 0;
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ink) 10%, transparent);
    font-size: calc(40 * var(--u));
  }

  .asks .focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  .alert {
    display: flex;
    align-items: flex-start;
    justify-content: center;
    gap: calc(16 * var(--u));
    margin: calc(36 * var(--u)) 0 0;
    color: var(--alert);
    font-size: calc(32 * var(--u));
    line-height: 1.35;
    text-align: left;
  }

  .alert :global(svg) {
    margin-top: calc(5 * var(--u));
  }
</style>
