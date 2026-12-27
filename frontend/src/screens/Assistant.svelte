<script lang="ts">
  import ActionHint from "../ActionHint.svelte";
  import type { AssistantView } from "./assistant";
  import Screen from "./Screen.svelte";
  import Grid from "./twitch/Grid.svelte";

  let { view, open, clock }: { view: AssistantView; open: boolean; clock: string } = $props();
</script>

<Screen {view} {open} {clock}>
  {#if view.empty}
    <section class="empty">
      <h2>{view.empty.title}</h2>
      <p>{view.empty.text}</p>
      <ul>
        {#each view.empty.examples as example (example)}<li>{example}</li>{/each}
      </ul>
    </section>
  {:else}
    <section class={["exchange", { choosing: view.grid }]}>
      <div class="asked">
        <h2>{view.question}</h2>
        {#if view.position}
          <span class="position">
            <b class={{ off: !view.older }}>▲</b>
            {view.position}
            <b class={{ off: !view.newer }}>▼</b>
          </span>
        {/if}
      </div>
      <div class="answer" aria-live="polite">
        {#if view.answer}<p style:--size={view.size}>{view.answer}</p>{/if}
        {#if view.thinking}<p class="thinking" role="status">{view.thinking}</p>{/if}
        {#if view.problem}
          <div class="problem" role="alert">
            <strong>{view.problem.title}</strong>
            <span>{view.problem.text}</span>
          </div>
        {/if}
      </div>
      {#if view.grid}<div class="choices"><Grid grid={view.grid} compact /></div>{/if}
    </section>
  {/if}
  <footer>
    <div>
      {#each view.hints as hint (hint.button)}<ActionHint action={hint} />{/each}
    </div>
    <span class="notice">{view.notice}</span>
  </footer>
</Screen>

<style>
  h2,
  p,
  ul {
    margin: 0;
    padding: 0;
  }

  .exchange,
  .empty {
    position: absolute;
    inset: calc(156 * var(--u)) calc(96 * var(--u)) calc(130 * var(--u));
    display: flex;
    flex-direction: column;
    gap: calc(32 * var(--u));
  }

  .asked {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: calc(48 * var(--u));
  }

  .asked h2 {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    color: var(--ink-soft);
    font-size: calc(48 * var(--u));
    font-weight: 600;
    line-height: 1.2;
  }

  .position {
    flex: none;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    white-space: nowrap;
  }

  .position b {
    font-size: calc(20 * var(--u));
  }

  .off {
    opacity: 0.25;
  }

  .answer {
    display: flex;
    flex: 1;
    min-height: 0;
    flex-direction: column;
    gap: calc(32 * var(--u));
    overflow: hidden;
  }

  .answer p {
    overflow-wrap: anywhere;
    white-space: pre-line;
    font-size: calc(var(--size, 48) * var(--u));
    font-weight: 550;
    line-height: 1.3;
  }

  .answer .thinking {
    color: var(--ink-soft);
  }

  .problem {
    display: grid;
    gap: calc(12 * var(--u));
    max-width: calc(1400 * var(--u));
    font-size: calc(36 * var(--u));
    line-height: 1.35;
  }

  .problem strong {
    color: var(--alert);
    font-size: calc(48 * var(--u));
  }

  /* Two rows of tiles must end above the footer. */
  .choosing {
    top: calc(150 * var(--u));
    bottom: calc(90 * var(--u));
    gap: calc(6 * var(--u));
  }

  .choosing .asked h2 {
    -webkit-line-clamp: 1;
    line-clamp: 1;
    font-size: calc(36 * var(--u));
  }

  .choosing .answer {
    flex: none;
  }

  .choosing .answer p {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    line-height: 1.25;
  }

  /* The grid brings its own margins. */
  .choices {
    margin: 0 calc(-96 * var(--u));
  }

  .empty {
    justify-content: center;
  }

  .empty h2 {
    font-family: var(--display);
    font-size: calc(80 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
  }

  .empty p {
    color: var(--ink-soft);
    font-size: calc(36 * var(--u));
  }

  .empty ul {
    display: grid;
    gap: calc(20 * var(--u));
    list-style: none;
    font-size: calc(48 * var(--u));
    font-weight: 600;
  }

  footer {
    position: absolute;
    inset: auto calc(96 * var(--u)) calc(38 * var(--u));
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: calc(40 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }

  .notice {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  footer div {
    display: flex;
    flex: none;
    white-space: nowrap;
    gap: calc(44 * var(--u));
    color: var(--ink);
  }
</style>
