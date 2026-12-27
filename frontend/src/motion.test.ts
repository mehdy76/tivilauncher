import { afterEach, describe, expect, test, vi } from "vitest";

/** The module reads Windows once, when loaded. */
async function load(windows: boolean) {
  let listener: (event: { matches: boolean }) => void = () => {};
  const attributes = new Map<string, string>();
  vi.resetModules();
  vi.stubGlobal("matchMedia", () => ({ matches: windows, addEventListener: (_: string, next: typeof listener) => (listener = next) }));
  vi.stubGlobal("document", {
    documentElement: {
      setAttribute: (name: string, value: string) => attributes.set(name, value),
      removeAttribute: (name: string) => attributes.delete(name),
    },
  });
  const motion = await import("./motion.svelte");
  return { ...motion, mark: () => attributes.get("data-motion"), turn: (matches: boolean) => listener({ matches }) };
}

afterEach(() => void vi.unstubAllGlobals());

describe("motion", () => {
  test.each([
    [false, undefined, undefined],
    [true, undefined, "reduced"],
    [false, "system", undefined],
    [true, "system", "reduced"],
    [false, "full", undefined],
    [true, "full", undefined],
    [false, "reduced", "reduced"],
    [true, "reduced", "reduced"],
  ])("Windows reducing %s, setting %s", async (windows, setting, mark) => {
    const motion = await load(windows);
    motion.applyMotion(setting);
    expect(motion.mark()).toBe(mark);
    expect(motion.motionReduced()).toBe(mark === "reduced");
  });

  test("an unknown value follows Windows", async () => {
    vi.spyOn(console, "warn").mockImplementationOnce(() => {});
    const motion = await load(true);
    motion.applyMotion("sometimes");
    expect(motion.mark()).toBe("reduced");
  });

  test("a change in Windows is followed, unless something else was chosen", async () => {
    const motion = await load(false);
    motion.applyMotion("system");
    motion.turn(true);
    expect(motion.mark()).toBe("reduced");
    motion.applyMotion("full");
    motion.turn(false);
    motion.turn(true);
    expect(motion.mark()).toBeUndefined();
  });

  test("only the module asks Windows", () => {
    const sources = import.meta.glob<string>(["./**/*.svelte", "./**/*.css", "./**/*.ts", "!./**/*.test.ts", "!./motion.svelte.ts"], { query: "?raw", import: "default", eager: true });
    expect(Object.keys(sources).length).toBeGreaterThan(20);
    expect(Object.keys(sources).filter((path) => sources[path]!.includes("prefers-reduced-motion"))).toEqual([]);
  });
});
