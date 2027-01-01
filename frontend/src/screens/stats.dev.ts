import type { Disk, Network, Program, Sample, ScreenTime } from "./stats";

// Development only: a PC like the NUC 8 that TiviLauncher is made for.
// ?screen=stats&stats=novalues shows what an unreadable value looks like.
// It also has no screen time yet.
// &stats=plug adds a USB disk and a card that come and go every few seconds.
const gb = 1024 ** 3;
const mb = 1024 ** 2;
let at = 0;
const ended = new Set<string>();

const wave = (base: number, swing: number, speed: number, shift = 0) =>
  Math.max(0, base + swing * Math.sin(at / speed + shift) + swing * 0.5 * Math.sin(at / (speed / 3.1) + shift * 2));

const program = (name: string, file: string, memory: number, cpu: number, gpu: number | null, count: number, refused: Program["refused"] = ""): Program => ({
  id: file.toLowerCase(), name, path: refused === "system" ? "" : `C:\\Program Files\\${name}\\${file}`, cpu, memory: memory * mb, gpu,
  threads: count * 21, handles: count * 340, age: 5400 + count * 130,
  processes: Array.from({ length: count }, (_, i) => ({ id: 4000 + i, created: "1" })), refused,
});

const programs = (): Program[] =>
  [
    program("VacuumTube", "VacuumTube.exe", 612, wave(9, 5, 4), wave(21, 8, 5), 6),
    program("TiviLauncher", "tivilauncher.exe", 318, wave(0.8, 0.6, 3), 1.4, 9, "own"),
    program("Jellyfin Media Player", "JellyfinMediaPlayer.exe", 284, wave(0.3, 0.2, 7), null, 2),
    program("Ollama", "ollama.exe", 1430, wave(0.1, 0.1, 9), null, 2),
    program("Docker Desktop", "Docker Desktop.exe", 702, wave(1.2, 1, 6, 1), null, 5),
    program("Windows Explorer", "explorer.exe", 141, wave(0.2, 0.2, 5, 2), null, 1, "system"),
    program("Antimalware Service Executable", "MsMpEng.exe", 226, wave(2, 2, 8, 3), null, 1, "system"),
    program("Desktop Window Manager", "dwm.exe", 96, wave(1.6, 0.8, 4, 1), wave(6, 3, 6), 1, "system"),
    program("NVIDIA Container", "nvcontainer.exe", 58, 0, null, 2, "elevated"),
    program("OneDrive", "OneDrive.exe", 132, wave(0.1, 0.1, 11), null, 1),
    program("Spotify", "Spotify.exe", 377, wave(0.6, 0.5, 5, 4), null, 4),
    program("svchost", "svchost.exe", 512, wave(0.9, 0.6, 7, 5), null, 71, "system"),
  ].filter(({ id }) => !ended.has(id));

const disk = (id: string, model: string, drives: string[], size: number, free: number | null, busy: number): Disk => ({
  id, model, drives, size: size * gb, free: free === null ? null : free * gb, total: free === null ? null : size * gb,
  read: wave(2.2e6, 2e6, 3, busy) * busy, write: wave(9e5, 8e5, 4, busy + 2) * busy, active: wave(6, 4, 5, busy) * busy,
});

const card = (id: string, name: string, model: string, type: string, link: number | null, ip: string, busy: number): Network => ({
  id, name, model, type, connected: link !== null, ip, link,
  down: wave(2.4e6, 1.6e6, 8, id.length) * busy, up: wave(1.4e5, 9e4, 5, 3) * busy,
});

const disks = (plugged: boolean): Disk[] => [
  disk("0", "Samsung SSD 970 EVO Plus 250GB", ["C:"], 237, 141, 1),
  disk("1", "Seagate Expansion HDD 2TB", ["D:", "E:"], 1863, 612, 0.4),
  disk("2", "Crucial MX500 SSD 1TB", [], 931, null, 0),
  ...(plugged ? [disk("3", "SanDisk Ultra USB 3.0", ["F:"], 57, 12, 0.7)] : []),
];

const networks = (plugged: boolean): Network[] => [
  card("wifi", "Wi-Fi", "Intel(R) Wireless-AC 9560 160MHz", "wifi", 866e6, "192.168.1.20", 1),
  ...(plugged ? [card("usb", "Ethernet 2", "Realtek USB GbE Family Controller", "ethernet", 1e9, "192.168.1.31", 0.3)] : []),
  card("lan", "Ethernet", "Intel(R) Ethernet Connection I219-V", "ethernet", null, "", 0),
];

const minutes: [id: string, name: string, ...days: number[]][] = [
  ["youtube", "YouTube", 95, 40, 0, 130, 62, 88, 71],
  ["twitch", "Twitch", 30, 145, 0, 0, 210, 35, 48],
  ["jellyfin", "Jellyfin", 0, 118, 0, 0, 0, 131, 0],
  ["tivilauncher", "TiviLauncher", 12, 9, 0, 14, 11, 8, 6],
  ["steam", "Steam", 0, 0, 0, 75, 0, 0, 0],
  ["news", "Actualités", 4, 0, 0, 6, 0, 7, 3],
  ["browser", "Internet", 0, 3, 0, 0, 0, 0, 0.4],
  ["radio", "Radio", 0, 0, 0, 0, 2, 0, 0],
];

function screenTime(empty: boolean): ScreenTime {
  const days = Array.from({ length: 7 }, (_, i) => {
    const day = new Date();
    day.setDate(day.getDate() - 6 + i);
    return [day.getFullYear(), day.getMonth() + 1, day.getDate()].map((n) => String(n).padStart(2, "0")).join("-");
  });
  const apps = empty ? [] : minutes.map(([id, name, ...of]) => ({ id, name, days: of.map((n) => n * 60), month: of.reduce((a, b) => a + b, 0) * 60 * 3.6 }));
  const total = { id: "", name: "", days: days.map((_, i) => apps.reduce((sum, app) => sum + app.days[i]!, 0)), month: apps.reduce((sum, app) => sum + app.month, 0) };
  return { days, total, apps, measured: empty ? 1 : 7 };
}

export function simulatedStats(novalues: boolean, plug = false): Sample {
  at++;
  const cpu = Math.min(100, wave(24, 11, 9));
  const plugged = plug && Math.floor(at / 8) % 2 === 1;
  return {
    host: "SALON-NUC",
    uptime: 3 * 86400 + 4 * 3600 + at,
    cpu: {
      name: "Intel(R) Core(TM) i5-8259U CPU @ 2.30GHz",
      total: cpu,
      cores: Array.from({ length: 8 }, (_, i) => Math.min(100, wave(cpu, 17, 4 + i, i))),
      mhz: novalues ? null : wave(3100, 420, 6),
      physical: 4,
      logical: 8,
    },
    memory: { total: 15.8 * gb, used: wave(7.4, 0.35, 21) * gb, committed: 11.2 * gb, commitLimit: 18.2 * gb, cached: 4.1 * gb },
    gpu: novalues ? null : { name: "Intel(R) Iris(R) Plus Graphics 655", load: Math.min(100, wave(27, 9, 7, 2)), dedicated: 96 * mb, dedicatedTotal: 128 * mb, shared: 1.3 * gb, sharedTotal: 7.9 * gb },
    networks: novalues ? [] : networks(plugged),
    disks: disks(plugged),
    own: { cpu: wave(1.1, 0.7, 3), memory: 318 * mb, processes: 9 },
    programs: programs(),
    screen: screenTime(novalues),
  };
}

export const simulatedEnd = (processes: number): void => {
  const found = programs().find((p) => p.processes.length === processes && !p.refused);
  if (found) ended.add(found.id);
};
