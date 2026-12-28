import { onLinux } from "../../system";
import type { SimulatedModule } from "../dev";
import type { FileEntry, Kind, Listing, Outcome, Start, Status, Volume } from "./types";

// ?screen=files, &files=failed for a page without its drives, &unplug=8 to pull the USB
// drive out after as many seconds (it comes back 10 s later), &drives=9 for more drives,
// &favourites for some favourite folders, &cut for a folder that is too large,
// &system=linux for the paths of Linux.
const query = new URLSearchParams(location.search);
const started = Date.now();
const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));

const home = "C:\\Users\\camille";
const kinds: Record<string, Kind> = { mkv: "video", mp4: "video", jpg: "picture", png: "picture", flac: "music", mp3: "music", srt: "subtitle", pdf: "document", docx: "document", txt: "document", zip: "archive", exe: "program" };

let day = 0;
/** A name that ends with a backslash is a folder; one that starts with a dash is hidden. */
function entry(text: string, size = 0): FileEntry {
  const hidden = text.startsWith("-");
  const name = text.replace(/^-/, "").replace(/\\$/, "");
  const kind = text.endsWith("\\") ? "folder" : (kinds[name.split(".").at(-1)!.toLowerCase()] ?? "other");
  day += 1;
  return { name, kind, size: kind === "folder" ? 0 : size || (day * 73_856_093) % 9_000_000, modified: Date.UTC(2026, 11, 26, 20) - day * 41 * 3_600_000, hidden };
}

const folders: Record<string, FileEntry[]> = {
  "C:\\": ["Jeux\\", "Program Files\\", "Program Files (x86)\\", "Users\\", "Windows\\", "-$Recycle.Bin\\", "-ProgramData\\", "-System Volume Information\\", "-pagefile.sys"].map((name) => entry(name)),
  "C:\\Users": ["camille\\", "Public\\", "-Default\\"].map((name) => entry(name)),
  [home]: ["Desktop\\", "Documents\\", "Downloads\\", "Music\\", "Pictures\\", "Videos\\", "-AppData\\"].map((name) => entry(name)),
  [`${home}\\Videos`]: [
    entry("Séries\\"), entry("Vacances 2025\\"), entry("Dossier vide\\"), entry("Rien que des cachés\\"),
    entry("Le Voyage dans la Lune (1902).mkv", 1_480_000_000), entry("Le Voyage dans la Lune (1902).fr.srt", 48_200), entry("Metropolis (1927) Restored.mkv", 14_300_000_000),
    entry("Un.film.dont.le.nom.est.vraiment.tres.long.et.ne.tient.sur.aucun.ecran.2024.MULTi.TRUEFRENCH.2160p.UHD.BluRay.REMUX.HDR10.Atmos.x265-EQUIPE.mkv", 61_700_000_000),
    entry("Anniversaire.mp4", 812_000_000), entry("affiche.jpg", 342_000), entry("à lire.txt", 612), entry("sous-titres.zip", 91_000),
  ],
  [`${home}\\Videos\\Dossier vide`]: [],
  [`${home}\\Videos\\Rien que des cachés`]: [entry("-desktop.ini"), entry("-Thumbs.db")],
  [`${home}\\Videos\\Séries`]: Array.from({ length: 24 }, (_, i) => entry(`Épisode ${i + 1}.mkv`, 700_000_000 + i * 13_000_000)),
  [`${home}\\Downloads`]: Array.from({ length: 5200 }, (_, i) => entry(["capture", "Facture", "Album", "archive", "note"][i % 5]! + ` ${i + 1}.${["png", "pdf", "flac", "zip", "txt"][i % 5]}`)),
  [`${home}\\Music`]: ["Django Reinhardt\\", "Nina Simone\\", "01 - Gymnopédie n° 1.flac", "02 - Clair de lune.mp3"].map((name) => entry(name)),
  "E:\\": ["Films\\", "Photos de la fête\\", "Installer.exe", "Billets de train.pdf", "IMG_2041.jpg", "IMG_2042.jpg"].map((name) => entry(name)),
  "E:\\Films": ["Nosferatu.mkv", "Le Cuirassé Potemkine.mkv"].map((name) => entry(name, 4_700_000_000)),
  "Z:\\": ["Films\\", "Sauvegardes\\"].map((name) => entry(name)),
};

const unplug = Number(query.get("unplug"));
const plugged = (): boolean => {
  const seconds = (Date.now() - started) / 1000;
  return !unplug || seconds < unplug || seconds > unplug + 10;
};

let favourites = query.has("favourites") ? ["E:\\Films", `${home}\\Videos\\Séries`, `${home}\\Videos\\Vacances 2025`] : [];

const start = (): Start => ({
  favourites,
  drives: [
    { path: "C:\\", type: "fixed" as const },
    { path: "D:\\", type: "optical" as const },
    ...(plugged() ? [{ path: "E:\\", type: "removable" as const }] : []),
    { path: "Y:\\", type: "network" as const },
    { path: "Z:\\", type: "network" as const },
    ...[..."FGHIJKLMN"].map((letter) => ({ path: `${letter}:\\`, type: "fixed" as const })),
  ].slice(0, Number(query.get("drives")) || (plugged() ? 5 : 4)),
  places: [
    { id: "videos", path: `${home}\\Videos` }, { id: "pictures", path: `${home}\\Pictures` }, { id: "music", path: `${home}\\Music` },
    { id: "downloads", path: `${home}\\Downloads` }, { id: "documents", path: `${home}\\Documents` }, { id: "desktop", path: `${home}\\Desktop` },
  ],
});

const giga = 1024 ** 3;
const volumes: Record<string, Volume> = {
  "C:\\": { status: "ready", label: "", total: 476 * giga, free: 118 * giga },
  "D:\\": { status: "unplugged", label: "", total: 0, free: 0 },
  "E:\\": { status: "ready", label: "CLÉ DE CAMILLE", total: 57.6 * giga, free: 4.2 * giga },
  "Y:\\": { status: "unreachable", label: "Archives", total: 0, free: 0 },
  "Z:\\": { status: "ready", label: "Médiathèque du salon", total: 7452 * giga, free: 2210 * giga },
};

/** Y: is off, and Z: takes 6 seconds. */
async function list(path: string, hidden: boolean): Promise<Listing> {
  const failed = (status: Status): Listing => ({ status, entries: [], hidden: 0, cut: false });
  await wait(path.startsWith("Z:") ? 6000 : path.startsWith("Y:") ? 2500 : 40);
  if (path.startsWith("Y:")) return failed("unreachable");
  if (path.startsWith("D:") || (path.startsWith("E:") && !plugged())) return failed("unplugged");
  if (/Windows|System Volume|AppData|Default/.test(path)) return failed("denied");
  if (path.endsWith("Vacances 2025")) return failed("gone");
  if (path.endsWith("Desktop")) return failed("failed");
  if (path.endsWith("Sauvegardes")) return failed("slow");
  const entries = folders[path] ?? ["Un dossier\\", "Un fichier.txt"].map((name) => entry(name));
  const shown = entries.filter((found) => hidden || !found.hidden);
  return { status: "ready", entries: shown, hidden: entries.length - shown.length, cut: path.endsWith("Downloads") && query.has("cut") };
}

// Linux shows the same disks where it mounts them. What is below works on the paths of
// Windows, and these two translate at the door. The home folder stands for the C: drive.
const mounts: [string, string][] = [
  [home, "/home/camille"], ["D:\\", "/media/camille/DVD"], ["E:\\", "/media/camille/CLÉ DE CAMILLE"],
  ["Y:\\", "/mnt/Archives"], ["Z:\\", "/mnt/Médiathèque du salon"], ...[..."FGHIJKLMN"].map((letter): [string, string] => [`${letter}:\\`, `/mnt/Disque ${letter}`]),
];
const under = (path: string): string => (path.endsWith("\\") ? path : `${path}\\`);

function shown(path: string): string {
  if (path === "C:\\") return "/home/camille";
  for (const [kept, mount] of mounts) {
    if (path === kept) return mount;
    if (path.startsWith(under(kept))) return `${mount}/${path.slice(under(kept).length).replaceAll("\\", "/")}`;
  }
  return path;
}

function kept(path: string): string {
  for (const [folder, mount] of mounts) {
    if (path === mount) return folder;
    if (path.startsWith(`${mount}/`)) return under(folder) + path.slice(mount.length + 1).replaceAll("/", "\\");
  }
  return path;
}

/** The first screen, as this system writes its paths. */
function startShown(): Start {
  const { favourites, drives, places } = start();
  if (!onLinux()) return { favourites, drives, places };
  return {
    favourites: favourites.map(shown),
    drives: drives.map(({ path, type }) => ({ type, path: shown(path) })),
    places: places.map(({ id, path }) => ({ id, path: shown(path) })),
  };
}

/** A disk that is mounted has the name of its folder, the home folder none. */
function volumeOf(path: string): Volume {
  const windows = path === "/home/camille" ? "C:\\" : kept(path);
  const volume = volumes[windows] ?? { status: "ready", label: `Disque ${windows[0]}`, total: 931 * giga, free: 300 * giga };
  return onLinux() ? { ...volume, label: path.startsWith("/home/") ? "" : path.split("/").at(-1)! } : volume;
}

const state = { phones: false, changes: 0 };

/** Renames, or deletes without a name. "Windows" is protected, and "Metropolis" is open in a program. */
async function alter(path: string, name: string, forever: boolean): Promise<Outcome> {
  await wait(path.includes("Séries") ? 2500 : 120);
  const at = path.lastIndexOf("\\");
  const above = at === 2 ? path.slice(0, 3) : path.slice(0, at);
  const old = path.slice(at + 1);
  const entries = folders[above] ?? [];
  const found = entries.find((one) => one.name === old);
  if (/^C:\\(Windows|Program|Users)/.test(path) && !path.startsWith(`${home}\\Videos\\`)) return "protected";
  if (old.startsWith("Metropolis")) return "used";
  if (!found) return "gone";
  if (!name) {
    // The disc of the simulated PC has a bin, but not for what is too large.
    if (!forever && found.size > 50_000_000_000) return "permanent";
    folders[above] = entries.filter((one) => one !== found);
    return "ready";
  }
  if (/[\\/:*?"<>|]|\.$/.test(name)) return "name";
  if (entries.some((one) => one !== found && one.name.toLowerCase() === name.toLowerCase())) return "exists";
  folders[above] = entries.map((one) => (one === found ? { ...one, name } : one));
  return "ready";
}

export const simulated: SimulatedModule = {
  tile: { id: "files", name: "Fichiers", icon: "files", image: "", url: "", hue: 135, status: "idle", view: "files", source: "", reason: "" },
  state,
  call: async (method, argument) => {
    const { path: asked, hidden } = argument as { path: string; hidden: boolean };
    const path = asked && kept(asked);
    if (method === "start") {
      if (query.get("files") === "failed") throw new Error("simulated");
      return startShown();
    }
    if (method === "favourite") {
      const { on } = argument as { on: boolean };
      favourites = [...favourites.filter((other) => other !== path), ...(on ? [path] : [])];
      return startShown();
    }
    if (method === "phones") return void (state.phones = (argument as { on: boolean }).on);
    if (method === "rename" || method === "delete") {
      const { name = "", forever = false } = argument as { name?: string; forever?: boolean };
      return alter(path, name, forever);
    }
    if (method === "check") return path.startsWith("E:") && !plugged() ? "unplugged" : "ready";
    if (method === "list") return list(path, hidden);
    await wait(path.startsWith("Z:") ? 3000 : 300);
    return volumeOf(asked);
  },
};
