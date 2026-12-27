import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import { moveInGrid } from "../layouts/grid";
import type { Hint, MenuView, ScreenView, Site, SiteAction, Snapshot } from "../types";
import { join, startingPanel } from "./build";
import type { BrowserTexts } from "./browser.texts";

/** The line of the address, then the two lists. They are numbered for the mouse. */
export const sections = ["address", "sites", "recent"] as const;
export type Section = (typeof sections)[number];
export const columns = { address: 1, sites: 5, recent: 2 } satisfies Record<Section, number>;

export interface BrowserFocus {
  section: Section;
  /** The lists change by themselves: the focus stays on a page. */
  url: string;
  index: number;
}

export const startOfBrowser: BrowserFocus = { section: "address", url: "", index: 0 };

export interface SiteView {
  url: string;
  name: string;
  host: string;
  image: string;
  hue: number;
  pinned: boolean;
  focused: boolean;
}

export interface BrowserView extends ScreenView {
  address: { label: string; note: string; focused: boolean };
  sites: SiteView[];
  recent: SiteView[];
  labels: { sites: string; recent: string; pinned: string };
  empty: string;
  hints: Hint[];
  /** Rows of favourites, and of recent pages, above the first one shown. */
  hidden: { sites: number; recent: number };
}

export const hostOf = (url: string): string => {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return "";
  }
};

/** The same colour as Go gives to a pinned site, see browser.Hue. */
export function hueOf(url: string): number {
  let hue = 2166136261;
  for (const byte of new TextEncoder().encode(hostOf(url))) hue = Math.imul(hue ^ byte, 16777619) >>> 0;
  return hue % 360;
}

const listOf = ({ browser }: Snapshot, section: Section): Site[] => (section === "address" ? [] : (browser[section] ?? []));

/** Where the focus really is: a page may have gone meanwhile, or the last of its list. */
export function focusIn(snapshot: Snapshot, focus: BrowserFocus): BrowserFocus {
  const list = listOf(snapshot, focus.section);
  if (list.length === 0) return startOfBrowser;
  const found = list.findIndex(({ url }) => url === focus.url);
  const index = found >= 0 ? found : Math.min(focus.index, list.length - 1);
  return { section: focus.section, index, url: list[index]!.url };
}

export const siteAt = (snapshot: Snapshot, focus: BrowserFocus): Site | undefined => listOf(snapshot, focus.section)[focusIn(snapshot, focus).index];

export function moveBrowser(snapshot: Snapshot, from: BrowserFocus, direction: Direction): BrowserFocus {
  const focus = focusIn(snapshot, from);
  const count = listOf(snapshot, focus.section).length;
  const across = columns[focus.section];
  const index = moveInGrid(focus.index, count, across, direction);
  if (index !== focus.index) return focusIn(snapshot, { ...focus, url: "", index });
  if (direction !== "up" && direction !== "down") return focus;
  // To the next list that has something, about the same place across.
  const step = direction === "up" ? -1 : 1;
  for (let i = sections.indexOf(focus.section) + step; sections[i]; i += step) {
    const section = sections[i]!;
    if (section === "address") return startOfBrowser;
    const { length } = listOf(snapshot, section);
    if (length === 0) continue;
    const column = Math.floor(((focus.index % across) / across) * columns[section]);
    const row = direction === "down" ? 0 : Math.floor((length - 1) / columns[section]);
    return focusIn(snapshot, { section, url: "", index: Math.min(length - 1, row * columns[section] + column) });
  }
  return focus;
}

/** What holding OK on a page offers. */
export function siteActions({ pinned }: Site, section: Section): SiteAction[] {
  if (section === "recent") return ["keep", "pin", "remove"];
  return [pinned ? "unpin" : "pin", "rename", "remove"];
}

export function buildSiteMenu(site: Site | undefined, section: Section, focused: number, t: Messages, text: BrowserTexts): MenuView<SiteAction> {
  const items = site ? siteActions(site, section).map((action) => ({ action, label: text.actions[action] })) : [];
  return { title: site?.name ?? "", items, focused, button: t.ok, text: site ? hostOf(site.url) : "", message: "" };
}

export function buildBrowser(snapshot: Snapshot, at: BrowserFocus, failed: string, t: Messages, text: BrowserTexts): BrowserView {
  const { apps, browser, settings } = snapshot;
  const focus = focusIn(snapshot, at);
  const own = apps.find(({ view }) => view === "browser");
  const tile = apps.find(({ view, url, status }) => (view === "browser" || url) && (status === "starting" || status === "error"));
  const broken = tile?.status === "error" ? t.errors[tile.reason || "launch-failed"](tile.name) : "";
  const views = (section: "sites" | "recent"): SiteView[] =>
    listOf(snapshot, section).map(({ url, name, image, pinned }, i) => ({
      url, name, image, pinned, host: hostOf(url), hue: hueOf(url), focused: section === focus.section && i === focus.index,
    }));
  const row = focus.section === "address" ? 0 : Math.floor(focus.index / columns[focus.section]);
  const engine = t.settings.names[browser.search] ?? browser.search;
  return {
    title: own?.name ?? "Internet",
    hue: own?.hue ?? 200,
    note: failed || broken || (settings.unsaved ? t.settings.unsaved : ""),
    ...(tile?.status === "starting" ? { panel: startingPanel(tile.name, t) } : {}),
    address: { label: text.address, note: join(text.engine(engine), browser.blocker ? text.blocker : text.noBlocker), focused: focus.section === "address" },
    sites: views("sites"),
    recent: views("recent"),
    labels: { sites: text.sites, recent: text.recent, pinned: text.pinned },
    empty: browser.sites?.length ? "" : text.empty,
    hints: focus.section === "address" ? [] : [{ button: t.ok, label: text.open }, { button: "", label: text.hold }],
    hidden: {
      sites: focus.section === "recent" ? Math.max(0, Math.ceil((browser.sites?.length ?? 0) / columns.sites) - 1) : focus.section === "sites" ? Math.max(0, row - 1) : 0,
      recent: focus.section === "recent" ? Math.max(0, row - 1) : 0,
    },
  };
}
