import { describe, expect, test, vi } from "vitest";
import type { Backend } from "../backend";
import { languages } from "../i18n";
import fr from "../i18n/fr";
import { phaseAt } from "../saver/idle";
import { saverOf } from "../saver/options";
import type { Snapshot } from "../types";
import { settingsOf } from "./build";
import { buildPhotos, photoURL, slideLimit, slideSeconds, type PhotosState } from "./photos";
import { simulatedPhotos } from "./photos.dev";
import { photoLanguages, photoTextsFor } from "./photos.texts";
import { PhotosPage } from "./photosPage.svelte";

const text = photoTextsFor("fr");
const library = (change: Partial<Snapshot["photos"]> = {}): Snapshot["photos"] => ({ status: "ready", revision: 1, count: 3, skipped: 0, busy: false, sample: ["a"], ...change });
const of = (photos: Snapshot["photos"]) => ({ photos, apps: [] });
const state = (change: Partial<PhotosState> = {}): PhotosState => ({
  albums: [{ id: "x", name: "Été", count: 2, cover: "b" }],
  album: undefined,
  photos: [],
  focused: 0,
  viewing: false,
  playing: false,
  info: false,
  ...change,
});
const two = [{ id: "a", taken: "2024-07-14T18:30:05" }, { id: "b", taken: "2024-07-15T09:00:00" }];

describe("what the screen shows", () => {
  test("says how to choose a folder, without one", () => {
    const view = buildPhotos(of(library({ status: "unconfigured" })), state(), fr, text);
    expect(view.panel?.text).toContain("Configurer TiviLauncher");
    expect(view.panel?.action).toBeUndefined();
    expect(view.tiles).toEqual([]);
  });

  test("albums, then photos, then one of them", () => {
    const albums = buildPhotos(of(library({ skipped: 2 })), state(), fr, text);
    expect(albums.tiles).toEqual([{ id: "x", name: "Été", count: "2 photos", src: "/photos/small/b" }]);
    expect(albums.note).toBe("2 photos HEIC non affichées");
    const open = state({ album: { id: "x", name: "Été", count: 2, cover: "b" }, photos: two, focused: 1 });
    expect(buildPhotos(of(library()), open, fr, text)).toMatchObject({ title: "Été", path: "Photos", columns: 6 });
    const one = buildPhotos(of(library()), { ...open, viewing: true }, fr, text).one;
    // The one after the last is the first.
    expect(one).toMatchObject({ src: "/photos/full/b", next: "/photos/full/a", date: "15 juillet 2024", position: "2 / 2" });
  });

  test("an id of the simulation is its own picture", () => {
    expect(photoURL("data:image/svg+xml,x", "small")).toBe("data:image/svg+xml,x");
  });

  test("every language has its words", () => {
    expect(Object.keys(photoLanguages)).toEqual(Object.keys(languages));
  });
});

describe("the remote", () => {
  const simulated = simulatedPhotos("8");
  const page = () => {
    const snapshot = { photos: simulated.state, apps: [], ui: { language: "fr" } } as unknown as Snapshot;
    const backend = {
      photoAlbums: vi.fn(async () => simulated.albums()),
      photoList: vi.fn(async (id: string) => simulated.list(id)),
      closeScreen: vi.fn(async () => {}),
    };
    return { photos: new PhotosPage({ backend: backend as unknown as Backend, snapshot: () => snapshot }), backend };
  };
  const press = (photos: PhotosPage, key: string, repeat = false) => {
    const directions = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down" } as const;
    photos.press({ key, repeat }, directions[key as keyof typeof directions]);
  };

  test("goes in, through and back out", async () => {
    const { photos, backend } = page();
    await photos.load();
    expect(photos.view(fr).tiles).toHaveLength(10);
    press(photos, "ArrowRight");
    press(photos, "Enter");
    await vi.waitFor(() => expect(photos.view(fr).id).toBe("1"));
    press(photos, "Enter");
    expect(photos.view(fr).one?.position).toMatch(/^1 \//);
    press(photos, "ArrowLeft"); // to the last one
    const { position } = photos.view(fr).one!;
    expect(position.split(" / ")[0]).toBe(position.split(" / ")[1]);
    press(photos, "Escape");
    expect(photos.view(fr).one).toBeUndefined();
    press(photos, "Escape");
    expect(photos.view(fr)).toMatchObject({ id: "albums", focused: 1 });
    press(photos, "Escape");
    expect(backend.closeScreen).toHaveBeenCalled();
  });

  test("OK plays and pauses, and the slideshow ends by itself", async () => {
    vi.useFakeTimers();
    const { photos } = page();
    await photos.load();
    press(photos, "Enter");
    await vi.waitFor(() => expect(photos.view(fr).id).toBe("0"));
    press(photos, "Enter");
    press(photos, "Enter");
    expect(photos.playing).toBe(true);
    press(photos, "Enter", true); // held: no change
    expect(photos.playing).toBe(true);
    photos.run();
    vi.advanceTimersByTime(slideSeconds * 1000);
    expect(photos.view(fr).one?.position).toBe("2 / 8");
    photos.run();
    vi.advanceTimersByTime(slideLimit);
    photos.run();
    vi.advanceTimersByTime(slideSeconds * 1000);
    expect(photos.playing).toBe(false);
    vi.useRealTimers();
  });
});

describe("the screensaver of photos", () => {
  const snapshot = (photos: Snapshot["photos"]) =>
    ({
      ui: { language: "fr", saver: "photos" }, photos, sleep: { minutes: 0, warning: false }, menu: { open: false, failed: false }, screen: "", stage: { layer: "", open: [], pending: null }, voice: { status: "" },
      assistant: { busy: false, model: "" }, update: { status: "current" }, apps: [], twitch: { status: "ready", player: { status: "idle" } },
      jellyfin: { status: "ready" }, youtube: { status: "ready" }, settings: { models: [] }, browser: {},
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
