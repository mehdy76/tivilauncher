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
import { buildApps, buildSettings, linesOf, menus, pathTo, type SettingsState } from "./settings";
import { SettingsPage } from "./settingsPage.svelte";

const choices: Choices = { language: { fr: "Français", en: "English" }, theme: ["velvet", "graphite", "glass", "oled"], layout: ["columns", "shelf"], keyboard: ["azerty", "qwerty"] };
const { menu: words } = fr.settings;

const snapshotOf = () =>
  ({
    ui: { language: "fr", theme: "graphite", layout: "columns", keyboard: "azerty" },
    weather: { place: null },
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
    browser: { blocker: true, search: "duckduckgo", cookies: "hidden" },
    settings: {
      chat: false, streams: "fr", streamCards: "each", engine: "ollama", models: ["a", "b"], voices: ["estelle", "fabien"], voice: "estelle", recognitions: ["auto", "fast", "accurate"], recognition: "auto", autoUpdate: false, unsaved: false, server: "",
      apps: [{ id: "a", name: "Kodi", hidden: false, installed: true }, { id: "b", name: "VLC", hidden: true, installed: false }],
    },
    update: { status: "current", current: "1.2.0", available: "1.3.0" },
  }) as unknown as Snapshot;

let snapshot: Snapshot;
beforeEach(() => void (snapshot = snapshotOf()));

const lines = () => settingsOf(snapshot, choices);

/** Its line, focused. */
function lineOf(id: Setting["id"], t = fr, state: Partial<SettingsState> = {}) {
  const { menu } = lines().find((setting) => setting.id === id)!;
  const focused = linesOf(snapshot, choices, menu).findIndex((setting) => setting.id === id);
  const view = buildSettings(snapshot, choices, { menu, focused, saving: false, failed: "", ...state }, t);
  return { ...view.rows[focused]!, help: view.help, alert: view.alert };
}

describe("the options", () => {
  test("all have a menu, once, and no menu is empty", () => {
    const placed = menus.flatMap(({ id }) => linesOf(snapshot, choices, id).map((setting) => setting.id));
    expect(placed.toSorted()).toEqual(lines().map(({ id }) => id).toSorted());
    expect(new Set(placed).size).toBe(placed.length);
    for (const { id } of menus) expect(linesOf(snapshot, choices, id), id).not.toHaveLength(0);
  });

  test("about cookies show only when something can hide the banners", () => {
    expect(lineOf("cookies").value).toBe("Masqués");
    snapshot.browser.cookies = "";
    expect(lines().some(({ id }) => id === "cookies")).toBe(false);
  });

  test("of a group are together", () => {
    for (const { id } of menus) {
      const groups = linesOf(snapshot, choices, id).map(({ group }) => group);
      expect(groups.filter((group, i) => i === 0 || group !== groups[i - 1])).toHaveLength(new Set(groups).size);
    }
  });

  test.each(Object.entries(languages))("%s words them all", (_, t) => {
    for (const { id, menu, group } of lines()) {
      const { label, help } = lineOf(id, t);
      expect(label, id).toBeTruthy();
      expect(help, id).toBeTruthy();
      expect(t.settings.menu.names[menu]).toBeTruthy();
      if (group) expect(t.settings.menu.groups[group]).toBeTruthy();
    }
    const { menus: first, help } = buildSettings(snapshot, choices, { focused: 0, saving: false, failed: "" }, t);
    expect(first!.every(({ name, summary }) => name && summary)).toBe(true);
    expect(help).toContain(t.settings.theme);
  });

  test("the model in use is always among the choices", () => {
    const values = (model: string, models: string[] | null) => {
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
    snapshot.settings.models = null;
    expect(lineOf("model")).toMatchObject({ value: "a", disabled: true, help: words.reasons.models });
    snapshot.settings.models = ["a"];
    expect(lineOf("model").help).toBe(words.reasons.oneModel);
    snapshot.twitch.status = "offline";
    expect(lineOf("twitch")).toMatchObject({ value: words.states.offline, problem: true, help: words.reasons.offline, action: fr.settings.signOut });
    expect(lineOf("theme", fr, { failed: "theme" })).toMatchObject({ help: words.reasons.failed, alert: true });
  });

  test("have headings in the menus with several groups", () => {
    const headings = (menu: SettingsState["menu"]) => buildSettings(snapshot, choices, { menu, focused: 0, saving: false, failed: "" }, fr).rows.map(({ heading }) => heading);
    expect(headings("services")).toEqual(["YouTube", "Twitch", "", "", "", "Jellyfin", "", "qBittorrent", "Seerr"]);
    expect(headings("web")).toEqual(["Actualités", "Navigateur", "", ""]);
    expect(headings("home")).toEqual(["", "", "", ""]);
  });

  test.each(Object.entries(languages))("%s words every step of an update", (_, t) => {
    const actions = { current: t.settings.check, offline: t.settings.check, ready: t.settings.install("1.3.0"), failed: t.settings.install("1.3.0") };
    for (const status of ["off", "current", "checking", "downloading", "ready", "installing", "offline", "failed"] as const) {
      snapshot.update.status = status;
      expect(lineOf("update", t).value).toBeTruthy();
      expect(lineOf("update", t).action).toBe((actions as Record<string, string>)[status] ?? "");
      const { menus: first } = buildSettings(snapshot, choices, { focused: 0, saving: false, failed: "" }, t);
      expect(first!.at(-1)!.summary).toBeTruthy();
    }
  });

  test("the services that are signed in are summed up", () => {
    const summary = () => buildSettings(snapshot, choices, { focused: 0, saving: false, failed: "" }, fr).menus!.find(({ id }) => id === "services")!.summary;
    expect(summary()).toBe("Twitch connecté");
    snapshot.youtube.status = "ready";
    expect(summary()).toBe("YouTube et Twitch connectés");
    snapshot.youtube.status = snapshot.twitch.status = "signed-out";
    expect(summary()).toBe(words.summary.noAccount);
  });

  test("the screens that they open tell the way back", () => {
    expect(pathTo("apps", snapshot, choices, fr)).toBe("Réglages › Accueil et applications");
    expect(pathTo("weather", snapshot, choices, fr)).toBe("");
  });

  test("the last application shown says why it stays", () => {
    expect(buildApps(snapshot, 0, fr)).toMatchObject({ help: words.reasons.lastApp, alert: true });
    expect(buildApps(snapshot, 1, fr)).toMatchObject({ help: words.help.apps, alert: false, rows: [{ on: true }, { on: false, value: "Masquée, non installée" }] });
  });
});

describe("the settings page", () => {
  const arrows: Record<string, Direction> = { up: "up", down: "down", left: "left", right: "right" };
  let calls: string[] = [];
  let setOption = (): Promise<void> => Promise.resolve();
  let page: SettingsPage;

  beforeEach(() => {
    calls = [];
    setOption = () => Promise.resolve();
    const log = (name: string) => (...args: unknown[]) => (calls.push([name, ...args].join(" ")), name === "setOption" ? setOption() : Promise.resolve());
    const backend = Object.fromEntries(["closeScreen", "setOption", "show", "signOut", "continueUpdate"].map((name) => [name, log(name)]));
    page = new SettingsPage({ backend: backend as unknown as Backend, snapshot: () => snapshot, t: () => fr }, choices);
  });

  /** "ok", "back" or arrows; with "+", the key is held. */
  function press(keys: string): void {
    for (const word of keys.split(" ")) {
      const name = word.replace("+", "");
      page.press({ key: name === "ok" ? "Enter" : name === "back" ? "Escape" : name, repeat: word.endsWith("+") }, arrows[name]);
    }
  }
  const at = () => [page.view.id, page.view.rows[page.view.focused]?.id ?? page.view.focused].join(" ");

  test("goes down with OK or right, and up with Back or left", () => {
    expect(at()).toBe("menus 0");
    expect(page.view).toMatchObject({ title: "Réglages", rows: [] });
    press("up left down");
    expect(at()).toBe("menus 1");
    press("ok down down down");
    expect(at()).toBe("home city");
    expect(page.view).toMatchObject({ title: "Accueil et applications", path: "Réglages" });
    press("back down right");
    expect(at()).toBe("services youtube");
    press("down down down ok");
    expect(at()).toBe("streams fr");
    expect(page.view).toMatchObject({ title: fr.settings.streams, path: "Réglages › Comptes et services" });
    press("down left");
    expect(at()).toBe("services streams");
    press("left");
    expect(at()).toBe("menus 2");
    // Each menu keeps its line.
    press("ok");
    expect(at()).toBe("services streams");
    expect(calls).toEqual([]);
    press("back back");
    expect(calls).toEqual(["closeScreen"]);
    page.reset();
    press("ok");
    expect(at()).toBe("look theme");
  });

  test("a held key goes through a list, but neither opens nor closes", () => {
    press("down+ down+ ok+ right+ back+");
    expect(at()).toBe("menus 2");
    press("ok down+ down+ down+ down+ down+ down+ down+ down+");
    expect(at()).toBe("services seerrserver");
    press("back+ left+");
    expect(at()).toBe("services seerrserver");
    expect(calls).toEqual([]);
  });

  test("a value is chosen in the list of all of them", () => {
    press("down down down ok down down ok");
    expect(at()).toBe("voice estelle");
    expect(page.view.rows.map(({ id, used }) => [id, used])).toEqual([["estelle", true], ["fabien", false], ["off", false]]);
    expect(page.view.rows[2]!.note).toBe(words.values["off"]);
    press("down right");
    expect(calls).toEqual([]); // only OK
    press("ok");
    expect(calls).toEqual(["setOption voice fabien"]);
    expect(at()).toBe("voice voice");
    // The one in use changes nothing.
    press("ok ok");
    expect(calls).toHaveLength(1);
  });

  test("a switch turns with OK only", () => {
    press("down down ok down down");
    expect(page.view.rows[2]).toMatchObject({ id: "chat", on: false });
    press("right ok+ ok");
    expect(calls).toEqual(["setOption chat true"]);
    snapshot.settings.chat = true;
    press("ok");
    expect(calls.at(-1)).toBe("setOption chat false");
  });

  test("themes and layouts are pictures, that change nothing before OK", () => {
    press("ok ok");
    expect(page.view).toMatchObject({ id: "theme", focused: 1, pictures: { of: "theme", columns: 3 } });
    expect(page.view.pictures!.items.map(({ used }) => used)).toEqual([false, true, false, false]);
    press("left left down");
    expect(page.view.focused).toBe(3);
    press("back ok");
    expect(page.view.focused).toBe(1);
    expect(calls).toEqual([]);
    press("left ok");
    expect(calls).toEqual(["setOption theme velvet"]);
    press("down ok right");
    expect(page.view).toMatchObject({ id: "layout", focused: 1, help: words.values["shelf"] });
    press("ok");
    expect(calls.at(-1)).toBe("setOption layout shelf");
    expect(at()).toBe("look layout");
  });

  test("the display size is given in percent", () => {
    press("ok down down down");
    expect(page.view.rows[3]).toMatchObject({ id: "scale", value: fr.settings.percent(100) });
    press("ok down ok");
    expect(calls).toEqual(["setOption scale 110"]);
  });

  test("the small pictures are opaque until something else is chosen", () => {
    press("ok down down down down down");
    expect(page.view.rows[5]).toMatchObject({ id: "transparency", value: fr.settings.transparencyOf(0) });
    press("ok down down ok");
    expect(calls).toEqual(["setOption transparency 20"]);
  });

  test("the highlight is normal until something else is chosen", () => {
    press("ok down down down down");
    expect(page.view.rows[4]).toMatchObject({ id: "highlight", value: fr.settings.highlightNames["normal"] });
    press("ok down ok");
    expect(calls).toEqual(["setOption highlight strong"]);
  });

  test("animations follow Windows until something else is chosen", () => {
    press("ok down down");
    expect(page.view.rows[2]).toMatchObject({ id: "motion", value: fr.settings.motionNames["system"] });
    press("ok down ok");
    expect(calls).toEqual(["setOption motion full"]);
  });

  test("signing out asks, with Cancel first", () => {
    press("down down ok down ok");
    expect(page.view.asks).toMatchObject({ focused: 0, answers: [fr.cancel, fr.settings.signOut] });
    press("ok");
    expect(page.view.asks).toBeUndefined();
    press("ok down right back");
    expect(at()).toBe("services twitch");
    expect(calls).toEqual([]);
    press("ok right ok+ ok");
    expect(calls).toEqual(["signOut twitch"]);
    press("up ok");
    expect(calls.at(-1)).toBe("show youtube");
  });

  test("what is new shows before a version is installed", () => {
    snapshot.update = { status: "ready", current: "1.2.0", available: "1.3.0", notes: { fr: ["Un"], en: ["One"] } };
    press("down+ down+ down+ down+ down+ down+ down+ ok ok");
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

  test("what cannot be used does nothing", () => {
    press("down down ok down+ down+ down+ down+ down+ down+ ok right");
    expect(at()).toBe("services jellyfin");
    snapshot.update.status = "checking";
    press("back down+ down+ down+ down+ down+ ok ok");
    expect(at()).toBe("system update");
    expect(calls).toEqual([]);
  });

  test("the screens of the options come back to the same line", () => {
    press("down ok down down down ok");
    expect(calls).toEqual(["show city"]);
    expect(at()).toBe("home city");
  });

  test("the rows of Discover turn on and off in a list that stays", async () => {
    const settle = () => new Promise((done) => setTimeout(done));
    snapshot.ui.discoverOff = "later,news";
    press("down ok down down");
    expect(page.view.rows[page.view.focused]).toMatchObject({ id: "discoverOff", label: "Contenu de Discover", value: "11 rangées sur 12", opens: true });
    press("ok");
    expect(page.view).toMatchObject({ id: "discoverOff", path: "Réglages › Accueil et applications", focused: 0 });
    expect(page.view.rows.map(({ id }) => id)).toEqual(rowOrder());
    expect(page.view.rows.find(({ id }) => id === "news")).toMatchObject({ label: "Actualités", on: false });
    expect(page.view.rows.find(({ id }) => id === "seerr-movies")).toMatchObject({ on: true, note: "Seerr n’est pas relié" });
    // Held, or right, does nothing.
    press("ok+ right down down ok");
    expect(at()).toBe("discoverOff live");
    // At once, before the snapshot tells.
    expect(page.view.rows[2]!.on).toBe(false);
    press("down ok");
    await settle();
    expect(calls).toEqual(["setOption discoverOff later,news,live", "setOption discoverOff later,news,live,videos"]);
    expect(at()).toBe("discoverOff videos");
    snapshot.ui.discoverOff = "later,news,live,videos";
    press("back");
    expect(at()).toBe("home discoverOff");
    expect(page.view.rows[page.view.focused]!.value).toBe("9 rangées sur 12");
  });

  test("what the weather shows turns on and off in the same way", async () => {
    snapshot.ui.weatherOff = "air";
    press("down ok down");
    expect(page.view.rows[page.view.focused]).toMatchObject({ id: "weatherOff", value: "6 sur 7", opens: true });
    press("ok");
    expect(page.view.rows.map(({ id, on }) => [id, on])).toEqual([["city", true], ["range", true], ["wind", true], ["rain", true], ["feels", true], ["uv", true], ["air", false]]);
    press("down down ok");
    expect(page.view.rows[2]!.on).toBe(false);
    await new Promise((done) => setTimeout(done));
    expect(calls).toEqual(["setOption weatherOff air,wind"]);
    press("back");
    expect(at()).toBe("home weatherOff");
  });

  test("a row that could not be turned comes back as it was", async () => {
    setOption = () => Promise.reject(new Error("simulated"));
    press("down ok down down ok ok");
    expect(page.view.rows[0]!.on).toBe(false);
    await new Promise((done) => setTimeout(done));
    expect(page.view.rows[0]!.on).toBe(true);
    expect(page.view).toMatchObject({ alert: true, help: words.reasons.failed });
  });

  test("tells that a change is being saved, then that it failed", async () => {
    let fail = (): void => {};
    setOption = () => new Promise((_, reject) => (fail = () => reject(new Error("simulated"))));
    press("down down ok down down ok");
    expect(page.view.saving).toBe(words.saving);
    fail();
    await new Promise((done) => setTimeout(done));
    expect(page.view).toMatchObject({ saving: "", alert: true, help: words.reasons.failed });
    press("down");
    expect(page.view.alert).toBe(false);
  });

  test("follows the mouse", () => {
    page.point(2, 0);
    press("ok");
    page.point(1, 0);
    press("ok");
    page.point(0, 0); // behind the question
    expect(page.view.asks!.focused).toBe(0);
    page.point(1, 2);
    press("ok");
    expect(calls).toEqual(["signOut twitch"]);
  });
});
