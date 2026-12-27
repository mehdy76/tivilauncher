<script lang="ts">
  import Screen from "./screens/Screen.svelte";
  import type { NoteView } from "./screens/build";

  let { view, open, clock }: { view: NoteView; open: boolean; clock: string } = $props();

  let list = $state<HTMLElement>();

  export function scroll(direction: "up" | "down"): void {
    list?.scrollBy({ top: (direction === "up" ? -0.6 : 0.6) * list.clientHeight });
  }

  $effect(() => {
    if (open) list?.scrollTo({ top: 0 });
  });
</script>

<Screen view={{ title: view.title, hue: 250, note: "" }} {open} {clock}>
  <section>
    <div class="words" bind:this={list}>
      {#if view.text}<p>{view.text}</p>{/if}
      <ul>{#each view.lines as line, i (i)}<li>{line}</li>{/each}</ul>
    </div>
    <div class="answers" data-hover>
      {#each view.answers as answer, i (answer)}
        <button type="button" tabindex="-1" class={{ focused: i === view.focused }} aria-current={i === view.focused} data-i={i} data-row="0">{answer}</button>
      {/each}
    </div>
  </section>
</Screen>

<style>
  section {
    position: absolute;
    inset: calc(170 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u));
    display: grid;
    grid-template-rows: minmax(0, 1fr) auto;
    gap: calc(36 * var(--u));
  }

  .words {
    max-width: calc(1500 * var(--u));
    overflow-y: auto;
    scrollbar-width: none;
    font-size: calc(36 * var(--u));
    line-height: 1.35;
  }

  p {
    margin: 0 0 calc(28 * var(--u));
    color: var(--ink-soft);
  }

  ul {
    display: grid;
    gap: calc(22 * var(--u));
    margin: 0;
    padding: 0 0 0 1.1em;
  }

  .answers {
    display: flex;
    gap: calc(24 * var(--u));
    padding: calc(12 * var(--u)); /* room for the halo */
  }

  button {
    min-width: calc(340 * var(--u));
    padding: calc(24 * var(--u)) calc(48 * var(--u));
    border: 0;
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ink) 10%, transparent);
    color: var(--ink);
    font-size: calc(36 * var(--u));
    font-weight: 600;
    line-height: 1.2;
    font-family: inherit;
    cursor: inherit;
  }

  .focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }
</style>
