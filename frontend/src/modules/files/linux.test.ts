import { afterAll, beforeAll, describe, expect, test } from "vitest";
import { messagesFor } from "../../i18n";
import { useSystem } from "../../system";
import { buildFolder, buildStart, crumbs, joined, optionsFor, samePath, split } from "./files";
import { driveOf, isAway, isHome, isRoot, letterOf } from "./paths";
import { filesTextsFor } from "./texts";
import type { Drive, FileEntry, Start } from "./types";

beforeAll(() => useSystem("linux"));
afterAll(() => useSystem("windows"));

const home: Drive = { path: "/home/camille", type: "fixed" };
const stick: Drive = { path: "/media/camille/CLE", type: "removable" };
const data: Drive = { path: "/mnt", type: "fixed" };
const nas: Drive = { path: "/mnt/nas", type: "network" };
const drives = [home, stick, data, nas];
const entry = (name: string, kind: FileEntry["kind"] = "folder"): FileEntry => ({ name, kind, size: 0, modified: 0, hidden: false });

test("paths", () => {
  expect([joined("/", "a"), joined("/media/camille/CLE", "b"), joined("/a", "c\\d")]).toEqual(["/a", "/media/camille/CLE/b", "/a/c\\d"]);
  expect(samePath("/home/camille/Films", "/home/camille/films")).toBe(false);
  expect(split("/media/camille/CLE/AC\\DC")).toEqual({ name: "AC\\DC", above: ["media", "camille", "CLE"] });
  expect([letterOf("/a:b"), letterOf("/home")]).toEqual(["", ""]);
  expect(crumbs(["Fichiers", ...split("/home/camille/Videos").above], 40)).toBe("Fichiers › home › camille");
});

test("a drive is what the list of drives says", () => {
  expect([isRoot(stick.path, drives), isRoot("/media/camille/CLE/Films", drives), isRoot(stick.path, [])]).toEqual([true, false, false]);
  expect([driveOf("/mnt/nas/Films", drives), driveOf("/mnt/nas2", drives), driveOf("/media/camille/CLE2", drives)]).toEqual([nas, data, undefined]);
  expect([isAway("/media/camille/CLE2/a", drives), isAway("/run/media/camille/X", [home]), isAway("/srv/films", [home]), isAway(stick.path, drives)]).toEqual([true, true, false, false]);
  expect([isHome(home), isHome(data), isHome(stick)]).toEqual([true, false, false]);
  expect(optionsFor(stick.path, undefined, drives)).not.toContain("here");
  expect(optionsFor("/media/camille/CLE/Films", undefined, drives)).toContain("here");
});

describe.each([["fr", "Dossier personnel", "Lecteur absent"], ["en", "Home folder", "Drive not there"]])("the first screen in %s", (language, homeName, away) => {
  const start: Start = {
    drives: [home, stick],
    places: [{ id: "videos", path: "/home/camille/Videos" }],
    favourites: ["/home/camille/Videos/Séries", "/media/camille/DISQUE/Films", "/media/camille/CLE/Films"],
  };

  test("names the home folder, without a letter", () => {
    const t = messagesFor(language);
    const volumes = { [home.path]: { status: "ready", label: "", total: 100, free: 25 }, [stick.path]: { status: "ready", label: "CLE", total: 100, free: 50 } } as const;
    const { groups } = buildStart(start, volumes, 0, false, t);
    expect(groups[1]!.cards).toMatchObject([{ name: homeName, letter: "" }, { name: "CLE", letter: "" }]);
    // Before the disks have answered.
    expect(buildStart(start, {}, 0, false, t).groups[1]!.cards[0]).toMatchObject({ name: homeName, letter: "" });
    expect(groups[0]!.cards).toMatchObject([{ name: "Séries", problem: false }, { name: "Films", note: away, problem: true }, { name: "Films", problem: false }]);
  });
});

test("a folder, and the favourites in it", () => {
  const t = messagesFor("fr");
  const listing = { status: "ready", entries: [] as FileEntry[], hidden: 0, cut: false } as const;
  const state = { path: stick.path, names: ["CLE"], listing, entries: [entry("Films"), entry("films")], focused: 0, sort: { by: "name", reversed: false } as const, late: false };
  const view = buildFolder({ ...state, favourites: ["/media/camille/CLE/Films"] }, t);
  expect(view.path).toBe("Fichiers");
  expect(view.rows.map(({ favourite }) => favourite)).toEqual([true, false]);
  expect(filesTextsFor(t).ask.file).toBe("Ce fichier ira dans la corbeille.");
});
