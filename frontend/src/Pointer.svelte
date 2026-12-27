<script lang="ts">
  import { device } from "./input/device.svelte";
  import type { Press } from "./screens/entry.svelte";

  // What can be clicked says so with an attribute, for the layouts to stay free of
  // code: data-i (and data-row) is a place that can have the focus, data-key a key
  // of the remote, data-button the name of a button on the screen. With data-pick,
  // a click only moves the focus.
  let { wake, point, press, pressHint, options, menu, holds, home, vertical, labels }: {
    wake: () => boolean;
    point: (index: number, row: number) => void;
    press: (event: Press) => void;
    pressHint: (button: string) => void;
    /** What holding OK does, for the right button. */
    options: () => void;
    menu: () => void;
    /** Holding OK does something on this screen too. */
    holds: boolean;
    home: boolean;
    /** The home screen is a page rather than a line. */
    vertical: boolean;
    labels: { back: string; menu: string };
  } = $props();

  const hideAfter = 3000;
  const wheelInterval = 110;

  let visible = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let lastWheel = 0;

  $effect(() => {
    document.documentElement.classList.toggle("pointing", visible);
  });

  function target(event: Event): HTMLElement | null {
    return event.target instanceof Element ? event.target.closest<HTMLElement>("[data-i], [data-key], [data-button]") : null;
  }

  function place(element: HTMLElement): void {
    point(Number(element.dataset["i"]), Number(element.dataset["row"] ?? 0));
  }

  function show(): boolean {
    visible = true;
    clearTimeout(timer);
    timer = setTimeout(() => (visible = false), hideAfter);
    return wake();
  }

  function onpointermove(event: PointerEvent): void {
    // Also sent when the page moves under a mouse at rest.
    if (event.movementX === 0 && event.movementY === 0) return;
    device.moved(event.movementX, event.movementY);
    if (show()) return;
    const element = target(event);
    // Elsewhere, moving the focus also moves the page: it would run away.
    if (element?.dataset["i"] && element.closest("[data-hover]")) place(element);
  }

  function onclick(event: MouseEvent): void {
    device.mouse();
    if (show()) return;
    const element = target(event);
    if (!element) return;
    const { i, key, button } = element.dataset;
    if (key) return press({ key, repeat: false });
    if (button) {
      // The hint of an application that does not have the focus yet.
      const owner = element.closest<HTMLElement>("[data-i]");
      if (owner) place(owner);
      return pressHint(button);
    }
    if (i === undefined) return;
    place(element);
    if (element.dataset["pick"] === undefined) press({ key: "Enter", repeat: false });
  }

  function oncontextmenu(event: MouseEvent): void {
    event.preventDefault();
    device.mouse();
    if (show()) return;
    const element = home || holds ? target(event)?.closest<HTMLElement>("[data-i]") : undefined;
    if (!element) return press({ key: "Escape", repeat: false });
    place(element);
    options();
  }

  function onwheel(event: WheelEvent): void {
    if (event.ctrlKey || event.deltaY === 0) return;
    device.mouse();
    if (show() || event.timeStamp - lastWheel < wheelInterval) return;
    lastWheel = event.timeStamp;
    const keys = home && !vertical ? ["ArrowLeft", "ArrowRight"] : ["ArrowUp", "ArrowDown"];
    press({ key: keys[event.deltaY < 0 ? 0 : 1]!, repeat: true });
  }
</script>

<svelte:window {onpointermove} {onclick} {oncontextmenu} {onwheel} />

{#if visible}
  {#if home}
    <button type="button" tabindex="-1" aria-label={labels.menu} onclick={menu}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h16M4 12h16M4 17h16" /></svg>
    </button>
  {:else}
    <button type="button" tabindex="-1" aria-label={labels.back} data-key="Escape">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg>
    </button>
  {/if}
{/if}

<style>
  /* In the margin, where nothing else is. */
  button {
    position: absolute;
    left: calc(16 * var(--u));
    top: calc(56 * var(--u));
    z-index: 180;
    display: grid;
    place-items: center;
    width: calc(68 * var(--u));
    height: calc(68 * var(--u));
    padding: 0;
    border: 0;
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 14%, transparent);
    color: var(--ink);
    cursor: pointer;
  }

  button:hover {
    background: var(--key);
    color: var(--key-ink);
  }

  svg {
    width: 60%;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
