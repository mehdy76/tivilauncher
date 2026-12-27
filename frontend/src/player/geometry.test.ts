import { describe, expect, test } from "vitest";
import { arrange, chatColumn, overlap, ringPlace, type Arrangement, type Rect } from "./geometry";
import { defaults, layouts, type Layout } from "./settings";

const full = { width: 1920, height: 1080 };
const tiny = 1e-9;

// Every way to lay out 1 to 5 streams. The fifth is the one coming when 4 play.
const cases = [full, { width: 1280, height: 720 }].flatMap((screen) =>
  layouts.flatMap((layout) =>
    [false, true].flatMap((beside) =>
      [false, true].flatMap((clear) =>
        [1, 2, 3, 4, 5].map((count) => ({ screen, layout, beside, clear, count })),
      ),
    ),
  ),
);
type Case = (typeof cases)[number];

const run = ({ count, ...options }: Case, main = 1, corner: Arrangement["corner"] = "bottom-right") =>
  [...arrange(Array.from({ length: count }, (_, i) => i + 1), main, { corner, ...options }).values()];
const collisions = (rects: Rect[]) => rects.flatMap((a, i) => rects.slice(i + 1).filter((b) => overlap(a, { ...b, x: b.x + tiny, y: b.y + tiny, width: b.width - 2 * tiny, height: b.height - 2 * tiny })));
const name = ({ screen, layout, beside, clear, count }: Case) => `${screen.height}p ${layout} ${count} beside=${beside} clear=${clear}`;

describe("arrange", () => {
  test("no streams, no places", () => {
    expect(arrange([], 0, { layout: "grid", corner: "top-left", clear: false, beside: false, screen: full }).size).toBe(0);
  });

  test.each(cases)("on the screen, beside the chat column: $count $layout $screen.height $beside $clear", (one) => {
    for (const corner of ["bottom-right", "bottom-left", "top-left", "top-right"] as const) {
      for (const main of [1, one.count]) {
        const rects = run(one, main, corner);
        expect(rects).toHaveLength(one.count);
        for (const { x, y, width, height } of rects) {
          expect(Math.min(x, y), name(one)).toBeGreaterThanOrEqual(-tiny);
          expect(x + width, name(one)).toBeLessThanOrEqual((one.beside ? 1 - chatColumn : 1) + tiny);
          expect(y + height, name(one)).toBeLessThanOrEqual(1 + tiny);
        }
      }
    }
  });

  test.each(cases.filter(({ layout, clear }) => layout !== "full" && (layout !== "corner" || clear)))("nothing overlaps: $count $layout $screen.height $beside $clear", (one) => {
    expect(collisions(run(one)), name(one)).toEqual([]);
  });

  test("corner pictures are over the main stream, not over each other", () => {
    const [main, ...others] = run({ screen: full, layout: "corner", beside: false, clear: false, count: 3 });
    expect(others.every((other) => overlap(main!, other))).toBe(true);
    expect(collisions(others)).toEqual([]);
  });

  test("full screen, the others play behind, except those that start", () => {
    const places = arrange([1, 2, 3], 2, { layout: "full", corner: "top-left", clear: false, beside: false, screen: full, starting: [3] });
    expect(places.get(2)).toEqual({ x: 0, y: 0, width: 1, height: 1 });
    expect(places.get(1)).toEqual({ x: 0, y: 0, width: 1, height: 1, behind: true });
    expect(places.get(3)!.behind).toBeUndefined();
    expect(places.get(3)!.width).toBeLessThan(0.3);
  });

  // Twitch does not play in less than 400 x 300 CSS pixels.
  const small = (one: Case) => run(one).filter(({ width, height }) => width * 1920 < 400 - tiny || height * 1080 < 300 - tiny);
  const atFull = cases.filter(({ screen }) => screen === full);
  // Known bug: 4 pictures in a column are 270 pixels high.
  test.each(atFull)("large enough: $count $layout $beside $clear", (one) => {
    expect(small(one), name(one)).toEqual([]);
  });

  test.each<Layout>([...layouts])("alone, %s takes all the room", (layout) => {
    expect(run({ screen: full, layout, beside: true, clear: false, count: 1 })).toEqual([{ x: 0, y: 0, width: 1 - chatColumn, height: 1 }]);
  });
});

describe("the ring of the keys", () => {
  const options = { layout: "corner", corner: "bottom-right", clear: false, beside: false, screen: { width: 1920, height: 1080 } } as const;
  const ringOf = (count: number, main: number, more: object = {}, chat?: Rect) => {
    const places = arrange(Array.from({ length: count }, (_, i) => i + 1), main, { ...options, ...more });
    const others = [...places].filter(([id]) => id !== main).map(([, place]) => place);
    return { ring: ringPlace(places.get(main)!, chat ? [...others, chat] : others), others };
  };

  test("is at the bottom right, and next to the chat at its usual place", () => {
    const { ring } = ringOf(1, 1);
    expect(ring.x + ring.width).toBeGreaterThan(0.95);
    expect(ringOf(1, 1, {}, defaults.chat).ring).toEqual(ring);
  });

  test.each(["corner", "side", "grid"])("never covers another stream: %s", (layout) => {
    for (const count of [2, 3, 4]) {
      for (let main = 1; main <= count; main++) {
        for (const beside of [false, true]) {
          const { ring, others } = ringOf(count, main, { layout, beside });
          expect(others.some((other) => overlap(ring, other)), `${count} ${main} ${beside}`).toBe(false);
          expect(ring.x).toBeGreaterThanOrEqual(0);
          expect(ring.y).toBeGreaterThanOrEqual(0);
        }
      }
    }
  });
});
