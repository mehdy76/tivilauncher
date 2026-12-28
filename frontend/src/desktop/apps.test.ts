import { expect, test } from "vitest";
import { freeHue, moved, newApp } from "./apps";

test("a new application never takes the place of another", () => {
  const first = newApp("C:\\Program Files\\Télé Max\\télé max.exe", []);
  expect(first).toMatchObject({ id: "te-le-max", name: "Télé max", hidden: false });
  const second = newApp("D:\\télé max.EXE", [first]);
  expect(second.id).toBe("te-le-max-2");
  expect(newApp("C:\\日本.exe", []).id).toBe("app");
});

test("its colour is far from the others", () => {
  const app = newApp("a.exe", []);
  expect(freeHue([{ ...app, hue: 25 }, { ...app, hue: 295 }, { ...app, hue: 325 }])).toBe(160);
  expect(freeHue([{ ...app, hue: 100 }])).toBe(280);
});

test("applications move by one place", () => {
  expect(moved(["a", "b", "c"], 0, 1)).toEqual(["b", "a", "c"]);
  expect(moved(["a", "b", "c"], 2, -1)).toEqual(["a", "c", "b"]);
});

test("a program of Linux is named after its file", () => {
  expect(newApp("/usr/bin/kodi", [])).toMatchObject({ id: "kodi", name: "Kodi", exe: "/usr/bin/kodi" });
});
