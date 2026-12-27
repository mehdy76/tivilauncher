<script lang="ts">
  import AlertIcon from "../../AlertIcon.svelte";
  import Bar from "./Bar.svelte";
  import Sign from "./Sign.svelte";
  import type { DetailsView } from "./types";
  import Cap from "../../input/Cap.svelte";
  import Phrase from "../../input/Phrase.svelte";

  let { view }: { view: DetailsView | undefined } = $props();

  /** Still drawn while the door leaves. */
  let last = $state.raw<DetailsView>();
  $effect.pre(() => {
    if (view) last = view;
  });
  const shown = $derived(view ?? last);
</script>

<div class={["scrim", { open: view }]} data-key="Escape"></div>
<div class={["door", "fits", { open: view }]} role="dialog" aria-label={shown?.title} aria-hidden={!view}>
  {#if shown}
    {const { row } = $derived(shown)}
    <h2>{shown.title}</h2>
    {#if shown.name}<p class="name">{shown.name}</p>{/if}

    <div class="state">
      <p class={{ alert: row.alert }}><Sign id={row.sign} />{row.state}</p>
      {#if row.percent}<b>{row.percent}</b>{/if}
    </div>
    {#if row.percent}<Bar progress={row.progress} still={row.still} />{/if}
    <!-- One at a time: there is not room for more next to a long name. -->
    {#if shown.meaning && !shown.message}<p class="meaning" role="status">{shown.meaning}</p>{/if}

    <dl>
      {#each shown.facts as { label, value } (label)}<div><dt>{label}</dt><dd>{value}</dd></div>{/each}
      {#if shown.folder}<div class="folder"><dt>{shown.folder.label}</dt><dd>{shown.folder.value}</dd></div>{/if}
    </dl>

    {#if shown.message}<p class="problem" role="alert"><AlertIcon /><Phrase text={shown.message} /></p>{/if}
    <ul role="menu" data-hover>
      {#each shown.actions as { id, label, busy }, i (id === "close" ? id : "change")}
        <li role="menuitem" class={{ focused: i === shown.focused, busy }} aria-current={i === shown.focused} aria-busy={busy} data-i={i}>
          {#if id === "close"}
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12 M18 6L6 18" /></svg>
          {:else if id === "pause"}
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8.500 5.500v13 M15.500 5.500v13" /></svg>
          {:else}
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 5.500v13l10.500-6.500Z" /></svg>
          {/if}
          <span>{label}</span>
          {#if !busy}<kbd><Cap name={shown.button} /></kbd>{/if}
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

  /* The door of the options of an application, wider. */
  .door {
    left: auto;
    display: flex;
    flex-direction: column;
    width: calc(1060 * var(--u));
    padding: calc(46 * var(--u)) calc(96 * var(--u)) calc(44 * var(--u)) calc(72 * var(--u));
    box-sizing: border-box;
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

  h2 {
    display: -webkit-box;
    flex: none;
    font-family: var(--display);
    font-size: calc(52 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.14;
    text-wrap: balance;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
  }

  /* As its author wrote it, without a space to cut it at. */
  .name {
    display: -webkit-box;
    flex: none;
    margin-top: calc(12 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    line-height: 1.3;
    overflow-wrap: anywhere;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    overflow: hidden;
  }

  .state {
    display: flex;
    flex: none;
    align-items: flex-end;
    justify-content: space-between;
    margin: calc(26 * var(--u)) 0 calc(14 * var(--u));
  }

  .state p {
    display: flex;
    align-items: center;
    gap: calc(16 * var(--u));
    font-size: calc(38 * var(--u));
    font-weight: 650;
    line-height: 1.2;
  }

  .state .alert,
  .problem {
    color: var(--alert);
  }

  .state b {
    font-size: calc(76 * var(--u));
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    letter-spacing: -0.03em;
    line-height: 0.95;
  }

  .meaning {
    flex: none;
    margin-top: calc(18 * var(--u));
    font-size: calc(30 * var(--u));
    line-height: 1.35;
    text-wrap: pretty;
  }

  dl {
    display: grid;
    flex: none;
    grid-template-columns: 1fr 1fr;
    gap: calc(12 * var(--u)) calc(32 * var(--u));
    margin-top: calc(24 * var(--u));
  }

  dl div {
    min-width: 0;
  }

  dt {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    line-height: 1.2;
  }

  dd {
    overflow: hidden;
    font-size: calc(34 * var(--u));
    font-weight: 600;
    line-height: 1.25;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .folder {
    grid-column: 1 / -1;
  }

  .problem {
    display: flex;
    flex: none;
    align-items: center;
    gap: calc(16 * var(--u));
    margin-top: auto;
    padding: calc(16 * var(--u)) 0;
    font-size: calc(30 * var(--u));
    line-height: 1.3;
  }

  ul {
    display: grid;
    flex: none;
    gap: calc(8 * var(--u));
    margin: auto calc(-36 * var(--u)) 0;
    list-style: none;
  }

  .problem + ul {
    margin-top: 0;
  }

  li {
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    height: calc(90 * var(--u));
    padding: 0 calc(36 * var(--u));
    border-radius: var(--round-row);
    color: var(--ink-soft);
    font-size: calc(38 * var(--u));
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

  li svg {
    flex: none;
    width: calc(44 * var(--u));
    height: calc(44 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .busy svg {
    animation: wait 900ms ease-in-out infinite alternate;
  }

  @keyframes wait {
    to {
      opacity: 0.25;
    }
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
</style>
