<script lang="ts">
  /** A tile of that colour, as the theme makes it. */
  let { value }: { value: string } = $props();
</script>

<div style:--hue={value} aria-hidden="true"></div>

<style>
  div {
    /* As high as the other previews of the settings. */
    height: calc(164 * var(--u));
    border-radius: var(--round-tile);
    background: linear-gradient(165deg, oklch(var(--lit-l) var(--lit-c) var(--hue)), oklch(calc(var(--lit-l) * var(--deep)) var(--lit-c) var(--hue)));
  }
</style>
