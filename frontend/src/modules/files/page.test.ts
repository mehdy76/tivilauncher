import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { Backend } from "../../backend";
import t from "../../i18n/fr";
import type { Snapshot } from "../../types";
import type { Entry } from "../../screens/entry.svelte";
import { explorers } from "./explorers";
import { FilesPage, interval, lateness, patience } from "./page.svelte";
import type { FileEntry, Listing, Outcome, Start, Status, Volume } from "./types";

let page: FilesPage;
let snapshot: Snapshot;
let start: Start;
let folders: Record<string, string[]>;
let calls: string[];
/** How long a request takes, by what it starts with. */
let delays: Record<string, number>;
let status: Record<string, Status>;
let volume: Volume;
let typed: Entry | undefined;
/** What becomes of a change, once each. */
let outcomes: Outcome[];
/** The player cannot be started. */
let stuck: boolean;

const entry = (name: string): FileEntry => ({ name: name.replace("/", ""), kind: name.endsWith("/") ? "folder" : name.endsWith(".txt") ? "document" : "video", size: 1, modified: 1, hidden: name.startsWith(".") });
const directions = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right" } as const;
const press = (keys: string, repeat = false) => {
  for (const key of keys.split(" ")) page.press({ key, repeat }, directions[key as keyof typeof directions]);
};
const settle = (ms = 0) => vi.advanceTimersByTimeAsync(ms);
const go = async (keys: string) => {
  press(keys);
  await settle();
};
const card = () => page.first.groups.flatMap(({ cards }) => cards)[page.first.focused]?.path;
const row = () => page.folder?.rows.find(({ index }) => index === page.folder!.focused)?.id;
const choose = async (id: string) => {
  page.point(page.door!.items.findIndex((item) => item.id === id));
  await go("Enter");
};

beforeEach(async () => {
  vi.useFakeTimers();
  [calls, delays, status, typed, outcomes] = [[], {}, {}, undefined, []];
  stuck = false;
  volume = { status: "ready", label: "", total: 10, free: 5 };
  start = { drives: [{ path: "C:\\", type: "fixed" }, { path: "E:\\", type: "removable" }], places: [{ id: "videos", path: "C:\\V" }], favourites: [] };
  folders = { "C:\\": ["a/", "b/", "z.mkv"], "C:\\b": ["1.mkv", "2.mkv", "3/"], "C:\\b\\3": [], "E:\\": ["x.mkv", ".caché"], "C:\\V": [] };
  snapshot = { screen: "files", ui: { language: "fr", keyboard: "azerty" }, apps: [], settings: { unsaved: false }, stage: { layer: "" }, files: { phones: false, changes: 0 } } as unknown as Snapshot;
  const backend = {
    playFile: async (path: string, restart: boolean) => {
      calls.push(`play ${path} ${restart}`);
      if (stuck) throw new Error("no");
    },
    closeScreen: async () => void calls.push("close"),
    callModule: async (id: string, method: string, { path, hidden, on, name, forever }: { path: string; hidden: boolean; on: boolean; name?: string; forever?: boolean }) => {
      expect(id).toBe("files");
      calls.push(`${method} ${path}`.trim());
      const delay = Object.entries(delays).find(([begin]) => `${method} ${path}`.startsWith(begin))?.[1];
      if (delay) await new Promise((done) => setTimeout(done, delay));
      if (method === "start") return structuredClone(start);
      if (method === "drive") return volume;
      if (method === "check") return status[path] ?? "ready";
      if (method === "phones") return void (snapshot = { ...snapshot, files: { phones: on, changes: 0 } });
      if (method === "rename" || method === "delete") {
        calls.push(name ?? (forever ? "forever" : "to the bin"));
        const outcome = outcomes.shift() ?? "ready";
        const [folder, old] = [path.slice(0, path.lastIndexOf("\\") + 1), path.split("\\").at(-1)];
        if (outcome === "ready") folders[folder] = folders[folder]!.flatMap((one) => (one.replace("/", "") !== old ? [one] : name ? [name] : []));
        return outcome;
      }
      if (method === "favourite") {
        start.favourites = [...start.favourites.filter((other) => other !== path), ...(on ? [path] : [])];
        return structuredClone(start);
      }
      const all = (folders[path] ?? []).map(entry);
      const entries = all.filter((found) => hidden || !found.hidden);
      return { status: status[path] ?? "ready", entries: status[path] ? [] : entries, hidden: all.length - entries.length, cut: false } satisfies Listing;
    },
  } as unknown as Backend;
  page = new FilesPage({
    backend, snapshot: () => snapshot, t: () => t, now: () => new Date(), dictate: () => {}, entry: () => typed, setEntry: (next) => (typed = next), fromSettings: () => false,
  }, explorers.files);
  page.opened();
  await settle();
});
afterEach(() => void vi.useRealTimers());

describe("the first screen", () => {
  test("shows the drives, then asks each of them", () => {
    expect(card()).toBe("C:\\");
    expect(calls).toEqual(["start", "drive C:\\", "drive E:\\"]);
  });

  test("a drive that comes keeps the focus where it is", async () => {
    press("ArrowRight");
    const stop = page.watch();
    start.drives = [start.drives[0]!, { path: "D:\\", type: "fixed" }, start.drives[1]!];
    await settle(interval);
    expect(card()).toBe("E:\\");
    expect(calls.filter((call) => call.startsWith("drive"))).toEqual(["drive C:\\", "drive E:\\", "drive D:\\"]);
    stop();
    await settle(interval * 5);
    expect(calls.filter((call) => call === "start")).toHaveLength(2);
  });

  test("Back closes it", () => {
    press("Escape");
    expect(calls.at(-1)).toBe("close");
  });
});

describe("folders", () => {
  test("Back goes up to the folder that was left, up to its drive", async () => {
    await go("ArrowRight ArrowLeft Enter");
    await go("ArrowDown Enter");
    expect([page.folder?.title, row()]).toEqual(["b", "3"]);
    await go("Enter");
    expect(page.folder).toMatchObject({ title: "3", panel: { title: "Ce dossier est vide" } });
    await go("Escape");
    expect(row()).toBe("3");
    folders["C:\\"] = ["0/", "a/", "b/"]; // one more meanwhile
    await go("Escape");
    expect([page.folder?.title, row(), page.folder?.count]).toEqual(["Disque local (C:)", "b", 3]);
    await go("Escape");
    expect([page.folder, card()]).toEqual([undefined, "C:\\"]);
  });

  test("a held arrow stops at both ends", async () => {
    await go("Enter");
    press("ArrowUp ArrowUp");
    expect(row()).toBe("a");
    press("ArrowDown ArrowDown ArrowDown ArrowDown", true);
    expect(row()).toBe("z.mkv");
  });

  test("OK on a file tells about it, and a second one only closes that", async () => {
    folders["C:\\"] = ["a/", "b/", "z.txt"];
    await go("Enter");
    await go("ArrowDown ArrowDown Enter");
    expect(page.door).toMatchObject({ title: "z.txt", items: [{ id: "close" }, { id: "rename" }, { id: "delete" }] });
    await go("Enter");
    expect([page.door, row(), page.folder?.summary.at(-1)]).toEqual([undefined, "z.txt", "Nom : A à Z"]);
  });

  test("OK on a video plays it, and right still tells about it", async () => {
    await go("Enter");
    await go("ArrowDown ArrowDown Enter");
    expect(calls.at(-1)).toBe("play C:\\z.mkv false");
    expect([page.door, page.folder?.note]).toEqual([undefined, "Ouverture de « z.mkv »…"]);
    await settle(lateness);
    expect(page.folder?.note).toBe("");
    await go("ArrowRight");
    expect(page.door).toMatchObject({ title: "z.mkv", kind: "Vidéo" });
    stuck = true;
    await go("Escape Enter");
    expect(page.folder?.note).toBe("Cette vidéo n’a pas pu s’ouvrir");
  });

  test("the order is chosen on the right, and choosing it again turns it round", async () => {
    await go("Enter");
    await go("ArrowDown ArrowRight");
    await choose("name");
    expect([page.door, row(), page.folder?.summary.at(-1)]).toEqual([undefined, "b", "Nom : Z à A"]);
    press("ArrowRight Escape");
    expect([page.door, page.folder?.title]).toEqual([undefined, "Disque local (C:)"]);
  });

  test("hidden files show on request", async () => {
    await go("ArrowRight Enter");
    expect(page.folder?.count).toBe(1);
    await go("ArrowRight");
    await choose("hidden");
    expect(page.folder?.count).toBe(2);
  });
});

describe("a disk that is slow", () => {
  beforeEach(() => void (delays["list E:"] = 10_000));

  test("never keeps the screen, and says so", async () => {
    press("ArrowRight Enter");
    await settle(patience - 1);
    expect(page.folder).toBeUndefined();
    await settle(1);
    expect(page.folder?.panel).toMatchObject({ busy: true, text: "" });
    await settle(lateness - patience);
    expect(page.folder?.panel?.text).toContain("met du temps");
    await go("Escape");
    expect(page.folder).toBeUndefined();
    await settle(10_000); // too late
    expect(page.folder).toBeUndefined();
  });

  test("opens in the end, and only once", async () => {
    press("ArrowRight Enter Enter");
    await settle(10_000);
    expect(row()).toBe("x.mkv");
    expect(calls.filter((call) => call.startsWith("list"))).toHaveLength(1);
  });
});

describe("what goes wrong", () => {
  test("a denied folder, then Back", async () => {
    status["C:\\a"] = "denied";
    await go("Enter");
    await go("Enter");
    expect(page.folder?.panel?.title).toBe("Windows refuse l’accès");
    await go("Escape");
    expect(row()).toBe("a");
  });

  test("a drive pulled out, then plugged in again", async () => {
    await go("ArrowRight Enter");
    const stop = page.watch();
    const [c, e] = start.drives as [Start["drives"][0], Start["drives"][0]];
    start.drives = [c];
    await settle(interval);
    expect(page.folder?.panel?.title).toBe("Le lecteur n’est plus là");
    start.drives = [c, e];
    await settle(interval);
    expect(row()).toBe("x.mkv");
    // A card reader keeps its letter.
    status["E:\\"] = "unplugged";
    await settle(interval);
    expect(page.folder?.panel?.title).toBe("Le lecteur n’est plus là");
    await go("Enter");
    expect(page.folder).toBeUndefined();
    stop();
  });

  test("nothing answers", async () => {
    const broken = vi.fn(async () => Promise.reject(new Error("no")));
    page = new FilesPage({ ...(page as unknown as { context: object }).context, backend: { callModule: broken } } as never, explorers.files);
    page.opened();
    await settle();
    expect(page.first.panel?.action?.label).toBe("Réessayer");
    press("Enter");
    await settle();
    expect(broken).toHaveBeenCalledTimes(2);
  });
});

describe("favourites", () => {
  test("a folder of the list, or the one that shows", async () => {
    await go("Enter");
    await go("ArrowDown ArrowRight Enter");
    expect(page.folder?.rows.map(({ favourite }) => favourite)).toEqual([false, true, false]);
    await go("Enter");
    await go("ArrowRight");
    expect(page.door?.items[1]).toMatchObject({ id: "here", label: "Retirer des favoris" });
    await go("Escape Escape Escape");
    expect(page.first.groups[0]).toMatchObject({ title: "Favoris", cards: [{ name: "b" }] });
    expect(card()).toBe("C:\\"); // the focus stayed on its drive
    await go("ArrowUp Enter");
    expect([page.folder?.title, page.folder?.path]).toEqual(["b", "Fichiers"]);
    await go("Escape");
    expect(card()).toBe("C:\\b");
  });

  test("one that is gone is taken away with OK", async () => {
    start.favourites = ["C:\\old"];
    status["C:\\old"] = "gone";
    page.opened();
    await settle();
    await go("Enter");
    await go("Enter");
    expect([page.folder, start.favourites, page.first.groups.length]).toEqual([undefined, [], 3]);
  });
});

describe("changes", () => {
  test("a file is deleted after a question, and the focus goes to the next one", async () => {
    await go("Enter");
    await go("ArrowRight");
    await choose("delete");
    expect(page.folder?.asks).toMatchObject({ title: "Supprimer « a » ?", answers: ["Annuler", "Supprimer"], focused: 0 });
    await go("Enter");
    expect(calls.some((call) => call.startsWith("delete"))).toBe(false);
    await go("ArrowRight");
    await choose("delete");
    await go("ArrowRight Enter");
    expect(calls).toContain("delete C:\\a");
    expect(calls).toContain("to the bin");
    expect([page.folder?.asks, page.folder?.rows.map(({ id }) => id), row()]).toEqual([undefined, ["b", "z.mkv"], "b"]);
  });

  test("nothing is deleted for good without being told so", async () => {
    outcomes = ["permanent"];
    await go("Enter");
    await go("ArrowRight");
    await choose("delete");
    await go("ArrowRight Enter");
    expect(page.folder?.asks).toMatchObject({ answers: ["Annuler", "Supprimer définitivement"], focused: 0 });
    expect(calls).not.toContain("forever");
    await go("ArrowRight Enter");
    expect(calls).toContain("forever");
    // A USB drive has no bin: that is known at once.
    await go("Escape ArrowRight Enter");
    await go("ArrowRight");
    await choose("delete");
    expect(page.folder?.asks?.answers[1]).toBe("Supprimer définitivement");
    await go("Escape");
    expect([page.folder?.asks, page.folder?.title]).toEqual([undefined, "Clé USB (E:)"]);
  });

  test("why it was not deleted shows until the next key", async () => {
    outcomes = ["used"];
    await go("Enter");
    await go("ArrowRight");
    await choose("delete");
    await go("ArrowRight Enter");
    expect(page.folder?.note).toMatch(/^Un programme s’en sert/);
    await go("ArrowDown");
    expect(page.folder?.note).toBe("");
  });

  test("a file keeps its end, and the focus, with another name", async () => {
    outcomes = ["exists", "ready"];
    await go("Enter");
    await go("ArrowDown ArrowDown ArrowRight");
    await choose("rename");
    expect(typed?.value).toBe("z");
    typed!.replace("Été 2025");
    typed!.submit();
    await settle();
    expect([page.keyboard.alert, page.keyboard.message]).toEqual([true, "Ce nom est déjà pris dans ce dossier"]);
    typed!.submit();
    await settle();
    expect(calls.filter((call) => call === "Été 2025.mkv")).toHaveLength(2);
    expect([typed, row()]).toEqual([undefined, "Été 2025.mkv"]);
  });

  test("the same name changes nothing", async () => {
    await go("Enter");
    await go("ArrowRight");
    await choose("rename");
    typed!.submit();
    await settle();
    expect([typed, calls.some((call) => call.startsWith("rename"))]).toEqual([undefined, false]);
  });

  test("what a phone changes shows", async () => {
    await go("Enter");
    const stop = page.watch();
    folders["C:\\"] = ["b/", "envoi.jpg"];
    snapshot.files = { phones: true, changes: 1 };
    await settle(interval);
    expect(page.folder?.rows.map(({ id }) => id)).toEqual(["b", "envoi.jpg"]);
    stop();
  });

  test("the phones are let in from the first screen", async () => {
    press("ArrowDown ArrowDown ArrowDown Enter");
    await settle();
    expect(snapshot.files.phones).toBe(true);
    expect(page.folder).toBeUndefined();
  });
});
