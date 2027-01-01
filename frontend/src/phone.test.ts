// @ts-expect-error: there are no types of Node here
import { readFileSync } from "node:fs";
import { expect, test, vi } from "vitest";
import { themeNames } from "./themes";
// @ts-expect-error: the page of the phone has no types, nor any build
import { shown, themes } from "../../internal/phone/page/look.js";
// @ts-expect-error: the same
import { all } from "../../internal/phone/page/words.js";
// @ts-expect-error: the page of the phone has no types, nor any build
import { ago, clock, left, percent, release, size } from "../../internal/phone/page/format.js";
// @ts-expect-error: the same
import { controlling } from "../../internal/phone/page/control.js";
// @ts-expect-error: the same
import { steering } from "../../internal/phone/page/car.js";
// @ts-expect-error: the same
import { arranged, cleaned, parts } from "../../internal/phone/page/files.js";
// @ts-expect-error: the same
import { looked, trace } from "../../internal/phone/page/pc.js";
// @ts-expect-error: the same
import { mouser, swiper } from "../../internal/phone/page/touch.js";

test("the names of downloads", () => {
  expect(release("The.Bear.S03E01.1080p.WEB-GRP").title).toBe("The Bear");
  expect(release("The.Bear.S03E01.1080p.WEB-GRP").more).toMatch(/^S3 [ÉE]1$/);
  expect(release("Glass.Harbour.S03.1080p.BluRay.x265-HARBOUR").title).toBe("Glass Harbour");
  expect(release("Blade.Runner.2049.2017.2160p.UHD.BluRay").title).toBe("Blade Runner 2049");
  expect(release("1917.2019.1080p.BluRay").title).toBe("1917");
  expect(release("ubuntu-26.04-desktop-amd64.iso").title).toBe("ubuntu-26.04-desktop-amd64.iso");
  expect(release("").title).toBe("");
});

test("numbers", () => {
  expect(percent(0.999)).toMatch(/^99/);
  expect(percent(1)).toMatch(/^100/);
  expect(clock(1284)).toBe("21:24");
  expect(clock(3723)).toBe("1:02:03");
  expect(size(999.96e6)).toMatch(/^1\s[GT]/);
  expect(left(null)).toBe("");
  expect(left(90 * 86_400)).toBe("");
});

test("how long ago", () => {
  const now = Date.parse("2026-12-30T12:00:00Z");
  expect(ago("2026-12-30T11:55:00Z", now)).toMatch(/5/);
  expect(ago("2026-12-29T12:00:00Z", now)).toMatch(/hier|yesterday/);
  // A clock a little ahead is now, and what has no date says nothing.
  expect(ago("2026-12-30T12:05:00Z", now)).toBe(ago("2026-12-30T12:00:00Z", now));
  expect([ago("", now), ago(undefined, now)]).toEqual(["", ""]);
});

test("both languages have the same words", () => {
  const shape = (value: unknown): unknown =>
    typeof value === "function" ? `function of ${value.length}`
    : Array.isArray(value) ? value.length
    : value && typeof value === "object" ? Object.fromEntries(Object.entries(value).map(([key, inside]) => [key, shape(inside)]))
    : typeof value;
  expect(shape(all.en)).toEqual(shape(all.fr));
});

test("every picture that the page draws is there", () => {
  const read = (name: string) => readFileSync(new URL(`../../internal/phone/page/${name}`, import.meta.url), "utf8") as string;
  const drawn = new Set([...read("index.html").matchAll(/<symbol id="i-([\w-]+)"/g)].map(([, id]) => id!));
  for (const file of ["control.js", "tv.js", "screens.js", "twitch.js", "files.js", "video.js", "pc.js", "car.js", "games.js"]) {
    const page = read(file);
    for (const [, id] of [...page.matchAll(/\bicon\("([\w-]+)"\)/g), ...page.matchAll(/\bround\("([\w-]+)"/g)]) expect(drawn, `${id} in ${file}`).toContain(id);
  }
});

test("the car gets several touches as one order, and shows them at once", async () => {
  vi.useFakeTimers();
  const sent: [string, unknown][] = [];
  let answer = "";
  const car = { battery: 72, range: 200, climate: false, target: 20, min: 15, max: 28, driver: 0, passenger: 0, rear: 0 };
  const state = { tv: { modules: { tesla: { car } } }, car: { draft: {} as Record<string, unknown>, problem: "" } };
  const act: Record<string, any> = {};
  Object.assign(act, steering({ state, act, draw() {}, note() {}, follow() {}, module: async (_: string, method: string, order: unknown) => (sent.push([method, order]), answer) }));
  act.seat("driver", 2);
  act.warm(0.5);
  act.warm(0.5);
  expect(state.car.draft).toEqual({ climate: true, driver: 2, target: 21 });
  await vi.advanceTimersByTimeAsync(1000);
  expect(sent).toEqual([["command", { climate: true, driver: 2, target: 21 }]]);
  expect(state.car.draft).toEqual({});
  answer = "unpaired";
  act.climate(true);
  await vi.advanceTimersByTimeAsync(1000);
  expect(state.car).toMatchObject({ draft: {}, problem: "unpaired" });
  vi.useRealTimers();
});

/** The orders of control.js, with a PC that answers this. */
function phone(answer: (name: string, argument: Record<string, unknown>) => unknown) {
  const sent: [string, Record<string, unknown>][] = [];
  const state = { seen: {} as Record<string, any>, tv: { apps: [] }, sheet: null as object | null, linkProblem: "" };
  const json = async (name: string, argument: Record<string, unknown>) => (sent.push([name, argument]), answer(name, argument));
  const act: Record<string, any> = { show: (one: object) => (state.sheet = one), hide: () => (state.sheet = null), change: (one: object, more: object) => Object.assign(one, more) };
  const carryOut = async (name: string, argument: Record<string, unknown>) => {
    try { await json(name, argument); return true; } catch { return false; }
  };
  Object.assign(act, controlling({ state, draw() {}, json, carryOut, note() {}, act, follow() {} }));
  return { act, state, sent };
}

test("the volume goes out one at a time, and ends where the finger did", async () => {
  const { act, state, sent } = phone(() => null);
  void act.volume(10);
  void act.volume(20);
  void act.volume(35);
  await vi.waitFor(() => expect(sent.map(([, { value }]) => value)).toEqual([10, 35]));
  // What the PC measured before is not shown over it.
  act.seen("commands", { volume: 10, muted: false });
  expect(state.seen.commands.volume).toBe(35);
});

test("a setting holds until the TV says it, and goes back when refused", async () => {
  const pages = () => [{ options: [{ id: "theme", value: "velvet" }] }];
  const { act, state } = phone(() => null);
  act.seen("settings", { pages: pages() });
  const option = state.seen.settings.pages[0].options[0];
  await act.option(option, "oled");
  act.seen("settings", { pages: pages() });
  expect(state.seen.settings.pages[0].options[0].value).toBe("oled");

  const refused = phone(() => { throw new Error("no"); });
  const other = { id: "theme", value: "velvet" };
  await refused.act.option(other, "oled");
  expect(other.value).toBe("velvet");
});

test("nothing that stops the PC goes out without a yes", async () => {
  const { act, state, sent } = phone(() => null);
  for (const id of ["sleep", "restart", "shutdown"]) {
    await act.rest(id);
    expect(sent).toEqual([]);
    expect((state.sheet as { kind: string }).kind).toBe("sure");
  }
  (state.sheet as { done(): void }).done();
  await vi.waitFor(() => expect(sent).toEqual([["power", { method: "shutdown" }]]));
});

test("what a refused question said is not lost", async () => {
  expect(await phone(() => { throw new Error("busy"); }).act.ask("mets la radio")).toBe(false);
  expect(await phone(() => ({ asked: true })).act.ask("quelle heure ?")).toBe(true);
  expect(await phone(() => "slow_mode").act.sayOnTwitch("1", "bonjour")).toBe(false);
});

test("a refused password stays with its sheet", async () => {
  const { act, state } = phone(() => "password");
  const sheet: Record<string, unknown> = { kind: "network", id: "a" };
  act.show(sheet);
  await act.connect("join", { id: "a", text: "wrong" }, sheet);
  expect(state.sheet).toBe(sheet);
  expect(sheet).toMatchObject({ busy: false, problem: "password" });
});

test("the files of a folder", () => {
  const entries = [
    { name: "b10.txt", kind: "document", size: 5, modified: 1 }, { name: "b9.txt", kind: "document", size: 1, modified: 3 },
    { name: "Z", kind: "folder", size: 0, modified: 2 }, { name: "a", kind: "folder", size: 0, modified: 1 },
  ];
  const names = (by: string) => arranged(entries, by).map(({ name }: { name: string }) => name);
  expect(names("name")).toEqual(["a", "Z", "b9.txt", "b10.txt"]);
  expect(names("date")).toEqual(["Z", "a", "b9.txt", "b10.txt"]);
  expect(names("size")).toEqual(["a", "Z", "b10.txt", "b9.txt"]);
});

test("the names of files", () => {
  expect(parts({ name: "film.fr.mkv", kind: "video" })).toEqual(["film.fr", ".mkv"]);
  expect(parts({ name: "v1.2", kind: "folder" })).toEqual(["v1.2", ""]);
  expect(cleaned("a/b:c?.jpg")).toBe("a_b_c_.jpg");
  expect(cleaned("..")).not.toBe("");
  expect(cleaned(".profile. ")).toBe("profile");
});

test("the graphs of the PC on the phone", () => {
  // The newest is at the right, and what is absent is a gap.
  expect(trace([0, 50, 100], 100)).toBe("M45 100 L46 52 L47 4");
  expect(trace([10, null, 30], 100).match(/M/g)).toHaveLength(2);
  const sample = { networks: [{ id: "a", down: 1, up: 2 }], disks: [{ id: "0", read: 3, write: 4 }] };
  const first = looked(null, sample, 1000);
  const second = looked(first, sample, 3500);
  expect(second.lines.d0).toEqual([[3, 3], [4, 4]]);
  // What is gone is forgotten, and a pause starts again.
  expect(Object.keys(looked(second, { networks: [], disks: sample.disks }, 6000).lines)).toEqual(["d0"]);
  expect(looked(second, sample, 60_000).lines.na).toEqual([[1], [2]]);
});

test("a slide on the surface gives arrows", () => {
  const pad = swiper();
  pad.down(1, 100, 100, 0);
  expect(pad.move(1, 110, 102, 50)).toEqual([]);
  expect(pad.move(1, 150, 104, 100)).toEqual(["right"]);
  // Each step chooses its direction, and the finger that goes on gives more.
  expect(pad.move(1, 152, 154, 250)).toEqual(["down"]);
  expect(pad.move(1, 152, 204, 400)).toEqual(["down"]);
  // Too soon: lost, not sent later.
  expect(pad.move(1, 152, 260, 420)).toEqual([]);
  expect(pad.up(1, 450)).toEqual([]);
});

test("a tap on the surface is OK, held it is the long one", () => {
  const pad = swiper();
  pad.down(1, 50, 50, 0);
  expect(pad.up(1, 90)).toEqual(["ok"]);
  pad.down(2, 50, 50, 1000);
  expect(pad.due()).toBe(1500);
  expect(pad.tick(1500)).toEqual(["ok-long"]);
  expect(pad.up(2, 1600)).toEqual([]);
  // A second finger, or a finger taken away, does nothing.
  pad.down(3, 50, 50, 2000);
  pad.down(4, 90, 50, 2010);
  expect([...pad.up(4, 2050), ...pad.up(3, 2060)]).toEqual([]);
  pad.down(5, 50, 50, 3000);
  expect([...pad.cancel(5), ...pad.tick(4000)]).toEqual([]);
  pad.down(6, 50, 50, 5000);
  expect(pad.up(6, 5050)).toEqual(["ok"]);
});

test("the mouse moves, faster for a faster finger, and keeps the fractions", () => {
  const total = (time: number) => {
    const pad = mouser();
    pad.down(1, 0, 0, 0);
    let x = 0;
    for (let i = 1; i <= 100; i++) for (const action of pad.move(1, i, 0, i * time)) x += action.x;
    expect(pad.up(1, 101 * time)).toEqual([]);
    return x;
  };
  // Slow: 1.21 pixels for one, the first 8 being the slop of a tap.
  expect(total(100)).toBeGreaterThan(105);
  expect(total(100)).toBeLessThan(120);
  expect(total(1)).toBeGreaterThan(200);
});

test("the mouse clicks, twice too", () => {
  const pad = mouser();
  pad.down(1, 10, 10, 0);
  expect(pad.up(1, 50)).toEqual([]);
  expect(pad.tick(pad.due())).toEqual([{ click: "left" }]);
  expect(pad.due()).toBeNull();
  pad.down(1, 10, 10, 1000);
  pad.up(1, 1050);
  pad.down(2, 12, 10, 1100);
  expect(pad.up(2, 1150)).toEqual([{ click: "left" }, { click: "left" }]);
  // Two fingers.
  pad.down(1, 10, 10, 2000);
  pad.down(2, 90, 10, 2020);
  expect([...pad.up(1, 2080), ...pad.up(2, 2090)]).toEqual([{ click: "right" }]);
});

test("the mouse drags, after a tap or a long press, and lets go", () => {
  const pad = mouser();
  pad.down(1, 10, 10, 0);
  pad.up(1, 50);
  pad.down(2, 10, 10, 100);
  const dragged = pad.move(2, 60, 10, 150);
  expect(dragged[0]).toEqual({ hold: true });
  expect(dragged[1].x).toBeGreaterThan(0);
  expect(pad.up(2, 200)).toEqual([{ hold: false }]);
  expect(pad.due()).toBeNull();

  pad.down(3, 10, 10, 1000);
  expect(pad.tick(1450)).toEqual([{ hold: true }]);
  expect(pad.cancel(3)).toEqual([{ hold: false }]);
  pad.down(4, 10, 10, 2000);
  pad.tick(2450);
  expect(pad.reset()).toEqual([{ hold: false }]);
});

test("two fingers turn the wheel, along one direction", () => {
  const pad = mouser();
  pad.down(1, 100, 200, 0);
  pad.down(2, 160, 200, 10);
  const turned: object[] = [];
  for (let i = 1; i <= 6; i++) {
    turned.push(...pad.move(1, 100 + i, 200 - 10 * i, 20 * i), ...pad.move(2, 160 + i, 200 - 10 * i, 20 * i + 1));
  }
  // Fingers up: the page follows them, so the wheel turns down.
  expect(turned).toEqual([{ w: -120 }, { w: -120 }]);
  expect([...pad.up(1, 200), ...pad.up(2, 210)]).toEqual([]);
});

const sheet = readFileSync(new URL("../../internal/phone/page/phone.css", import.meta.url), "utf8").replaceAll("\r", "");

/** The variables of a theme of the phone, over those that all share. */
function variables(name: string) {
  const found: Record<string, string> = {};
  for (const [, selectors, body] of sheet.matchAll(/^((?::root|\[data-theme)[^{]*)\{([^}]*)\}/gm)) {
    if (selectors!.includes(`="${name}"`) || selectors!.trim() === ":root,\n[data-theme]") {
      for (const [, key, value] of body!.matchAll(/^\s*(--[\w-]+|color-scheme): (.*);$/gm)) found[key!] = value!;
    }
  }
  return found;
}

/** oklch(l c h) on a screen of sRGB: the three parts, without their gamma. */
function linear(l: number, c: number, h: number) {
  const [a, b] = [c * Math.cos((h * Math.PI) / 180), c * Math.sin((h * Math.PI) / 180)];
  const [x, y, z] = [l + 0.3963377774 * a + 0.2158037573 * b, l - 0.1055613458 * a - 0.0638541728 * b, l - 0.0894841775 * a - 1.291485548 * b].map((v) => v ** 3);
  return [
    4.0767416621 * x! - 3.3077115913 * y! + 0.2309699292 * z!,
    -1.2684380046 * x! + 2.6097574011 * y! - 0.3413193965 * z!,
    -0.0041960863 * x! - 0.7034186147 * y! + 1.707614701 * z!,
  ].map((v) => Math.min(1, Math.max(0, v)));
}
const light = ([r, g, b]: number[]) => 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
const luminance = (l: number, c: number, h: number) => light(linear(l, c, h));
/** One colour over another, as a browser mixes them: with their gamma. */
function over(top: number[], bottom: number[], alpha: number) {
  const encoded = (v: number) => (v <= 0.0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - 0.055);
  const decoded = (v: number) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
  return top.map((v, i) => decoded(alpha * encoded(v) + (1 - alpha) * encoded(bottom[i]!)));
}

const rgb = (value: string) => {
  const [l, c, h = 0] = /oklch\(([^)/]+)/.exec(value)![1]!.trim().split(/\s+/).map(Number);
  return linear(l!, c!, h);
};
const colour = (value: string) => light(rgb(value));
const contrast = (one: number, other: number) => (Math.max(one, other) + 0.05) / (Math.min(one, other) + 0.05);

test("the phone has every theme of the TV, by its name", () => {
  expect(themes).toEqual(themeNames);
  const required = Object.keys(variables("velvet"));
  for (const name of themeNames) {
    const block = sheet.match(new RegExp(`\\[data-theme="${name}"\\] \\{[^}]*\\}`))?.[0] ?? "";
    for (const key of ["color-scheme", "--ground", "--ink", "--ok", "--voice", "--lit-l"]) expect(block, `${name} ${key}`).toContain(`${key}:`);
    for (const key of required) expect(variables(name), `${name} ${key}`).toHaveProperty([key]);
    for (const language of ["fr", "en"]) expect(all[language].tv.looks.names[name], `${name} in ${language}`).toBeTruthy();
  }
});

test.each(themeNames)("what is written is read in %s", (name) => {
  const theme = variables(name);
  const low = (ink: string, grounds: string[], least = 4.5) => {
    for (const ground of grounds) {
      expect(contrast(colour(theme[`--${ink}`]!), colour(theme[`--${ground}`]!)), `--${ink} on --${ground}`).toBeGreaterThanOrEqual(least);
    }
  };
  low("ink", ["ground", "body-high", "body-low", "key", "key-low"]);
  low("ink-soft", ["ground", "body-high", "body-low"]);
  low("wrong", ["ground", "body-high", "body-low"]);
  low("ok-ink", ["ok", "ok-low"]);
  low("voice-ink", ["voice", "voice-low"]);
  // Big signs: the OK key and an arrow that lights up, on the pad.
  low("ok", ["ground", "body-low", "key-low"], 3);
  // The arrows and the pointer at rest, which let their ground show.
  const faint = Number(sheet.match(/\.touch > svg \{[^}]*opacity: ([\d.]+)/)![1]);
  for (const ground of ["body-low", "key-low"]) {
    const under = rgb(theme[`--${ground}`]!);
    expect(contrast(light(over(rgb(theme["--ink-soft"]!), under, faint)), light(under)), `an arrow on --${ground}`).toBeGreaterThanOrEqual(3);
  }
  // The wide buttons of a sheet have a share of the ink over its ground.
  const share = Number(sheet.match(/--press: color-mix\(in oklab, var\(--ink\) (\d+)%/)![1]) / 100;
  const button = light(over(rgb(theme["--ink"]!), rgb(theme["--body-low"]!), share));
  for (const written of ["ink", "wrong"]) expect(contrast(colour(theme[`--${written}`]!), button), `--${written} on a button`).toBeGreaterThanOrEqual(4.5);
  // The soft words of a screen lie on what the theme draws over its ground.
  for (const [wash, alpha] of (theme["--page"] ?? "").matchAll(/oklch\([^)/]+\/ ([\d.]+)\)/g)) {
    const there = light(over(rgb(wash), rgb(theme["--ground"]!), Number(alpha)));
    expect(contrast(colour(theme["--ink-soft"]!), there), `--ink-soft on ${wash}`).toBeGreaterThanOrEqual(4.5);
  }
  // The doors and the tiles of the applications, whatever their hue.
  const ink = colour(theme["--ink"]!);
  const [rest, restC, lit, litC, deep] = ["--rest-l", "--rest-c", "--lit-l", "--lit-c", "--deep"].map((key) => Number(theme[key]));
  for (let hue = 0; hue < 360; hue += 15) {
    for (const field of [luminance(rest!, restC!, hue), luminance(lit!, litC!, hue), luminance((lit! * (1 + deep!)) / 2, litC!, hue)]) {
      expect(contrast(ink, field), `ink on the field of ${hue}`).toBeGreaterThanOrEqual(4.5);
    }
  }
});

test("a theme that the phone does not know gives the usual one", () => {
  expect(shown("", "nordic")).toBe("nordic");
  expect(shown("daylight", "nordic")).toBe("daylight");
  expect(shown("", "autumn")).toBe("velvet");
  expect(shown("gone", "oled")).toBe("oled");
  expect(shown("", "")).toBe("velvet");
});
