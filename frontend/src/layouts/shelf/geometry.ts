/** How far a row moves to the left for the focused tile to be in the middle, as far as
    there is something more on that side. A row that fits does not move. */
export const rowShift = (left: number, width: number, total: number, room: number): number =>
  Math.max(0, Math.min(left + width / 2 - room / 2, total - room));
