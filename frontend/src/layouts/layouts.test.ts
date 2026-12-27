import { afterEach, describe, expect, test } from "vitest";
import { applyScale, fitHeight, scales } from "../scale.svelte";
import type { Choice, Row, RowId, Spot } from "../screens/discover";
import type { Direction } from ".";
import { mix, mosaicDiscover } from "./mosaic/discover";
import { appBoxes, choiceBoxes, columnShift, gap, high, moveAmong, topOf, type Box, type Room } from "./mosaic/geometry";
import { summaryDiscover } from "./summary/discover";
import { itemHeight, listScroll, space } from "./summary/geometry";

afterEach(() => applyScale());

const free: Room = { place: "", aside: "", over: false };
const arrows: Direction[] = ["left", "right", "up", "down"];

const choice = (id: string, poster?: string): Choice => ({
  id, tile: { id, name: id, title: "", details: "", image: "", progress: 0, ...(poster ? { poster } : {}) },
  act: { kind: "item", id }, screen: "jellyfin", hue: 1, ok: "", hold: "",
});
const row = (id: RowId, shape: Row["shape"], choices: Choice[]): Row => ({ id, title: `${id}, at length`, short: id, shape, choices });
const some = (name: string, count: number, poster?: string) => Array.from({ length: count }, (_, i) => choice(`${name}${i}`, poster));

describe("mosaic", () => {
  const counts = Array.from({ length: 25 }, (_, i) => i + 1);
  const boards: [string, (count: number, room: Room) => Box[]][] = [["applications", appBoxes], ["choices", choiceBoxes]];

  describe.each(boards)("%s", (_, boxesOf) => {
    test("no tile covers another, nor leaves the three lines", () => {
      const cells = boxesOf(25, free).flatMap(({ x, y, w, h }) => Array.from({ length: w * h }, (_, i) => `${x + (i % w)},${y + Math.floor(i / w)}`));
      expect(new Set(cells).size).toBe(cells.length);
      expect(boxesOf(25, free).every(({ y, h }) => y + h <= 3)).toBe(true);
    });

    test.each(counts)("every one of %i can be reached from the first, and it from them", (count) => {
      const boxes = boxesOf(count, free);
      const reach = (start: number) => {
        const seen = new Set([start]);
        for (const from of seen) for (const arrow of arrows) seen.add(moveAmong(boxes, from, arrow));
        return seen;
      };
      for (let i = 0; i < count; i++) expect(reach(i).size).toBe(count);
    });
  });

  test("the focused tile is on the screen, and the first ones stay when all fit", () => {
    const boxes = choiceBoxes(25, free);
    boxes.forEach(({ x, w }, i) => {
      const shift = columnShift(boxes, i);
      expect(x).toBeGreaterThanOrEqual(shift);
      expect(x + w - shift).toBeLessThanOrEqual(4);
    });
    expect(columnShift(choiceBoxes(7, free), 6)).toBe(0);
    expect(columnShift([], 0)).toBe(0);
  });

  test.each(scales)("at %i%, the lines end on the screen", (scale) => {
    applyScale(scale);
    expect(topOf(free) + 3 * high(free) + 2 * gap).toBeLessThanOrEqual(fitHeight() - 54);
  });

  test("one line leaves its place to what plays", () => {
    expect(appBoxes(4, { ...free, over: true })).toEqual([0, 1, 2, 3].map((x) => ({ x, y: 0, w: 1, h: 1 })));
    expect(topOf({ ...free, aside: "right" })).toBeGreaterThan(500);
    expect(topOf({ ...free, place: "raised" })).toBe(178);
  });

  test("mixes the rows, without the same thing twice", () => {
    const hero = { ...choice("resume:a0"), act: { kind: "item", id: "a0" } as const, kicker: "Now" };
    const rows = [row("hero", "hero", [hero]), row("resume", "wide", some("a", 2)), row("live", "wide", some("b", 2)), row("connect", "links", some("c", 1))];
    expect(mix(rows).map(({ act }) => "id" in act && act.id)).toEqual(["a0", "b0", "a1", "b1", "c0"]);
    expect(mix(rows).map(({ kicker }) => kicker)).toEqual(["Now", "live", "resume", "live", "connect"]);
    expect(mosaicDiscover.arrange([])).toEqual([]);
    expect(mix([row("live", "wide", some("a", 60))])).toHaveLength(25);
  });

  test("tall pictures go to the tall tiles", () => {
    const mixed = mix([row("live", "wide", some("a", 5)), row("latest", "wide", some("p", 1, "tall"))]);
    expect(choiceBoxes(6, free)[2]).toMatchObject({ w: 1, h: 2 });
    expect(mixed[2]!.tile.poster).toBe("tall");
  });

  test("Up leads to the tabs and Right past the end to the applications", () => {
    const rows = mosaicDiscover.arrange([row("live", "wide", some("a", 7))]);
    const at = (index: number): Spot => ({ row: 0, index, inside: false });
    expect(mosaicDiscover.move(rows, at(0), "up", free)).toBe("tabs");
    expect(mosaicDiscover.move(rows, at(6), "right", free)).toBe("apps");
    expect(mosaicDiscover.move(rows, at(0), "left", free)).toEqual(at(0));
    expect(mosaicDiscover.move(rows, at(0), "down", free)).toEqual(at(4));
  });
});

describe("contents", () => {
  const rows = [row("hero", "hero", some("h", 3)), row("live", "wide", some("a", 7)), row("news", "lines", some("n", 3)), row("latest", "wide", some("p", 5, "tall"))];
  const go = (at: Spot, ...path: Direction[]) => path.reduce<Spot | "tabs" | "apps">((spot, arrow) => (typeof spot === "string" ? spot : summaryDiscover.move(rows, spot, arrow, free)), at);
  const list = (at: number): Spot => ({ row: at, index: 0, inside: false });
  const inside = (at: number, index = 0): Spot => ({ row: at, index, inside: true });

  test("the list goes up to the tabs, and Right enters", () => {
    expect(go(list(0), "up")).toBe("tabs");
    expect(go(list(0), "down", "down")).toEqual(list(2));
    expect(go(list(3), "down")).toEqual(list(3));
    expect(go(list(1), "left")).toEqual(list(1));
    expect(go(list(1), "right")).toEqual(inside(1));
  });

  test("the content is a grid, and Left returns to the list", () => {
    expect(go(inside(1), "down", "right")).toEqual(inside(1, 4));
    expect(go(inside(1, 4), "left", "left")).toEqual({ ...inside(1, 3), inside: false });
    expect(go(inside(1, 2), "right")).toBe("apps");
    expect(go(inside(1), "up")).toBe("tabs");
    expect(go(inside(2), "down", "down", "down")).toEqual(inside(2, 2));
    expect(go(inside(3), "right", "right", "right")).toEqual(inside(3, 3));
  });

  test("the best thing is above the others", () => {
    expect(go(inside(0), "down")).toEqual(inside(0, 1));
    expect(go(inside(0), "down", "right")).toEqual(inside(0, 2));
    expect(go(inside(0, 2), "up")).toEqual(inside(0));
    expect(go(inside(0), "right")).toBe("apps");
    expect(go(inside(0, 1), "left")).toEqual({ ...inside(0, 1), inside: false });
  });

  test.each(scales)("at %i%, the focused name is in sight", (scale) => {
    applyScale(scale);
    for (const room of [free, { ...free, aside: "right" as const }, { ...free, place: "raised" as const }]) {
      const { height } = space(room);
      for (let i = 0; i < 24; i++) {
        const { shift, below } = listScroll(24, i, itemHeight, height);
        expect(i * itemHeight).toBeGreaterThanOrEqual(shift);
        expect((i + 1) * itemHeight - shift).toBeLessThanOrEqual(height);
        if (i === 23) expect(below).toBe(false);
      }
    }
  });
});
