/** More columns than this are never shown at once: their names would not fit. */
const shown = 5;

/** What shows of the next columns on each side, as a share of the screen: 48 pixels. */
const strip = 0.025;

/** Width of an unfocused column, as a share of the screen. */
const restWidths = [1, 1, 0.34, 0.23, 0.18, 0.144];
const restWidth = (count: number): number => restWidths[count] ?? 0.135;

export interface Range {
  /** The first column shown, and the one after the last. */
  start: number;
  end: number;
}

/** The columns that show, the focused one in the middle except near both ends. */
export function range(count: number, focused: number): Range {
  const start = Math.max(0, Math.min(focused - Math.floor(shown / 2), count - shown));
  return { start, end: Math.min(count, start + shown) };
}

/**
 * Left edge of each column, as a share of the screen. Columns are full-screen
 * panels stacked like sliding doors, each covering the previous one from its
 * edge on: moving the focus then only takes a translation.
 */
export function edges(count: number, focused: number, open: boolean): number[] {
  const rest = restWidth(count);
  const { start, end } = range(count, focused);
  const left = start > 0 ? strip : 0;
  const right = end < count ? 1 - strip : 1;
  return Array.from({ length: count }, (_, i) => {
    // Slightly beyond the edge, or the shadow of the next door would show.
    if (open) return i <= focused ? 0 : 1.05;
    if (i < start) return 0;
    if (i >= end) return i === end ? right : 1.05;
    return i <= focused ? left + (i - start) * rest : right - (end - i) * rest;
  });
}

/** Distance kept from the sides of the screen, in 1080p pixels. */
export const margin = 96;

/** Left padding of column i, in 1080p pixels. */
export const padding = (count: number, i: number): number =>
  count > 4 ? 44 : i === 0 || count <= 2 ? margin : count === 3 ? 64 : 44;

/** How far the words of column i move when it has the focus: to the margin, when on the left. */
export const inset = (count: number, i: number): number => (i === 0 ? margin - padding(count, i) : 0);

/** Below these scales a name gets an ellipsis instead of shrinking further. At rest, the
    longest name of the built-in applications still fits, in the widest of the themes. */
const minScale = 0.215;
const minFocused = 0.4;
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
export function nameSizes(widths: number[], focused: number, page = 1920): NameSize[] {
  const count = widths.length;
  const rest = restWidth(count);
  const { start, end } = range(count, focused);
  const strips = (Number(start > 0) + Number(end < count)) * strip;
  const room = (i: number, share: number) =>
    share * page - padding(count, i) - (i < count - 1 || count > 4 ? 24 : margin);
  const shared = Math.max(minScale, Math.min(restScale, ...widths.map((w, i) => room(i, rest) / w)));
  return widths.map((width, i) => {
    const wide = 1 - strips - (end - start - 1) * rest;
    const available = i === focused ? room(i, wide) - inset(count, i) : room(i, rest);
    const scale = i === focused ? Math.max(minFocused, Math.min(1, available / width)) : shared;
    return { scale, room: available / scale };
  });
}
