<script lang="ts">
  import type { Condition } from "./types";

  let { condition, day = true }: { condition: Condition; day?: boolean } = $props();

  // Stroked on a 24 x 24 grid.
  const sun = "M12 7.500a4.500 4.500 0 1 0 0 9 4.500 4.500 0 0 0 0-9Z M12 2v2 M12 20v2 M2 12h2 M20 12h2 M4.900 4.900l1.400 1.400 M17.700 17.700l1.400 1.400 M19.100 4.900l-1.400 1.400 M6.300 17.700l-1.400 1.400";
  const moon = "M20 14.500A8.500 8.500 0 1 1 9.500 4 7 7 0 0 0 20 14.500Z";
  const cloud = "M7 19a4.500 4.500 0 1 1 1-8.900 5.500 5.500 0 0 1 10.400 1.500A3.700 3.700 0 0 1 17.800 19Z";
  const high = "M7 15a4.500 4.500 0 1 1 1-8.900 5.500 5.500 0 0 1 10.400 1.500A3.700 3.700 0 0 1 17.800 15Z";
  const paths = $derived<Record<Condition, string>>({
    unknown: cloud,
    clear: day ? sun : moon,
    "partly-cloudy": `${cloud} ${day ? "M15.500 3v1.500 M21.500 9H20 M19.800 4.700l-1.100 1.100" : "M17 3a4 4 0 0 0 4.500 5"}`,
    cloudy: cloud,
    fog: "M4 8h16 M6 12h14 M4 16h13 M8 20h10",
    drizzle: `${high} M9 18.500v1 M14 18.500v1`,
    rain: `${high} M8 18l-1 3 M12.500 18l-1 3 M17 18l-1 3`,
    "freezing-rain": `${high} M8 18l-1 3 M14 18v3.500 M12.500 19l3 1.700 M15.500 19l-3 1.700`,
    snow: `${high} M8.500 18v3.500 M7 19l3 1.700 M10 19l-3 1.700 M15.500 18v3.500 M14 19l3 1.700 M17 19l-3 1.700`,
    showers: `${high} M9 18l-1 3 M15 18l-1 3`,
    "snow-showers": `${high} M8 18l-1 3 M14.500 18v3.500 M13 19l3 1.700 M16 19l-3 1.700`,
    thunderstorm: `${high} M13 12.500l-3 4.500h4l-3 4.500`,
  });
</script>

<svg viewBox="0 0 24 24" aria-hidden="true"><path d={paths[condition] ?? cloud} /></svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 100%;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.7;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
