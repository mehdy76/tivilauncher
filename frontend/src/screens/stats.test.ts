import { describe, expect, test, vi } from "vitest";
import { appRows, buildStats, ceiling, deviceRows, formatsFor, freshStats, paths, points, programList, record, sortPrograms, statsTextFor, tabs, type Sample, type StatsState } from "./stats";
import { simulatedStats } from "./stats.dev";
import { StatsPage } from "./statsPage.svelte";

const f = formatsFor("fr-FR", statsTextFor("fr"));
const plain = (text: string) => text.replace(/\s/g, " ");

function state(sample: Sample = simulatedStats(false), change: Partial<StatsState> = {}): StatsState {
  const empty = freshStats();
  return { ...empty, sample, history: record(empty.history, sample), ...change };
}

describe("formats", () => {
  test("says a value in the unit that fits", () => {
    expect(plain(f.percent(0.42))).toBe("0,4 %");
    expect(plain(f.percent(37.6))).toBe("38 %");
    expect(plain(f.bytes(1024 ** 3 * 15.8))).toBe("15,8 Go");
    expect(plain(f.bytes(318 * 1024 ** 2))).toBe("318 Mo");
    expect(plain(f.bits(2_500_000))).toBe("20 Mbit/s");
    expect(plain(f.rate(1_900_000))).toBe("1,9 Mo/s");
    expect(plain(f.age(3 * 86400 + 4 * 3600))).toBe("3 j 4 h");
    expect(plain(f.age(700))).toBe("11 min");
  });

  test("an absent value is not a zero", () => {
    expect(f.percent(null)).toBe("—");
    expect(f.bytes(undefined)).toBe("—");
    expect(plain(f.percent(0))).toBe("0 %");
  });
});

describe("graphs", () => {
  test("the newest point is at the right, and what is absent is a gap", () => {
    expect(paths([0, 50, 100], 100).line).toBe("M 117 100 L 118 50 L 119 0");
    expect(paths([10, 20, null, 30, 40], 100).line.match(/M/g)).toHaveLength(2);
    expect(paths([null, null], 100)).toEqual({ line: "", area: "" });
  });

  test("keeps two minutes", () => {
    let history = freshStats().history;
    for (let i = 0; i < points + 10; i++) history = record(history, simulatedStats(false));
    expect(history.cpu).toHaveLength(points);
    expect(history.cores).toHaveLength(8);
    expect(history.tick).toBe(points + 10);
  });

  test("the axis has a round top", () => {
    expect(ceiling(3_400_000, 1e6)).toBe(5_000_000);
    expect(ceiling(0, 1e6)).toBe(1_000_000);
    expect(ceiling(1.2e7)).toBe(2e7);
  });
});

describe("programs", () => {
  const sample = simulatedStats(false);

  test("sorts by what the column says", () => {
    const list = sample.programs!;
    expect(sortPrograms(list, "memory", {}, "fr")[0]!.name).toBe("Ollama");
    expect(sortPrograms(list, "name", {}, "fr")[0]!.name).toBe("Antimalware Service Executable");
    expect(sortPrograms(list, "cpu", { "spotify.exe": 40 }, "fr")[0]!.name).toBe("Spotify");
    expect(sortPrograms(list, "gpu", {}, "fr")[0]!.name).toBe("VacuumTube");
  });

  test("the focus stays on a program when the list changes", () => {
    const focused = state(sample, { sort: "memory", focus: { id: "spotify.exe", index: 0 } });
    const { programs, index } = programList(focused, "fr");
    expect(programs[index]!.name).toBe("Spotify");
    // Gone: the focus stays where it was.
    expect(programList({ ...focused, focus: { id: "gone.exe", index: 3 } }, "fr").index).toBe(3);
  });

  test("shows the rows around the focus, and offers to end only what may be", () => {
    const at = (id: string) => buildStats(state(sample, { tab: tabs.indexOf("processes"), inList: true, sort: "name", focus: { id, index: 0 } }), "fr").table!;
    const table = at("vacuumtube.exe");
    expect(table.rows).toHaveLength(9);
    expect(table.rows.some((row) => row.focused && row.name === "VacuumTube")).toBe(true);
    expect(table.detail?.action).toBe("Arrêter ce programme");
    expect(at("explorer.exe").detail).toMatchObject({ action: "", refused: expect.stringContaining("Windows") });
    expect(at("tivilauncher.exe").detail).toMatchObject({ action: "" });
  });
});

describe("the panel", () => {
  test("waits for the first sample", () => {
    expect(buildStats(freshStats(), "fr").waiting).toBe("Lecture…");
  });

  test.each(tabs)("shows %s", (tab) => {
    for (const language of ["fr", "en"]) {
      for (const novalues of [false, true]) {
        const view = buildStats(state(simulatedStats(novalues), { tab: tabs.indexOf(tab) }), language);
        expect(view.tab).toBe(tab);
        expect(view.charts.length + (view.table || view.days ? 1 : 0)).toBeGreaterThan(0);
      }
    }
  });

  test("an unreadable value says so", () => {
    const view = buildStats(state(simulatedStats(true)), "fr");
    const gpu = view.charts.find(({ id }) => id === "gpu")!;
    expect([gpu.value, gpu.detail]).toEqual(["—", "Indisponible"]);
    expect(view.charts.find(({ id }) => id === "network")!.detail).toBe("Aucun réseau");
  });

  test("asks with Cancel focused", () => {
    const sample = simulatedStats(false);
    const view = buildStats(state(sample, { asking: sample.programs![0]! }), "fr");
    expect(view.dialog?.answers).toEqual([{ label: "Annuler", focused: true }, { label: "Arrêter", focused: false }]);
  });
});

describe("the screen time", () => {
  const sample = simulatedStats(false);
  const on = (change: Partial<StatsState> = {}, language = "fr", of = sample) => buildStats(state(of, { tab: tabs.indexOf("screen"), ...change }), language);

  test("says a time in hours, never in days", () => {
    expect([0, 20, 59 * 60, 3900, 30 * 3600].map((n) => plain(f.spent(n)))).toEqual(["0 min", "moins d’1 min", "59 min", "1 h 05", "30 h 00"]);
  });

  test("sums up every application, then shows the chosen one", () => {
    const all = on();
    expect(all.days).toMatchObject({ label: "Toutes les applis", value: expect.stringMatching(/^2.h 08$/) });
    expect(all.days!.columns).toHaveLength(7);
    expect(all.days!.columns[6]).toMatchObject({ label: "Aujourd’hui", today: true });
    expect(Math.max(...all.days!.columns.map(({ share }) => share))).toBe(1);
    expect(all.devices!.rows).toHaveLength(appRows);
    expect(all.devices!.rows[0]).toMatchObject({ chosen: true, id: "" });
    expect(all.facts[2]!.value).toBe("YouTube");
    const one = on({ app: "twitch" }, "en");
    expect(one.days).toMatchObject({ label: "Twitch", value: expect.stringMatching(/^48.min$/) });
    expect(one.devices!.rows.find(({ chosen }) => chosen)!.id).toBe("twitch");
  });

  test("has nothing to choose at first", () => {
    const view = on({}, "fr", simulatedStats(true));
    expect(view.devices).toBeUndefined();
    expect(view.facts.map(({ value }) => plain(value))).toEqual(["0 min", "Rien pour l’instant", "Rien pour l’instant"]);
  });
});

describe("disks and cards", () => {
  const sample = simulatedStats(false);
  const on = (tab: "network" | "disk", change: Partial<StatsState> = {}, language = "fr") =>
    buildStats(state(sample, { tab: tabs.indexOf(tab), ...change }), language);

  test("lists them all, the usual one chosen", () => {
    const disks = on("disk");
    expect(disks.devices!.rows.map((row) => row.cells[1])).toEqual(["C:", "D: E:", "—"]);
    expect(disks.devices!.rows.map((row) => row.chosen)).toEqual([true, false, false]);
    expect(disks.charts[0]!.label).toBe("Disque C:");
    expect(plain(disks.meters[0]!.value)).toBe("141 Go libres sur 237 Go");
    const cards = on("network");
    expect(cards.devices!.rows.map((row) => [row.cells[0], row.cells[2]])).toEqual([["Wi-Fi", "Connectée"], ["Ethernet", "Débranchée"]]);
    expect(cards.charts[0]!.detail).toBe("Wi-Fi");
    expect(plain(cards.devices!.rows[0]!.cells[3]!)).toBe("866 Mbit/s");
  });

  test("shows the graph of the chosen one, and of the usual one when it is gone", () => {
    const view = on("disk", { disk: "2" });
    // Without a volume with a letter, the room left is unknown.
    expect(view.charts[0]!.label).toBe("Crucial MX500 SSD 1TB");
    expect(view.meters[0]).toMatchObject({ value: "Indisponible", share: null });
    expect(on("disk", { disk: "gone" }).charts[0]!.label).toBe("Disque C:");
    expect(on("network", { card: "lan" }, "en").charts[0]!.detail).toBe("Ethernet");
  });

  test("keeps the past of each, and forgets what is gone", () => {
    let history = record(freshStats().history, sample);
    history = record(history, sample);
    expect(history.disks["1"]!.read).toHaveLength(2);
    history = record(history, { ...sample, disks: sample.disks!.slice(0, 1), networks: [] });
    expect(Object.keys(history.disks)).toEqual(["0"]);
    expect(history.networks).toEqual({});
  });

  test("shows the rows around the chosen one", () => {
    const many = { ...sample, disks: Array.from({ length: 7 }, (_, i) => ({ ...sample.disks![0]!, id: String(i) })) };
    const view = buildStats(state(many, { tab: tabs.indexOf("disk"), disk: "6", inList: true }), "fr");
    expect(view.devices!.rows.map((row) => row.index)).toEqual([3, 4, 5, 6]);
    expect(view.devices!.rows).toHaveLength(deviceRows);
    expect(view.devices!.rows[3]!.focused).toBe(true);
    expect(view.devices!.count).toBe("7 / 7");
  });

  test("the remote chooses, and the choice stays from one look to the next", async () => {
    let now = simulatedStats(false);
    const page = new StatsPage({
      backend: { stats: async () => now, show: async () => {} } as never,
      snapshot: () => ({ ui: { language: "fr" } }),
    });
    const press = (key: string, direction?: "up" | "down" | "left" | "right") => page.press({ key, repeat: false } as never, direction);
    const stop = page.watch();
    await vi.waitFor(() => expect(page.view.waiting).toBe(""));
    for (let i = 0; i < tabs.indexOf("disk"); i++) press("ArrowDown", "down");
    press("Enter");
    press("ArrowDown", "down");
    expect(page.view.charts[0]!.label).toBe("Disque D: E:");
    press("Escape");
    expect(page.view.tabs[tabs.indexOf("disk")]!.focused).toBe(true);
    stop();

    now = { ...now, networks: [] };
    const again = page.watch();
    await vi.waitFor(() => expect(page.view.waiting).toBe(""));
    for (let i = 0; i < tabs.indexOf("disk"); i++) press("ArrowDown", "down");
    expect(page.view.charts[0]!.label).toBe("Disque D: E:");
    // No card: nothing to enter.
    press("ArrowUp", "up");
    press("ArrowRight", "right");
    expect(page.view.devices).toBeUndefined();
    expect(page.view.tabs[tabs.indexOf("network")]!.focused).toBe(true);
    again();
  });
});
