<script lang="ts">
  type Sign = "playing" | "paused" | "corner" | "sound" | "mute" | "home";

  let { sign, label = "" }: { sign: Sign; /** Unless a text says it already. */ label?: string } = $props();

  // Stroked on a 24 x 24 grid; the second path is filled too.
  const icons: Record<Sign, [string, string]> = {
    playing: ["", "M8 5.5v13l10.5-6.5Z"],
    paused: ["", "M7 5.5h3v13H7ZM14 5.5h3v13h-3Z"],
    corner: ["M3 5h18v14H3Z", "M13 12.5h4.5v3H13Z"],
    sound: ["M15.5 9a4.5 4.5 0 0 1 0 6M18.5 6.5a8 8 0 0 1 0 11", "M4 9.5v5h3.5l4.5 4v-13l-4.5 4Z"],
    mute: ["M16 9.5l5 5M21 9.5l-5 5", "M4 9.5v5h3.5l4.5 4v-13l-4.5 4Z"],
    home: ["m4 11 8-7 8 7v9H4Z", ""],
  };
</script>

<svg viewBox="0 0 24 24" role="img" aria-label={label} aria-hidden={!label}>
  <path d={icons[sign][0]} />
  <path class="full" d={icons[sign][1]} />
</svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 100%;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .full {
    fill: currentColor;
    stroke-width: 1;
  }
</style>
