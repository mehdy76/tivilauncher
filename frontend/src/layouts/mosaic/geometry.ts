import { fitHeight, fitWidth } from "../../scale.svelte";
import type { Direction } from "..";
import type { HomeView } from "../../types";

/** A tile, in columns and lines of the mosaic. */
export interface Box {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** What decides where the mosaic goes. */
export type Room = Pick<HomeView, "place" | "aside" | "over">;

const box = (x: number, y: number, w = 1, h = 1): Box => ({ x, y, w, h });

/** The first application is large, and the second one wide: they show their content. */
const apps = [box(0, 0, 2, 2), box(2, 0, 2), box(2, 1), box(3, 1), box(0, 2, 2), box(2, 2), box(3, 2)];

/** The best thing first, then blocks of four columns that repeat. */
const first = [box(0, 0, 2, 2), box(2, 0), box(3, 0, 1, 2), box(2, 1), box(0, 2), box(1, 2, 2), box(3, 2)];
const next = [box(0, 0, 2), box(0, 1), box(1, 1), box(0, 2), box(1, 2), box(2, 0, 1, 2), box(3, 0), box(3, 1), box(2, 2, 2)];

/** Something shows behind or in a corner: a single line, out of its way. */
export const inLine = ({ place, aside, over }: Room): boolean => over || place !== "" || aside !== "";

const line = (count: number): Box[] => Array.from({ length: count }, (_, i) => box(i, 0));

export const appBoxes = (count: number, room: Room): Box[] =>
  inLine(room) ? line(count) : Array.from({ length: count }, (_, i) => apps[i] ?? box(4 + Math.floor((i - apps.length) / 3), (i - apps.length) % 3));

export function choiceBoxes(count: number, room: Room): Box[] {
  if (inLine(room)) return line(count);
  return Array.from({ length: count }, (_, i) => {
    if (i < first.length) return first[i]!;
    const at = i - first.length;
    const { x, ...rest } = next[at % next.length]!;
    return { ...rest, x: x + 4 * (1 + Math.floor(at / next.length)) };
  });
}

/** In pixels of the 1080p page. */
export const side = 96;
export const gap = 24;
export const wide = 400;
const top = 178;
const lineHeight = 266;

/** Three lines fill the screen, also when everything is drawn smaller. */
export const high = (room: Room): number => (inLine(room) ? lineHeight : Math.floor((fitHeight() - 54 - top - 2 * gap) / 3));

/** Under the clock, or at the bottom to let the video show. */
export const topOf = (room: Room): number => (inLine(room) && room.place !== "raised" ? fitHeight() - 54 - lineHeight : top);

/** How many columns the focused tile moves the mosaic by. The next one shows its edge. */
export function columnShift(boxes: Box[], focused: number): number {
  const at = boxes[focused];
  if (!at) return 0;
  const columns = Math.floor((fitWidth() - side - gap) / (wide + gap));
  const end = Math.max(...boxes.map(({ x, w }) => x + w));
  return Math.max(0, Math.min(at.x + at.w - columns, end - columns));
}

/** The closest tile in that direction, or the same one. */
export function moveAmong(boxes: Box[], focused: number, direction: Direction): number {
  const from = boxes[focused];
  if (!from) return focused;
  const upright = direction === "up" || direction === "down";
  const forward = direction === "right" || direction === "down";
  let best = focused;
  let score = Infinity;
  boxes.forEach((to, i) => {
    const [a, b] = forward ? [from, to] : [to, from];
    const apart = upright ? b.y - a.y - a.h : b.x - a.x - a.w;
    const shared = upright
      ? Math.min(from.x + from.w, to.x + to.w) - Math.max(from.x, to.x)
      : Math.min(from.y + from.h, to.y + to.h) - Math.max(from.y, to.y);
    if (i === focused || apart < 0 || shared <= 0) return;
    const far = apart * 10 + Math.abs(upright ? to.x - from.x : to.y - from.y);
    if (far < score) [best, score] = [i, far];
  });
  return best;
}
