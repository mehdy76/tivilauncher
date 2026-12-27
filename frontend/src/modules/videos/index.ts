import { explorers } from "../files/explorers";
import { cardOf } from "../files/files";
import { FilesPage } from "../files/page.svelte";
import Screens from "../files/Screens.svelte";
import type { Module } from "../module";

/** The explorer with the videos alone, for the core. */
export const videos: Module<FilesPage> = {
  id: "videos",
  hue: explorers.videos.hue,
  // A clapperboard.
  icon: "M2.300 6.700 19.200 2.200a1 1 0 0 1 1.200.700l.600 2.200a1 1 0 0 1-.700 1.200L3.900 10.700a1 1 0 0 1-1.200-.700l-.700-2.200a1 1 0 0 1 .300-1.100ZM2.500 12.200h19V19a2.500 2.500 0 0 1-2.500 2.500H5A2.500 2.500 0 0 1 2.500 19ZM10 14.200v5a.500.500 0 0 0 .800.400l3.900-2.500a.500.500 0 0 0 0-.800L10.800 13.800a.500.500 0 0 0-.800.400Z",
  screens: ["videos"],
  card: (card, _, t) => cardOf(card, t),
  glance: () => undefined,
  facts: () => [],
  suggestion: () => "",
  page: (context) => new FilesPage(context, explorers.videos),
  Screens,
};
