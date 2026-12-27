import type { Snapshot } from "../../types";
import type { ModuleRow } from "../module";
import { join } from "../../screens/build";
import { signs } from "./icons";
import { qbittorrentTextsFor } from "./texts";
import { arranged, isBlocked, isFinished, rowOf } from "./torrents";
import type { Torrent } from "./types";

/** As many as the headlines. */
const shown = 6;
const day = 24 * 3_600_000;

/** What is on its way, problems first. Without any, what just arrived. */
function chosen({ qbittorrent }: Snapshot, now: Date): Torrent[] {
  if (isBlocked(qbittorrent)) return [];
  const all = arranged(qbittorrent.torrents);
  const coming = all.filter((torrent) => !isFinished(torrent));
  const recent = (torrent: Torrent) => now.getTime() - Date.parse(torrent.finished ?? "") < day;
  return (coming.length ? coming : all.filter(recent)).slice(0, shown);
}

/** The downloads, for Discover. */
export const downloads: ModuleRow = {
  id: "qbittorrent",
  before: "news",
  shape: "lines",
  name: "qBittorrent",
  title: (t) => qbittorrentTextsFor(t).discover.title,
  missing: ({ qbittorrent: { url } }, t) => (url ? "" : qbittorrentTextsFor(t).discover.missing),
  entries(snapshot, now, t) {
    const live = snapshot.qbittorrent.status !== "offline";
    return chosen(snapshot, now).map((torrent) => {
      const { id, title, quality, sign, state, alert, time, finished, percent, progress, size } = rowOf(torrent, now, t);
      return {
        tile: { id, name: title, title: "", details: join(state, (live || finished ? time : "") || quality), image: "", progress: 0 },
        ok: qbittorrentTextsFor(t).details,
        mark: { sign: signs[sign], alert, value: percent || size, ...(percent ? { progress } : {}) },
      };
    });
  },
};
