import { explorers } from "../files/explorers";
import { cardOf } from "../files/files";
import { FilesPage } from "../files/page.svelte";
import Screens from "../files/Screens.svelte";
import type { Module } from "../module";

/** The explorer with the photos alone, as a grid. In Go, its tile and its state are of the core. */
export const photos: Module<FilesPage> = {
  id: "photos",
  hue: explorers.photos.hue,
  icon: "M5 3h14a3 3 0 0 1 3 3v12a3 3 0 0 1-3 3H5a3 3 0 0 1-3-3V6a3 3 0 0 1 3-3ZM4.500 18.500h15L14 10.500l-3.800 5-2.200-2.600ZM8 6.500a2 2 0 1 0 0 4 2 2 0 0 0 0-4Z",
  screens: ["photos"],
  card: (card, _, t) => cardOf(card, t),
  glance: () => undefined,
  facts: () => [],
  suggestion: () => "",
  page: (context) => new FilesPage(context, explorers.photos),
  Screens,
};
