// The paths of the PC. One that starts with "/" is one of Linux: "/" separates, capitals
// matter, and "\" may be in a name. Any other is one of Windows.
import type { Drive } from "./types";

const linux = (path: string): boolean => path.startsWith("/");
const separator = (path: string): string => (linux(path) ? "/" : "\\");

export const joined = (folder: string, name: string): string => folder + (folder.endsWith(separator(folder)) ? "" : separator(folder)) + name;

/** Windows makes no difference between capitals and small letters. */
export const samePath = (a: string, b: string): boolean => (linux(a) ? a === b : a.toLowerCase() === b.toLowerCase());

/** A drive of Windows shows by its look. A mount point of Linux only by the list of drives. */
export const isRoot = (path: string, drives: Drive[] = []): boolean => (linux(path) ? drives.some((drive) => drive.path === path) : path.endsWith("\\"));

/** The folder of a path, and what is above it. */
export function split(path: string): { name: string; above: string[] } {
  const names = (linux(path) ? path : path.replace(/^\\\\/, "")).split(separator(path)).filter(Boolean);
  return { name: names.at(-1) ?? path, above: names.slice(0, -1) };
}

/** C: of a path of Windows, or "" for one on a share, and on Linux. */
export const letterOf = (path: string): string => (!linux(path) && path[1] === ":" ? path.slice(0, 2) : "");

/** Where Linux mounts the disks that come and go, as internal/files does. */
const inMedia = (path: string): boolean => /^\/(media|run\/media|mnt)(\/|$)/.test(path);

/** Whether the disk of a path may not be there. */
export const mayLeave = (path: string): boolean => (linux(path) ? inMedia(path) : letterOf(path) !== "");

const holds = (drive: string, path: string): boolean =>
  linux(path) ? path === drive || path.startsWith(joined(drive, "")) : letterOf(drive) !== "" && samePath(letterOf(drive), letterOf(path));

/** The drive that a path is on: the deepest, when one is mounted in another. */
export const driveOf = (path: string, drives: Drive[]): Drive | undefined =>
  drives.filter((drive) => holds(drive.path, path)).sort((a, b) => b.path.length - a.path.length)[0];

/** Its disk is not there. */
export const isAway = (path: string, drives: Drive[]): boolean => mayLeave(path) && !driveOf(path, drives);

/** Of the drives of Linux, the one that is not a disk that was mounted: the home of the user. */
export const isHome = ({ path, type }: Drive): boolean => linux(path) && type === "fixed" && !inMedia(path);
