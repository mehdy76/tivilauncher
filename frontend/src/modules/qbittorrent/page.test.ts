import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { Backend } from "../../backend";
import t from "../../i18n/fr";
import type { Entry } from "../../screens/entry.svelte";
import type { Snapshot } from "../../types";
import { patience, QBittorrentPage, settling } from "./page.svelte";
import type { QBittorrentSnapshot, Torrent } from "./types";

let page: QBittorrentPage;
let snapshot: Snapshot;
let entry: Entry | undefined;
let calls: unknown[][];
let fromSettings: boolean;
let answer: (method: string) => Promise<unknown>;

const torrent = (id: string, state: Torrent["state"] = "downloading", minute = 0): Torrent => ({
  id, name: id, state, progress: state === "done" ? 1 : 0.5, size: 1e9, done: 5e8, down: 0, up: 0, eta: null, seeds: 0, peers: 0, ratio: 0,
  category: "", added: new Date(2026, 1, 1, 1, minute).toISOString(), finished: null, folder: "",
});
const directions = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right" } as const;
const press = (keys: string, repeat = false) => {
  for (const key of keys.split(" ")) page.press({ key, repeat }, directions[key as keyof typeof directions]);
};
const settle = () => vi.advanceTimersByTimeAsync(0);
/** What Go sends, always whole. */
const receive = (more: Partial<QBittorrentSnapshot>) => (snapshot = { ...snapshot, qbittorrent: { ...snapshot.qbittorrent, ...more } });
function open(screen: "qbittorrent" | "qbittorrent-setup", more: Partial<QBittorrentSnapshot> = {}): void {
  receive(more);
  snapshot = { ...snapshot, screen };
  page.opened(snapshot);
}
function type(text: string): void {
  entry!.value = text;
  entry!.submit();
}
const at = () => page.view.rows[page.view.focused]?.id;
const row = () => page.form.rows[page.form.focused]!.id;
const value = (id: string) => page.form.rows.find((found) => found.id === id)!.value;

beforeEach(() => {
  vi.useFakeTimers();
  calls = [];
  entry = undefined;
  fromSettings = false;
  answer = async () => "";
  snapshot = {
    screen: "qbittorrent", ui: { keyboard: "azerty" }, apps: [], settings: { unsaved: false, engine: "" },
    qbittorrent: { url: "http://nas:8080", user: "admin", status: "ready", updated: null, down: 0, up: 0, total: 4, torrents: [torrent("d", "done"), torrent("a", "downloading", 3), torrent("b", "downloading", 2), torrent("c", "downloading", 1)] },
  } as unknown as Snapshot;
  const backend = {
    show: async (screen: string) => void calls.push(["show", screen]),
    closeScreen: async () => void calls.push(["close"]),
    callModule: async (_: string, method: string, argument: unknown) => {
      calls.push([method, argument]);
      return answer(method);
    },
  } as unknown as Backend;
  page = new QBittorrentPage({
    backend, snapshot: () => snapshot, t: () => t, now: () => new Date(2026, 1, 2), dictate: () => {},
    entry: () => entry, setEntry: (next) => (entry = next), fromSettings: () => fromSettings,
  });
});
afterEach(() => void vi.useRealTimers());

describe("the list", () => {
  beforeEach(() => open("qbittorrent"));

  test("opens on the first one, and asks for news", () => {
    expect(at()).toBe("a");
    expect(calls).toEqual([["refresh", null]]);
  });

  test("up and down stop at the ends", () => {
    press("ArrowUp");
    expect(at()).toBe("a");
    press("ArrowDown ArrowDown ArrowDown ArrowDown ArrowDown");
    expect(at()).toBe("d");
  });

  test("the focus stays on its download, wherever it goes", () => {
    press("ArrowDown");
    receive({ torrents: [torrent("new", "downloading", 9), torrent("e", "error"), ...snapshot.qbittorrent.torrents] });
    expect(at()).toBe("b");
    receive({ torrents: [torrent("b", "done"), torrent("a", "downloading", 3), torrent("c", "downloading", 1)] });
    expect(at()).toBe("b");
    press("ArrowUp");
    expect(at()).toBe("c");
  });

  test("the nearest one takes it when it vanishes, and keeps it", () => {
    press("ArrowDown");
    receive({ torrents: snapshot.qbittorrent.torrents.filter(({ id }) => id !== "b") });
    expect(at()).toBe("c");
    receive({ torrents: [torrent("b", "downloading", 2), ...snapshot.qbittorrent.torrents] });
    expect(at()).toBe("c");
    receive({ torrents: [torrent("a")] });
    expect(at()).toBe("a");
    receive({ torrents: [] });
    expect(at()).toBeUndefined();
  });

  test("left and right change the filter from any row, and keep the download when it is there", () => {
    press("ArrowDown ArrowRight");
    expect(page.view.filters.find(({ current }) => current)?.id).toBe("active");
    expect(at()).toBe("b");
    press("ArrowRight ArrowRight ArrowRight");
    expect(page.view.filters.find(({ current }) => current)?.id).toBe("finished");
    expect(at()).toBe("d");
    press("ArrowLeft ArrowLeft ArrowLeft");
    expect(page.view.filters.find(({ current }) => current)?.id).toBe("all");
  });

  test("Back leaves, once", () => {
    press("Escape", true);
    press("Escape");
    expect(calls.slice(1)).toEqual([["close"]]);
  });
});

describe("the details", () => {
  beforeEach(() => {
    open("qbittorrent");
    calls = [];
  });

  test("OK, then OK pauses", async () => {
    press("Enter");
    expect(page.details).toMatchObject({ title: "a", focused: 0 });
    vi.advanceTimersByTime(settling);
    press("Enter");
    expect(page.details!.actions[0]).toMatchObject({ label: "Mise en pause…", busy: true });
    press("Enter");
    await settle();
    expect(calls).toEqual([["pause", "a"]]);
    receive({ torrents: [torrent("a", "paused"), torrent("b")] });
    expect(page.details!.actions[0]).toMatchObject({ id: "resume", label: "Reprendre", busy: false });
    await vi.advanceTimersByTimeAsync(patience);
    expect(page.details!.message).toBe("");
  });

  test("a second OK right after does nothing, but Back does", () => {
    press("Enter Enter");
    vi.advanceTimersByTime(settling - 1);
    press("Enter");
    expect(calls).toEqual([]);
    press("Escape");
    expect(page.details).toBeUndefined();
  });

  test("nor does OK on a button that has just become another one", () => {
    press("Enter");
    vi.advanceTimersByTime(settling);
    receive({ torrents: [torrent("a", "paused"), torrent("b")] });
    expect(page.details!.actions[0]).toMatchObject({ id: "resume" });
    press("Enter");
    expect(calls).toEqual([]);
    vi.advanceTimersByTime(settling);
    press("Enter");
    expect(calls).toEqual([["resume", "a"]]);
  });

  test("a held OK neither opens nor pauses", () => {
    press("Enter", true);
    expect(page.details).toBeUndefined();
    press("Enter");
    press("Enter", true);
    expect(calls).toEqual([]);
  });

  test("say when it failed, and when nothing changed", async () => {
    answer = () => Promise.reject(new Error("offline"));
    press("Enter");
    vi.advanceTimersByTime(settling);
    press("Enter");
    await settle();
    expect(page.details).toMatchObject({ message: "qBittorrent n’a pas répondu. Appuyez sur OK pour réessayer.", actions: [{ busy: false }, {}] });
    answer = async () => null;
    press("Enter");
    expect(page.details!.message).toBe("");
    await vi.advanceTimersByTimeAsync(patience);
    expect(page.details!.message).toBe("Rien n’a changé dans qBittorrent. Appuyez sur OK pour réessayer.");
  });

  test("Back and Fermer close them only, on the same download", () => {
    press("ArrowDown Enter Escape");
    expect(page.details).toBeUndefined();
    expect(at()).toBe("b");
    press("Enter ArrowDown Enter");
    expect(page.details).toBeUndefined();
    expect(calls).toEqual([]);
  });

  test("never become those of another one", () => {
    press("Enter");
    receive({ torrents: [torrent("b"), torrent("c")] });
    expect(page.details).toMatchObject({ title: "a", meaning: "Ce téléchargement n’est plus dans qBittorrent.", actions: [{ id: "close" }] });
    press("Enter");
    expect(at()).toBe("b");
  });
});

describe("panels", () => {
  test.each([["", "connect"], ["refused", "password"], ["offline", "address"]] as const)("OK corrects what is wrong: %s", (status, focused) => {
    open("qbittorrent", { status, torrents: [], url: status && "http://nas:8080" });
    press("Enter");
    expect(calls.at(-1)).toEqual(["show", "qbittorrent-setup"]);
    open("qbittorrent-setup");
    expect(row()).toBe(focused);
  });

  test("a ban is only waited for", () => {
    open("qbittorrent", { status: "banned" });
    calls = [];
    press("Enter ArrowDown ArrowRight Enter");
    expect(page.details).toBeUndefined();
    expect(calls).toEqual([]);
    press("Escape");
    expect(calls).toEqual([["close"]]);
  });
});

describe("the connection", () => {
  const fresh = { url: "", user: "", status: "" as const, torrents: [] };

  test("needs a single OK for a qBittorrent on this PC", async () => {
    open("qbittorrent-setup", fresh);
    press("Enter");
    expect(page.form.help).toBe("Connexion en cours…");
    press("Enter");
    await settle();
    expect(calls).toEqual([["connect", { url: "localhost:8080", user: "", password: "" }], ["show", "qbittorrent"]]);
  });

  test("a password is hidden, and goes with admin", async () => {
    open("qbittorrent-setup", fresh);
    press("ArrowUp Enter");
    expect(entry!.secret).toBe(true);
    entry!.write("pâ s");
    expect(page.keyboard.value).toBe("•••s");
    entry!.submit();
    expect(value("password")).not.toContain("s");
    expect([value("user"), row()]).toEqual(["admin", "connect"]);
    press("Enter");
    await settle();
    expect(calls[0]).toEqual(["connect", { url: "localhost:8080", user: "admin", password: "pâ s" }]);
  });

  test("news from qBittorrent do not touch what is written", () => {
    open("qbittorrent-setup");
    press("Enter");
    type("other:9090");
    receive({ status: "offline", url: "http://nas:8080", user: "someone" });
    expect([value("address"), value("user")]).toEqual(["other:9090", "admin"]);
  });

  test("the password that is kept only serves its own address", async () => {
    open("qbittorrent-setup");
    expect(value("password")).toBe("Inchangé");
    press("Enter");
    type("other:8080");
    expect([value("password"), row()]).toEqual(["À donner", "password"]);
    expect(page.form.help).toContain("ancienne adresse");
    press("ArrowDown Enter");
    await settle();
    expect(calls.at(-2)).toEqual(["connect", { url: "other:8080", user: "admin", password: "" }]);
    open("qbittorrent-setup");
    press("Enter");
    type("http://NAS:8080/");
    expect(value("password")).toBe("Inchangé");
    press("Enter");
    await settle();
    expect(calls.at(-2)).toEqual(["connect", { url: "http://NAS:8080/", user: "admin", password: null }]);
  });

  test.each([
    ["invalid", "address"], ["unreachable", "connect"], ["refused", "password"], ["banned", "connect"], ["other", "address"], ["failed", "connect"],
  ])("says why it did not work, on the row that corrects it: %s", async (reason, focused) => {
    answer = async () => reason;
    open("qbittorrent-setup", fresh);
    press("Enter");
    await settle();
    expect(page.form.alert).toBe(true);
    expect(page.form.help.length).toBeGreaterThan(20);
    expect(row()).toBe(focused);
    expect(calls).toHaveLength(1);
  });

  test("Back returns to where it was opened from, and drops a late answer", async () => {
    let found = (_: unknown) => {};
    answer = () => new Promise((done) => (found = done));
    fromSettings = true;
    open("qbittorrent-setup", fresh);
    press("Enter Escape");
    found("");
    await settle();
    expect(calls.slice(1)).toEqual([["show", "settings"]]);
  });

  test("forgetting is asked first", async () => {
    open("qbittorrent-setup");
    press("ArrowDown ArrowDown ArrowDown ArrowDown Enter");
    expect(page.form.asks).toBeDefined();
    press("Enter");
    expect(calls).toEqual([]);
    press("Enter ArrowRight Enter");
    await settle();
    expect(calls[0]).toEqual(["forget", null]);
  });

  test("there is nothing to forget at first", () => {
    open("qbittorrent-setup", fresh);
    expect(page.form.rows.map(({ id }) => id)).toEqual(["address", "user", "password", "connect"]);
  });
});

describe("chosen in Discover", () => {
  test("its details open over the list, on it, and only once", () => {
    page.show("b");
    open("qbittorrent");
    expect(page.details?.title).toBe("b");
    press("Escape");
    expect(page.details).toBeUndefined();
    expect(at()).toBe("b");
    open("qbittorrent");
    expect(page.details).toBeUndefined();
  });

  test("a double OK there does not pause it", () => {
    page.show("b");
    open("qbittorrent");
    calls = [];
    press("Enter");
    expect(calls).toEqual([]);
    expect(page.details?.title).toBe("b");
  });

  test("one that has left since opens the list", () => {
    page.show("gone");
    open("qbittorrent");
    expect(page.details).toBeUndefined();
    expect(at()).toBe("a");
  });
});
