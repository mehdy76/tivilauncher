<script lang="ts">
  import { icons } from "./icons";

  let { icon, name }: { icon: string; name: string } = $props();
</script>

<svg viewBox="0 0 24 24" aria-hidden="true">
  {#if icons[icon]}
    <path d={icons[icon]} />
  {:else}
    <text x="0" y="20" font-size="24" font-weight="700">{name.slice(0, 1).toUpperCase()}</text>
  {/if}
</svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 100%;
    fill: currentColor;
  }
</style>
