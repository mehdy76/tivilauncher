import { afterEach, describe, expect, test } from "vitest";
import en from "../../i18n/en";
import t from "../../i18n/fr";
import { applyScale, pageHeight, pageWidth, scales } from "../../scale.svelte";
import type { Card } from "../../types";
import { actionOf, atEndOf, buildFolder, buildOptions, buildPhoto, buildStart, cardOf, crumbs, joined, keep, moveInGroups, near, nearLines, optionsFor, parts, shorten, sizeText, sorted, split, stride } from "./files";
import { explorers } from "./explorers";
import { driveIcons, kindIcons, placeIcons } from "./icons";
import { startColumns } from "./page.svelte";
import { filesTextsFor } from "./texts";
import type { FileEntry, Kind, Listing, Start, Status } from "./types";

const entry = (name: string, kind: Kind = "other", more: Partial<FileEntry> = {}): FileEntry => ({ name, kind, size: 0, modified: 0, hidden: false, ...more });
const names = (entries: FileEntry[]) => entries.map(({ name }) => name);
const byName = { by: "name", reversed: false } as const;

describe("the order", () => {
  const list = [
    entry("Épisode 10.mkv", "video", { size: 5, modified: 30 }), entry("zoo", "folder", { modified: 1 }), entry("Episode 2.mkv", "video", { size: 9, modified: 10 }),
    entry("affiche.jpg", "picture", { size: 5, modified: 20 }), entry("Alpes", "folder", { modified: 2 }),
  ];
  test.each([
    ["name", false, ["Alpes", "zoo", "affiche.jpg", "Episode 2.mkv", "Épisode 10.mkv"]],
    ["name", true, ["zoo", "Alpes", "Épisode 10.mkv", "Episode 2.mkv", "affiche.jpg"]],
    ["date", false, ["Alpes", "zoo", "Épisode 10.mkv", "affiche.jpg", "Episode 2.mkv"]],
    ["date", true, ["zoo", "Alpes", "Episode 2.mkv", "affiche.jpg", "Épisode 10.mkv"]],
    ["size", false, ["Alpes", "zoo", "Episode 2.mkv", "affiche.jpg", "Épisode 10.mkv"]],
    ["kind", false, ["Alpes", "zoo", "affiche.jpg", "Episode 2.mkv", "Épisode 10.mkv"]],
  ] as const)("by %s, reversed %s: folders stay first", (by, reversed, expected) => {
    expect(names(sorted(list, { by, reversed }, t))).toEqual(expected);
    expect(list[0]!.name).toBe("Épisode 10.mkv"); // that of Go is left as it was
  });
});

describe("words", () => {
  test("sizes have three digits at most", () => {
    const text = (bytes: number) => sizeText(bytes, t).replace("\u00a0", " ");
    expect([0, 999, 1000, 1536, 102_400, 1_048_064, 61_700_000_000, 8e15].map(text)).toEqual(["0 o", "999 o", "1 Ko", "1,5 Ko", "100 Ko", "1 Mo", "57,5 Go", `${(8e15 / 1024 ** 4).toLocaleString("fr-FR", { maximumFractionDigits: 0 })} To`]);
    expect(sizeText(1536, en)).toBe("1.5\u00a0KB");
  });

  test("a long name keeps both ends", () => {
    expect(shorten("court", 5)).toBe("court");
    expect(shorten("Une série au nom très long, saison 12", 20)).toBe("Une série au…son 12");
    expect(shorten("👩‍🚀".repeat(20), 10).length).toBeLessThan(40);
  });

  test("a long path keeps where it starts and where it ends", () => {
    expect(crumbs(["Fichiers", "C:"], 40)).toBe("Fichiers › C:");
    const deep = crumbs(["Fichiers", "C:", ...Array.from({ length: 12 }, (_, i) => `dossier ${i}`)], 60);
    expect(deep).toMatch(/^Fichiers › C: › … › .*dossier 11$/);
    expect(deep.length).toBeLessThanOrEqual(60);
  });

  test("the extension stays apart, but in a folder", () => {
    expect(parts(entry("a.b.mkv"))).toEqual({ stem: "a.b", ending: ".mkv" });
    expect(parts(entry("Vol. 2", "folder"))).toEqual({ stem: "Vol. 2", ending: "" });
    expect(parts(entry(".gitignore")).ending).toBe("");
    expect(parts(entry("M. Hulot en vacances")).ending).toBe("");
  });

  test("paths", () => {
    expect([joined("C:\\", "a"), joined("C:\\a", "b")]).toEqual(["C:\\a", "C:\\a\\b"]);
    expect(split("E:\\Films\\Noir")).toEqual({ name: "Noir", above: ["E:", "Films"] });
    expect(split("\\\\nas\\home\\Films").above).toEqual(["nas", "home"]);
  });

  test("the tile follows the language, unless it was renamed", () => {
    expect(cardOf({ name: "Fichiers" } as Card, en).name).toBe("Files");
    expect(cardOf({ name: "Vidéos" } as Card, en).name).toBe("Videos");
    expect(cardOf({ name: "Mes disques" } as Card, en).name).toBe("Mes disques");
  });

  test("everything has an icon", () => {
    expect(Object.keys(kindIcons).sort()).toEqual(Object.keys(filesTextsFor(t).kind).sort());
    expect(Object.keys(placeIcons).sort()).toEqual(Object.keys(filesTextsFor(t).place).sort());
    expect(Object.keys(driveIcons).sort()).toEqual(Object.keys(filesTextsFor(t).drive).sort());
  });
});

test("what OK does", () => {
  expect(actionOf({ kind: "picture", picture: "id" })).toBe("view");
  for (const kind of Object.keys(kindIcons) as Kind[]) expect(actionOf({ kind })).toBe(kind === "folder" ? "enter" : kind === "video" ? "play" : "details");
});

describe("the first screen", () => {
  const start: Start = {
    drives: [{ path: "C:\\", type: "fixed" }, { path: "E:\\", type: "removable" }, { path: "Z:\\", type: "network" }],
    places: [{ id: "videos", path: "C:\\V" }], favourites: ["C:\\V", "X:\\Films"],
  };
  const volumes = { "C:\\": { status: "ready", label: "", total: 100, free: 25 }, "Z:\\": { status: "unreachable", label: "Archives", total: 0, free: 0 } } as const;

  test("names the drives as soon as it can", () => {
    const { groups } = buildStart(explorers.files, start, volumes, 0, false, t);
    expect(groups.map(({ title }) => title)).toEqual(["Favoris", "Lecteurs", "Dossiers", expect.stringMatching(/^Téléphones associés/)]);
    expect(groups[1]!.cards).toMatchObject([
      { name: "Disque local", letter: " (C:)", used: 0.75, problem: false },
      { name: "Clé USB", letter: " (E:)", note: "Lecture…", problem: false },
      { name: "Archives", letter: " (Z:)", note: "Hors ligne", problem: true },
    ]);
  });

  test("a favourite tells where it is, or that its drive is away", () => {
    expect(buildStart(explorers.files, start, volumes, 0, false, t).groups[0]!.cards).toMatchObject([{ name: "V", note: "C:", problem: false }, { name: "Films", note: "Lecteur absent", problem: true }]);
    const ids = buildStart(explorers.files, start, volumes, 0, false, t).groups.flatMap(({ cards }) => cards.map(({ id }) => id));
    expect(new Set(ids).size).toBe(ids.length);
    expect(buildStart(explorers.files, { ...start, favourites: [] }, volumes, 0, false, t).groups).toHaveLength(3);
  });

  test("the videos and the photos have their own places first", () => {
    const more: Start = { ...start, places: [{ id: "videos", path: "C:\\V" }, { id: "music", path: "C:\\M" }, { id: "pictures", path: "C:\\P" }, { id: "downloads", path: "C:\\D" }], photos: ["\\\\nas\\photos"] };
    const titles = (id: "files" | "videos" | "photos") => buildStart(explorers[id], more, volumes, 0, false, t).groups.map(({ title, cards }) => [title, cards.length]);
    expect(titles("videos")).toEqual([["Favoris", 2], ["Dossiers", 2], ["Lecteurs", 3]]);
    expect(titles("photos")).toEqual([["Vos dossiers de photos", 1], ["Favoris", 2], ["Dossiers", 2], ["Lecteurs", 3]]);
    const all = buildStart(explorers.photos, { ...more, favourites: more.photos! }, volumes, 0, false, t).groups.flatMap(({ cards }) => cards.map(({ id }) => id));
    expect(new Set(all).size).toBe(all.length); // a favourite may be a chosen folder
  });

  test("arrows go through its groups", () => {
    // 0 1 2 / 3 4 // 5 6 7 / 8
    const go = (from: number, direction: "up" | "down" | "left" | "right") => moveInGroups(from, [5, 4], 3, direction);
    expect([go(2, "down"), go(3, "down"), go(4, "down"), go(7, "down"), go(8, "down")]).toEqual([4, 5, 6, 8, 8]);
    expect([go(5, "up"), go(7, "up"), go(0, "up"), go(2, "right"), go(3, "left"), go(1, "left")]).toEqual([3, 4, 0, 2, 3, 0]);
    expect(moveInGroups(0, [], 3, "down")).toBe(0);
  });
});

describe("a folder", () => {
  const listing = (more: Partial<Listing> = {}): Listing => ({ status: "ready", entries: [], hidden: 0, cut: false, ...more });
  const build = (more: Partial<Listing> | undefined, entries: FileEntry[] = [], favourites: string[] = [], focused = 0) =>
    buildFolder({ explorer: explorers.files, columns: 5, covers: {}, others: 0, unshown: 0, path: "E:\\Films", names: ["Clé (E:)", "Films"], listing: more && listing(more), entries, focused, sort: byName, favourites, late: false }, t);

  test("says where it is and what it has", () => {
    const view = build({}, [entry("A", "folder"), entry("b.mkv", "video", { size: 2048 })], ["e:\\films\\a"]);
    expect(view).toMatchObject({ title: "Films", path: "Fichiers › Clé (E:)", summary: ["1 dossier", "1 fichier", "Nom : A à Z"], position: "1 sur 2", hint: { label: "Ouvrir" } });
    expect(view.rows).toMatchObject([{ stem: "A", size: "", folder: true, favourite: true }, { stem: "b", ending: ".mkv", size: "2\u00a0Ko", favourite: false }]);
    expect(build({}, [entry("b.mkv", "video")]).hint?.label).toBe("Lire");
    expect(build({}, [entry("b.txt", "document")]).hint?.label).toBe("Détails");
  });

  test("only builds what is near the focus", () => {
    const many = Array.from({ length: 20_000 }, (_, i) => entry(`${i}`));
    const { rows, count } = build({}, many, [], 10_000);
    expect([rows.length, rows[0]!.index, count]).toEqual([2 * near + 1, 10_000 - near, 20_000]);
    expect(build({ cut: true, entries: many }, many).note).toContain("20\u202f000");
  });

  test.each(["denied", "gone", "unplugged", "unreachable", "slow", "failed"] as Status[])("%s: says what happened, and what OK does", (status) => {
    const { panel } = build({ status });
    expect(panel?.title && panel.text && panel.action?.label).toBe(status === "unplugged" ? "Voir les lecteurs" : "Réessayer");
  });

  test("a favourite that is gone can be taken away", () => {
    expect(build({ status: "gone" }, [], ["E:\\Films"]).panel?.action?.label).toBe("Retirer des favoris");
    expect(build({ status: "unplugged" }, [], ["E:\\Films"]).panel?.action?.label).toBe("Voir les lecteurs");
  });

  test("empty, or with hidden entries alone", () => {
    expect(build({}).panel).toEqual({ title: "Ce dossier est vide", text: "Appuyez sur Retour pour remonter." });
    expect(build({ hidden: 2 }).panel).toMatchObject({ text: "Il contient 2 éléments cachés.", action: { label: "Afficher les fichiers cachés" } });
    expect(build(undefined).panel).toMatchObject({ busy: true });
  });
});

test("the panel on the right", () => {
  const folder = { path: "E:\\Films", name: "Films" };
  const [film, noir] = [entry("a.mkv", "video", { size: 1024, modified: 1e12 }), entry("Noir", "folder")];
  expect(optionsFor("E:\\", film)).toEqual(["rename", "delete", "name", "date", "size", "kind", "hidden"]);
  expect(optionsFor("E:\\Films", noir).slice(0, 5)).toEqual(["favourite", "here", "rename", "delete", "name"]);
  const view = buildOptions({ ids: optionsFor(folder.path, noir), focused: 0, folder, entry: noir, sort: { by: "size", reversed: true }, hidden: true, favourites: ["E:\\Films"] }, t);
  expect(view.items).toMatchObject([
    { label: "Mettre en favori", value: "Noir" }, { label: "Retirer des favoris", value: "Films" }, { label: "Renommer" }, { label: "Supprimer" }, { id: "name", heading: "Trier par", used: false }, {},
    { id: "size", used: true, value: "Petits d’abord" }, {}, { value: "Affichés" },
  ]);
  expect(buildOptions({ ids: ["close"], focused: 0, folder, entry: film, sort: byName, hidden: false, favourites: [] }, t)).toMatchObject({ title: "a.mkv", kind: "Vidéo", facts: [{ value: "1\u00a0Ko" }, { label: "Modifié" }], items: [{ label: "Fermer" }] });
});

test("a held arrow crosses any folder in a few seconds", () => {
  expect([stride(0, 5000), stride(1000, 5000), stride(9000, 40)]).toEqual([1, 1, 1]);
  for (const count of [60, 500, 5000, 20_000]) {
    let [at, held] = [0, 0];
    for (; at < count; held += 90) at += stride(held, count); // as often as the remote repeats
    expect(held).toBeLessThan(10_000);
  }
});

describe("the videos and the photos", () => {
  const all = [entry("Été", "folder", { modified: 9 }), entry("Alpes", "folder", { modified: 1 }), entry("a.mkv", "video"), entry("b.jpg", "picture", { picture: "b", modified: 5 }), entry("c.jpg", "picture", { picture: "c", modified: 8, taken: 2 }), entry("d.heic", "picture"), entry("e.txt")];
  const build = (id: "videos" | "photos", entries = all, focused = 0, covers = {}) => {
    const kept = keep(entries, explorers[id]);
    const state = { ...kept, entries: sorted(kept.entries, explorers[id].sort, t, id === "photos"), explorer: explorers[id], columns: 5, covers };
    return buildFolder({ ...state, path: "C:\\P", names: ["P"], listing: { status: "ready", entries, hidden: 0, cut: false }, focused, sort: explorers[id].sort, favourites: [], late: false }, t);
  };

  test("only what they are for shows, and the rest is counted", () => {
    expect(keep(all, explorers.files).entries).toHaveLength(7);
    expect(keep(all, explorers.videos)).toMatchObject({ entries: [{ name: "Été" }, { name: "Alpes" }, { name: "a.mkv" }], others: 4, unshown: 0 });
    expect(keep(all, explorers.photos)).toMatchObject({ others: 2, unshown: 1 });
    expect(build("videos").summary).toContain("1 vidéo");
    expect(build("photos").note).toBe("1 image d’un format non pris en charge (HEIC, RAW…)");
  });

  test("a folder of something else says so", () => {
    expect(build("videos", all.slice(3)).panel).toEqual({ title: "Aucune vidéo ici", text: "4 autres fichiers sont dans l’application Fichiers." });
    expect(build("photos", all.slice(5, 6)).panel).toMatchObject({ title: "Aucune photo ici", text: expect.stringContaining("HEIC") });
    expect(build("photos", []).panel?.title).toBe("Ce dossier est vide");
  });

  test("the photos are in the order they were taken, after the folders by name", () => {
    const { tiles } = build("photos", all, 0, { "C:\\P\\Alpes": "x" });
    expect(tiles).toMatchObject([
      { id: "Alpes", name: "Alpes", src: "/photos/small/x" }, { id: "Été", src: "" }, { id: "c.jpg", name: "", src: "/photos/small/c" }, { id: "b.jpg" },
    ]);
  });

  test("right leads to the options at the end of a line only", () => {
    expect([0, 3, 4, 7, 11].map((at) => atEndOf(at, 12, 5))).toEqual([false, false, true, false, true]);
    expect(build("photos").options).toBe("Au bout de la ligne : options");
    expect(build("photos", all, 3).options).toBe("Trier et options");
    expect(optionsFor("C:\\P", all[3], explorers.photos.sorts)).not.toContain("kind");
  });

  test("only builds the lines near the focus", () => {
    const { tiles, count } = build("photos", Array.from({ length: 20_000 }, (_, i) => entry(`${i}.jpg`, "picture", { picture: `${i}` })), 10_000);
    expect([tiles!.length, tiles![0]!.index, count]).toEqual([(2 * nearLines + 1) * 5, 10_000 - nearLines * 5, 20_000]);
  });

  test("a photo alone, and the one after the last is the first", () => {
    const photos = [all[3]!, all[4]!];
    const one = buildPhoto({ photos, focused: 1, taken: new Date(2024, 6, 15).getTime(), playing: false, info: true }, t);
    expect(one).toMatchObject({ src: "/photos/full/c", next: "/photos/full/b", date: "15 juillet 2024", position: "2 / 2", labels: { hint: "Diaporama" } });
  });
});

describe("the display size", () => {
  afterEach(() => applyScale());
  test.each(scales)("at %i%, cards and rows have room", (scale) => {
    applyScale(scale);
    expect((pageWidth() - 192) / startColumns()).toBeGreaterThan(500);
    expect(Math.floor((pageHeight() - 222 - 112 - 24) / 94)).toBeGreaterThanOrEqual(5);
    // Rows are drawn far enough on each side.
    expect(near * 94).toBeGreaterThan(pageHeight());
  });
});
