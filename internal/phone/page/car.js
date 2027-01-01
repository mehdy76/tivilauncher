// The Tesla: its battery, its climate and its heated seats, and what it takes to reach it.
// The codes that are written here go to the PC, which never gives them back.

import { el, icon } from "./dom.js";
import { ago } from "./format.js";
import { list, page, toggle, writing } from "./control.js";
import { button, chips, heading, message } from "./screens.js";
import { language, words } from "./words.js";

const text = words.tv;
const say = text.car;
const settling = 1000; // several touches make one order: each of them is paid for

const number = (value) => new Intl.NumberFormat(language, { maximumFractionDigits: 1 }).format(value);
const degrees = (value) => say.degrees(number(value));
const far = ({ range, miles }) => (miles ? say.miles(Math.round(range)) : say.km(Math.round(range * 1.609344)));
const percent = (value) => text.percent(value);
const percentOf = (value) => `${value}%`; // of a style
const charges = ({ charging }) => charging === "Charging" || charging === "Starting";

/** The car in one line, for what leads to it. */
export function carLine(tv) {
  const known = tv?.modules.tesla;
  if (!known?.signedIn) return say.connect;
  if (known.problem === "signin") return say.problems.signin;
  const { car } = known;
  return car ? [percent(car.battery), far(car), charges(car) && say.charging].filter(Boolean).join(" · ") : say.nothing;
}

function chargeOf(car) {
  if (charges(car)) {
    const [hours, minutes] = [Math.floor(car.minutes / 60), car.minutes % 60];
    return say.until(percent(car.limit), [hours && `${hours}\u00a0h`, minutes && `${minutes}\u00a0min`].filter(Boolean).join(" "));
  }
  return { Complete: say.charged, Stopped: say.plugged, NoPower: say.plugged, Disconnected: say.unplugged }[car.charging];
}

const wrong = (problem) => problem && el("p", { class: "message wrong", role: "alert", "data-at": "problem" }, say.problems[problem] ?? say.problems.failed);

export function driving(state, act) {
  const known = state.tv?.modules.tesla;
  const head = heading(known?.cars?.[known.chosen] || say.title, act, act.backButton());
  if (!known) return page("car", head, message(text.loading));
  if (!known.signedIn) return page("car", head, message(say.setupText), button("cap wide", { onclick: () => act.go("carsetup") }, say.begin));
  const problem = state.car.problem || known.problem;
  const links = el("div", { class: "links", "data-at": "links" },
    button("link", { disabled: Boolean(known.busy), onclick: () => act.readCar(known.asleep || !known.car) }, icon("retry"), known.asleep || !known.car ? say.wake : say.refresh),
    button("link", { onclick: () => act.go("carsetup") }, icon("control"), say.setup));
  if (!known.car) return page("car", head, wrong(problem), message(known.busy ? say.busy[known.busy] : say.nothing), links);
  const car = { ...known.car, ...state.car.draft };
  const seat = (id) => el("section", { "data-at": id }, el("h2", {}, say.seats[id]), chips(say.levels.map((name, n) => [n, name]), car[id], (n) => act.seat(id, n)));
  return page("car", head,
    el("section", { class: "deck", "data-at": "battery" },
      el("p", { class: "battery" }, el("b", {}, percent(car.battery)), el("span", {}, far(car))),
      el("span", { class: car.battery < 20 ? "bar wrong" : "bar", "--share": percentOf(car.battery) }),
      el("p", { class: "summary" }, [chargeOf(car), car.inside !== null && `${degrees(car.inside)} ${say.inside}`, car.outside !== null && `${degrees(car.outside)} ${say.outside}`].filter(Boolean).join(" · ")),
      el("p", { class: "summary" }, known.busy ? say.busy[known.busy] : [known.asleep && say.asleep, ago(car.at)].filter(Boolean).join(" · "))),
    wrong(problem),
    known.asleep && el("p", { class: "summary" }, say.sleeps),
    list(
      toggle("climate", say.climate, "", car.climate, act.climate),
      el("li", { "data-at": "target" }, el("div", { class: "line" }, el("span", { class: "facts" }, el("b", {}, say.target)),
        button("round", { "aria-label": say.colder, disabled: car.target <= car.min, onclick: () => act.warm(-0.5) }, icon("minus")),
        el("output", {}, degrees(car.target)),
        button("round", { "aria-label": say.warmer, disabled: car.target >= car.max, onclick: () => act.warm(0.5) }, icon("plus"))))),
    ...["driver", "passenger", "rear"].map(seat),
    links);
}

const away = (href, sign, name) => el("a", { class: "link", href, target: "_blank", rel: "noreferrer noopener" }, icon(sign), name);

export function carSetup(state, act) {
  const known = state.tv?.modules.tesla;
  const { car } = state;
  const head = heading(say.setup, act, act.backButton());
  if (!known) return page("carsetup", head, message(text.loading));
  const code = (field, sign, value, attributes) => [
    writing(`car-${field}`, say[field], sign, (typed) => act.writeCar(field, typed), { autocapitalize: "none", autocorrect: "off", spellcheck: "false", ...attributes }),
    value && el("p", { class: "summary" }, `✓ ${say[field]} : ${value === true ? say.known : value}`)];
  const step = (name, ...children) => el("section", { class: "step", "data-at": name }, el("h2", {}, say.steps[name]), children.flat(2).filter(Boolean));
  const problem = car.problem || known.problem;
  return page("carsetup", head,
    wrong(problem),
    step("app", el("p", { class: "summary" }, say.appText), away("https://developer.tesla.com/", "web", say.site),
      code("domain", "check", known.domain, { inputmode: "url" }), code("client", "check", known.client), code("secret", "check", known.secret, { type: "password" })),
    step("key", el("p", { class: "summary" }, say.keyText(known.domain)),
      car.file ? el("a", { class: "link", href: car.file, download: "com.tesla.3p.public-key.pem" }, icon("down"), say.getKey) : button("link", { onclick: act.carKey }, icon("document"), say.makeKey)),
    step("account",
      car.checking ? message(say.checking)
        : known.signing && car.page ? [el("p", { class: "summary" }, say.signText), away(car.page, "web", say.openTesla),
            writing("car-code", say.paste, "check", act.carCode, { inputmode: "url", autocapitalize: "none", maxlength: 4000 }),
            button("link", { onclick: act.stopCar }, icon("close"), say.cancel)]
        : [known.signedIn && known.problem !== "signin" && el("p", { class: "summary" }, `✓ ${say.connected}`),
            button(known.signedIn ? "link" : "cap wide", { onclick: act.signCar }, known.signedIn ? say.again : say.signIn)]),
    known.signedIn && step("pair", el("p", { class: "summary" }, say.pairText), away(`https://tesla.com/_ak/${known.domain}`, "add", say.pair),
      known.cars.length > 1 && chips(known.cars.map((name, i) => [i, name || `${say.title} ${i + 1}`]), known.chosen, act.chooseCar)),
    (known.domain || known.client || known.secret || known.key) && button("link danger", { onclick: () => act.sure({ title: say.forgetAsk, text: say.forgetText, yes: say.yes, sign: "trash", done: act.forgetCar }) }, icon("trash"), say.forget));
}

/** What a finger does there. */
export function steering({ state, draw, module, act, follow }) {
  const { car } = state;
  let timer;
  let sending = false;
  const ask = (change) => {
    Object.assign(car.draft, change);
    car.problem = "";
    clearTimeout(timer);
    timer = setTimeout(send, settling);
    draw();
  };
  async function send() {
    timer = undefined;
    if (sending) return; // what follows goes after it
    sending = true;
    const order = { ...car.draft };
    follow(); // it tells what the car is doing meanwhile
    const problem = await module("tesla", "command", order).catch(() => "failed");
    sending = false;
    car.draft = Object.fromEntries(Object.entries(car.draft).filter(([name, value]) => order[name] !== value));
    car.problem = problem;
    // The state is known here before it is asked for again.
    if (!problem && state.tv?.modules.tesla?.car) Object.assign(state.tv.modules.tesla.car, order);
    draw();
    follow();
    if (Object.keys(car.draft).length && !timer) void send();
  }
  /** Most orders answer why they were refused, or "". */
  const call = async (method, argument = {}) => {
    car.problem = "";
    const answer = await module("tesla", method, argument).catch(() => "failed");
    car.problem = answer;
    draw();
    follow();
    return answer === "";
  };
  const now = () => ({ ...state.tv.modules.tesla.car, ...car.draft });
  return {
    openCar() {
      car.problem = "";
      const known = state.tv?.modules.tesla;
      if (known?.signedIn && known.problem !== "signin") void call("refresh", { wake: false });
    },
    openCarSetup: () => (car.problem = ""),
    async readCar(wake) {
      const done = call("refresh", { wake });
      follow();
      await done;
    },
    climate: (on) => ask({ climate: on }),
    warm: (by) => ask({ target: Math.max(now().min, Math.min(now().max, now().target + by)) }),
    // The car only heats them with the climate.
    seat: (id, level) => ask(level > 0 && !now().climate ? { [id]: level, climate: true } : { [id]: level }),

    writeCar: (field, value) => call("set", { field, value }),
    async carKey() {
      try {
        const data = await module("tesla", "publickey", {});
        car.file = URL.createObjectURL(new Blob([data], { type: "application/x-pem-file" }));
        car.problem = "";
      } catch {
        car.problem = "failed";
      }
      draw();
      follow();
    },
    async signCar() {
      [car.checking, car.problem, car.page] = [true, "", ""];
      draw();
      try {
        const { url, problem } = await module("tesla", "signinhere", {});
        [car.page, car.problem] = [url, problem];
      } catch {
        car.problem = "failed";
      }
      car.checking = false;
      if (car.page && state.tv?.modules.tesla) state.tv.modules.tesla.signing = true;
      draw();
      follow();
    },
    carCode: (value) => call("code", { value }),
    stopCar: () => call("cancel"),
    chooseCar: (index) => call("choose", { index }),
    async forgetCar() {
      act.hide();
      if (car.file) URL.revokeObjectURL(car.file);
      [car.file, car.page, car.draft] = ["", "", {}];
      await call("forget");
    },
  };
}
