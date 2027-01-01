import type { Component } from "svelte";
import Apps from "./Apps.svelte";
import Clock from "./Clock.svelte";
import Dvd from "./Dvd.svelte";
import type { SaverData } from "./idle";
import Logo from "./Logo.svelte";
import Photos from "./Photos.svelte";
import type { Drawn } from "./options";
import Stars from "./Stars.svelte";
import Television from "./Television.svelte";
import type { Motion } from "./ticker.svelte";

export interface SaverProps {
  data: SaverData;
  motion: Motion;
}

/**
 * The savers. Each draws on black, in a box of 1920x1080 units of --su, with
 * transform and opacity only, or a canvas.
 *
 * To add one: create its file, list its name in options.ts, its component here
 * and its words in i18n (settings.saverNames).
 */
export const savers: Record<Drawn, Component<SaverProps> | null> = {
  logo: Logo,
  clock: Clock,
  dvd: Dvd,
  television: Television,
  apps: Apps,
  stars: Stars,
  photos: Photos,
  black: null, // every pixel off: the box is black already
};
