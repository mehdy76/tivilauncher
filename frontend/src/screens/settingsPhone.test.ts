import { describe, expect, test } from "vitest";
import { languages } from "../i18n";
import fr from "../i18n/fr";
import type { Snapshot } from "../types";
import { settingsOf, type Choices } from "./build";
import { settingsForPhone } from "./settingsPhone";

const choices: Choices = { language: { fr: "Français", en: "English" }, theme: ["velvet", "graphite", "oled"], layout: ["columns", "shelf"], keyboard: ["azerty", "qwerty"] };

/** With everything that adds lines: the evening, an online engine, a network for AirPlay. */
const snapshotOf = (more: object = {}) =>
  ({
    apps: [], photos: { status: "unconfigured" }, files: { phones: false },
    ui: { language: "fr", theme: "graphite", layout: "columns", keyboard: "azerty", evening: true, discoverOff: "news" },
    weather: { place: null },
    games: { best: {} },
    tesla: { domain: "", client: false, secret: false, key: false, signing: false, signedIn: false, problem: "", cars: [], chosen: 0, car: null, asleep: false, busy: "" },
    qbittorrent: { url: "http://192.168.1.30:8080" },
    seerr: { address: "http://192.168.1.31:5055", status: "unconfigured", ideas: { movies: null, series: null } },
    news: { feeds: [] },
    jellyfin: { status: "ready", url: "https://films.example.test" },
    youtube: { status: "signed-out" },
    twitch: { status: "unconfigured" },
    assistant: { model: "a" },
    phone: { enabled: true },
    cast: { name: "TiviLauncher (SALON)", networks: [{ card: "Wi-Fi", ip: "192.168.1.20" }], card: "", airplay: { on: true, asks: true, status: "" }, miracast: { on: false, asks: true, status: "" } },
    browser: { blocker: true, search: "duckduckgo", cookies: "hidden" },
    settings: { chat: false, streams: "fr", streamCards: "each", engine: "groq", models: null, voices: ["estelle"], voice: "estelle", recognitions: ["auto", "fast"], recognition: "auto", autoUpdate: false, shortcuts: true, remoteNoise: "normal", gibbon: "sometimes", scream: "off", unsaved: false, server: "https://films.example.test", ...more },
    update: { status: "current", current: "1.2.0", available: "1.3.0" },
  }) as unknown as Snapshot;

const optionsOf = (snapshot: Snapshot, t = fr) => settingsForPhone(snapshot, choices, t).flatMap(({ options }) => options);

describe("the settings for phones", () => {
  test("have every option of the TV that has values or switches, with the present one", () => {
    const options = optionsOf(snapshotOf());
    for (const setting of settingsOf(snapshotOf(), choices)) {
      if (!("values" in setting || "switches" in setting)) continue;
      const option = options.find(({ id }) => id === setting.id);
      expect(option, setting.id).toBeDefined();
      if ("switches" in setting) expect(option).toMatchObject({ many: true, value: setting.off });
      else {
        expect(option!.value, setting.id).toBe(setting.value);
        expect(option!.values.map(({ id }) => id), setting.id).toContain(option!.value);
      }
    }
  });

  test.each(Object.entries(languages))("%s names them all, once", (_, t) => {
    const snapshot = snapshotOf();
    snapshot.ui.language = t === fr ? "fr" : "en";
    const pages = settingsForPhone(snapshot, choices, t);
    const options = pages.flatMap((page) => page.options);
    for (const ids of [pages, options].map((all) => all.map(({ id }) => id))) expect(new Set(ids).size).toBe(ids.length);
    for (const { id, name } of [...pages, ...options, ...options.flatMap(({ values }) => values)]) expect(name, id).toBeTruthy();
    // A voice that only speaks French reads nothing in another language.
    expect(options.find(({ id }) => id === "voice")!.value).toBe(t === fr ? "estelle" : "off");
  });

  test("send to the TV what only it may change", () => {
    const options = optionsOf(snapshotOf({ engine: "ollama" }));
    const elsewhere = options.filter(({ screen }) => screen);
    expect(elsewhere.map(({ id }) => id).sort()).toEqual(["claudeKey", "groqKey", "jellyfin", "localModel", "server", "twitch", "youtube"]);
    for (const { values } of elsewhere) expect(values).toEqual([]);
    expect(options.find(({ id }) => id === "server")).toMatchObject({ state: "", screen: "server" });
  });

  test("leave out the rest, and every address of a server", () => {
    const pages = settingsForPhone(snapshotOf(), choices, fr);
    const ids = pages.flatMap(({ options }) => options.map(({ id }) => id));
    for (const id of ["wifi", "phone", "feeds", "stats", "apps", "update", "saverTry", "forgetCast", "start", "reset", "page-about", "city"]) expect(ids).not.toContain(id);
    expect(JSON.stringify(pages)).not.toMatch(/films\.example|192\.168\.1\.3/);
  });
});
