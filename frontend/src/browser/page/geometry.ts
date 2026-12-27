import type { Direction } from "../../layouts";

export interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

const right = (box: Box) => box.x + box.width;
const bottom = (box: Box) => box.y + box.height;

/** Boxes of one line often overlap a little. */
const slack = 4;

/** How far apart two lengths are, 0 when they face each other. */
const between = (a: number, aEnd: number, b: number, bEnd: number) => Math.max(0, b - aEnd, a - bEnd);

/**
 * How far a box is for a direction, the lowest being the best, or undefined when it is
 * not that way.
 */
export function distance(from: Box, to: Box, direction: Direction): number | undefined {
  const vertical = direction === "up" || direction === "down";
  let ahead: number;
  let further: number; // whether the box really is beyond, and not only its edge
  switch (direction) {
    case "down":
      ahead = to.y - bottom(from);
      further = bottom(to) - bottom(from);
      break;
    case "up":
      ahead = from.y - bottom(to);
      further = from.y - to.y;
      break;
    case "right":
      ahead = to.x - right(from);
      further = right(to) - right(from);
      break;
    default:
      ahead = from.x - right(to);
      further = from.x - to.x;
  }
  const size = vertical ? Math.min(from.height, to.height) : Math.min(from.width, to.width);
  if (further <= 1 || ahead < -Math.max(slack, size / 2)) return undefined;
  const aside = vertical ? between(from.x, right(from), to.x, right(to)) : between(from.y, bottom(from), to.y, bottom(to));
  // Left and right stay on the line.
  if (!vertical && aside > Math.max(from.height, 24)) return undefined;
  const centers = vertical
    ? Math.abs(from.x + from.width / 2 - to.x - to.width / 2)
    : Math.abs(from.y + from.height / 2 - to.y - to.height / 2);
  return Math.max(0, ahead) + aside * (vertical ? 1.5 : 4) + Math.min(centers, 400) * 0.08;
}

/** The boxes that way, the best first. */
export function rank<T extends { box: Box }>(from: Box, candidates: T[], direction: Direction): T[] {
  return candidates
    .map((candidate) => ({ candidate, far: distance(from, candidate.box, direction) }))
    .filter((entry): entry is { candidate: T; far: number } => entry.far !== undefined)
    .sort((a, b) => a.far - b.far)
    .map(({ candidate }) => candidate);
}

/** The part of a box inside another, or its nearest edge when it is outside. */
export function clip(box: Box, area: Box): Box {
  const x = Math.min(Math.max(box.x, area.x), right(area));
  const y = Math.min(Math.max(box.y, area.y), bottom(area));
  return {
    x,
    y,
    width: Math.max(0, Math.min(right(box), right(area)) - x),
    height: Math.max(0, Math.min(bottom(box), bottom(area)) - y),
  };
}

/** Where to look from when nothing had the focus: the side that one comes from. */
export function side(area: Box, direction: Direction): Box {
  switch (direction) {
    case "down":
      return { x: area.x, y: area.y - 1, width: area.width, height: 0 };
    case "up":
      return { x: area.x, y: bottom(area) + 1, width: area.width, height: 0 };
    case "right":
      return { x: area.x - 1, y: area.y, width: 0, height: area.height };
    default:
      return { x: right(area) + 1, y: area.y, width: 0, height: area.height };
  }
}

/** Keeps what has the focus away from the edges, and from the bars that stick to them. */
export function centring(box: Box, height: number): number {
  const top = height * 0.24;
  const low = height * 0.74;
  if (box.y >= top && bottom(box) <= low) return 0;
  if (box.y < top || box.height > low - top) return box.y - top;
  return bottom(box) - low;
}
