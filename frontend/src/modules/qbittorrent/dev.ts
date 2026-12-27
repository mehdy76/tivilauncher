import type { SimulatedModule } from "../dev";
import type { ConnectResult, QBittorrentSnapshot, Torrent, TorrentState } from "./types";

const query = typeof location === "undefined" ? new URLSearchParams() : new URLSearchParams(location.search);
const ago = (hours: number) => new Date(Date.now() - hours * 3_600_000).toISOString();
const giga = 1e9;

/** Invented films and series. */
function torrent(id: string, name: string, state: TorrentState, progress: number, size: number, hours: number, more: Partial<Torrent> = {}): Torrent {
  const running = state === "downloading";
  const ended = state === "seeding" || state === "done";
  return {
    id, name, state, progress, size: size * giga, done: size * giga * progress, down: running ? 3.1e6 : 0, up: running ? 2.4e5 : 0,
    eta: null, seeds: running ? 24 : 0, peers: running ? 7 : 0, ratio: ended ? 1.27 : 0.08,
    category: "tv-sonarr", added: ago(hours), finished: ended ? ago(hours - 0.7) : null, folder: "D:\\Téléchargements\\Séries", ...more,
  };
}

const films = { category: "radarr", folder: "D:\\Téléchargements\\Films" };
const torrents: Torrent[] = [
  torrent("a1", "Les.Marees.Hautes.S02E04.1080p.WEB.H264-LUNE", "downloading", 0.42, 3.2, 1, { down: 6.4e6 }),
  torrent("a2", "Le.Dernier.Phare.2026.2160p.UHD.BluRay.REMUX.HDR.HEVC-PHARE", "downloading", 0.08, 58.4, 2, { ...films, down: 5.2e6 }),
  torrent("a3", "Night.Train.to.Bergen.S01E01.720p.HDTV.x264-FJORD", "downloading", 0.965, 0.92, 3, { down: 8.1e5 }),
  torrent("b1", "Une.Histoire.Interminable.Racontee.par.Ceux.qui.Etaient.la.et.par.Quelques.Autres.qui.Auraient.Voulu.y.Etre.2025.MULTi.VFF.1080p.WEB-DL.DDP5.1.Atmos.H.264-TRESLONG", "stalled", 0.71, 7.8, 30, films),
  torrent("b2", "Glass.Harbour.S03.1080p.BluRay.x265-HARBOUR", "metadata", 0, 0, 0.2),
  torrent("c1", "The.Cartographers.Daughter.2024.1080p.WEB-DL.H264-ATLAS", "error", 0.55, 9.1, 50, films),
  torrent("c2", "Petites.Planetes.S01E03.1080p.WEB.H264-ORBITE", "missing", 1, 2.4, 90),
  torrent("d1", "Les.Marees.Hautes.S02E05.1080p.WEB.H264-LUNE", "queued", 0, 3.3, 0.9),
  torrent("d2", "Vent.d.Ouest.2023.720p.BluRay.x264-OUEST", "paused", 0.33, 4.6, 20, films),
  torrent("e1", "Les.Marees.Hautes.S02E03.1080p.WEB.H264-LUNE", "seeding", 1, 3.1, 4, { up: 1.1e6 }),
  torrent("e2", "ubuntu-26.04-desktop-amd64.iso", "seeding", 1, 6.1, 26, { category: "", folder: "D:\\Téléchargements", ratio: 14.8 }),
  torrent("e3", "Glass.Harbour.S02.1080p.BluRay.x265-HARBOUR", "done", 1, 41.7, 80),
  torrent("e4", "Un.Jardin.en.Hiver.2022.2160p.WEB-DL.DV.HDR.H265-GIVRE", "done", 1, 18.9, 200, films),
  torrent("e5", "Night.Train.to.Bergen.S01E00.Pilot.720p.HDTV.x264-FJORD", "done", 1, 0.87, 500),
];

// ?qb=none, connecting, offline, stale, refused, banned, empty or many
const wanted = query.get("qb") ?? "";
const bare = ["none", "connecting", "offline", "refused", "banned", "empty"].includes(wanted);
const many = Array.from({ length: 200 }, (_, i) => {
  const model = torrents[i % torrents.length]!;
  return { ...model, id: `${model.id}-${i}`, name: model.name.replace(/S0\d(E\d\d)?/, (found) => found.replace(/^S0\d/, `S${String((i % 9) + 1).padStart(2, "0")}`)), added: ago(i) };
});

const state: QBittorrentSnapshot = {
  url: wanted === "none" ? "" : "http://192.168.1.20:8080",
  user: wanted === "none" ? "" : "admin",
  status: wanted === "none" ? "" : wanted === "stale" ? "offline" : bare && wanted !== "empty" ? (wanted as QBittorrentSnapshot["status"]) : "ready",
  updated: bare && wanted !== "empty" ? null : ago(wanted === "stale" ? 0.4 : 0),
  down: 0, up: 0,
  total: bare ? 0 : wanted === "many" ? 1243 : torrents.length,
  torrents: bare ? [] : wanted === "many" ? many : torrents,
};

/** What two seconds change. Nothing is announced from here: see the timer below. */
function advance(seconds: number): void {
  for (const one of state.torrents) {
    if (one.state === "downloading") {
      one.down = Math.max(4e5, one.down * (0.9 + Math.random() * 0.2));
      one.done = Math.min(one.size, one.done + one.down * seconds);
      one.progress = one.done / one.size;
      one.eta = Math.round((one.size - one.done) / one.down);
      if (one.progress >= 1) Object.assign(one, { state: "seeding", down: 0, eta: null, finished: new Date().toISOString() });
    }
  }
  state.down = state.torrents.reduce((sum, { down }) => sum + down, 0);
  state.up = state.torrents.reduce((sum, { up }) => sum + up, 0);
}
if (state.status === "ready") advance(0);

let changed = (): void => {};
if (state.status === "ready") {
  setInterval(() => {
    advance(2);
    state.updated = new Date().toISOString();
    changed();
  }, 2000);
}

const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));

export const simulated: SimulatedModule = {
  tile: { id: "qbittorrent", name: "qBittorrent", icon: "qbittorrent", image: "", url: "", hue: 260, status: "idle", view: "qbittorrent", source: "", reason: "" },
  state,
  follow: (listener) => (changed = listener),
  call: async (method, argument) => {
    if (method === "refresh") return null;
    // ?connect=invalid, unreachable, refused, banned, other or failed
    if (method === "connect") {
      await wait(900);
      const result = (query.get("connect") ?? "") as ConnectResult;
      if (result) return result;
      const { url, user } = argument as { url: string; user: string };
      Object.assign(state, { url: `http://${url}`, user, status: "ready", torrents, total: torrents.length });
      return "";
    }
    if (method === "forget") return void Object.assign(state, { url: "", user: "", status: "", torrents: [], total: 0, updated: null });
    // ?act=failed or ignored
    await wait(900);
    if (query.get("act") === "failed") throw new Error("simulated");
    const one = state.torrents.find(({ id }) => id === argument);
    if (!one || query.get("act") === "ignored") return null;
    const over = one.progress >= 1;
    if (method === "pause") Object.assign(one, { state: over ? "done" : "paused", down: 0, up: 0, eta: null });
    else Object.assign(one, { state: over ? "seeding" : "downloading", down: over ? 0 : 3e6, seeds: 12 });
    advance(0);
    return null;
  },
};
