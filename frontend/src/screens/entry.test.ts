import { expect, test, vi } from "vitest";
import { Entry } from "./entry.svelte";

test("the buttons of a controller type faster", () => {
  const submit = vi.fn();
  const entry = new Entry({ use: "text", keyboard: "azerty", value: "Lyon", submit, cancel: vi.fn() });
  entry.shortcut("Erase");
  entry.shortcut("NextTab");
  expect(entry.value).toBe("Lyo ");
  entry.shortcut("PageDown");
  entry.press({ key: "Enter", repeat: false });
  expect(submit).toHaveBeenCalledWith("Lyo");
  const { place } = entry;
  entry.shortcut("PageUp");
  expect(entry.place).not.toEqual(place);
});
