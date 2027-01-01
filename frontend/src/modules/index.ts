import type { ModuleId } from "../types";
import { files } from "./files";
import { games } from "./games";
import type { Module } from "./module";
import { photos } from "./photos";
import { qbittorrent } from "./qbittorrent";
import { seerr } from "./seerr";
import { tesla } from "./tesla";
import { videos } from "./videos";
import { weather } from "./weather";

/** In the order of the home screen. The other list is internal/modules, in Go, where the photos are not a module. */
export const modules: Module[] = [weather, qbittorrent, seerr, videos, files, tesla, games, photos];

/** The one that has this screen. */
export const moduleOf = (screen: string): Module | undefined => modules.find(({ screens }) => screens.some((name) => name === screen));

export const isModule = (name: string): name is ModuleId => modules.some(({ id }) => id === name);
