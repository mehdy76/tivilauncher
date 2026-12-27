import { describe, expect, test } from "vitest";
import { languages } from "../i18n";
import { highlightNames, themeNames } from ".";

const files = import.meta.glob<string>("./*.css", { query: "?raw", import: "default", eager: true });
const sources = import.meta.glob<string>("../**/*.svelte", { query: "?raw", import: "default", eager: true });
const variables = (css: string): string[] => [...css.matchAll(/^\s*(--[\w-]+):/gm)].map(([, name]) => name!).sort();

type Lch = [number, number, number];

/** Relative luminance of an oklch() colour, as WCAG defines it. */
function luminance([l, c, h]: Lch): number {
  const [a, b] = [c * Math.cos((h * Math.PI) / 180), c * Math.sin((h * Math.PI) / 180)];
  const cones = [l + 0.3963377774 * a + 0.2158037573 * b, l - 0.1055613458 * a - 0.0638541728 * b, l - 0.0894841775 * a - 1.291485548 * b].map((x) => x ** 3);
  const mix = (...by: number[]) => Math.min(1, Math.max(0, by.reduce((sum, x, i) => sum + x * cones[i]!, 0)));
  const red = mix(4.0767416621, -3.3077115913, 0.2309699292);
  const green = mix(-1.2684380046, 2.6097574011, -0.3413193965);
  const blue = mix(-0.0041960863, -0.7034186147, 1.707614701);
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

function contrast(one: Lch, other: Lch): number {
  const [a, b] = [luminance(one), luminance(other)];
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}

/** Of the first block, or of the last one, for the player. */
function read(css: string, name: string): string {
  const value = new RegExp(`^\\s*${name}: ([^;]+);`, "m").exec(css)?.[1] ?? "";
  const other = /^var\((--[\w-]+)\)$/.exec(value)?.[1];
  return other ? read(css, other) : value;
}

function colour(css: string, name: string): Lch {
  const value = /^oklch\(([\d.]+) ([\d.]+) ([\d.]+)/.exec(read(css, name));
  expect(value, name).not.toBeNull();
  return [Number(value![1]), Number(value![2]), Number(value![3])];
}

describe.each(themeNames)("%s", (theme) => {
  const css = files[`./${theme}.css`]!.replace(/\/\*[^]*?\*\//g, "");
  const [own, player] = css.split(/^[^{}]*\[data-over\][^{]*/m) as [string, string?];

  test("sets every variable", () => {
    expect(css).toContain(`[data-theme="${theme}"]`);
    expect(variables(files["./velvet.css"]!)).toContain("--ground");
    expect(variables(own)).toEqual(variables(files["./velvet.css"]!));
  });

  test.each(Object.entries(languages))("has a name in %s", (_, t) => {
    expect((t.settings.names as Record<string, string>)[theme]).toBeTruthy();
  });

  /** On a field of any hue, from top to bottom. */
  const worst = (ink: string, lightness: string, chroma: string) =>
    Math.min(...Array.from({ length: 36 }, (_, i) => i * 10).flatMap((hue) =>
      [1, Number(read(own, "--deep"))].map((depth) =>
        contrast(colour(own, ink), [Number(read(own, lightness)) * depth, Number(read(own, chroma)), hue]))));

  // Read from the sofa, often by tired eyes: more than the 4.5 of WCAG for what matters.
  test("is easy to read", () => {
    const high = theme === "contrast";
    const ground = colour(own, "--ground");
    expect(contrast(colour(own, "--ink"), ground)).toBeGreaterThan(high ? 18 : 10);
    expect(contrast(colour(own, "--ink-soft"), ground)).toBeGreaterThan(high ? 14 : 6);
    expect(contrast(colour(own, "--alert"), ground)).toBeGreaterThan(5);
    expect(contrast(colour(own, "--key-ink"), colour(own, "--key"))).toBeGreaterThan(7);
    expect(contrast(colour(own, "--key"), ground)).toBeGreaterThan(5);
    expect(worst("--ink", "--lit-l", "--lit-c")).toBeGreaterThan(high ? 10 : 5);
    expect(worst("--ink-soft", "--rest-l", "--rest-c")).toBeGreaterThan(high ? 10 : 4.5);
  });

  test("shows the focus", () => {
    // By three signs at once: a frame, a colour that nothing else has, and the size.
    expect(contrast(colour(own, "--ring"), colour(own, "--ground"))).toBeGreaterThan(5);
    expect(contrast(colour(own, "--halo"), colour(own, "--ground"))).toBeGreaterThan(3);
    expect(read(own, "--focus-shadow")).toContain("var(--halo)");
    // How much it grows, at the usual strength.
    expect(Number(/^calc\(1 \+ ([\d.]+) \* var\(--highlight, 1\)\)$/.exec(read(own, "--tile-scale"))?.[1])).toBeGreaterThanOrEqual(0.03);
    // The setting changes all the signs.
    for (const name of ["--ring-width", "--row-scale", "--rest-opacity", "--focus-shadow"]) expect(read(own, name), name).toContain("var(--highlight, 1)");
  });

  test("has light words over a video", () => {
    const over = player ?? own;
    expect(contrast(colour(over, "--ink"), [0, 0, 0])).toBeGreaterThan(12);
    expect(contrast(colour(over, "--ink"), colour(over, "--ground"))).toBeGreaterThan(10);
  });
});

test("every colour of a surface comes from the theme", () => {
  for (const [file, source] of Object.entries(sources)) {
    if (file.includes("/desktop/")) continue;
    expect(source, file).not.toMatch(/background(-color)?: oklch\(1 0 0/);
  }
});

test.each(Object.entries(languages))("every strength of the highlight has a name in %s", (_, t) => {
  for (const name of highlightNames) expect((t.settings.highlightNames as Record<string, string>)[name], name).toBeTruthy();
});
