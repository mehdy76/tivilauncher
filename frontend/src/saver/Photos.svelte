<script lang="ts">
  import { photoURL } from "../modules/files/pictures";
  import type { SaverProps } from "./index";
  import { ticker } from "./ticker.svelte";

  let { data, motion }: SaverProps = $props();

  const every = 20; // seconds for each photo
  const fade = 2;
  const clock = ticker(() => motion);
  // Not the same one first each time.
  const start = Math.floor(Math.random() * 1000);

  const n = $derived(Math.floor(clock.t / every));
  const id = $derived(data.photos[(start + n) % data.photos.length]);
  const since = $derived(clock.t - n * every);
  // Darkened, and never quite at the same place.
  const opacity = $derived(0.55 * Math.min(1, since / fade, (every - since) / fade));
  const x = $derived(((n * 0.618) % 1) * 192);
  const y = $derived(((n * 0.414 + 0.5) % 1) * 108);
</script>

<div style:opacity style:transform="translate(calc({x} * var(--su)), calc({y} * var(--su)))">
  {#if id}
    {#key id}<img src={photoURL(id, "full")} alt="" />{/key}
  {:else}
    <!-- A drawing of one, for the settings, which have none at hand. -->
    <svg viewBox="0 0 16 9" preserveAspectRatio="none">
      <path fill="#4a6b96" d="M0 0h16v9H0z" />
      <circle fill="#e8c27a" cx="11.5" cy="3" r="1.3" />
      <path fill="#3c6b52" d="M0 7 4 3.5 8 7l3-2 5 3v1H0Z" />
    </svg>
  {/if}
</div>

<style>
  div {
    position: absolute;
    top: 0;
    left: 0;
    width: calc(1728 * var(--su));
    height: calc(972 * var(--su));
    will-change: transform, opacity;
  }

  img,
  svg {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
</style>
