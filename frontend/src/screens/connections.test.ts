import { beforeEach, describe, expect, test, vi } from "vitest";
import type { Backend } from "../backend";
import en from "../i18n/en";
import fr from "../i18n/fr";
import type { Direction } from "../layouts";
import type { Snapshot } from "../types";
import { linesOf, stateOf, summaryOf, type Answer, type ConnectionsSnapshot, type Network } from "./connections";
import words from "./connections.fr";
import { connectionsLanguages } from "./connections.texts";
import { ConnectionsPage } from "./connectionsPage.svelte";
import type { Entry } from "./entry.svelte";

const network = (name: string, signal: number, more: Partial<Network> = {}): Network =>
  ({ id: name, name, signal, security: "key", known: false, inReach: signal > 0, connected: false, ...more });

const nobody = { id: "", name: "", ask: "", code: "" } as const;
const connectionsOf = (): ConnectionsSnapshot => ({
  wifi: {
    status: "on", hidden: false, connected: true, address: "192.168.1.20", joining: "",
    networks: [
      network("Loin", 10), network("Entreprise", 99, { security: "other" }), network("Voisin", 80), network("Café", 60, { security: "open" }),
      network("Bureau", 30, { known: true }), network("Maison", 90, { known: true, connected: true }), network("Vacances", 0, { known: true }),
    ],
  },
  ethernet: [{ name: "Ethernet", plugged: true, speed: 2_500_000_000, address: "192.168.1.21" }, { name: "Ethernet 2", plugged: false, speed: 0, address: "" }],
  bluetooth: { status: "on", searching: false, found: [{ id: "f", name: "Enceinte", connected: false }], devices: [{ id: "t", name: "Télécommande", connected: true }, { id: "c", name: "Casque", connected: false }], pairing: { ...nobody } },
});

let snapshot: Snapshot;
let entry: Entry | undefined;
let answer: Answer;
/** What was asked of the PC, in order. */
let sent: unknown[][];
let page: ConnectionsPage;

const settled = () => new Promise((done) => setTimeout(done));
const api = new Proxy({}, { get: (_, name) => async (...given: unknown[]) => (sent.push([name, ...given]), answer) }) as Backend["connections"];
const show = vi.fn(async () => {});

/** Opens a screen, or publishes what has changed. */
function publish(change: (connections: ConnectionsSnapshot) => void = () => {}, screen = snapshot.screen): void {
  const before = snapshot;
  snapshot = { ...structuredClone(snapshot), screen };
  change(snapshot.connections);
  page.follow(snapshot, before);
}

const directions: Record<string, Direction> = { Up: "up", Down: "down", Left: "left", Right: "right" };
/** Of the remote: "Down Down OK". */
function press(keys: string): void {
  for (const key of keys.split(" ")) {
    const event = { key: key === "OK" ? "Enter" : key === "Back" ? "Escape" : `Arrow${key}`, repeat: false };
    if (entry) entry.press(event, directions[key]);
    else page.press(event, directions[key]);
  }
}
const view = () => page.view(fr);
const at = () => view().rows[view().focused]!.label;
/** Goes down to a line. */
function reach(label: string): void {
  for (let i = 0; at() !== label; i++) {
    if (i > 20) throw new Error(`no line ${label}`);
    press("Down");
  }
}

beforeEach(() => {
  snapshot = { ui: { language: "fr", keyboard: "azerty" }, screen: "", connections: connectionsOf() } as unknown as Snapshot;
  [entry, answer, sent] = [undefined, "", []];
  show.mockClear();
  page = new ConnectionsPage({ backend: { connections: api, show } as unknown as Backend, snapshot: () => snapshot, t: () => fr, entry: () => entry, setEntry: (next) => (entry = next) });
  publish(undefined, "wifi");
});

describe("the Wi-Fi", () => {
  test("lists what can be used first", () => {
    expect(view().rows.map(({ label }) => label)).toEqual(["Wi-Fi", "Maison", "Bureau", "Voisin", "Café", "Loin", "Entreprise", "Vacances"]);
    expect(view().rows.map(({ heading }) => heading).filter(Boolean)).toEqual([words.current, words.inReach, words.saved]);
    expect(view().rows[1]!.value).toBe("Connecté · Excellent signal");
  });

  test("a small change of the signal moves nothing, and the focus follows its network", () => {
    reach("Café");
    publish(({ wifi }) => (wifi.networks!.find(({ id }) => id === "Voisin")!.signal = 76));
    expect(view().focused).toBe(4);
    publish(({ wifi }) => (wifi.networks = wifi.networks!.filter(({ id }) => id !== "Voisin")));
    expect([at(), view().focused]).toEqual(["Café", 3]);
  });

  test("asks before it is turned off, and Cancel comes first", async () => {
    press("OK");
    expect(view().asks).toMatchObject({ title: words.asks.wifi.title, answers: [fr.cancel, words.asks.wifi.yes], focused: 0 });
    press("OK");
    expect([view().asks, sent]).toEqual([undefined, []]);
    press("OK Right Back");
    expect(sent).toEqual([]);
    press("OK Right OK");
    expect(sent).toEqual([["switchWiFi", false]]);
    await settled();
    publish(({ wifi }) => ((wifi.status = "off"), (wifi.networks = null)));
    expect(view().rows).toHaveLength(1);
    press("OK");
    expect(sent.at(-1)).toEqual(["switchWiFi", true]);
  });

  test("asks for a password only when it needs one", async () => {
    reach("Café");
    press("OK");
    expect(sent).toEqual([["joinWiFi", "Café", ""]]);
    await settled();
    reach("Entreprise");
    press("OK");
    expect([sent.length, entry]).toEqual([1, undefined]);
    expect(view().help).toBe(words.help.other);
  });

  test("a password that is too short or refused can be corrected", async () => {
    reach("Voisin");
    press("OK");
    expect([entry!.secret, page.keyboard(fr).title]).toEqual([true, "Voisin"]);
    entry!.write("court");
    entry!.submit();
    expect(page.keyboard(fr)).toMatchObject({ message: words.password.short, alert: true });
    expect(sent).toEqual([]);
    answer = "password";
    entry!.write(" et long");
    expect(page.keyboard(fr).alert).toBe(false);
    entry!.submit();
    entry!.submit(); // once
    entry!.write("x"); // not meanwhile
    expect(sent).toEqual([["joinWiFi", "Voisin", "court et long"]]);
    await settled();
    expect(page.keyboard(fr)).toMatchObject({ message: words.answers.password, alert: true, value: "court et long" });
    answer = "";
    entry!.submit();
    await settled();
    expect([entry, at()]).toEqual([undefined, "Voisin"]);
  });

  test("a known network joins, or is forgotten once confirmed", async () => {
    reach("Bureau");
    press("Right");
    expect([view().title, at()]).toEqual(["Bureau", words.join]);
    answer = "unreachable";
    press("OK");
    await settled();
    expect(view()).toMatchObject({ help: words.answers.unreachable, alert: true, title: "Bureau" });
    press("Down");
    expect(view().alert).toBe(false);
    answer = "";
    press("OK OK");
    expect(sent).toEqual([["joinWiFi", "Bureau", ""]]);
    press("OK Right OK");
    await settled();
    expect(sent.at(-1)).toEqual(["forgetWiFi", "Bureau"]);
    expect([view().title, at()]).toEqual(["Wi-Fi", "Bureau"]);
  });

  test("a known network whose password has changed asks for it", async () => {
    reach("Bureau");
    answer = "password";
    press("OK OK");
    await settled();
    expect(entry!.secret).toBe(true);
    expect(page.keyboard(fr).message).toBe(words.answers.password);
  });

  test("the network in use is left once confirmed, and one out of reach only forgotten", async () => {
    reach("Maison");
    press("OK");
    expect(view().rows.map(({ label }) => label)).toEqual([words.leave, words.forget]);
    press("OK");
    expect(view().asks!.focused).toBe(0);
    press("Right OK");
    expect(sent).toEqual([["leaveWiFi"]]);
    await settled();
    reach("Vacances");
    press("OK");
    expect(view().rows.map(({ label }) => label)).toEqual([words.forget]);
  });

  test("goes back to the list when the network goes away", () => {
    reach("Bureau");
    press("OK");
    publish(({ wifi }) => (wifi.networks = [network("Maison", 90, { known: true, connected: true })]));
    expect(view().title).toBe("Wi-Fi");
    press("Back");
    expect(show).toHaveBeenCalledWith("settings");
  });

  test("tells why Windows hides the networks, and still joins those it knows", () => {
    publish(({ wifi }) => Object.assign(wifi, { hidden: true, networks: [network("Bureau", 0, { known: true })] }));
    expect(view().rows.map(({ label }) => label)).toEqual(["Wi-Fi", words.unnamed, words.hidden, "Bureau"]);
    reach(words.hidden);
    expect(view().help).toBe(words.help.hidden);
    press("OK");
    expect(sent).toEqual([]);
    reach("Bureau");
    press("OK");
    expect(at()).toBe(words.join);
    press("Back Up Up OK OK");
    expect(view().asks!.title).toBe(words.asks.leave.title);
  });

  test("what one visit began says nothing in the next", async () => {
    answer = "failed";
    reach("Café");
    press("OK");
    publish(undefined, "settings");
    publish(undefined, "wifi");
    reach("Café");
    await settled();
    expect(view().alert).toBe(false);
  });
});

describe("hardware that is missing", () => {
  test.each(["wifi", "bluetooth"] as const)("%s says so, and only Back does something", (screen) => {
    publish((connections) => (connections[screen].status = "missing"), screen);
    expect(view().panel!.title).toBe(words.panels[screen].title);
    press("OK Down OK");
    expect([sent, view().asks]).toEqual([[], undefined]);
    press("Back");
    expect(show).toHaveBeenCalledWith("settings");
  });

  test("Ethernet, and a radio that a button turns off", () => {
    publish((connections) => ((connections.ethernet = null), (connections.wifi.status = "blocked")), "ethernet");
    expect(view().panel!.title).toBe(words.panels.ethernet.title);
    publish(undefined, "wifi");
    press("OK");
    expect([view().rows.length, view().help, sent]).toEqual([1, words.help.blocked, []]);
  });
});

test("Ethernet only tells its state, and why", () => {
  publish(undefined, "ethernet");
  expect(view().rows.map(({ heading, value }) => [heading, value])).toEqual([["Ethernet", "Branché"], ["", "2,5 Gbit/s"], ["", "192.168.1.21"], ["Ethernet 2", "Débranché"]]);
  expect(view().help).toBe(words.help.ethernet);
  press("OK Down OK");
  expect(sent).toEqual([]);
});

describe("the Bluetooth", () => {
  beforeEach(() => publish(undefined, "bluetooth"));

  const pairing = (ask: ConnectionsSnapshot["bluetooth"]["pairing"]["ask"], code = "") =>
    publish(({ bluetooth }) => (bluetooth.pairing = ask || code ? { id: "f", name: "Enceinte", ask, code } : { ...nobody }));

  test("asks before it is turned off or forgets a device", () => {
    press("OK");
    expect(view().asks).toMatchObject({ title: words.asks.bluetooth.title, focused: 0 });
    press("OK");
    reach("Télécommande");
    press("OK");
    expect(view().asks).toMatchObject({ title: words.asks.forgetDevice.title("Télécommande"), focused: 0 });
    press("OK");
    expect(sent).toEqual([]);
    press("OK Right OK");
    expect(sent).toEqual([["forgetBluetooth", "t"]]);
  });

  test("searches, and pairs what it finds", () => {
    reach(words.search);
    press("OK");
    reach("Enceinte");
    press("Right"); // only opens
    press("OK");
    expect(sent).toEqual([["searchBluetooth"], ["pairBluetooth", "f"]]);
  });

  test("compares the codes, and Cancel comes first each time", () => {
    pairing("match", "123456");
    expect(view().asks).toMatchObject({ text: words.match.text("123456"), answers: [fr.cancel, words.match.yes], focused: 0 });
    press("OK Right OK");
    expect(sent).toEqual([["answerPairing", "", false], ["answerPairing", "", true]]);
    pairing("");
    expect(view().asks).toBeUndefined();
    pairing("match", "654321");
    expect(view().asks!.focused).toBe(0);
  });

  test("shows the code to type on the device, until Back", () => {
    pairing("show", "482913");
    expect(view().panel).toMatchObject({ title: "482913", text: words.show("Enceinte") });
    press("OK Left");
    expect(sent).toEqual([]);
    press("Back");
    expect([sent, show.mock.calls]).toEqual([[["answerPairing", "", false]], []]);
  });

  test("types the code of the device, or gives up", () => {
    pairing("enter");
    expect(page.keyboard(fr).title).toBe(words.code.title("Enceinte"));
    entry!.write("0000");
    entry!.submit();
    pairing("");
    pairing("enter");
    press("Back");
    expect([sent, entry]).toEqual([[["answerPairing", "0000", true], ["answerPairing", "", false]], undefined]);
    pairing("");
    pairing("enter");
    pairing(""); // the device gave up
    expect(entry).toBeUndefined();
  });

  test("giving up a pairing is no failure", async () => {
    reach("Enceinte");
    answer = "cancelled";
    press("OK");
    await settled();
    expect(view().alert).toBe(false);
    answer = "refused";
    press("OK");
    await settled();
    expect(view().help).toBe(words.answers.refused);
  });
});

test("the settings tell the state of each one", () => {
  expect((["wifi", "ethernet", "bluetooth"] as const).map((id) => stateOf(id, snapshot, words))).toEqual(["Maison", "Branché", "Télécommande"]);
  expect(summaryOf(snapshot, words)).toBe("Ethernet branché · Bluetooth activé");
  Object.assign(snapshot.connections, { ethernet: null });
  snapshot.connections.bluetooth.status = "missing";
  expect(summaryOf(snapshot, words)).toBe("Maison");
  expect((["ethernet", "bluetooth"] as const).map((id) => stateOf(id, snapshot, words))).toEqual([words.noCard, words.noBluetooth]);
});

test.each(Object.entries(connectionsLanguages))("%s has a help for each line", (language, text) => {
  for (const screen of ["wifi", "ethernet", "bluetooth"] as const) {
    for (const { id, label, help } of linesOf(screen, "", snapshot, text, language === "en" ? en.locale : fr.locale)) expect(label && help, id).toBeTruthy();
  }
});
