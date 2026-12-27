<script lang="ts">
  import LineIcon from "../../LineIcon.svelte";
  import { pageWidth } from "../../scale.svelte";
  import type { FolderView } from "./files";
  import { kindIcons, star } from "./icons";

  /** first is the line at the top. Closed, the pictures are let go. */
  let { view, first, step, open }: { view: FolderView; first: number; step: number; open: boolean } = $props();

  // In units of --u.
  const gap = 24;
  const wide = $derived((pageWidth() - 192 - (view.columns - 1) * gap) / view.columns);
</script>

<ul style:--shift={first * step} style:--wide={wide} style:--high={step - gap}>
  {#each view.tiles ?? [] as { id, index, name, icon, src, favourite } (id)}
    <li
      class={{ focused: index === view.focused, folder: name }}
      aria-current={index === view.focused}
      aria-label={id}
      data-i={index}
      style:--x={(index % view.columns) * (wide + gap)}
      style:--y={Math.floor(index / view.columns) * step}
    >
      <div>
        <!-- Under the picture, which may not come. -->
        <span class="icon"><LineIcon path={icon} /></span>
        {#if open && src}<img {src} alt="" decoding="async" onerror={({ currentTarget }) => (currentTarget as HTMLElement).classList.add("broken")} />{/if}
      </div>
      {#if name}
        <p>
          <span class="small"><LineIcon path={kindIcons.folder} /></span>
          <strong>{name}</strong>
          {#if favourite}<svg class="small" viewBox="0 0 24 24" aria-hidden="true"><path d={star} /></svg>{/if}
        </p>
      {/if}
    </li>
  {/each}
</ul>

<style>
  ul {
    position: absolute;
    inset: calc(22 * var(--u)) calc(96 * var(--u)) auto;
    margin: 0;
    padding: 0;
    list-style: none;
    transform: translateY(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  :global(.leaping) > ul {
    transition: none;
  }

  li {
    position: absolute;
    top: calc(var(--y) * var(--u));
    left: calc(var(--x) * var(--u));
    display: flex;
    flex-direction: column;
    width: calc(var(--wide) * var(--u));
    height: calc(var(--high) * var(--u));
    border-radius: calc(16 * var(--u));
    background: color-mix(in oklab, var(--ink) 9%, transparent);
    overflow: hidden;
    transition: transform var(--move);
  }

  div {
    position: relative;
    display: grid;
    flex: 1;
    min-height: 0;
    place-items: center;
  }

  .icon {
    width: calc(72 * var(--u));
    height: calc(72 * var(--u));
    color: var(--ink-soft);
  }

  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  img:global(.broken) {
    display: none;
  }

  p {
    display: flex;
    flex: none;
    align-items: center;
    gap: calc(14 * var(--u));
    height: calc(62 * var(--u));
    margin: 0;
    padding: 0 calc(18 * var(--u));
  }

  .small {
    flex: none;
    width: calc(32 * var(--u));
    height: calc(32 * var(--u));
    fill: currentColor;
  }

  strong {
    flex: 1;
    overflow: hidden;
    font-size: calc(30 * var(--u));
    font-weight: 650;
    line-height: 1.3;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  li.focused {
    z-index: 1;
    box-shadow:
      0 0 0 calc(6 * var(--u) * var(--highlight, 1)) var(--ring),
      var(--focus-shadow);
    transform: scale(var(--tile-scale));
  }

  .focused p {
    background: var(--key);
    color: var(--key-ink);
  }

  :global([data-theme="daylight"]) li.focused {
    box-shadow:
      0 0 0 calc(5 * var(--u) * var(--highlight, 1)) var(--ground),
      0 0 0 calc(12 * var(--u) * var(--highlight, 1)) var(--ring),
      var(--focus-shadow);
  }
</style>
