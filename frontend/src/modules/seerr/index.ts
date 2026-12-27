import type { Module } from "../module";
import { ideaRows } from "./discover";
import { SeerrPage } from "./page.svelte";
import Screens from "./Screens.svelte";
import { cardOf, hue, settingOf } from "./seerr";

/** Films and series to ask a Seerr server for, for the core. */
export const seerr: Module<SeerrPage> = {
  id: "seerr",
  hue,
  // A film with its holes, and the arrow that brings it.
  icon: "M5 2h14a3 3 0 0 1 3 3v14a3 3 0 0 1-3 3H5a3 3 0 0 1-3-3V5a3 3 0 0 1 3-3ZM4.500 5v2.500H7V5ZM4.500 10.750v2.500H7v-2.500ZM4.500 16.500V19H7v-2.500ZM17 5v2.500h2.500V5ZM17 10.750v2.500h2.500v-2.500ZM17 16.500V19h2.500v-2.500ZM11 6v7H8l4 4.500 4-4.500h-3V6Z",
  screens: ["seerr", "seerrserver"],
  setting: { menu: "services", group: "seerr", id: "seerrserver", words: settingOf },
  card: cardOf,
  glance: () => undefined,
  facts: () => [],
  suggestion: () => "",
  discover: ideaRows,
  page: (context) => new SeerrPage(context),
  Screens,
};
