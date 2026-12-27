import { fitWidth, pageWidth, panelRoom } from "../scale.svelte";

/** A row of pictures with its names and the gap under it, in 1080p pixels. Those of two are larger. */
export const pitchOf = (columns: number): number => (columns === 2 ? 276 : 234);
const gap = 12;

/** How the rows of pictures move in a window of that height. The next row stays in sight. */
export function pictureScroll(count: number, columns: number, focused: number, height: number): { shift: number; below: boolean } {
  const pitch = pitchOf(columns);
  const rows = Math.ceil(count / columns);
  const shown = Math.min(rows, Math.floor(focused / columns) + 2);
  const shift = Math.max(0, shown * pitch - gap - height);
  return { shift, below: rows * pitch - gap - shift > height };
}

/** The height left for them in the panel, with a help under them or not. They never get larger: see .fits in app.css. */
export const pictureRoom = (help: boolean): number => windowHeight(help) * (fitWidth() / pageWidth());

/** The same in the units of the panel. */
export const windowHeight = (help: boolean): number => panelRoom() + (help ? 0 : 90);
