import { describe, expect, test } from "vitest";
import { defaults, fitChat, limits, readSettings, type ChatSettings } from "./settings";

const onScreen = ({ x, y, width, height, text, ground }: ChatSettings) => {
  for (const [value, [from, to]] of [[width, limits.width], [height, limits.height], [text, limits.text], [ground, limits.ground]] as const) {
    expect(value).toBeGreaterThanOrEqual(from);
    expect(value).toBeLessThanOrEqual(to);
  }
  expect(Math.min(x, y)).toBeGreaterThanOrEqual(0);
  expect(x + width).toBeLessThanOrEqual(1.000001);
  expect(y + height).toBeLessThanOrEqual(1.000001);
};

describe("settings", () => {
  test.each([undefined, null, 3, "x", [], {}, { chat: null }, { chat: "x" }, { layout: 4, corner: "middle", ads: null }])("%j gives the defaults", (value) => {
    expect(readSettings(value)).toEqual(defaults);
  });

  test("keeps what is good, and replaces the rest", () => {
    const read = readSettings({ layout: "grid", corner: "up", ads: "off", chat: { mode: "beside", x: "1", y: NaN, width: Infinity, text: 40 } });
    expect(read).toEqual({ ...defaults, layout: "grid", ads: "off", chat: { ...defaults.chat, mode: "beside", text: 40 } });
  });

  test.each([
    { x: 9, y: 9, width: 9, height: 9, text: 99, ground: 9 },
    { x: -9, y: -9, width: -9, height: -9, text: -9, ground: -9 },
    { x: 0.99, y: 0.99, width: 0.5, height: 0.9, text: 30.4, ground: 0.5 },
  ])("keeps the chat on the screen: %j", (chat) => {
    onScreen(fitChat({ mode: "over", ...chat }));
    onScreen(readSettings({ chat }).chat);
  });

  test("the smallest text of before becomes the usual one, unless chosen since", () => {
    expect(readSettings({ chat: { text: 28 } }).chat.text).toBe(defaults.chat.text);
    expect(readSettings({ version: 2, chat: { text: 28 } }).chat.text).toBe(28);
  });

  test("steps add up without noise", () => {
    expect(fitChat({ ...defaults.chat, x: 0.1 + 0.2, text: 30.6 })).toMatchObject({ x: 0.3, text: 31 });
  });
});
