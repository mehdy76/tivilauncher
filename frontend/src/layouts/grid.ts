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
