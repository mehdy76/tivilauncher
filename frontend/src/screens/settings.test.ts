import { note } from "../newVersion.svelte";
import { buildNote, isInstallable } from "./build";
import { beforeEach, describe, expect, test } from "vitest";
import type { Backend } from "../backend";
import { languages } from "../i18n";
import fr from "../i18n/fr";
import type { Direction } from "../layouts";
import type { Snapshot } from "../types";
import { settingsOf, type Choices, type Setting } from "./build";
import { rowOrder } from "./discover";
import type { AppEntry } from "../desktop/backend";
import { buildSettings, linesOf, pathTo } from "./settings";
import type { PcApi, PcState } from "./settingsPc";
import { SettingsPage } from "./settingsPage.svelte";

const choices: Choices = { language: { fr: "Français", en: "English" }, theme: ["velvet", "graphite", "glass", "oled"], layout: ["columns", "shelf"], keyboard: ["azerty", "qwerty"] };
const { menu: words } = fr.settings;

const snapshotOf = () =>
  ({
    apps: [], photos: { status: "unconfigured" }, files: { phones: false },
    ui: { language: "fr", theme: "graphite", layout: "columns", keyboard: "azerty" },
    weather: { place: null },
    games: { best: {} },
    tesla: { domain: "", client: false, secret: false, key: false, signing: false, signedIn: false, problem: "", cars: [], chosen: 0, car: null, asleep: false, busy: "" },
    qbittorrent: { url: "" },
    seerr: { address: "", status: "unconfigured", ideas: { movies: null, series: null } },
    news: { feeds: [{ enabled: true }, { enabled: false }] },
    jellyfin: { status: "unconfigured" },
    youtube: { status: "signed-out" },
    twitch: { status: "ready" },
    assistant: { model: "a" },
    phone: { enabled: false },
    connections: {
      wifi: { status: "on", hidden: false, connected: true, address: "192.168.1.20", networks: [{ id: "a", name: "Maison", signal: 90, security: "key", known: true, inReach: true, connected: true }], joining: "" },
      ethernet: null,
      bluetooth: { status: "off", devices: null, found: null, searching: false, pairing: { id: "", name: "", ask: "", code: "" } },
    },
    cast: { name: "TiviLauncher (SALON)", networks: null, card: "", airplay: { on: false, asks: true, status: "" }, miracast: { on: false, asks: true, status: "" } },
    browser: { blocker: true, search: "duckduckgo", cookies: "hidden" },
    settings: {
      chat: false, streams: "fr", streamCards: "each", engine: "ollama", models: ["a", "b"], voices: ["estelle", "fabien"], voice: "estelle", recognitions: ["auto", "fast", "accurate"], recognition: "auto", autoUpdate: false, shortcuts: true, remoteNoise: "normal", gibbon: "sometimes", scream: "off", unsaved: false, server: "",
      apps: [{ id: "a", name: "Kodi", hidden: false, installed: true }, { id: "b", name: "VLC", hidden: true, installed: false }],
    },
    update: { status: "current", current: "1.2.0", available: "1.3.0" },
  }) as unknown as Snapshot;

let snapshot: Snapshot;
beforeEach(() => void (snapshot = snapshotOf()));

const app = (id: string, more: Partial<AppEntry> = {}): AppEntry => ({ id, name: id, exe: `C:\\${id}.exe`, args: "", view: "", url: "", source: "", icon: "", hue: 30, hidden: false, ...more });
const pcOf = (): PcState => ({
  name: "SALON", installed: true, boots: false, pending: false, keys: { claude: false, groq: true }, youtube: true, builtInYouTube: true, clientId: "", builtInTwitch: true,
  apps: [app("a"), app("b", { icon: "steam" }), app("c", { view: "twitch", exe: "" })], startup: [{ exe: "C:\\vpn.exe", args: "" }], photos: ["D:\\Photos"],
});
let pc: PcState;
const settle = () => new Promise((done) => setTimeout(done));
const lines = () => settingsOf(snapshot, choices, pc);
const fail = { id: "", reason: "" };

/** Its line, focused. */
function lineOf(id: Setting["id"], t = fr, failed = fail) {
  const { menu } = lines().find((setting) => setting.id === id)!;
  const focused = linesOf(snapshot, choices, menu, pc).findIndex((setting) => setting.id === id);
  const view = buildSettings(snapshot, choices, { pages: [{ menu }], focused, saving: false, failed, pc: { state: pc, failed: fail } as never }, t);
  return { ...view.rows[focused]!, help: view.help, alert: view.alert };
}

beforeEach(() => void (pc = pcOf()));

describe("the options", () => {
  const before = [
    "theme", "layout", "motion", "scale", "highlight", "transparency", "language", "saver", "saverDelay", "saverTry", "evening", "eveningFrom", "eveningUntil", "eveningTheme",
    "apps", "weatherOff", "discoverOff", "city", "youtube", "twitch", "chat", "streams", "streamCards", "server", "jellyfin", "qbittorrent-setup", "seerrserver",
    "engine", "model", "voice", "recognition", "feeds", "ads", "cookies", "search", "phone", "keyboard", "wifi", "ethernet", "bluetooth", "update", "autoUpdate", "stats",
  ];

  test("of the eight menus of before are all there, once", () => {
    snapshot.ui.evening = true;
    snapshot.settings.engine = "groq"; // with Ollama, the model has a page of its own
    const ids = lines().map(({ id }) => id as string);
    expect(before.filter((id) => !ids.includes(id))).toEqual([]);
    expect(new Set(ids).size).toBe(ids.length);
  });

  test("of the window of the PC have joined them", () => {
    snapshot.configError = true;
    pc.pending = true;
    const ids = lines().map(({ id }) => id as string);
    for (const id of ["repair", "restart", "apps", "start", "reset", "uninstall", "groqKey", "claudeKey", "localModel", "ownYouTube", "forgetYouTube", "ownTwitch", "photos", "phoneFiles"]) expect(ids).toContain(id);
  });

  test("are all reached from the first list, and no page is empty", () => {
    const pages = new Set(["root", ...lines().flatMap((line) => ("opens" in line ? [line.opens] : []))]);
    for (const { id, menu } of lines()) expect(pages, id).toContain(menu);
    for (const page of pages) expect(lines().some(({ menu }) => menu === page), page).toBe(true);
  });

  test("of a group are together", () => {
    for (const menu of new Set(lines().map((line) => line.menu))) {
      const groups = linesOf(snapshot, choices, menu, pc).map(({ group }) => group);
      expect(groups.filter((group, i) => i === 0 || group !== groups[i - 1])).toHaveLength(new Set(groups).size);
    }
  });

  test("about cookies show only when something can hide the banners", () => {
    expect(lineOf("cookies").value).toBe("Masqués");
    snapshot.browser.cookies = "";
    expect(lines().some(({ id }) => id === "cookies")).toBe(false);
  });

  test.each(Object.entries(languages))("%s words them all", (_, t) => {
    for (const { id } of lines()) {
      expect(lineOf(id, t).label, id).toBeTruthy();
      expect(lineOf(id, t).help, id).toBeTruthy();
    }
  });

  test.each(Object.entries(languages))("%s says where the receivers stand", (_, t) => {
    const { castStates, castReasons } = t.settings.menu;
    for (const id of ["airplay", "miracast"] as const) {
      snapshot.cast[id] = { on: false, asks: true, status: "" };
      expect(lineOf(id, t)).toMatchObject({ value: t.settings.no, on: false, alert: false });
      expect(lineOf(id, t).help).toContain("TiviLauncher (SALON)");
      for (const status of ["starting", "waiting", "asking", "showing"] as const) {
        snapshot.cast[id] = { on: true, asks: true, status };
        expect(lineOf(id, t)).toMatchObject({ value: castStates[status], on: true, alert: false });
      }
      for (const reason of ["wifi", "unsupported", "busy", "policy", "failed"] as const) {
        snapshot.cast[id] = { on: true, asks: true, status: "failed", reason };
        expect(lineOf(id, t)).toMatchObject({ help: castReasons[reason], problem: true, alert: true });
      }
      snapshot.cast[id] = { on: true, asks: true, status: "failed" };
      expect(lineOf(id, t).help).toBe(castReasons.failed);
    }
    snapshot.cast.airplay = { on: true, asks: true, status: "downloading", percent: 42 };
    expect(lineOf("airplay", t).value).toContain("42");
    snapshot.cast.airplay = { on: true, asks: true, status: "missing", reason: "failed" };
    expect(lineOf("airplay", t)).toMatchObject({ value: castStates.missing, help: castReasons.missing });
  });

  test("the model in use is always among the choices", () => {
    const values = (model: string, models: string[] | null) => {
      snapshot.settings.engine = "groq";
      snapshot.assistant.model = model;
      snapshot.settings.models = models;
      return lines().find(({ id }) => id === "model");
    };
    expect(values("a", null)).toMatchObject({ values: ["a"], value: "a" });
    expect(values("a", ["b", "a"])).toMatchObject({ values: ["b", "a"] });
    expect(values("c", ["b", "a"])).toMatchObject({ values: ["c", "b", "a"] });
  });

  test("tell why they cannot be used, and what to do", () => {
    expect(lineOf("voice")).toMatchObject({ value: fr.settings.names.estelle, opens: true, disabled: false, alert: false });
    expect(lineOf("jellyfin")).toMatchObject({ value: fr.settings.unconfigured, disabled: true, help: words.reasons.jellyfin, alert: true });
    snapshot.settings.voices = null;
    snapshot.settings.voice = "off";
    expect(lineOf("voice")).toMatchObject({ value: fr.settings.voiceMissing, disabled: true, help: words.reasons.voiceMissing });
    snapshot.ui.language = "en";
    expect(lineOf("voice")).toMatchObject({ value: fr.settings.voiceLanguage, help: words.reasons.voiceLanguage });
    snapshot.settings.engine = "claude";
    expect(lineOf("engine")).toMatchObject({ help: words.reasons.noKey, alert: true });
    snapshot.settings.models = null;
    expect(lineOf("model")).toMatchObject({ value: "a", disabled: true, help: words.reasons.models });
    snapshot.twitch.status = "offline";
    expect(lineOf("twitch")).toMatchObject({ value: words.states.offline, problem: true, help: words.reasons.offline, action: fr.settings.signOut });
    expect(lineOf("theme", fr, { id: "theme", reason: "" })).toMatchObject({ help: words.reasons.failed, alert: true });
  });

  test.each(Object.entries(languages))("%s words every step of an update", (_, t) => {
    const actions = { current: t.settings.check, offline: t.settings.check, ready: t.settings.install("1.3.0"), failed: t.settings.install("1.3.0") };
    for (const status of ["off", "current", "checking", "downloading", "ready", "installing", "offline", "failed"] as const) {
      snapshot.update.status = status;
      expect(lineOf("update", t).value).toBeTruthy();
      expect(lineOf("update", t).action ?? "").toBe((actions as Record<string, string>)[status] ?? "");
      expect(lineOf("card", t).badge).toBe(status === "ready" || status === "failed" ? "1" : undefined);
    }
  });

  test("the first list tells what is behind its lines", () => {
    expect(lineOf("card")).toMatchObject({ label: "SALON", note: "TiviLauncher 1.2.0", card: true });
    expect(lineOf("page-twitch").value).toBe(fr.settings.signedIn);
    expect(lineOf("page-youtube").value).toBe(fr.settings.signedOut);
    expect(lineOf("wifi").value).toBe("Maison");
    expect(lineOf("page-display")).toMatchObject({ value: "Graphite", opens: true });
  });

  test("the screens that they open tell the way back", () => {
    expect(pathTo("server", snapshot, choices, fr)).toBe("Réglages › Jellyfin");
    expect(pathTo("wifi", snapshot, choices, fr)).toBe("Réglages");
    expect(pathTo("stats", snapshot, choices, fr)).toBe("Réglages › Général");
    expect(pathTo("weather", snapshot, choices, fr)).toBe("");
  });
});

describe("the settings page", () => {
  const arrows: Record<string, Direction> = { up: "up", down: "down", left: "left", right: "right" };
  let calls: string[] = [];
  let setOption = (): Promise<void> => Promise.resolve();
  let answer: string | boolean = "";
  let page: SettingsPage;

  beforeEach(async () => {
    calls = [];
    answer = "";
    setOption = () => Promise.resolve();
    const log = (name: string) => (...args: unknown[]) => (calls.push([name, ...args.map((arg) => (typeof arg === "object" ? JSON.stringify(arg) : arg))].join(" ")), name === "setOption" ? setOption() : Promise.resolve());
    const backend = Object.fromEntries(["closeScreen", "setOption", "show", "signOut", "continueUpdate", "setAppHidden"].map((name) => [name, log(name)]));
    const names = ["changeApp", "addApp", "removeApp", "sortApps", "changeStartup", "changePhotoFolder", "saveKey", "forgetKey", "saveYouTube", "forgetYouTube", "setTwitchClient", "setBoots", "uninstall", "reset", "restart"];
    const api = {
      ...Object.fromEntries(names.map((name) => [name, async (...args: unknown[]) => (await log(name)(...args), answer)])),
      read: async () => structuredClone(pc),
      models: async () => ({ ollama: [{ id: "a", gb: 1 }, { id: "big", gb: 9 }], claude: [], groq: [], downloaded: ["a"], code: "" }),
      download: (model: string) => ({ done: log("download")(model).then(() => true), stop: () => {} }),
      progress: async () => 0,
    } as unknown as PcApi;
    const callModule = async (_: string, method: string, { path }: { path?: string }) =>
      method === "start"
        ? { drives: [{ path: "C:\\", type: "fixed" }], places: [], favourites: [] }
        : { status: "ready", hidden: 0, cut: false, entries: path === "C:\\" ? [{ name: "Jeux", kind: "folder" }, { name: "notes.txt", kind: "other" }] : [{ name: "jeu.exe", kind: "other" }] };
    page = new SettingsPage({ backend: { ...backend, pc: api, callModule } as unknown as Backend, snapshot: () => snapshot, t: () => fr }, choices);
    page.shown();
    await settle();
  });

  /** "ok", "back" or arrows; with "+", the key is held. */
  function press(keys: string): void {
    for (const word of keys.split(" ")) {
      const name = word.replace("+", "");
      page.press({ key: name === "ok" ? "Enter" : name === "back" ? "Escape" : name, repeat: word.endsWith("+") }, arrows[name]);
    }
  }
  /** The focus goes to that line. */
  function to(id: string): void {
    const ids = page.view.pictures?.items.map((item) => item.id) ?? page.view.rows.map((row) => row.id);
    expect(ids).toContain(id);
    page.point(ids.indexOf(id), 0);
  }
  /** OK on lines one after the other. */
  async function open(...ids: string[]): Promise<void> {
    for (const id of ids) {
      to(id);
      press("ok");
      await settle();
    }
  }
  const at = () => [page.view.id, page.view.rows[page.view.focused]?.id ?? page.view.focused].join(" ");

  test("goes down with OK or right, and up by one with Back or left", async () => {
    expect(at()).toBe("root card");
    press("up left");
    expect(at()).toBe("root card");
    to("page-twitch");
    press("right down down ok");
    expect(at()).toBe("streams fr");
    expect(page.view).toMatchObject({ title: fr.settings.streams, path: "Réglages › Twitch", depth: 2 });
    press("down left");
    expect(at()).toBe("twitch streams");
    press("back");
    expect(at()).toBe("root page-twitch");
    // Each page keeps its line.
    press("ok");
    expect(at()).toBe("twitch streams");
    expect(calls).toEqual([]);
    press("back back");
    expect(calls).toEqual(["closeScreen"]);
    page.reset();
    expect(at()).toBe("root card");
  });

  test("a held key goes through a list, but neither opens nor closes", () => {
    press("down+ down+ ok+ right+ back+ left+");
    expect(at()).toBe("root bluetooth");
    for (let i = 0; i < 40; i++) press("down+");
    expect(at()).toBe("root page-files");
    expect(calls).toEqual([]);
  });

  test("LB and RB go from group to group, then from page to page", async () => {
    page.turnMenu(1);
    page.turnMenu(1);
    expect(at()).toBe("root page-general");
    page.turnMenu(-1);
    expect(at()).toBe("root wifi");
    await open("page-general");
    page.turnMenu(-1);
    expect(page.view.id).toBe("general");
    page.turnMenu(1);
    expect(page.view.id).toBe("display");
    press("back");
    expect(at()).toBe("root page-display");
  });

  test("the noise of the remote goes from none to loud", async () => {
    await open("page-general", "remoteNoise");
    expect(at()).toBe("remoteNoise normal");
    expect(page.view.rows.map(({ id, note }) => [id, note ?? ""])).toEqual([["off", ""], ["quiet", ""], ["normal", ""], ["loud", ""]]);
    press("up up ok");
    expect(calls).toEqual(["setOption remoteNoise off"]);
  });

  test("the gibbon goes from never to often", async () => {
    await open("page-general", "gibbon");
    expect(at()).toBe("gibbon sometimes");
    expect(page.view.rows.map(({ id, note }) => [id, note ?? ""])).toEqual([["off", ""], ["rare", ""], ["sometimes", ""], ["often", ""]]);
    press("down ok");
    expect(calls).toEqual(["setOption gibbon often"]);
  });

  test("the monster stays away until it is asked for", async () => {
    await open("page-general", "scream");
    expect(at()).toBe("scream off");
    expect(page.view.rows.map(({ id, note }) => [id, note ?? ""])).toEqual([["off", ""], ["rare", ""], ["often", ""]]);
    press("down ok");
    expect(calls).toEqual(["setOption scream rare"]);
  });

  test("a value is chosen in the list of all of them", async () => {
    await open("page-assistant", "voice");
    expect(page.view.rows.map(({ id, used }) => [id, used])).toEqual([["estelle", true], ["fabien", false], ["off", false]]);
    expect(page.view.rows[2]!.note).toBe(words.values["off"]);
    press("down right");
    expect(calls).toEqual([]); // only OK
    press("ok");
    expect(calls).toEqual(["setOption voice fabien"]);
    expect(at()).toBe("assistant voice");
    // The one in use changes nothing.
    press("ok ok");
    expect(calls).toHaveLength(1);
  });

  test("a switch turns with OK only", async () => {
    await open("page-twitch");
    to("chat");
    expect(page.view.rows[1]).toMatchObject({ id: "chat", on: false });
    press("right ok+ ok");
    expect(calls).toEqual(["setOption chat true"]);
  });

  test("themes and layouts are pictures, that change nothing before OK", async () => {
    await open("page-display", "theme");
    expect(page.view).toMatchObject({ id: "theme", focused: 1, pictures: { of: "theme", columns: 3 } });
    press("left left down");
    expect(page.view.focused).toBe(3);
    press("back ok");
    expect(page.view.focused).toBe(1);
    expect(calls).toEqual([]);
    press("left ok");
    expect(calls).toEqual(["setOption theme velvet"]);
    expect(at()).toBe("display theme");
  });

  test.each([["scale", "100", "110"], ["transparency", "0", "10"], ["highlight", "normal", "strong"], ["motion", "system", "full"]])("%s is %s until something else is chosen", async (id, usual, next) => {
    await open("page-display", id);
    expect(at()).toBe(`${id} ${usual}`);
    press("down ok");
    expect(calls).toEqual([`setOption ${id} ${next}`]);
  });

  test("signing out asks, with Cancel first", async () => {
    await open("page-twitch", "twitch");
    expect(page.view.asks).toMatchObject({ focused: 0, answers: [fr.cancel, fr.settings.signOut] });
    page.point(1, 0); // behind the question
    expect(page.view.asks!.focused).toBe(0);
    press("ok ok right back");
    expect([page.view.asks, calls]).toEqual([undefined, []]);
    press("ok right ok+ ok");
    expect(calls).toEqual(["signOut twitch"]);
  });

  test("what is new shows before a version is installed", async () => {
    snapshot.update = { status: "ready", current: "1.2.0", available: "1.3.0", notes: { fr: ["Un"], en: ["One"] } };
    await open("card", "update");
    expect([note.open, calls]).toEqual([true, []]);
    note.open = false;
    expect(buildNote(snapshot, 1, fr)).toMatchObject({ text: "", lines: ["Un"], focused: 1 });
    expect(buildNote({ ...snapshot, ui: { ...snapshot.ui, language: "de" } }, 0, fr).lines).toEqual(["One"]);
    snapshot.update = { ...snapshot.update, status: "failed", notes: null };
    expect(buildNote(snapshot, 0, fr)).toMatchObject({ text: fr.updating.failed, lines: [] });
    expect(isInstallable(snapshot)).toBe(true);
    snapshot.update.status = "ready";
    expect(buildNote(snapshot, 0, fr).text).toBe(fr.updating.noNotes);
  });

  test("what cannot be used does nothing", async () => {
    await open("page-jellyfin", "jellyfin");
    expect(at()).toBe("jellyfin jellyfin");
    expect(calls).toEqual([]);
  });

  test("the screens of the options come back to the same line", async () => {
    await open("page-weather", "city");
    expect(calls).toEqual(["show city"]);
    expect(at()).toBe("weather city");
  });

  test("the rows of Discover turn on and off in a list that stays", async () => {
    snapshot.ui.discoverOff = "later,news";
    await open("page-home", "discoverOff");
    expect(page.view).toMatchObject({ id: "discoverOff", path: "Réglages › Écran d’accueil", focused: 0 });
    expect(page.view.rows.map(({ id }) => id)).toEqual(rowOrder());
    expect(page.view.rows.find(({ id }) => id === "news")).toMatchObject({ label: "Actualités", on: false });
    press("ok+ right down down ok");
    // At once, before the snapshot tells.
    expect(page.view.rows[2]!.on).toBe(false);
    press("down ok");
    await settle();
    expect(calls).toEqual(["setOption discoverOff later,news,live", "setOption discoverOff later,news,live,videos"]);
    press("back");
    expect(at()).toBe("home discoverOff");
  });

  test("a row that could not be turned comes back as it was", async () => {
    setOption = () => Promise.reject(new Error("simulated"));
    await open("page-home", "discoverOff");
    press("ok");
    expect(page.view.rows[0]!.on).toBe(false);
    await settle();
    expect(page.view.rows[0]!.on).toBe(true);
    expect(page.view).toMatchObject({ alert: true, help: words.reasons.failed });
  });

  test("tells that a change is being saved, then that it failed", async () => {
    let fails = (): void => {};
    setOption = () => new Promise((_, reject) => (fails = () => reject(new Error("simulated"))));
    await open("page-twitch", "chat");
    expect(page.view.saving).toBe(words.saving);
    fails();
    await settle();
    expect(page.view).toMatchObject({ saving: "", alert: true, help: words.reasons.failed });
    press("down");
    expect(page.view.alert).toBe(false);
  });

  test("an application is hidden, moved, coloured and removed", async () => {
    snapshot.settings.apps = pc.apps.map(({ id, name }) => ({ id, name, hidden: false, installed: true }));
    await open("page-home", "apps", "a", "shown");
    expect(calls).toEqual(["setAppHidden a true"]);
    await open("move");
    expect(at()).toBe("apps a");
    press("down down down");
    expect(page.view.rows.map(({ id }) => id)).toEqual(["b", "c", "a"]);
    press("back");
    expect(page.view.rows[0]!.id).toBe("a");
    await open("a", "move");
    press("down ok");
    await settle();
    expect(calls.at(-1)).toBe('sortApps ["b","a","c"]');
    await open("a", "hue");
    expect(page.view).toMatchObject({ focused: 1, pictures: { of: "hue" } });
    press("right ok");
    await settle();
    expect(calls.at(-1)).toBe("changeApp a hue 60");
    expect(page.view.title).toBe("a");
    await open("remove");
    expect(page.view.asks).toMatchObject({ focused: 0, answers: [fr.cancel, "Retirer"] });
    press("ok");
    expect(calls.at(-1)).toBe("changeApp a hue 60");
    press("ok right ok");
    await settle();
    expect(calls.at(-1)).toBe("removeApp a");
    expect(page.view.id).toBe("apps");
  });

  test("the last application shown stays", async () => {
    snapshot.settings.apps = pc.apps.map(({ id, name }, i) => ({ id, name, hidden: i > 0, installed: true }));
    await open("page-home", "apps", "a", "shown");
    expect(calls).toEqual([]);
    expect(page.view).toMatchObject({ alert: true, help: words.pc.refusals.last });
  });

  test("what comes with the launcher cannot be removed", async () => {
    await open("page-home", "apps", "b");
    expect(page.view.rows.some(({ id }) => id === "remove")).toBe(false);
  });

  test("a program is found folder after folder, and Back goes up by one", async () => {
    await open("page-general", "start", "add", "C:\\");
    expect(page.view.rows.map(({ label }) => label)).toEqual(["Jeux"]);
    await open("in Jeux");
    press("back");
    expect(page.view.path).toBe("C:\\");
    await open("in Jeux", "take jeu.exe");
    expect(calls).toEqual(['changeStartup {"exe":"","args":""} {"exe":"C:\\\\Jeux\\\\jeu.exe","args":""}']);
    expect(page.view.id).toBe("start");
  });

  test("a share can be typed, and only a whole path is taken", async () => {
    await open("photos", "add", "type");
    page.entry!.write("nas");
    page.entry!.submit();
    await settle();
    expect(page.pc.keyboard()).toMatchObject({ alert: true, message: words.pc.type.pathInvalid });
    page.entry!.replace("\\\\nas\\photos");
    page.entry!.submit();
    await settle();
    expect(calls).toEqual(["changePhotoFolder  \\\\nas\\photos"]);
    expect(page.view.asks).toMatchObject({ focused: 0, answers: [words.pc.restartAsk.later, words.pc.restartAsk.yes] });
    press("right ok");
    expect(calls.at(-1)).toBe("restart");
  });

  test("a key is typed hidden, and forgotten after a question", async () => {
    await open("page-assistant", "claudeKey");
    page.entry!.write("sk-secret");
    expect(page.entry!.secret).toBe(true);
    expect(page.pc.keyboard().value).toBe("••••••••t");
    answer = "invalid";
    page.entry!.submit();
    await settle();
    expect(page.pc.keyboard()).toMatchObject({ alert: true, message: fr.desktop.config.keyErrors.invalid });
    press("back");
    expect(page.entry).toBeUndefined();
    answer = true;
    await open("groqKey", "forget");
    expect(page.view.asks!.focused).toBe(0);
    press("right ok");
    await settle();
    expect(calls.at(-1)).toBe("forgetKey groq");
    expect(at()).toBe("assistant groqKey");
  });

  test("a model that is not there is downloaded once agreed, then used", async () => {
    await open("page-assistant", "localModel", "big");
    expect(calls).toEqual([]);
    press("right ok");
    await settle();
    await settle();
    expect(calls).toEqual(["download big", "setOption model big"]);
  });

  test.each([["reset", "reset"], ["uninstall", "uninstall"]])("%s asks first, on Cancel, and says why it was refused", async (line, call) => {
    await open("page-general", line);
    expect(page.view.asks).toMatchObject({ focused: 0 });
    press("ok");
    expect(calls).toEqual([]);
    answer = line === "reset" ? "unsaved" : "refused";
    press("ok right ok");
    await settle();
    expect(calls).toEqual([call]);
    expect(page.view).toMatchObject({ alert: true, help: line === "reset" ? words.pc.refusals.unsaved : fr.desktop.config.uninstallErrors.refused });
  });
});
