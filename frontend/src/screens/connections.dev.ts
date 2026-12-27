// The Wi-Fi, Ethernet and Bluetooth of no PC, for "npm run dev". Any password works, but "wrong password".
// ?screen=wifi&wifi=hidden (or missing, off, blocked, failed, empty, alone for no connection)
// ?screen=ethernet&ethernet=missing (or unplugged)
// ?screen=bluetooth&bluetooth=missing (or off, blocked, failed, empty); pairing each device found asks something else
import type { Answer, ConnectionsApi, ConnectionsSnapshot, Network } from "./connections";

const network = (name: string, signal: number, more: Partial<Network> = {}): Network =>
  ({ id: name, name, signal, security: "key", known: false, inReach: signal > 0, connected: false, ...more });

const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));
const statuses = ["missing", "off", "blocked", "failed"];

export function simulatedConnections(query: URLSearchParams, notify: () => void): { state: ConnectionsSnapshot; api: ConnectionsApi } {
  const asked = (name: string) => query.get(name) ?? "";
  const status = (name: string) => (statuses.includes(asked(name)) ? asked(name) : "on") as ConnectionsSnapshot["wifi"]["status"];
  const hidden = asked("wifi") === "hidden";
  const around = [
    network("Livebox-7A40", 88, { known: true, connected: asked("wifi") !== "alone" && !hidden }),
    network("Livebox-7A40-5G", 62, { known: true }),
    network("Freebox-C2E1F0", 47),
    network("Le Wi-Fi des voisins du troisième", 28),
    network("Mairie-Gratuit", 35, { security: "open" }),
    network("Bureau-Entreprise", 71, { security: "other" }),
    network("Partage de Lina", 12),
    network("Maison de vacances", 0, { known: true }),
    network("Hôtel du Port", 0, { known: true, security: "open" }),
  ];
  const known = around.filter((n) => n.known).map((n) => ({ ...n, inReach: !hidden && n.inReach, signal: hidden ? 0 : n.signal }));
  const state: ConnectionsSnapshot = {
    wifi: {
      status: status("wifi"), hidden, connected: asked("wifi") !== "alone", address: "192.168.1.20", joining: "",
      networks: asked("wifi") === "empty" ? [] : hidden ? known : around,
    },
    ethernet: asked("ethernet") === "missing" ? null : [
      asked("ethernet") === "unplugged" ? { name: "Ethernet", plugged: false, speed: 0, address: "" } : { name: "Ethernet", plugged: true, speed: 1e9, address: "192.168.1.21" },
      { name: "Ethernet 2", plugged: false, speed: 0, address: "" },
    ],
    bluetooth: {
      status: status("bluetooth"), searching: false, found: null, pairing: { id: "", name: "", ask: "", code: "" },
      devices: asked("bluetooth") === "empty" ? null : [
        { id: "remote", name: "Télécommande G20S", connected: true },
        { id: "headset", name: "Casque WH-1000XM4", connected: false },
        { id: "pad", name: "Xbox Wireless Controller", connected: false },
      ],
    },
  };
  const { wifi, bluetooth } = state;
  if (wifi.status !== "on" || asked("wifi") === "empty") wifi.connected = false;
  const use = (id: string) => {
    for (const n of wifi.networks ?? []) n.connected = n.id === id;
    wifi.connected = id !== "";
  };
  const done = (): Answer => (notify(), "");
  let answer: (given: { typed: string; ok: boolean }) => void = () => {};
  /** What each device wants before it is paired. */
  const asks = { keyboard: ["show", "482913"], tv: ["match", "731 204"], old: ["enter", ""], speaker: ["", ""], far: ["", ""] } as const;

  const api: ConnectionsApi = {
    switchWiFi: async (on) => {
      await wait(900);
      wifi.status = on ? "on" : "off";
      use("");
      return done();
    },
    joinWiFi: async (id, password) => {
      wifi.joining = id;
      notify();
      await wait(2000);
      wifi.joining = "";
      const chosen = wifi.networks?.find((n) => n.id === id);
      if (password === "wrong password" || !chosen) return (notify(), chosen ? "password" : "unreachable");
      use(id);
      chosen.known = true;
      return done();
    },
    leaveWiFi: async () => {
      await wait(600);
      use("");
      return done();
    },
    forgetWiFi: async (id) => {
      const chosen = wifi.networks?.find((n) => n.id === id);
      if (chosen?.connected) use("");
      if (chosen) chosen.known = false;
      wifi.networks = (wifi.networks ?? []).filter((n) => n.known || n.inReach);
      return done();
    },
    switchBluetooth: async (on) => {
      await wait(900);
      bluetooth.status = on ? "on" : "off";
      return done();
    },
    searchBluetooth: async () => {
      if (bluetooth.searching) return;
      bluetooth.searching = true;
      bluetooth.found = [];
      notify();
      for (const [id, name] of [["speaker", "JBL Flip 6"], ["keyboard", "Clavier K380"], ["tv", "Pixel 9 de Lina"], ["old", "Ancien kit mains libres"], ["far", "Montre trop loin"]] as const) {
        await wait(700);
        if (!bluetooth.searching) break;
        if (!bluetooth.devices?.some((d) => d.id === id)) bluetooth.found = [...bluetooth.found, { id, name, connected: false }];
        notify();
      }
      await wait(4000);
      bluetooth.searching = false;
      notify();
    },
    pairBluetooth: async (id) => {
      const device = bluetooth.found?.find((d) => d.id === id);
      if (!device) return "unreachable";
      bluetooth.searching = false;
      const [ask, code] = asks[id as keyof typeof asks];
      const given = new Promise<{ typed: string; ok: boolean }>((resolve) => (answer = resolve));
      bluetooth.pairing = { id, name: device.name, ask: "", code: "" };
      notify();
      await wait(800);
      bluetooth.pairing = { id, name: device.name, ask, code };
      notify();
      const { typed, ok } = await (ask === "match" || ask === "enter" ? given : Promise.race([given, wait(ask ? 5000 : 1500).then(() => ({ typed: "", ok: true }))]));
      bluetooth.pairing = { id: "", name: "", ask: "", code: "" };
      const problem: Answer = !ok ? "cancelled" : id === "far" ? "unreachable" : ask === "enter" && typed !== "0000" ? "refused" : "";
      if (!problem) {
        bluetooth.found = (bluetooth.found ?? []).filter((d) => d !== device);
        bluetooth.devices = [...(bluetooth.devices ?? []), { ...device, connected: true }];
      }
      notify();
      return problem;
    },
    answerPairing: async (typed, ok) => answer({ typed, ok }),
    forgetBluetooth: async (id) => {
      await wait(500);
      bluetooth.devices = (bluetooth.devices ?? []).filter((d) => d.id !== id);
      return done();
    },
  };
  return { state, api };
}
