import type { ModuleId } from "../types";
import { files } from "./files";
import type { Module } from "./module";
import { qbittorrent } from "./qbittorrent";
import { seerr } from "./seerr";
import { weather } from "./weather";

/** In the order of the home screen. The other list is internal/modules, in Go. */
export const modules: Module[] = [weather, qbittorrent, seerr, files];

/** The one that has this screen. */
export const moduleOf = (screen: string): Module | undefined => modules.find(({ screens }) => screens.some((name) => name === screen));

export const isModule = (name: string): name is ModuleId => modules.some(({ id }) => id === name);
