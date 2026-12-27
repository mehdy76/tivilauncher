import type { BarAction, EndAction } from "./session.svelte";

// Stroked on a 24 x 24 grid.
export const pauseIcon = "M8.5 5v14 M15.5 5v14";
export const barIcons: Record<BarAction, string> = {
  previous: "M18.5 6v12L9 12Z M5.5 6v12",
  play: "M8 5.5v13l10.5-6.5Z",
  next: "M5.5 6v12L15 12Z M18.5 6v12",
  audio: "M4 10v4h3l5 4.5v-13L7 10Z M15.5 9.5a4 4 0 0 1 0 5 M18.5 7a8 8 0 0 1 0 10",
  subtitles: "M3 5h18v14H3Z M7 11h4 M14 11h3 M7 15h7 M17 15h0",
  options: "M4 7h9 M19 7h1 M4 17h1 M11 17h9 M16 4.5v5 M8 14.5v5",
  restart: "M5 12a7 7 0 1 0 2.200-5.100L5 9 M5 4.5V9h4.5",
};
export const endIcons: Record<EndAction, string> = { next: barIcons.next, again: barIcons.restart, back: "M6 6l12 12 M18 6 6 18" };
