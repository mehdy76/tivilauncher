import { afterEach, expect, test } from "vitest";
import { applyScale, scales } from "../scale.svelte";
import { layoutNames } from "../layouts";
import { themeNames } from "../themes";
import { pictureRoom, pictureScroll, pitchOf } from "./pictures";

afterEach(() => applyScale());

test("pictures that fit do not move", () => {
  expect(pictureScroll(9, 3, 8, 690)).toEqual({ shift: 0, below: false });
  expect(pictureScroll(5, 5, 4, 690)).toEqual({ shift: 0, below: false });
});

const lists = [["theme", 3, themeNames.length], ["layout", 2, layoutNames.length]] as const;

test.each(scales.flatMap((scale) => lists.map((list) => [scale, ...list] as const)))("at %i%, every %s comes in sight, with its name", (scale, _, columns, count) => {
  applyScale(scale);
  const pitch = pitchOf(columns);
  for (const help of [false, true]) {
    const height = pictureRoom(help);
    for (let focused = 0; focused < count; focused++) {
      const { shift, below } = pictureScroll(count, columns, focused, height);
      const row = Math.floor(focused / columns);
      expect(row * pitch).toBeGreaterThanOrEqual(shift);
      expect(row * pitch + pitch - 12 - shift).toBeLessThanOrEqual(height);
      if (focused === count - 1) expect(below).toBe(false);
    }
  }
});
