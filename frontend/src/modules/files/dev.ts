import type { SimulatedModule } from "../dev";
import type { FileEntry, Kind, Listing, Outcome, Start, Status, Volume } from "./types";

// ?screen=files, videos or photos (&keys=ok goes into a folder, see dev.ts), &files=failed for a page without its drives, &unplug=8 to pull the USB
// drive out after as many seconds (it comes back 10 s later), &drives=9 for more drives,
// &favourites for some favourite folders, &cut for a folder that is too large,
// &photos=unconfigured when no folder of photos was chosen on the PC.
const query = new URLSearchParams(location.search);
const started = Date.now();
const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));

const home = "C:\\Users\\camille";
const kinds: Record<string, Kind> = { mkv: "video", mp4: "video", jpg: "picture", png: "picture", heic: "picture", nef: "picture", flac: "music", mp3: "music", srt: "subtitle", pdf: "document", docx: "document", txt: "document", zip: "archive", exe: "program" };

/** A landscape, or a portrait, with its number. No real photo is ever read. */
export function drawn(n: number): string {
  const [w, h] = n % 5 === 3 ? [600, 800] : [800, 600];
  const hue = (n * 47) % 360;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" preserveAspectRatio="xMidYMid slice">
<path fill="hsl(${hue} 55% 68%)" d="M0 0h${w}v${h}H0z"/><circle cx="${w * 0.72}" cy="${h * 0.28}" r="${h * 0.11}" fill="hsl(${(hue + 40) % 360} 85% 82%)"/>
<path fill="hsl(${(hue + 150) % 360} 35% 40%)" d="M0 ${h * 0.75} ${w * 0.3} ${h * 0.42} ${w * 0.6} ${h * 0.74} ${w * 0.8} ${h * 0.58} ${w} ${h * 0.7}V${h}H0Z"/>
<text x="40" y="${h - 40}" font-family="sans-serif" font-size="64" fill="#fff">${n + 1}</text></svg>`;
  return `data:image/svg+xml,${encodeURIComponent(svg)}`;
}
const drawings = Array.from({ length: 60 }, (_, n) => drawn(n));

let day = 0;
/** A name that ends with a backslash is a folder; one that starts with a dash is hidden. */
function entry(text: string, size = 0): FileEntry {
  const hidden = text.startsWith("-");
  const name = text.replace(/^-/, "").replace(/\\$/, "");
  const kind = text.endsWith("\\") ? "folder" : (kinds[name.split(".").at(-1)!.toLowerCase()] ?? "other");
  day += 1;
  return { name, kind, size: kind === "folder" ? 0 : size || (day * 73_856_093) % 9_000_000, modified: Date.UTC(2026, 11, 26, 20) - day * 41 * 3_600_000, hidden, ...(/\.(jpg|png)$/i.test(name) ? { picture: drawings[day % drawings.length]! } : {}) };
}

/** From the camera, the oldest first. */
const photos = (count: number, first = 1): FileEntry[] =>
  Array.from({ length: count }, (_, i) => ({ name: `IMG_${String(first + i).padStart(4, "0")}.jpg`, kind: "picture", size: 3_100_000 + ((i * 73_856) % 2_000_000), modified: Date.UTC(2020, 6, 14, 9) + i * 9_400_000, hidden: false, picture: drawings[(first + i) % drawings.length]! }));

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
  [`${home}\\Pictures`]: [
    ...["Bretagne\\", "Anniversaire de Lina\\", "Un album au nom vraiment très long, été 2024\\", "Toutes les photos\\", "iPhone\\", "Papiers\\", "Dossier vide\\"].map((name) => entry(name)),
    ...photos(23, 40), entry("IMG_0099.heic"), entry("DSC_0412.nef"), entry("à lire.txt"),
  ],
  [`${home}\\Pictures\\Bretagne`]: [entry("Saint-Malo\\"), ...photos(64)],
  [`${home}\\Pictures\\Bretagne\\Saint-Malo`]: photos(12, 100),
  [`${home}\\Pictures\\Anniversaire de Lina`]: photos(3, 13),
  [`${home}\\Pictures\\Un album au nom vraiment très long, été 2024`]: [entry("Juillet\\")],
  [`${home}\\Pictures\\Un album au nom vraiment très long, été 2024\\Juillet`]: photos(7, 24),
  [`${home}\\Pictures\\Toutes les photos`]: photos(20_000),
  [`${home}\\Pictures\\iPhone`]: Array.from({ length: 6 }, (_, i) => entry(`IMG_${i}.heic`)),
  [`${home}\\Pictures\\Papiers`]: ["Assurance.pdf", "Notice.pdf"].map((name) => entry(name)),
  [`${home}\\Pictures\\Dossier vide`]: [],
  "\\\\nas\\partage\\Vacances": [entry("Lisbonne\\"), ...photos(18, 7)],
  "\\\\nas\\partage\\Vacances\\Lisbonne": photos(30, 31),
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

/** The first picture of a folder, or of one in it. */
function cover(path: string): string {
  const entries = folders[path] ?? [];
  const below = entries.flatMap(({ kind, name }) => (kind === "folder" ? (folders[`${path}\\${name}`] ?? []) : []));
  return [...entries, ...below].find(({ picture }) => picture)?.picture ?? "";
}

const start = (): Start => ({
  favourites,
  ...(query.get("photos") === "unconfigured" ? {} : { photos: [`${home}\\Pictures\\Bretagne`, "\\\\nas\\partage\\Vacances"] }),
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
    const { path, hidden } = argument as { path: string; hidden: boolean };
    if (method === "start") {
      if (query.get("files") === "failed") throw new Error("simulated");
      return start();
    }
    if (method === "favourite") {
      const { on } = argument as { on: boolean };
      favourites = [...favourites.filter((other) => other !== path), ...(on ? [path] : [])];
      return start();
    }
    if (method === "phones") return void (state.phones = (argument as { on: boolean }).on);
    if (method === "rename" || method === "delete") {
      const { name = "", forever = false } = argument as { name?: string; forever?: boolean };
      return alter(path, name, forever);
    }
    if (method === "cover") return await wait(120), cover(path);
    if (method === "taken") return await wait(60), Date.UTC(2024, 6, 14, 16, 30);
    if (method === "check") return path.startsWith("E:") && !plugged() ? "unplugged" : "ready";
    if (method === "list") return list(path, hidden);
    await wait(path.startsWith("Z:") ? 3000 : 300);
    return volumes[path] ?? { status: "ready", label: `Disque ${path[0]}`, total: 931 * giga, free: 300 * giga };
  },
};
