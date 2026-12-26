import type { Direction } from "../layouts";

/** Enough for an address. The last row holds the two actions, half a row each. */
export const keyRows = ["1234567890", "abcdefghij", "klmnopqrst", "uvwxyz.-:/"].map((row) => [...row]);
export const keyColumns = 10;
const actionRow = keyRows.length;

export interface KeyPlace {
  row: number;
  column: number;
}

export function moveKey({ row, column }: KeyPlace, direction: Direction): KeyPlace {
  switch (direction) {
    case "up":
      return { row: Math.max(0, row - 1), column };
    case "down":
      return { row: Math.min(actionRow, row + 1), column };
    default: {
      const by = (direction === "left" ? -1 : 1) * (row === actionRow ? keyColumns / 2 : 1);
      const next = column + by;
      return { row, column: next < 0 || next >= keyColumns ? column : next };
    }
  }
}

/** What OK does there: a character, or one of the actions. */
export function keyAt({ row, column }: KeyPlace): string {
  return keyRows[row]?.[column] ?? (column < keyColumns / 2 ? "delete" : "done");
}
