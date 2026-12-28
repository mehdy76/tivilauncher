import { expect, test } from "vitest";
// @ts-expect-error: the page of the phone has no types, nor any build
import { clock, left, percent, release, size } from "../../internal/phone/page/format.js";
// @ts-expect-error: the same
import { arranged, cleaned, driveName, isAway, joined, nameOf, parts } from "../../internal/phone/page/files.js";
// @ts-expect-error: the same
import { looked, trace } from "../../internal/phone/page/pc.js";
// @ts-expect-error: the same
import { words } from "../../internal/phone/page/words.js";

test("the names of downloads", () => {
  expect(release("The.Bear.S03E01.1080p.WEB-GRP").title).toBe("The Bear");
  expect(release("The.Bear.S03E01.1080p.WEB-GRP").more).toMatch(/^S3 [ÉE]1$/);
  expect(release("Glass.Harbour.S03.1080p.BluRay.x265-HARBOUR").title).toBe("Glass Harbour");
  expect(release("Blade.Runner.2049.2017.2160p.UHD.BluRay").title).toBe("Blade Runner 2049");
  expect(release("1917.2019.1080p.BluRay").title).toBe("1917");
  expect(release("ubuntu-26.04-desktop-amd64.iso").title).toBe("ubuntu-26.04-desktop-amd64.iso");
  expect(release("").title).toBe("");
});

test("numbers", () => {
  expect(percent(0.999)).toMatch(/^99/);
  expect(percent(1)).toMatch(/^100/);
  expect(clock(1284)).toBe("21:24");
  expect(clock(3723)).toBe("1:02:03");
  expect(size(999.96e6)).toMatch(/^1\s[GT]/);
  expect(left(null)).toBe("");
  expect(left(90 * 86_400)).toBe("");
});

test("the files of a folder", () => {
  const entries = [
    { name: "b10.txt", kind: "document", size: 5, modified: 1 }, { name: "b9.txt", kind: "document", size: 1, modified: 3 },
    { name: "Z", kind: "folder", size: 0, modified: 2 }, { name: "a", kind: "folder", size: 0, modified: 1 },
  ];
  const names = (by: string) => arranged(entries, by).map(({ name }: { name: string }) => name);
  expect(names("name")).toEqual(["a", "Z", "b9.txt", "b10.txt"]);
  expect(names("date")).toEqual(["Z", "a", "b9.txt", "b10.txt"]);
  expect(names("size")).toEqual(["a", "Z", "b10.txt", "b9.txt"]);
});

test("the names of files", () => {
  expect(parts({ name: "film.fr.mkv", kind: "video" })).toEqual(["film.fr", ".mkv"]);
  expect(parts({ name: "v1.2", kind: "folder" })).toEqual(["v1.2", ""]);
  expect(cleaned("a/b:c?.jpg")).toBe("a_b_c_.jpg");
  expect(cleaned("..")).not.toBe("");
  expect(cleaned(".profile. ")).toBe("profile");
});

test("the graphs of the PC on the phone", () => {
  // The newest is at the right, and what is absent is a gap.
  expect(trace([0, 50, 100], 100)).toBe("M45 100 L46 52 L47 4");
  expect(trace([10, null, 30], 100).match(/M/g)).toHaveLength(2);
  const sample = { networks: [{ id: "a", down: 1, up: 2 }], disks: [{ id: "0", read: 3, write: 4 }] };
  const first = looked(null, sample, 1000);
  const second = looked(first, sample, 3500);
  expect(second.lines.d0).toEqual([[3, 3], [4, 4]]);
  // What is gone is forgotten, and a pause starts again.
  expect(Object.keys(looked(second, { networks: [], disks: sample.disks }, 6000).lines)).toEqual(["d0"]);
  expect(looked(second, sample, 60_000).lines.na).toEqual([[1], [2]]);
});

test("the paths of the two systems", () => {
  expect([joined("C:\\", "a"), joined("C:\\a", "b"), joined("/media/camille/CLE", "c\\d")]).toEqual(["C:\\a", "C:\\a\\b", "/media/camille/CLE/c\\d"]);
  expect([nameOf("E:\\Films\\Noir"), nameOf("/home/camille/AC\\DC")]).toEqual(["Noir", "AC\\DC"]);
  expect(driveName({ path: "E:\\", type: "removable" }, "CLÉ")).toBe("CLÉ (E:)");
  expect(driveName({ path: "/home/camille", type: "fixed" }, "")).toMatch(/^(Dossier personnel|Home folder)$/);
  expect(driveName({ path: "/media/camille/CLE", type: "removable" }, "CLE")).toBe("CLE");
  const drives = [{ path: "C:\\" }, { path: "/media/camille/CLE" }];
  expect(["c:\\V", "X:\\Films", "\\\\nas\\films", "/media/camille/CLE/a", "/media/camille/cle/a", "/home/camille"].map((path) => isAway(path, drives))).toEqual([false, true, false, false, true, false]);
});

test("no text of the phone names Windows, which it cannot know the PC to run", () => {
  const texts = (value: unknown): string =>
    typeof value === "function" ? String(value) : value && typeof value === "object" ? Object.values(value).map(texts).join("\n") : String(value);
  expect(texts(words)).not.toMatch(/Windows/);
});
