import { describe, expect, test } from "vitest";
import { advance, pressedKeys, type Held, type PadKey, type PadReading } from "./gamepad";

const pad = (down: number[] = [], axes = [0, 0]): PadReading => ({
  buttons: Array.from({ length: 17 }, (_, i) => ({ pressed: down.includes(i) })),
  axes,
});
const keys = (...pads: (PadReading | null)[]) => [...pressedKeys(pads)];

describe("controller", () => {
  test("buttons and directional pad, of all controllers", () => {
    expect(keys(pad([0, 1]), null, pad([14]))).toEqual(["Enter", "Escape", "ArrowLeft"]);
    expect(keys(pad([2, 4, 5, 6, 7, 9]))).toEqual(["Erase", "PreviousTab", "NextTab", "PageUp", "PageDown", "Menu"]);
    // Y and View are for the launcher.
    expect(keys(pad([3, 8]))).toEqual([]);
  });

  test("left stick, with a dead zone and one direction at a time", () => {
    expect(keys(pad([], [0.4, -0.4]))).toEqual([]);
    expect(keys(pad([], [-0.9, 0.6]))).toEqual(["ArrowLeft"]);
    expect(keys(pad([], [0.6, 0.9]))).toEqual(["ArrowDown"]);
  });

  test("right stick, apart from the left one", () => {
    expect(keys(pad([], [0, 0, 0.9, 0.1]))).toEqual(["ScrollRight"]);
    expect(keys(pad([], [-1, 0, 0, -1]))).toEqual(["ArrowLeft", "ScrollUp"]);
  });

  test("up and down do not repeat", () => {
    const held: Held = new Map();
    const down = new Set<PadKey>(["Enter", "ArrowRight"]);
    expect(advance(held, down, 0, false)).toEqual([{ key: "Enter", repeat: false }, { key: "ArrowRight", repeat: false }]);
    expect(advance(held, down, 399, false)).toEqual([]);
    expect(advance(held, down, 400, false)).toEqual([{ key: "ArrowRight", repeat: true }]);
    expect(advance(held, down, 549, false)).toEqual([]);
    expect(advance(held, down, 550, false)).toEqual([{ key: "ArrowRight", repeat: true }]);
  });

  test("what was held when the page opened waits for a release", () => {
    const held: Held = new Map();
    const down = new Set<PadKey>(["ArrowLeft"]);
    expect(advance(held, down, 0, true)).toEqual([]);
    expect(advance(held, down, 5000, false)).toEqual([]);
    expect(advance(held, new Set(), 5001, false)).toEqual([]);
    expect(advance(held, down, 5002, false)).toEqual([{ key: "ArrowLeft", repeat: false }]);
  });
});
