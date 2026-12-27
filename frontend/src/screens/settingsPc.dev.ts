// The programs, folders and keys of no PC, for "npm run dev".
// ?screen=settings&settings=home,apps,twitch opens these lines one after the other, by their id: see robot
// &pending for something that waits for a restart, &missing for a program that is not there
// &bare for a PC without any key, program or folder, &boots for a session that starts on the launcher
// &refuse=no-rescue (or any code): what the start of the session, or the uninstallation, answers
// &noollama when Ollama does not answer; downloads take 10 seconds, and fail with &offline
import type { AppEntry } from "../desktop/backend";
import type { AppSnapshot } from "../types";
import type { BootsRefusal, PcApi, PcState, Program, Refusal, SecretRefusal, UninstallResult } from "./settingsPc";

const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));
const programs: Record<string, [string, string]> = {
  youtube: ["%LOCALAPPDATA%\\Programs\\VacuumTube\\VacuumTube.exe", "--fullscreen"],
  jellyfin: ["%ProgramFiles%\\Jellyfin\\Jellyfin Media Player\\JellyfinMediaPlayer.exe", "--tv --fullscreen"],
  steam: ["%ProgramFiles(x86)%\\Steam\\steam.exe", "-bigpicture steam://open/bigpicture"],
  other: ["D:\\Programmes\\Médiathèque\\mediatheque.exe", ""],
};

/** changed is told the applications, for the rest of the page to follow. */
export function simulatedPc(query: URLSearchParams, all: AppSnapshot[], model: (name: string) => void, changed: (apps: AppEntry[]) => void): PcApi {
  const bare = query.has("bare");
  let state: PcState = {
    name: "TV-SALON", installed: true, boots: query.has("boots"), pending: query.has("pending"),
    keys: { claude: false, groq: !bare }, youtube: !bare, builtInYouTube: false, clientId: "", builtInTwitch: true,
    apps: all.map(({ id, name, view, url, source, icon, hue }) => ({ id, name, view, url, source, icon, hue, exe: view || url ? "" : (programs[id]?.[0] ?? "C:\\app.exe"), args: programs[id]?.[1] ?? "", hidden: false })),
    startup: bare ? [] : [{ exe: "C:\\Program Files\\Tailscale\\tailscale-ipn.exe", args: "" }, { exe: "%LOCALAPPDATA%\\Programs\\Ollama\\ollama app.exe", args: "--hidden" }],
    photos: bare ? [] : ["D:\\Photos", "\\\\nas\\photos\\Vacances"],
  };
  const downloaded = ["ministral-3:3b", "llama3.2:latest"];
  let percent = 0;
  const set = async (next: Partial<PcState>, apps = false): Promise<""> => {
    await wait(120);
    state = { ...state, ...next };
    if (apps) changed(state.apps);
    return "";
  };
  const secret = async (id: string, next: Partial<PcState>): Promise<SecretRefusal> => (id.length < 8 ? "invalid" : set(next));
  const same = (a: Program) => (b: Program) => a.exe === b.exe && a.args === b.args;
  return {
    read: async () => (await wait(60), structuredClone(state)),
    changeApp: (id, field, value) => set({ apps: state.apps.map((app) => (app.id === id ? { ...app, [field]: field === "hue" ? Number(value) : value } : app)) }, true),
    addApp: (app) => set({ apps: [...state.apps, app] }, true),
    removeApp: (id) => set({ apps: state.apps.filter((app) => app.id !== id) }, true),
    sortApps: (ids) => set({ apps: ids.flatMap((id) => state.apps.find((app) => app.id === id) ?? []) }, true),
    changeStartup: (from, to) => set({ startup: from.exe ? state.startup.flatMap((old) => (!same(from)(old) ? [old] : to.exe ? [to] : [])) : [...state.startup, to] }),
    changePhotoFolder: (from, to) => set({ pending: true, photos: from ? state.photos.flatMap((old) => (old !== from ? [old] : to ? [to] : [])) : [...state.photos, to] }),
    saveKey: (engine, key) => secret(key, { keys: { ...state.keys, [engine]: true } }),
    forgetKey: async (engine) => !(await set({ keys: { ...state.keys, [engine]: false } })),
    saveYouTube: (_, code) => secret(code, { youtube: true, pending: true }),
    forgetYouTube: async () => !(await set({ youtube: false, pending: true })),
    setTwitchClient: async (id): Promise<Refusal> => (/^[a-z0-9]*$/i.test(id) ? set({ clientId: id, pending: true }) : "invalid"),
    models: async () => {
      await wait(600);
      const gone = query.has("noollama");
      return {
        ollama: [{ id: "ministral-3:3b", gb: 3 }, { id: "qwen3.5:4b", gb: 3.4 }, { id: "gemma4:e4b", gb: 9.6 }], claude: [], groq: [],
        downloaded: gone ? null : [...downloaded], code: gone ? "offline" : "",
      };
    },
    download: (name) => {
      let stopped = false;
      const run = async () => {
        for (percent = 0; percent < 100; percent += 5) {
          await wait(500);
          if (stopped || (query.has("offline") && percent > 10)) return false;
        }
        downloaded.push(name);
        model(name);
        return true;
      };
      return { done: run(), stop: () => void (stopped = true) };
    },
    progress: async () => percent,
    setBoots: async (on) => {
      await wait(1200);
      const refused = (query.get("refuse") ?? "") as BootsRefusal;
      if (!refused) state = { ...state, boots: on };
      return refused;
    },
    uninstall: async () => (await wait(1200), (query.get("refuse") ?? "refused") as UninstallResult),
    // Nothing starts again here: the page does.
    reset: async () => (await wait(400), location.reload(), ""),
    restart: async () => location.reload(),
  };
}

/** Presses the arrows and OK until each line is open. */
export async function robot(ids: string[]): Promise<void> {
  const press = (key: string) => ["keydown", "keyup"].forEach((type) => dispatchEvent(new KeyboardEvent(type, { key })));
  const line = (id: string) => document.querySelector(`main.open.floating [data-id="${CSS.escape(id)}"]`);
  for (const id of ids) {
    for (let tries = 0; tries < 20 && !line(id); tries++) await wait(100);
    for (let tries = 0; tries < 60 && line(id) && line(id)!.getAttribute("aria-current") !== "true"; tries++) {
      const [at, to] = [document.querySelector('main.open.floating .level [aria-current="true"]'), line(id)!].map((item) => Number(item?.getAttribute("data-i")));
      const wide = Boolean(line(id)!.closest(".pictures"));
      press(to! > at! ? (wide ? "ArrowRight" : "ArrowDown") : wide ? "ArrowLeft" : "ArrowUp");
      await wait(20);
    }
    if (line(id)) press("Enter");
    await wait(300);
  }
}
