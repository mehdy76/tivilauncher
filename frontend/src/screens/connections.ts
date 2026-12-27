import type { Messages } from "../i18n";
import type { ListView, Panel, Row, Snapshot } from "../types";
import { confirmation, join } from "./build";
import type { ConnectionsTexts } from "./connections.texts";

/** Each one is a screen, that a line of the settings opens. */
export const connectionScreens = ["wifi", "ethernet", "bluetooth"] as const;
export type ConnectionScreen = (typeof connectionScreens)[number];

export const isConnection = (screen: string): screen is ConnectionScreen => (connectionScreens as readonly string[]).includes(screen);

/** "" until Go has looked. */
type Status = "" | "missing" | "off" | "blocked" | "on" | "failed";

/** Mirrors connections.State. It never holds a password. */
export interface ConnectionsSnapshot {
  wifi: {
    status: Status;
    /** Windows does not let programs see the networks in reach. */
    hidden: boolean;
    connected: boolean;
    address: string;
    networks: Network[] | null;
    /** ID of a network. */
    joining: string;
  };
  /** null when the PC has none. */
  ethernet: { name: string; plugged: boolean; /** Bits per second. */ speed: number; address: string }[] | null;
  bluetooth: {
    status: Status;
    devices: Device[] | null;
    found: Device[] | null;
    searching: boolean;
    pairing: { id: string; name: string; ask: "" | "match" | "show" | "enter"; code: string };
  };
}

export interface Network {
  id: string;
  name: string;
  /** 0-100 */
  signal: number;
  security: "open" | "key" | "other";
  known: boolean;
  inReach: boolean;
  connected: boolean;
}

export interface Device {
  id: string;
  name: string;
  connected: boolean;
}

/** How a change went, "" when it is done. */
export type Answer = "" | keyof ConnectionsTexts["answers"];

export interface ConnectionsApi {
  switchWiFi(on: boolean): Promise<Answer>;
  /** The password is "" for a network that Windows knows, or that has none. */
  joinWiFi(id: string, password: string): Promise<Answer>;
  leaveWiFi(): Promise<Answer>;
  forgetWiFi(id: string): Promise<Answer>;
  switchBluetooth(on: boolean): Promise<Answer>;
  /** What it finds comes with the snapshots. */
  searchBluetooth(): Promise<void>;
  /** The snapshots tell what to do meanwhile. */
  pairBluetooth(id: string): Promise<Answer>;
  /** The code that was typed, if one was. Without ok, the pairing stops. */
  answerPairing(typed: string, ok: boolean): Promise<void>;
  forgetBluetooth(id: string): Promise<Answer>;
}

/** What OK does on a line. */
export type Act =
  | { do: "wifi" | "bluetooth"; on: boolean }
  /** Lists what can be done with a network. */
  | { do: "open"; id: string }
  | { do: "type" | "join" | "pair"; id: string }
  | { do: "forget" | "forgetDevice"; id: string; name: string }
  | { do: "leave" | "search" };

export interface Line extends Row {
  help: string;
  act?: Act;
}

export interface ConnectionsState {
  /** The network whose actions are listed. */
  network: string;
  focused: number;
  /** Waits for an answer: the one that has the focus. */
  asking?: { act: Act; focused: number } | undefined;
  /** Answer that has the focus, when a device asks whether the codes match. */
  matching: number;
  /** The line that is being changed. */
  doing: string;
  /** The line whose change was not made. */
  failed: { id: string; answer: Answer };
}

/** The network in use while Windows hides its name. */
export const unnamed = "unnamed";

const level = (signal: number): number => (signal >= 75 ? 3 : signal >= 50 ? 2 : signal >= 25 ? 1 : 0);

/** Those that can be used first. A small change of the signal does not move a line. */
const byInterest = (a: Network, b: Network): number =>
  Number(b.known) - Number(a.known) || Number(a.security === "other") - Number(b.security === "other") || level(b.signal) - level(a.signal) || a.name.localeCompare(b.name) || a.id.localeCompare(b.id);

/** The lines of a screen, or of one of its networks. */
export function linesOf(screen: ConnectionScreen, network: string, { connections }: Snapshot, text: ConnectionsTexts, locale: string): Line[] {
  if (screen === "wifi") return networkLines(network, connections, text) ?? wifiLines(connections, text);
  return screen === "ethernet" ? ethernetLines(connections, text, locale) : bluetoothLines(connections, text);
}

function switchLine(id: "wifi" | "bluetooth", status: Status, text: ConnectionsTexts): Line {
  const line = { id, label: text[id], on: status === "on" };
  if (status === "blocked") return { ...line, value: text.blocked, disabled: true, help: text.help.blocked };
  return { ...line, value: line.on ? text.on : text.off, help: text.help[id], act: { do: id, on: !line.on } };
}

/** A line that only tells something. */
const note = (id: string, label: string, help: string, more: Partial<Line> = {}): Line => ({ id, label, value: "", disabled: true, help, ...more });

function wifiLines({ wifi }: ConnectionsSnapshot, text: ConnectionsTexts): Line[] {
  const lines = [switchLine("wifi", wifi.status, text)];
  if (wifi.status !== "on") return lines;
  const all = wifi.networks ?? [];
  const current = all.find(({ connected }) => connected);
  const reach = all.filter((n) => n.inReach && !n.connected).toSorted(byInterest);
  const saved = all.filter((n) => !n.inReach && !n.connected).toSorted((a, b) => a.name.localeCompare(b.name));
  const { help } = text;
  if (current) {
    const value = wifi.joining === current.id ? text.joining : join(text.connected, current.inReach ? text.signal[level(current.signal)]! : "");
    lines.push({ id: current.id, heading: text.current, label: current.name, value, opens: true, help: help.network(wifi.address), act: { do: "open", id: current.id } });
  } else if (wifi.connected) {
    lines.push({ id: unnamed, heading: text.current, label: text.unnamed, value: wifi.address, opens: true, help: help.leave, act: { do: "open", id: unnamed } });
  }
  if (wifi.hidden) lines.push(note("hidden", text.hidden, help.hidden, { heading: text.inReach }));
  else if (!reach.length) lines.push(note("nothing", text.noNetwork, help.noNetwork, { heading: text.inReach }));
  const joining = (network: Network, value: string) => (wifi.joining === network.id ? text.joining : value);
  lines.push(
    ...reach.map((network, i): Line => {
      const { id, name, known, security, signal } = network;
      const kind = known ? text.known : security === "open" ? text.open : security === "key" ? text.secured : text.other;
      const line = { id, label: name, value: joining(network, join(kind, text.signal[level(signal)]!)), heading: i ? "" : text.inReach };
      if (known) return { ...line, opens: true, help: help.known, act: { do: "open", id } };
      if (security === "other") return { ...line, disabled: true, help: help.other };
      return { ...line, action: text.join, help: security === "open" ? help.open : help.secured, act: { do: security === "open" ? "join" : "type", id } };
    }),
    ...saved.map((network, i): Line => ({
      id: network.id, label: network.name, value: joining(network, wifi.hidden ? "" : text.outOfReach), heading: i ? "" : text.saved,
      opens: true, help: wifi.hidden ? help.known : help.saved, act: { do: "open", id: network.id },
    })),
  );
  return lines;
}

/** What can be done with a network, if it is still there. */
function networkLines(id: string, { wifi }: ConnectionsSnapshot, text: ConnectionsTexts): Line[] | undefined {
  if (wifi.status !== "on" || !id) return undefined;
  const { help } = text;
  const leave: Line = { id: "leave", label: text.leave, value: "", help: help.leave, act: { do: "leave" } };
  if (id === unnamed) return wifi.connected && !wifi.networks?.some(({ connected }) => connected) ? [leave] : undefined;
  const network = wifi.networks?.find((n) => n.id === id);
  if (!network?.known) return undefined;
  const forget: Line = { id: "forget", label: text.forget, value: "", help: help.forget, act: { do: "forget", id, name: network.name } };
  if (network.connected) return [leave, forget];
  const value = wifi.joining === id ? text.joining : "";
  // Hidden, it may be in reach.
  return network.inReach || wifi.hidden ? [{ id: "join", label: text.join, value, help: help.join, act: { do: "join", id } }, forget] : [forget];
}

function speedOf(bits: number, locale: string): string {
  const [value, unit] = bits >= 1e9 ? [bits / 1e9, "Gbit/s"] : [bits / 1e6, "Mbit/s"];
  return `${value.toLocaleString(locale, { maximumFractionDigits: 1 })} ${unit}`;
}

const ethernetLines = ({ ethernet }: ConnectionsSnapshot, text: ConnectionsTexts, locale: string): Line[] =>
  (ethernet ?? []).flatMap(({ name, plugged, speed, address }, i): Line[] => {
    const line = (id: string, label: string, value: string, heading = ""): Line => ({ id: `${id}${i}`, label, value, heading, help: text.help.ethernet });
    const state = line("state", text.state, plugged ? text.plugged : text.unplugged, name);
    return plugged ? [state, line("speed", text.speed, speed ? speedOf(speed, locale) : text.none), line("address", text.address, address || text.none)] : [state];
  });

function bluetoothLines({ bluetooth }: ConnectionsSnapshot, text: ConnectionsTexts): Line[] {
  const { status, searching, pairing } = bluetooth;
  const lines = [switchLine("bluetooth", status, text)];
  if (status !== "on") return lines;
  const { help } = text;
  const [found, devices] = [bluetooth.found ?? [], bluetooth.devices ?? []];
  lines.push({ id: "search", label: text.search, value: searching ? text.searching : "", action: searching ? "" : text.doSearch, help: help.search, act: { do: "search" } });
  lines.push(
    ...found.map(({ id, name }, i): Line => {
      const line = { id, label: name, heading: i ? "" : text.found };
      return pairing.id === id
        ? { ...line, value: text.pairing, help: help.pairing }
        : { ...line, value: "", action: text.pair, help: help.found, act: { do: "pair", id } };
    }),
    // In a stable order: one that connects does not move.
    ...devices.toSorted((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id)).map(({ id, name, connected }, i): Line => ({
      id, label: name, value: connected ? text.connected : text.notConnected, heading: i ? "" : text.paired, action: text.forgetDevice, help: help.device,
      act: { do: "forgetDevice", id, name },
    })),
  );
  if (!devices.length) lines.push(note("nothing", text.noDevice, help.noDevice, { heading: text.paired }));
  return lines;
}

/** What to ask before a change that may take the remote away. */
function questionOf(act: Act, text: ConnectionsTexts): { title: string; text: string; yes: string } | undefined {
  const { asks } = text;
  if (act.do === "forget" || act.do === "forgetDevice") return { ...asks[act.do], title: asks[act.do].title(act.name) };
  if (act.do === "leave") return asks.leave;
  return (act.do === "wifi" || act.do === "bluetooth") && !act.on ? asks[act.do] : undefined;
}

export const needsAnswer = (act: Act, text: ConnectionsTexts): boolean => questionOf(act, text) !== undefined;

/** Instead of the lines: there is nothing to choose. */
function panelOf(screen: ConnectionScreen, { connections }: Snapshot, t: Messages, text: ConnectionsTexts): Panel | undefined {
  const back = { button: t.back, label: t.settings.title };
  if (screen === "ethernet") return connections.ethernet?.length ? undefined : { ...text.panels.ethernet, action: back };
  const { status } = connections[screen];
  if (status === "missing") return { ...text.panels[screen], action: back };
  if (status === "failed") return { ...text.panels.failed, action: back };
  if (status === "") return { title: text.loading, text: "", busy: true, action: back };
  const { pairing } = connections.bluetooth;
  if (screen === "bluetooth" && pairing.ask === "show") {
    return { title: pairing.code, text: text.show(pairing.name), busy: true, action: { button: t.back, label: t.cancel } };
  }
  return undefined;
}

export function buildConnections(screen: ConnectionScreen, snapshot: Snapshot, state: ConnectionsState, t: Messages, text: ConnectionsTexts): ListView {
  const { wifi, bluetooth } = snapshot.connections;
  const lines = linesOf(screen, state.network, snapshot, text, t.locale);
  const inside = screen === "wifi" && networkLines(state.network, snapshot.connections, text) !== undefined;
  const network = inside ? (wifi.networks?.find(({ id }) => id === state.network)?.name ?? text.unnamed) : "";
  const current = lines[state.focused];
  const failed = current && state.failed.answer && state.failed.id === current.id ? text.answers[state.failed.answer] : "";
  const { pairing } = bluetooth;
  const question = state.asking && questionOf(state.asking.act, text);
  const { match } = text;
  const matches = screen === "bluetooth" && pairing.ask === "match" && { title: match.title(pairing.name), text: pairing.code ? match.text(pairing.code) : match.plain, yes: match.yes };
  return {
    title: network || t.settings[screen],
    hue: 250,
    note: "",
    panel: panelOf(screen, snapshot, t, text),
    rows: lines.map((line, i) => ({
      ...line,
      action: i === state.focused && line.id !== state.doing ? (line.action ?? "") : "",
      value: line.id === state.doing && ![text.joining, text.pairing].includes(line.value) ? text.wait : line.value,
    })),
    focused: state.focused,
    help: failed || current?.help || "",
    alert: Boolean(failed),
    asks: matches ? confirmation(matches, state.matching, t) : question ? confirmation(question, state.asking!.focused, t) : undefined,
  };
}

/** What the settings say of each one. */
export function stateOf(screen: ConnectionScreen, { connections }: Snapshot, text: ConnectionsTexts): string {
  const { wifi, ethernet, bluetooth } = connections;
  if (screen === "ethernet") {
    if (!ethernet?.length) return text.noCard;
    return ethernet.some(({ plugged }) => plugged) ? text.plugged : text.unplugged;
  }
  const { status } = connections[screen];
  if (status === "") return "";
  if (status === "missing") return screen === "wifi" ? text.noCard : text.noBluetooth;
  if (status !== "on") return text[status];
  if (screen === "bluetooth") return (bluetooth.devices ?? []).filter(({ connected }) => connected).map(({ name }) => name).join(", ") || text.on;
  if (!wifi.connected) return text.notConnected;
  return wifi.networks?.find(({ connected }) => connected)?.name ?? text.connected;
}

/** The same in one line, for the first level of the settings. */
export function summaryOf(snapshot: Snapshot, text: ConnectionsTexts): string {
  const { wifi, ethernet, bluetooth } = snapshot.connections;
  const network = wifi.networks?.find(({ connected }) => connected)?.name;
  const wireless = ["on", "off", "blocked"].includes(wifi.status) ? (wifi.connected ? (network ?? text.wifiIs.connected) : text.wifiIs[wifi.status === "on" ? "on" : "off"]) : "";
  return join(
    ethernet?.some(({ plugged }) => plugged) ? text.cable : wireless,
    ["on", "off", "blocked"].includes(bluetooth.status) ? text.bluetoothIs(bluetooth.status === "on") : "",
  );
}
