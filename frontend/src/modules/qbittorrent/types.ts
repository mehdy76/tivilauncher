import type { Hint, ScreenView } from "../../types";

declare module "../../types" {
  interface Modules {
    qbittorrent: { state: QBittorrentSnapshot; screens: "qbittorrent-setup" };
  }
}

/** Mirrors qbittorrent.State. */
export interface QBittorrentSnapshot {
  /** "" until it is set up. */
  url: string;
  /** "" when none is needed. The password never comes here. */
  user: string;
  /** "" until it is set up. Offline, the last torrents are kept. */
  status: "" | "connecting" | "ready" | "offline" | "refused" | "banned";
  /** The last good answer. */
  updated: string | null;
  /** Bytes per second, of all torrents. */
  down: number;
  up: number;
  /** How many there are, when only the first ones are given. */
  total: number;
  torrents: Torrent[];
}

export type TorrentState =
  | "downloading" | "metadata" | "stalled" | "queued" | "checking" | "moving" | "paused"
  | "seeding" | "done" | "error" | "missing" | "unknown";

/** Mirrors qbittorrent.Torrent. Sizes are bytes, speeds bytes per second. */
export interface Torrent {
  id: string;
  /** As its author wrote it. */
  name: string;
  state: TorrentState;
  /** 0 to 1. */
  progress: number;
  size: number;
  done: number;
  down: number;
  up: number;
  /** Seconds, null when unknown. */
  eta: number | null;
  /** Connected. */
  seeds: number;
  peers: number;
  ratio: number;
  /** Such as "tv-sonarr", or "". */
  category: string;
  added: string | null;
  finished: string | null;
  folder: string;
}

/** Why it could not be reached, "" when it was. */
export type ConnectResult = "" | "invalid" | "unreachable" | "refused" | "banned" | "other" | "failed";

export type FilterId = "all" | "active" | "finished" | "attention";

export interface FilterView {
  id: FilterId;
  label: string;
  count: number;
  current: boolean;
}

/** Names of icons.ts. */
export type SignId = "down" | "up" | "wait" | "pause" | "check" | "alert" | "stalled" | "search" | "move" | "unknown";

export interface TorrentRow {
  id: string;
  title: string;
  quality: string;
  sign: SignId;
  /** The state in words: the icon is never alone. */
  state: string;
  alert: boolean;
  finished: boolean;
  /** Nothing comes in: its bar is quieter. */
  still: boolean;
  /** Time left, or when it ended. */
  time: string;
  speed: string;
  origin: string;
  /** 0 to 1. */
  progress: number;
  /** Empty when there is no progress to follow: it is finished, or its files are gone. */
  percent: string;
  size: string;
}

export interface TorrentsView extends ScreenView {
  /** The paused ones are among those in progress, here as in the filter. */
  summary: { active: string; paused: string; down: string; up: string };
  filters: FilterView[];
  /** There is something on that side. */
  before: boolean;
  after: boolean;
  rows: TorrentRow[];
  focused: number;
  /** Instead of the rows, when the filter has none. */
  nothing: string;
  hints: Hint[];
  /** Left and right do something, in words. */
  filtering: string;
  /** That some are not in the list. */
  cut: string;
}

export type TorrentAction = "pause" | "resume" | "close";

export interface DetailsView {
  title: string;
  /** Empty when the title says it all. */
  name: string;
  row: TorrentRow;
  /** What the state means, when there is something to know. */
  meaning: string;
  facts: { label: string; value: string }[];
  folder: { label: string; value: string } | undefined;
  actions: { id: TorrentAction; label: string; busy: boolean }[];
  focused: number;
  button: string;
  message: string;
}
