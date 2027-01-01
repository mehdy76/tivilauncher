import { pick } from "../registry";
import en from "./stats.en";
import fr, { type StatsText } from "./stats.fr";

/** Mirrors stats.Sample in internal/stats. null is a value that cannot be read. */
export interface Sample {
  host: string;
  /** In seconds. */
  uptime: number;
  cpu: { name: string; total: number | null; cores: number[] | null; mhz: number | null; physical: number; logical: number };
  memory: { total: number; used: number; committed: number | null; commitLimit: number | null; cached: number | null } | null;
  gpu: { name: string; load: number | null; dedicated: number | null; dedicatedTotal: number | null; shared: number | null; sharedTotal: number | null } | null;
  /** The one that leads to the Internet first: the one shown unless another is chosen. */
  networks: Network[] | null;
  /** The one of Windows first. */
  disks: Disk[] | null;
  own: { cpu: number | null; memory: number; processes: number } | null;
  programs: Program[] | null;
  screen: ScreenTime;
}

/** Mirrors screentime.View. Times are in seconds. */
export interface ScreenTime {
  /** As 2027-01-31, today at the end. */
  days: string[];
  total: Usage;
  /** The most used of the month first. */
  apps: Usage[];
  /** How many of those days were measured: fewer than all at the beginning. */
  measured: number;
}

export interface Usage {
  id: string;
  name: string;
  /** One for each of the days above. */
  days: number[];
  month: number;
}

/** Rates in bytes a second, the speed of the link in bits. */
export interface Network {
  id: string;
  name: string;
  model: string;
  type: string;
  connected: boolean;
  ip: string;
  link: number | null;
  down: number | null;
  up: number | null;
}

export interface Disk {
  id: string;
  model: string;
  /** Letters such as "C:". */
  drives: string[] | null;
  size: number | null;
  read: number | null;
  write: number | null;
  active: number | null;
  /** Of the volumes that have a letter, as total. */
  free: number | null;
  total: number | null;
}

/** Windows gives the number of a process to another one later: its start tells them apart. */
export interface ProcessID {
  id: number;
  created: string;
}

export interface Program {
  id: string;
  name: string;
  path: string;
  cpu: number | null;
  memory: number;
  gpu: number | null;
  threads: number;
  handles: number;
  /** In seconds. */
  age: number;
  processes: ProcessID[];
  /** Why it cannot be ended, empty when it can. */
  refused: "" | "own" | "system" | "elevated" | "user";
}

export type EndResult = "" | "refused" | "gone" | "failed";

export const statsTexts: Record<string, StatsText> = { fr, en };
export const statsTextFor = (language: string): StatsText => pick("language", statsTexts, language, "fr");

export const tabs = ["overview", "screen", "cpu", "memory", "network", "disk", "processes"] as const;
export type Tab = (typeof tabs)[number];

export const sorts = ["cpu", "memory", "gpu", "name"] as const;
export type Sort = (typeof sorts)[number];

/** Two minutes, one point a second. */
export const points = 120;
/** Rows of programs that fit. */
export const visibleRows = 9;
/** Rows of disks or cards, under their graph. */
export const deviceRows = 4;
/** Rows of applications, under the days. */
export const appRows = 5;

type Line = (number | null)[];

export interface History {
  /** Grows with every sample. */
  tick: number;
  cpu: Line;
  cores: Line[];
  memory: Line;
  gpu: Line;
  /** Of each card and disk, by its id: choosing one shows its past at once. */
  networks: Record<string, { down: Line; up: Line }>;
  disks: Record<string, { read: Line; write: Line }>;
  /** Load of each program, evened out for the list not to jump around. */
  steady: Record<string, number>;
}

export const emptyHistory = (): History => ({ tick: 0, cpu: [], cores: [], memory: [], gpu: [], networks: {}, disks: {}, steady: {} });

export function record(history: History, sample: Sample): History {
  const push = (line: Line, value: number | null | undefined): Line => [...line.slice(1 - points), value ?? null];
  const cores = sample.cpu.cores ?? [];
  return {
    tick: history.tick + 1,
    cpu: push(history.cpu, sample.cpu.total),
    cores: cores.map((load, i) => push(history.cores[i] ?? [], load)),
    memory: push(history.memory, sample.memory?.used),
    gpu: push(history.gpu, sample.gpu?.load),
    // What is gone is forgotten.
    networks: Object.fromEntries((sample.networks ?? []).map(({ id, down, up }) => [id, { down: push(history.networks[id]?.down ?? [], down), up: push(history.networks[id]?.up ?? [], up) }])),
    disks: Object.fromEntries((sample.disks ?? []).map(({ id, read, write }) => [id, { read: push(history.disks[id]?.read ?? [], read), write: push(history.disks[id]?.write ?? [], write) }])),
    steady: Object.fromEntries((sample.programs ?? []).map(({ id, cpu }) => [id, ((history.steady[id] ?? cpu ?? 0) + (cpu ?? 0)) / 2])),
  };
}

export function sortPrograms(programs: Program[], sort: Sort, steady: Record<string, number>, locale: string): Program[] {
  const byName = (a: Program, b: Program) => a.name.localeCompare(b.name, locale);
  const weight = (p: Program) => (sort === "cpu" ? (steady[p.id] ?? 0) : sort === "gpu" ? (p.gpu ?? 0) : sort === "memory" ? p.memory : 0);
  // Ties by memory: most programs do nothing.
  return [...programs].sort((a, b) => weight(b) - weight(a) || (sort === "name" ? 0 : b.memory - a.memory) || byName(a, b));
}

/** A round top for an axis: 1, 2 or 5 times a power of ten. */
export function ceiling(max: number, floor = 1): number {
  const value = Math.max(max, floor);
  const power = 10 ** Math.floor(Math.log10(value));
  return [1, 2, 5, 10].map((n) => n * power).find((n) => n >= value)!;
}

/** The line and the filled shape of a series, in a box of 119 by 100, the newest at the right. */
export function paths(line: Line, max: number): { line: string; area: string } {
  let stroke = "";
  let area = "";
  let run: [number, number][] = [];
  const close = () => {
    if (run.length === 0) return;
    // One point alone still shows.
    if (run.length === 1) run.unshift([Math.max(0, run[0]![0] - 1), run[0]![1]]);
    const through = run.map(([x, y]) => `${x} ${y}`).join(" L ");
    stroke += `M ${through} `;
    area += `M ${run[0]![0]} 100 L ${through} L ${run[run.length - 1]![0]} 100 Z `;
    run = [];
  };
  line.slice(-points).forEach((value, i, all) => {
    if (value === null) return close();
    const x = points - all.length + i;
    run.push([x, Math.round((100 - Math.min(1, value / max) * 100) * 100) / 100]);
  });
  close();
  return { line: stroke.trim(), area: area.trim() };
}

export interface Formats {
  percent: (value: number | null | undefined) => string;
  bytes: (value: number | null | undefined) => string;
  /** Of a network, in bits. */
  bits: (value: number | null | undefined) => string;
  /** Of a disk, in bytes. */
  rate: (value: number | null | undefined) => string;
  age: (seconds: number) => string;
  /** Time in front of the screen, without days: 30 h rather than 1 d 6 h. */
  spent: (seconds: number) => string;
  number: (value: number, digits?: number) => string;
}

const absent = "—";

export function formatsFor(locale: string, text: StatsText): Formats {
  const french = locale.startsWith("fr");
  const number = (value: number, digits = 0) => new Intl.NumberFormat(locale, { maximumFractionDigits: digits }).format(value);
  // One decimal only where it says something.
  const short = (value: number) => number(value, value < 10 ? 1 : 0);
  const sizes = french ? ["o", "Ko", "Mo", "Go", "To"] : ["B", "KB", "MB", "GB", "TB"];
  const scaled = (value: number, step: number, units: string[]) => {
    let unit = 0;
    while (value >= step * 0.999 && unit < units.length - 1) [value, unit] = [value / step, unit + 1];
    return `${number(value, value < 100 && unit > 1 ? 1 : 0)}\u00a0${units[unit]}`;
  };
  const of = (format: (value: number) => string) => (value: number | null | undefined) => (value === null || value === undefined ? absent : format(value));
  return {
    number,
    percent: of((value) => `${short(value)}${french ? "\u00a0" : ""}%`),
    bytes: of((value) => scaled(value, 1024, sizes)),
    bits: of((value) => scaled(value * 8, 1000, ["bit/s", "kbit/s", "Mbit/s", "Gbit/s"])),
    rate: of((value) => scaled(value, 1000, sizes.map((unit) => `${unit}/s`))),
    age: (seconds) => {
      const minutes = Math.floor(seconds / 60);
      const [days, hours] = [Math.floor(minutes / 1440), Math.floor(minutes / 60) % 24];
      if (days) return `${days}\u00a0${text.days} ${hours}\u00a0h`;
      return hours ? `${hours}\u00a0h ${minutes % 60}\u00a0min` : `${minutes}\u00a0min`;
    },
    spent: (seconds) => {
      const minutes = Math.floor(seconds / 60);
      if (seconds > 0 && minutes === 0) return text.underMinute;
      return minutes < 60 ? `${minutes}\u00a0min` : `${number(Math.floor(minutes / 60))}\u00a0h ${String(minutes % 60).padStart(2, "0")}`;
    },
  };
}

export interface Series {
  label: string;
  value: string;
  line: string;
  area: string;
  /** A second series is dashed: colour alone tells nothing. */
  dashed: boolean;
}

export interface Chart {
  id: string;
  /** Of the theme variable --metric-… */
  metric: string;
  label: string;
  /** Large, next to the label. Empty with two series, which each have their own. */
  value: string;
  detail: string;
  top: string;
  series: Series[];
}

export interface Fact {
  label: string;
  value: string;
}

export interface Meter {
  metric: string;
  label: string;
  value: string;
  /** From 0 to 1, null when unknown. */
  share: number | null;
}

export interface Row {
  id: string;
  name: string;
  cpu: string;
  memory: string;
  gpu: string;
  focused: boolean;
  /** Its place in the whole list. */
  index: number;
}

export interface Table {
  columns: { id: Sort; label: string; sorted: boolean }[];
  rows: Row[];
  hint: string;
  count: string;
  detail?: { name: string; path: string; facts: string; refused: string; action: string };
}

/** The time of each day, as columns. */
export interface Days {
  label: string;
  value: string;
  detail: string;
  columns: { label: string; value: string; /** From 0 to 1. */ share: number; today: boolean }[];
}

/** The disks, the cards or the applications, to choose the one of the graph. */
export interface Devices {
  columns: string[];
  rows: { id: string; cells: string[]; chosen: boolean; focused: boolean; index: number }[];
  hint: string;
  count: string;
}

export interface StatsView {
  title: string;
  subtitle: string;
  tabs: { id: Tab; label: string; selected: boolean; focused: boolean }[];
  tab: Tab;
  tick: number;
  /** Before the first sample. */
  waiting: string;
  span: string;
  now: string;
  charts: Chart[];
  days?: Days;
  cores: Chart[];
  meters: Meter[];
  facts: Fact[];
  /** What TiviLauncher takes, on the overview. */
  own: string;
  table?: Table;
  devices?: Devices;
  dialog?: { title: string; text: string; answers: { label: string; focused: boolean }[] };
  message: string;
}

export interface StatsState {
  sample: Sample | null;
  history: History;
  tab: number;
  /** The list of the page has the focus, not the tabs. */
  inList: boolean;
  /** Ids of the disk and card chosen for the graphs, empty for the usual one. */
  disk: string;
  card: string;
  /** The application whose days show, empty for all of them. */
  app: string;
  sort: Sort;
  /** A program stays focused when the list changes. */
  focus: { id: string; index: number };
  asking: Program | null;
  /** 0 is "Cancel". */
  answer: number;
  result: { code: EndResult; name: string } | null;
}

export const freshStats = (): StatsState => ({
  sample: null, history: emptyHistory(), tab: 0, inList: false, disk: "", card: "", app: "", sort: "cpu", focus: { id: "", index: 0 }, asking: null, answer: 0, result: null,
});

/** The programs in the order of the screen, and which one has the focus. */
export function programList({ sample, sort, history, focus }: StatsState, locale: string): { programs: Program[]; index: number } {
  const programs = sortPrograms(sample?.programs ?? [], sort, history.steady, locale);
  const found = programs.findIndex(({ id }) => id === focus.id);
  return { programs, index: found >= 0 ? found : Math.max(0, Math.min(focus.index, programs.length - 1)) };
}

/** The one that was chosen, or the first: that of Windows, or of the connection. */
export function chosen<T extends { id: string }>(devices: T[] | null | undefined, id: string): T | undefined {
  return devices?.find((device) => device.id === id) ?? devices?.[0];
}

/** All the applications together, then each of them. */
const usages = ({ total, apps }: ScreenTime): Usage[] => (apps.length ? [total, ...apps] : []);

/** The disks, the cards or the applications of a tab, empty for the other tabs. */
export function deviceList(state: StatsState): { key: "disk" | "card" | "app"; ids: string[]; index: number } {
  const { sample } = state;
  const tab = tabs[state.tab];
  const key = tab === "disk" ? "disk" : tab === "screen" ? "app" : "card";
  const list: { id: string }[] = (tab === "disk" ? sample?.disks : tab === "network" ? sample?.networks : tab === "screen" && sample ? usages(sample.screen) : null) ?? [];
  const ids = list.map(({ id }) => id);
  return { key, ids, index: Math.max(0, ids.indexOf(state[key])) };
}

export function buildStats(state: StatsState, language: string): StatsView {
  const text = statsTextFor(language);
  const locale = language === "en" ? "en-GB" : "fr-FR";
  const f = formatsFor(locale, text);
  const { sample, history } = state;
  const tab = tabs[state.tab] ?? "overview";
  const view: StatsView = {
    title: text.title,
    subtitle: sample ? `${sample.host} · ${text.on} ${f.age(sample.uptime)}` : "",
    tabs: tabs.map((id, i) => ({ id, label: text.tabs[id], selected: i === state.tab, focused: i === state.tab && !state.inList && !state.asking })),
    tab,
    tick: history.tick,
    waiting: sample ? "" : text.reading,
    span: text.span,
    now: text.now,
    charts: [],
    cores: [],
    meters: [],
    facts: [],
    own: "",
    message: state.result ? text.results[state.result.code]!(state.result.name) : "",
  };
  if (!sample) return view;

  const series = (label: string, line: Line, max: number, value: string, dashed = false): Series => ({ label, value, dashed, ...paths(line, max) });
  const { cpu, memory, gpu } = sample;
  const network = chosen(sample.networks, state.card);
  const disk = chosen(sample.disks, state.disk);
  const nameOf = (d: Disk) => (d.drives?.length ? text.drive(d.drives.join(" ")) : d.model || text.disk);
  const known = (value: string) => (value === absent ? text.unavailable : value);

  const percentChart = (id: string, label: string, line: Line, load: number | null, detail: string): Chart => ({
    id, metric: id, label, value: f.percent(load), detail: load === null && history.tick > 1 ? text.unavailable : detail,
    top: f.percent(100), series: [series(label, line, 100, f.percent(load))],
  });
  const cpuChart = () => {
    const speed = cpu.mhz === null ? "" : `${f.number(cpu.mhz / 1000, 2)}\u00a0GHz`;
    return percentChart("cpu", text.cpu, history.cpu, cpu.total, [speed, text.cores(cpu.physical, cpu.logical)].filter(Boolean).join(" · "));
  };
  const memoryChart = (): Chart => {
    const total = memory?.total ?? 0;
    return {
      id: "memory", metric: "memory", label: text.memory,
      value: memory ? f.percent((100 * memory.used) / total) : absent,
      detail: memory ? text.of(f.bytes(memory.used), f.bytes(total)) : text.unavailable,
      top: f.bytes(total || null),
      series: [series(text.used, history.memory, total || 1, f.bytes(memory?.used))],
    };
  };
  // A card built into the processor mostly uses the memory of the PC.
  const video = [[text.video, gpu?.dedicated], [text.shared, gpu?.shared]]
    .flatMap(([label, used]) => (typeof used === "number" ? [`${label} ${f.bytes(used)}`] : []))
    .join(" · ");
  const gpuChart = () => percentChart("gpu", text.gpu, history.gpu, gpu?.load ?? null, video || (gpu?.name ?? text.unavailable));
  const used = (now: number | null | undefined, total: number | null | undefined) =>
    typeof now !== "number" ? text.unavailable : typeof total !== "number" ? f.bytes(now) : text.of(f.bytes(now), f.bytes(total));
  const pair = (id: string, label: string, detail: string, a: [string, Line, number | null | undefined], b: [string, Line, number | null | undefined], format: Formats["bits"], per: number): Chart => {
    const max = ceiling(Math.max(0, ...a[1].map((v) => v ?? 0), ...b[1].map((v) => v ?? 0)) * per, 1e6) / per;
    return {
      id, metric: id, label, value: "", detail, top: format(max),
      series: [series(a[0], a[1], max, format(a[2])), series(b[0], b[1], max, format(b[2]), true)],
    };
  };
  const networkChart = () => pair("network", text.network, network ? network.name : text.noNetwork,
    [text.down, history.networks[network?.id ?? ""]?.down ?? [], network?.down], [text.up, history.networks[network?.id ?? ""]?.up ?? [], network?.up], f.bits, 8);
  const diskChart = () => pair("disk", disk ? nameOf(disk) : text.disk, typeof disk?.active === "number" ? `${text.active} ${f.percent(disk.active)}` : disk ? "" : text.unavailable,
    [text.read, history.disks[disk?.id ?? ""]?.read ?? [], disk?.read], [text.write, history.disks[disk?.id ?? ""]?.write ?? [], disk?.write], f.rate, 1);
  const share = (used: number | null, total: number | null) => (used === null || !total ? null : used / total);

  switch (tab) {
    case "overview":
      view.charts = [cpuChart(), memoryChart(), gpuChart(), networkChart()];
      if (sample.own) view.own = text.own(f.bytes(sample.own.memory), f.percent(sample.own.cpu), sample.own.processes);
      break;
    case "screen": {
      const { screen } = sample;
      const all = usages(screen);
      const usage = chosen(all, state.app) ?? screen.total;
      const sum = (days: number[]) => days.reduce((a, b) => a + b, 0);
      const nameOf = (u: Usage) => (u.id ? u.name : text.allApps);
      const dayOf = (date: string, weekday: "short" | "long") => new Date(`${date}T12:00`).toLocaleDateString(locale, { weekday });
      const longest = Math.max(0, ...usage.days);
      // Of at least an hour: a few minutes do not fill the graph.
      const top = Math.max(3600, longest);
      const last = usage.days.length - 1;
      view.days = {
        label: nameOf(usage), value: f.spent(usage.days[last] ?? 0), detail: text.today,
        columns: usage.days.map((seconds, i) => ({
          label: i === last ? text.today : dayOf(screen.days[i]!, "short"), value: seconds ? f.spent(seconds) : "", share: seconds / top, today: i === last,
        })),
      };
      const favourite = [...screen.apps].sort((a, b) => sum(b.days) - sum(a.days))[0];
      view.facts = [
        { label: text.average, value: f.spent(sum(usage.days) / Math.max(1, screen.measured)) },
        { label: text.longest, value: longest ? `${dayOf(screen.days[usage.days.indexOf(longest)]!, "long")}, ${f.spent(longest)}` : text.noScreenTime },
        { label: text.favourite, value: favourite && sum(favourite.days) ? favourite.name : text.noScreenTime },
      ];
      view.devices = devices(state, usage.id, [text.app, text.today, text.week, text.month], text,
        all.map((u) => ({ id: u.id, cells: [nameOf(u), f.spent(u.days[last] ?? 0), f.spent(sum(u.days)), f.spent(u.month)] })), appRows);
      break;
    }
    case "cpu":
      view.charts = [{ ...cpuChart(), detail: [cpu.name, cpuChart().detail].filter(Boolean).join(" · ") }];
      view.cores = history.cores.map((line, i) => ({
        id: `core${i}`, metric: "cpu", label: text.core(i + 1), value: f.percent(cpu.cores?.[i]), detail: "", top: "",
        series: [series(text.core(i + 1), line, 100, "")],
      }));
      break;
    case "memory":
      view.charts = [memoryChart()];
      view.meters = [{ metric: "memory", label: text.used, value: memory ? text.of(f.bytes(memory.used), f.bytes(memory.total)) : text.unavailable, share: memory ? share(memory.used, memory.total) : null }];
      view.facts = [
        { label: text.free, value: known(f.bytes(memory && memory.total - memory.used)) },
        { label: text.cached, value: known(f.bytes(memory?.cached)) },
        { label: text.committed, value: memory?.committed != null && memory.commitLimit != null ? text.of(f.bytes(memory.committed), f.bytes(memory.commitLimit)) : text.unavailable },
        { label: "TiviLauncher", value: known(f.bytes(sample.own?.memory)) },
        { label: text.dedicated, value: used(gpu?.dedicated, gpu?.dedicatedTotal) },
        { label: text.gpuShared, value: used(gpu?.shared, gpu?.sharedTotal) },
      ];
      break;
    case "network":
      view.charts = [networkChart()];
      view.facts = network
        ? [
            { label: text.card, value: network.model || network.name },
            { label: text.ip, value: network.ip || text.unavailable },
            { label: text.host, value: sample.host },
          ]
        : [{ label: text.host, value: sample.host }];
      view.devices = devices(state, network?.id, [text.card, text.kind, text.state, text.speed, text.down, text.up], text,
        (sample.networks ?? []).map((n) => ({
          id: n.id,
          cells: [n.name, text.kinds[n.type] ?? n.type, n.connected ? text.connected : text.disconnected, f.bits(n.link === null ? null : n.link / 8), f.bits(n.down), f.bits(n.up)],
        })));
      break;
    case "disk":
      view.charts = [diskChart()];
      if (disk) {
        view.meters = [{
          metric: "disk", label: nameOf(disk),
          value: disk.free !== null && disk.total !== null ? text.freeOf(f.bytes(disk.free), f.bytes(disk.total)) : text.unavailable,
          share: disk.free !== null && disk.total ? share(disk.total - disk.free, disk.total) : null,
        }];
      }
      view.devices = devices(state, disk?.id, [text.disk, text.letters, text.size, text.freeSpace, text.read, text.write], text,
        (sample.disks ?? []).map((d) => ({
          id: d.id,
          cells: [d.model || text.disk, d.drives?.join(" ") || "—", f.bytes(d.size), f.bytes(d.free), f.rate(d.read), f.rate(d.write)],
        })));
      break;
    case "processes":
      view.table = table(state, text, f, locale);
      break;
  }
  if (state.asking) {
    view.dialog = {
      title: text.ask(state.asking.name),
      text: text.askText,
      answers: [text.cancel, text.stop].map((label, i) => ({ label, focused: i === state.answer })),
    };
  }
  return view;
}

/** The rows around the chosen one. */
function devices(state: StatsState, chosen: string | undefined, columns: string[], text: StatsText, all: { id: string; cells: string[] }[], visible = deviceRows): Devices | undefined {
  if (all.length === 0) return undefined;
  const at = Math.max(0, all.findIndex(({ id }) => id === chosen));
  const first = Math.max(0, Math.min(at - 1, all.length - visible));
  return {
    columns,
    rows: all.slice(first, first + visible).map((row, i) => ({ ...row, chosen: row.id === chosen, focused: state.inList && row.id === chosen, index: first + i })),
    hint: all.length < 2 ? "" : state.inList ? text.choose : text.enterDevices,
    count: `${at + 1} / ${all.length}`,
  };
}

function table(state: StatsState, text: StatsText, f: Formats, locale: string): Table {
  const { programs, index } = programList(state, locale);
  const first = Math.max(0, Math.min(index - 3, programs.length - visibleRows));
  const labels: Record<Sort, string> = { cpu: text.cpu, memory: text.memory, gpu: text.gpu, name: text.name };
  const column = (id: Sort) => ({ id, label: id === "name" ? text.program : labels[id], sorted: id === state.sort });
  const focused = state.inList ? programs[index] : undefined;
  return {
    columns: (["name", "cpu", "memory", "gpu"] as const).map(column),
    rows: programs.slice(first, first + visibleRows).map((p, i) => ({
      id: p.id,
      name: p.name,
      // The value that sorts it, for the order to make sense.
      cpu: f.percent(p.cpu === null ? null : state.history.steady[p.id]),
      memory: f.bytes(p.memory),
      // Nothing to add up: it does not use the card.
      gpu: f.percent(p.gpu ?? (state.sample?.gpu?.load == null ? null : 0)),
      focused: state.inList && !state.asking && first + i === index,
      index: first + i,
    })),
    hint: state.inList ? text.sortedBy(labels[state.sort]) : text.enter,
    count: programs.length ? `${index + 1} / ${programs.length}` : "",
    detail: focused && {
      name: focused.name,
      path: focused.path,
      facts: [text.processes(focused.processes.length), text.threads(f.number(focused.threads)), text.since(f.age(focused.age))].join(" · "),
      refused: focused.refused ? text.refused[focused.refused]! : "",
      action: focused.refused ? "" : text.end,
    },
  };
}
