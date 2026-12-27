<script lang="ts">
  import { icons } from "./icons";

  /** image is that of a site, as a data: address. */
  let { icon, name, image = "" }: { icon: string; name: string; image?: string } = $props();
</script>

{#if image}
  <img src={image} alt="" />
{:else}
  <svg viewBox="0 0 24 24" aria-hidden="true">
    {#if icons[icon]}
      <path d={icons[icon]} />
    {:else}
      <text x="0" y="20" font-size="24" font-weight="700">{name.slice(0, 1).toUpperCase()}</text>
    {/if}
  </svg>
{/if}

<style>
  img,
  svg {
    display: block;
    width: 100%;
    height: 100%;
    fill: currentColor;
    object-fit: contain;
  }
</style>
