// Drawn photos for "npm run dev": no real one is ever read.
// ?screen=photos&photos=unconfigured (or scanning, unreachable, empty, or a number in the first album)
import type { Album, Photo, Snapshot } from "../types";

const names = ["Été 2026 / Bretagne", "Anniversaire de Lina", "Montagne", "Jardin", "Noël 2025", "Lisbonne", "Vieilles photos / Scans", "Chat", "Vélo", "Mariage"];

/** A landscape, or a portrait, with its number. */
function drawn(n: number): string {
  const [w, h] = n % 5 === 3 ? [600, 800] : [800, 600];
  const hue = (n * 47) % 360;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" preserveAspectRatio="xMidYMid slice">
<path fill="hsl(${hue} 55% 68%)" d="M0 0h${w}v${h}H0z"/><circle cx="${w * 0.72}" cy="${h * 0.28}" r="${h * 0.11}" fill="hsl(${(hue + 40) % 360} 85% 82%)"/>
<path fill="hsl(${(hue + 150) % 360} 35% 40%)" d="M0 ${h * 0.75} ${w * 0.3} ${h * 0.42} ${w * 0.6} ${h * 0.74} ${w * 0.8} ${h * 0.58} ${w} ${h * 0.7}V${h}H0Z"/>
<text x="40" y="${h - 40}" font-family="sans-serif" font-size="64" fill="#fff">${n + 1}</text></svg>`;
  return `data:image/svg+xml,${encodeURIComponent(svg)}`;
}

export function simulatedPhotos(wanted: string): { state: Snapshot["photos"]; albums: () => Album[]; list: (album: string) => Photo[] } {
  const first = Number(wanted) || 64;
  const status = (Number(wanted) || !wanted ? "ready" : wanted) as Snapshot["photos"]["status"];
  const counts = names.map((_, i) => (i ? 40 - i * 3 : first));
  const list = (album: string): Photo[] => {
    const i = Number(album);
    return Array.from({ length: counts[i] ?? 0 }, (_, n) => ({
      id: drawn(n + i * 7),
      taken: `2026-0${1 + (i % 9)}-1${n % 10}T12:00:00`,
    }));
  };
  const albums = () => names.map((name, i) => ({ id: String(i), name, count: counts[i]!, cover: drawn(i * 7 + 2) }));
  const ready = status === "ready";
  return {
    state: {
      status,
      revision: 1,
      count: ready ? counts.reduce((a, b) => a + b) : 0,
      skipped: ready ? 3 : 0,
      busy: status === "scanning",
      sample: ready ? Array.from({ length: 12 }, (_, n) => drawn(n * 3)) : [],
    },
    albums: ready ? albums : () => [],
    list: ready ? list : () => [],
  };
}
