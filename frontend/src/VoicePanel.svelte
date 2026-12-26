<script lang="ts">
  import ActionHint from "./ActionHint.svelte";
  import type { VoiceView } from "./view";

  let { view }: { view: VoiceView | undefined } = $props();
</script>

{#if view}
  <aside role="status">
    <div class={["mic", { busy: view.busy }]} style:--level={view.level}>
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <rect x="9" y="2.500" width="6" height="12" rx="3" />
        <path d="M5.500 11.500a6.500 6.500 0 0 0 13 0M12 18v3.500" />
      </svg>
    </div>
    <div class="words">
      <h2>{view.title}</h2>
      {#if view.text}<p>{view.text}</p>{/if}
    </div>
    <div class="hints">
      {#each view.actions as action (action.button)}<ActionHint {action} />{/each}
    </div>
  </aside>
{/if}

<style>
  /* Over every screen, but not over a dimmed one. */
  aside {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(54 * var(--u));
    z-index: 170;
    display: flex;
    align-items: center;
    gap: calc(44 * var(--u));
    padding: calc(36 * var(--u)) calc(44 * var(--u));
    border-radius: calc(32 * var(--u));
    background: var(--panel);
    backdrop-filter: var(--panel-filter);
    box-shadow: 0 0 0 calc(3 * var(--u)) oklch(1 0 0 / 0.16), 0 calc(20 * var(--u)) calc(80 * var(--u)) oklch(0 0 0 / 0.7);
    color: var(--ink);
  }

  .mic {
    flex: none;
    display: grid;
    place-items: center;
    width: calc(104 * var(--u));
    height: calc(104 * var(--u));
    border-radius: 50%;
    background: var(--key);
    color: var(--key-ink);
    box-shadow: 0 0 0 calc(var(--level) * 34 * var(--u)) oklch(1 0 0 / 0.2);
    transition: box-shadow 100ms linear;
  }

  .busy {
    opacity: 0.6;
  }

  svg {
    width: 56%;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
  }

  rect {
    fill: currentColor;
  }

  .words {
    flex: 1;
    min-width: 0;
  }

  h2,
  p {
    margin: 0;
  }

  h2 {
    font-size: calc(48 * var(--u));
    font-weight: 700;
    line-height: 1.2;
  }

  p {
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    line-height: 1.35;
  }

  .hints {
    display: grid;
    gap: calc(14 * var(--u));
  }
</style>
