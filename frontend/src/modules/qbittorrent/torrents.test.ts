import { describe, expect, test } from "vitest";
import en from "../../i18n/en";
import t from "../../i18n/fr";
import type { Card, Snapshot } from "../../types";
import { qbittorrent as module } from ".";
import { durationText, momentText, percentText, sizeText, speedText } from "./measures";
import { arranged, buildDetails, buildTorrents, cardOf, factsOf, filtersOf } from "./torrents";
import type { QBittorrentSnapshot, Torrent } from "./types";

const now = new Date(2026, 11, 27, 20, 0);
const plain = (text: string) => text.replace(/[\u00a0\u202f]/g, " ");
const torrent = (id: string, state: Torrent["state"], more: Partial<Torrent> = {}): Torrent => ({
  id, name: `Show.${id}.S01E01.1080p`, state, progress: 0.5, size: 2e9, done: 1e9, down: 0, up: 0, eta: null, seeds: 0, peers: 0, ratio: 0,
  category: "tv-sonarr", added: new Date(2026, 11, 27, 10).toISOString(), finished: null, folder: "D:\\", ...more,
});
const over = (id: string, day: number, state: Torrent["state"] = "done") => torrent(id, state, { progress: 1, finished: new Date(2026, 11, day).toISOString() });
const snapshot = (more: Partial<QBittorrentSnapshot> = {}, engine = "claude"): Snapshot => ({
  apps: [], settings: { unsaved: false, engine },
  qbittorrent: { url: "http://nas:8080", user: "", status: "ready", updated: now.toISOString(), down: 12.4e6, up: 0, total: more.torrents?.length ?? 0, torrents: [], ...more },
}) as unknown as Snapshot;
const view = (more: Partial<QBittorrentSnapshot>, filter: "all" | "active" | "finished" | "attention" = "all") => buildTorrents(snapshot(more), { filter, focused: 0 }, now, t);

const all = [
  over("old", 1), torrent("paused", "paused"), torrent("queued", "queued"), over("new", 26, "seeding"), torrent("down", "downloading", { down: 5e6, eta: 720 }),
  torrent("stalled", "stalled"), torrent("missing", "missing", { progress: 1 }), torrent("error", "error"),
];

describe("measures", () => {
  test.each([
    [0, "0 Ko"], [1, "1 Ko"], [999_400, "1 Mo"], [1_234_000, "1,2 Mo"], [870e6, "870 Mo"], [999.96e6, "1 Go"], [58.4e9, "58,4 Go"], [2e12, "2 To"], [NaN, "0 Ko"],
  ])("%d bytes", (bytes, text) => expect(plain(sizeText(bytes, t))).toBe(text));

  test("speeds keep their decimal, in the language", () => {
    expect(plain(speedText(12e6, t))).toBe("12,0 Mo/s");
    expect(plain(speedText(12.44e6, en))).toBe("12.4 MB/s");
    expect(plain(speedText(886e3, t))).toBe("886 Ko/s");
  });

  test.each([
    [null, ""], [-1, ""], [8_640_000, ""], [30, "moins d’une minute"], [720, "12 min"], [3570, "1 h"], [12_000, "3 h 20"], [90_000, "1 j 1 h"], [172_800, "2 j"],
  ])("%s seconds", (seconds, text) => expect(plain(durationText(seconds, t))).toBe(text));

  test("a percentage only ends at the end", () => {
    expect(plain(percentText(0.9999, t))).toBe("99 %");
    expect(percentText(1, en)).toBe("100%");
  });

  test("a moment is a time today, else a date", () => {
    expect(momentText(new Date(2026, 11, 27, 9, 5).toISOString(), now, t)).toBe("à 09:05");
    expect(momentText(new Date(2026, 11, 6).toISOString(), now, t)).toBe("le 6 décembre");
    expect(momentText(new Date(2025, 0, 6).toISOString(), now, t)).toBe("le 6 janvier 2025");
    expect(momentText("nonsense", now, t)).toBe("");
  });
});

describe("the list", () => {
  test("starts with what needs someone, and ends with what is finished, the latest first", () => {
    expect(arranged(all).map(({ id }) => id)).toEqual(["error", "missing", "down", "stalled", "paused", "queued", "new", "old"]);
  });

  test("neither speed nor progress moves a row", () => {
    const before = arranged(all).map(({ id }) => id);
    const later = all.map((one) => ({ ...one, down: one.id === "stalled" ? 9e9 : 0, progress: one.progress === 1 ? 1 : 0.9, eta: 3 }));
    expect(arranged([...later].reverse()).map(({ id }) => id)).toEqual(before);
  });

  test("filters say how many they hold, and empty ones are left out", () => {
    expect(filtersOf(all, "all")).toEqual([{ id: "all", count: 8 }, { id: "active", count: 4 }, { id: "finished", count: 2 }, { id: "attention", count: 3 }]);
    expect(filtersOf([over("a", 1)], "all").map(({ id }) => id)).toEqual(["all", "finished"]);
    expect(filtersOf([over("a", 1)], "attention").map(({ id }) => id)).toEqual(["all", "finished", "attention"]);
  });

  test("the summary and the filter give the same number to the same words", () => {
    const { summary, filters } = view({ torrents: all });
    expect(summary).toMatchObject({ active: "4 en cours", paused: "dont 1 en pause" });
    expect(filters.find(({ id }) => id === "active")).toMatchObject({ label: "En cours", count: 4 });
    expect(view({ torrents: [torrent("a", "paused")] }).summary).toMatchObject({ active: "1 en pause", paused: "" });
  });

  test("a row says its state in words, and only calls for help when it needs it", () => {
    const rows = Object.fromEntries(view({ torrents: all }).rows.map((row) => [row.id, row]));
    expect(rows.down).toMatchObject({ title: "Show down S01E01", quality: "1080p", state: "Téléchargement", origin: "Sonarr", alert: false });
    expect(plain(`${rows.down!.time} ${rows.down!.speed} ${rows.down!.percent}`)).toBe("reste 12 min 5,0 Mo/s 50 %");
    expect(rows.new).toMatchObject({ state: "Terminé, en partage", finished: true, percent: "" });
    expect(rows.missing!.percent).toBe("");
    expect(Object.values(rows).filter(({ alert }) => alert).map(({ id }) => id)).toEqual(["error", "missing", "stalled"]);
    expect(view({ torrents: [torrent("a", "novelty" as "unknown")] }).rows[0]!.state).toBe("État inconnu");
  });

  test("says when it is not whole", () => {
    expect(plain(view({ torrents: all, total: 1243 }).cut)).toBe("Les 8 premiers sur 1 243");
    expect(view({ torrents: all, total: 8 }).cut).toBe("");
  });
});

describe("every state", () => {
  test.each([
    ["", "Vos téléchargements sur la TV", "OK"], ["connecting", "Connexion à qBittorrent…", "Retour"], ["offline", "qBittorrent ne répond pas", "OK"],
    ["refused", "qBittorrent refuse le mot de passe", "OK"], ["banned", "qBittorrent bloque ce PC", "Retour"], ["ready", "Aucun téléchargement", "Retour"],
  ] as const)("%s, with nothing to show", (status, title, button) => {
    expect(view({ status, updated: null }).panel).toMatchObject({ title, action: { button } });
  });

  test("an old list stays, with its time and without its speeds", () => {
    const old = view({ status: "offline", torrents: all, updated: new Date(2026, 11, 27, 19, 30).toISOString() });
    expect(old.panel).toBeUndefined();
    expect(old.note).toBe("qBittorrent ne répond plus, liste de 19:30");
    expect(old.summary.down).toBe("");
    expect(old.rows.every(({ speed }) => speed === "")).toBe(true);
  });

  test("an empty filter says so, and keeps its place", () => {
    const { nothing, filters, hints } = view({ torrents: [over("a", 1)] }, "attention");
    expect(nothing).toBe("Tout va bien, il n’y a plus rien à surveiller.");
    expect(filters.at(-1)).toMatchObject({ current: true, count: 0 });
    expect(hints).toHaveLength(1);
  });
});

describe("the details", () => {
  const details = (one: Torrent) => buildDetails(one, { focused: 0, gone: false, busy: false, problem: "" }, now, t);
  const fact = (one: Torrent, label: string) => details(one).facts.find((found) => found.label === label)?.value;

  test("the first action is what one came for", () => {
    const first = (one: Torrent) => details(one).actions[0]!.label;
    expect([torrent("a", "downloading"), torrent("a", "paused"), over("a", 1, "seeding"), over("a", 1), torrent("a", "error")].map(first)).toEqual([
      "Mettre en pause", "Reprendre", "Arrêter le partage", "Reprendre le partage", "Réessayer",
    ]);
  });

  test("leave out what is unknown", () => {
    expect(fact(torrent("a", "downloading", { seeds: 24, peers: 7 }), "Partagé par")).toBe("24 personnes, 7 en partie");
    expect(fact(torrent("a", "stalled"), "Partagé par")).toBe("personne pour l’instant");
    expect(fact(torrent("a", "downloading"), "Temps restant")).toBeUndefined();
    // Go says 0 when there is no limit.
    expect(fact(over("a", 1), "Ratio de partage")).toBeUndefined();
    expect(fact(torrent("a", "seeding", { progress: 1, ratio: 1.27 }), "Ratio de partage")).toBe("1,27");
  });
});

describe("around it", () => {
  const card = { action: { button: "OK", label: "Ouvrir" } } as Card;
  const message = (more: Partial<QBittorrentSnapshot>) => plain(cardOf(card, snapshot(more), t).message ?? "");

  test("its tile", () => {
    expect(message({ torrents: [torrent("a", "downloading"), torrent("b", "downloading")] })).toBe("2 en cours, 12,4 Mo/s");
    expect(message({ torrents: all })).toBe("2 en erreur, 4 en cours, 12,4 Mo/s");
    expect(message({ torrents: [over("a", 1)] })).toBe("Aucun téléchargement en cours");
    expect(message({ status: "banned" })).toBe("Bloqué par qBittorrent pour un moment");
    expect(cardOf(card, snapshot({ status: "" }), t).action?.label).toBe("Relier qBittorrent");
  });

  test("titles are only told to a model on this PC", () => {
    const told = (engine: string) => plain(factsOf(snapshot({ torrents: all }, engine), t)[0]!.value);
    expect(told("claude")).toBe(told("groq"));
    expect(told("claude")).toContain("4 en cours");
    expect(told("claude")).not.toContain("Show");
    expect(told("ollama")).toContain("Show down S01E01 (téléchargement, 50 %, reste 12 min)");
  });

  test("its line in the settings", () => {
    expect(module.setting!.words(snapshot(), t).value).toBe("nas:8080");
    expect(module.setting!.words(snapshot({ url: "" }), t)).toMatchObject({ value: "Non relié", summary: "" });
  });
});
