import { beforeEach, expect, test } from "vitest";
import type { Backend } from "../../backend";
import t from "../../i18n/fr";
import type { Entry } from "../../screens/entry.svelte";
import type { Snapshot } from "../../types";
import { WeatherPage } from "./page.svelte";
import { weatherTextsFor } from "./texts";
import type { Place } from "./types";

const { city } = weatherTextsFor(t);
const lyon = { name: "Lyon", region: "Rhône", country: "France" } as Place;
let page: WeatherPage;
let snapshot: Snapshot;
let entry: Entry | undefined;
let calls: string[];
let fromSettings: boolean;
let answer: () => Promise<unknown>;

const settle = () => new Promise((done) => setTimeout(done));
const press = (key: string, direction?: "up" | "down" | "left" | "right") => page.press({ key, repeat: false }, direction);
function type(name: string): Promise<unknown> {
  entry!.write(name);
  entry!.submit();
  return settle();
}

beforeEach(() => {
  calls = [];
  entry = undefined;
  fromSettings = false;
  answer = async () => [lyon, { ...lyon, name: "Lyons" }];
  snapshot = { screen: "city", ui: { keyboard: "azerty" }, weather: { place: null, forecast: null, failed: false } } as unknown as Snapshot;
  const backend = {
    show: async (screen: string) => void calls.push(`show ${screen}`),
    closeScreen: async () => void calls.push("close"),
    callModule: async (id: string, method: string, argument: unknown) => {
      calls.push(`${id} ${method} ${typeof argument === "string" ? argument : (argument as Place).name}`);
      return method === "search" ? answer() : undefined;
    },
  } as unknown as Backend;
  page = new WeatherPage({
    backend, snapshot: () => snapshot, t: () => t, now: () => new Date(), dictate: () => {},
    entry: () => entry, setEntry: (next) => (entry = next), fromSettings: () => fromSettings,
  });
  page.opened(snapshot);
});

test("a town is searched, then chosen", async () => {
  await type("Lyon");
  expect(entry).toBeUndefined();
  press("ArrowDown", "down");
  press("Enter");
  await settle();
  expect(calls).toEqual(["weather search Lyon", "weather choose Lyons", "show weather"]);
});

test("the settings get the user back", async () => {
  fromSettings = true;
  await type("Lyon");
  press("Enter");
  await settle();
  expect(calls.at(-1)).toBe("show settings");
});

test("says why there is no town", async () => {
  await type("L");
  expect(page.keyboard.message).toBe(city.short);
  answer = async () => null;
  await type("yon");
  expect(page.keyboard.message).toBe(city.none);
  answer = () => Promise.reject(new Error("offline"));
  await type("s");
  expect(page.keyboard.message).toBe(city.failed);
});

test("an answer that comes after the screen was left is ignored", async () => {
  let found = (_: unknown) => {};
  answer = () => new Promise((done) => (found = done));
  await type("Lyon");
  const other = {} as Entry;
  entry = other;
  found([lyon]);
  await settle();
  expect(entry).toBe(other);
});
