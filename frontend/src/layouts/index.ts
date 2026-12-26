import type { Component } from "svelte";
import { pick } from "../registry";
import type { HomeView } from "../types";
import Columns from "./columns/Columns.svelte";
import { moveInRow } from "./grid";
import Shelf from "./shelf/Shelf.svelte";

export type Direction = "left" | "right" | "up" | "down";

/**
 * A complete interface. It draws a HomeView and says where each arrow leads;
 * everything else (state, wording, launching) is shared.
 *
 * To add one: create its folder, then list it below.
 */
export interface Layout {
  component: Component<{ view: HomeView }>;
  move(focused: number, count: number, direction: Direction): number;
}

const layouts: Record<string, Layout> = {
  columns: { component: Columns, move: moveInRow },
  shelf: { component: Shelf, move: moveInRow },
};

export const layoutNames = Object.keys(layouts);

export const layoutFor = (name: string): Layout => pick("layout", layouts, name, "columns");
