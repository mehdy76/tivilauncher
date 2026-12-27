import { afterAll, beforeEach, describe, expect, test, vi } from "vitest";
import type { Backend } from "../../backend";
import t from "../../i18n/fr";
import type { Direction } from "../../layouts";
import type { Entry } from "../../screens/entry.svelte";
import type { Snapshot } from "../../types";
import { SeerrPage } from "./page.svelte";
import { seerrTextsFor } from "./texts";
import type { Availability, Calls, Detail, Quality, Request, Title } from "./types";

const text = seerrTextsFor(t);
const film = (id: number, more: Partial<Title> = {}): Title => ({ kind: "movie", id, title: `Film ${id}`, year: 2020, poster: "", availability: "none", ...more });
const films = (from: number, count = 20) => Array.from({ length: count }, (_, i) => film(from + i));
const request = (id: number, more: Partial<Request> = {}): Request =>
  ({ id, title: film(id), state: "pending", seasons: [], by: "", created: "", progress: -1, fourK: false, cancellable: true, ...more });
const full = (id: number, more: Partial<Detail> = {}): Detail =>
  ({ ...film(id), availability4k: "none", overview: "", backdrop: "", minutes: 0, genres: [], rating: 0, seasons: [], requests: [], about: { released: "", digital: "", next: "", state: "", votes: 0, tagline: "", by: [], cast: [] }, ...more });
const hd: Quality = { server: 1, profile: 4, name: "HD-1080p", fourK: false, usual: true };
const sd: Quality = { ...hd, profile: 2, name: "SD", usual: false };
const uhd: Quality = { server: 2, profile: 5, name: "Ultra-HD", fourK: true, usual: true };

type Answers = { [Method in keyof Calls]: (argument: Calls[Method]["argument"]) => unknown };
let page: SeerrPage;
let snapshot: Snapshot;
let entry: Entry | undefined;
let calls: string[];
let answers: Answers;
let fromSettings: boolean;

const offline = () => Promise.reject(new Error("offline"));
const settle = () => new Promise((done) => setTimeout(done));
const directions: Record<string, Direction> = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right" };
vi.useFakeTimers({ toFake: ["Date"] });
afterAll(() => void vi.useRealTimers());
const wait = (milliseconds: number) => vi.setSystemTime(Date.now() + milliseconds);
/** Someone who looks before pressing. */
async function press(...keys: string[]): Promise<void> {
  for (const key of keys) {
    wait(1000);
    await quickly(key);
  }
}
/** Like App.svelte: a line being typed comes first. */
async function quickly(...keys: string[]): Promise<void> {
  for (const name of keys) {
    const event = { key: directions[`Arrow${name}`] ? `Arrow${name}` : name, repeat: false };
    if (entry) entry.press(event, directions[event.key]);
    else page.press(event, directions[event.key]);
    await settle();
  }
}
async function type(line: string): Promise<void> {
  entry!.write(line);
  entry!.submit();
  await settle();
}
const focused = () => page.view.rows.flatMap(({ cells }) => cells).find(({ focused }) => focused)?.key;
const chip = () => page.view.chips.find(({ focused }) => focused)?.id;
const current = () => page.view.chips.find(({ current }) => current)?.id;
const sent = (method: string) => calls.filter((call) => call.startsWith(`${method} `));
/** A promise to be answered later. */
function later<T>() {
  let answer = (_: T) => {};
  return { promise: new Promise<T>((done) => (answer = done)), answer: (value: T) => (answer(value), settle()) };
}
async function start(): Promise<void> {
  page.opened(snapshot);
  if (page.live) page.load();
  await settle();
}

beforeEach(async () => {
  calls = [];
  entry = undefined;
  fromSettings = false;
  answers = {
    connect: () => "",
    forget: () => null,
    browse: ({ page }) => ({ items: films((page - 1) * 20), page, pages: 5 }),
    search: () => ({ items: [film(900), film(901)], page: 1, pages: 1 }),
    title: ({ kind, id }) => ({ ...full(id, { kind }), genres: null, seasons: null, requests: null }),
    requests: () => ({ items: [request(1), request(2), request(3)], page: 1, pages: 1 }),
    qualities: () => [],
    ratings: () => ({ critics: 0, audience: 0, imdb: 0 }),
    request: () => "",
    cancel: () => true,
  };
  snapshot = {
    screen: "seerr", ui: { keyboard: "azerty" }, apps: [], settings: { unsaved: false }, stage: { layer: "" }, seerr: { address: "http://nas:5055", status: "ready", ideas: { movies: null, series: null } },
  } as unknown as Snapshot;
  const backend = {
    show: async (screen: string) => void calls.push(`show ${screen}`),
    closeScreen: async () => void calls.push("close"),
    callModule: async (_: string, method: keyof Calls, argument: never) => {
      calls.push(`${method} ${JSON.stringify(argument)}`);
      return answers[method](argument);
    },
  } as unknown as Backend;
  page = new SeerrPage({
    backend, snapshot: () => snapshot, t: () => t, now: () => new Date(), dictate: () => {},
    entry: () => entry, setEntry: (next) => (entry = next), fromSettings: () => fromSettings,
  });
  await start();
});

describe("the lists", () => {
  test("the arrows go through the posters, and up to the chips", async () => {
    expect(focused()).toBe("movie0");
    await press("Right", "Down");
    expect(focused()).toBe("movie7");
    await press("Up", "Up");
    expect(chip()).toBe("trending");
    expect(focused()).toBeUndefined();
    await press("Down");
    expect(focused()).toBe("movie1");
  });

  test("a chip shows its list as soon as it has the focus, and OK goes to the titles", async () => {
    await press("Up", "Right");
    expect(sent("browse").at(-1)).toContain("movies");
    expect([chip(), current()]).toEqual(["movies", "movies"]);
    await press("Enter");
    expect(focused()).toBe("movie0");
  });

  test("the next page comes when the focus nears the end, without any title twice", async () => {
    answers.browse = ({ page }) => ({ items: films((page - 1) * 19), page, pages: 3 });
    expect(sent("browse")).toHaveLength(1);
    await press("Down", "Down", "Down", "Down", "Down", "Down", "Down", "Down", "Down", "Down", "Down");
    expect(sent("browse")).toHaveLength(3);
    const keys = page.view.rows.flatMap(({ cells }) => cells.map(({ key }) => key));
    expect(new Set(keys).size).toBe(keys.length);
    expect(focused()).toBe("movie54");
  });

  test("a film and a series may share a number", async () => {
    answers.browse = () => ({ items: [film(1), film(1, { kind: "tv" })], page: 1, pages: 1 });
    await start();
    expect(page.view.rows[0]!.cells).toHaveLength(2);
  });

  test("a page that fails stays under the titles, and Down asks again", async () => {
    const { browse } = answers;
    answers.browse = offline;
    await press("Down");
    expect(page.view).toMatchObject({ end: { alert: true }, message: undefined });
    const asked = sent("browse").length;
    await press("Right", "Left");
    expect(sent("browse")).toHaveLength(asked);
    answers.browse = browse;
    await press("Down");
    expect(page.view.end).toBeUndefined();
    expect(sent("browse").length).toBeGreaterThan(asked);
  });

  test("a list that failed is asked for again with OK", async () => {
    const { browse } = answers;
    answers.browse = offline;
    await press("Up", "Right");
    expect(page.view.message?.title).toBe(text.failedTitle);
    answers.browse = browse;
    await press("Enter");
    expect(page.view.message).toBeUndefined();
  });

  test("the answer of a list that was left goes nowhere else", async () => {
    const movies = later();
    const { browse } = answers;
    answers.browse = (argument) => (argument.list === "movies" ? movies.promise : browse(argument));
    await press("Up", "Right", "Right");
    expect(current()).toBe("series");
    await movies.answer({ items: [film(500)], page: 1, pages: 1 });
    expect(page.view.rows[0]!.cells[0]!.key).toBe("movie0");
  });

  test("an idea of Discover opens on its page, and nothing is requested", async () => {
    const idea = { ...film(7), backdrop: "" };
    snapshot = { ...snapshot, seerr: { ...snapshot.seerr, ideas: { movies: [idea], series: null } } };
    calls = [];
    page.show("movie7");
    page.opened(snapshot);
    await settle();
    expect(page.detail.name).toBe("Film 7");
    expect(sent("request")).toEqual([]);
    // Back: the lists, then once more to leave.
    await press("Escape");
    expect(page.detailOpen).toBe(false);
    // Only once.
    page.opened(snapshot);
    expect(page.detailOpen).toBe(false);
  });

  test("a server that is away is tried again with OK", async () => {
    snapshot = { ...snapshot, seerr: { ...snapshot.seerr, status: "offline" } };
    page.opened(snapshot);
    await settle();
    // Once by itself: the answer may tell that it is back.
    expect(sent("browse")).toHaveLength(2);
    page.opened({ ...snapshot, seerr: { ...snapshot.seerr, status: "ready" } });
    calls = [];
    await press("Down");
    expect(calls).toEqual([]);
    await press("Enter");
    expect(sent("browse")).toHaveLength(1);
  });

  test("without the server, the lists that are there can still be reached", async () => {
    answers.browse = ({ list }) => (list === "movies" ? offline() : { items: films(0), page: 1, pages: 1 });
    await press("Up", "Right");
    snapshot = { ...snapshot, seerr: { ...snapshot.seerr, status: "offline" } };
    expect(page.view).toMatchObject({ panel: undefined, message: { title: text.panels.offline.title } });
    await press("Left");
    expect([current(), page.view.message]).toEqual(["trending", undefined]);
  });

  test("a list that was empty is really read again", async () => {
    answers.browse = () => ({ items: null, page: 1, pages: 1 });
    await start();
    snapshot = { ...snapshot, seerr: { ...snapshot.seerr, status: "offline" } };
    answers.browse = () => ({ items: films(0), page: 1, pages: 1 });
    await press("Enter");
    expect(focused()).toBe("movie0");
  });

  test("pages without any title are gone through, a few at a time", async () => {
    answers.browse = ({ page }) => ({ items: page < 4 ? null : films(0, 3), page, pages: 4 });
    calls = [];
    await start();
    expect([sent("browse").length, focused()]).toEqual([4, "movie0"]);
    answers.browse = ({ page }) => ({ items: [], page, pages: 100 });
    calls = [];
    await start();
    expect(sent("browse")).toHaveLength(5);
  });

  test.each(["unconfigured", "refused"] as const)("%s, OK opens the screen of the server", async (status) => {
    snapshot = { ...snapshot, seerr: { ...snapshot.seerr, address: "", status } };
    await press("Enter");
    expect(calls.at(-1)).toBe("show seerrserver");
    await press("Escape");
    expect(calls.at(-1)).toBe("close");
  });

  test("asked for aloud, it starts again from the default list", async () => {
    await press("Up", "Right", "Enter", "Enter");
    page.asked();
    await settle();
    expect([current(), focused(), page.detailOpen]).toEqual(["trending", "movie0", false]);
  });
});

describe("the search", () => {
  const search = async (line: string) => {
    await press("Up", "Left", "Enter");
    await type(line);
  };

  test("shows its results, and Back leads to the list that was there", async () => {
    await press("Up", "Right", "Enter", "Right");
    await press("Up", "Left", "Left", "Right", "Left", "Enter");
    await type("dune");
    expect(sent("search")).toEqual(['search {"text":"dune","page":1}']);
    expect([current(), focused()]).toEqual(["search", "movie900"]);
    await press("Escape");
    expect(current()).toBe("trending");
    expect(calls).not.toContain("close");
    await press("Escape");
    expect(calls.at(-1)).toBe("close");
  });

  test("Back leaves the line without searching", async () => {
    await press("Up", "Left", "Enter", "Escape");
    expect(entry).toBeUndefined();
    expect(sent("search")).toEqual([]);
    expect(chip()).toBe("search");
  });

  test("an empty line is not searched", async () => {
    await search(" ");
    expect(page.search).toMatchObject({ message: text.search.short, alert: true });
    expect(sent("search")).toEqual([]);
  });

  test("the late results of the search before are not shown", async () => {
    const first = later();
    answers.search = ({ text }) => (text === "un" ? first.promise : { items: [film(2)], page: 1, pages: 1 });
    await search("un");
    await press("Escape");
    await search("deux");
    await first.answer({ items: [film(1)], page: 1, pages: 1 });
    expect(page.view.rows[0]!.cells.map(({ key }) => key)).toEqual(["movie2"]);
  });

  test("without a result, OK searches for something else", async () => {
    answers.search = () => ({ items: null, page: 1, pages: 0 });
    await search("xyz");
    expect(page.view.message?.title).toBe(text.noneFound("xyz"));
    await press("Enter");
    expect(entry?.value).toBe("xyz");
  });
});

describe("a title", () => {
  test("Back comes to the same poster", async () => {
    await press("Down", "Right", "Enter");
    expect(page.detailOpen).toBe(true);
    await press("Escape");
    expect([page.detailOpen, focused()]).toEqual([false, "movie7"]);
    expect(calls).not.toContain("close");
  });

  test("is asked for once, however often OK is pressed", async () => {
    const sending = later<string>();
    answers.request = () => sending.promise;
    await press("Enter", "Enter", "Enter");
    page.press({ key: "Enter", repeat: true });
    expect(page.detail.said.text).toBe(text.sending);
    await sending.answer("");
    expect(sent("request")).toEqual(['request {"kind":"movie","id":0,"seasons":[],"quality":null}']);
    expect(page.detail.said).toEqual({ text: text.sent, alert: false });
  });

  test("the poster tells it once it is asked for", async () => {
    const { title } = answers;
    answers.title = async (argument) => ({ ...((await title(argument)) as object), availability: sent("request").length ? "processing" : "none" });
    await press("Enter", "Enter", "Escape");
    expect(page.view.rows[0]!.cells[0]!.mark?.word).toBe(text.marks.processing);
  });

  test("a held OK opens nothing twice", async () => {
    page.press({ key: "Enter", repeat: true });
    expect(page.detailOpen).toBe(false);
  });

  test.each(["quota", "denied", "duplicate", "nothing", "blocked"] as const)("says that it was refused: %s", async (refusal) => {
    answers.request = () => refusal;
    await press("Enter", "Enter");
    expect(page.detail.said).toEqual({ text: text.refusals[refusal], alert: true });
  });

  test("a server that does not answer can be asked again", async () => {
    answers.request = offline;
    await press("Enter", "Enter");
    expect(page.detail.said).toEqual({ text: text.refusals.offline, alert: true });
    answers.request = () => "";
    await press("Enter");
    expect(page.detail.said.text).toBe(text.sent);
  });

  test("that does not come is asked for again with OK", async () => {
    const { title } = answers;
    answers.title = offline;
    await press("Enter");
    expect(page.detail.actions).toMatchObject([{ id: "retry", focused: true }]);
    answers.title = title;
    await press("Enter");
    expect(page.detail.actions).toMatchObject([{ id: "request" }]);
  });

  test("the late answer of the title before is not shown", async () => {
    const first = later();
    const { title } = answers;
    answers.title = (argument) => (argument.id === 0 ? first.promise : title(argument));
    await press("Enter", "Escape", "Right", "Enter");
    await first.answer(full(0, { title: "Trop tard" }));
    expect(page.detail.name).toBe("Film 1");
  });

  test("cancelling asks first, with No focused", async () => {
    answers.title = ({ id }) => full(id, sent("cancel").length ? {} : { availability: "pending", requests: [request(41)] });
    await press("Enter", "Enter");
    expect(page.detail.asks).toMatchObject({ answers: ["Non", "Oui, annuler"], focused: 0 });
    await press("Enter");
    expect(page.detail.asks).toBeUndefined();
    await press("Enter", "Right", "Escape");
    expect([sent("cancel").length, page.detailOpen]).toEqual([0, true]);
    await press("Enter", "Right", "Enter");
    expect(sent("cancel")).toEqual(['cancel {"id":41}']);
    expect(page.detail.said).toEqual({ text: text.cancel.done, alert: false });
    expect(page.detail.actions.map(({ id }) => id)).toEqual(["request"]);
  });

  test("says when it was not cancelled", async () => {
    answers.title = ({ id }) => full(id, { availability: "pending", requests: [request(41)] });
    answers.cancel = () => false;
    await press("Enter", "Enter", "Right", "Enter");
    expect(page.detail.said).toEqual({ text: text.cancel.refused, alert: true });
  });

  test("pressing OK twice on a poster asks for nothing", async () => {
    await press("Enter");
    await quickly("Enter");
    expect(sent("request")).toEqual([]);
    wait(799);
    await quickly("Enter");
    expect(sent("request")).toEqual([]);
    wait(1);
    await quickly("Enter");
    expect(sent("request")).toHaveLength(1);
  });

  test("OK waits as well when the title comes late, or after another try", async () => {
    const { title } = answers;
    const first = later();
    answers.title = () => first.promise;
    await press("Enter");
    wait(5000);
    await first.answer(full(0));
    await quickly("Enter");
    expect(sent("request")).toEqual([]);
    await press("Escape");
    answers.title = offline;
    await press("Enter");
    answers.title = title;
    await press("Enter");
    await quickly("Enter");
    expect([page.detail.actions[0]!.id, sent("request")]).toEqual(["request", []]);
  });

  test("the focus stays on its button when others come, and never falls on one that asks", async () => {
    answers.qualities = () => [hd, uhd];
    answers.title = () => full(0, { availability: "pending", requests: [request(41)] });
    await press("Enter");
    const at = () => page.detail.actions.find(({ focused }) => focused)?.id;
    expect(at()).toBe("cancel");
    answers.title = () => full(0, { requests: [request(41)] });
    wait(5000);
    await page.refresh();
    expect([page.detail.actions[0]!.id, at()]).toEqual(["request", "cancel"]);
    answers.title = () => full(0);
    wait(5000);
    await page.refresh();
    expect(at()).toBe("quality");
    await quickly("Enter");
    expect(page.qualitiesOpen).toBe(false);
    await press("Enter");
    expect([page.qualitiesOpen, sent("request")]).toEqual([true, []]);
  });

  test("a question whose request is gone closes, and says so", async () => {
    answers.title = () => full(0, { availability: "pending", requests: [request(41)] });
    await press("Enter", "Enter", "Right");
    answers.title = () => full(0, { availability: "processing", requests: [request(41, { state: "approved", cancellable: false })] });
    await page.refresh();
    expect(page.detail).toMatchObject({ asks: undefined, said: { text: text.cancel.gone } });
    await press("Enter");
    expect(sent("cancel")).toEqual([]);
  });

  test("a refusal that comes once it was left is told on the list, and does not hold the next title", async () => {
    const sending = later<string>();
    answers.request = ({ id }) => (id === 0 ? sending.promise : "");
    await press("Enter", "Enter", "Escape", "Right", "Enter", "Enter");
    expect(page.detail.said.text).toBe(text.sent);
    await sending.answer("quota");
    expect(page.detail.said.text).toBe(text.sent);
    await press("Escape");
    expect(page.view.note).toBe(text.late.request("Film 0", text.late.why.quota));
    await press("Left");
    expect(page.view.note).toBe("");
  });

  test("a title opened again while its request is on its way is not asked for twice", async () => {
    const sending = later<string>();
    answers.request = () => sending.promise;
    await press("Enter", "Enter", "Escape", "Enter", "Enter");
    expect(page.detail.said.text).toBe(text.sending);
    await sending.answer("denied");
    expect(page.detail.said).toEqual({ text: text.refusals.denied, alert: true });
    expect(sent("request")).toHaveLength(1);
  });
});

describe("the quality", () => {
  const labels = () => page.detail.actions.map(({ label }) => label);
  const at = () => page.detail.actions.find(({ focused }) => focused)?.id;
  beforeEach(() => {
    answers.qualities = () => [hd, sd, uhd];
    calls = [];
  });

  test("is not needed to ask", async () => {
    await press("Enter", "Enter");
    expect(sent("request")).toEqual(['request {"kind":"movie","id":0,"seasons":[],"quality":null}']);
  });

  test("goes with the request, for this title only", async () => {
    await press("Enter", "Right", "Enter");
    expect([page.qualitiesOpen, page.qualityList.focused]).toEqual([true, 0]);
    await press("Down", "Down", "Enter");
    expect([page.qualitiesOpen, at(), labels()[1]]).toEqual([false, "request", "Qualité : SD"]);
    await press("Enter");
    expect(sent("request")).toEqual(['request {"kind":"movie","id":0,"seasons":[],"quality":{"server":1,"profile":2,"fourK":false}}']);
    await press("Escape", "Right", "Enter");
    expect(labels()[1]).toBe("Qualité : par défaut");
  });

  test("Back changes nothing, and by default is really by default", async () => {
    await press("Enter", "Right", "Enter", "Down", "Escape");
    expect([page.qualitiesOpen, page.detailOpen, at(), labels()[1]]).toEqual([false, true, "quality", "Qualité : par défaut"]);
    await press("Enter", "Down", "Enter", "Right", "Enter");
    expect(page.qualityList.focused).toBe(1);
    await press("Up", "Enter", "Enter");
    expect(sent("request")[0]).toContain('"quality":null');
  });

  test("a second press does not go through the list, nor to the request", async () => {
    await press("Enter", "Right", "Enter");
    await quickly("Enter");
    expect(page.qualitiesOpen).toBe(true);
    await press("Down", "Enter");
    await quickly("Enter");
    expect([page.qualitiesOpen, sent("request")]).toEqual([false, []]);
  });

  test("in 4K, only that version is taken", async () => {
    let state: Partial<Detail> = {};
    answers.title = () => full(0, state);
    answers.request = () => ((state = { availability4k: "processing" }), "");
    await press("Enter", "Right", "Enter", "Down", "Down", "Down", "Enter");
    expect(labels()).toEqual(["Demander en 4K", "Qualité : Ultra-HD"]);
    await press("Enter");
    expect(sent("request")[0]).toContain('"quality":{"server":2,"profile":5,"fourK":true}');
    expect([labels(), at()]).toEqual([["Qualité : Ultra-HD"], "quality"]);
    await press("Escape");
    expect(page.view.rows[0]!.cells[0]!.mark).toBeUndefined();
  });

  test("what is there already can be asked for in 4K, in two steps", async () => {
    answers.title = () => full(0, { availability: "available" });
    await press("Enter");
    expect(labels()).toEqual([text.actions["4k"]]);
    await press("Enter");
    expect(page.qualityList.rows.map(({ label }) => label)).toEqual(["Ultra-HD"]);
    expect(sent("request")).toEqual([]);
    await press("Enter");
    expect(labels()).toEqual(["Demander en 4K"]);
    await press("Enter");
    expect(sent("request")).toHaveLength(1);
  });

  test("the seasons of the 4K version are its own", async () => {
    const season = (number: number, availability: Availability, availability4k: Availability) => ({ number, name: "", episodes: 8, availability, availability4k });
    answers.title = () => full(0, { availability: "available", seasons: [season(1, "available", "available"), season(2, "available", "none"), season(3, "available", "none")], kind: "tv" });
    await press("Enter", "Enter", "Enter", "Enter");
    expect(sent("request")[0]).toContain('"seasons":[2,3],"quality":{"server":2');
  });

  test("a late answer moves nothing, and a failure is tried again with the next title", async () => {
    const answer = later<Quality[]>();
    answers.qualities = () => answer.promise;
    answers.title = () => full(0, { requests: [request(41)] });
    await press("Enter", "Right");
    expect(at()).toBe("cancel");
    wait(1000);
    await answer.answer([hd, uhd]);
    expect([page.detail.actions.map(({ id }) => id), at()]).toEqual([["request", "quality", "cancel"], "cancel"]);
    await quickly("Enter");
    expect(page.detail.asks).toBeDefined();
    await press("Escape", "Escape", "Enter");
    expect(sent("qualities")).toHaveLength(1);
    answers.qualities = offline;
    await start();
    await press("Enter", "Escape", "Enter");
    expect(sent("qualities")).toHaveLength(3);
    expect(page.detail.actions.map(({ id }) => id)).toEqual(["request", "cancel"]);
  });

  test("the answer from before the module was opened again is dropped", async () => {
    const answer = later<Quality[]>();
    answers.qualities = () => answer.promise;
    await press("Enter");
    await start();
    await answer.answer([hd, uhd]);
    answers.qualities = offline;
    await press("Enter");
    expect(labels()).toEqual(["Demander"]);
  });
});

describe("the seasons", () => {
  const states: Availability[] = ["available", "none", "none", "pending"];
  beforeEach(async () => {
    answers.browse = () => ({ items: [film(7, { kind: "tv" })], page: 1, pages: 1 });
    answers.title = () => full(7, { kind: "tv", availability: "partial", seasons: states.map((availability, i) => ({ number: i + 1, name: "", episodes: 8, availability, availability4k: "none" })) });
    await start();
    await press("Enter");
    calls = [];
  });

  test("the rest of a series is asked for at once", async () => {
    await press("Enter");
    expect(sent("request")).toEqual(['request {"kind":"tv","id":7,"seasons":[2,3],"quality":null}']);
  });

  test("closing them does not lead OK to the whole series", async () => {
    await press("Right", "Enter", "Escape");
    await quickly("Left", "Enter");
    expect([page.seasonsOpen, sent("request")]).toEqual([false, []]);
  });

  test("are chosen one by one, then sent once", async () => {
    await press("Right", "Enter");
    expect([page.seasonsOpen, page.seasons.focused]).toEqual([true, 2]);
    await press("Down", "Enter", "Up", "Enter", "Enter", "Enter");
    expect(page.seasons.rows[0]!.label).toBe(text.season.send(2));
    await press("Up", "Enter", "Up"); // the first season is there already
    expect(page.seasons.rows[0]!.label).toBe(text.season.send(2));
    await press("Enter");
    await quickly("Enter");
    expect(sent("request")).toEqual(['request {"kind":"tv","id":7,"seasons":[2,3],"quality":null}']);
    expect(page.seasonsOpen).toBe(false);
  });

  test("nothing is sent without any, and Back goes up one level at a time", async () => {
    await press("Right", "Enter", "Up", "Up", "Enter");
    expect(sent("request")).toEqual([]);
    await press("Escape");
    expect([page.seasonsOpen, page.detailOpen]).toEqual([false, true]);
    await press("Escape");
    expect([page.detailOpen, focused()]).toEqual([false, "tv7"]);
  });

  test("a refusal is said there, and keeps what was chosen", async () => {
    answers.request = () => "quota";
    await press("Right", "Enter", "Enter", "Up", "Up", "Enter");
    expect(page.seasons).toMatchObject({ help: text.refusals.quota, alert: true });
    expect(page.seasons.rows[0]!.label).toBe(text.season.send(1));
  });
});

describe("the requests", () => {
  beforeEach(() => press("Up", "Right", "Right", "Right", "Right", "Enter"));

  test("are read again without moving the focus", async () => {
    await press("Down");
    expect([page.watching, focused()]).toEqual([true, "2"]);
    answers.requests = () => ({ items: [request(9), request(1), request(2, { progress: 0.5 }), request(3)], page: 1, pages: 1 });
    await page.refresh();
    expect(focused()).toBe("2");
    expect(page.view.rows[2]!.cells[0]!.progress?.done).toBe(0.5);
    answers.requests = offline;
    await page.refresh();
    expect(page.view.rows).toHaveLength(4);
  });

  test("open their title", async () => {
    await press("Down", "Enter");
    expect(sent("title").at(-1)).toBe('title {"kind":"movie","id":2}');
    await press("Escape");
    expect(focused()).toBe("2");
  });

  test("cancel the one that was opened, not the latest of the title", async () => {
    answers.title = () => full(2, { availability: "pending", requests: [request(9, { by: "Camille" }), request(2, { by: "Paul" })] });
    await press("Down", "Enter");
    expect(page.detail.request).toBe(text.by("Paul"));
    await press("Enter");
    expect(page.detail.asks?.text).toContain("Paul");
    await press("Right", "Enter");
    expect(sent("cancel")).toEqual(['cancel {"id":2}']);
  });

  test("are only watched while they show", async () => {
    snapshot = { ...snapshot, stage: { ...snapshot.stage, layer: "app" } };
    expect(page.watching).toBe(false);
    snapshot = { ...snapshot, stage: { ...snapshot.stage, layer: "" }, screen: "" };
    expect(page.watching).toBe(false);
  });
});

describe("the mouse", () => {
  test("reaches the posters and the chips", async () => {
    page.point(3, 0);
    expect(focused()).toBe("movie3");
    page.point(2, 1);
    expect(current()).toBe("movies");
  });
});

describe("the server", () => {
  const open = async (address: string, status: Snapshot["seerr"]["status"] = "ready") => {
    snapshot = { ...snapshot, screen: "seerrserver", seerr: { ...snapshot.seerr, address, status } };
    calls = [];
    await start();
  };

  test("is connected with its address, then its key", async () => {
    await open("", "unconfigured");
    expect(page.server.keyboard).toMatchObject({ title: text.server.addressTitle, value: "" });
    await type("192.168.1.10");
    expect(page.server.keyboard).toMatchObject({ title: text.server.keyTitle, value: "", message: text.server.keyHint });
    await type("k".repeat(70) + "\n");
    expect(calls).toEqual([`connect {"address":"192.168.1.10","key":"${"k".repeat(70)}"}`, "show seerr"]);
  });

  test("the settings get the user back", async () => {
    fromSettings = true;
    await open("", "unconfigured");
    await type("nas");
    await type("cle");
    expect(calls.at(-1)).toBe("show settings");
  });

  test("nothing empty is sent", async () => {
    await open("", "unconfigured");
    await type("");
    expect(page.server.keyboard).toMatchObject({ message: text.server.addressMissing, alert: true });
    await type("nas");
    await type("");
    expect(page.server.keyboard).toMatchObject({ message: text.server.keyMissing, alert: true });
    expect(calls).toEqual([]);
  });

  test("an address to correct does not lose the key", async () => {
    await open("", "unconfigured");
    answers.connect = () => "offline";
    await type("nas");
    await type("cle");
    expect(page.server.keyboard).toMatchObject({ title: text.server.addressTitle, value: "nas", message: text.server.results.offline, alert: true });
    answers.connect = () => "";
    await type("2");
    expect(calls.slice(-2)).toEqual(['connect {"address":"nas2","key":"cle"}', "show seerr"]);
  });

  test("a key that is refused is typed again", async () => {
    await open("", "unconfigured");
    answers.connect = () => "key";
    await type("nas");
    await type("cle");
    expect(page.server.keyboard).toMatchObject({ title: text.server.keyTitle, message: text.server.results.key, alert: true });
    answers.connect = offline;
    await type("2");
    expect(page.server.keyboard.message).toBe(text.server.results.failed);
  });

  test("the key is kept for the same address only, and never shown", async () => {
    await open("http://nas:5055");
    await press("Enter");
    expect(entry?.value).toBe("http://nas:5055");
    entry!.submit();
    expect(page.server.keyboard).toMatchObject({ value: "", message: text.server.keyKept });
    await press("Escape");
    await type("6");
    expect(page.server.keyboard.message).toBe(text.server.keyHint);
    await press("Escape", "Escape");
    expect(entry).toBeUndefined();
    await press("Down", "Enter");
    await type("");
    expect(calls).toEqual(['connect {"address":"http://nas:5055","key":""}', "show seerr"]);
  });

  test("a key that the server refuses is not kept", async () => {
    await open("http://nas:5055", "refused");
    await press("Enter");
    expect(page.server.keyboard).toMatchObject({ title: text.server.keyTitle, message: text.server.keyHint });
  });

  test("is only forgotten once it is confirmed", async () => {
    await open("http://nas:5055");
    await press("Down", "Down", "Enter");
    expect(page.server.menu.asks?.focused).toBe(0);
    await press("Enter");
    expect(calls).toEqual([]);
    await press("Enter", "Right", "Enter");
    expect(calls).toEqual(["forget null", "show seerr"]);
  });

  test("an answer that comes after the screen was left is ignored", async () => {
    const answer = later();
    answers.connect = () => answer.promise;
    await open("", "unconfigured");
    await type("nas");
    await type("cle");
    entry = undefined;
    await answer.answer("");
    expect(calls).not.toContain("show seerr");
  });
});
