import type { Component } from "svelte";
import { pick } from "../registry";
import type { DiscoverLayout, DiscoverView } from "../screens/discover";
import type { HomeView } from "../types";
import Columns from "./columns/Columns.svelte";
import { moveInGrid, moveInRow } from "./grid";
import { mosaicDiscover } from "./mosaic/discover";
import { appBoxes, moveAmong, type Room } from "./mosaic/geometry";
import Mosaic from "./mosaic/Mosaic.svelte";
import MosaicDiscover from "./mosaic/MosaicDiscover.svelte";
import Shelf from "./shelf/Shelf.svelte";
import { summaryDiscover } from "./summary/discover";
import Summary from "./summary/Summary.svelte";
import SummaryDiscover from "./summary/SummaryDiscover.svelte";

export type Direction = "left" | "right" | "up" | "down";

/**
 * A complete interface. It draws a HomeView and says where each arrow leads;
 * everything else (state, wording, launching) is shared.
 *
 * To add one: create its folder, then list it below. Without a discover of its own, that
 * tab is the page of rows of Discover.svelte.
 */
export interface Layout {
  component: Component<{ view: HomeView }>;
  move(focused: number, count: number, direction: Direction, room: Room): number;
  /** What opens the screen of the focused application, once that arrow leads nowhere
      else. Without one, holding OK offers it. */
  more?: Direction;
  discover?: DiscoverLayout & { component: Component<{ view: DiscoverView; home: HomeView }> };
}

const layouts: Record<string, Layout> = {
  columns: { component: Columns, move: moveInRow, more: "down" },
  shelf: { component: Shelf, move: moveInRow, more: "down" },
  mosaic: {
    component: Mosaic,
    move: (focused, count, direction, room) => moveAmong(appBoxes(count, room), focused, direction),
    discover: { component: MosaicDiscover, ...mosaicDiscover },
  },
  summary: {
    component: Summary,
    move: (focused, count, direction) => moveInGrid(focused, count, 1, direction),
    more: "right",
    discover: { component: SummaryDiscover, ...summaryDiscover },
  },
};

export const layoutNames = Object.keys(layouts);

export const layoutFor = (name: string): Layout => pick("layout", layouts, name, "columns");
