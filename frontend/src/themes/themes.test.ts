import { describe, expect, test } from "vitest";
import { languages } from "../i18n";
import { themeNames } from ".";

const files = import.meta.glob<string>("./*.css", { query: "?raw", import: "default", eager: true });
const variables = (css: string): string[] => [...css.matchAll(/^\s*(--[\w-]+):/gm)].map(([, name]) => name!).sort();

describe.each(themeNames)("%s", (theme) => {
  test("sets every variable", () => {
    const css = files[`./${theme}.css`]!;
    expect(css).toContain(`[data-theme="${theme}"]`);
    expect(variables(files["./velvet.css"]!)).toContain("--ground");
    expect(variables(css)).toEqual(variables(files["./velvet.css"]!));
  });

  test.each(Object.entries(languages))("has a name in %s", (_, t) => {
    expect((t.settings.names as Record<string, string>)[theme]).toBeTruthy();
  });
});
