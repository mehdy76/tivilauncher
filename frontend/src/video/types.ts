/** Mirrors video.Track. */
export interface Track {
  id: number;
  language?: string;
  title?: string;
  codec?: string;
  channels?: number;
  default?: boolean;
  forced?: boolean;
  /** A file next to the video. */
  external?: boolean;
}

export interface Chapter {
  title: string;
  /** In seconds. */
  time: number;
}

/** What cmd/tivilauncher-video tells the page: video.Playing without its path, and more. */
export interface View {
  serial: number;
  /** Another number for each video opened. */
  video: number;
  title: string;
  /** In seconds, when the page received it. It goes on by itself, at `speed`. */
  position: number;
  duration: number;
  paused: boolean;
  loading: boolean;
  speed: number;
  /** ID of the track, 0 for none. */
  audio: number;
  subtitle: number;
  audios: Track[];
  subtitles: Track[];
  previous: boolean;
  next: boolean;
  nextTitle?: string;
  error: "" | "missing" | "unreadable" | "engine";
  ended: boolean;
  /** Where it started, in seconds, when that was not the start. */
  resumed: number;
  chapters: Chapter[];
  picture: { width: number; height: number; hdr: boolean; codec: string; hardware: boolean };
}

/** Mirrors video.Order. */
export interface Order {
  do: "" | "toggle" | "play" | "pause" | "seek" | "skip" | "next" | "previous" | "audio" | "subtitle" | "speed";
  path?: string;
  value?: number;
  restart?: boolean;
}

export const speeds = [0.5, 0.75, 1, 1.25, 1.5, 2] as const;

/** What the user chose in the player. */
export interface Settings {
  /** Of the last track chosen, "" for none yet. */
  audioLanguage: string;
  /** The same, or "off". */
  subtitleLanguage: string;
  /** In percent, 60 to 200. */
  subtitleSize: number;
  /** In seconds, of this video only. */
  subtitleDelay: number;
  audioDelay: number;
  fit: "whole" | "fill";
  /** The receiver decodes Dolby and DTS. */
  passthrough: boolean;
  autoNext: boolean;
}
