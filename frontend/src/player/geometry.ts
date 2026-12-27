import type { Corner, Layout } from "./settings";

/** As fractions of the screen. */
export interface Rect {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** Of a stream. */
export interface Place extends Rect {
  /** Covered by the main one, and playing. */
  behind?: true;
}

export interface Arrangement {
  layout: Layout;
  corner: Corner;
  /** Nothing may be over the main stream: it shows an advertisement, or starts. */
  clear: boolean;
  /** The chat is next to the video. */
  beside: boolean;
  /** Those that have not played yet: their advertisement is never hidden. */
  starting?: readonly number[];
  /** Of the screen, in CSS pixels. */
  screen: { width: number; height: number };
}

/** Of the screen, for the chat next to the video: 460 pixels at 1080p. */
export const chatColumn = 460 / 1920;
/** Twitch does not play in less than 400 x 300 CSS pixels: this wide, in 16/9. */
const smallest = 534;
const lowest = 300;
const cornerWidth = 0.28;
const sideWidth = 0.3;
const margin = { x: 0.025, y: 0.045 };
const gap = 0.012;

export function overlap(a: Rect, b: Rect): boolean {
  return a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;
}

/** The ring that tells the keys, in pixels of the 1080p page. */
const ring = { size: 288, x: 48, y: 30 };

/** At the bottom right of the main stream, beside what else is there: another stream may show an advertisement. */
export function ringPlace(main: Rect, others: readonly Rect[]): Rect {
  const [width, height] = [ring.size / 1920, ring.size / 1080];
  const at = (right: number): Rect => ({ x: right - ring.x / 1920 - width, y: main.y + main.height - ring.y / 1080 - height, width, height });
  const usual = at(main.x + main.width);
  let place = usual;
  for (const other of others.toSorted((a, b) => b.x - a.x)) if (overlap(place, other)) place = at(other.x);
  return place.x < 0 ? usual : place;
}

/**
 * Where each stream goes. A stream that moves goes on playing, one that starts again
 * shows its advertisement again: nothing here ever restarts one.
 */
export function arrange(ids: readonly number[], main: number, options: Arrangement): Map<number, Place> {
  const { screen, beside } = options;
  const area = beside ? 1 - chatColumn : 1;
  const tall = (width: number) => (width * screen.width * 9) / 16 / screen.height;
  const least = smallest / screen.width;
  const places = new Map<number, Place>();
  const others = ids.filter((id) => id !== main);
  if (others.length === 0) {
    if (ids.length > 0) places.set(main, { x: 0, y: 0, width: area, height: 1 });
    return places;
  }

  if (options.layout === "full") {
    const seen = ids.filter((id) => id === main || options.starting?.includes(id));
    const shown = arrange(seen, main, { ...options, layout: "corner" });
    for (const id of ids) places.set(id, shown.get(id) ?? { ...shown.get(main)!, behind: true });
    return places;
  }

  const grid = () => {
    const columns = 2;
    const rows = Math.ceil(ids.length / columns);
    const width = area / columns;
    const height = Math.min(1 / rows, tall(width));
    const top = (1 - rows * height) / 2;
    ids.forEach((id, i) => {
      const row = Math.floor(i / columns);
      // A lonely last one is in the middle.
      const alone = i === ids.length - 1 && i % columns === 0;
      places.set(id, { x: alone ? (area - width) / 2 : (i % columns) * width, y: top + row * height, width, height });
    });
    return places;
  };
  if (options.layout === "grid") return grid();

  const small = Math.max(cornerWidth, least);
  const step = tall(small) + gap;
  const fits = others.length * step - gap + 2 * margin.y <= 1;
  if (options.layout === "corner" && !options.clear && fits) {
    places.set(main, { x: 0, y: 0, width: area, height: 1 });
    const [vertical, horizontal] = options.corner.split("-");
    const x = horizontal === "left" ? margin.x : area - margin.x - small;
    others.forEach((id, i) => {
      const y = vertical === "top" ? margin.y + i * step : 1 - margin.y - tall(small) - i * step;
      places.set(id, { x, y, width: small, height: tall(small) });
    });
    return places;
  }

  // Three of them must fit in the height.
  const side = Math.max(sideWidth * area, least);
  const height = Math.min(tall(side), 1 / others.length);
  if (height * screen.height < lowest) return grid(); // a small screen, or large pixels
  const width = area - side;
  places.set(main, { x: 0, y: (1 - Math.min(tall(width), 1)) / 2, width, height: Math.min(tall(width), 1) });
  const top = (1 - others.length * height) / 2;
  others.forEach((id, i) => places.set(id, { x: width, y: top + i * height, width: side, height }));
  return places;
}
