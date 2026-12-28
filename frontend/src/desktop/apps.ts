import type { AppEntry } from "./backend";

/** The name that a program most likely wants, from its path. */
export function nameOf(path: string): string {
  const file = path.slice(Math.max(path.lastIndexOf("\\"), path.lastIndexOf("/")) + 1).replace(/\.exe$/i, "");
  return file.charAt(0).toUpperCase() + file.slice(1);
}

/** An entry for a chosen program, unlike those that exist. */
export function newApp(path: string, apps: AppEntry[]): AppEntry {
  const name = nameOf(path);
  const base =
    name
      .normalize("NFD")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .slice(0, 24)
      .replace(/^-+|-+$/g, "") || "app";
  let id = base;
  for (let n = 2; apps.some((app) => app.id === id); n++) id = `${base}-${n}`;
  return { id, name, exe: path, args: "", view: "", url: "", source: "", icon: "", hue: freeHue(apps), hidden: false };
}

/** The middle of the widest gap between the colours in use. */
export function freeHue(apps: AppEntry[]): number {
  const used = apps.map(({ hue }) => hue).sort((a, b) => a - b);
  let best = { gap: 0, hue: 200 };
  used.forEach((hue, i) => {
    const gap = (used[i + 1] ?? used[0]! + 360) - hue;
    if (gap > best.gap) best = { gap, hue: Math.round(hue + gap / 2) % 360 };
  });
  return best.hue;
}

export function moved<T>(list: T[], from: number, by: 1 | -1): T[] {
  const next = [...list];
  next.splice(from + by, 0, ...next.splice(from, 1));
  return next;
}
