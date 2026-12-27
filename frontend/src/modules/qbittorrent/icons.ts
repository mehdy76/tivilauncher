import type { SignId, TorrentState } from "./types";

/** Of the tile: an arrow that falls into a tray. Filled on a 24 x 24 grid. */
export const tileIcon =
  "M12 2a1.600 1.600 0 0 1 1.600 1.600v7.700l2.500-2.500a1.600 1.600 0 0 1 2.300 2.300l-5.300 5.200a1.600 1.600 0 0 1-2.200 0l-5.300-5.200a1.600 1.600 0 0 1 2.300-2.300l2.500 2.500V3.600A1.600 1.600 0 0 1 12 2ZM3.600 14.500a1.600 1.600 0 0 1 1.600 1.600v2.700h13.600v-2.700a1.600 1.600 0 0 1 3.200 0V19.500a2.500 2.500 0 0 1-2.500 2.500h-15A2.500 2.500 0 0 1 2 19.500v-3.400a1.600 1.600 0 0 1 1.600-1.600Z";

/** Stroked on a 24 x 24 grid. */
export const signs: Record<SignId, string> = {
  down: "M12 4v15 M5.500 12.500 12 19l6.500-6.500",
  up: "M12 20V5 M5.500 11.500 12 5l6.500 6.500",
  wait: "M12 3.500a8.500 8.500 0 1 0 0 17 8.500 8.500 0 0 0 0-17Z M12 7.500V12l3 2",
  pause: "M8.500 5.500v13 M15.500 5.500v13",
  check: "m5 12.500 4.500 4.500L19 7.500",
  alert: "M12 3 22 20.500H2Z M12 9.500v5 M12 17.400v.2",
  stalled: "M7 3.500h10 M7 20.500h10 M8 3.500c0 5 8 5.500 8 8.500s-8 3.500-8 8.500 M16 3.500c0 5-8 5.500-8 8.500s8 3.500 8 8.500",
  search: "M10.500 4a6.500 6.500 0 1 0 0 13 6.500 6.500 0 0 0 0-13Z M15.500 15.500 20.500 20.500",
  move: "M3.500 12h16 M13.500 6l6 6-6 6",
  unknown: "M8.500 9a3.500 3.500 0 1 1 5.500 2.900c-1.300.900-2 1.600-2 3.100 M12 19v.2",
};

export const signOf: Record<TorrentState, SignId> = {
  downloading: "down", metadata: "search", stalled: "stalled", queued: "wait", checking: "search", moving: "move", paused: "pause",
  seeding: "check", done: "check", error: "alert", missing: "alert", unknown: "unknown",
};
