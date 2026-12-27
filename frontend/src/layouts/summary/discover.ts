import type { DiscoverLayout, Row } from "../../screens/discover";
import { moveInGrid } from "../grid";

/** Tall pictures, when all of the row have one. */
export const isTall = ({ shape, choices }: Pick<Row, "shape" | "choices">): boolean => shape === "wide" && choices.every(({ tile }) => tile.poster);

export const columnsOf = (row: Pick<Row, "shape" | "choices">): number => (row.shape === "lines" ? 1 : row.shape === "links" ? 2 : isTall(row) ? 4 : 3);

/** The first picture of the best things is above the others, and as wide as all of them. */
function moveInHero(index: number, count: number, direction: "left" | "right" | "up" | "down"): number {
  if (index === 0) return direction === "down" && count > 1 ? 1 : 0;
  if (direction === "up") return 0;
  if (direction === "down") return index;
  return Math.max(1, Math.min(count - 1, index + (direction === "right" ? 1 : -1)));
}

/** The names of the rows on the left, and the choices of one on the right. */
export const summaryDiscover: DiscoverLayout = {
  lists: true,
  arrange: (rows) => rows,
  move: (rows, at, direction) => {
    const row = rows[at.row]!;
    if (!at.inside) {
      if (direction === "right") return { ...at, inside: true };
      if (direction === "up" && at.row === 0) return "tabs";
      const to = moveInGrid(at.row, rows.length, 1, direction);
      return { ...at, row: to };
    }
    const index = row.shape === "hero"
      ? moveInHero(at.index, row.choices.length, direction)
      : moveInGrid(at.index, row.choices.length, columnsOf(row), direction);
    if (index !== at.index) return { ...at, index };
    return direction === "left" ? { ...at, inside: false } : direction === "up" ? "tabs" : direction === "right" ? "apps" : at;
  },
};
