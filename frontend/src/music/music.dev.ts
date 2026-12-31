import type { Music } from "../types";

/** A landscape that stands for a photograph. */
export const photo = (i: number) =>
  `data:image/svg+xml,${encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 9"><rect width="16" height="9" fill="hsl(${(i * 67) % 360} 45% 62%)"/><circle cx="${3 + (i % 9)}" cy="3" r="1.3" fill="hsl(45 90% 85%)"/><path d="M0 9V6l4-2 4 3 3-2 5 3v1Z" fill="hsl(${(i * 67 + 40) % 360} 35% 30%)"/></svg>`,
  )}`;

/** ?music=1, paused, live, nocover or noremote: what a phone plays with AirPlay. */
export function played(kind: string | null): Music | null {
  if (kind === null) return null;
  const live = kind === "live";
  return {
    title: live ? "La matinale" : "Les nuits d’été au bord du canal", artist: live ? "Radio du port" : "Camille Astier", album: live ? "" : "Lumières basses",
    cover: kind === "nocover" ? "" : photo(4), playing: kind !== "paused", position: 73_000, at: Date.now(), length: live ? 0 : 221_000, remote: kind !== "noremote",
  };
}
