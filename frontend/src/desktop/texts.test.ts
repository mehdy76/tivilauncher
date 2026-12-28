import { afterEach, expect, test } from "vitest";
import { useSystem } from "../system";
import en from "./en";
import fr from "./fr";
import { configTexts } from "./texts";

afterEach(() => useSystem("windows"));

/** Every text, those that take a value included. */
const all = (value: unknown): string[] =>
  typeof value === "string" ? [value] : typeof value === "function" ? [String(value("x"))] : Object.values(value as object).flatMap(all);

test("the settings of Linux do not speak of Windows", () => {
  for (const [language, { config }] of Object.entries({ fr, en })) {
    useSystem("windows");
    expect(configTexts(config, language)).toBe(config);
    useSystem("linux");
    // The window does not uninstall there.
    const { uninstallErrors, uninstalledText, ...texts } = configTexts(config, language);
    expect(all(texts).filter((text) => /windows|[A-Z]:\\/i.test(text))).toEqual([]);
    expect(texts.refused.server).toBe(config.refused.server);
    expect(texts.removal).toContain("apt remove tivilauncher");
  }
});
