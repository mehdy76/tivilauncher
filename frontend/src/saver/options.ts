// What can be chosen. Without components, for what only needs the words.
import { pick } from "../registry";
import type { Snapshot } from "../types";

/** The savers with a picture of their own, in the order of the settings. */
export const drawnNames = ["logo", "clock", "dvd", "apps", "stars", "black"] as const;
export type Drawn = (typeof drawnNames)[number];

/** "dim" darkens the page, "off" does nothing. */
export const saverNames: string[] = [...drawnNames, "dim", "off"];

/** In minutes. */
export const saverDelays = [1, 2, 5, 10, 20, 30];

// The logo lights the fewest pixels, never rests, and needs no network.
export const defaultSaver = "logo";
export const defaultDelay = 5;

const known = Object.fromEntries(saverNames.map((name) => [name, name]));

/** The snapshot leaves out what was never chosen. */
export const saverOf = ({ saver }: Snapshot["ui"]): string => (saver ? pick("saver", known, saver, defaultSaver) : defaultSaver);
export const delayOf = ({ saverDelay }: Snapshot["ui"]): number => saverDelay || defaultDelay;
