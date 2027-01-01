import type { Messages } from "../../i18n";
import { buildEntry, confirmation, join } from "../../screens/build";
import type { Entry } from "../../screens/entry.svelte";
import type { Card, FactForAssistant, Glance, KeyboardView, ListView, Panel, Row, Snapshot } from "../../types";
import { teslaTextsFor } from "./texts";
import type { Car, CarRow, CarView, Order, Problem, Seat, TeslaSnapshot } from "./types";

/** When its tile is hidden. */
export const hue = 20;
export const hueOf = ({ apps }: Snapshot): number => apps.find(({ view }) => view === "tesla")?.hue ?? hue;

export const carRows: CarRow[] = ["climate", "target", "driver", "passenger", "rear", "refresh"];
export const isSeat = (row: CarRow): row is Seat => row === "driver" || row === "passenger" || row === "rear";

const kmPerMile = 1.609344;
/** Below it, the battery is told in another colour. */
const low = 20;

const rangeText = ({ range, miles }: Car, t: Messages): string => {
  const text = teslaTextsFor(t);
  return miles ? text.miles(Math.round(range)) : text.km(Math.round(range * kmPerMile));
};
const degrees = (value: number | null, t: Messages): string =>
  value === null ? "" : teslaTextsFor(t).degrees(new Intl.NumberFormat(t.locale, { maximumFractionDigits: 1 }).format(value));
const minutesText = (minutes: number, t: Messages): string => teslaTextsFor(t).duration(Math.floor(minutes / 60), minutes % 60);

const isCharging = ({ charging }: Car): boolean => charging === "Charging" || charging === "Starting";

function chargeText(car: Car, t: Messages): string {
  const text = teslaTextsFor(t);
  if (isCharging(car)) return text.charging(text.percent(car.limit), car.minutes > 0 ? minutesText(car.minutes, t) : "");
  if (car.charging === "Complete") return text.charged;
  return car.charging === "Stopped" || car.charging === "NoPower" ? text.plugged : car.charging === "Disconnected" ? text.unplugged : "";
}

function toldText({ at }: Car, now: Date, t: Messages): string {
  const text = teslaTextsFor(t);
  const minutes = Math.floor((now.getTime() - Date.parse(at)) / 60_000);
  if (!(minutes >= 2)) return text.now;
  if (minutes < 60) return text.ago(minutesText(minutes, t));
  if (minutes < 24 * 60) return text.ago(minutesText(Math.floor(minutes / 60) * 60, t));
  return text.onDate(new Intl.DateTimeFormat(t.locale, { day: "numeric", month: "long" }).format(Date.parse(at)));
}

/** The car as it will be. */
export const wished = (car: Car, draft: Order): Car => ({ ...car, ...draft });

/** What to do before there is anything to show. */
export type Lack = "setup" | "signin" | "reading" | "nothing" | "";
export function lackOf({ tesla }: Snapshot): Lack {
  if (!tesla.signedIn) return "setup";
  if (tesla.problem === "signin") return "signin";
  return tesla.car ? "" : tesla.busy ? "reading" : "nothing";
}

export interface CarState {
  focused: number;
  draft: Order;
  outcome: Problem | "";
}

export function buildCar(snapshot: Snapshot, { focused, draft, outcome }: CarState, now: Date, t: Messages): CarView {
  const text = teslaTextsFor(t);
  const { tesla } = snapshot;
  const lack = lackOf(snapshot);
  const problem = outcome || (tesla.problem === "signin" ? "" : tesla.problem);
  const view: CarView = {
    title: tesla.cars[tesla.chosen] || "Tesla", hue: hueOf(snapshot), note: snapshot.settings.unsaved ? t.settings.unsaved : "",
    battery: undefined, facts: [], told: "", rows: [], focused, help: "", alert: false,
  };
  if (lack || !tesla.car) return { ...view, panel: panelOf(lack || "nothing", tesla, problem, t) };
  const car = wished(tesla.car, draft);
  const row = carRows[focused] ?? "climate";
  const values: Record<CarRow, Omit<CarView["rows"][number], "id" | "label">> = {
    climate: { value: "", on: car.climate },
    target: { value: degrees(car.target, t), turns: true },
    driver: seat(car.driver), passenger: seat(car.passenger), rear: seat(car.rear),
    refresh: { value: "" },
  };
  function seat(level: number) {
    return { value: text.levels[level] ?? "", level, turns: true };
  }
  const name = (id: CarRow) => text.rows[id === "refresh" && tesla.asleep ? "wake" : id];
  const usual = row === "refresh" ? text.help[tesla.asleep ? "wake" : "refresh"] : tesla.asleep ? text.sleeps : text.help[row];
  return {
    ...view,
    battery: { value: text.percent(car.battery), percent: car.battery, low: car.battery < low, charging: isCharging(car), words: chargeText(car, t), range: rangeText(car, t) },
    facts: [{ label: text.inside, value: degrees(car.inside, t) }, { label: text.outside, value: degrees(car.outside, t) }].filter(({ value }) => value),
    told: join(tesla.asleep ? text.asleep : "", toldText(car, now, t)),
    rows: carRows.map((id) => ({ id, label: name(id), ...values[id] })),
    help: tesla.busy ? text.busy[tesla.busy] : problem ? text.problems[problem] : usual,
    alert: !tesla.busy && problem !== "",
  };
}

function panelOf(lack: Exclude<Lack, "">, { busy }: TeslaSnapshot, problem: Problem | "", t: Messages): Panel {
  const { panels, problems, busy: doing } = teslaTextsFor(t);
  if (lack === "reading") return { ...panels.reading, title: busy ? doing[busy] : panels.reading.title, busy: true, action: { button: t.back, label: t.home } };
  const { title, text, action } = panels[lack];
  return { title, text: lack === "nothing" && problem ? problems[problem] : text, action: { button: t.ok, label: action } };
}

// --- The setup

export type Line = "domain" | "client" | "secret";
export type SetupRow = Line | "key" | "signin" | "pair" | "car" | "forget";
export const isLine = (row: SetupRow): row is Line => row === "domain" || row === "client" || row === "secret";

export function setupRows({ domain, client, secret, key, signedIn, cars }: TeslaSnapshot): SetupRow[] {
  return [
    "domain", "client", "secret", "key", "signin",
    ...(signedIn ? (["pair"] as const) : []),
    ...(signedIn && cars.length > 1 ? (["car"] as const) : []),
    ...(domain || client || secret || key ? (["forget"] as const) : []),
  ];
}

export interface SetupState {
  focused: SetupRow;
  outcome: Problem | "saved" | "lost" | "";
  checking: boolean;
  pairing: boolean;
  asking: number | undefined;
}

export function buildSetup(snapshot: Snapshot, { focused, outcome, checking, pairing, asking }: SetupState, t: Messages): ListView & { tip: string } {
  const { setup: text, problems } = teslaTextsFor(t);
  const { tesla } = snapshot;
  const ids = setupRows(tesla);
  const at = Math.max(0, ids.indexOf(focused));
  const chosen = ids[at]!;
  const written = (known: boolean) => (known ? text.known : text.missing);
  const values: Record<SetupRow, { value: string; action: string } & Partial<Row>> = {
    domain: { value: tesla.domain || text.missing, action: text.edit, heading: text.heading.tesla },
    client: { value: written(tesla.client), action: text.edit },
    secret: { value: written(tesla.secret), action: text.edit },
    key: { value: tesla.key ? text.made : "", action: tesla.key ? text.again : text.create, heading: text.heading.key },
    signin: {
      value: checking ? text.checking : tesla.signing ? text.waiting : tesla.signedIn && tesla.problem !== "signin" ? text.connected : "",
      action: checking ? "" : tesla.signing ? text.stop : text.connect, heading: text.heading.account,
    },
    pair: { value: "", action: text.show },
    car: { value: tesla.cars[tesla.chosen] ?? "", action: text.change },
    forget: { value: "", action: t.ok, danger: true, starts: true },
  };
  // What went wrong in the browser of the PC shows on its own line.
  const problem = outcome === "saved" ? "" : outcome || (chosen === "signin" && !checking ? tesla.problem : "");
  const help = problem === "lost" ? text.lost : problem ? problems[problem] : outcome === "saved" ? text.saved : tesla.signing && chosen === "signin" ? text.signing : text.help[chosen];
  const address = `https://tesla.com/_ak/${tesla.domain}`;
  return {
    title: text.title,
    hue: hueOf(snapshot),
    note: "",
    rows: ids.map((id) => ({ id, label: text.rows[id], ...values[id], action: id === chosen ? values[id].action : "" })),
    focused: at,
    help,
    alert: problem !== "",
    tip: chosen === "key" || problem === "keyfile" ? text.address(tesla.domain) : "",
    panel: pairing ? { ...text.pairing, code: { value: "", url: address, site: address.slice("https://".length) }, action: { button: t.back, label: t.back } } : undefined,
    asks: asking === undefined ? undefined : confirmation(text.confirm, asking, t),
  };
}

/** The line being typed. Of the secret, only the last character can be read. */
export function buildLine(entry: Entry | undefined, line: Line, refused: boolean, snapshot: Snapshot, t: Messages): KeyboardView {
  const { setup: text, problems } = teslaTextsFor(t);
  const typed = buildEntry(entry, t);
  const characters = [...typed.value];
  return {
    ...typed,
    title: text.rows[line],
    hue: hueOf(snapshot),
    value: line === "secret" ? characters.map((character, i) => (i === characters.length - 1 ? character : "•")).join("") : typed.value,
    placeholder: line === "domain" ? "mon-site.fr" : "",
    message: refused ? problems.invalid : text.help[line],
    alert: refused,
  };
}

// --- For the core

export function cardOf(card: Card, snapshot: Snapshot, t: Messages): Card {
  const text = teslaTextsFor(t);
  const { car, signedIn, problem } = snapshot.tesla;
  if (!signedIn) return { ...card, action: { button: t.ok, label: text.card.setup } };
  if (problem === "signin") return { ...card, message: text.problems.signin, badge: t.unavailable };
  if (!car) return card;
  const battery = text.percent(car.battery);
  return { ...card, message: [battery, rangeText(car, t), isCharging(car) ? text.card.charging : car.climate ? text.card.warm : ""].filter(Boolean).join(", "), badge: battery };
}

/** Stroked on a 24 x 24 grid: a car from its side. */
const carIcon = "M3 16.500v-3.200c0-.900.600-1.600 1.500-1.800L7 11l2.600-3.400c.400-.500 1-.800 1.600-.800h3.600c.600 0 1.200.300 1.600.700L19.500 11c1 .200 1.700 1.100 1.700 2.100v3.400h-1.700 M7.500 16.500h7 M7 11h12.500 M4.500 16.500H3 M6 14.800a1.700 1.700 0 1 0 0 3.400 1.700 1.700 0 0 0 0-3.400Z M17 14.800a1.700 1.700 0 1 0 0 3.400 1.700 1.700 0 0 0 0-3.400Z";
/** After a day, when it told it matters more. */
const old = 24 * 3_600_000;

/** For the top of the home screen. */
export function glanceOf(snapshot: Snapshot, now: Date, t: Messages): Glance | undefined {
  const text = teslaTextsFor(t);
  const { car, signedIn, problem } = snapshot.tesla;
  if (!signedIn || !car) return undefined;
  const state = isCharging(car) ? text.glance.charging : car.charging === "Complete" ? text.glance.charged : car.climate ? text.glance.warm : "";
  const inside = car.inside === null ? "" : degrees(Math.round(car.inside), t);
  const words = problem === "signin" ? text.glance.signin : now.getTime() - Date.parse(car.at) > old ? toldText(car, now, t) : join(state, inside) || text.glance.name;
  return { icon: carIcon, value: text.percent(car.battery), place: rangeText(car, t), words, facts: [] };
}

export function factsOf({ tesla: { car } }: Snapshot, t: Messages): FactForAssistant[] {
  const text = teslaTextsFor(t);
  return car ? [{ label: text.fact, value: join(text.percent(car.battery), rangeText(car, t), chargeText(car, t)) }] : [];
}
