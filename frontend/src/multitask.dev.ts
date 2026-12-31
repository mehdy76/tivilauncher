import { isModule } from "./modules";
import type { Backend } from "./backend";
import { played } from "./music/music.dev";
import { corners } from "./multitask";
import type { Corner, OpenApp, Snapshot, Stage } from "./types";

// Development only: applications behind the page, as pictures.
// ?layer=home (or switcher, card, app) plays YouTube, or &main=jellyfin, or &main=none
// &paused=jellyfin,twitch and &corner=twitch (&place=top-left) are other open applications
// ?layer=switcher&main=none is the list over the home screen, empty without &corner or &paused
// &streams=Domingo,Kamet0,Zerator are what the player of Twitch shows, &cards=one groups them
// &pending=open (or close, play), &undo, &voice and &say as elsewhere, &answer=long
// F7 stands for the Home button, F9 for a long press on it, F8 for OK held on a phone.
const known: OpenApp[] = [
  { id: "youtube", app: "youtube", name: "YouTube", icon: "youtube", image: "", hue: 25, mode: "paused", heard: false },
  { id: "jellyfin", app: "jellyfin", name: "Jellyfin", icon: "jellyfin", image: "", hue: 295, mode: "paused", heard: false },
  { id: "twitch-player", app: "twitch", name: "Twitch", icon: "twitch", image: "", hue: 325, mode: "paused", heard: false },
  { id: "video-player", app: "video-player", name: "Le Comte de Monte-Cristo", icon: "video", image: "", hue: 230, mode: "paused", heard: false, progress: 0.4 },
  { id: "other", app: "other", name: "Médiathèque", icon: "", image: "", hue: 160, mode: "paused", heard: false },
];

/** Bright, the hardest case for what is written above. */
const scenes: Record<string, string> = {
  youtube: `<path fill="#bfe6ff" d="M0 0h1920v1080H0z"/><circle cx="1420" cy="300" r="120" fill="#fffbe6"/><path fill="#fff" d="M150 270q30-80 120-60 60-80 160-10 110-10 110 80zM960 200q40-70 130-40 90-50 150 50z"/><path fill="#fff" d="M0 760 330 420l260 260 300-360 420 430 300-240 310 250v320H0z"/><path fill="#d5e4ea" d="M0 860q500-120 960-20t960-40v280H0z"/><path fill="#c43f22" d="M700 600h520v30H700zM780 630h40v260h-40zM1100 630h40v260h-40z"/>`,
  jellyfin: `<path fill="#101c3d" d="M0 0h1920v1080H0z"/><circle cx="1330" cy="330" r="120" fill="#f6ecd2"/><path fill="#333c69" d="M0 620 280 360l430 200 330 80 220-150 660 200v400H0z"/><path fill="#0b1430" d="M0 720h1920v360H0z"/><path fill="#8c6a4a" d="M520 800h480q-50 90-130 90H650q-80 0-130-90z"/>`,
  "twitch-player": `<path fill="#4b1b69" d="M0 0h1920v1080H0z"/><circle cx="1480" cy="300" r="190" fill="#e86a8f"/><path fill="#f3f0ff" d="m620 500 250 70-250 70 50-70z"/><path fill="#2b9a93" d="M60 700h480v320H60z"/>`,
  "video-player": `<path fill="#e9d9b8" d="M0 0h1920v1080H0z"/><circle cx="600" cy="420" r="170" fill="#d8552f"/><path fill="#5a4a3a" d="M0 700h1920v380H0z"/>`,
  other: `<path fill="#1d6f72" d="M0 0h1920v1080H0z"/><circle cx="960" cy="540" r="300" fill="#ffb347"/>`,
};

const same = (a: { app: string; id: string }, name: string) => a.id === name || a.app === name;

export function simulatedStage(query: URLSearchParams): Stage {
  const layer = (query.get("layer") ?? "") as Stage["layer"];
  const main = query.get("main") ?? (layer ? "youtube" : "none");
  const corner = query.get("corner") ?? "";
  const paused = (query.get("paused") ?? "").split(",");
  const pick = (names: string[], mode: OpenApp["mode"]) =>
    names.flatMap((name) => known.filter((app) => same(app, name)).map((app) => ({ ...app, mode, ...(app.app === "twitch" && { streams }) })));
  const action = query.get("pending") as "open" | "close" | "play" | null;
  const streams = (query.get("streams") ?? "Domingo").split(",").map((name) => ({ login: name.toLowerCase(), name }));
  // &music=1 as in dev.ts
  const music = query.get("music");
  const airplay: OpenApp = { id: "airplay", app: "airplay", name: "AirPlay", icon: "airplay", image: "", hue: 250, mode: music === "paused" ? "paused" : "behind", heard: false, music: played(music) ?? { title: "", cover: "" } };
  const stage: Stage = {
    layer,
    open: [...pick([main], "main"), ...pick([corner], "corner"), ...(music === null ? [] : [airplay]), ...pick(paused, "paused")],
    place: (query.get("place") ?? "bottom-right") as Corner,
    pending: action && { action, name: "Jellyfin", ms: 3000, id: 1 },
    undo: query.has("undo") ? { name: "Twitch", id: 1 } : null,
  };
  hear(stage);
  return stage;
}

/** One at a time has the sound. */
function hear(stage: Stage): void {
  const heard = (stage.layer !== "" && stage.open.find(({ mode }) => mode === "main")) || stage.open.find(({ mode }) => mode === "corner");
  for (const app of stage.open) app.heard = app === heard || app.mode === "behind";
}

type Methods = Pick<
  Backend,
  | "goHome" | "returnToApp" | "switchTo" | "fillScreen" | "putInCorner" | "reduce" | "moveCorner" | "closeApp" | "stream" | "preview"
  | "makeRoom" | "soon" | "cancelPending" | "undo" | "layerReady" | "onHold"
>;

export function simulateStage(state: Snapshot, publish: () => void, open: (id: string) => void): Methods {
  const { stage } = state;
  const behind = document.createElement("div");
  behind.style.cssText = "position:fixed;inset:0;z-index:-1";
  const above = document.createElement("div");
  above.style.cssText = "position:fixed;inset:0;z-index:1000;pointer-events:none";
  document.body.append(behind, above);
  let pictures: Parameters<Backend["preview"]>[0] = [];
  let room = "";
  let count = 10;
  let before: string | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let hold = (): void => {};

  const picture = (id: string, style: string) =>
    `<svg viewBox="0 0 1920 1080" preserveAspectRatio="xMidYMid slice" style="position:absolute;filter:hue-rotate(${(id.split(":")[1]?.length ?? 0) * 70}deg);${style}">${scenes[id.split(":")[0]!]}</svg>`;

  function draw(): void {
    const main = stage.open.find(({ mode }) => mode === "main");
    behind.innerHTML = main ? picture(main.id, "inset:0;width:100%;height:100%") : "";
    const corner = stage.open.find(({ mode }) => mode === "corner");
    let [row, column] = stage.place.split("-");
    if (room === "right") column = "left";
    if (room === "bottom") row = "top";
    above.innerHTML =
      (corner ? picture(corner.id, `${row}:5%;${column}:5%;width:33.333%;height:33.333%`) : "") +
      pictures.map(({ id, x, y, width, height }) => picture(id, `left:${x * 100}%;top:${y * 100}%;width:${width * 100}%;height:${height * 100}%`)).join("");
  }

  function show(layer: Stage["layer"] = stage.layer): void {
    stage.layer = layer;
    const rank = { main: 0, corner: 1, behind: 2, paused: 3 };
    stage.open.sort((a, b) => rank[a.mode] - rank[b.mode]);
    hear(stage);
    for (const app of state.apps) {
      if (app.view || app.status === "starting") continue;
      app.status = stage.open.some((one) => one.app === app.id) ? "running" : "idle";
    }
    draw();
    publish();
  }

  const settle = () => show(stage.open.some(({ mode }) => mode === "main") ? "app" : "");
  const find = (id: string) => stage.open.find((app) => app.id === id);

  function fill(id: string, other: OpenApp["mode"]): void {
    const app = find(id) ?? { ...known.find((one) => same(one, id))! };
    if (!stage.open.includes(app)) stage.open.unshift(app);
    for (const one of stage.open) if (one.mode === "main") one.mode = app.mode === "corner" ? other : "paused";
    app.mode = "main";
    show("app");
  }

  function count3(action: "open" | "close", name: string, act: () => void): void {
    clearTimeout(timer);
    stage.pending = { action, name, ms: 3000, id: ++count };
    publish();
    timer = setTimeout(() => {
      stage.pending = null;
      act();
    }, 3000);
  }

  const methods: Methods = {
    goHome: async () => show(["app", "switcher", "card", "menu"].includes(stage.layer) && stage.open.some(({ mode }) => mode === "main") ? "home" : ""),
    returnToApp: async () => settle(),
    switchTo: async (id) => (find(id)?.music ? (show(""), open(id)) : fill(id, "corner")),
    fillScreen: async (id) => fill(id, "paused"),
    putInCorner: async (id) => {
      before = JSON.stringify(stage.open);
      for (const one of stage.open) if (one.mode === "corner") one.mode = "paused";
      const app = find(id)!;
      app.mode = "corner";
      stage.undo = { name: app.name, id: ++count };
      const { id: mine } = stage.undo;
      setTimeout(() => {
        if (stage.undo?.id !== mine) return;
        stage.undo = null;
        publish();
      }, 6000);
      if (stage.layer === "switcher") settle();
      else show();
    },
    reduce: async (id) => {
      find(id)!.mode = "paused";
      settle();
    },
    moveCorner: async (place) => {
      if (corners.includes(place)) stage.place = place;
      show();
    },
    closeApp: async (id) => {
      stage.open.splice(stage.open.findIndex((app) => app.id === id), 1);
      show(stage.open.length > 0 ? stage.layer : "");
    },
    stream: async (login, action) => {
      console.info("stream", login, action);
      const app = find("twitch-player")!;
      const streams = app.streams ?? [];
      const rest = streams.filter((one) => one.login !== login);
      if (action === "close" && rest.length === 0) return methods.closeApp(app.id);
      if (action !== "together") app.streams = action === "close" ? rest : [...streams.filter((one) => one.login === login), ...rest];
      if (action === "close") show();
      else if (action === "corner") await methods.putInCorner(app.id);
      else fill(app.id, "corner");
    },
    preview: async (list) => {
      pictures = list;
      console.info("preview", list.length);
      draw();
    },
    makeRoom: async (side) => {
      room = side;
      console.info("room", side);
      draw();
    },
    soon: async (action, id) => {
      const name = known.find((one) => same(one, id))?.name ?? id;
      count3(action, name, () => (action === "close" ? void methods.closeApp(id) : isModule(id) ? open(id) : fill(id, "corner")));
    },
    cancelPending: async () => {
      clearTimeout(timer);
      stage.pending = null;
      publish();
    },
    undo: async () => {
      if (before) stage.open = JSON.parse(before) as OpenApp[];
      stage.undo = null;
      show();
    },
    layerReady: async (layer) => console.info("ready", layer),
    onHold: (listener) => (hold = listener),
  };
  addEventListener("keydown", ({ key }) => {
    if (key === "F7") void methods.goHome();
    if (key === "F8") hold();
    if (key === "F9") show("switcher");
  });
  draw();
  return methods;
}
