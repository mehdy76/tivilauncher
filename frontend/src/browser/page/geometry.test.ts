import { expect, test } from "vitest";
import { centring, clip, distance, rank, side, type Box } from "./geometry";

const box = (x: number, y: number, width = 100, height = 40): Box => ({ x, y, width, height });
const names = (from: Box, boxes: Record<string, Box>, direction: "up" | "down" | "left" | "right") =>
  rank(from, Object.entries(boxes).map(([name, b]) => ({ name, box: b })), direction).map(({ name }) => name);

test("the nearest box facing the present one comes first", () => {
  const grid = { a: box(0, 0), b: box(120, 0), c: box(0, 60), d: box(120, 60), far: box(0, 600) };
  expect(names(grid.a, grid, "right")[0]).toBe("b");
  expect(names(grid.a, grid, "down")[0]).toBe("c");
  expect(names(grid.d, grid, "up")[0]).toBe("b");
  expect(names(grid.d, grid, "left")[0]).toBe("c");
});

test("left and right stay on the line", () => {
  expect(distance(box(0, 0), box(200, 300), "right")).toBeUndefined();
});

test("lines of text overlap a little", () => {
  expect(distance(box(0, 0, 60, 22), box(10, 19, 60, 22), "down")).toBeDefined();
  expect(distance(box(0, 0, 60, 22), box(70, 1, 60, 22), "down")).toBeUndefined();
});

test("a wide box below is not aside", () => {
  expect(names(box(900, 0), { wide: box(0, 50, 1200), narrow: box(500, 45) }, "down")[0]).toBe("wide");
});

test("what is off the screen counts from its edge", () => {
  const area = { x: 0, y: 0, width: 1280, height: 720 };
  expect(clip(box(10, -300), area)).toEqual({ x: 10, y: 0, width: 100, height: 0 });
  expect(clip(box(10, 10), area)).toEqual(box(10, 10));
  expect(names(side(area, "up"), { top: box(0, 0), low: box(0, 600) }, "up")[0]).toBe("low");
});

test("the focus stays in the middle", () => {
  expect(centring(box(0, 300), 720)).toBe(0);
  expect(centring(box(0, 700), 720)).toBeGreaterThan(0);
  expect(centring(box(0, 20), 720)).toBeLessThan(0);
});
