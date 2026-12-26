/** Width of an unfocused column, as a share of the screen. */
const restWidths = [1, 1, 0.34, 0.23, 0.18];
const restWidth = (count: number): number => restWidths[count] ?? 0.72 / count;

/**
 * Left edge of each column, as a share of the screen. Columns are full-screen
 * panels stacked like sliding doors, each covering the previous one from its
 * edge on: moving the focus then only takes a translation.
 */
export function edges(count: number, focused: number, open: boolean): number[] {
  const rest = restWidth(count);
  return Array.from({ length: count }, (_, i) => {
    // Slightly beyond the edge, or the shadow of the next door would show.
    if (open) return i <= focused ? 0 : 1.05;
    return i <= focused ? i * rest : 1 - (count - i) * rest;
  });
}

/** Distance kept from the sides of the screen, in 1080p pixels. */
const margin = 96;

/** Left padding of column i, in 1080p pixels. */
export const padding = (count: number, i: number): number =>
  i === 0 || count <= 2 ? margin : count === 3 ? 64 : 44;

/** Below this scale a name gets an ellipsis instead of shrinking further. */
const minScale = 0.25;
const restScale = 0.6;

export interface NameSize {
  scale: number;
  /** Room for the name before scaling, in 1080p pixels. */
  room: number;
}

/**
 * Sizes of the names at rest and of the focused one, given their full widths.
 * Names at rest share one scale: different sizes would read as a ranking.
 */
export function nameSizes(widths: number[], focused: number): NameSize[] {
  const count = widths.length;
  const rest = restWidth(count);
  const room = (i: number, share: number) =>
    share * 1920 - padding(count, i) - (i < count - 1 ? 24 : count > 4 ? padding(count, i) : margin);
  const shared = Math.max(minScale, Math.min(restScale, ...widths.map((w, i) => room(i, rest) / w)));
  return widths.map((width, i) => {
    const available = room(i, i === focused ? 1 - (count - 1) * rest : rest);
    const scale = i === focused ? Math.max(minScale, Math.min(1, available / width)) : shared;
    return { scale, room: available / scale };
  });
}
