import type { Module } from "../module";
import { explorers } from "./explorers";
import { cardOf } from "./files";
import { FilesPage } from "./page.svelte";
import Screens from "./Screens.svelte";

/** The disks and the folders of the PC, for the core. */
export const files: Module<FilesPage> = {
  id: "files",
  hue: explorers.files.hue,
  icon: "M2 6a2.500 2.500 0 0 1 2.500-2.500h4.300a2 2 0 0 1 1.500.700L12 6h7.500A2.500 2.500 0 0 1 22 8.500H2ZM2 10.500h20V18a2.500 2.500 0 0 1-2.500 2.500h-15A2.500 2.500 0 0 1 2 18Z",
  screens: ["files"],
  card: (card, _, t) => cardOf(card, t),
  glance: () => undefined,
  facts: () => [],
  suggestion: () => "",
  page: (context) => new FilesPage(context, explorers.files),
  Screens,
};
