import type { Direction } from ".";

/** Through rows of a given length, ending with a possibly shorter one. */
export function moveInGrid(focused: number, count: number, columns: number, direction: Direction): number {
  const column = focused % columns;
  switch (direction) {
    case "left":
      return column > 0 ? focused - 1 : focused;
    case "right":
      return column < columns - 1 && focused < count - 1 ? focused + 1 : focused;
    case "up":
      return focused >= columns ? focused - columns : focused;
    case "down":
      // The last row may have nothing right below.
      return focused - column + columns < count ? Math.min(focused + columns, count - 1) : focused;
  }
}

/** Left and right through a single line, stopping at both ends. */
export function moveInRow(focused: number, count: number, direction: Direction): number {
  const step = direction === "left" ? -1 : direction === "right" ? 1 : 0;
  return Math.max(0, Math.min(count - 1, focused + step));
}

/** Lists change by themselves: the focus stays on an entry, not on a place. */
export interface Place {
  id: string;
  index: number;
}

/** Where that entry is now, or else what took its place. */
export function locate(ids: string[], place: Place): number {
  const index = ids.indexOf(place.id);
  return index >= 0 ? index : Math.max(0, Math.min(place.index, ids.length - 1));
}
