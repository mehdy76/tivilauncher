import type { Module } from "../module";
import { cardOf, hue } from "./games";
import { GamesPage } from "./page.svelte";
import Screens from "./Screens.svelte";
import "./types";

/** Small games, with the remote or with a phone for each player. */
export const games: Module<GamesPage> = {
  id: "games",
  hue,
  icon: "M7.500 6h9A5.500 5.500 0 0 1 22 11.500v3.700a3.300 3.300 0 0 1-5.900 2L14.700 15.500H9.300L7.900 17.200a3.300 3.300 0 0 1-5.900-2V11.500A5.500 5.500 0 0 1 7.500 6Zm-.300 2.700v1.800H5.400v1.700h1.800V14h1.700v-1.800h1.800v-1.700H8.900V8.700ZM17.600 8.700a1.200 1.200 0 1 0 0 2.400 1.200 1.200 0 0 0 0-2.400Zm-2.500 2.500a1.200 1.200 0 1 0 0 2.400 1.200 1.200 0 0 0 0-2.400Z",
  screens: ["games"],
  card: cardOf,
  glance: () => undefined,
  facts: () => [],
  suggestion: () => "",
  page: (context) => new GamesPage(context),
  Screens,
};
