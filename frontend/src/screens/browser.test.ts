import { beforeEach, describe, expect, test, vi } from "vitest";
import type { Backend } from "../backend";
import en from "../i18n/en";
import fr from "../i18n/fr";
import type { Direction } from "../layouts";
import type { Site, Snapshot } from "../types";
import { buildBrowser, focusIn, hueOf, moveBrowser, siteActions, startOfBrowser, type BrowserFocus } from "./browser";
import { BrowserPage } from "./browserPage.svelte";
import { browserLanguages, browserTextsFor } from "./browser.texts";
import type { Entry } from "./entry.svelte";

const site = (n: number, pinned = false): Site => ({ url: `https://www.site${n}.fr/`, name: `Site ${n}`, image: "", pinned });
const snapshotOf = (sites: number, recent: number) =>
  ({
    ui: { language: "fr", keyboard: "azerty" },
    apps: [{ id: "browser", name: "Navigateur", view: "browser", url: "", hue: 200, status: "idle", reason: "" }],
    settings: { unsaved: false },
    browser: {
      sites: Array.from({ length: sites }, (_, i) => site(i, i === 0)),
      recent: Array.from({ length: recent }, (_, i) => site(100 + i)),
      blocker: true, search: "duckduckgo", cookies: "",
    },
  }) as unknown as Snapshot;

const walk = (snapshot: Snapshot, ...directions: Direction[]) => directions.reduce<BrowserFocus>((at, to) => moveBrowser(snapshot, at, to), startOfBrowser);
const text = browserTextsFor("fr");

describe("the focus", () => {
  test("goes from the address to the favourites, then to the last pages, and back", () => {
    const snapshot = snapshotOf(7, 4);
    expect(walk(snapshot, "down")).toMatchObject({ section: "sites", index: 0 });
    expect(walk(snapshot, "down", "right", "right", "right", "right", "down")).toMatchObject({ section: "sites", index: 6 });
    expect(walk(snapshot, "down", "down", "down")).toMatchObject({ section: "recent", index: 0 });
    expect(walk(snapshot, "down", "down", "down", "down", "down")).toMatchObject({ section: "recent", index: 2 });
    expect(walk(snapshot, "down", "down", "down", "up")).toMatchObject({ section: "sites", index: 5 });
    expect(walk(snapshot, "down", "up")).toEqual(startOfBrowser);
  });

  test("passes over an empty list and stops at the ends", () => {
    expect(walk(snapshotOf(0, 2), "down")).toMatchObject({ section: "recent", index: 0 });
    expect(walk(snapshotOf(0, 2), "down", "up")).toEqual(startOfBrowser);
    expect(walk(snapshotOf(0, 0), "down", "left", "up")).toEqual(startOfBrowser);
  });

  test("stays on a page that moved, or on its place once it left", () => {
    const at: BrowserFocus = { section: "sites", url: site(2).url, index: 1 };
    expect(focusIn(snapshotOf(3, 0), at).index).toBe(2);
    expect(focusIn(snapshotOf(2, 0), at)).toMatchObject({ index: 1, url: site(1).url });
    expect(focusIn(snapshotOf(0, 0), at)).toEqual(startOfBrowser);
  });
});

test("a site has the colour that Go gives it", () => {
  // The same values as in internal/browser/address_test.go.
  expect(hueOf("https://www.arte.tv/fr/")).toBe(hueOf("http://arte.tv/x"));
  expect(hueOf("https://www.arte.tv/fr/")).toBe(91);
});

test("the view", () => {
  const snapshot = snapshotOf(7, 2);
  const view = buildBrowser(snapshot, walk(snapshot, "down"), "", fr, text);
  expect(view.address).toEqual({ label: "Adresse ou recherche", note: "Recherche avec DuckDuckGo · Publicités bloquées", focused: false });
  expect(view.sites[0]).toMatchObject({ host: "site0.fr", pinned: true, focused: true });
  expect(view.empty).toBe("");
  expect(buildBrowser(snapshotOf(0, 0), startOfBrowser, "", fr, text)).toMatchObject({ empty: text.empty, hints: [] });
  snapshot.apps[0]!.status = "starting";
  expect(buildBrowser(snapshot, startOfBrowser, "", fr, text).panel?.busy).toBe(true);
  expect(siteActions(site(1), "sites")).toEqual(["pin", "rename", "remove"]);
});

test("every language has the same texts", () => {
  for (const words of Object.values(browserLanguages)) expect(Object.keys(words.actions)).toEqual(Object.keys(text.actions));
  expect(en.settings.ads).not.toBe(fr.settings.ads);
});

describe("the page", () => {
  let entry: Entry | undefined;
  let snapshot: Snapshot;
  const calls: unknown[][] = [];
  let refuses = false;
  const note = (name: string) => (...values: unknown[]) => (calls.push([name, ...values]), refuses ? Promise.reject(new Error("refused")) : Promise.resolve());
  let page: BrowserPage;
  const press = (key: string, direction?: Direction, long = false) => page.press({ key, repeat: false }, direction, (tap, held) => (long ? held() : tap()));
  beforeEach(() => {
    entry = undefined;
    refuses = false;
    calls.length = 0;
    snapshot = snapshotOf(3, 1);
    const names = ["openSite", "browse", "keepSite", "forgetSite", "pinSite", "closeScreen", "cancel"];
    page = new BrowserPage({
      backend: Object.fromEntries(names.map((name) => [name, note(name)])) as unknown as Backend,
      snapshot: () => snapshot,
      entry: () => entry,
      setEntry: (next) => (entry = next),
      dictate: () => {},
      above: ({ repeat }) => calls.push(["above", repeat]),
    });
  });

  test("opens what is typed", async () => {
    press("Enter");
    entry!.write("arte.tv");
    entry!.submit();
    expect(calls).toEqual([["browse", "arte.tv"]]);
    await vi.waitFor(() => expect(entry).toBeUndefined());
  });

  test("says when there is nothing to open, or when it fails", async () => {
    press("Enter");
    entry!.submit();
    expect(page.keyboard(fr)).toMatchObject({ message: text.nothing, alert: true });
    refuses = true;
    entry!.write("x");
    entry!.submit();
    await vi.waitFor(() => expect(page.keyboard(fr).message).toBe(text.failed));
    expect(entry).toBeDefined();
  });

  test("Up leaves from the address only", () => {
    press("ArrowDown", "down");
    press("ArrowUp", "up");
    expect(calls).toEqual([]);
    press("ArrowUp", "up");
    expect(calls).toEqual([["above", false]]);
  });

  test("OK opens a site, holding it offers the rest", async () => {
    press("ArrowDown", "down");
    press("Enter");
    press("Enter", undefined, true);
    expect(page.menuOpen).toBe(true);
    expect(page.menu(fr).items.map(({ action }) => action)).toEqual(["unpin", "rename", "remove"]);
    press("Enter");
    expect(calls).toEqual([["openSite", site(0).url], ["pinSite", site(0).url, false]]);
    press("Enter", undefined, true);
    press("ArrowDown", "down");
    press("Enter");
    expect(entry?.value).toBe("Site 0");
    entry!.replace("Autre nom");
    entry!.submit();
    expect(calls.at(-1)).toEqual(["keepSite", site(0).url, "Autre nom"]);
    await vi.waitFor(() => expect(entry).toBeUndefined());
  });

  test("Back closes the options, then the screen", () => {
    press("ArrowDown", "down");
    press("Enter", undefined, true);
    press("Escape");
    expect([page.menuOpen, calls.length]).toEqual([false, 0]);
    press("Escape");
    snapshot.apps[0]!.status = "starting";
    press("Escape");
    expect(calls).toEqual([["closeScreen"], ["cancel"]]);
  });
});
