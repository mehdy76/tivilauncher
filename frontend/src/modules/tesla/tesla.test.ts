import { beforeEach, expect, test, vi } from "vitest";
import type { Backend } from "../../backend";
import fr from "../../i18n/fr";
import type { Entry } from "../../screens/entry.svelte";
import type { Card, Snapshot } from "../../types";
import { buildView } from "../../view";
import { settling, TeslaPage } from "./page.svelte";
import { cardOf, glanceOf } from "./tesla";
import { teslaTextsFor } from "./texts";
import type { Car } from "./types";

const text = teslaTextsFor(fr);
const now = new Date("2027-01-01T12:00:00Z");
const car: Car = {
  at: "2027-01-01T11:50:00Z", battery: 72, limit: 80, range: 200, miles: false, charging: "Charging", minutes: 95, inside: 8.5, outside: null,
  climate: false, target: 20, min: 15, max: 28, driver: 0, passenger: 0, rear: 0,
};
let snapshot: Snapshot;
let page: TeslaPage;
let calls: string[];
let entry: Entry | undefined;
let answer: (method: string) => Promise<unknown>;

const press = (key: string, direction?: "up" | "down" | "left" | "right") => page.press({ key, repeat: false }, direction);
const down = (times: number) => Array.from({ length: times }, () => press("", "down"));

beforeEach(() => {
  vi.useFakeTimers();
  calls = [];
  entry = undefined;
  answer = async () => "";
  snapshot = {
    screen: "tesla", apps: [], ui: { keyboard: "azerty" }, settings: {},
    tesla: { domain: "a.fr", client: true, secret: true, key: true, signing: false, signedIn: true, problem: "", cars: ["Titine"], chosen: 0, car, asleep: false, busy: "" },
  } as unknown as Snapshot;
  const backend = {
    show: async (screen: string) => void calls.push(`show ${screen}`),
    closeScreen: async () => void calls.push("close"),
    callModule: async (_: string, method: string, argument: unknown) => {
      calls.push(`${method} ${JSON.stringify(argument)}`);
      return answer(method);
    },
  } as unknown as Backend;
  page = new TeslaPage({
    backend, snapshot: () => snapshot, t: () => fr, now: () => now, entry: () => entry, setEntry: (next) => (entry = next), dictate: () => {}, fromSettings: () => false,
  });
});

test("tells the battery, the charge and the age of the reading", () => {
  const { view } = page;
  expect(view.battery).toMatchObject({ percent: 72, range: text.km(322), charging: true, low: false });
  expect(view.battery!.words).toContain("1\u00a0h\u00a035");
  expect(view.facts).toEqual([{ label: text.inside, value: "8,5\u00a0°C" }]);
  expect(view.told).toBe("Il y a 10\u00a0min");
});

test("sends several presses as one order, with the climate that a seat needs", async () => {
  down(2);
  press("", "right");
  press("", "right");
  expect(page.view.rows[2]).toMatchObject({ level: 2 });
  expect(page.view.rows[0]).toMatchObject({ on: true });
  expect(calls).toEqual([]);
  await vi.advanceTimersByTimeAsync(settling);
  expect(calls).toEqual(['command {"driver":2,"climate":true}']);
});

test("keeps what changes while an order is sent, and sends it after", async () => {
  let done = () => {};
  answer = () => new Promise((resolve) => (done = () => resolve("")));
  press("Enter");
  await vi.advanceTimersByTimeAsync(settling);
  down(1);
  press("", "right");
  await vi.advanceTimersByTimeAsync(settling);
  expect(calls).toHaveLength(1);
  done();
  await vi.advanceTimersByTimeAsync(0);
  expect(calls).toEqual(['command {"climate":true}', 'command {"target":20.5}']);
});

test("goes back to what the car has when it refuses, and says why", async () => {
  answer = async () => "unpaired";
  press("Enter");
  expect(page.view.rows[0]!.on).toBe(true);
  await vi.advanceTimersByTimeAsync(settling);
  expect(page.view.rows[0]!.on).toBe(false);
  expect(page.view).toMatchObject({ help: text.problems.unpaired, alert: true });
});

test("Back sends what was just chosen", () => {
  press("Enter");
  press("Escape");
  expect(calls).toEqual(['command {"climate":true}', "close"]);
});

test("only wakes the car when asked", () => {
  snapshot = { ...snapshot, tesla: { ...snapshot.tesla, asleep: true } };
  page.opened(snapshot);
  down(5);
  expect(page.view.rows[5]!.label).toBe(text.rows.wake);
  press("Enter");
  expect(calls).toEqual(['refresh {"wake":false}', 'refresh {"wake":true}']);
});

test("leads to the setup when nothing is set", () => {
  snapshot = { ...snapshot, tesla: { ...snapshot.tesla, signedIn: false, car: null } };
  expect(page.view.panel?.title).toBe(text.panels.setup.title);
  press("Enter");
  expect(calls).toEqual(["show teslasetup"]);
});

test("writes a line, and keeps it open when it is refused", async () => {
  snapshot = { ...snapshot, screen: "teslasetup", tesla: { ...snapshot.tesla, domain: "", client: false, secret: false, key: false, signedIn: false } } as Snapshot;
  page.opened(snapshot);
  press("Enter");
  answer = async () => "invalid";
  entry!.write("bad");
  entry!.submit();
  await vi.advanceTimersByTimeAsync(0);
  expect(page.keyboard).toMatchObject({ alert: true, message: text.problems.invalid });
  answer = async () => "";
  entry!.submit();
  await vi.advanceTimersByTimeAsync(0);
  expect(entry).toBeUndefined();
  expect(page.setup.rows[page.setup.focused]!.id).toBe("client");
});

test("shows the code to pair, and asks before forgetting", async () => {
  snapshot = { ...snapshot, screen: "teslasetup" } as Snapshot;
  page.opened(snapshot);
  down(1);
  press("Enter");
  expect(page.setup.panel?.code?.url).toBe("https://tesla.com/_ak/a.fr");
  press("Escape");
  down(1);
  press("Enter");
  press("Enter");
  expect(calls).toEqual([]);
  press("Enter");
  press("", "right");
  press("Enter");
  expect(calls).toEqual(["forget null"]);
});

test("the home screen tells it beside the weather", () => {
  expect(glanceOf(snapshot, now, fr)).toMatchObject({ value: "72\u00a0%", place: text.km(322), words: "En charge · 9\u00a0°C" });
  const with_ = (tesla: Partial<Snapshot["tesla"]>) => glanceOf({ ...snapshot, tesla: { ...snapshot.tesla, ...tesla } }, now, fr);
  expect(with_({ problem: "signin" })!.words).toBe("À reconnecter");
  expect(with_({ car: { ...car, at: "2026-12-29T12:00:00Z" } })!.words).toBe("Le 29 décembre");
  expect(with_({ signedIn: false })).toBeUndefined();
  const home = { ...snapshot, bridge: true, online: true, configError: "", stage: { layer: "", open: [], place: "" } } as unknown as Snapshot;
  const sky = { place: { name: "Lyon" }, forecast: { utcOffset: 0, current: { condition: "clear", day: true, temperature: 5 }, hourly: [], daily: [], air: null } };
  expect(buildView({ ...home, weather: sky } as unknown as Snapshot, 0, now, fr)).toMatchObject({ glance: { value: "5°" }, other: { value: "72\u00a0%" } });
  expect(buildView({ ...home, weather: { place: null, forecast: null } } as unknown as Snapshot, 0, now, fr)).toMatchObject({ glance: { value: "72\u00a0%" }, other: undefined });
});

test("its tile tells the battery", () => {
  expect(cardOf({ message: "", badge: "" } as Card, snapshot, fr)).toMatchObject({ badge: "72\u00a0%", message: `72\u00a0%, ${text.km(322)}, en charge` });
});
