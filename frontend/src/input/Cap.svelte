<script lang="ts">
  import { faceOf, type Arm } from "./buttons";
  import { device } from "./device.svelte";

  /** What goes in a <kbd>: the button by its name on the remote, or its drawing when
      something else is in use. Without a remote name (LB...), only the drawing exists. */
  let { name, small = false }: { name: string; /** There is only room for a sign. */ small?: boolean } = $props();

  const face = $derived(faceOf(name, device.kind, device.language));
  const arms: Record<Arm, string> = {
    up: "M9 9V2.5h6V9l-3 3z", down: "M9 15v6.5h6V15l-3-3z", left: "M9 9H2.5v6H9l3-3z", right: "M15 9h6.5v6H15l-3-3z",
  };
  const cross = "M9 2.5h6V9h6.5v6H15v6.5H9V15H2.5V9H9z";
</script>

{#snippet view()}<svg viewBox="0 0 24 24" aria-hidden="true"><path class="line" d="M5 4h10v10H5z M9 14v6h10V10h-4" /></svg>{/snippet}
{#snippet menu()}<svg viewBox="0 0 24 24" aria-hidden="true"><path class="line" d="M4 7h16M4 12h16M4 17h16" /></svg>{/snippet}

{#if !face}{name}
{:else if face.kind === "cross"}
  <span class="cap cross" role="img" aria-label={name}>
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path class="edge" d={cross} />
      {#each face.arms as arm (arm)}<path d={arms[arm]} />{/each}
    </svg>
  </span>
{:else if face.kind === "menu"}
  <span class="cap round" role="img" aria-label="Menu">{@render menu()}</span>
{:else if face.kind === "home"}
  <span class="cap pair" role="img" aria-label="View + Menu">{@render view()}<b>+</b>{@render menu()}</span>
{:else if face.kind === "mouse"}
  <span class="cap mouse" role="img" aria-label={name}>
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path class="line" d="M12 2.5a6.5 6.5 0 0 1 6.5 6.5v6a6.5 6.5 0 0 1-13 0V9A6.5 6.5 0 0 1 12 2.5z M5.5 10.5h13 M12 2.5v8" />
      <path d={face.side === "wheel" ? "M10 4.500h4v5h-4z" : face.side === "left" ? "M12 2.5v8H5.5V9A6.5 6.5 0 0 1 12 2.5z" : "M12 2.5v8h6.5V9A6.5 6.5 0 0 0 12 2.5z"} />
    </svg>
  </span>
{:else if "text" in face}
  {#if small && name === "OK" && face.kind === "key"}
    <span class="cap sign" role="img" aria-label={face.text}><svg viewBox="0 0 24 24" aria-hidden="true"><path class="line" d="M20 5v8H5 M10 8l-5 5 5 5" /></svg></span>
  {:else}
    <span class="cap {face.kind} {face.text}">{face.text}</span>
  {/if}
{/if}

<style>
  /* The key keeps its colours, and takes the shape of the button. The start of the
     selector is there to win over the styles of whoever draws the key. */
  :global(html kbd:has(> .cap)) {
    display: inline-grid;
    flex: none;
    place-items: center;
    box-sizing: border-box;
    min-width: 1.8em;
    height: 1.8em;
    padding: 0;
    border-radius: 0.9em;
    line-height: 1;
    letter-spacing: 0;
    vertical-align: middle;
  }

  :global(html kbd:has(> .bumper)) {
    padding: 0 0.5em;
    border-radius: 0.35em;
  }

  /* The outer corner is round, like on the controller. */
  :global(html kbd:has(> .LB)) {
    border-top-left-radius: 0.8em;
  }

  :global(html kbd:has(> .RB)) {
    border-top-right-radius: 0.8em;
  }

  :global(html kbd:has(> .trigger)) {
    padding: 0 0.5em;
    border-radius: 0.8em 0.8em 0.3em 0.3em;
  }

  :global(html kbd:has(> .key)) {
    padding: 0 0.5em;
    border-radius: 0.3em;
    white-space: nowrap;
  }

  .cap {
    display: inline-flex;
    align-items: center;
    font-weight: 800;
  }

  .pair {
    gap: 0.2em;
    padding: 0 0.5em;
  }

  .pair b {
    font-size: 0.8em;
  }

  svg {
    width: 1.1em;
    height: 1.1em;
    fill: currentColor;
  }

  .cross svg {
    width: 1.4em;
    height: 1.4em;
  }

  .sign svg,
  .mouse svg {
    width: 1.4em;
    height: 1.4em;
  }

  .line,
  .edge {
    fill: none;
    stroke: currentColor;
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .edge {
    stroke-width: 1.4;
  }

  .mouse .line {
    stroke-width: 1.8;
  }
</style>
