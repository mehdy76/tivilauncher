<script lang="ts">
  import { panelRoom } from "../scale.svelte";
  import type { Component } from "svelte";
  import Help from "./Help.svelte";
  import SaverPreview from "../saver/SaverPreview.svelte";
  import LayoutPreview from "./LayoutPreview.svelte";
  import { pictureRoom, pictureScroll, windowHeight } from "./pictures";
  import Rows from "./Rows.svelte";
  import Screen from "./Screen.svelte";
  import type { SettingsView } from "./settings";
  import ThemePreview from "./ThemePreview.svelte";
  import Window from "./Window.svelte";

  let { view, open, clock }: { view: SettingsView; open: boolean; clock: string } = $props();

  const room = $derived(panelRoom());
  /** From one menu to the next: all of them fit at the usual size. */
  const pitch = 74;
  /** The menus above the first one shown. */
  const above = $derived(Math.max(0, view.focused + 1 - Math.floor((room + 6) / pitch)));

  /** Draws a value of an option that has pictureColumns, 164 pixels high in three columns. */
  const previews: Record<string, Component<{ value: string; live?: boolean }>> = { theme: ThemePreview, eveningTheme: ThemePreview, layout: LayoutPreview, saver: SaverPreview };
</script>

<Screen {view} {open} {clock} floating>
  {#key view.id}
    <div class="level">
      {#if view.menus}
        <ul class="menus" data-hover style:--above={above}>
          {#each view.menus as menu, i (menu.id)}
            <li class={{ focused: i === view.focused, gone: i < above || i >= above + Math.floor((room + 6) / pitch) }} aria-current={i === view.focused} data-i={i}>
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d={menu.icon} /></svg>
              <strong>{menu.name}</strong>
              <span>{menu.summary}</span>
            </li>
          {/each}
        </ul>
      {:else if view.pictures}
        {const { columns, items } = $derived(view.pictures)}
        {const Preview = $derived(previews[view.pictures.of])}
        {const { shift, below } = $derived(pictureScroll(items.length, columns, view.focused, pictureRoom(!!view.help)))}
        <!-- Whole rows show, down to their names. -->
        <Window fade={14} height={windowHeight(!!view.help)} above={shift > 0} {below}>
          <ul class={["pictures", "fits", { large: columns === 2, many: columns > 4 }]} style:--columns={columns} style:--shift={shift}>
            {#each items as item, i (item.id)}
              <li class={{ focused: i === view.focused }} aria-current={i === view.focused} data-i={i}>
                {#if open && Preview}<Preview value={item.id} live={i === view.focused} />{/if}
                <p>
                  {item.label}
                  {#if item.used}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5" /></svg>{/if}
                </p>
              </li>
            {/each}
          </ul>
        </Window>
      {:else}
        <Rows rows={view.rows} focused={view.focused} height={room} />
      {/if}
    </div>
  {/key}
  {#if view.help}<Help text={view.help} alert={view.alert} />{/if}
  {#if view.saving}<p class="saving" role="status">{view.saving}</p>{/if}
</Screen>

<style>
  .level {
    position: absolute;
    inset: calc(164 * var(--u)) 0 auto;
    animation: appear 160ms ease-out;
  }

  @keyframes appear {
    from {
      opacity: 0;
    }
  }

  ul,
  p {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .menus {
    display: grid;
    gap: calc(6 * var(--u));
    padding: 0 calc(36 * var(--u));
    transform: translateY(calc(var(--above) * -74 * var(--u)));
  }

  .menus li {
    display: grid;
    grid-template-columns: calc(44 * var(--u)) calc(530 * var(--u)) 1fr;
    align-items: center;
    gap: calc(28 * var(--u));
    height: calc(68 * var(--u));
    padding: 0 calc(36 * var(--u));
    border-radius: var(--round-row);
    font-size: calc(36 * var(--u));
    white-space: nowrap;
  }

  .menus .gone {
    visibility: hidden;
  }

  .menus :is(strong, span) {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  strong {
    font-weight: 650;
  }

  .menus span {
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
  }

  li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  .menus .focused {
    transform: scale(var(--row-scale));
  }

  .menus .focused span {
    color: inherit;
  }

  svg {
    width: calc(44 * var(--u));
    height: calc(44 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .pictures {
    display: grid;
    grid-template-columns: repeat(var(--columns), 1fr);
    gap: calc(12 * var(--u)) calc(36 * var(--u));
    margin: 0 calc(36 * var(--u));
    padding-top: calc(16 * var(--u));
    transform: translateY(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  .pictures li {
    padding: calc(10 * var(--u)) calc(10 * var(--u)) 0;
    border-radius: calc(22 * var(--u));
    font-size: calc(30 * var(--u));
    font-weight: 600;
  }

  .pictures p {
    display: flex;
    align-items: center;
    justify-content: space-between;
    height: calc(48 * var(--u));
    padding: 0 calc(12 * var(--u));
  }

  .pictures p svg {
    width: calc(34 * var(--u));
    stroke-width: 3;
  }

  /* Five: closer, for the names to stay on one line. */
  .many {
    column-gap: calc(20 * var(--u));
  }

  .many p {
    padding: 0 calc(4 * var(--u));
    font-size: calc(27 * var(--u));
    white-space: nowrap;
  }

  /* In the shape of the screen. */
  .large {
    grid-template-columns: repeat(2, calc(385 * var(--u)));
    column-gap: calc(80 * var(--u));
  }

  /* Most changes are over before anyone could read it. */
  .saving {
    position: absolute;
    top: calc(60 * var(--u));
    right: calc(72 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    animation: appear 1ms 500ms backwards;
  }
</style>
