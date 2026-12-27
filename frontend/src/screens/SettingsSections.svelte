<script lang="ts">
  import Screen from "./Screen.svelte";
  import type { SectionsView } from "./sections";
  import ThemePreview from "./ThemePreview.svelte";

  let { view, open, clock }: { view: SectionsView; open: boolean; clock: string } = $props();

  // The edge of a seventh line tells that there are more.
  const fit = 6;
  const row = $derived(Math.max(0, Math.min(view.focused - fit + 2, view.items.length - fit)));
</script>

<Screen {view} {open} {clock} floating>
  {#if view.themes}
    <ul class="themes">
      {#each view.themes.items as theme, i (theme.id)}
        <li class={{ focused: i === view.themes.focused }} aria-current={i === view.themes.focused} data-i={i}>
          {#if open}<ThemePreview theme={theme.id} />{/if}
          <p>
            {theme.label}
            {#if theme.used}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5" /></svg>{/if}
          </p>
        </li>
      {/each}
    </ul>
  {:else}
    <ul class={["sections", { outside: view.outside }]}>
      {#each view.sections as section, i (section.id)}
        <li class={{ selected: i === view.section }} aria-current={i === view.section} data-row="-1" data-i={i} data-pick>{section.label}</li>
      {/each}
    </ul>
    <div class="window">
      {#key view.section}
        <ul class="lines" style:--row={row}>
          {#each view.items as item, i (item.id)}
            {const focused = $derived(i === view.focused)}
            <li class={{ focused, choice: item.choice }} aria-current={focused} data-i={i}>
              <span>{item.label}</span>
              <strong><em>{item.action ? item.action.label : item.value}</em></strong>
            </li>
          {/each}
        </ul>
      {/key}
    </div>
  {/if}
</Screen>

<style>
  ul,
  p {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .sections {
    position: absolute;
    inset: calc(160 * var(--u)) auto auto calc(36 * var(--u));
    display: grid;
    gap: calc(10 * var(--u));
    width: calc(400 * var(--u));
  }

  li {
    border-radius: var(--round-row);
    color: var(--ink-soft);
    font-size: calc(36 * var(--u));
    white-space: nowrap;
  }

  .sections li {
    height: calc(104 * var(--u));
    padding: 0 calc(36 * var(--u));
    font-weight: 600;
    line-height: calc(104 * var(--u));
  }

  /* The section whose lines are shown, while the focus is among them. */
  .sections .selected {
    background: color-mix(in oklab, var(--ink) 12%, transparent);
    color: var(--ink);
  }

  .sections.outside .selected,
  .lines .focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  .window {
    position: absolute;
    inset: calc(140 * var(--u)) 0 0 calc(456 * var(--u));
    overflow: hidden;
    animation: appear 160ms ease-out;
  }

  .lines {
    display: grid;
    gap: calc(10 * var(--u));
    padding: calc(20 * var(--u)) calc(36 * var(--u)) calc(20 * var(--u)) calc(20 * var(--u));
    transform: translateY(calc(var(--row) * -114 * var(--u)));
    transition: transform var(--move);
    animation: appear 160ms ease-out;
  }

  @keyframes appear {
    from {
      opacity: 0;
    }
  }

  .lines li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: calc(40 * var(--u));
    height: calc(104 * var(--u));
    padding: 0 calc(34 * var(--u));
  }

  .lines .focused {
    font-weight: 650;
    transform: scale(var(--row-scale));
  }

  strong {
    display: flex;
    align-items: center;
    gap: calc(24 * var(--u));
    min-width: 0;
    font-weight: 600;
  }

  em {
    overflow: hidden;
    font-style: normal;
    text-overflow: ellipsis;
  }

  /* In line with the values that have arrows. */
  li:not(.choice) strong {
    margin-right: calc(43 * var(--u));
  }

  /* Left and right go through the values. */
  .choice strong::before,
  .choice strong::after {
    flex: none;
    width: calc(14 * var(--u));
    height: calc(14 * var(--u));
    border: solid currentColor;
    border-width: calc(5 * var(--u)) calc(5 * var(--u)) 0 0;
    content: "";
    visibility: hidden;
  }

  .choice strong::before {
    transform: rotate(-135deg);
  }

  .choice strong::after {
    transform: rotate(45deg);
  }

  .choice.focused strong::before,
  .choice.focused strong::after {
    visibility: visible;
  }

  .themes {
    position: absolute;
    inset: calc(140 * var(--u)) calc(72 * var(--u)) auto;
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: calc(14 * var(--u)) calc(36 * var(--u));
  }

  .themes li {
    padding: calc(10 * var(--u)) calc(10 * var(--u)) 0;
    border-radius: calc(22 * var(--u));
    font-size: calc(30 * var(--u));
    font-weight: 600;
  }

  .themes .focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  p {
    display: flex;
    align-items: center;
    justify-content: space-between;
    height: calc(48 * var(--u));
    padding: 0 calc(12 * var(--u));
  }

  svg {
    width: calc(34 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
