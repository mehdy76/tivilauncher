import { buildCastCard, isCast } from "./screens/cast";
import { playingStation } from "./radio/radio";
import { radioTextsFor } from "./radio/radio.texts";
import { browserTextsFor } from "./screens/browser.texts";
import type { Messages } from "./i18n";
import { iconOf, listedOverPage, openAs } from "./multitask";
import { modules } from "./modules";
import { capital, itemTile, streamTile, videoTile } from "./screens/build";
import type { Direction } from "./layouts";
import type { AppSnapshot, Card, Hint, HomeView, MenuAction, MenuView, OpenApp, Snapshot, Tile, TileAction, TwitchSnapshot } from "./types";

/** Turns the backend's state into what a layout draws. */
export function buildView(snapshot: Snapshot, focused: number, now: Date, t: Messages, moving = false): HomeView {
  const alerts: string[] = [];
  if (!snapshot.bridge) alerts.push(t.alerts.bridge);
  if (!snapshot.online) alerts.push(t.alerts.offline);
  if (snapshot.configError) alerts.push(t.alerts.config);
  const { layer, open, place } = snapshot.stage;
  const over = layer !== "" && !listedOverPage(snapshot.stage);
  const corner = open.some(({ mode }) => mode === "corner") ? place : "";
  const [glance, other] = modules.flatMap((module) => module.glance(snapshot, now, t) ?? []);
  const cards = snapshot.apps.map((app) => buildTile(app, snapshot, t));
  return {
    cards: moving ? cards.map((card, i) => (i === focused ? { ...card, ...movingWords(t) } : card)) : cards,
    glance,
    other,
    focused,
    moving,
    clock: now.toLocaleTimeString(t.locale, { hour: "2-digit", minute: "2-digit" }),
    date: capital(now.toLocaleDateString(t.locale, { weekday: "long", day: "numeric", month: "long" })),
    alerts,
    over,
    place: corner.startsWith("bottom") ? "raised" : over || corner ? "low" : "",
    aside: corner === "top-right" ? "right" : corner === "top-left" ? "left" : "",
  };
}

/** For a layout where Right leads to the content, rather than Down. */
export const withRight = (view: HomeView, right: boolean, t: Messages): HomeView =>
  right ? { ...view, cards: view.cards.map((card) => (card.more?.button === t.down ? { ...card, more: { ...card.more, button: t.twitch.right } } : card)) } : view;

function buildTile(app: AppSnapshot, snapshot: Snapshot, t: Messages): Card {
  const card =
    app.view === "twitch"
      ? buildTwitchCard(app, snapshot.twitch, t)
      : app.source === "jellyfin"
        ? buildJellyfinCard(app, snapshot.jellyfin, t)
        : app.source === "youtube"
          ? buildYouTubeCard(app, snapshot.youtube, t)
          : app.view === "browser"
            ? buildBrowserCard(app, snapshot, t)
            : app.view === "radio"
              ? buildRadioCard(app, snapshot, t)
              : isCast(app.view)
                ? buildCastCard(buildCard(app, t), app.view, snapshot, t)
              : (modules.find(({ id }) => id === app.view)?.card(buildCard(app, t), snapshot, t) ?? buildCard(app, t));
  const open = openAs(snapshot.stage, app.id);
  if (!open) return card;
  const shown = { ...card, open: iconOf(open, snapshot.stage.layer, t) };
  // The icon tells the state. A built-in screen has its own action.
  if (app.view || app.status === "starting" || app.status === "error") return shown;
  const action = { button: t.ok, label: open.mode === "main" && snapshot.stage.layer ? t.multitask.return : t.resume };
  return { ...shown, action, message: card.message === t.paused ? "" : card.message, badge: card.badge === t.paused ? "" : card.badge };
}

const movingWords = (t: Messages): Partial<Card> => ({
  message: t.tile.moving,
  action: { button: t.ok, label: t.tile.drop },
  more: { button: t.back, label: t.cancel },
});

/** What holding OK on an application offers. The last one cannot be hidden, nor moved. */
export function buildTileMenu(name: string, count: number, focused: number, t: Messages, open?: OpenApp, site = false, browse = false): MenuView<TileAction> {
  const actions: TileAction[] = count > 1 ? ["move", "hide"] : [];
  if (site && count > 1) actions.push("unpin");
  if (open) actions.unshift("close");
  if (open && open.mode !== "paused") actions.unshift("reduce");
  if (open && open.mode !== "corner" && !open.music) actions.unshift("corner");
  if (browse) actions.unshift("browse");
  return {
    title: name,
    items: actions.map((action) => ({ action, label: t.tile[action] })),
    focused,
    button: t.ok,
    text: count > 1 ? t.tile.hidden : "",
    message: "",
  };
}

/** In the menu's order: the first one has the focus when it opens. */
export const menuActions = ["power", "settings", "phone", "desktop"] as const satisfies MenuAction[];
/** Under "power". */
export const powerActions = ["sleep", "timer", "screenoff", "black", "closeapps", "restart", "shutdown"] as const satisfies MenuAction[];
export const powerColumns = 4;
export const menuColumns = 4;
export const timerColumns = 3;
/** What the sleep timer offers, in minutes; 0 stops it. */
export const timerMinutes = [15, 30, 45, 60, 90, 0];

/** left is what remains of the timer that runs, 0 without one. */
export function buildTimerMenu(left: number, focused: number, t: Messages): MenuView {
  return {
    title: t.power.timerTitle,
    items: timerMinutes.map((minutes) => ({ action: "after", label: minutes ? t.power.after(minutes) : t.power.noTimer, minutes })),
    focused,
    button: t.ok,
    text: left ? t.power.timerLeft(left) : t.power.timerText,
    message: "",
  };
}

/** The notice of the last minute, over any screen or application. */
export const buildSleepNotice = (t: Messages): VoiceView => ({
  title: t.sleep.warning,
  text: "",
  busy: false,
  level: 0,
  quiet: true,
  actions: [{ button: t.ok, label: t.sleep.stay }, { button: t.back, label: t.sleep.close }],
});

/** The code that a phone or a computer must type to show its screen, over anything. */
export function buildCastNotice({ airplay, miracast }: Snapshot["cast"], t: Messages): VoiceView | undefined {
  const code = airplay.code || miracast.code;
  if (!code) return undefined;
  return {
    title: t.cast.code(code.length > 4 ? code.replace(/(....)(?=.)/g, "$1 ") : code),
    text: t.cast.codeText,
    busy: false,
    level: 0,
    quiet: true,
    actions: [{ button: t.back, label: t.sleep.close }],
  };
}

/** These cut whatever the PC is doing: one press is not enough. */
export const needsConfirmation = (action: MenuAction): action is "restart" | "shutdown" =>
  action === "restart" || action === "shutdown";

/** The question asked before an action. Its first answer, the default, is safe. */
export function buildConfirmation(action: "restart" | "shutdown", focused: number, t: Messages): MenuView {
  return {
    title: t.power.confirm[action],
    items: [
      { action: "cancel", label: t.cancel },
      { action, label: t.power[action] },
    ],
    focused,
    button: t.ok,
    text: t.power.consequence,
    message: "",
  };
}

/** Moves the focus in rows of so many buttons. It stops at the sides. */
export function moveInRows(focused: number, count: number, columns: number, direction: Direction): number {
  const step = { left: -1, right: 1, up: -columns, down: columns }[direction];
  const next = focused + step;
  const sideways = direction === "left" || direction === "right";
  if (next < 0 || next >= count) return focused;
  return sideways && Math.floor(next / columns) !== Math.floor(focused / columns) ? focused : next;
}

/** With update, a new version waits. */
export function buildMenu(failed: boolean, focused: number, t: Messages, update = false): MenuView {
  return {
    title: t.power.title,
    items: [...menuActions, ...(update ? (["update"] as const) : [])].map((action) => ({ action, label: t.power[action] })),
    focused,
    button: t.ok,
    text: "",
    message: failed ? t.power.failed : "",
  };
}

/** What turns the PC or the screen off. left is what remains of the sleep timer, 0 without one. */
export function buildPowerMenu(failed: boolean, focused: number, t: Messages, left = 0): MenuView {
  return {
    ...buildMenu(failed, focused, t),
    title: t.power.power,
    items: powerActions.map((action) => ({ action, label: t.power[action], detail: action === "timer" && left ? t.power.after(left) : "" })),
    text: t.power.about[powerActions[focused] ?? "sleep"],
  };
}

/** What covers the bottom of the screen while the user speaks. */
export interface VoiceView {
  title: string;
  text: string;
  busy: boolean;
  /** 0 to 1. */
  level: number;
  actions: Hint[];
  /** Another one is something else to read. */
  key?: string;
  /** Nobody spoke: no microphone. */
  quiet?: boolean;
  /** What the user said, above the title. */
  asked?: string;
  /** Said by the assistant, instead of the title. */
  answer?: string;
  /** What to choose from. */
  tiles?: Tile[];
  picked?: number;
  /** Milliseconds before what comes next. */
  bar?: number;
  /** Milliseconds before it leaves by itself. */
  leaves?: number;
}

export function buildVoice({ voice }: Snapshot, dictating: boolean, t: Messages): VoiceView | undefined {
  const text = t.voice;
  const back = (label: string): Hint => ({ button: t.back, label });
  if (voice.status === "opening" || voice.status === "transcribing") {
    return { title: text.transcribing, text: "", busy: true, level: 0, actions: [back(t.cancel)] };
  }
  if (voice.status === "listening") {
    const source = voice.source ? `${text[voice.source]}. ` : "";
    return {
      title: text.listening,
      text: source + (dictating ? text.dictating : text.examples),
      busy: false,
      level: voice.level,
      actions: [{ button: t.ok, label: text.done }, back(t.cancel)],
    };
  }
  if (!voice.code) return undefined;
  const failure = text.codes[voice.code] ?? text.codes.failed;
  return { title: failure, text: "", busy: true, level: 0, actions: [back(text.close)] };
}

/** The home screen already tells who is live. */
function buildTwitchCard(app: AppSnapshot, twitch: TwitchSnapshot, t: Messages): Card {
  const card = buildCard(app, t);
  const streams = twitch.items ?? [];
  if (streams.length > 0) {
    return {
      ...card,
      badge: t.twitch.badge(streams.length),
      preview: { title: t.twitch.count(streams.length), tiles: streams.map((stream) => streamTile(stream, t)) },
    };
  }
  switch (twitch.status) {
    case "unconfigured":
      return { ...card, message: t.twitch.setup, badge: t.twitch.setup };
    case "ready":
      return { ...card, message: t.twitch.nobody };
    case "offline":
      return { ...card, message: t.twitch.offlineTitle };
    case "signed-out":
    case "code":
      return { ...card, action: { button: t.ok, label: t.twitch.signIn } };
    default:
      return card;
  }
}

/** What to resume, or else what is new. */
function buildJellyfinCard(app: AppSnapshot, { status, items }: Snapshot["jellyfin"], t: Messages): Card {
  const [title, row] = items.resume?.length ? [t.jellyfin.resume, items.resume] : [t.jellyfin.latest, items.latest ?? []];
  return buildShelfCard(app, status, t.jellyfin, title, row.map((item) => itemTile(item, t)), t);
}

function buildYouTubeCard(app: AppSnapshot, { status, items }: Snapshot["youtube"], t: Messages): Card {
  const tiles = [...(items.recent ?? []), ...(items.earlier ?? [])].slice(0, 4).map((video) => videoTile(video, t));
  return buildShelfCard(app, status, t.youtube, t.youtube.latest, tiles, t);
}

/** Shows some content, unless the application has something to say. */
function buildShelfCard(
  app: AppSnapshot,
  status: Snapshot["jellyfin"]["status"],
  text: Record<"all" | "connect" | "offline", string>,
  title: string,
  tiles: Tile[],
  t: Messages,
): Card {
  const card = buildCard(app, t);
  if (app.status === "starting" || app.status === "error" || status === "unconfigured") return card;
  const down = (label: string) => ({ button: t.down, label });
  if (tiles.length > 0) return { ...card, more: down(text.all), preview: { title, tiles } };
  if (status === "offline") return { ...card, message: card.message || text.offline };
  if (status === "ready" || status === "loading") return card;
  return { ...card, more: down(text.connect) };
}

/** OK goes back to the page that is open, and Down to the sites. */
function buildBrowserCard(app: AppSnapshot, { stage, ui }: Snapshot, t: Messages): Card {
  const card = buildCard(app, t);
  if (app.status === "starting" || app.status === "error" || !openAs(stage, app.id)) return card;
  const { down, resume } = browserTextsFor(ui.language);
  return { ...card, message: "", badge: "", action: { button: t.ok, label: resume }, more: { button: t.down, label: down } };
}

function buildRadioCard(app: AppSnapshot, snapshot: Snapshot, t: Messages): Card {
  const card = buildCard(app, t);
  const name = playingStation(snapshot)?.name;
  return name ? { ...card, message: radioTextsFor(snapshot.ui.language).listening(name) } : card;
}

function buildCard({ id, name, icon, image, hue, status, reason }: AppSnapshot, t: Messages): Card {
  const card = { id, name, icon, image, hue, status };
  const ok = (label: string) => ({ button: t.ok, label });
  switch (status) {
    case "starting":
      return { ...card, message: t.starting(name), badge: "", action: { button: t.back, label: t.cancel } };
    case "running":
      return { ...card, message: t.paused, badge: t.paused, action: ok(t.resume) };
    case "error":
      return {
        ...card,
        message: t.errors[reason || "launch-failed"](name),
        badge: t.unavailable,
        action: ok(t.retry),
      };
    default:
      return { ...card, message: "", badge: "", action: ok(t.open) };
  }
}
