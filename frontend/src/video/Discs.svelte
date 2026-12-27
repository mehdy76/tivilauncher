<script lang="ts">
  /** Round buttons, with the name of the focused one below. */
  let { items, focused, place }: {
    items: { id: string; icon: string; label: string }[];
    /** -1 for none. */
    focused: number;
    /** What a click tells: see Overlay. */
    place: "buttons" | "end";
  } = $props();
</script>

<ul>
  {#each items as { id, icon, label }, i (id)}
    <li class={{ focused: i === focused }} style:--i={i} aria-current={i === focused} aria-label={label} data-place={place} data-i={i}>
      <span class="disc"><svg viewBox="0 0 24 24" aria-hidden="true"><path d={icon} /></svg></span>
      <span class="label">{label}</span>
    </li>
  {/each}
</ul>

<style>
  ul {
    display: flex;
    gap: calc(32 * var(--u));
    margin: calc(28 * var(--u)) 0 0;
    padding: 0 0 calc(62 * var(--u));
    list-style: none;
  }

  li {
    position: relative;
  }

  .disc {
    display: grid;
    place-items: center;
    width: calc(104 * var(--u));
    height: calc(104 * var(--u));
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ink) 14%, transparent);
    transition: transform var(--move, 200ms);
  }

  .focused .disc {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: scale(1.1);
  }

  svg {
    width: calc(48 * var(--u));
    height: calc(48 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* Only of the focused button: it says what the icon does not. Up to the edge of the screen. */
  .label {
    position: absolute;
    top: calc(122 * var(--u));
    left: 0;
    max-width: calc(100vw - (192 + 136 * var(--i)) * var(--u));
    overflow: hidden;
    font-size: calc(32 * var(--u));
    font-weight: 600;
    line-height: 1.25;
    text-overflow: ellipsis;
    white-space: nowrap;
    visibility: hidden;
  }

  .focused .label {
    visibility: visible;
  }
</style>
