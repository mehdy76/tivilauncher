import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { Backend } from "../../backend";
import t from "../../i18n/fr";
import { phaseAt } from "../../saver/idle";
import { saverOf } from "../../saver/options";
import { settingsOf } from "../../screens/build";
import type { Snapshot } from "../../types";
import { explorers } from "../files/explorers";
import { FilesPage, gridColumns } from "../files/page.svelte";
import { infoFor, photoURL, slideLimit, slideSeconds } from "../files/pictures";
import type { FileEntry } from "../files/types";

describe("the remote", () => {
  const root = "\\\\nas\\photos";
  let page: FilesPage;
  let snapshot: Snapshot;
  let calls: string[];
  let folders: Record<string, string[]>;

  const entry = (name: string, i: number): FileEntry =>
    name.endsWith("/")
      ? { name: name.slice(0, -1), kind: "folder", size: 0, modified: 1, hidden: false }
      : { name, kind: "picture", size: 1, modified: i, hidden: false, ...(name.endsWith(".jpg") ? { picture: name } : {}) };
  const directions = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right" } as const;
  const settle = (ms = 0) => vi.advanceTimersByTimeAsync(ms);
  const go = async (keys: string) => {
    for (const key of keys.split(" ")) page.press({ key, repeat: false }, directions[key as keyof typeof directions]);
    await settle();
  };
  const tile = () => page.folder?.tiles?.find(({ index }) => index === page.folder!.focused)?.id;

  beforeEach(async () => {
    vi.useFakeTimers();
    calls = [];
    folders = { [root]: ["A/", "B/", "1.jpg", "2.jpg", "3.jpg", "4.jpg", "5.jpg", "x.heic"], [`${root}\\A`]: [] };
    snapshot = { screen: "photos", ui: { language: "fr" }, apps: [], settings: { unsaved: false }, stage: { layer: "" }, menu: { open: false }, files: { phones: false, changes: 0 } } as unknown as Snapshot;
    const backend = {
      closeScreen: async () => {},
      callModule: async (id: string, method: string, { path }: { path: string }) => {
        expect(id).toBe("files");
        calls.push(`${method} ${path}`);
        if (method === "start") return { drives: [], places: [], favourites: [], photos: [root] };
        if (method === "cover") return path.endsWith("A") ? "a" : "";
        if (method === "taken") return Date.UTC(2024, 6, 14, 12);
        return { status: "ready", entries: (folders[path] ?? []).map(entry), hidden: 0, cut: false };
      },
    } as unknown as Backend;
    page = new FilesPage({ backend, snapshot: () => snapshot, t: () => t, now: () => new Date(), dictate: () => {}, entry: () => undefined, setEntry: () => {}, fromSettings: () => false }, explorers.photos);
    page.opened();
    await settle();
    await go("Enter");
  });
  afterEach(() => void vi.useRealTimers());

  test("the first screen has the chosen folders, and a folder is a grid", () => {
    expect(page.folder).toMatchObject({ title: "photos", count: 7, columns: 5, summary: ["2 dossiers", "5 photos", expect.any(String)] });
    expect(gridColumns()).toBe(5);
  });

  test("goes through the grid, and opens the options at the end of a line", async () => {
    await go("ArrowRight ArrowRight ArrowRight ArrowRight");
    expect([tile(), page.door]).toEqual(["3.jpg", undefined]);
    await go("ArrowRight");
    expect(page.door).toMatchObject({ title: "3.jpg" });
    await go("Escape ArrowDown");
    expect(tile()).toBe("5.jpg"); // the last line is shorter
    await go("ArrowRight");
    expect(page.door).toMatchObject({ title: "5.jpg" });
  });

  test("a photo alone, and Back to the one that was left", async () => {
    await go("ArrowRight ArrowRight Enter");
    expect(page.folder?.one).toMatchObject({ src: "/photos/full/1.jpg", date: "14 juillet 2024", position: "1 / 5", info: true });
    expect([page.sideways, page.playing]).toEqual([true, false]);
    await settle(infoFor);
    expect(page.folder?.one?.info).toBe(false);
    await go("ArrowLeft"); // to the last one, not to a folder
    expect(page.folder?.one?.position).toBe("5 / 5");
    page.turn(1);
    page.turn(1);
    await settle();
    expect(page.folder?.one?.position).toBe("2 / 5");
    await go("Escape");
    expect([page.folder?.one, tile(), page.sideways]).toEqual([undefined, "2.jpg", false]);
  });

  test("OK plays and pauses, and the slideshow ends by itself", async () => {
    await go("ArrowRight ArrowRight Enter Enter");
    expect(page.playing).toBe(true);
    page.press({ key: "Enter", repeat: true }); // held: no change
    expect(page.playing).toBe(true);
    page.run();
    await settle(slideSeconds * 1000);
    expect(page.folder?.one?.position).toBe("2 / 5");
    await settle(slideLimit);
    page.run();
    await settle(slideSeconds * 1000);
    expect([page.playing, page.folder?.one?.position]).toEqual([false, "2 / 5"]);
  });

  test("only goes on where it shows", () => {
    expect(page.slides).toBe(true);
    snapshot = { ...snapshot, stage: { layer: "app" } } as unknown as Snapshot;
    expect(page.slides).toBe(false);
  });

  test("the folders in sight get their pictures, one after the other", async () => {
    expect(page.uncovered).toBe(true);
    void page.cover();
    void page.cover();
    await settle();
    expect(calls.filter((call) => call.startsWith("cover"))).toEqual([`cover ${root}\\A`, `cover ${root}\\B`]);
    expect(page.folder?.tiles).toMatchObject([{ src: "/photos/small/a" }, { src: "" }, {}, {}, {}, {}, {}]);
    expect(page.uncovered).toBe(false);
  });
});

test("an id of the simulation is its own picture", () => {
  expect(photoURL("data:image/svg+xml,x", "small")).toBe("data:image/svg+xml,x");
});

describe("the screensaver of photos", () => {
  const library = (change: Partial<Snapshot["photos"]> = {}): Snapshot["photos"] => ({ status: "ready", sample: ["a"], ...change });
  const snapshot = (photos: Snapshot["photos"]) =>
    ({
      ui: { language: "fr", saver: "photos" }, photos, sleep: { minutes: 0, warning: false }, menu: { open: false, failed: false }, screen: "", stage: { layer: "", open: [], pending: null }, voice: { status: "" },
      assistant: { busy: false, model: "" }, update: { status: "current" }, apps: [], twitch: { status: "ready", player: { status: "idle" } },
      jellyfin: { status: "ready" }, youtube: { status: "ready" }, settings: { models: [] }, browser: {}, cast: { name: "TiviLauncher (SALON)", networks: null, card: "", airplay: { on: false, asks: true, status: "" }, miracast: { on: false, asks: true, status: "" } },
    }) as unknown as Snapshot;
  const offered = (photos: Snapshot["photos"]) => {
    const setting = settingsOf(snapshot(photos), { language: {}, theme: [], layout: [], keyboard: [] }).find(({ id }) => id === "saver");
    return setting && "values" in setting && setting.values.includes("photos");
  };

  test("is only offered once a folder exists", () => {
    expect(offered(library())).toBe(true);
    expect(offered(library({ status: "unconfigured" }))).toBe(false);
    expect(saverOf({ language: "fr", theme: "", layout: "", keyboard: "", saver: "photos" }, library({ status: "unconfigured" }))).toBe("logo");
  });

  test("starts and ends like the others", () => {
    expect(phaseAt(snapshot(library()), 6 * 60_000)).toBe("saver");
    expect(phaseAt(snapshot(library()), 36 * 60_000)).toBe("black");
  });
});
