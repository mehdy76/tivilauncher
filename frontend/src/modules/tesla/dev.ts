import type { SimulatedModule } from "../dev";
import type { Car, Order, Problem, TeslaSnapshot } from "./types";

const query = typeof location === "undefined" ? new URLSearchParams() : new URLSearchParams(location.search);
// ?tesla=none, key, signin, nothing, asleep, low or two
const wanted = query.get("tesla") ?? "";
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

const car: Car = {
  at: ago(wanted === "asleep" ? 200 : 0), battery: wanted === "low" ? 12 : 72, limit: 80, range: wanted === "low" ? 31 : 201, miles: false,
  charging: wanted === "low" || wanted === "asleep" ? "Disconnected" : "Charging", minutes: 95, inside: 8.5, outside: 3, climate: false, target: 20, min: 15, max: 28,
  driver: 0, passenger: 0, rear: 0,
};
const none = wanted === "none" || wanted === "key";
const state: TeslaSnapshot = {
  domain: wanted === "none" ? "" : "mon-site.fr", client: wanted !== "none", secret: wanted !== "none", key: !none, signing: false, signedIn: !none,
  problem: wanted === "signin" ? "signin" : "", cars: none ? [] : wanted === "two" ? ["Titine", "La grande"] : ["Titine"], chosen: 0,
  car: none || wanted === "nothing" ? null : car, asleep: wanted === "asleep", busy: "",
};

let changed = (): void => {};
const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));
async function busy(what: TeslaSnapshot["busy"], ms: number): Promise<void> {
  state.busy = what;
  changed();
  await wait(ms);
  state.busy = "";
}

export const simulated: SimulatedModule = {
  tile: { id: "tesla", name: "Tesla", icon: "tesla", image: "", url: "", hue: 20, status: "idle", view: "tesla", source: "", reason: "" },
  state,
  follow: (listener) => (changed = listener),
  call: async (method, argument) => {
    // ?car=unpaired, offline, limit…
    const refusal = (query.get("car") ?? "") as Problem | "";
    if (method === "set") {
      const { field, value } = argument as { field: "domain" | "client" | "secret"; value: string };
      if (value.length < 4) return "invalid";
      if (field === "domain") state.domain = value;
      else state[field] = true;
    } else if (method === "key") state.key = true;
    else if (method === "signin") {
      await wait(900);
      if (refusal) return refusal;
      state.signing = true;
      setTimeout(() => {
        if (state.signing) Object.assign(state, { signing: false, signedIn: true, cars: ["Titine"], car, problem: "" });
        changed();
      }, 4000);
    } else if (method === "cancel") state.signing = false;
    else if (method === "choose") state.chosen = (argument as { index: number }).index;
    else if (method === "forget") Object.assign(state, { domain: "", client: false, secret: false, key: false, signedIn: false, signing: false, cars: [], car: null });
    else {
      const wakes = state.asleep && (method === "command" || (argument as { wake: boolean }).wake);
      if (wakes) await busy("waking", 2500);
      await busy(method === "command" ? "sending" : "reading", 900);
      if (refusal) return refusal;
      if (wakes) state.asleep = false;
      if (method === "command") Object.assign(car, argument as Order);
      else if (!state.asleep) Object.assign(car, { at: ago(0) }) && (state.car = car);
    }
    changed();
    return "";
  },
};
